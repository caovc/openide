using System.Globalization;
using System.Text.Json;
using System.Text.Json.Serialization;
using static OpenIDE.Sas.Program;

namespace OpenIDE.Sas;

internal sealed record Request(long Id, string Op, string? Code, string? Name, string? Query,
    int Offset = 0, int Limit = 100, int ColumnOffset = 0, int ColumnLimit = 30,
    int SortColumn = 0, bool Descending = false, SortKey[]? SortKeys = null, ColumnFilter[]? Filters = null,
    bool Html = false);

internal sealed record SortKey(int Column, bool Descending = false);
internal sealed record ColumnFilter(int Column, string Op, string? Value = null);

internal sealed record DataSet(string Name, string Type, string Summary, long Rows, int Columns,
    bool Table = true, bool Widget = false);
internal sealed record Column(string Name, string Type);
internal sealed record Page(string Name, Column[] Columns, List<string?[]> Rows,
    long Total, int TotalColumns, int Offset, int ColumnOffset);

internal sealed record Reply(long Id, bool Ok = true, string? Error = null, string? Output = null,
    string? Log = null, List<DataSet>? Objects = null, Page? Table = null, string[]? Plots = null,
    List<Library>? Libraries = null, Variable[]? Schema = null, string? Widget = null);

internal interface IWorkspace : IDisposable
{
    Reply Submit(long id, string code, bool html);
    List<string?[]> Query(string sql, int offset, int limit);
}

// One synchronous reader owns a single workspace and all its COM objects on the STA.
internal static class Session
{
    private sealed record Envelope(long Id);

    private static readonly JsonSerializerOptions Wire = new(JsonSerializerDefaults.Web) {
        NumberHandling = JsonNumberHandling.Strict,
        DefaultIgnoreCondition = JsonIgnoreCondition.WhenWritingNull
    };

