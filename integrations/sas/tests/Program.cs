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
Check(page.Columns is [{ Name: "Customer", Type: "character", Label: "", Length: 24, Format: "" }] &&
    page.Rows is [["O'Brien"], [null]], "Nulls and column page.");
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
Check(responses[7].Table!.Columns.SequenceEqual(schemas[5].Schema!), "An empty page still has the full SAS variable metadata.");
Console.WriteLine("PASS library catalog, SASHELP samples and variable metadata");

var eof = new FakeWorkspace();
Session.Run(new StringReader("{\"id\":1,\"op\":\"start\"}"), TextWriter.Null, () => eof);
Check(eof.Disposed, "EOF also closes the workspace.");
Console.WriteLine("PASS disconnect cleanup");
OutputTests.Run();
OdsTests.Run();
ColumnValueTests.Run();

// Default to just the second column. Sorting and filtering use the full schema.
static (Reply Reply, FakeWorkspace Workspace) Table(object options, FakeWorkspace? workspace = null)
{
    var message = JsonSerializer.SerializeToNode(options, JsonSerializerOptions.Web)!.AsObject();
    message["op"] = "table";
    message["id"] = 2;
    message["name"] ??= "work.sales";
    message["columnOffset"] ??= 1;
    message["columnLimit"] ??= 1;
    var input = "{\"op\":\"start\",\"id\":1}\n" + message.ToJsonString();
    workspace ??= new FakeWorkspace(wide: true);
    using var output = new StringWriter();
    Session.Run(new StringReader(input), output, () => workspace);
    var line = output.ToString().Split('\n', StringSplitOptions.RemoveEmptyEntries)[1];
    return (JsonSerializer.Deserialize<Reply>(line, JsonSerializerOptions.Web)!, workspace);
}

var (slice, large) = Table(new {
    name = "work.O'Brien &m %test", columnOffset = 2, columnLimit = 2, offset = 999998, limit = 2, sortColumn = 1
}, new FakeWorkspace(wide: true) { TotalRows = 1000000, PageRows = [["Marie", "12345"], ["张", null]] });
Check(slice is { Ok: true, Table: { Total: 1000000, SourceTotal: 1000000, Offset: 999998, TotalColumns: 5, ColumnOffset: 2,
    Columns: [
        { Name: "O'Neil", Type: "character", Label: "姓名 &m %put 'label'", Length: 30, Format: "$CHAR30." },
        { Name: "Time", Type: "numeric", Label: "Timestamp", Length: 8, Format: "DATETIME20." }
    ], Rows: [["Marie", "12345"], ["张", null]] } }, "Visible headers must match the requested slice and returned cells.");
Check(large is { SchemaQueries: 1, BasicQueries: 0, CountQueries: 1, DataQueries: 1, Fetch: { Offset: 999998, Limit: 2 } } &&
    large.SchemaSql.EndsWith("upcase('O''Brien &m %test') order by varnum") &&
    large.Fetch.Sql == "select 'O''Neil'n, 'Time'n from WORK.'O''Brien &m %test'n order by missing('Price'n) asc, 'Price'n asc" &&
    large.CountSql == "select count(*) from WORK.'O''Brien &m %test'n",
    "One metadata query per page. Only validated names belong in SQL, never labels or formats.");
var (basic, limited) = Table(new { sortColumn = 1 }, new FakeWorkspace { DetailsUnavailable = true });
Check(basic is { Ok: true, Table.Columns: [{ Name: "Customer", Type: "character", Label: "", Length: 0, Format: "" }] } &&
    limited is { SchemaQueries: 1, BasicQueries: 1, CountQueries: 1, DataQueries: 1 },
    "An unavailable metadata projection may retry only the dictionary read.");
var (failed, inaccessible) = Table(new { }, new FakeWorkspace { DetailsUnavailable = true, BasicUnavailable = true });
Check(!failed.Ok && inaccessible is { BasicQueries: 1, CountQueries: 0, DataQueries: 0 },
    "Do not guess ordinals or fetch records when the names and types cannot be read.");
