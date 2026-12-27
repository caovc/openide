# <img src="./desktop/assets/icon.png" width="38" height="38" alt=""> OpenIDE

[简体中文](./README.zh-CN.md) · [Repository](https://github.com/caovc/openide) · [Report an issue](https://github.com/caovc/openide/issues)

OpenIDE is a native desktop IDE for **data analysis with R and SAS**. It brings interactive sessions, data inspection and visualization into Lithe-IDEA’s editor, project explorer, search, terminal, Git tools and plugin system.

OpenIDE is under active development on [feat/data-science-workbench](https://github.com/caovc/openide/tree/feat/data-science-workbench). The desktop executable is `openide`. Version **0.1.0** starts the independent [OpenIDE version history](./docs/releases/README.md). This is a development preview. Application updates come from caovc/openide. The plugin marketplace uses the Lithe-IDEA official index and the [Lithe Store](https://github.com/Lithe-IDEA/Lithe-store) community index.

![OpenIDE with a live R data frame, console, variables and plot](./docs/screenshots/openide-workspace-light.png)

## Analysis workflow

| Feature | What to expect |
| --- | --- |
| R projects | Open a folder or an `.Rproj` file. Check the directory in the workspace trust prompt. The R process starts in that directory. |
| Syntax highlighting | Offline R, SAS and R Markdown highlighting, including R chunks in Quarto. The original Lithe grammars remain available. Java files keep plain text editing and syntax colors. |
| R editing | Packaged builds include the [R plugin](./integrations/r/language/README.md). Starting R in a trusted local project brings up the language service, even without an open file. The editor and console use the active [Posit Ark](https://github.com/posit-dev/ark) kernel for completion, signatures and help. Scripts also have hover, diagnostics and navigation. |
| R debugging | Set a breakpoint in a local `.R` or `.Rscript` file and click the bug next to Run File. Hover over the gutter to check where a breakpoint resolved. Use conditions, hit counts or logpoints. Step through functions, inspect locals and the call stack, and watch expressions. |
| R sessions | Run code, read messages and warnings in the console, and inspect variables, help and package documentation. Manage packages and use `renv` to initialize a project, check its status, take a snapshot or restore dependencies. |
| Data and output | Page or scroll continuously through data frames, sort, filter and copy rows. Browse plot history and view htmlwidgets. Use an external browser on platforms without an embedded web view. |
| Import and jobs | Preview delimited text, Excel sheets, local SQLite data or statistical files and copy the R code before importing. Select a separator, decimal mark and rows to skip for text files. Excel requires `readxl`. Use `haven` for SAS, XPT, SPSS and Stata. For a SAS data set, choose a project-local `.sas7bcat` file to load value labels. SQLite requires `DBI` and `RSQLite`. Run project scripts in a separate R process and review selected results before importing them into the session. |
| SAS | Windows only. Match the .NET service to the x64 or x86 COM registration. Browse libraries, build queries, organize program flows and inspect reports. Live SAS Workspace connectivity still needs verification on Windows. |
| AI agents | Connect Codex or Claude Agent through the [Agent Client Protocol](https://agentclientprotocol.com/). Install the appropriate CLI and sign in separately. |

Try the [grid examples](./docs/development/openide-grid-demo.R) to compare column names and labels, inspect nested cells, or review missing values and distributions **on the current page or in the loaded window**. Right-click a cell to filter by its value or change sort priorities. Pause or resume individual conditions in the query dialog. The toolbar shows the match count and sort order. Check the selected row and column range in the export menu. After a computation, refresh named tables before copying data. On Linux and macOS, interrupt a long R calculation with Esc in the console to keep the session. The [widget examples](./docs/development/openide-widgets-demo.R) can open in the viewer or a browser. The [Shiny example](./docs/development/openide-shiny-demo.R) runs in the current R session until stopped from the external browser.

## Menus and session settings

On macOS, open **OpenIDE → Settings** (⌘,). On Windows and Linux, use **… → File → Settings** in the top left. In a project window, use **Data Science** to open the R or SAS settings directly, run a line, selection or script, manage sessions, show panels or restore the layout.

| Settings → Data Science | Options |
| --- | --- |
| [R](./docs/screenshots/checks/science-settings-r-light-default.png) | Choose `Rscript`, a CRAN mirror and additional package repositories, turn automatic console suggestions on or off, and select a pipe. Ctrl+Space still requests suggestions when automatic suggestions are off. |
| [SAS](./docs/screenshots/checks/science-settings-sas-light-default.png) | On Windows, select the `OpenIDE.Sas.exe` build matching the local SAS COM architecture and choose whether to keep the current panel after execution. [Other platforms](./docs/screenshots/checks/science-settings-sas-platform-default.png) show the system requirement. |

Choose an absolute path and click **Apply path**. Clear the field and apply to restore automatic discovery. For R, the selected `Rscript` identifies the installation that Ark will load for the next session. Running sessions keep their objects.

To use [Posit Air](https://github.com/posit-dev/air), choose its executable in R settings and apply the path. In a trusted project, press Ctrl+Alt+L (⌘⌥L on macOS) in a saved `.R` or `.Rscript` file. Select whole lines containing complete statements to format only those lines. Air uses the current editor buffer and project settings. One Undo reverts the change. Clear and apply the Air path to return formatting to the language service.

Entering the R layout in a trusted local project starts **one interactive Ark session** by default. Turn this off in **Settings → Data Science → R → Start R automatically**. A manual stop lasts until you start R again or reopen the project.

In **R Console → … → New R session**, choose a detected R installation or another `Rscript`. Up to four sessions per project can coexist, including sessions paired with reports or notebooks. Each keeps its own version, console, draft, history, variables and plots. Choose a session from the same menu to switch. Close open data tabs before switching. Check the session name and version before running code or stopping it.

`interactive()` returns `TRUE`. Messages, warnings and errors appear in R Console. Typing and manual completion use the attached Ark service with an unsaved draft of up to 16 KiB. It does not run the draft. While the service is unavailable, suggestions use the local snapshot. Try `stats::median(` and request parameter help with Ctrl+P (⌘P on macOS). See the [Shiny and widget checks](docs/development/openide-widget-checks.md).

During a long command, the console shows output as R writes it. Try `name <- readline("Name: ")`. Press Enter to reply or Esc to interrupt and keep the session. Replies stay out of command history. The default Ark password prompt masks typing. Only answer trusted R code, which can read and save your reply.

Press ⌘F on macOS or Ctrl+F on Windows and Linux to search the R console output. Enter moves to the next match, Shift+Enter to the previous one, and Esc closes the search. Ctrl+R searches command history.

## Arrange the workspace

In a local project, click **R** or **SAS** in the title bar or select a layout in the **Data Science** menu. Both layouts share the editor.

| Layout | Left | Below the editor | Top right | Bottom right |
| --- | --- | --- | --- | --- |
| R | Project | R Console, History | Variables, Packages | Plots, Viewer, Help |
| SAS | Project, Libraries | Log, SAS Console | Flow, Tasks | Results |

[Choose R panels](./docs/screenshots/checks/science-profile-options-r-dark-en.png) · [Choose SAS panels](./docs/screenshots/checks/science-profile-options-sas-dark-en.png) · [SAS layout preview](./docs/screenshots/checks/science-profile-preview-light-zh-Hans.png)

Click the panel icon beside **R / SAS** to choose analysis panels and workspace tools such as Terminal, Git and Agents. Drag a sidebar icon or choose **… → Move to** to dock a panel. Drag the dividers to resize it. Use the arrow to maximize a panel temporarily. **Reset this layout** affects only the selected preset. OpenIDE remembers the two arrangements separately and the last manual choice for each project. OpenIDE checks the project root for scripts and project files. SAS scripts without any R files there select the SAS layout. Mixed projects default to R.

Changing the layout preserves the current session and draft. If the languages differ, return to the original layout or confirm the switch in the console or the SAS log. **Stopping a session clears its in-memory objects.** Layout switching is unavailable during computation or a running flow. macOS and Linux can preview SAS layouts. Local SAS execution requires Windows.

Open a data frame or SAS table in an editor tab, then drag the tab into a split to compare data with code. Open up to eight data tabs. Temporary results reuse one preview tab. Drag a column boundary to resize it or double-click to fit. Combine up to eight filters and four sort keys. Row details reveal long cell values.

Hover over a column icon for its type and source metadata. In **… → Column headers**, choose names, labels or both. Unlabelled columns keep their names. R row names can be hidden or included in exports. Double-click a list, matrix or nested data-frame cell for a bounded structure preview.

Use a column’s filter to select a numeric or date range, match text, test for missing values or check multiple distinct values. Search runs across the column and respects applied filters on other columns. Each lookup returns up to 100 choices. Narrow the search to find more.

Pin fields to keep them in view while exploring wide tables. The R and SAS bridges can return up to 32 extra fields with the current rows. An unavailable field is identified by its column number. Use the [wide-table example](./docs/development/openide-jetbrains-grid-demo.R) to try duplicate column names, sorting and pinning. For named R tables, you can turn on automatic refresh after execution per tab. A failed refresh leaves the previous rows marked stale.

Drag or use Shift and the arrow keys to extend a rectangular selection. Click a row number for a row. Ctrl-click (⌘-click on macOS) a column header to add or remove a column. Shift-click to select a range and hold Ctrl or ⌘ as well to add a range. Selection covers rows already loaded when you click. Use Ctrl+C to copy the selection, Ctrl+Shift+C to copy the active cell and Ctrl+A to select the loaded rows and columns. On macOS use ⌘ in place of Ctrl. Turn on **Continuous scrolling** at the bottom to fetch adjacent rows. If selected rows leave the loaded window, the selection clears with a notice.

Save a selection as CSV or TSV, or use **… → Export all results** to keep the active filters and sort order. Exporting all results reserves the current session until completion or cancellation. A SAS result must fit in a single read of up to 500 rows and 100 columns. Formula protection is on by default. Missing values and empty strings both export as empty fields. When importing single-column files in R, set `blank.lines.skip = FALSE` to keep blank records.

### R objects, packages and help

- In **Variables**, switch between the global environment and read-only attached packages. Filter by type, class, hidden or built-in status. Clearing the global environment asks for confirmation and includes user objects hidden by the current filters. Expand a list, search its children or nested lists and insert the selected path into the console without running it.
- In **Variables → R workspace files**, load a trusted `.RData` or `.rda` file, review name conflicts, then add new objects or replace unprotected matches. Saving includes hidden global objects. Input files and uncompressed exports have a 64 MiB limit. R may execute code while loading an image. OpenIDE never restores it automatically. Whole-workspace export is blocked after a password is entered in that session.
- In **Packages**, enter up to 100 distinct package names separated by commas or spaces. Choosing a suggestion from CRAN or a configured repository only fills the name. Package help includes an index, links, navigation history and search within a topic. Check for updates, compare installed and proposed versions, review the destination library and retry failed updates.
- **Build** recognizes packages with a root `DESCRIPTION`. Build a source or binary package, run `R CMD check --no-manual` or confirm installation. Load source into the active session with `pkgload` or `devtools`. Use `devtools` for tests and documentation, or install `testthat` and `roxygen2` separately. Compiling native code needs a compiler. In an `renv` project, restore dependencies before building.

### Scripts, reports and notebooks

- Mark R cells with `# %%` or `# +`. Use the script toolbar to run a cell, run earlier cells or jump between sections such as `# Import ----`.
- In `.Rmd` and `.qmd` files, run individual R chunks or a batch. The end of each fence shows a short result. Open the output panel for full text and plots. Select a chunk in output history to reopen its live HTML widget in the viewer or a browser without rerunning the code. R Markdown uses the active console by default. Quarto starts a separate document session. Use the arrow next to HTML preview to render Word or PDF, then save the result. In narrow editors, use the overflow menu. Rendering runs document code and requires `rmarkdown` with Pandoc or Quarto. PDF also needs LaTeX. Try the [R Markdown](./docs/development/openide-report-demo.Rmd) or [Quarto](./docs/development/openide-report-demo.qmd) sample.
- Try the [R notebook](./docs/development/openide-notebook-demo.ipynb). Press Ctrl+Enter (⌘Enter on macOS) to run a code cell in place, or Shift+Enter to advance. Switch between the cell editor and JSON. Markdown preview stays local and saved active content is never executed on open. Run `DT::datatable(head(iris))` with DT installed to try an interactive cell. Reopen the result in Viewer or in your browser while the session and its widget history are available. The saved notebook contains a plain-text note for this widget.

## Build and run

Install Git, Make, the [pinned Go toolchain](./desktop/go.mod), Rust/Cargo and native build tools. On macOS, install Xcode Command Line Tools. See [Desktop CI](./.github/workflows/desktop-ci.yml) for Windows and Linux. The first build fetches the pinned Rust Core and Viva dependencies.

```bash
git clone -b feat/data-science-workbench https://github.com/caovc/openide.git
cd openide
make build
./scripts/desktop/with-ark.sh run -tags dev ./cmd/openide
```

### Run your first R analysis

1. Install R 4.2 or later and select its `Rscript` under **Settings → Data Science → R** if it is not detected. Run `install.packages("jsonlite")` in that R installation. Add `renv`, `htmlwidgets` and `DT` as needed.
2. Open a trusted local project and create `analysis.R`. Select the following code and press **Ctrl+Enter** (**⌘+Enter** on macOS). With no selection, the shortcut runs the R expression at the caret. The toolbar shows the range.
3. Check the console below the editor. Open `cars` in Variables and inspect the scatter plot in Plots.

```r
cars <- subset(mtcars, cyl == 4)
summary(cars$mpg)
plot(cars$wt, cars$mpg, xlab = "Weight", ylab = "MPG")
```

Separate script cells with `# %%` or `# +`. Run the current cell or the cells above it, or press **Shift+Enter** to run the current cell and advance. Empty cells never execute a neighbour.

The **R Console** has its own R icon. On startup it shows the running interpreter’s greeting, project and library. Enter continues an unfinished expression with indentation. Recall a failed command to edit it before running it again.

Sessions run locally with your user permissions. Only run code you trust. Stopping or restarting a session discards its in-memory objects. Review `renv.lock` before restoring dependencies.

The console uses the editor’s syntax colors for drafts and submitted code. After running `df <- iris`, type `df$` for columns or `stats::rn` for exports. The braces button requests suggestions. Tab accepts a suggestion. With automatic suggestions, Enter still evaluates the draft until you navigate the list. Expand objects in Variables to load children on demand. Dock History alongside the console to search and preview the most recent 100 commands. Select a command to preview it, then choose whether to recall, insert, copy or run it. Restarting the session clears this history.

| Action | Windows / Linux | macOS |
| --- | --- | --- |
| Submit a complete command or insert a line break | Enter or Shift+Enter | Enter or Shift+Enter |
| Request console completions | Ctrl+Space or Tab after a prefix | Ctrl+Space or Tab after a prefix |
| Request parameter help in R Console | Ctrl+P | ⌘P |
| Run the current script cell or report chunk | Ctrl+Shift+Enter | ⌘⇧Enter |
| Run preceding cells or chunks | Ctrl+Shift+Alt+P | ⌘⇧⌥P |
| Run the script or all eligible report chunks | Ctrl+Alt+R | ⌘⌥R |
| Search history, then Enter to recall, Tab to insert or Esc to cancel | Ctrl+R | Ctrl+R |
| Clear output and keep the draft and history | Ctrl+L | Ctrl+L or ⌘L in the console |
| Insert `<-` in an R script or console | Alt+Minus | Option+Minus |
| Insert a pipe | Ctrl+Shift+M | ⌘⇧M |

Choose the native R pipe `|>` (default) or `%>%` under **Settings → Data Science → R**, in the editor settings or in the console’s **…** menu. Load magrittr or tidyverse before running code that uses `%>%`.

Browse and zoom plots, save the original PNG, export a lossless TIFF or use JPEG and BMP with a white background. Supported base R graphics can also be exported to PDF or SVG. SVG requires Cairo. For eligible ggplot2 charts, OpenIDE can capture an SVG when ggplot2 opens the default graphics device with the optional R packages `Cairo` and `png` available. With `rsvg` available in the same R session, the captured SVG can also be saved as a vector PDF. The size preview shows the final page rounded to whole points. Mixed pages, raster images and custom drawing methods keep their bitmap exports. See [plot formats](integrations/r/session/README.md#导出矢量图).

To use objects already in your console, open a project R script, right-click in the editor and choose **Debug in Current R Session**. The same command is available from **Data Science**, Find Action and the R console’s **…** menu. The debugger reserves the idle session until it detaches. Changes made to the workspace survive Stop and Rerun. The red Stop button in the console stops the script and preserves the draft. If Ark cannot confirm that it stopped, OpenIDE disconnects completion from that kernel and asks you to restart the session.

For an isolated run, use **Debug R script in a separate session** or assign F5 to the debug command in the keymap. Ark starts a separate process in the project directory. Load data, packages and any `renv` environment in the script.

[View command history](./docs/screenshots/openide-r-history.png) · [View breakpoints, stack frames and watches](./docs/screenshots/openide-r-debug.png)

### Work with SAS

Follow the [Windows setup instructions](./integrations/sas/README.md), open a `.sas` file and start a session. Expand `SASHELP.CLASS` in Libraries to inspect columns, types and formats. Tasks cover visual queries, sorting, summaries, frequencies, plots, contents, correlation, regression and CSV import and export. Check the generated program and destination before running it or adding it to a process flow.

Query Builder joins two tables on up to eight pairs of matching columns. You can assign output aliases and set separate input and output row limits. Validate the SELECT before writing to a destination. Changing the query resets validation and write confirmation.

Switch between list and diagram views, reorder steps, open the log of a failed step and save or reopen a sequence as JSON. A failed step stops the sequence. Results keeps recent code, logs, listings and reports for the current session. To produce ODS HTML5, enable it in Results and run a complete file, task or flow step. Single lines, selections and console input are sent unchanged.

![SAS query builder showing filters and aggregation for a sample table](./docs/screenshots/sas-tasks-query-dark-en.png)

### Let an agent work in your session

Install the [ACP plugin](./integrations/agents/README.md) and start or resume a conversation in a trusted local project. It exposes 13 MCP tools. Try “List R objects and open cars sorted by mpg descending” or “Inspect SASHELP.CLASS and open the first 10 rows sorted by the third column in descending order.” Table tools support text search, up to eight column conditions and four sort keys. The agent must specify the rules and requested page for approval. Stop a running session before switching languages. OpenIDE requests approval for each call. Review the code and data before granting access because the agent may send results to its model provider.

### Plugin packages

The desktop installer seeds Ark on first launch. It updates its own unmodified, enabled plugin to compatible patch releases. Manual installations, disabled or removed plugins and competing R providers take precedence. The interactive console requires the verified plugin shipped with this build (0.2.15). When upgrading a manual installation, use the matching ZIP from the same package. The development launcher above embeds the plugin and needs Node.js 20+, curl and the platform archive utilities.

Build the plugins you need from the repository root. Use Node.js 22+ for the first two packaging scripts. Packaging the R plugin requires curl and either zip/unzip on Unix or tar.exe on Windows. The SAS build also requires the .NET 10 SDK. On Linux x86_64, run `bash scripts/openide/setup-cloud-dotnet.sh` and then `source .artifacts/integrations/dotnet/activate.sh` for the build SDK. In **Settings → Plugins**, choose **Install from Disk** and select the corresponding ZIP file under `.artifacts/integrations/`.

| Plugin | Build command | Runtime setup |
| --- | --- | --- |
| R language service and debugger | `node integrations/r/language/package.mjs` | The plugin includes Ark. Select an R installation with `jsonlite` via `Rscript`. If overriding `R_HOME`, use the output of `R RHOME`. |
| SAS | `node integrations/sas/scripts/package.mjs win-x64` | Configure local SAS. Choose the generated `OpenIDE.Sas.exe` in **Settings → Data Science → SAS** and click **Apply path**, or add its directory to PATH. |
| AI | `bash integrations/agents/build.sh` | Install [codex-acp](https://github.com/agentclientprotocol/codex-acp) or [claude-agent-acp](https://github.com/agentclientprotocol/claude-agent-acp). |

## Development and verification

[Data science icon reference](./docs/development/openide-science-icons.md) · [UI checks and screenshots](./docs/development/openide-ui-checks.md) · [R widget and Shiny checks](./docs/development/openide-widget-checks.md) · [Apple Silicon setup](./docs/development/macos-arm64.md)

The [75 data viewer checks](./docs/development/openide-grid-gap.md), [PyCharm and JetBrains grid comparison](./docs/development/openide-jetbrains-grid-gap.md), [R workflow checklist](./docs/development/openide-r-gap.md) and [SAS Enterprise Guide comparison](./docs/development/openide-sas-gap.md) track implementation gaps, priorities, test procedures and sources in Chinese.

## Origins and license

OpenIDE is an independent project based on [1lck/Lithe-IDEA](https://github.com/1lck/Lithe-IDEA) at [`520752d1`](https://github.com/1lck/Lithe-IDEA/tree/520752d1ea5cb46828338780d660ddb8b5dadac7). It retains the upstream native UI, [Rust Core](https://github.com/Lithe-IDEA/Lithe-core-rust) integration and plugin architecture. Thanks to the Lithe-IDEA authors and contributors. The R workflow draws on [Positron](https://positron.posit.co/) and [JetBrains DataSpell](https://www.jetbrains.com/dataspell/).

This repository is licensed under the [Apache License 2.0](./LICENSE). Third-party components and reference data retain their own licenses.
