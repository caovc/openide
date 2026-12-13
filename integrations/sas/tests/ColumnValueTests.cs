using System.Globalization;
using System.Text.Json;
using OpenIDE.Sas;

internal static class ColumnValueTests
{
    private static void Check(bool result, string message)
    {
        if (!result) throw new InvalidDataException(message);
    }

    private static (Reply Reply, FakeWorkspace Source) Read(object options, List<string?[]>? rows = null, string op = "columnValues")
    {
        var input = JsonSerializer.SerializeToNode(options, JsonSerializerOptions.Web)!.AsObject();
        input["op"] = op;
        input["id"] = 2;
        input["name"] ??= "work.O'Brien %&sales";
        var workspace = new FakeWorkspace
        {
            VariableRows = [
                ["Amount", "num", null, "8", "DOLLAR12.2"],
                ["O'Neil %&name", "char", null, "50", null],
                ["Day", "num", null, "8", "yymmdd10."],
                ["Clock", "num", null, "8", "TIME8."],
                ["Seen", "num", null, "8", "DATETIME24.3"],
                ["Region", "char", null, "12", null]
            ],
            PageRows = rows ?? []
        };
        using var output = new StringWriter();
        Session.Run(new StringReader("{\"op\":\"start\",\"id\":1}\n" + input.ToJsonString()), output, () => workspace);
        var response = output.ToString().Split('\n', StringSplitOptions.RemoveEmptyEntries)[1];
        return (JsonSerializer.Deserialize<Reply>(response, JsonSerializerOptions.Web)!, workspace);
    }

