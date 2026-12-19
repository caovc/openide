using System.Globalization;
using System.Text.Json;
using System.Text.Json.Serialization;
using static OpenIDE.Sas.Program;

namespace OpenIDE.Sas;

internal sealed record Request(long Id, string Op, string? Code, string? Name, string? Query,
    int Offset = 0, int Limit = 100, int ColumnOffset = 0, int ColumnLimit = 30,
    int SortColumn = 0, bool Descending = false, SortKey[]? SortKeys = null, ColumnFilter[]? Filters = null,
    bool Html = false, int ValueColumn = 0, string? ValueSearch = null, ColumnGuard[]? ColumnGuards = null,
    PinRequest[]? PinColumns = null);

internal sealed record PinRequest(int Column, Variable Field);
internal sealed record PinValues(int Column, Variable Field, string?[] Values);

internal sealed record ColumnGuard(int Column, string Name, string Type, string? Format = null, bool Nested = false,
    bool Paused = false);
internal sealed record SortKey(int Column, bool Descending = false);
// Group, Or and GroupOr are the desktop fields group, or and groupOr.
// Zero group keeps a flat connector list. A positive group id is one
// parenthesized run.
internal sealed record ColumnFilter(int Column, string Op, string? Value = null, string? Upper = null, string[]? Values = null,
    int Group = 0, bool Or = false, bool GroupOr = false);

internal sealed record DataSet(string Name, string Type, string Summary, long Rows, int Columns,
    bool Table = true, bool Widget = false);
internal sealed record Page(string Name, Variable[] Columns, List<string?[]> Rows,
    long Total, int TotalColumns, int Offset, int ColumnOffset, int[]? RejectedColumns = null,
    long? SourceTotal = null, int QueryVersion = 0, int? PinVersion = null, PinValues[]? PinColumns = null);

