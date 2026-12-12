using System.Globalization;
using System.Text;

namespace OpenIDE.Sas;

internal static class Program
{
    internal static string Message(string en, string zh) =>
        CultureInfo.CurrentUICulture.TwoLetterISOLanguageName == "zh" ? zh : en;

    [STAThread]
    private static int Main(string[] args)
    {
        Console.InputEncoding = Console.OutputEncoding = new UTF8Encoding(false);
        switch (args)
        {
            case ["--version"]:
                Console.WriteLine($"OpenIDE.Sas {typeof(Program).Assembly.GetName().Version}");
                return 0;
            case ["--lsp"]:
                return new LanguageServer().Run(Console.OpenStandardInput(), Console.OpenStandardOutput());
            case ["--session", var outputDirectory]:
                Session.Run(Console.In, Console.Out, () => OperatingSystem.IsWindows()
                    ? new ComWorkspace(Path.GetFullPath(outputDirectory))
                    : throw new PlatformNotSupportedException(Message(
                        "SAS Workspace COM requires Windows.", "SAS Workspace COM 需要 Windows。")));
                return 0;
            default:
                Console.Error.WriteLine("Usage: OpenIDE.Sas --session OUTPUT_DIR | --lsp | --version");
                return 2;
        }
    }
}
