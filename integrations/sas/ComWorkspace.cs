using System.Globalization;
using System.Runtime.InteropServices;
using System.Runtime.Versioning;
using System.Text;
using System.Text.RegularExpressions;
using static OpenIDE.Sas.Program;

namespace OpenIDE.Sas;

[SupportedOSPlatform("windows")]
internal sealed class ComWorkspace : IWorkspace
{
    private readonly string outputDirectory;
    private readonly dynamic workspace;
    private readonly dynamic language = null!;
    private readonly dynamic keeper = null!;
    private readonly dynamic connection = null!;
    private bool registered;
    private bool disposed;

    public ComWorkspace(string outputDirectory)
    {
        this.outputDirectory = Directory.CreateDirectory(outputDirectory).FullName;
        workspace = OpenLocal();
        try
        {
            language = workspace.LanguageService;
            language.Async = false;
            keeper = Create("SASObjectManager.ObjectKeeper");
            keeper.AddObject(1, "OpenIDE", workspace);
            registered = true;
            connection = Create("ADODB.Connection");
            connection.Open($"Provider=sas.IOMProvider;Data Source=iom-id://{workspace.UniqueIdentifier};");
            // Only initialize destinations once. Subsequent submissions can change ODS options.
            var setup = SubmitSource(0, $"options validvarname=any validmemname=extend; ods listing gpath={Session.Literal(outputDirectory)}; ods graphics on / outputfmt=png;");
            if (!setup.Ok) throw new InvalidOperationException(setup.Log);
        }
        catch
        {
            Dispose();
            throw;
        }
    }

    private static object OpenLocal()
    {
        dynamic factory = Create("SASObjectManager.ObjectFactoryMulti2");
        try
        {
            dynamic server = Create("SASObjectManager.ServerDef");
            try
            {
                server.Protocol = 0; // Local COM with the interactive user's Windows identity.
                server.MachineDNSName = "127.0.0.1";
                server.Port = 0;
                server.ClassIdentifier = "440196d4-90f0-11d0-9f41-00a024bb830c";
                return factory.CreateObjectByServer("OpenIDE", true, server, "", "");
            }
            finally { Marshal.FinalReleaseComObject(server); }
        }
        finally { Marshal.FinalReleaseComObject(factory); }
    }

    private static object Create(string progID)
    {
        var arch = RuntimeInformation.ProcessArchitecture;
        var type = Type.GetTypeFromProgID(progID)
            ?? throw new InvalidOperationException(Message($"Register {progID} for {arch}.", $"请注册 {arch} 版 {progID}。"));
        return Activator.CreateInstance(type)
            ?? throw new COMException(Message($"Cannot activate {progID}.", $"无法激活 {progID}。"));
    }

    public Reply Submit(long id, string code, bool html)
    {
        var existing = Directory.GetFiles(outputDirectory, "*.png")
            .ToDictionary(path => path, File.GetLastWriteTimeUtc);
        var result = html ? OdsHtml.Run(outputDirectory, id, code, statement => SubmitSource(id, statement))
            : SubmitSource(id, code);
        var plots = Directory.GetFiles(outputDirectory, "*.png")
            .Where(path => !existing.TryGetValue(path, out var time) || File.GetLastWriteTimeUtc(path) != time)
            .OrderBy(File.GetLastWriteTimeUtc).ToArray();
        return result with { Plots = plots };
    }

    private Reply SubmitSource(long id, string code)
    {
        string? error = null;
        try
        {
            language.Submit(code);
        }
        catch (COMException ex)
        {
            error = ex.Message;
        }
        string log = Drain(() => language.FlushLog(32768));
        string output = Drain(() => language.FlushList(32768));
        if (Regex.IsMatch(log, @"(?im)^\s*(?:ERROR|错误)(?:\s+\d+(?:-\d+)?)?\s*[:：]"))
            error ??= Message("SAS reported errors. See the log.", "SAS 报告了错误，请查看日志。");
        if (error != null) language.Reset();
        return new Reply(id, error == null, error, output, log);
    }

    // Always empty the COM buffer so a large listing cannot leak into the next request.
    private static string Drain(Func<string?> read)
    {
        const int maxChars = 1_000_000;
        var text = new StringBuilder();
        bool truncated = false;
        while (read() is { Length: > 0 } chunk)
        {
            var keep = Math.Min(maxChars - text.Length, chunk.Length);
            truncated |= keep < chunk.Length;
            text.Append(chunk, 0, keep);
        }
        if (truncated) text.AppendLine(Message("\n[Output truncated]", "\n[输出已截断]"));
        return text.ToString();
    }

    public List<string?[]> Query(string sql, int offset, int limit)
    {
        dynamic records = Create("ADODB.Recordset");
        try
        {
            // adOpenDynamic, adLockReadOnly, adCmdText. GetRows returns a COM
            // SAFEARRAY indexed by column first, then observation.
            records.Open(sql, connection, 2, 1, 1);
            if (offset > 0) records.Move(offset);
            if (records.EOF) return [];
            var result = new List<string?[]>();
            int characters = 0;
            while (result.Count < limit && !records.EOF)
            {
                Array values = records.GetRows(Math.Min(limit - result.Count, 32));
                if (values.GetLength(1) == 0) break;
                for (int i = 0; i < values.GetLength(1); i++)
                {
                    var row = new string?[values.GetLength(0)];
                    for (int j = 0; j < row.Length; j++)
                    {
                        var cell = values.GetValue(j + values.GetLowerBound(0), i + values.GetLowerBound(1));
                        row[j] = cell is null or DBNull ? null : Convert.ToString(cell, CultureInfo.InvariantCulture)?.TrimEnd();
                        characters += row[j]?.Length ?? 0;
                        if (characters > 8_000_000)
                            throw new InvalidDataException(Message("Request a smaller SAS page.", "请减少每页读取的 SAS 数据量。"));
                    }
                    result.Add(row);
                }
            }
            return result;
        }
        finally
        {
            try { if (records.State != 0) records.Close(); }
            finally { Marshal.FinalReleaseComObject(records); }
        }
    }

    public void Dispose()
    {
        if (disposed) return;
        disposed = true;
        try
        {
            if (connection is not null && (int)connection.State != 0) connection.Close();
        }
        finally
        {
            if (connection is not null) Marshal.FinalReleaseComObject(connection);
            if (language is not null) Marshal.FinalReleaseComObject(language);
            try { if (registered) keeper.RemoveObject(workspace); }
            finally
            {
                if (keeper is not null) Marshal.FinalReleaseComObject(keeper);
                try { workspace.Close(); }
                finally { Marshal.FinalReleaseComObject(workspace); }
            }
        }
    }
}
