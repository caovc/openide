# OpenIDE

[简体中文](./README.zh-CN.md) · [Repository](https://github.com/caovc/openide) · [Report an issue](https://github.com/caovc/openide/issues)

OpenIDE is a native desktop IDE for **data analysis with R and SAS**. It brings interactive sessions, data inspection and visualization into Lithe-IDEA’s editor, project explorer, search, terminal, Git tools and plugin system.

OpenIDE is under active development on [feat/data-science-workbench](https://github.com/caovc/openide/tree/feat/data-science-workbench). Build from source for now. The development build produces an executable named `openide`.

## Analysis workflow

| Feature | What to expect |
| --- | --- |
| R projects | Open a folder or an `.Rproj` file. Check the directory in the workspace trust prompt. The R process starts in that directory. |
| R editing | Install the R plugin for completion, hover help and diagnostics from Posit’s open-source [Ark](https://github.com/posit-dev/ark). Ark runs separately from the interactive R session. Objects created only in the console do not automatically appear in Ark. |
| R sessions | Run code and inspect console output, logs, variables, help and package documentation. Manage packages and use `renv` to initialize a project, check its status, take a snapshot or restore dependencies. |
| Data and output | Page through data frames, sort, filter and copy rows. Browse plot history and view htmlwidgets. Use an external browser on platforms without an embedded web view. |
| SAS | Windows x64 only. The language and execution services use .NET. Execution requires a local SAS installation and registered Workspace COM components. Live COM connectivity still needs verification on Windows. |
| AI agents | Connect Codex or Claude Agent through the [Agent Client Protocol](https://agentclientprotocol.com/). Install the appropriate CLI and sign in separately. |

## Build and run

Install Git, Make, the [pinned Go toolchain](./desktop/go.mod), Rust/Cargo and native build tools. On macOS, install Xcode Command Line Tools. See [Desktop CI](./.github/workflows/desktop-ci.yml) for Windows and Linux. The first build fetches the pinned Rust Core and Viva dependencies.

```bash
git clone -b feat/data-science-workbench https://github.com/caovc/openide.git
cd openide
make build
./scripts/desktop/desktop-go.sh run ./cmd/openide
```

### Run your first R analysis

1. Install R and make `Rscript` available on the IDE’s PATH. In R, run `install.packages("jsonlite")`. Install `renv`, `htmlwidgets` and `DT` as needed.
2. Open a trusted local project and create `analysis.R`. Select the following code and press **Ctrl+Enter** (**⌘+Enter** on macOS). With no selection, the shortcut runs the current line.
3. Check the console in the Data Science tool window. Open `cars` in Variables and inspect the scatter plot in Plots.

```r
cars <- subset(mtcars, cyl == 4)
summary(cars$mpg)
plot(cars$wt, cars$mpg, xlab = "Weight", ylab = "MPG")
```

Sessions run locally with your user permissions. Only run code you trust. Stopping or restarting a session discards its in-memory objects. Review `renv.lock` before restoring dependencies.

### Optional plugins

Build the plugins you need from the repository root. Use Node.js 22+ for the first two packaging scripts. Packaging the R plugin requires curl and either zip/unzip on Unix or tar.exe on Windows. The SAS build also requires the .NET 10 SDK. In **Settings → Plugins**, choose **Install from Disk** and select the corresponding ZIP file under `.artifacts/integrations/`.

| Plugin | Build command | Runtime setup |
| --- | --- | --- |
| R language service | `node integrations/r/language/package.mjs` | Install R and set `R_HOME`. The plugin bundles Ark. |
| SAS | `node integrations/sas/scripts/package.mjs` | Add the directory containing the generated `OpenIDE.Sas.exe` to PATH and configure local SAS. |
| AI | `bash integrations/agents/build.sh` | Install [codex-acp](https://github.com/agentclientprotocol/codex-acp) or [claude-agent-acp](https://github.com/agentclientprotocol/claude-agent-acp). |

## Origins and license

OpenIDE is an independent project based on [1lck/Lithe-IDEA](https://github.com/1lck/Lithe-IDEA) at [`520752d1`](https://github.com/1lck/Lithe-IDEA/tree/520752d1ea5cb46828338780d660ddb8b5dadac7). It retains the upstream native UI, [Rust Core](https://github.com/Lithe-IDEA/Lithe-core-rust) integration and plugin architecture. Thanks to the Lithe-IDEA authors and contributors. The R workflow draws on [Positron](https://positron.posit.co/) and [JetBrains DataSpell](https://www.jetbrains.com/dataspell/).

This repository is licensed under the [Apache License 2.0](./LICENSE). Third-party components and reference data retain their own licenses.
