# R (Posit Ark) for OpenIDE

The plugin connects OpenIDE’s language client and native Debug window to R. It runs
[Posit Ark](https://github.com/posit-dev/ark/releases/tag/0.1.252) locally.
R scripts have completion, hover help, signature hints, diagnostics, definitions,
references, rename, symbols and folding, subject to the editor’s LSP support.
R Markdown and Quarto get syntax highlighting only.

## Build and install

Packaged OpenIDE includes this plugin. The first launch installs it into the
user plugin directory. OpenIDE applies newer bundled patches to its own
enabled, unmodified installation when the requested permissions and program
declarations stay within the previous approval. Manual installs, disabled
or removed plugins and competing R providers take precedence. Local development builds and manual upgrades use the ZIP below.
Starting a console session in a trusted local project starts the R language service
even with no source document open. Opening a script reuses that server.
Ordinary typing and Tab use the local runtime index. An explicit completion
(Ctrl+Space or the braces button) can also query the local Ark server with
a temporary, unsaved draft up to 16 KiB. Only identifier, function and
argument suggestions are accepted. No draft is evaluated or saved.

Use Go 1.26 or later, Node.js 20 or later and curl. On Unix install zip and
unzip. On Windows the build uses the system tar.exe. From the repository root run

```sh
node integrations/r/language/package.mjs
```

The build targets the machine running Node. It verifies the upstream archive
against `ark.lock.json` before unpacking. For an offline Ark build, place the
official zip at `.artifacts/r-env/ark.zip` or set `OPENIDE_ARK_ZIP` to its path.
Go still needs the dependencies in `go.sum` available locally or via a proxy.

1. Install **R 4.2 or newer** with its shared library. Set `R_HOME` to the
   directory printed by `R RHOME` or put R on the editor process’s PATH.
2. In Plugins, use **Install from Disk** and select the platform-specific zip
   under `.artifacts/integrations/r-language/`. Review the language server and
   debugger launch permissions, then enable the plugin. If upgrading from
   0.1.0, install the new archive to add the debugger.
3. In a trusted workspace, open a `.R`, `.r`, `.Rscript`, `.Rprofile` or
   `Rprofile.site` file. Try completing `mea` or hovering over `mean(1:5)`.
   The R settings page has a per-project diagnostics toggle.

The package includes Ark, the adapter and all syntax data. It does not require
a separate Ark, Python, Jupyter installation or the R `languageserver` package.
The LSP kernel starts with `--vanilla` and has a separate global environment
from the console. Session-only objects and paths added by `.Rprofile`, including
automatic renv activation, are not inherited. A shared library location can be
specified in `R_LIBS_USER` before starting the editor.

On macOS, version 0.2.1 of the adapter checks both `lib/libR.dylib` and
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

Debugging starts a separate Ark kernel in the project directory. Define the
objects and load the packages the script needs, including explicit renv
activation when applicable. Expressions evaluated during a stop can change
the debugged process. The ordinary R console and its object viewer keep
their own state. Attaching to a live console, debugging R Markdown chunks
and remote targets are outside this adapter's launch mode.

## Protocol and checks

The Go adapter starts a local Ark kernel using the Jupyter registration
handshake. A temporary, user-private file in the host’s workspace state
directory supplies a fresh signing key. The adapter checks signed messages,
waits for `iopub_welcome`, opens the `lsp` comm and forwards LSP frames
bidirectionally between stdio and Ark’s loopback socket. It requests kernel
shutdown on disconnect and reaps the child process.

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
OPENIDE_TEST_R_PLUGIN="$PWD/.artifacts/integrations/r-language/io.github.caovc.r" \
  ./scripts/desktop/desktop-go.sh test -tags 'dev vivahead lithevisual' \
  -count=1 -run '^TestVisualScienceDebugR$' ./internal/workbench
```

## Third-party files

The Ark executable, LICENSE and NOTICE come from the release archive hashes
in `ark.lock.json`. The build includes the license files for the pure Go
ZeroMQ implementation and its Go dependencies. The two TextMate grammars
come from [REditorSupport/vscode-R-syntax](https://github.com/REditorSupport/vscode-R-syntax/tree/a7ee93b24cf3d1c49814ca686b4f8fbf151fdcd4/syntaxes)
under the included MIT license. The R grammar adds a first-line match for
extensionless Rscript files.