    public static void Run(TextReader input, TextWriter output, Func<IWorkspace> create)
    {
        IWorkspace? workspace = null;
        var catalog = new Catalog();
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
                        reply = Handle(workspace, catalog, request);
                    }
                }
                catch (Exception ex) when (ex is not OutOfMemoryException)
                {
                    // A malformed filter can fail typed deserialization. The desktop
                    // still needs the request ID to associate the error with its page.
                    long id = request?.Id ?? 0;
                    if (request is null)
                    {
                        try { id = JsonSerializer.Deserialize<Envelope>(line, Wire)?.Id ?? 0; }
                        catch (JsonException) { }
                    }
                    reply = new Reply(id, false, ex.Message);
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

    private static Reply Handle(IWorkspace workspace, Catalog catalog, Request request)
    {
        if (request.Op == "table") return new Reply(request.Id, Table: ReadTable(workspace, request));
        if (request.Op == "schema")
        {
            var variables = Columns(workspace, request.Name, details: true).Select(row =>
            {
                if (!int.TryParse(row[3], CultureInfo.InvariantCulture, out var length) || length is < 1 or > 32767)
                    throw new InvalidDataException(Message("Invalid SAS column length.", "SAS 列长度无效。"));
                return new Variable(row[0]!, ColumnType(row[1]), row[2] ?? "", length, row[4] ?? "");
            });
            return new Reply(request.Id, Schema: variables.ToArray());
        }
        if (request.Op == "inspect")
        {
            var fields = Schema(workspace, request.Name);
            return new Reply(request.Id, Output: string.Join('\n', fields.Select(f => $"{f.Name}\t{f.Type}")));
        }

        var reply = request.Op switch
        {
            "start" or "objects" => new Reply(request.Id),
            "execute" when !string.IsNullOrWhiteSpace(request.Code) => workspace.Submit(request.Id, request.Code, request.Html),
            _ => throw new InvalidDataException(Message("Unknown SAS operation or empty submission.", "未知的 SAS 操作或提交内容为空。"))
        };

        // Preserve the actual SAS output even if the metadata request subsequently fails.
        try
        {
            return catalog.Refresh(workspace, reply);
        }
        catch (Exception ex) when (request.Op == "execute" && ex is not OutOfMemoryException)
        {
            return reply with { Ok = false, Error = $"{reply.Error} {ex.Message}".Trim() };
        }
    }

    // SAS name literals quote even keywords or nonstandard members. Single-quoted
    // strings also prevent & and % from expanding macro variables in a filter.
    internal static string Literal(string value) => "'" + value.Replace("'", "''") + "'";
    private static string Identifier(string name) => Literal(name) + "n";

    private static (string Library, string Member) DataSetName(string? name)
    {
        string error = Message("Expected LIBRARY.TABLE.", "请输入“逻辑库.数据表”。");
        if (string.IsNullOrWhiteSpace(name) || name.Any(char.IsControl))
            throw new InvalidDataException(error);
        var parts = name.Split('.', 2);
        if (parts.Length != 2 || parts[0].Length is < 1 or > 8 || parts[1].Length is < 1 or > 32 ||
            char.IsAsciiDigit(parts[0][0]) || !parts[0].All(c => char.IsAsciiLetterOrDigit(c) || c == '_') ||
            string.IsNullOrWhiteSpace(parts[1]))
            throw new InvalidDataException(error);
        return (parts[0].ToUpperInvariant(), parts[1]);
    }

    private static string ColumnType(string? type) => type?.ToLowerInvariant() switch
    {
        "num" => "numeric",
        "char" => "character",
        _ => throw new InvalidDataException(Message("Invalid SAS column type.", "SAS 列类型无效。"))
    };

    private static List<string?[]> Columns(IWorkspace workspace, string? name, bool details)
    {
        var (library, member) = DataSetName(name);
        var selection = details ? "name, type, label, length, format" : "name, type";
        var sql = $"select {selection} from sashelp.vcolumn where libname={Literal(library)} " +
                  $"and upcase(memname)=upcase({Literal(member)}) order by varnum";
        var rows = workspace.Query(sql, 0, 32767);
        if (rows.Count == 0)
            throw new InvalidDataException(Message($"SAS table {name} has no visible columns.", $"SAS 数据表 {name} 没有可见的列。"));
        if (rows.Any(row => row.Length != (details ? 5 : 2) || string.IsNullOrWhiteSpace(row[0]) ||
            row[0]!.Length > 32 || row[0]!.Any(char.IsControl)))
            throw new InvalidDataException(Message("Invalid SAS column metadata.", "SAS 列元数据无效。"));
        return rows;
    }

    private static Column[] Schema(IWorkspace workspace, string? name) =>
        Columns(workspace, name, details: false).Select(row => new Column(row[0]!, ColumnType(row[1]))).ToArray();

    private static InvalidDataException InvalidTableRequest() =>
        new(Message("Invalid SAS page, sort column or filter.", "SAS 分页、排序列或筛选条件无效。"));

    private static string OrderBy(Column[] fields, Request request)
    {
        var secondary = request.SortKeys ?? [];
        if (secondary.Length > 3 || (request.SortColumn == 0 && secondary.Length != 0))
            throw InvalidTableRequest();
        if (request.SortColumn == 0) return "";

        var used = new HashSet<int>();
        var order = new List<string>();
        void Add(int column, bool descending)
        {
            if (column < 1 || column > fields.Length || !used.Add(column)) throw InvalidTableRequest();
            var name = Identifier(fields[column - 1].Name);
            // SAS sorts missing values first by default. Put them last in either direction.
            order.Add($"missing({name}) asc, {name} {(descending ? "desc" : "asc")}");
        }
        Add(request.SortColumn, request.Descending);
        foreach (var key in secondary)
        {
            if (key is null) throw InvalidTableRequest();
            Add(key.Column, key.Descending);
        }
        return " order by " + string.Join(", ", order);
    }

    private static string NumericLiteral(string value)
    {
        const NumberStyles styles = NumberStyles.AllowDecimalPoint | NumberStyles.AllowExponent | NumberStyles.AllowLeadingSign;
        if (!double.TryParse(value.Trim(' '), styles, CultureInfo.InvariantCulture, out var number) || !double.IsFinite(number))
            throw new InvalidDataException(Message("Expected a finite number in the SAS filter.", "SAS 数值列筛选需要有限数值。"));
        // Emit a canonical numeric token. No part of the original expression is copied into SQL.
        return number.ToString("R", CultureInfo.InvariantCulture);
    }

    private static string Predicate(Column field, string op, string value)
    {
        var name = Identifier(field.Name);
        var present = $"missing({name})=0";
        if (op == "missing") return $"missing({name})=1";
        if (op == "present") return present;
        if (op == "contains")
        {
            if (value.Length == 0) return present;
            var text = field.Type == "numeric" ? $"strip(put({name},best32.))" : name;
            return $"({present} and index(upcase({text}),upcase({Literal(value)}))>0)";
        }
        var comparison = op switch
        {
            "eq" => "=", "ne" => "<>", "gt" => ">", "ge" => ">=", "lt" => "<", "le" => "<=",
            _ => throw InvalidTableRequest()
        };
        var right = field.Type == "numeric" ? NumericLiteral(value) : Literal(value);
        return $"({present} and {name} {comparison} {right})";
    }

    private static string Where(Column[] fields, Request request)
    {
        static bool Valid(string? value) => value is null || (value.Length <= 512 && !value.Any(char.IsControl));
        if (request.Filters is { Length: > 8 } || !Valid(request.Query)) throw InvalidTableRequest();
        var conditions = new List<string>();
        foreach (var filter in request.Filters ?? [])
        {
            if (filter is null || filter.Column < 1 || filter.Column > fields.Length || !Valid(filter.Value))
                throw InvalidTableRequest();
            conditions.Add(Predicate(fields[filter.Column - 1], filter.Op, filter.Value ?? ""));
        }
        if (!string.IsNullOrEmpty(request.Query))
        {
            var matches = fields.Select(field => Predicate(field, "contains", request.Query));
            conditions.Add("(" + string.Join(" or ", matches) + ")");
        }
        return conditions.Count == 0 ? "" : " where " + string.Join(" and ", conditions);
    }

    private static Page ReadTable(IWorkspace workspace, Request request)
    {
        var (library, member) = DataSetName(request.Name);
        var fields = Schema(workspace, request.Name);
        if (request.Offset < 0 || request.Limit is < 1 or > 500 ||
            request.ColumnOffset < 0 || request.ColumnOffset >= fields.Length ||
            request.ColumnLimit is < 1 or > 100)
            throw InvalidTableRequest();

        // Resolve all ordinals against the full schema before selecting visible columns.
        var order = OrderBy(fields, request);
        var from = $" from {library}.{Identifier(member)}" + Where(fields, request);
        var count = workspace.Query("select count(*)" + from, 0, 1);
        var total = long.Parse(count.Single()[0]!, CultureInfo.InvariantCulture);
        var columns = fields.Skip(request.ColumnOffset).Take(request.ColumnLimit).ToArray();
        var select = string.Join(", ", columns.Select(c => Identifier(c.Name)));
        // A user can replace the data set between page requests. Keep even an
        // empty trailing page within the dimensions advertised to the desktop.
        var offset = (int)Math.Min(request.Offset, total);
        var limit = (int)Math.Min(request.Limit, total - offset);
        var rows = limit == 0 ? [] : workspace.Query($"select {select}{from}{order}", offset, limit);
        return new Page(request.Name!, columns, rows, total, fields.Length, offset, request.ColumnOffset);
    }
}