    public static void Run()
    {
        var selection = new
        {
            valueColumn = 2, valueSearch = "O'%_&name", query = "AbC", columnOffset = 4, columnLimit = 1,
            filters = new[] {
                new ColumnFilter(1, "in", Values: ["1e-2", "+3"]),
                new ColumnFilter(3, "between", "1959-12-31", "1960-01-02"),
                new ColumnFilter(4, "eq", "12:34:56"),
                new ColumnFilter(5, "in", Values: ["1960-01-02 00:00:01", "-0.5"]),
                new ColumnFilter(6, "starts", "C_"),
                new ColumnFilter(6, "ends", "%&v'"),
                new ColumnFilter(6, "not_contains", "x'; %let a=1; '"),
                new ColumnFilter(6, "not_in", Values: ["No", "O'Brien &x"])
            }
        };
        var (choices, source) = Read(selection, [["O'%_&name"]]);
        var (page, table) = Read(selection, op: "table");
        Check(choices is { Ok: true, Values: ["O'%_&name"], MoreValues: false, Table: null } &&
            source is { SchemaQueries: 1, DataQueries: 1, CountQueries: 0, Fetch: { Offset: 0, Limit: 101 } },
            "Read one bounded DISTINCT result set without materializing any table page.");
        string sql = source.Fetch.Sql;
        Check(page is { Ok: true, Table.Columns: [{ Name: "Seen" }] } &&
            sql.StartsWith("select distinct 'O''Neil %&name'n" + table.CountSql["select count(*)".Length..] + " and ") &&
            sql.Contains(" from WORK.'O''Brien %&sales'n where ") &&
            sql.EndsWith("and (missing('O''Neil %&name'n)=0 and index(upcase('O''Neil %&name'n),upcase('O''%_&name'))>0) order by 1"),
            "Use original column ordinals and the same global search and filters on choices and pages.");
        foreach (string part in new[] {
            "missing('Amount'n)=0 and 'Amount'n in (0.01, 3)",
            "'Day'n >= -1 and 'Day'n <= 1", "'Clock'n = 45296", "'Seen'n in (86401, -0.5)",
            "index(upcase('Region'n),upcase('C_'))=1",
            "upcase(substrn('Region'n,lengthn('Region'n)-lengthc('%&v''')+1,lengthc('%&v''')))=upcase('%&v''')",
            "missing('Region'n)=0 and index(upcase('Region'n),upcase('x''; %let a=1; '''))=0",
            "missing('Region'n)=0 and 'Region'n not in ('No', 'O''Brien &x')",
            "upcase('AbC')"
        }) Check(sql.Contains(part), "Missing literal or predicate in SAS SQL: " + part);
        Check(!sql.Contains(" like ", StringComparison.OrdinalIgnoreCase), "Wildcards must stay literal.");
        var groupedSearch = Read(new {
            valueColumn = 2, valueSearch = "A",
            filters = new object[] {
                new { column = 6, op = "eq", value = "EAST", group = 1 },
                new { column = 1, op = "missing", group = 1, or = true }
            }
        });
        Check(groupedSearch.Reply.Ok && groupedSearch.Source.Fetch.Sql.Contains(
            "where ((missing('Region'n)=0 and 'Region'n = 'EAST') or missing('Amount'n)=1) and " +
            "(missing('O''Neil %&name'n)=0 and index(upcase('O''Neil %&name'n),upcase('A'))>0)"),
            "A value search ANDs outside the group: " + groupedSearch.Source.Fetch.Sql);
        Console.WriteLine("PASS DISTINCT choices, shared page predicates, exact ordinals and literal string operations");

        var many = Enumerable.Range(0, 101).Select(i => new string?[] { i.ToString(CultureInfo.InvariantCulture) }).ToList();
        Check(Read(new { valueColumn = 1 }, many).Reply is { Values.Length: 100, MoreValues: true } limited &&
            limited.Values[99] == "99", "Read just one extra distinct value to detect overflow.");
        Check(Read(new { valueColumn = 1 }, many[..100]).Reply is { Values.Length: 100, MoreValues: false },
            "Exactly 100 distinct values fit.");
        Check(Read(new { valueColumn = 2 }).Reply is { Values.Length: 0, MoreValues: false }, "Empty choices use an array.");
        string max = string.Concat(Enumerable.Repeat("🌱", 256));
        var skipped = Read(new { valueColumn = 2 }, [[null], [""], ["  "], ["a\nb"], [max + "x"], [max], ["  abc"]]);
        Check(skipped.Reply is { Values: [var whole, "  abc"], MoreValues: true } && whole == max,
            "Skip missing, unsafe and oversized values. Keep 512 UTF-16 code units and leading spaces intact.");
        var numeric = Read(new { valueColumn = 1 }, [["NaN"], ["1e999"], ["1.2345678901234567"]]);
        Check(numeric.Reply is { Values: ["1.2345678901234567"], MoreValues: true } &&
            numeric.Source.Fetch.Sql.StartsWith("select distinct ('Amount'n + 0)"),
            "Read unformatted numbers without display rounding.");
        Console.WriteLine("PASS bounded value choices and untruncated UTF-16 and numeric selection");

        var (dates, datesSource) = Read(new { valueColumn = 5, valueSearch = "1960-01" }, [["-1"], ["0"], ["86401"], ["86401.125"]]);
        Check(dates is { Values: ["1959-12-31 23:59:59", "1960-01-01 00:00:00", "1960-01-02 00:00:01", "86401.125"] } &&
            datesSource.Fetch.Sql.Contains("translate(put('Seen'n,e8601dt19.),' ','T')"), "ISO timestamp choices and search.");
        var roundTrip = Read(new { valueColumn = 1, filters = new[] { new ColumnFilter(5, "in", Values: dates.Values) } });
        Check(roundTrip.Source.Fetch.Sql.Contains("'Seen'n in (-1, 0, 86401, 86401.125)"),
            "Selecting a timestamp must filter by exactly its original numeric value.");
        Check(Read(new { valueColumn = 3 }, [["-1"], ["0"], ["1"], ["1.25"], ["9999999"]]).Reply.Values is
            ["1959-12-31", "1960-01-01", "1960-01-02", "1.25", "9999999"], "Dates count days from 1960.");
        Check(Read(new { valueColumn = 4 }, [["0"], ["86399"], ["86400"]]).Reply.Values is
            ["00:00:00", "23:59:59", "86400"], "Do not wrap durations past midnight.");
        foreach (var (format, text, expected) in new[] {
            ("date9.", "1960-02-29", 59), ("YYMMDDN8.", "1960-01-01", 0), ("E8601DA10.", "1959-12-31", -1),
            ("time12.3", "23:59:59", 86399), ("E8601TM8.", "00:00:00", 0),
            ("DTDATE9.", "1960-01-02 00:00:00", 86400), ("E8601DT26.6", "1959-12-31 23:59:59", -1)
        }) Check(SasTemporal.TryParse(format, text, out var value) && value == expected && SasTemporal.Choice(format, value) == text,
            "Temporal format failed to round trip: " + format);
        Check(!SasTemporal.TryParse("DATECODE9.", "1960-01-01", out _), "Do not guess a custom format from a prefix.");
        Check(!SasTemporal.TryParse("TIME8.", "24:00:00", out _) &&
            !SasTemporal.TryParse("DATETIME20.", "1960-01-01 24:00:00", out _),
            "24:00:00 is later than a SAS time of day.");
        Console.WriteLine("PASS SAS date, time and datetime ISO conversion with lossless numeric fallbacks");

        var (bounds, boundSource) = Read(new
        {
            filters = new[]
            {
                new ColumnFilter(1, "between", "2", "10"),
                new ColumnFilter(1, "between", "14", "14"),
                new ColumnFilter(1, "between", "1e1", "10"),
                new ColumnFilter(1, "between", "-100", "-2"),
                new ColumnFilter(3, "between", "2024-02-29", "2024-02-29"),
                new ColumnFilter(4, "between", "00:00:00", "23:59:59"),
                new ColumnFilter(5, "between", "1960-01-01 00:00:00", "1960-01-01 23:59:59"),
                new ColumnFilter(6, "between", "z", "a")
            }
        }, op: "table");
        Check(bounds.Ok && boundSource.CountQueries == 1, "Ordered bounds failed: " + bounds.Error);
        var where = boundSource.CountSql;
        foreach (string part in new[]
        {
            "'Amount'n >= 2 and 'Amount'n <= 10",
            "'Amount'n >= 14 and 'Amount'n <= 14",
            "'Amount'n >= 10 and 'Amount'n <= 10",
            "'Amount'n >= -100 and 'Amount'n <= -2",
            "'Day'n >= 23435 and 'Day'n <= 23435",
            "'Clock'n >= 0 and 'Clock'n <= 86399",
            "'Seen'n >= 0 and 'Seen'n <= 86399",
            "'Region'n >= 'z' and 'Region'n <= 'a'"
        }) Check(where.Contains(part), "Missing inclusive bound in SAS SQL: " + part + " / " + where);
        Console.WriteLine("PASS inclusive SAS bounds, equal endpoints, leap day and literal character order");

        void RejectRange(ColumnFilter filter, string column, bool reversed)
        {
            var (reply, workspace) = Read(new { filters = new[] { filter } }, op: "table");
            var namesField = reply.Error?.Contains(column) == true;
            var saysReversed = reply.Error?.Contains("reversed") == true || reply.Error?.Contains("颠倒") == true;
            Check(reply is { Ok: false } && namesField && saysReversed == reversed &&
                workspace is { CountQueries: 0, DataQueries: 0 },
                "Bound rejection missed the column or queried data: " + reply.Error);
        }
        RejectRange(new ColumnFilter(1, "between", "15", "14"), "Amount", true);
        RejectRange(new ColumnFilter(1, "between", "1e2", "10"), "Amount", true);
        RejectRange(new ColumnFilter(1, "between", "-2", "-100"), "Amount", true);
        RejectRange(new ColumnFilter(3, "between", "1960-01-02", "1959-12-31"), "Day", true);
        RejectRange(new ColumnFilter(3, "between", "2024-02-29", "2023-02-28"), "Day", true);
        RejectRange(new ColumnFilter(4, "between", "23:59:59", "00:00:00"), "Clock", true);
        RejectRange(new ColumnFilter(5, "between", "1960-01-02 00:00:00", "1960-01-01 23:59:59"), "Seen", true);
        RejectRange(new ColumnFilter(1, "ge", "NaN"), "Amount", false);
        RejectRange(new ColumnFilter(3, "eq", "2023-02-29"), "Day", false);
        RejectRange(new ColumnFilter(4, "le", "24:00:00"), "Clock", false);
        RejectRange(new ColumnFilter(4, "between", "00:00:00", "24:00:00"), "Clock", false);
        Console.WriteLine("PASS reversed SAS ranges name the column and do not query");

        static void Reject(object input)
        {
            var (reply, workspace) = Read(input);
            Check(reply is { Id: 2, Ok: false, Values: null } && workspace is { CountQueries: 0, DataQueries: 0 },
                "Malformed choice query reached a data request: " + JsonSerializer.Serialize(input));
        }
        Reject(new { valueColumn = 0 });
        Reject(new { valueColumn = 7 });
        Reject(new { valueColumn = 1, valueSearch = max + "x" });
        Reject(new { valueColumn = 1, valueSearch = "\r" });
        Reject(new { valueColumn = 1, name = "bad;lib.demo" });
        foreach (var invalid in new[] {
            new ColumnFilter(2, "in"), new ColumnFilter(2, "not_in", Values: []),
            new ColumnFilter(2, "in", Values: Enumerable.Repeat("x", 101).ToArray()),
            new ColumnFilter(2, "in", Values: [null!]), new ColumnFilter(2, "in", Values: ["a\tb"]),
            new ColumnFilter(2, "in", Values: [max + "1"]), new ColumnFilter(1, "not_in", Values: ["1; %run;"]),
            new ColumnFilter(1, "between", "0", ""), new ColumnFilter(2, "between", "", "z"),
            new ColumnFilter(2, "between", "a", "\r"), new ColumnFilter(2, "between", "a", max + "1"),
            new ColumnFilter(1, "between", "1", "2; run;"), new ColumnFilter(1, "between", "15", "14"),
            new ColumnFilter(1, "eq", "1960-01-01"),
            new ColumnFilter(3, "eq", "2023-02-29"), new ColumnFilter(4, "le", "24:00:00"),
            new ColumnFilter(5, "eq", "1960-01-02"), new ColumnFilter(5, "in", Values: ["1960-01-02 00:00:00; run;"])
        }) Reject(new { valueColumn = 1, filters = new[] { invalid } });
        Console.WriteLine("PASS invalid choice query, temporal bounds and injection rejection");
    }
}
