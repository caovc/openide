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
    {"op":"execute","id":9,"code":"bad"}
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
Check(!responses[1].Ok && responses[2].Objects?.Count == 0, "Session must be started before executing.");
Check(responses[3] is { Ok: true, Log: "NOTE", Output: "listing", Objects.Count: 1 }, "Submit and refresh.");
Check(responses[4].Output == "Price\tnumeric\nCustomer\tcharacter", "Variable inspector.");
var page = responses[5].Table!;
Check(page is { Total: 3, TotalColumns: 2, Offset: 1, ColumnOffset: 1 }, "Page metadata.");
Check(page.Columns is [{ Name: "Customer" }] && page.Rows is [["O'Brien"], [null]], "Nulls and column page.");
Check(workspace.Fetch is { Offset: 1, Limit: 2 }, "Push down pagination.");
var sql = workspace.Fetch.Sql;
Check(sql.StartsWith("select 'Customer'n from WORK.'sales'n where ") &&
      sql.Contains("upcase('O''Brien & %')") && sql.Contains("put('Price'n,best32.)") &&
      sql.EndsWith("order by 'Price'n desc"), "SQL literal quoting and one-based sorting on a hidden column.");
Check(!responses[6].Ok && !responses[8].Ok, "Bad query recovery.");
Check(responses[7].Table is { Offset: 3, Total: 3, Rows.Count: 0 }, "An expired page stays within bounds.");
Check(responses[9] is { Ok: false, Error: "error", Log: "ERROR" }, "Failed submissions retain log.");
Check(responses[10].Objects is [{ Name: "WORK.SALES", Table: true }], "Session persists after an error.");
Check(workspace.Disposed && responses[11].Ok && responses.Count == 11, "Stop closes the session and ends input.");
Console.WriteLine("PASS session protocol and data viewer queries");

var eof = new FakeWorkspace();
Session.Run(new StringReader("{\"id\":1,\"op\":\"start\"}"), TextWriter.Null, () => eof);
Check(eof.Disposed, "EOF also closes the workspace.");
Console.WriteLine("PASS disconnect cleanup");

sealed class FakeWorkspace : IWorkspace
{
    private bool hasTable;
    public bool Disposed { get; private set; }
    public (string Sql, int Offset, int Limit) Fetch { get; private set; }

    public Reply Submit(long id, string code)
    {
        if (code == "bad") return new Reply(id, false, "error", Log: "ERROR");
        if (code != "data work.sales; run;") throw new InvalidDataException();
        hasTable = true;
        return new Reply(id, true, Log: "NOTE", Output: "listing");
    }

    public List<string?[]> Query(string sql, int offset, int limit)
    {
        if (sql.Contains("sashelp.vtable"))
            return hasTable ? [["WORK", "SALES", "DATA", "", "3", "2"]] : [];
        if (sql.Contains("sashelp.vcolumn")) return [["Price", "num"], ["Customer", "char"]];
        if (sql.StartsWith("select count(*)")) return [["3"]];
        Fetch = (sql, offset, limit);
        return [["O'Brien"], [null]];
    }

    public void Dispose() => Disposed = true;
}
