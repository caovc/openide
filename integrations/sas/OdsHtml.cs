using static OpenIDE.Sas.Program;

namespace OpenIDE.Sas;

internal static class OdsHtml
{
    // Keep the source as one unmodified LanguageService.Submit call. In
    // particular, do not insert RUN/QUIT, close LISTING or reset global ODS.
    public static Reply Run(string root, long id, string source, Func<string, Reply> submit)
    {
        var token = Guid.NewGuid().ToString("N");
        string destination = $"ods html5 (id=oi{token[..12]})";
        string directory = Path.Combine(Path.GetFullPath(root), "report-" + token);
        var file = new FileInfo(Path.Combine(directory, "index.html"));
        var keep = false;

        Reply Send(string statement)
        {
            try { return submit(statement); }
            catch (Exception ex) when (ex is not OutOfMemoryException)
            {
                return new Reply(id, false, ex.Message);
            }
        }

        Directory.CreateDirectory(directory);
        try
        {
            Reply reply;
            Reply close;
            try
            {
                var open = Send($"{destination} path={Session.Literal(directory)} file='index.html' " +
                    "encoding='utf-8' options(bitmap_mode='inline' svg_mode='inline');");
                reply = open.Ok ? Send(source) : open with {
                    Error = Message("Cannot open ODS HTML5. Code was not submitted. ",
                        "无法打开 ODS HTML5，尚未提交代码。") + open.Error
                };
            }
            finally
            {
                // An unsuccessful open can still have allocated a destination.
                close = Send($"{destination} close;");
            }
            if (!close.Ok)
                return reply with { Ok = false, Error = $"{reply.Error} ODS HTML5: {close.Error}".Trim(),
                    Log = string.IsNullOrEmpty(close.Log) ? reply.Log : $"{reply.Log}\n{close.Log}" };
            if (!reply.Ok) return reply;

            // A successful DATA step can have no printed output.
            try
            {
                if ((File.GetAttributes(directory) & FileAttributes.ReparsePoint) != 0 ||
                    (file.Exists && (file.Attributes & FileAttributes.ReparsePoint) != 0))
                    throw new IOException(Message("Invalid ODS report path.", "ODS 报表路径无效。"));
                if (!file.Exists || file.Length == 0) return reply;
                keep = true;
                return reply with { Widget = file.FullName };
            }
            catch (Exception ex) when (ex is IOException or UnauthorizedAccessException)
            {
                return reply with { Ok = false, Error = ex.Message };
            }
        }
        finally
        {
            if (!keep)
            {
                // The desktop also reclaims the session root on exit if SAS
                // still holds a file open. Do not mask a submission error.
                try { Directory.Delete(directory, recursive: true); }
                catch (Exception ex) when (ex is IOException or UnauthorizedAccessException) { }
            }
        }
    }
}
