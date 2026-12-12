using System.Text;
using System.Text.Json;

namespace OpenIDE.Sas;

// The LSP is text only: opening a file never activates COM or runs workspace code.
internal sealed class LanguageServer
{
    private readonly Dictionary<string, SasDocument> documents = [];
    private bool chinese;
    private bool shutdown;

    public int Run(Stream input, Stream output)
    {
        using var reader = new BufferedStream(input);
        while (ReadFrame(reader) is { } body)
        {
            JsonElement? id = null;
            try
            {
                using var packet = JsonDocument.Parse(body);
                var message = packet.RootElement;
                if (message.TryGetProperty("id", out var value)) id = value.Clone();
                string method = message.GetProperty("method").GetString() ?? throw new InvalidDataException();
                if (method == "exit") return shutdown ? 0 : 1;
                message.TryGetProperty("params", out var args);
                if (id == null) Notify(output, method, args);
                else Write(output, new { jsonrpc = "2.0", id, result = Request(method, args) });
            }
            catch (Exception error) when (error is JsonException or InvalidDataException or KeyNotFoundException
                        or InvalidOperationException or ArgumentException or NotSupportedException or FormatException)
            {
                var (code, reason) = error switch
                {
                    JsonException => (-32700, "Parse error"),
                    NotSupportedException => (-32601, "Method not found"),
                    _ => (-32602, "Invalid params")
                };
                if (id != null || error is JsonException)
                    Write(output, new { jsonrpc = "2.0", id, error = new { code, message = reason } });
            }
        }
        return 0;
    }

    private object? Request(string method, JsonElement args)
    {
        if (method == "initialize")
        {
            chinese = args.ValueKind == JsonValueKind.Object && args.TryGetProperty("locale", out var locale) &&
                      locale.GetString()?.StartsWith("zh", StringComparison.OrdinalIgnoreCase) == true;
            return new
            {
                capabilities = new
                {
                    textDocumentSync = 1,
                    completionProvider = new { triggerCharacters = new[] { " ", "%", "&", "." } },
                    signatureHelpProvider = new { triggerCharacters = new[] { "(", "," } },
                    definitionProvider = true,
                    hoverProvider = true,
                    documentSymbolProvider = true
                }
            };
        }
        if (method == "shutdown")
        {
            shutdown = true;
            return null;
        }
        if (!method.StartsWith("textDocument/", StringComparison.Ordinal)) throw new NotSupportedException();
        var uri = args.GetProperty("textDocument").GetProperty("uri").GetString()!;
        var document = documents[uri];
        int Cursor() => document.Offset(args.GetProperty("position"));
        return method switch
        {
            "textDocument/completion" => document.Complete(Cursor()),
            "textDocument/definition" => document.Definition(uri, Cursor()),
            "textDocument/hover" => document.Hover(Cursor()),
            "textDocument/signatureHelp" => document.Signature(Cursor()),
            "textDocument/documentSymbol" => document.Symbols,
            _ => throw new NotSupportedException()
        };
    }

    private void Notify(Stream output, string method, JsonElement args)
    {
        if (method is not ("textDocument/didOpen" or "textDocument/didChange" or "textDocument/didClose")) return;
        var file = args.GetProperty("textDocument");
        var uri = file.GetProperty("uri").GetString()!;
        if (method == "textDocument/didClose")
        {
            documents.Remove(uri);
            Publish(output, new { uri, diagnostics = Array.Empty<object>() });
            return;
        }
        int version = file.GetProperty("version").GetInt32();
        SasDocument document;
        if (method == "textDocument/didOpen")
        {
            string text = file.GetProperty("text").GetString() ?? throw new InvalidDataException();
            document = new SasDocument(text, version, chinese);
        }
        else
        {
            document = documents[uri];
            if (version <= document.Version) return;
            foreach (var change in args.GetProperty("contentChanges").EnumerateArray())
            {
                string text = change.GetProperty("text").GetString() ?? throw new InvalidDataException();
                if (change.TryGetProperty("range", out var range))
                {
                    int start = document.Offset(range.GetProperty("start"));
                    int end = document.Offset(range.GetProperty("end"));
                    if (end < start) throw new InvalidDataException();
                    text = document.Text[..start] + text + document.Text[end..];
                }
                document = new SasDocument(text, version, chinese);
            }
        }
        documents[uri] = document;
        Publish(output, new { uri, version, document.Diagnostics });
    }

    private static void Publish(Stream output, object parameters) =>
        Write(output, new { jsonrpc = "2.0", method = "textDocument/publishDiagnostics", @params = parameters });

    private static void Write(Stream output, object reply)
    {
        var bytes = JsonSerializer.SerializeToUtf8Bytes(reply, JsonSerializerOptions.Web);
        output.Write(Encoding.ASCII.GetBytes($"Content-Length: {bytes.Length}\r\n\r\n"));
        output.Write(bytes);
        output.Flush();
    }

    private static byte[]? ReadFrame(Stream input)
    {
        var header = new List<byte>();
        while (true)
        {
            int next = input.ReadByte();
            if (next < 0 && header.Count == 0) return null;
            if (next < 0 || header.Count >= 8192) throw new InvalidDataException("Invalid LSP headers.");
            header.Add((byte)next);
            if (header is [.., 13, 10, 13, 10]) break;
        }
        foreach (var line in Encoding.ASCII.GetString(header.ToArray()).Split("\r\n"))
        {
            if (!line.StartsWith("Content-Length:", StringComparison.OrdinalIgnoreCase)) continue;
            if (!int.TryParse(line.AsSpan("Content-Length:".Length), out var length) || length is < 0 or > 32 * 1024 * 1024)
                throw new InvalidDataException("Invalid LSP payload length.");
            var body = new byte[length];
            input.ReadExactly(body);
            return body;
        }
        throw new InvalidDataException("Missing Content-Length.");
    }
}