Console.WriteLine("PASS SAS page metadata, column offsets, bounded reads and dictionary fallback");

var pricePin = new PinRequest(1, new Variable("Price", "numeric", "Price per unit", 8, "DOLLAR10.2"));
var regionPin = new PinRequest(5, new Variable("Region", "character", "", 8, ""));
var (pinned, projected) = Table(new { pinColumns = new[] { regionPin, pricePin }, sortColumn = 1, descending = true },
    new FakeWorkspace(wide: true) { TotalRows = 2, PageRows = [["Amy", "West", "9"], ["Léa", "  ", "1"]] });
Check(pinned is { Ok: true, Table: { PinVersion: 1, ColumnOffset: 1, Columns: [{ Name: "Customer" }],
    Rows: [["Amy"], ["Léa"]], PinColumns: [
        { Column: 5, Field.Name: "Region", Values: ["West", null] },
        { Column: 1, Field.Name: "Price", Values: ["9", "1"] }
    ] } } && projected is { CountQueries: 1, DataQueries: 1, SchemaQueries: 1 } &&
    projected.Fetch.Sql.StartsWith("select 'Customer'n, 'Region'n, 'Price'n from WORK.'sales'n") &&
    projected.Fetch.Sql.EndsWith("order by missing('Price'n) asc, 'Price'n desc"), "One sorted projection must preserve both windows and SAS missing values.");
var (moved, protectedSource) = Table(new {
    pinColumns = new[] { pricePin with { Field = pricePin.Field with { Name = "Price';run;" } }, regionPin with { Column = 2 } }
});
Check(moved is { Ok: true, Table.PinColumns: null } && protectedSource.DataQueries == 1 &&
    !protectedSource.Fetch.Sql.Contains("Price"), "Mismatched pins must not change the SELECT.");
var (bounded, _) = Table(new { pinColumns = new[] { regionPin } },
    new FakeWorkspace(wide: true) { TotalRows = 1, PageRows = [["Bob", new string('保', 200000)]] });
Check(bounded is { Ok: true, Table: { Rows: [["Bob"]], PinColumns: null } }, "Bound escaped pin payloads independently of the visible page.");
var (duplicatePins, invalid) = Table(new { pinColumns = new[] { pricePin, pricePin } });
Check(!duplicatePins.Ok && invalid.DataQueries == 0, "Duplicate reference ordinals cannot expand a query.");
var (fullWidth, _) = Table(new { columnOffset = 0, columnLimit = 100, pinColumns = new[] {
    new PinRequest(101, new Variable("V101","numeric","",8,"")) } },
    new FakeWorkspace { TotalRows = 1, VariableRows = Enumerable.Range(1, 101)
        .Select(i => new string?[] { $"V{i}", "num", "", "8", "" }).ToList(), PageRows = [new string?[100]] });
Check(fullWidth is { Ok: true, Table: { Columns.Length: 100, PinColumns: null } },
    "Additional fields must fit inside the existing 100-column budget.");
var (fullFrame, _) = Table(new { pinColumns = new[] { regionPin } },
    new FakeWorkspace(wide: true) { TotalRows = 1, PageRows = [[new string('x', 16_300_000), new string('保', 100000)]] });
Check(fullFrame is { Ok: true, Table: { Rows: [[{Length: 16_300_000}]], PinColumns: null } },
    "Drop optional pins if escaping would invalidate the primary frame.");
Console.WriteLine("PASS SAS guarded same-query column pins, stale metadata and byte limits");

var (blanks, pageSource) = Table(new { columnOffset = 2, columnLimit = 3, offset = 1, limit = 4 },
    new FakeWorkspace(wide: true) { TotalRows = 5, PageRows = [
        ["", "", "   "], [" ", "  ", null], [" \t ", "0", "\u00a0"], [" A ", null, "\r\n"]
    ] });
