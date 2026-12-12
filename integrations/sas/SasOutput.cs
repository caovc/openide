using System.Text;
using static OpenIDE.Sas.Program;

namespace OpenIDE.Sas;

internal static class SasOutput
{
    public static Reply Collect(long id, string? submitError, Func<string?> flushLog, Func<string?> flushList)
    {
        var detector = new ErrorDetector();
        string log = Drain(flushLog, detector);
        string output = Drain(flushList);
        string? error = submitError ?? detector.FirstError;
        return new Reply(id, error == null, error, output, log);
    }

    // The display budget must never restrict error detection or leave unread
    // COM data for the next request. Only LOG can determine submission status.
    private static string Drain(Func<string?> read, ErrorDetector? detector = null)
    {
        const int maxChars = 1_000_000;
        var text = new StringBuilder();
        bool truncated = false;
        while (read() is { Length: > 0 } chunk)
        {
            detector?.Append(chunk);
            var keep = Math.Min(maxChars - text.Length, chunk.Length);
            truncated |= keep < chunk.Length;
            text.Append(chunk, 0, keep);
        }
        if (truncated)
        {
            if (char.IsHighSurrogate(text[^1])) text.Length--;
            text.AppendLine(Message("\n[Output truncated]", "\n[输出已截断]"));
        }
        return text.ToString();
    }

    // FlushLog can split anywhere, even inside "ERROR 22-322:". Carry just
    // the line prefix state and a bounded excerpt, never an entire long line.
    private sealed class ErrorDetector
    {
        private enum Part { Start, E, Er, Err, Erro, Chinese, Keyword, Gap, Number, Dash, Subcode, Tail, Message, Skip, Done }
        private Part part;
        private readonly StringBuilder excerpt = new();

        public string? FirstError => part is Part.Message or Part.Done ? excerpt.ToString().TrimEnd() : null;

        public void Append(string chunk)
        {
            if (part == Part.Done) return;
            foreach (var c in chunk)
            {
                if (c is '\r' or '\n')
                {
                    if (part == Part.Message)
                    {
                        part = Part.Done;
                        return;
                    }
                    part = Part.Start;
                    excerpt.Clear();
                    continue;
                }
                if (part == Part.Skip || (part == Part.Start && char.IsWhiteSpace(c))) continue;
                if (excerpt.Length < 512) excerpt.Append(c);
                if (part == Part.Message)
                {
                    if (excerpt.Length < 512) continue;
                    if (char.IsHighSurrogate(excerpt[^1])) excerpt.Length--;
                    part = Part.Done;
                    return;
                }
                part = part switch
                {
                    Part.Start when c is 'E' or 'e' => Part.E,
                    Part.E when c is 'R' or 'r' => Part.Er,
                    Part.Er when c is 'R' or 'r' => Part.Err,
                    Part.Err when c is 'O' or 'o' => Part.Erro,
                    Part.Erro when c is 'R' or 'r' => Part.Keyword,
                    Part.Start when c is '错' or '錯' => Part.Chinese,
                    Part.Chinese when c is '误' or '誤' => Part.Keyword,
                    Part.Keyword or Part.Gap or Part.Number or Part.Subcode or Part.Tail when c is ':' or '：' => Part.Message,
                    Part.Keyword or Part.Gap when char.IsWhiteSpace(c) => Part.Gap,
                    Part.Gap or Part.Number when char.IsDigit(c) => Part.Number,
                    Part.Number when c == '-' => Part.Dash,
                    Part.Dash or Part.Subcode when char.IsDigit(c) => Part.Subcode,
                    Part.Number or Part.Subcode or Part.Tail when char.IsWhiteSpace(c) => Part.Tail,
                    _ => Part.Skip
                };
            }
        }
    }
}