internal sealed record Reply(long Id, bool Ok = true, string? Error = null, string? Output = null,
    string? Log = null, List<DataSet>? Objects = null, Page? Table = null, string[]? Plots = null,
    List<Library>? Libraries = null, Variable[]? Schema = null, string? Widget = null,
    string[]? Values = null, bool? MoreValues = null);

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
                if (reply.Table is { PinVersion: not null } page && json.Length + output.NewLine.Length > 16 * 1024 * 1024)
                    json = JsonSerializer.Serialize(reply with { Table = page with { PinVersion = null, PinColumns = null } }, Wire);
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
        if (request.Op == "columnValues") return ReadColumnValues(workspace, request);
        if (request.Op == "schema")
            return new Reply(request.Id, Schema: Catalog.Variables(workspace, DataSetName(request.Name), VariableDetails.Required));
        if (request.Op == "inspect")
        {
            var fields = Catalog.Variables(workspace, DataSetName(request.Name), VariableDetails.Basic);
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

    private static InvalidDataException InvalidTableRequest() =>
        new(Message("Invalid SAS page, sort column or filter.", "SAS 分页、排序列或筛选条件无效。"));

    private static string OrderBy(Variable[] fields, Request request)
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

    private const int MaxChoices = 100;

    private static bool ValidText(string? text) => text is null || (text.Length <= 512 && !text.Any(char.IsControl));

    private static string FilterLiteral(Variable field, string value)
    {
        if (field.Type == "character") return Literal(value);
        if (SasTemporal.TryParse(field.Format, value, out var secondsOrDays))
            return secondsOrDays.ToString(CultureInfo.InvariantCulture);
        const NumberStyles styles = NumberStyles.AllowDecimalPoint | NumberStyles.AllowExponent | NumberStyles.AllowLeadingSign;
        if (!double.TryParse(value.Trim(' '), styles, CultureInfo.InvariantCulture, out var number) || !double.IsFinite(number))
            throw new InvalidDataException(Message(
                $"Column {field.Name} needs a finite number in the SAS filter.",
                $"列 {field.Name} 的 SAS 数值筛选需要有限数值。"));
        // Emit a canonical numeric token. No part of the original expression is copied into SQL.
        return number.ToString("R", CultureInfo.InvariantCulture);
    }

    private static string Predicate(Variable field, string op, string value, string? upper = null, string[]? values = null)
    {
        var name = Identifier(field.Name);
        var present = $"missing({name})=0";
        if (op == "missing") return $"missing({name})=1";
        if (op == "present") return present;
        if (op is "in" or "not_in")
        {
            if (values is not { Length: >= 1 and <= MaxChoices }) throw InvalidTableRequest();
            var items = string.Join(", ", values.Select(item => FilterLiteral(field, item)));
            var membership = op == "in" ? "in" : "not in";
            return $"({present} and {name} {membership} ({items}))";
        }
        if (op == "between")
        {
            if (value.Length == 0 || string.IsNullOrEmpty(upper)) throw InvalidTableRequest();
            var lowerToken = FilterLiteral(field, value);
            var upperToken = FilterLiteral(field, upper ?? "");
            // Character order is SAS's. Only numeric and temporal bounds have
            // a local order, so an inverted range must not become an empty page.
            if (field.Type != "character" &&
                double.Parse(lowerToken, CultureInfo.InvariantCulture) > double.Parse(upperToken, CultureInfo.InvariantCulture))
                throw new InvalidDataException(Message(
                    $"Column {field.Name} has a reversed SAS range.",
                    $"列 {field.Name} 的 SAS 区间上下界颠倒。"));
            return $"({present} and {name} >= {lowerToken} and {name} <= {upperToken})";
        }
        if (op is "contains" or "not_contains" or "starts" or "ends")
        {
            if (value.Length == 0) return op == "not_contains" ? "0=1" : present;
            var text = field.Type == "numeric" ? SasTemporal.SearchText(field.Format, name) : name;
            var needle = Literal(value);
            if (op == "ends")
            {
                // SAS character columns are space-padded. Measure the content
                // before taking the suffix and keep %, _ and & literal.
                var size = $"lengthc({needle})";
                return $"({present} and lengthn({text}) >= {size} and " +
                    $"upcase(substrn({text},lengthn({text})-{size}+1,{size}))=upcase({needle}))";
            }
            var match = op switch { "starts" => "=1", "not_contains" => "=0", _ => ">0" };
            return $"({present} and index(upcase({text}),upcase({needle})){match})";
        }
        var comparison = op switch
        {
            "eq" => "=", "ne" => "<>", "gt" => ">", "ge" => ">=", "lt" => "<", "le" => "<=",
            _ => throw InvalidTableRequest()
        };
        return $"({present} and {name} {comparison} {FilterLiteral(field, value)})";
    }

    // Same group id is one parenthesized run. or inside that run is its
    // connector. groupOr joins the run to the previous clause. An ungrouped
    // filter uses or for that join. A flat list adds no group parentheses,
    // so SQL AND binds before OR. The global search and an extra predicate
    // AND the whole expression, matching the R session's later row mask.
    private static string Where(Variable[] fields, Request request, string? extra = null)
    {
        if (request.Filters is { Length: > 8 } || !ValidText(request.Query)) throw InvalidTableRequest();
        var filters = request.Filters ?? [];
        var predicates = new string[filters.Length];
        for (var i = 0; i < filters.Length; i++)
        {
            var filter = filters[i];
            if (filter is null || filter.Column < 1 || filter.Column > fields.Length ||
                !ValidText(filter.Value) || !ValidText(filter.Upper) || filter.Values is { Length: > MaxChoices } ||
                filter.Values?.Any(item => item is null || !ValidText(item)) == true)
                throw InvalidTableRequest();
            predicates[i] = Predicate(fields[filter.Column - 1], filter.Op, filter.Value ?? "", filter.Upper, filter.Values);
        }
        var conditions = new List<string>();
        if (filters.Length > 0)
        {
            var expression = FilterExpression(filters, predicates, out var topLevelOr);
            if (topLevelOr && (!string.IsNullOrEmpty(request.Query) || extra != null))
                expression = "(" + expression + ")";
            conditions.Add(expression);
        }
        if (!string.IsNullOrEmpty(request.Query))
        {
            var matches = fields.Select(field => Predicate(field, "contains", request.Query));
            conditions.Add("(" + string.Join(" or ", matches) + ")");
        }
        if (extra != null) conditions.Add(extra);
        return conditions.Count == 0 ? "" : " where " + string.Join(" and ", conditions);
    }

    private readonly record struct FilterSpan(int Start, int End, bool Grouped, bool Or);

    // Group ids are 1 through 8, each id occurs once, and a run is contiguous.
    // Interior connectors are all AND or all OR. The first term cannot open with OR.
    private static List<FilterSpan> FilterSpans(ColumnFilter[] filters)
    {
        var spans = new List<FilterSpan>();
        var seen = new HashSet<int>();
        for (var i = 0; i < filters.Length;)
        {
            var filter = filters[i] ?? throw InvalidTableRequest();
            if (filter.Group is < 0 or > 8) throw InvalidTableRequest();
            if (filter.Group == 0)
            {
                if (filter.GroupOr || (spans.Count == 0 && filter.Or)) throw InvalidTableRequest();
                spans.Add(new FilterSpan(i, i + 1, false, filter.Or));
                i++;
                continue;
            }
            if (!seen.Add(filter.Group)) throw InvalidTableRequest();
            var j = i;
            while (j + 1 < filters.Length && filters[j + 1]?.Group == filter.Group) j++;
            if (filter.Or || (spans.Count == 0 && filter.GroupOr)) throw InvalidTableRequest();
            if (j > i)
            {
                var want = filters[i + 1]?.Or ?? throw InvalidTableRequest();
                for (var k = i + 1; k <= j; k++)
                    if (filters[k] is not { } member || member.Or != want) throw InvalidTableRequest();
            }
            for (var k = i; k <= j; k++)
                if (filters[k] is not { } member || member.GroupOr != filter.GroupOr) throw InvalidTableRequest();
            spans.Add(new FilterSpan(i, j + 1, true, filter.GroupOr));
            i = j + 1;
        }
        return spans;
    }

    private static string FilterExpression(ColumnFilter[] filters, string[] predicates, out bool topLevelOr)
    {
        var spans = FilterSpans(filters);
        topLevelOr = false;
        var parts = new List<string>(spans.Count * 2);
        foreach (var span in spans)
        {
            if (parts.Count > 0)
            {
                if (span.Or) topLevelOr = true;
                parts.Add(span.Or ? "or" : "and");
            }
            var clause = new System.Text.StringBuilder();
            if (span.Grouped) clause.Append('(');
            for (var j = span.Start; j < span.End; j++)
            {
                if (j > span.Start) clause.Append(filters[j]!.Or ? " or " : " and ");
                clause.Append(predicates[j]);
            }
            if (span.Grouped) clause.Append(')');
            parts.Add(clause.ToString());
        }
        return string.Join(" ", parts);
    }

    private static Reply ReadColumnValues(IWorkspace workspace, Request request)
    {
        if (request.ValueColumn < 1 || !ValidText(request.ValueSearch)) throw InvalidTableRequest();
        var table = DataSetName(request.Name);
        var fields = Catalog.Variables(workspace, table, VariableDetails.Optional);
        if (request.ValueColumn > fields.Length) throw InvalidTableRequest();
        var field = fields[request.ValueColumn - 1];
        var name = Identifier(field.Name);
        var filter = Predicate(field, "contains", request.ValueSearch ?? "");
        var where = Where(fields, request, filter);
        // A numeric expression avoids OLE DB converting formatted SAS numbers
        // to localized dates or rounding them to the display precision.
        var projection = field.Type == "numeric" ? $"({name} + 0)" : name;
        var sql = $"select distinct {projection} from {table.Library}.{Identifier(table.Member)}{where} order by 1";
        var rows = workspace.Query(sql, 0, MaxChoices + 1);
        var values = new List<string>();
        var more = rows.Count > MaxChoices;
        foreach (var row in rows)
        {
            if (values.Count == MaxChoices) break;
            if (row is not [string value] || value.AsSpan().Trim(' ').IsEmpty || !ValidText(value))
            {
                more = true;
                continue;
            }
            if (field.Type == "numeric")
            {
                if (!double.TryParse(value, NumberStyles.Float, CultureInfo.InvariantCulture, out var number) || !double.IsFinite(number))
                {
                    more = true;
                    continue;
                }
                value = SasTemporal.Choice(field.Format, number);
            }
            values.Add(value);
        }
        return new Reply(request.Id, Values: values.ToArray(), MoreValues: more);
    }

    // An ordinal can refer to a different variable after a program recreates
    // the table. Resolve against the complete current dictionary, never SQL
    // identifiers supplied by the caller. A changed date format matters too.
    private static int[]? RejectedColumns(Variable[] fields, Request request)
    {
        if (request.ColumnGuards is not { } guards) return null;
        if (guards.Length is < 1 or > 12 || request.Filters is { Length: > 8 } ||
            request.SortKeys is { Length: > 3 }) throw InvalidTableRequest();
        var required = new HashSet<int>();
        if (request.SortColumn != 0) required.Add(request.SortColumn);
        foreach (var key in request.SortKeys ?? []) required.Add(key?.Column ?? throw InvalidTableRequest());
        foreach (var filter in request.Filters ?? []) required.Add(filter?.Column ?? throw InvalidTableRequest());
        var rejected = new List<int>();
        var seen = new HashSet<int>();
        foreach (var guard in guards)
        {
            if (guard is null || guard.Column <= 0 || !seen.Add(guard.Column)) throw InvalidTableRequest();
            if (guard.Paused ? required.Contains(guard.Column) : !required.Remove(guard.Column))
                throw InvalidTableRequest();
            var field = guard.Column <= fields.Length ? fields[guard.Column - 1] : null;
            if (field is null || field.Ambiguous == true || guard.Nested ||
                !string.Equals(field.Name, guard.Name, StringComparison.OrdinalIgnoreCase) ||
                field.Type != guard.Type || field.Format != (guard.Format ?? ""))
                rejected.Add(guard.Column);
        }
        if (required.Count > 0) throw InvalidTableRequest();
        return rejected.Count > 0 ? rejected.ToArray() : null;
    }

    // Read pinned references with the ordinary SELECT. A second query
    // cannot safely reconstruct the same order in a changing workspace.
    private static PinRequest[] Pins(Variable[] fields, Request request, int width, int limit)
    {
        if (request.PinColumns is not { Length: > 0 } requested) return [];
        if (requested.Length > 32) throw InvalidTableRequest();
        var seen = new HashSet<int>();
        var valid = new List<PinRequest>();
        var capacity = Math.Min(100, 25000 / Math.Max(1, limit)) - width;
        long budget = 1024 * 1024;
        foreach (var pin in requested)
        {
            if (pin is null || pin.Field is null || pin.Column <= 0 || !seen.Add(pin.Column))
                throw InvalidTableRequest();
            if (valid.Count >= capacity || pin.Column > fields.Length ||
                pin.Column > request.ColumnOffset && pin.Column <= request.ColumnOffset + width) continue;
            var current = fields[pin.Column - 1];
            if (current.Ambiguous == true || current != pin.Field) continue;
            var expected = (long)limit * Math.Max(32, current.Length);
            if (expected > budget) continue;
            budget -= expected;
            valid.Add(new PinRequest(pin.Column, current));
        }
        return valid.ToArray();
    }

    private static PinValues[]? SplitPins(PinRequest[] pins, int width, List<string?[]> rows)
    {
        if (pins.Length == 0) return null;
        if (rows.Any(row => row.Length != width + pins.Length)) throw InvalidTableRequest();
        var budget = 1024 * 1024 - 2;
        var result = new List<PinValues>();
        for (var i = 0; i < pins.Length; i++)
        {
            var cells = rows.Select(row => row[width + i]).ToArray();
            if (cells.Sum(value => (long)(value?.Length ?? 0)) > budget) continue;
            var item = new PinValues(pins[i].Column, pins[i].Field, cells);
            var bytes = JsonSerializer.Serialize(item, Wire).Length + 1;
            if (bytes > budget) continue;
            budget -= bytes;
            result.Add(item);
        }
        for (var i = 0; i < rows.Count; i++) rows[i] = rows[i][..width];
        return result.Count > 0 ? result.ToArray() : null;
    }

    private static Page ReadTable(IWorkspace workspace, Request request)
    {
        var table = DataSetName(request.Name);
        var fields = Catalog.Variables(workspace, table, VariableDetails.Optional);
        var rejected = RejectedColumns(fields, request);
        if (rejected != null)
            request = request with { Offset = 0, ColumnOffset = 0, SortColumn = 0, Descending = false,
                SortKeys = null, Filters = null };
        if (request.Offset < 0 || request.Limit is < 1 or > 500 ||
            request.ColumnOffset < 0 || request.ColumnOffset >= fields.Length ||
            request.ColumnLimit is < 1 or > 100)
            throw InvalidTableRequest();

        // Resolve all ordinals against the full schema before selecting visible columns.
        var order = OrderBy(fields, request);
        var where = Where(fields, request);
        var from = $" from {table.Library}.{Identifier(table.Member)}" + where;
        var count = workspace.Query("select count(*)" + from, 0, 1);
        var total = long.Parse(count.Single()[0]!, CultureInfo.InvariantCulture);
        var columns = fields.Skip(request.ColumnOffset).Take(request.ColumnLimit).ToArray();
        // A user can replace the data set between page requests. Keep even an
        // empty trailing page within the dimensions advertised to the desktop.
        var offset = (int)Math.Min(request.Offset, total);
        var limit = (int)Math.Min(request.Limit, total - offset);
        var pins = rejected == null ? Pins(fields, request, columns.Length, limit) : [];
        var selected = pins.Length == 0 ? columns : columns.Concat(pins.Select(pin => pin.Field)).ToArray();
        var select = string.Join(", ", selected.Select(c => Identifier(c.Name)));
        var rows = limit == 0 ? [] : workspace.Query($"select {select}{from}{order}", offset, limit);
        // SAS treats a blank character value as missing. COM may already have
        // stripped all ASCII padding, leaving an empty string in its place.
        foreach (var row in rows)
        {
            for (var i = 0; i < Math.Min(row.Length, selected.Length); i++)
                if (selected[i].Type == "character" && row[i] is string value && value.AsSpan().Trim(' ').IsEmpty)
                    row[i] = null;
        }
        // COUNT(*) on filtered rows tells us nothing about the unfiltered
        // view. Avoid an additional full scan or stale catalog estimates.
        return new Page(request.Name!, columns, rows, total, fields.Length, offset, request.ColumnOffset, rejected,
            SourceTotal: where.Length == 0 ? total : null, QueryVersion: 1, PinVersion: 1,
            PinColumns: SplitPins(pins, columns.Length, rows));
    }
}
