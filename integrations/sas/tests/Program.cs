using OpenIDE.Sas;
using System.Text.Json;

static void Check(bool success, string description)
{
    if (!success) throw new InvalidDataException(description);
}

const string script = """
    {"op":"execute","id":1,"code":"data a;"}
    {"op":"start","id":2}
    {"op":"execute","id":3,"code":"data work.sales; run;"}
    {"op":"inspect","id":4,"name":"work.sales"}
    {"op":"table","id":5,"name":"work.sales","offset":1,"limit":2,"columnOffset":1,"columnLimit":1,"sortColumn":1,"descending":true,"query":"O'Brien & %"}
    {"op":"table","id":6,"name":"work.sales","sortColumn":3}
    {"op":"table","id":7,"name":"work.sales","offset":50}
    {"op":"bogus","id":8}
    {"op":"execute","id":9,"code":"bad","html":true}
    {"op":"objects","id":10}
    {"op":"stop","id":11}
    {"op":"start","id":12}
    """;
var workspace = new FakeWorkspace();
using var writer = new StringWriter();
Session.Run(new StringReader(script), writer, () => workspace);
var responses = writer.ToString().Split('\n', StringSplitOptions.RemoveEmptyEntries)
    .Select(line => JsonSerializer.Deserialize<Reply>(line, JsonSerializerOptions.Web)!)
    .ToDictionary(reply => reply.Id);
Check(!responses[1].Ok && responses[2].Objects is [{ Name: "SASHELP.CLASS" }], "Session must be started before executing.");
Check(responses[3] is { Ok: true, Log: "NOTE", Output: "listing", Objects.Count: 2 }, "Submit and refresh.");
Check(responses[4].Output == "Price\tnumeric\nCustomer\tcharacter", "Variable inspector.");
var page = responses[5].Table!;
Check(page is { Total: 3, TotalColumns: 2, Offset: 1, ColumnOffset: 1 }, "Page metadata.");
Check(page.Columns is [{ Name: "Customer" }] && page.Rows is [["O'Brien"], [null]], "Nulls and column page.");
Check(workspace.Fetch is { Offset: 1, Limit: 2 }, "Push down pagination.");
var sql = workspace.Fetch.Sql;
Check(sql.StartsWith("select 'Customer'n from WORK.'sales'n where ") &&
      sql.Contains("upcase('O''Brien & %')") && sql.Contains("put('Price'n,best32.)") &&
      sql.EndsWith("order by missing('Price'n) asc, 'Price'n desc"), "SQL literal quoting and one-based sorting on a hidden column.");
Check(!responses[6].Ok && !responses[8].Ok, "Bad query recovery.");
Check(responses[7].Table is { Offset: 3, Total: 3, Rows.Count: 0 }, "An expired page stays within bounds.");
Check(responses[9] is { Ok: false, Error: "error", Log: "ERROR" }, "Failed submissions retain log.");
Check(workspace.HtmlRequests is [false, true], "HTML reports require explicit opt-in.");
Check(responses[10].Objects is [{ Name: "WORK.SALES", Table: true }, { Name: "SASHELP.CLASS" }], "Session persists after an error.");
Check(workspace.Disposed && responses[11].Ok && responses.Count == 11, "Stop closes the session and ends input.");
Console.WriteLine("PASS session protocol and data viewer queries");

foreach (var id in new[] { 2, 3, 9, 10 })
    Check(responses[id].Libraries is [
        { Name: "WORK", Engine: "V9", Path: "/work" }, { Name: "ARCHIVE" },
        { Name: "SASHELP", Path: "/common | /local" }
    ], "Start, execute and refresh all expose assigned and empty libraries.");
Check(workspace.SampleQueries == 1, "Reuse the bounded SASHELP sample index during the session.");
var schemaWorkspace = new FakeWorkspace();
using var schemaWriter = new StringWriter();
Session.Run(new StringReader("""
    {"op":"start","id":1}
    {"op":"schema","id":2,"name":"1bad.sales"}
    {"op":"schema","id":3,"name":"work.bad\nname"}
    {"op":"schema","id":4,"name":"work.  "}
    {"op":"schema","id":5,"name":"work"}
    {"op":"schema","id":6,"name":"work.O'Brien & Co"}
    """), schemaWriter, () => schemaWorkspace);
var schemas = schemaWriter.ToString().Split('\n', StringSplitOptions.RemoveEmptyEntries)
    .Select(line => JsonSerializer.Deserialize<Reply>(line, JsonSerializerOptions.Web)!).ToArray();