Check(blanks is { Ok: true, Table: { Total: 5, Offset: 1, TotalColumns: 5, ColumnOffset: 2,
    Columns: [{ Name: "O'Neil", Type: "character", Length: 30, Format: "$CHAR30." },
              { Name: "Time", Type: "numeric", Format: "DATETIME20." }, { Name: "Region", Type: "character" }],
    Rows: [[null, "", null], [null, "  ", null], [" \t ", "0", "\u00a0"], [" A ", null, "\r\n"]] } } &&
    pageSource is { SchemaQueries: 1, CountQueries: 1, DataQueries: 1, Fetch: { Offset: 1, Limit: 4 } },
    "Only empty or space-padded character cells are SAS missing values, using the visible column types.");
Console.WriteLine("PASS SAS character missing values on a mixed, horizontally paged table");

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
Check(filtered.Table is { QueryVersion: 1, SourceTotal: null } && source.CountQueries == 1, "Filtered counts must not invent a denominator or scan twice.");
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

// GRID-035: the desktop sends group, or and groupOr. Same group id is one
// parenthesized run. or inside the run is OR. groupOr joins that run to the
// previous clause. A flat list adds no group parentheses, so AND binds before OR.
const string customerIsA = "(missing('Customer'n)=0 and 'Customer'n = 'A')";
const string timeMissing = "missing('Time'n)=1";
const string priceAtMost12 = "(missing('Price'n)=0 and 'Price'n <= 12)";
static string WhereOf((Reply Reply, FakeWorkspace Workspace) result)
{
    Check(result.Reply.Ok, "Filter request failed: " + result.Reply.Error);
    var sql = result.Workspace.CountSql;
    var at = sql.IndexOf(" where ", StringComparison.Ordinal);
    Check(at >= 0 && result.Workspace.Fetch.Sql?.Contains(sql[at..]) == true, sql);
    return sql[at..];
}
var members = new ColumnFilter(2, "in", Values: ["A", "B"]);
const string memberSql = " where (missing('Customer'n)=0 and 'Customer'n in ('A', 'B'))";
Check(WhereOf(Table(new { filters = new[] { members } })) == memberSql, "Two choices must be one condition.");
Check(WhereOf(Table(new { filters = new[] { members, new ColumnFilter(1, "between", "101", "120") } })) ==
    memberSql + " and (missing('Price'n)=0 and 'Price'n >= 101 and 'Price'n <= 120)",
    "Combine choices and an inclusive range in both count and fetch.");
Check(WhereOf(Table(new { filters = new[] {
    new ColumnFilter(2, "not_in", Values: ["NA", "a,b", "O'Brien", "\"quoted\"", "50%_&name"])
} })) == " where (missing('Customer'n)=0 and 'Customer'n not in ('NA', 'a,b', 'O''Brien', '\"quoted\"', '50%_&name'))",
    "Exclusions must preserve quotes and punctuation and must not match missing cells.");
Console.WriteLine("PASS table membership, punctuation and combined numeric ranges");

var orGroup = new object[] {
    new { column = 2, op = "eq", value = "A", group = 1 },
    new { column = 4, op = "missing", group = 1, or = true }
};
Check(WhereOf(Table(new { filters = orGroup.Append(new { column = 1, op = "le", value = "12" }) })) ==
    " where (" + customerIsA + " or " + timeMissing + ") and " + priceAtMost12,
    "A group is one pair of parentheses, then AND binds outside it.");
Check(WhereOf(Table(new { filters = new object[] {
    new { column = 2, op = "eq", value = "A" },
    new { column = 4, op = "missing", or = true },
    new { column = 1, op = "le", value = "12" }
} })) == " where " + customerIsA + " or " + timeMissing + " and " + priceAtMost12,
    "Without a group, AND binds before OR and no extra parentheses are added.");
Check(WhereOf(Table(new { filters = new object[] {
    new { column = 1, op = "le", value = "12" },
    new { column = 2, op = "eq", value = "A", group = 1, groupOr = true },
    new { column = 4, op = "missing", group = 1, or = true, groupOr = true }
} })) == " where " + priceAtMost12 + " or (" + customerIsA + " or " + timeMissing + ")",
    "groupOr joins the whole group with OR.");
