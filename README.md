# <img src="./desktop/assets/icon.png" width="38" height="38" alt=""> OpenIDE

[简体中文](./README.zh-CN.md) · [Repository](https://github.com/caovc/openide) · [Report an issue](https://github.com/caovc/openide/issues)

OpenIDE is a native desktop IDE for **data analysis with R and SAS**. It brings interactive sessions, data inspection and visualization into Lithe-IDEA’s editor, project explorer, search, terminal, Git tools and plugin system.

OpenIDE is under active development on [feat/data-science-workbench](https://github.com/caovc/openide/tree/feat/data-science-workbench). Build from source for now. The development build produces an executable named `openide`.

![OpenIDE with a live R data frame, console, variables and plot](./docs/screenshots/openide-workspace-light.png)

## Analysis workflow

| Feature | What to expect |
| --- | --- |
| R projects | Open a folder or an `.Rproj` file. Check the directory in the workspace trust prompt. The R process starts in that directory. |
| R editing | Install the R plugin for completion, hover help and diagnostics from Posit’s open-source [Ark](https://github.com/posit-dev/ark). Ark runs separately from the interactive R session. Objects created only in the console do not automatically appear in Ark. |
| R sessions | Run code and inspect console output, logs, variables, help and package documentation. Manage packages and use `renv` to initialize a project, check its status, take a snapshot or restore dependencies. |
| Data and output | Page through data frames, sort, filter and copy rows. Browse plot history and view htmlwidgets. Use an external browser on platforms without an embedded web view. |
| SAS | Windows only. Match the .NET service to the x64 or x86 COM registration. Browse libraries, build queries, organize program flows and inspect reports. Live SAS Workspace connectivity still needs verification on Windows. |
| AI agents | Connect Codex or Claude Agent through the [Agent Client Protocol](https://agentclientprotocol.com/). Install the appropriate CLI and sign in separately. |

## Arrange the workspace

Open a local analysis project or script to put the console below the editor. Variables and Packages sit above Plots, Viewer and Help on the right. Drag a sidebar icon to another dock area or use **… → Move to** in the pane header. Use the arrow to maximize a pane and **… → Restore data science layout** to reset the arrangement.

Open a data frame or SAS table in an editor tab, then drag the tab into a split to compare data with code. Drag a column boundary to resize it or double-click to fit. Combine up to eight filters and four sort keys. Row details reveal long cell values. CSV and TSV export includes the selected rows and columns on the current page. Formula protection is on by default. Missing values and empty strings both export as empty fields. When importing single-column files in R, set `blank.lines.skip = FALSE` to keep blank records.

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
3. Check the console below the editor. Open `cars` in Variables and inspect the scatter plot in Plots.

```r
cars <- subset(mtcars, cyl == 4)
summary(cars$mpg)
plot(cars$wt, cars$mpg, xlab = "Weight", ylab = "MPG")
```

Sessions run locally with your user permissions. Only run code you trust. Stopping or restarting a session discards its in-memory objects. Review `renv.lock` before restoring dependencies.

### Work with SAS

Follow the [Windows setup instructions](./integrations/sas/README.md), open a `.sas` file and start a session. Expand `SASHELP.CLASS` in Libraries to inspect columns, types and formats. Tasks cover visual queries, sorting, summaries, frequencies, plots, contents, correlation, regression and CSV import and export. Check the generated program and destination before running it or adding it to a process flow.

Save a flow as JSON, reopen it, reorder its steps or run them in sequence. A failed step stops the sequence. Results keeps recent code, logs, listings and reports for the current session. To produce ODS HTML5, enable it in Results and run a complete file, task or flow step. Single lines, selections and console input are sent unchanged.

![SAS query builder showing filters and aggregation for a sample table](./docs/screenshots/sas-tasks-query-dark-en.png)

### Let an agent work in your session

Install the [ACP plugin](./integrations/agents/README.md) and start or resume a conversation in a trusted local project. It exposes 13 MCP tools. Try “List R objects and open cars sorted by mpg descending” or “Inspect SASHELP.CLASS, filter by age and show the first 20 rows.” OpenIDE requests approval for each call. Review the code and data before granting access because the agent may send results to its model provider.

### Optional plugins

Build the plugins you need from the repository root. Use Node.js 22+ for the first two packaging scripts. Packaging the R plugin requires curl and either zip/unzip on Unix or tar.exe on Windows. The SAS build also requires the .NET 10 SDK. On Linux x86_64, run `bash scripts/openide/setup-cloud-dotnet.sh` and then `source .artifacts/integrations/dotnet/activate.sh` for the build SDK. In **Settings → Plugins**, choose **Install from Disk** and select the corresponding ZIP file under `.artifacts/integrations/`.

| Plugin | Build command | Runtime setup |
| --- | --- | --- |
| R language service | `node integrations/r/language/package.mjs` | Install R and set `R_HOME`. The plugin bundles Ark. |
| SAS | `node integrations/sas/scripts/package.mjs win-x64` | Add the directory containing the generated `OpenIDE.Sas.exe` to PATH and configure local SAS. |
| AI | `bash integrations/agents/build.sh` | Install [codex-acp](https://github.com/agentclientprotocol/codex-acp) or [claude-agent-acp](https://github.com/agentclientprotocol/claude-agent-acp). |

## Origins and license

OpenIDE is an independent project based on [1lck/Lithe-IDEA](https://github.com/1lck/Lithe-IDEA) at [`520752d1`](https://github.com/1lck/Lithe-IDEA/tree/520752d1ea5cb46828338780d660ddb8b5dadac7). It retains the upstream native UI, [Rust Core](https://github.com/Lithe-IDEA/Lithe-core-rust) integration and plugin architecture. Thanks to the Lithe-IDEA authors and contributors. The R workflow draws on [Positron](https://positron.posit.co/) and [JetBrains DataSpell](https://www.jetbrains.com/dataspell/).

This repository is licensed under the [Apache License 2.0](./LICENSE). Third-party components and reference data retain their own licenses.
