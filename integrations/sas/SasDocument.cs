using System.Text.Json;
using System.Text.RegularExpressions;

namespace OpenIDE.Sas;

internal readonly record struct Position(int Line, int Character);
internal readonly record struct TextRange(Position Start, Position End);

internal sealed class SasDocument
{
    private sealed record Entry(string Name, int Kind, string Procedure, string Summary, string Syntax);
    private sealed record Symbol(string Name, int Kind, TextRange Range, TextRange SelectionRange);
    private static readonly Entry[] Vocabulary = LoadVocabulary();
    private static readonly Regex Declarations = new(
        @"(?:^|;)\s*(proc(?:edure)?|data|%macro|%let|libname)\s+(\w+(?:\.\w+)?)",
        RegexOptions.IgnoreCase | RegexOptions.CultureInvariant);
    private static readonly Regex Steps = new(
        @"(?:^|;)\s*(?:proc(?:edure)?\s+(\w+)|data|run|quit)\b",
        RegexOptions.IgnoreCase | RegexOptions.CultureInvariant);
    private readonly List<int> lines = [0];
    private readonly List<Symbol> symbols = [];
    private readonly string masked;
    private readonly bool chinese;
    public string Text { get; }
    public int Version { get; }
    public List<object> Diagnostics { get; } = [];

    private static Entry[] LoadVocabulary()
    {
        using var source = typeof(SasDocument).Assembly.GetManifestResourceStream("catalog.json")
            ?? throw new InvalidDataException("Missing SAS language reference.");
        return JsonSerializer.Deserialize<Entry[]>(source, JsonSerializerOptions.Web)!;
    }

    public SasDocument(string text, int version, bool chinese)
    {
        Text = text;
        Version = version;
        this.chinese = chinese;
        for (int i = 0; i < text.Length; i++)
            if (text[i] == '\n') lines.Add(i + 1);
        masked = Scan();
        foreach (Match match in Declarations.Matches(masked))
        {
            var identifier = match.Groups[2];
            var kind = match.Groups[1].Value.ToUpperInvariant() switch
            {
                "DATA" => 23, "%MACRO" => 12, "%LET" => 13, "LIBNAME" => 3, _ => 2
            };
            var end = identifier.Index + identifier.Length;
            symbols.Add(new Symbol(identifier.Value, kind, Range(match.Groups[1].Index, end),
                Range(identifier.Index, end)));
        }
    }

    // One UTF-16 code unit per char, including in comments and quoted literal text.
    // Keeping original offsets lets the reference index and diagnostics share ranges.
    private string Scan()
    {
        var text = Text.ToCharArray();
        var open = new Stack<int>();
        int statement = 0;
        bool newStatement = true;
        for (int i = 0; i < text.Length; i++)
        {
            char c = text[i];
            if (char.IsWhiteSpace(c)) continue;
            if (c == ';')
            {
                var name = Text.AsSpan(statement, i - statement).Trim();
                if (name.Length <= 10 && name.ToString().ToUpperInvariant()
                    is "DATALINES" or "DATALINES4" or "CARDS" or "CARDS4" or "LINES" or "LINES4")
                {
                    var marker = name[^1] == '4' ? "\n;;;;" : "\n;";
                    var end = Text.IndexOf(marker, i, StringComparison.Ordinal);
                    end = end < 0 ? text.Length : end + marker.Length;
                    Array.Fill(text, ' ', i + 1, end - i - 1);
                    i = end - 1;
                }
                statement = i + 1;
                newStatement = true;
                continue;
            }
            var next = i + 1 < text.Length ? text[i + 1] : '\0';
            bool block = c == '/' && next == '*';
            bool comment = (c == '%' && next == '*') || (newStatement && c == '*');
            if (block || comment || c is '\'' or '"')
            {
                var start = i;
                var terminator = block ? "*/" : comment ? ";" : c.ToString();
                i += block ? 2 : 1;
                while (true)
                {
                    int end = Text.IndexOf(terminator, i, StringComparison.Ordinal);
                    if (end < 0)
                    {
                        Report(start, chinese ? "未闭合的注释或字符串" : "Unclosed comment or string");
                        i = text.Length;
                        break;
                    }
                    i = end + terminator.Length;
                    if (block || comment || i == text.Length || text[i] != c) break;
                    i++; // A doubled delimiter is an escaped quote.
                }
                Array.Fill(text, ' ', start, i - start);
                if (!block && !comment) newStatement = false;
                if (newStatement) statement = i;
                i--;
                continue;
            }
            newStatement = false;
            if (c == '(') open.Push(i);
            if (c == ')' && !open.TryPop(out _))
                Report(i, chinese ? "多余的右括号" : "Unexpected closing parenthesis");
        }
        foreach (int index in open.Take(100))
            Report(index, chinese ? "缺少右括号" : "Missing closing parenthesis");
        var tail = new string(text, statement, text.Length - statement).Trim();
        if (tail.ToUpperInvariant() is "RUN" or "QUIT" or "%MEND")
            Report(Text.LastIndexOf(tail, StringComparison.Ordinal),
                chinese ? "语句末尾缺少分号" : "Expected a semicolon at the end of the statement");
        return new string(text);
    }

    private void Report(int index, string message)
    {
        if (Diagnostics.Count < 100)
            Diagnostics.Add(new { range = Range(index, index + 1), severity = 1, source = "SAS", message });
    }

    private Position At(int offset)
    {
        var line = lines.BinarySearch(offset);
        if (line < 0) line = ~line - 1;
        return new Position(line, offset - lines[line]);
    }

