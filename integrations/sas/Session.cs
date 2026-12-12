using System.Globalization;
using System.Text.Json;
using System.Text.Json.Serialization;
using static OpenIDE.Sas.Program;

namespace OpenIDE.Sas;

internal sealed record Request(long Id, string Op, string? Code, string? Name, string? Query,
    int Offset = 0, int Limit = 100, int ColumnOffset = 0, int ColumnLimit = 30,
    int SortColumn = 0, bool Descending = false);

internal sealed record DataSet(string Name, string Type, string Summary, long Rows, int Columns,
    bool Table = true, bool Widget = false);
internal sealed record Column(string Name, string Type);
internal sealed record Page(string Name, Column[] Columns, List<string?[]> Rows,
    long Total, int TotalColumns, int Offset, int ColumnOffset);

internal sealed record Reply(long Id, bool Ok = true, string? Error = null, string? Output = null,
    string? Log = null, List<DataSet>? Objects = null, Page? Table = null, string[]? Plots = null);

internal interface IWorkspace : IDisposable
{
    Reply Submit(long id, string code);
    List<string?[]> Query(string sql, int offset, int limit);
}

// One synchronous reader owns a single workspace and all its COM objects on the STA.
internal static class Session
{
    private static readonly JsonSerializerOptions Wire = new(JsonSerializerDefaults.Web) {
        DefaultIgnoreCondition = JsonIgnoreCondition.WhenWritingNull
    };

    public static void Run(TextReader input, TextWriter output, Func<IWorkspace> create)
    {
        IWorkspace? workspace = null;
        try
        {
            while (input.ReadLine() is { } line)
            {
                Request? request = null;
                Reply reply;
                try
                {
                    request = JsonSerializer.Deserialize<Request>(line, Wire)
                        ?? throw new InvalidDataException(Message("Expected a request.", "缺少会话请求。"));
                    if (request.Op == "stop")
                    {
                        workspace?.Dispose();
                        workspace = null;
                        reply = new Reply(request.Id);
                    }
                    else
                    {
                        if (request.Op == "start") workspace ??= create();
                        if (workspace is null)
                            throw new InvalidOperationException(Message("Start the SAS session first.", "请先启动 SAS 会话。"));
                        reply = Handle(workspace, request);
                    }
                }
                catch (Exception ex) when (ex is not OutOfMemoryException)
                {
                    reply = new Reply(request?.Id ?? 0, false, ex.Message);
                }
                var json = JsonSerializer.Serialize(reply, Wire);
                // System.Text.Json's default encoder escapes non-ASCII characters.
                // Include the platform line terminator in the desktop's frame limit.
                if (json.Length + output.NewLine.Length > 16 * 1024 * 1024)
                    json = JsonSerializer.Serialize(new Reply(reply.Id, false,
                        Message("SAS result exceeds 16 MiB.", "SAS 结果超过了 16 MiB。")), Wire);
                output.WriteLine(json);
                output.Flush();
                if (request?.Op == "stop") break;
            }
        }
        finally
        {
            workspace?.Dispose();
        }
    }

    private static Reply Handle(IWorkspace workspace, Request request)
    {
        if (request.Op == "table") return new Reply(request.Id, Table: ReadTable(workspace, request));
        if (request.Op == "inspect")
        {
            var fields = Schema(workspace, request.Name);
            return new Reply(request.Id, Output: string.Join('\n', fields.Select(f => $"{f.Name}\t{f.Type}")));
        }

        var reply = request.Op switch
        {
            "start" or "objects" => new Reply(request.Id),
            "execute" when !string.IsNullOrWhiteSpace(request.Code) => workspace.Submit(request.Id, request.Code),
            _ => throw new InvalidDataException(Message("Unknown SAS operation or empty submission.", "未知的 SAS 操作或提交内容为空。"))
        };

        // Preserve the actual SAS output even if the metadata request subsequently fails.
        try
        {
            var rows = workspace.Query("""
                select libname, memname, memtype, memlabel, nobs, nvar from sashelp.vtable
                where memtype in ('DATA','VIEW') and libname not in
                  ('SASHELP','MAPS','MAPSGFK','MAPSSAS','SASUSER')
                order by libname, memname
                """, 0, 5001);
            if (rows.Count > 5000)
                throw new InvalidDataException(Message("More than 5000 SAS tables.", "SAS 数据表超过了 5000 张。"));
            return reply with { Objects = rows.Select(row => new DataSet(
                $"{row[0]}.{row[1]}", row[2]!, row[3] ?? "",
                long.TryParse(row[4], CultureInfo.InvariantCulture, out var n) ? Math.Max(0, n) : 0,
                int.Parse(row[5]!, CultureInfo.InvariantCulture))).ToList() };
        }
        catch (Exception ex) when (request.Op == "execute" && ex is not OutOfMemoryException)
        {
            return reply with { Ok = false, Error = $"{reply.Error} {ex.Message}".Trim() };
        }
    }