Check(schemas.Skip(1).Take(4).All(response => !response.Ok), "Reject malformed library and member names.");
Check(schemaWorkspace.SchemaQueries == 1 && schemaWorkspace.SchemaSql.Contains("libname='WORK'") &&
      schemaWorkspace.SchemaSql.EndsWith("upcase('O''Brien & Co') order by varnum"), "Quote the member as data.");
Check(schemas[5].Schema is [
    { Name: "Price", Type: "numeric", Label: "Price per unit", Length: 8, Format: "DOLLAR10.2" },
    { Name: "Customer", Type: "character", Label: "", Length: 24, Format: "" }
], "SAS variables in physical order, including labels, lengths and formats.");
Console.WriteLine("PASS library catalog, SASHELP samples and variable metadata");

var eof = new FakeWorkspace();
Session.Run(new StringReader("{\"id\":1,\"op\":\"start\"}"), TextWriter.Null, () => eof);
Check(eof.Disposed, "EOF also closes the workspace.");
Console.WriteLine("PASS disconnect cleanup");
OutputTests.Run();
OdsTests.Run();

// Request only the second column. Sorting and filtering must still use the full schema.
static (Reply Reply, FakeWorkspace Workspace) Table(object options)
{
    var message = JsonSerializer.SerializeToNode(options, JsonSerializerOptions.Web)!.AsObject();
    message["op"] = "table";
    message["id"] = 2;
    message["name"] = "work.sales";
    message["columnOffset"] = 1;
    message["columnLimit"] = 1;
    var input = "{\"op\":\"start\",\"id\":1}\n" + message.ToJsonString();
    var workspace = new FakeWorkspace(wide: true);
    using var output = new StringWriter();
    Session.Run(new StringReader(input), output, () => workspace);
    var line = output.ToString().Split('\n', StringSplitOptions.RemoveEmptyEntries)[1];
    return (JsonSerializer.Deserialize<Reply>(line, JsonSerializerOptions.Web)!, workspace);
}

var (filtered, source) = Table(new {
    refresh = true, query = "S&M", sortColumn = 1,
    sortKeys = new[] { new SortKey(2, true), new SortKey(3), new SortKey(4, true) },
    filters = new[] {
        new ColumnFilter(1, "ge", " +1.25E1 "), new ColumnFilter(1, "lt", "30"),
        new ColumnFilter(2, "contains", "O'Brien & %"), new ColumnFilter(2, "ne", "x'; %let a=1; '"),
        new ColumnFilter(3, "eq", "abc"), new ColumnFilter(3, "gt", "A"),
        new ColumnFilter(4, "missing"), new ColumnFilter(5, "present")
    }
});
Check(filtered is { Id: 2, Ok: true, Table.Total: 3, Table.Columns: [{ Name: "Customer" }] }, "Full table query.");
const string order = " order by missing('Price'n) asc, 'Price'n asc, missing('Customer'n) asc, 'Customer'n desc, " +
                     "missing('O''Neil'n) asc, 'O''Neil'n asc, missing('Time'n) asc, 'Time'n desc";
var from = source.CountSql["select count(*)".Length..];
Check(source.Fetch.Sql == "select 'Customer'n" + from + order, "Page and count predicates match. Mixed directions and nulls last.");
Check(from.StartsWith(" from WORK.'sales'n where (missing('Price'n)=0 and 'Price'n >= 12.5) and " +
    "(missing('Price'n)=0 and 'Price'n < 30) and (missing('Customer'n)=0 and index(upcase('Customer'n),upcase('O''Brien & %'))>0) and " +
    "(missing('Customer'n)=0 and 'Customer'n <> 'x''; %let a=1; ''') and (missing('O''Neil'n)=0 and 'O''Neil'n = 'abc') and " +
    "(missing('O''Neil'n)=0 and 'O''Neil'n > 'A') and missing('Time'n)=1 and missing('Region'n)=0 and " +
    "((missing('Price'n)=0 and index(upcase(strip(put('Price'n,best32.))),upcase('S&M'))>0) or ") &&
    from.EndsWith("(missing('Region'n)=0 and index(upcase('Region'n),upcase('S&M'))>0))"),
    "AND across columns and numeric bounds, literal quoting, OR across the full-text search.");
var limits = Table(new { filters = new object[] {
    new { column = 1, op = "le", value = "-.25" }, new { column = 2, op = "contains" }
} });
Check(limits.Workspace.CountSql.EndsWith("where (missing('Price'n)=0 and 'Price'n <= -0.25) and missing('Customer'n)=0"),
    "An empty substring matches all nonmissing values.");
