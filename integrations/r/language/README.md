# R (Posit Ark) for OpenIDE

The plugin adds R editing to Lithe’s existing language server client. It runs
[Posit Ark](https://github.com/posit-dev/ark/releases/tag/0.1.252) locally.
R scripts have completion, hover help, signature hints, diagnostics, definitions,
references, rename, symbols and folding, subject to the editor’s LSP support.
R Markdown and Quarto get syntax highlighting only.

## Build and install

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
   under `.artifacts/integrations/r-language/`. Review the language server
   launch permission and enable the plugin.
3. In a trusted workspace, open a `.R`, `.r`, `.Rscript`, `.Rprofile` or
   `Rprofile.site` file. Try completing `mea` or hovering over `mean(1:5)`.
   The R settings page has a per-project diagnostics toggle.

The package includes Ark, the adapter and all syntax data. It does not require
a separate Ark, Python, Jupyter installation or the R `languageserver` package.
The LSP kernel starts with `--vanilla` and has a separate global environment
from the console. Session-only objects and paths added by `.Rprofile`, including
automatic renv activation, are not inherited. A shared library location can be
specified in `R_LIBS_USER` before starting the editor.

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
syntax error, waits for diagnostics and shuts down the server.

## Third-party files

The Ark executable, LICENSE and NOTICE come from the release archive hashes
in `ark.lock.json`. The build includes the license files for the pure Go
ZeroMQ implementation and its Go dependencies. The two TextMate grammars
come from [REditorSupport/vscode-R-syntax](https://github.com/REditorSupport/vscode-R-syntax/tree/a7ee93b24cf3d1c49814ca686b4f8fbf151fdcd4/syntaxes)
under the included MIT license. The R grammar adds a first-line match for
extensionless Rscript files.