Check(WhereOf(Table(new { filters = new object[] {
    new { column = 2, op = "eq", value = "A", group = 1 },
    new { column = 4, op = "missing", group = 1, or = true },
    new { column = 1, op = "le", value = "12", group = 1, or = true }
} })) == " where (" + customerIsA + " or " + timeMissing + " or " + priceAtMost12 + ")",
    "Every member after the first uses the same interior OR.");
Check(WhereOf(Table(new { filters = new object[] {
    new { column = 2, op = "eq", value = "A" },
    new { column = 4, op = "missing" },
    new { column = 1, op = "le", value = "12", or = true }
} })) == " where " + customerIsA + " and " + timeMissing + " or " + priceAtMost12,
    "A flat OR starts a new clause and the preceding AND stays inside it.");
Check(WhereOf(Table(new { filters = new object[] {
    new { column = 2, op = "eq", value = "A", group = 1 },
    new { column = 4, op = "missing", group = 1 },
    new { column = 1, op = "le", value = "12", or = true }
} })) == " where (" + customerIsA + " and " + timeMissing + ") or " + priceAtMost12,
    "An AND group stays parenthesized when the next clause is OR.");
Check(WhereOf(Table(new { filters = new object[] { new { column = 2, op = "present", group = 8 } } })) ==
    " where (missing('Customer'n)=0)", "One grouped predicate is still parenthesized.");
var queried = Table(new {
    query = "S&M",
    filters = new object[] {
        new { column = 2, op = "eq", value = "A" },
        new { column = 4, op = "missing", or = true }
    }
});
Check(queried.Reply.Ok && queried.Workspace.CountSql.Contains(
    " where (" + customerIsA + " or " + timeMissing + ") and ((missing('Price'n)=0 and index(upcase(strip(put('Price'n,best32.))),upcase('S&M'))>0) or "),
    "A global search ANDs the whole OR expression: " + queried.Workspace.CountSql);
Console.WriteLine("PASS grouped SAS filters");

var price = new ColumnGuard(1, "price", "numeric", "DOLLAR10.2");
var customer = new ColumnGuard(2, "Customer", "character");
var guarded = new { sortColumn = 1, columnGuards = new[] { price, customer }, offset = 1,
    query = "check", filters = new[] { new ColumnFilter(2, "eq", "old") } };
var (matched, same) = Table(guarded);
Check(matched.Table is { Offset: 1, ColumnOffset: 1, RejectedColumns: null } &&
    same.Fetch.Sql.Contains("order by") && same.CountSql.Contains("'old'"), "Keep unchanged rules.");
foreach (var guard in new[] {
    price with { Name = "Amount" }, price with { Type = "character" },
    price with { Format = "DATE9." }, price with { Nested = true }
})
{
    var (changed, current) = Table(guarded with { columnGuards = new[] { guard, customer } });
    Check(changed.Table is { RejectedColumns: [1], Offset: 0, ColumnOffset: 0 } &&
        !current.Fetch.Sql.Contains("order by") && !current.CountSql.Contains("'old'") &&
        current.CountSql.Contains("'check'"), "An invalid rule must suspend the entire set before SQL runs.");
}
var (removed, _) = Table(new { sortColumn = 7, columnOffset = 6,
    columnGuards = new[] { new ColumnGuard(7, "removed", "numeric") } });
Check(removed.Table is { RejectedColumns: [7], ColumnOffset: 0 }, "Dropped fields reset obsolete column offsets.");
var (duplicates, _) = Table(guarded, new FakeWorkspace { VariableRows = [
    ["Price", "num", null, "8", "DOLLAR10.2"], ["Customer", "char", null, "20", null],
    ["PRICE", "num", null, "8", null]
] });
Check(duplicates.Table is { RejectedColumns: [1], Columns: [{ Ambiguous: true }] },
    "The visible column is ambiguous even if its duplicate is on another page.");