Console.WriteLine("PASS multi-column sort and typed filters");

static void Reject(object options)
{
    var (reply, workspace) = Table(options);
    Check(reply is { Ok: false, Id: 2, Error.Length: > 0 } && workspace.CountSql == "" && workspace.Fetch.Sql == null,
        "Malformed table request reached a data query: " + JsonSerializer.Serialize(options));
}
Reject(new { sortColumn = -1 });
Reject(new { sortKeys = new[] { new SortKey(1) } });
Reject(new { sortColumn = 1, sortKeys = new[] { new SortKey(1) } });
Reject(new { sortColumn = 1, sortKeys = new[] { new SortKey(2), new SortKey(2) } });
Reject(new { sortColumn = 1, sortKeys = new[] { new SortKey(0) } });
Reject(new { sortColumn = 1, sortKeys = new[] { new SortKey(6) } });
Reject(new { sortColumn = 1, sortKeys = new[] { new SortKey(2), new SortKey(3), new SortKey(4), new SortKey(5) } });
Reject(new { sortColumn = 1, sortKeys = new[] { new { column = 2, descending = "yes" } } });
Reject(new { filters = Enumerable.Repeat(new ColumnFilter(1, "present"), 9) });
Reject(new { filters = new object?[] { null } });
Reject(new { filters = new[] { new { column = "2", op = "present" } } });
Reject(new { filters = new[] { new { column = 1, op = "eq", value = 5 } } });
foreach (var bad in new[] {
    new ColumnFilter(0, "present"), new ColumnFilter(6, "eq", "abc"), new ColumnFilter(2, "EQ", "x"),
    new ColumnFilter(2, "like", "x"), new ColumnFilter(2, "eq or", "x"),
    new ColumnFilter(2, "contains", new string('x', 513)), new ColumnFilter(2, "missing", "bad\nvalue")
}) Reject(new { filters = new[] { bad } });
foreach (var value in new[] { "", ".", "-Inf", "NaN", "1e999", "1,234", "1=1", "42; run;", "1\0" })
    Reject(new { filters = new[] { new ColumnFilter(1, "ge", value) } });
Console.WriteLine("PASS malformed sort keys and unsafe filter rejection");

sealed class FakeWorkspace(bool wide = false) : IWorkspace
{
    private bool hasTable;
    public bool Disposed { get; private set; }
    public string CountSql { get; private set; } = "";
    public int SampleQueries { get; private set; }
    public List<bool> HtmlRequests { get; } = [];
    public int SchemaQueries { get; private set; }
    public string SchemaSql { get; private set; } = "";
    public (string Sql, int Offset, int Limit) Fetch { get; private set; }

    public Reply Submit(long id, string code, bool html)
    {
        HtmlRequests.Add(html);
        if (code == "bad") return new Reply(id, false, "error", Log: "ERROR");
        if (code != "data work.sales; run;") throw new InvalidDataException();
        hasTable = true;
        return new Reply(id, true, Log: "NOTE", Output: "listing");
    }

    public List<string?[]> Query(string sql, int offset, int limit)
    {
        if (sql.Contains("sashelp.vlibnam"))
            return [["ARCHIVE", "V9", "/archive"], ["SASHELP", "V9", "/common"],
                ["SASHELP", "V9", "/local"], ["WORK", "V9", "/work"]];
        if (sql.Contains("where libname='SASHELP' and memtype='DATA'"))
        {
            SampleQueries++;
            if (limit != 100) throw new InvalidDataException("Unbounded sample query.");
            return [["SASHELP", "CLASS", "DATA", "Student data", "19", "5"]];
        }
        if (sql.Contains("sashelp.vtable"))
            return hasTable ? [["WORK", "SALES", "DATA", "", "3", "2"]] : [];
        if (sql.Contains("label, length, format from sashelp.vcolumn"))
        {
            SchemaQueries++;
            SchemaSql = sql;
            return [["Price", "num", "Price per unit", "8", "DOLLAR10.2"], ["Customer", "char", null, "24", null]];
        }
        if (sql.Contains("sashelp.vcolumn"))
            return wide
                ? [["Price", "num"], ["Customer", "char"], ["O'Neil", "char"], ["Time", "num"], ["Region", "char"]]
                : [["Price", "num"], ["Customer", "char"]];
        if (sql.StartsWith("select count(*)"))
        {
            CountSql = sql;
            return [["3"]];
        }
        Fetch = (sql, offset, limit);
        return [["O'Brien"], [null]];
    }

    public void Dispose() => Disposed = true;
}
