using OpenIDE.Sas;

internal static class OdsTests
{
    public static void Run()
    {
        var root = Directory.CreateTempSubdirectory("openide-sas-O'Brien&-");
        try
        {
            var previous = Path.Combine(root.FullName, "index.html");
            File.WriteAllText(previous, "previous");
            foreach (string scenario in new[] { "success", "empty", "open", "submit", "throw", "close" })
                Test(Path.Combine(root.FullName, scenario), scenario, previous);
            if (!OperatingSystem.IsWindows()) Test(Path.Combine(root.FullName, "link"), "link", previous);
            if (File.ReadAllText(previous) != "previous") throw new InvalidDataException("Unrelated report changed.");
        }
        finally { root.Delete(recursive: true); }
        Console.WriteLine("PASS ODS HTML5 isolation, source integrity, logs and cleanup");
    }

    private static void Test(string root, string scenario, string previous)
    {
        const string source = "proc print data=sashelp.class;\r\nrun; * original source;";
        var calls = new List<string>();
        string folder = "";
        string file = "";
        Reply Submit(string statement)
        {
            calls.Add(statement);
            if (calls.Count == 1)
            {
                folder = Directory.GetDirectories(root).Single();
                file = Path.Combine(folder, "index.html");
                if (scenario == "link") File.CreateSymbolicLink(file, previous);
                else if (scenario != "empty") File.WriteAllText(file, "<html>report</html>");
                return scenario == "open" ? new Reply(1, false, "open failed") : new Reply(1);
            }
            if (statement == source)
            {
                if (scenario == "throw") throw new IOException("submit failed");
                if (scenario == "submit") return new Reply(1, false, "SAS error", "partial", "ERROR");
                return new Reply(1, Output: "listing", Log: "NOTE");
            }
            return scenario == "close" ? new Reply(1, false, "close failed", Log: "ERROR") : new Reply(1);
        }

        var reply = OdsHtml.Run(root, 1, source, Submit);
        void Check(bool passed)
        {
            if (!passed) throw new InvalidDataException($"ODS {scenario}: {reply.Error}");
        }
        Check(calls.Count == (scenario == "open" ? 2 : 3));
        Check(calls[0].StartsWith("ods html5 (id=oi") && calls[0].Contains("O''Brien&-") &&
              calls[0].Contains("file='index.html'") && calls[0].Contains("bitmap_mode='inline' svg_mode='inline'"));
        Check(calls[^1] == calls[0][..calls[0].IndexOf(" path=", StringComparison.Ordinal)] + " close;");
        Check(scenario == "open" || calls[1] == source);
        Check(reply.Ok == (scenario is "success" or "empty"));
        if (scenario == "success")
            Check(reply.Widget == file && Path.IsPathFullyQualified(file) && File.Exists(file) &&
                  reply is { Output: "listing", Log: "NOTE" });
        else
            Check(reply.Widget == null && !Directory.Exists(folder));
        if (scenario == "submit") Check(reply is { Output: "partial", Log: "ERROR" });
        if (scenario == "close") Check(reply is { Output: "listing", Log: "NOTE\nERROR" });
    }
}