Reject(guarded with { columnGuards = new[] { price } });
Reject(guarded with { columnGuards = new[] { price, price, customer } });
Reject(guarded with { columnGuards = new[] { price, customer with { Paused = true } } });
var paused = new { columnGuards = new[] { price with { Paused = true } } };
var (pausedPage, pausedRead) = Table(paused);
Check(pausedPage.Table is { RejectedColumns: null, SourceTotal: 3 } && !pausedRead.CountSql.Contains(" where "),
    "A paused off-screen column must be checked but not applied.");
var (lostColumn, _) = Table(paused with { columnGuards = new[] { price with { Paused = true, Name = "Cost" } } });
Check(lostColumn.Table is { RejectedColumns: [1] }, "A renamed column cannot be silently resumed.");
Reject(paused with { columnGuards = new[] { price with { Paused = true }, price with { Paused = true } } });
Console.WriteLine("PASS guarded SAS refresh across changed, dropped and duplicate variables");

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
foreach (var broken in new object[] {
    new { filters = new object[] {
        new { column = 2, op = "eq", value = "A", group = 1 },
        new { column = 1, op = "le", value = "12" },
        new { column = 4, op = "missing", group = 1, or = true }
    } },
    new { filters = new object[] {
        new { column = 2, op = "eq", value = "A", group = 1 },
        new { column = 4, op = "missing", group = 1, or = true },
        new { column = 1, op = "le", value = "12", group = 1 }
    } },
    new { filters = new object[] {
        new { column = 2, op = "eq", value = "A", group = 1, groupOr = true },
        new { column = 4, op = "missing", group = 1, or = true, groupOr = true }
    } },
    new { filters = new object[] {
        new { column = 1, op = "le", value = "12" },
        new { column = 2, op = "eq", value = "A", group = 1, groupOr = true },
        new { column = 4, op = "missing", group = 1, or = true }
    } },
    new { filters = new object[] { new { column = 2, op = "eq", value = "A", or = true } } },
    new { filters = new object[] {
        new { column = 2, op = "eq", value = "A", group = 1, or = true },
        new { column = 4, op = "missing", group = 1, or = true }
    } },
    new { filters = new object[] { new { column = 2, op = "eq", value = "A", groupOr = true } } },
    new { filters = new object[] { new { column = 2, op = "eq", value = "A", group = 9 } } },
    new { filters = new object[] { new { column = 2, op = "eq", value = "A", group = -1 } } }
}) Reject(broken);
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
    public int BasicQueries { get; private set; }
    public int CountQueries { get; private set; }
    public int DataQueries { get; private set; }
    public bool DetailsUnavailable { get; init; }
    public bool BasicUnavailable { get; init; }
    public int TotalRows { get; init; } = 3;
    public List<string?[]> PageRows { get; init; } = [["O'Brien"], [null]];
    public List<string?[]>? VariableRows { get; init; }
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
            if (DetailsUnavailable) throw new InvalidOperationException("No access to detailed column properties.");
            if (VariableRows != null) return VariableRows;
            List<string?[]> fields = [["Price", "num", "Price per unit", "8", "DOLLAR10.2"], ["Customer", "char", null, "24", null]];
            if (wide) fields.AddRange([
                ["O'Neil", "char", "姓名 &m %put 'label'", "30", "$CHAR30."],
                ["Time", "num", "Timestamp", "8", "DATETIME20."],
                ["Region", "char", null, "8", null]
            ]);
            return fields;
        }
        if (sql.Contains("sashelp.vcolumn"))
        {
            BasicQueries++;
            if (BasicUnavailable) throw new InvalidOperationException("No access to column names.");
            return wide
                ? [["Price", "num"], ["Customer", "char"], ["O'Neil", "char"], ["Time", "num"], ["Region", "char"]]
                : [["Price", "num"], ["Customer", "char"]];
        }
        if (sql.StartsWith("select count(*)"))
        {
            CountQueries++;
            CountSql = sql;
            return [[TotalRows.ToString(System.Globalization.CultureInfo.InvariantCulture)]];
        }
        DataQueries++;
        Fetch = (sql, offset, limit);
        return PageRows;
    }

    public void Dispose() => Disposed = true;
}
