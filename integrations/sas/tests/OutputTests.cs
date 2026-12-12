using OpenIDE.Sas;

internal static class OutputTests
{
    private static Reply Collect(string[] log, string[]? listing = null, string? submitError = null)
    {
        listing ??= ["listing"];
        int logs = 0, lists = 0;
        var reply = SasOutput.Collect(42, submitError,
            () => logs < log.Length ? log[logs++] : null,
            () => lists < listing.Length ? listing[lists++] : "");
        if (logs != log.Length || lists != listing.Length)
            throw new InvalidDataException("A log or listing was not fully drained.");
        return reply;
    }

    public static void Run()
    {
        string note = "NOTE: " + new string('x', 32760) + "\r\n";
        var late = Collect([.. Enumerable.Repeat(note, 32), "  ER", "ROR 22-", "32", "2:", " missing semicolon\r",
            "\nERROR: later error\n", "NOTE: done\n"]);
        if (late is not { Id: 42, Ok: false, Error: "ERROR 22-322: missing semicolon", Output: "listing" } ||
            late.Log is not { Length: > 1_000_000 and < 1_000_050 } || late.Log.Contains("ERROR"))
            throw new InvalidDataException("An error beyond the log display limit must fail the submission.");

        foreach (string message in new[] { "ERROR: failed", "error 42: failed", "错误 180-322：语句无效", "錯誤：欄位不存在" })
        {
            for (int split = 1; split < message.Length; split++)
            {
                var result = Collect(["NOTE: done\r", "\n\t" + message[..split], message[split..]]);
                if (result.Ok || result.Error != message)
                    throw new InvalidDataException($"Lost an error at split {split} in {message}.");
            }
        }

        var normal = Collect(["NOTE: ", "ERROR: quoted\r\n", "ERRORS: 0\n", "ERROR\n: not a marker\n",
            "NOTE: " + new string('x', 1_000_000), "ERROR: still the same line"], ["ERROR: printed data\n", .. Enumerable.Repeat(note, 32)]);
        if (!normal.Ok || normal.Output is not { Length: > 1_000_000 and < 1_000_050 })
            throw new InvalidDataException("Listing text and mid-line markers must not fail a successful submission.");
        if (Collect(["ERROR: text"], submitError: "COM failed") is not { Ok: false, Error: "COM failed" })
            throw new InvalidDataException("Preserve the original COM submit error.");
        var longMessage = Collect(["ERROR: " + new string('x', 504), "🐱", " trailing text\n"]);
        if (longMessage is not { Ok: false, Error.Length: 511 })
            throw new InvalidDataException("The error excerpt must not end in half a Unicode character.");
        Console.WriteLine("PASS late and chunked SAS log errors, truncated previews and buffer draining");
    }
}
