# R (Posit Ark) for OpenIDE

The plugin connects the R console, language client and native Debug window to Ark. It runs
[Posit Ark](https://github.com/posit-dev/ark/releases/tag/0.1.252) locally.
R scripts have completion, hover help, signature hints, diagnostics, definitions,
references, rename, symbols and folding, subject to the editor’s LSP support.
For R Markdown and Quarto, the language plugin does not provide whole-document LSP support.
The workbench highlights R chunks and runs them in the active or a dedicated Ark session.

The adapter in 0.2.7 accounts for the UTF-8 byte offsets that Ark 0.1.252
uses in parameter labels. It converts matching signature replies to UTF-16
and, when necessary, keeps the active parameter and its documentation
within the editor’s length limits. This works in an attached console and
in a standalone language server. Other replies retain their original bytes.

## Build and install

Packaged OpenIDE includes this plugin. The first launch installs it into the
user plugin directory. OpenIDE applies newer bundled patches to its own
enabled, unmodified installation when the requested permissions and program
declarations stay within the previous approval. Manual installs, disabled
or removed plugins and competing R providers take precedence. The console requires the verified plugin included with this build (0.2.15).
A manual install must match the bundled files. For a development build, run
`./scripts/desktop/with-ark.sh run -tags dev ./cmd/openide` at the repo root.

Entering the R layout in a trusted local project starts the R console and
language service by default. Settings → Data Science → R lets you opt out.
Opening a script reuses the live kernel. When a script already has an editor-only
server, starting the console reconnects that editor to the active environment.
Automatic and explicit completion (Ctrl+Space or the braces button) query
the attached Ark language service with a temporary draft of up to 16 KiB.
Tab accepts a candidate. Only when the service is absent does the console
use the local runtime index. It never executes or saves a completion draft.
Try a package name, a data-frame column after `$`, or a function argument.

In **R Console → … → New R session**, select a different R installation
to compare versions. The default layout starts one session. A project can
hold up to four, including document sessions. Variables, output, drafts and
plots follow the active session. Close open data tabs before switching.

Use Go 1.26 or later, Node.js 20 or later and curl. On Unix install zip and
unzip. On Windows the build uses the system tar.exe. From the repository root run

```sh
node integrations/r/language/package.mjs
```

The build targets the machine running Node. It verifies the upstream archive
against `ark.lock.json` before unpacking. For an offline Ark build, place the
official zip at `.artifacts/r-env/ark.zip` or set `OPENIDE_ARK_ZIP` to its path.
Go still needs the dependencies in `go.sum` available locally or via a proxy.

1. Install **R 4.2 or newer** with its shared library and the `jsonlite` package.
   Select `Rscript` in R settings, or put R on the editor process’s PATH.
   If overriding `R_HOME`, use the directory printed by `R RHOME`.
2. In Plugins, use **Install from Disk** and select the platform-specific zip
   under `.artifacts/integrations/r-language/`. Review the language server and
   debugger launch permissions, then enable the plugin. If upgrading from
   0.1.0, install the new archive to add the debugger.
3. In a trusted workspace, open a `.R`, `.r`, `.Rscript`, `.Rprofile` or
   `Rprofile.site` file. Try completing `mea` or hovering over `mean(1:5)`.
   The R settings page has a per-project diagnostics toggle.

The package includes Ark, the adapter and all syntax data. It does not require
a separate Ark, Python, Jupyter installation or the R `languageserver` package.
The console runs in an interactive Ark kernel with `--vanilla`. If
`jsonlite` is missing, use **Install jsonlite…** in the R console to review
the selected version, personal library and CRAN mirror. A successful install
starts a new console without replaying the failed command. For a custom
library or an existing broken package, install or repair it in R first.
The R bridge is sourced once into
the kernel and implements object, table, package, plot and documentation
operations there. A language server restart preserves session variables.
Set `R_LIBS_USER` before launch to select a shared library directory.

For interactive submissions, the adapter uses the kernel's signed Jupyter
stdin channel. It correlates each reply with a single prompt and execution.
Press Enter to answer `readline()` or Esc to interrupt the calculation.
The desktop keeps answers out of command history. The default Ark
`askpass` callback requests a masked field and preserves surrounding spaces.
The running R code receives your answer and may store or print it. Only
supply secrets to code you trust. Agent calls and background requests
cannot open an input prompt.

The console can also interrupt a local package load started in the Build
panel. OpenIDE waits for that submission's readiness event before sending
the interrupt. A late click cannot interrupt the next command. Interrupting
an R hook may leave side effects from code which has already run.

Version 0.2.15 discards an incomplete DAP message when shared debugging is canceled. OpenIDE stops sending queued requests at cancellation, so a pending evaluation cannot run after the user stops debugging. A normal close still drains requests in order.

Version 0.2.14 passes ordinary expressions, quoted braces, comments and function bodies straight to Ark. This avoids an extra lookup of a user-defined `::` binding in the selected frame. For a block or conditional, the adapter checks the entire expression for unsupported control flow before evaluating the first statement. This check cannot predict what an existing function will do when called.

Version 0.2.13 waits for the interrupted script to finish before confirming Stop, even immediately after Continue. It cancels repeated input prompts. On macOS and Linux it also interrupts an in-progress evaluation on the kernel control thread. Queued watches are discarded on Stop. Watches can evaluate a block or a top-level conditional in its original frame. Run loops and nested control flow in a function or script. An expression that enters another browser via user-defined code may still prevent Ark from detaching. A failed cleanup requires a session restart.

Version 0.2.12 supports an explicit debug run in the current interactive R console. The desktop reserves the existing private session pipes for DAP, removing breakpoints and condition filters before releasing the console. A normal launch with `--dap` still has its own kernel. Both modes interrupt unexpected input requests instead of waiting for an invisible prompt.

Version 0.2.11 can report the class of a paused R condition through DAP
`exceptionInfo` when the desktop opts in. The adapter uses the class
supplied by Ark for the current stop. It never evaluates the condition
again or classifies a translated message by its wording.

Version 0.2.10 preserves server ordering for mixed lists containing both
named and unnamed items. An empty label is a legitimate anonymous item.
An absent, null or non-string label still leaves the response untouched.

Version 0.2.9 applies Ark's LSP `sortText` before editors, notebooks and
the console limit their suggestions. This keeps the default Tab choice
consistent when an index offers a quoted field and an R function together.
The adapter preserves snippet edits, resolve data and completion defaults.
Lists without sort keys keep their original order. Frames over 8 MiB and
lists with more than 65,536 entries bypass the adapter's ordering step.

Version 0.2.8 extends the same request-scoped interrupt to variable searches.
The desktop waits for the current search to enter R before it can cancel
the scan. A subsequent search and the console keep the same process.

While R reads a named table, use the stop button in the grid to interrupt
the read and keep the last page visible. This also works when a table
refreshes automatically after execution. The separate pause button turns
off future automatic refreshes. Full-result exports retain their own
progress and cancellation controls.

When debugging a script, its last continue or step can complete at the
same time as the script itself. The adapter waits for the matching control
reply, execution result and idle notification before reporting termination.
Disconnect and Stop can still end the session during that wait.

On macOS, the adapter checks both `lib/libR.dylib` and
`library/base/DESCRIPTION`. Homebrew exposes a library link in the package
prefix, while the actual R home is usually under `lib/R`. If the log reports
“Can't detect R version”, run `R RHOME` in Terminal and check any explicit
`R_HOME` override. A custom value must name that runtime directory. To
upgrade a manually installed plugin, install the new ZIP from disk and
restart the R language server.

## Debug an R script

Save a script as `.R` or `.Rscript` inside a trusted local project.
Use the editor gutter to set a breakpoint on `total <- sum(values)` below.

```r
summarise <- function(values) {
  total <- sum(values)
  mean_value <- total / length(values)
  print(mean_value)
}
summarise(c(1, 3, 8))
```

Choose **Debug** from the editor context menu, or use the bug icon next to
**Run File** in the science panel. The native Debug window shows stack frames,
variables and output. Step over the assignment and inspect `total` or add
`total / length(values)` to Watches. Use Step Into and Step Out for nested
functions, Continue to run to the next breakpoint or completion, and Stop
to end the debug process. Rerun starts a fresh process.

The default launch starts a separate Ark kernel in the project directory. Define the
objects and load the packages the script needs, including explicit renv
activation when applicable. Expressions evaluated during a stop can change
the debugged process. The ordinary R console and its object viewer keep
their own state. Remote targets and R Markdown chunks are outside this
launch mode.

## Protocol and checks

The adapter starts the local kernel using Jupyter registration. In
`--session` mode the desktop owns a private temporary directory for
signed connection details, the dispatcher, bounded request and response
files, and session artifacts. The language transport receives the directory
for this workspace only after the package and workspace trust checks.
It opens the `lsp` comm and forwards stdio frames to Ark over loopback.
Disconnecting the language service leaves the console running. Stopping
the session releases its process tree and temporary state. Installed
application and plugin files stay read-only.

For a debug run in a live console the adapter uses Ark's notebook transport
with interactive R enabled. It accepts one exclusive `arkDebug` dialogue on
the session pipes. Framed DAP chunks use base64 with an outer request ID
and a maximum of 64 KiB per chunk. The inner execution ID scopes results to
that script. A clean exit, Stop or `arkDebugEnd` detaches the debugger,
clears its breakpoints and condition filters and returns a final receipt.
Scripts execute via `base::source()` with the console's working directory
and can change its workspace. Calling `quit()` ends the console too.

After packaging, run the unit tests and the test against the real R installation

```sh
cd integrations/r/language
go test ./...
node --test ark.test.mjs
```

The integration test opens a UTF-8 file, requests completion, definition,
hover, signature help and document symbols, edits the file to introduce a
syntax error, waits for diagnostics and shuts down the server. The debugger
tests use the same executable with `--dap`. The bridge forwards DAP requests
over Ark's signed Jupyter control channel and normalizes file URIs, thread
IDs and output events for the native client. After the client configures
breakpoints it runs the script with `source()` in the private kernel.

To test the full desktop path after building the plugin, run from the repository root

```sh
./scripts/desktop/with-ark.sh test -tags 'dev vivahead lithevisual' \
  -count=1 -run '^Test(VisualScienceArk|VisualScienceDebugR|ScienceAutoStart|ArkSession)' \
  ./internal/workbench ./internal/datasession
```

## Third-party files

The Ark executable, LICENSE and NOTICE come from the release archive hashes
in `ark.lock.json`. The build includes the license files for the pure Go
ZeroMQ implementation and its Go dependencies. The two TextMate grammars
come from [REditorSupport/vscode-R-syntax](https://github.com/REditorSupport/vscode-R-syntax/tree/a7ee93b24cf3d1c49814ca686b4f8fbf151fdcd4/syntaxes)
under the included MIT license. The R grammar adds a first-line match for
extensionless Rscript files.