    // SAS name literals quote even keywords or nonstandard members. Single-quoted
    // strings also prevent & and % from expanding macro variables in a filter.
    private static string Literal(string value) => "'" + value.Replace("'", "''") + "'";
    private static string Identifier(string name) => Literal(name) + "n";

    private static (string Library, string Member) DataSetName(string? name)
    {
        string error = Message("Expected LIBRARY.TABLE.", "请输入“逻辑库.数据表”。");
        if (string.IsNullOrWhiteSpace(name) || name.Any(char.IsControl))
            throw new InvalidDataException(error);
        var parts = name.Split('.', 2);
        if (parts.Length != 2 || parts[0].Length is < 1 or > 8 || parts[1].Length is < 1 or > 32 ||
            !parts[0].All(c => char.IsAsciiLetterOrDigit(c) || c == '_'))
            throw new InvalidDataException(error);
        return (parts[0].ToUpperInvariant(), parts[1]);
    }

    private static Column[] Schema(IWorkspace workspace, string? name)
    {
        var (library, member) = DataSetName(name);
        var sql = $"select name, type from sashelp.vcolumn where libname={Literal(library)} " +
                  $"and upcase(memname)=upcase({Literal(member)}) order by varnum";
        var rows = workspace.Query(sql, 0, 32767);
        if (rows.Count == 0)
            throw new InvalidDataException(Message($"SAS table {name} has no visible columns.", $"SAS 数据表 {name} 没有可见的列。"));
        return rows.Select(row => new Column(row[0]!,
            string.Equals(row[1], "num", StringComparison.OrdinalIgnoreCase) ? "numeric" : "character")).ToArray();
    }

    private static Page ReadTable(IWorkspace workspace, Request request)
    {
        var (library, member) = DataSetName(request.Name);
        var fields = Schema(workspace, request.Name);
        if (request.Offset < 0 || request.Limit is < 1 or > 500 ||
            request.ColumnOffset < 0 || request.ColumnOffset >= fields.Length ||
            request.ColumnLimit is < 1 or > 100 || request.SortColumn < 0 || request.SortColumn > fields.Length ||
            request.Query is { Length: > 512 } || request.Query?.Any(char.IsControl) == true)
            throw new InvalidDataException(Message("Invalid SAS page, sort column or filter.", "SAS 分页、排序列或筛选条件无效。"));

        string from = $" from {library}.{Identifier(member)}";
        if (!string.IsNullOrEmpty(request.Query))
        {
            string Match(Column field)
            {
                var text = Identifier(field.Name);
                if (field.Type == "numeric") text = $"strip(put({text},best32.))";
                return $"index(upcase({text}),upcase({Literal(request.Query)}))>0";
            }
            from += " where " + string.Join(" or ", fields.Select(Match));
        }
        var count = workspace.Query("select count(*)" + from, 0, 1);
        var total = long.Parse(count.Single()[0]!, CultureInfo.InvariantCulture);
        var columns = fields.Skip(request.ColumnOffset).Take(request.ColumnLimit).ToArray();
        var select = string.Join(", ", columns.Select(c => Identifier(c.Name)));
        var order = request.SortColumn == 0 ? "" :
            " order by " + Identifier(fields[request.SortColumn - 1].Name) + (request.Descending ? " desc" : " asc");
        // A user can replace the data set between page requests. Keep even an
        // empty trailing page within the dimensions advertised to the desktop.
        var offset = (int)Math.Min(request.Offset, total);
        var limit = (int)Math.Min(request.Limit, total - offset);
        var rows = limit == 0 ? [] : workspace.Query($"select {select}{from}{order}", offset, limit);
        return new Page(request.Name!, columns, rows, total, fields.Length, offset, request.ColumnOffset);
    }
}
