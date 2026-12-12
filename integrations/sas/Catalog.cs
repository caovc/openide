using System.Globalization;
using static OpenIDE.Sas.Program;

namespace OpenIDE.Sas;

internal sealed record Library(string Name, string Engine, string Path);
internal sealed record Variable(string Name, string Type, string Label, int Length, string Format, bool? Ambiguous = null);
internal enum VariableDetails { Basic, Optional, Required }

// The installed sample library is stable between submissions. Keep its index
// only for this session, and invalidate it if SAS assigns another path.
internal sealed class Catalog
{
    private const int MaxLibraries = 1024;
    private const int MaxUserTables = 5000;
    private const int MaxSamples = 100;
    private Library? helpLibrary;
    private DataSet[] samples = [];

    // One physical order drives the SELECT list, header metadata and ordinal
    // sort/filter keys. Labels and formats are display data, never SQL input.
    public static Variable[] Variables(IWorkspace workspace, (string Library, string Member) table, VariableDetails details)
    {
        var source = $" from sashelp.vcolumn where libname={Session.Literal(table.Library)} " +
                     $"and upcase(memname)=upcase({Session.Literal(table.Member)}) order by varnum";
        List<string?[]> Query(bool full) => workspace.Query(
            (full ? "select name, type, label, length, format" : "select name, type") + source, 0, 32767);
        var full = details != VariableDetails.Basic;
        List<string?[]> rows;
        try
        {
            rows = Query(full);
        }
        catch (Exception ex) when (details == VariableDetails.Optional && ex is not (OutOfMemoryException or OperationCanceledException))
        {
            // Some providers only expose the two fields required to read a
            // table. Retry just the dictionary query, never the data request.
            full = false;
            rows = Query(false);
        }
        if (rows.Count == 0)
        {
            var name = $"{table.Library}.{table.Member}";
            throw new InvalidDataException(Message($"SAS table {name} has no visible columns.", $"SAS 数据表 {name} 没有可见的列。"));
        }
        var fields = rows.Select(row =>
        {
            if (row.Length != (full ? 5 : 2) || string.IsNullOrWhiteSpace(row[0]) ||
                row[0]!.Length > 32 || row[0]!.Any(char.IsControl))
                throw new InvalidDataException(Message("Invalid SAS column metadata.", "SAS 列元数据无效。"));
            var type = row[1]?.ToLowerInvariant() switch
            {
                "num" => "numeric",
                "char" => "character",
                _ => throw new InvalidDataException(Message("Invalid SAS column type.", "SAS 列类型无效。"))
            };
            if (!full) return new Variable(row[0]!, type, "", 0, "");
            if (!int.TryParse(row[3], CultureInfo.InvariantCulture, out var length) || length is < 1 or > 32767)
            {
                if (details == VariableDetails.Required)
                    throw new InvalidDataException(Message("Invalid SAS column length.", "SAS 列长度无效。"));
                length = 0;
            }
            return new Variable(row[0]!, type, row[2] ?? "", length, row[4] ?? "");
        }).ToArray();
        // A page may hide the second occurrence of an ambiguous name.
        var seen = new Dictionary<string, int>(StringComparer.OrdinalIgnoreCase);
        for (var i = 0; i < fields.Length; i++)
        {
            if (seen.TryAdd(fields[i].Name, i)) continue;
            var first = seen[fields[i].Name];
            fields[first] = fields[first] with { Ambiguous = true };
            fields[i] = fields[i] with { Ambiguous = true };
        }
        return fields;
    }

    public Reply Refresh(IWorkspace workspace, Reply reply)
    {
        var libraries = workspace.Query("""
            select libname, engine, path from sashelp.vlibnam
            where libname not in ('MAPS','MAPSGFK','MAPSSAS')
            order by case when libname='WORK' then 0 else 1 end, libname, level
            """, 0, 4096)
            .GroupBy(row => row[0]!, StringComparer.OrdinalIgnoreCase)
            .Select(group => new Library(group.Key, group.First()[1] ?? "",
                string.Join(" | ", group.Select(row => row[2]).Where(p => !string.IsNullOrEmpty(p)).Distinct())))
            .OrderBy(library => library.Name switch { "WORK" => 0, "SASHELP" => 2, _ => 1 })
            .Take(MaxLibraries).ToList();

        var rows = workspace.Query("""
            select libname, memname, memtype, memlabel, nobs, nvar from sashelp.vtable
            where memtype in ('DATA','VIEW') and libname not in ('SASHELP','MAPS','MAPSGFK','MAPSSAS')
            order by case when libname='WORK' then 0 else 1 end, libname, memname
            """, 0, MaxUserTables + 1);
        var objects = rows.Take(MaxUserTables).Select(DataSetFromRow).ToList();
        if (rows.Count > MaxUserTables)
            reply = Warn(reply, Message("Showing the first 5000 SAS tables.", "仅显示前 5000 张 SAS 数据表。"));

        var help = libraries.Find(library => library.Name == "SASHELP");
        if (help is null)
        {
            helpLibrary = null;
            samples = [];
        }
        else if (help != helpLibrary)
        {
            try
            {
                // Exclude the V* dictionary views. Enumerating their columns or
                // observations can force SAS to inspect every assigned library.
                samples = workspace.Query("""
                    select libname, memname, memtype, memlabel, nobs, nvar from sashelp.vtable
                    where libname='SASHELP' and memtype='DATA'
                    order by case when memname in ('CLASS','CARS','HEART','AIR','SHOES','BASEBALL','PRDSALE','STOCKS')
                      then 0 else 1 end, memname
                    """, 0, MaxSamples).Select(DataSetFromRow).ToArray();
                helpLibrary = help;
            }
            catch (Exception ex) when (ex is not OutOfMemoryException)
            {
                // Optional examples must not prevent access to a user's session.
                helpLibrary = null;
                samples = [];
                reply = Warn(reply, $"SASHELP: {ex.Message}");
            }
        }
        objects.AddRange(samples);
        return reply with { Libraries = libraries, Objects = objects };
    }

    private static DataSet DataSetFromRow(string?[] row) => new(
        $"{row[0]}.{row[1]}", row[2]!, row[3] ?? "",
        long.TryParse(row[4], CultureInfo.InvariantCulture, out var observations) ? Math.Max(0, observations) : 0,
        int.TryParse(row[5], CultureInfo.InvariantCulture, out var variables) ? Math.Max(0, variables) : 0);

    private static Reply Warn(Reply reply, string message) => reply with { Log = $"{reply.Log}\n[OpenIDE] {message}\n" };
}