    public int Offset(JsonElement position)
    {
        int line = position.GetProperty("line").GetInt32();
        int character = position.GetProperty("character").GetInt32();
        if (line < 0 || line >= lines.Count || character < 0) throw new InvalidDataException();
        int end = line + 1 < lines.Count ? lines[line + 1] - 1 : Text.Length;
        if (end > lines[line] && Text[end - 1] == '\r') end--;
        return lines[line] + Math.Min(character, end - lines[line]);
    }

    private TextRange Range(int start, int end) => new(At(start), At(end));
    private static bool IsWord(char c) => char.IsLetterOrDigit(c) || c is '_' or '%' or '&';

    private (int Start, int End) Word(int cursor)
    {
        var start = cursor;
        var end = cursor;
        while (start > 0 && IsWord(masked[start - 1])) start--;
        while (end < masked.Length && IsWord(masked[end])) end++;
        return (start, end);
    }

    private IEnumerable<Entry> Candidates(int start)
    {
        // Word and the edit range cover only the member, leaving "libref." in place.
        if (start > 1 && masked[start - 1] == '.')
        {
            int library = Word(start - 1).Start;
            if (library < start - 1 && (char.IsLetter(masked[library]) || masked[library] == '_'))
            {
                var qualifier = masked[library..start];
                return symbols.Where(s => s.Kind == 23).Select(s => Qualify(s.Name))
                    .Where(name => name.StartsWith(qualifier, StringComparison.OrdinalIgnoreCase))
                    .Distinct(StringComparer.OrdinalIgnoreCase)
                    .Select(name => new Entry(name[qualifier.Length..], 6, "", "", name));
            }
        }
        string before = masked[..start];
        var statement = before[(before.LastIndexOf(';') + 1)..].Trim();
        if (statement.ToUpperInvariant() is "PROC" or "PROCEDURE")
            return Vocabulary.Where(entry => entry.Kind == 9);
        var step = Steps.Matches(before).LastOrDefault();
        var procedure = step?.Groups[1].Value ?? "";
        var local = symbols.Where(s => s.Kind != 2).Select(s => new Entry(
            s.Kind switch { 12 => "%" + s.Name, 13 => "&" + s.Name, _ => s.Name },
            s.Kind == 12 ? 3 : 6, "", "", ""));
        var matching = Vocabulary.Where(entry => entry.Procedure.Length > 0 &&
            entry.Procedure.Equals(procedure, StringComparison.OrdinalIgnoreCase));
        var general = Vocabulary.Where(entry => entry.Procedure.Length == 0 && entry.Kind != 9)
            .OrderByDescending(entry => entry.Kind == 14);
        return local.Concat(matching).Concat(general).DistinctBy(e => e.Name, StringComparer.OrdinalIgnoreCase);
    }

    public object Complete(int cursor)
    {
        var (start, end) = Word(cursor);
        var prefix = masked[start..cursor];
        var items = Candidates(start).Where(e => e.Name.StartsWith(prefix, StringComparison.OrdinalIgnoreCase))
            .Take(151).Select(e => new
            {
                label = e.Name, e.Kind, detail = e.Syntax, documentation = e.Summary,
                textEdit = new { range = Range(start, end), newText = e.Name }
            }).ToArray();
        return new { isIncomplete = items.Length > 150, items = items.Take(150) };
    }

    public object? Hover(int cursor)
    {
        var (start, end) = Word(cursor);
        var item = Candidates(start).FirstOrDefault(e => e.Name.Equals(masked[start..end], StringComparison.OrdinalIgnoreCase));
        if (item is null) return null;
        string value = $"{(item.Syntax == "" ? item.Name : item.Syntax)}\n\n{item.Summary}".Trim();
        return new { contents = new { kind = "plaintext", value }, range = Range(start, end) };
    }

    public object? Signature(int cursor)
    {
        int depth = 0;
        for (int i = cursor - 1; i >= 0 && masked[i] != ';'; i--)
        {
            if (masked[i] == ')') depth++;
            if (masked[i] != '(') continue;
            if (depth > 0)
            {
                depth--;
                continue;
            }
            while (i > 0 && char.IsWhiteSpace(masked[i - 1])) i--;
            var (start, end) = Word(i);
            var entry = Vocabulary.FirstOrDefault(e => e.Kind == 3 &&
                e.Name.Equals(masked[start..end], StringComparison.OrdinalIgnoreCase));
            if (entry == null) return null;
            return new { signatures = new[] { new { label = entry.Syntax, documentation = entry.Summary } } };
        }
        return null;
    }

    public object Symbols => symbols;

    public object? Definition(string uri, int cursor)
    {
        var (start, end) = Word(cursor);
        if (start > 0 && masked[start - 1] == '.') start = Word(start - 1).Start;
        var word = masked[start..end];
        var target = symbols.LastOrDefault(symbol => symbol.Kind switch
        {
            12 => word.Equals("%" + symbol.Name, StringComparison.OrdinalIgnoreCase),
            13 => word.Equals("&" + symbol.Name, StringComparison.OrdinalIgnoreCase),
            23 => Qualify(symbol.Name).Equals(Qualify(word), StringComparison.OrdinalIgnoreCase),
            3 => word.Equals(symbol.Name, StringComparison.OrdinalIgnoreCase),
            _ => false
        });
        return target == null ? null : new { uri, range = target.SelectionRange };
    }

    private static string Qualify(string name) => name.Contains('.') ? name : "WORK." + name;
}
