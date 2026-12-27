# <img src="./desktop/assets/icon.png" width="38" height="38" alt=""> OpenIDE

[English](./README.md) · [项目仓库](https://github.com/caovc/openide) · [问题反馈](https://github.com/caovc/openide/issues)

OpenIDE 是面向 **R 和 SAS 数据分析**的原生桌面 IDE。它沿用 Lithe-IDEA 的编辑器、项目树、搜索、终端、Git 和插件体系，让你在同一个工作区里编写脚本、执行代码、查看对象和核对结果。

当前版本 **0.1.0** 是开发预览版，在 [feat/data-science-workbench](https://github.com/caovc/openide/tree/feat/data-science-workbench) 分支开发。桌面程序名为 `openide`。[版本记录](./docs/releases/README.md)和应用更新由 caovc/openide 独立维护。插件市场继续使用 Lithe-IDEA 官方索引和 [Lithe Store 社区商店](https://github.com/Lithe-IDEA/Lithe-store)。

![OpenIDE 中文工作台中的 R 数据框、变量、控制台和散点图](./docs/screenshots/openide-workspace-dark.png)

## 分析工作流

| 功能 | 用法与边界 |
| --- | --- |
| R 项目 | 打开项目文件夹或 `.Rproj`，检查信任提示中的目录。R 会话使用项目目录作为工作目录。 |
| 内置高亮 | 支持 R、SAS、R Markdown 和 Quarto 中的 R 代码块。保留 Lithe 原有语法高亮，包括 `.java`。Java 文件仅用于文本编辑和高亮。 |
| R 编辑 | 安装包内置 [R 插件](./integrations/r/language/README.md)。在受信任的本地项目里启动 R，即使未打开脚本也能启动语言服务。编辑器和控制台使用活动 [Posit Ark](https://github.com/posit-dev/ark) 内核提供的补全、函数签名与帮助。脚本中还可悬停查看文档、检查诊断和跳转。 |
| R 调试 | 在项目内的 `.R` 或 `.Rscript` 脚本左侧设置断点，点击运行文件旁的调试按钮。悬停在断点上核对实际位置。可加条件、命中次数或日志点，也能单步执行、检查调用栈与局部变量、监视表达式。 |
| R 会话 | 执行代码，在 R 控制台查看输出、消息和警告，检查变量、帮助和包文档。可加载和管理包，使用 `renv` 初始化环境、检查状态、生成快照和还原项目依赖。 |
| 数据与输出 | 分页或连续滚动查看数据框，按列排序、筛选和复制数据。查看图表历史和 htmlwidgets，缺少内嵌网页支持时可用浏览器打开。 |
| 导入与作业 | 在项目树或变量面板预览分隔文本、Excel、SQLite 与统计文件，核对 R 代码后导入。文本可设置分隔符、小数点和跳过行数。Excel 需要 `readxl`，SQLite 需要 `DBI` 和 `RSQLite`。用 `haven` 读取 SAS、XPT、SPSS 和 Stata 文件，SAS 数据集可配合项目内的 `.sas7bcat` 载入值标签。可用独立进程运行项目脚本，再选择要带回当前会话的结果。 |
| SAS | Windows 专用的 .NET 语言服务和执行服务。按本机 COM 位数选择 x64 或 x86。可浏览逻辑库、生成查询和分析程序、组织流程、检查日志和报表。实际 COM 连接仍需 Windows 环境验证。 |
| AI 智能体 | 通过 [ACP](https://agentclientprotocol.com/) 接入 Codex 或 Claude Agent。需要单独安装对应的命令行工具并完成登录。 |

运行[数据表示例](./docs/development/openide-grid-demo.R)，切换列名和标签、查看嵌套对象，或在列概览里检查**当前页或已加载范围**的缺失值与分布。右键单元格可按值筛选或调整排序。在「筛选与排序」中可暂停、恢复单条条件。工具栏下方显示匹配数和排序顺序，导出菜单显示所选行列范围。重新计算后请先刷新命名表。Linux 和 macOS 可在控制台按 Esc 中断耗时计算并保留 R 会话。[网页组件示例](./docs/development/openide-widgets-demo.R)可在查看器或外部浏览器打开。[Shiny 示例](./docs/development/openide-shiny-demo.R)会占用当前 R 会话，点击外部网页上的「停止应用」后才能继续执行命令。

## 菜单与会话设置

macOS 用 **OpenIDE → 设置**（⌘,），Windows 和 Linux 用左上角 **… → 文件 → 设置**。在项目窗口的 **数据科学** 菜单里，可以直接进入 R 或 SAS 设置，运行当前行、选区或整个脚本，管理会话，显示面板或恢复布局。

| 设置 → 数据科学 | 可配置的行为 |
| --- | --- |
| [R](./docs/screenshots/checks/science-settings-r-dark-default.png) | 指定 `Rscript`、CRAN 镜像与附加包源，开关控制台自动补全，选择管道符。关闭自动补全后仍可用 Ctrl+空格手动请求候选。 |
| [SAS](./docs/screenshots/checks/science-settings-sas-light-default.png) | Windows 上指定与本机 SAS COM 位数匹配的 `OpenIDE.Sas.exe`，设置执行后是否保持在当前面板。其他系统显示平台说明。 |

为当前用户选择可执行文件的绝对路径并点 **应用路径**，下次启动会话时生效。清空路径并应用可恢复自动查找。所选 `Rscript` 用于定位下次启动 Ark 时加载的 R 版本。正在运行的会话和对象保持不变。

如需 [Posit Air](https://github.com/posit-dev/air)，在 R 设置中选择其可执行文件并应用路径。在受信任项目中打开已保存的 `.R` 或 `.Rscript` 文件，按 Ctrl+Alt+L（macOS 为 ⌘⌥L）格式化全文，或按整行选中一段完整语句后只整理选区。Air 使用当前编辑器内容和项目设置，改动可以一次撤销。清空 Air 路径并应用后恢复语言服务的格式化行为。

在受信任的本地项目中切到 R 布局，OpenIDE 默认启动**一个交互式 Ark 会话**。可在「设置 → 数据科学 → R」中关闭「自动启动 R 会话」。手动停止后，切换面板不会重启会话。可手动启动或重新打开项目。

在「R 控制台 → … → 新建 R 会话」选择检测到的 R 版本或手动选择 `Rscript`。同一项目最多保留四个会话，包括与报告或笔记本配对的专属会话。各自保留 R 版本、输出、草稿、历史、变量和图表。在同一菜单里选择会话即可切换。切换前先关闭数据表标签，执行代码或停止会话前核对会话名与版本。

`interactive()` 返回 `TRUE`。消息、警告和错误直接显示在 R 控制台。自动与手动补全会将当前草稿（最多 16 KiB）临时发给已连接的本机 Ark 服务。草稿不会保存或执行。未连接时使用本地快照提供建议。试着输入 `stats::median(`，按 Ctrl+P（macOS 为 ⌘P）查看参数提示。参见 [Shiny 和 htmlwidgets 验收说明](docs/development/openide-widget-checks.md)。

长任务运行时，R 写出的内容会陆续显示在控制台。试着运行 `name <- readline("姓名：")`，按 Enter 发送回答，按 Esc 中断并保留会话。回答不写入命令历史。默认密码提示会遮蔽输入内容。正在执行的 R 代码可以读取并保存回答，请只向可信代码提供密码。

在 R 控制台按 ⌘F 或 Ctrl+F [查找输出](docs/development/openide-r-gap.md#在-r-控制台查找输出)。Enter 跳到下一处，Shift+Enter 跳到上一处，Esc 关闭。按 Ctrl+R 查找命令历史。

## 工作台布局

在本地项目的标题栏单击 **R** 或 **SAS** 即可切换，也可从 **数据科学** 菜单选择布局。两套布局共用编辑器。

| 布局 | 左侧 | 编辑器下方 | 右上 | 右下 |
| --- | --- | --- | --- | --- |
| R | 项目 | R 控制台、历史 | 变量、包管理 | 图表、查看器、帮助 |
| SAS | 项目、逻辑库 | 日志、SAS 控制台 | 流程、任务 | 结果 |

[R 面板选择](./docs/screenshots/checks/science-profile-options-r-light-zh-Hans.png) · [SAS 面板选择](./docs/screenshots/checks/science-profile-options-sas-light-zh-Hans.png) · [SAS 布局预览](./docs/screenshots/checks/science-profile-preview-light-zh-Hans.png)

点击 **R / SAS** 旁的分区图标，勾选分析面板和项目、终端、Git、AI 等工具。拖动侧栏图标或使用 **… → 移动到** 调整停靠区，拖动分隔条调整宽度和高度。面板的右上箭头可以临时最大化。**恢复此布局** 只重置当前预设。两套布局分别保存，每个项目单独记住上次手动选择。首次打开时只检查项目根目录。在根目录检测到 SAS 脚本且未检测到 R 文件时，默认采用 SAS 布局。混合项目优先采用 R 布局。

切换布局会保留当前会话和草稿。新布局与会话语言不同时，可切回原布局，或在控制台或 SAS 日志面板确认切换会话。**停止旧会话会清除内存中的对象**。计算或流程正在执行时，布局切换暂时不可用。macOS 和 Linux 可预览 SAS 布局，执行 SAS 需要 Windows。

双击数据框或 SAS 表，在编辑器标签页中查看数据。可以同时打开最多 8 张表，临时表达式共用一个预览标签。可以拖动标签到另一个编辑器分栏，拖动列边界调整宽度、双击自适应，组合最多 8 条筛选条件和 4 个排序键。行详情可查看完整单元格。

悬停在类型图标上查看具体类型、标签、格式和可用的存储长度。在 **… → 列标题** 中选择列名、列标签或两者。无标签的列始终显示列名。R 行名可单独隐藏，也可选择随选区复制或导出。双击包含列表、矩阵或嵌套数据框的单元格可查看有长度限制的结构预览。

通过表头的筛选按钮设数值和日期区间、匹配文本、检查缺失值或多选不同的值。搜索覆盖整列，沿用其他列已应用的筛选条件。每次最多返回 100 个候选，缩小搜索范围可查找更多。

横向翻阅宽表时，可固定需要对照的列。R 和 SAS 每次读取当前行时可附带最多 32 个页外字段，无法读取的列会标出列号。用[宽表示例](./docs/development/openide-jetbrains-grid-demo.R)试试同名列、排序与固定。具名 R 表可以按标签分别启用执行后自动刷新。刷新失败时保留上次结果并标明可能已过期。

拖动或按 Shift 加方向键扩展矩形选区，单击行号选整行。按住 Ctrl（macOS 用 ⌘）点表头可增减整列，按住 Shift 点表头选连续多列，同时按住两个键可追加一段。选区只包含点选时已加载的行。按 Ctrl+C 复制选区，Ctrl+Shift+C 复制当前值，Ctrl+A 选中当前已加载的行列。macOS 上用 ⌘ 代替 Ctrl。在底部启用**连续滚动**，靠近边界自动读取相邻行。原选区移出加载范围后会清空并提示。

CSV、TSV 支持导出选区，或从 **… → 导出全部结果** 保留当前筛选和排序。全结果导出占用当前会话，支持取消。SAS 全结果导出限单次读取的 500 行、100 列。导出时默认防止电子表格执行公式。缺失值和空字符串都会导出为空字段。用 R 读回单列数据时，设置 `blank.lines.skip = FALSE` 保留空白记录。

### R 对象、包和帮助

- **变量**可在全局环境和已附加的包之间切换。用类型、类名、隐藏或内置状态过滤。清空全局环境会先确认所有用户对象的总数，包含被过滤隐藏的对象。包环境只读。 展开列表后可在该层或其子层中搜索，把选中项的取值表达式插入控制台，不会自动执行。
- 从**变量 → R 工作区文件**载入可信的 `.RData` 或 `.rda` 文件，预览重名对象后，可选仅添加新对象或替换未受保护的同名对象。保存范围包括隐藏的全局对象。输入文件和未压缩的导出文件均限 64 MiB。载入文件可能执行 R 代码，启动时不会自动恢复。输入过密码的会话不能导出整个工作区。
- **包管理**支持输入多个包名，逗号或空格分隔，最多 100 个不同包。候选来自 CRAN 和配置的包源，选中候选只补全名称。包文档提供索引、主题链接、前进后退和页内查找。 检查更新后可对比已安装版本、目标版本和写入库，单独重试失败项。
- **构建**识别根目录含 `DESCRIPTION` 的 R 包项目。可构建源码包或二进制包，执行 `R CMD check --no-manual`，或确认后安装。用 `pkgload` 或 `devtools` 将源码加载到活动会话。测试和生成文档可用 `devtools`，也可分别用 `testthat` 和 `roxygen2`。编译原生代码需要编译器。使用 `renv` 时请先还原项目依赖。

### 脚本、报告与笔记本

- 用 `# %%` 或 `# +` 划分 R 脚本单元。从工具栏运行当前单元、运行上方单元，或者在 `# 导入数据 ----` 这样的章节间跳转。
- 在 `.Rmd` 和 `.qmd` 文档中单独或批量执行 R 代码块。结束围栏旁显示结果摘要，完整文本和图表可在输出区查看。从输出历史选择单个代码块，就能在查看器或浏览器里重新打开仍有效的 HTML 组件，无需重新执行。R Markdown 默认沿用活动控制台，Quarto 默认启动文档专属会话。从 HTML 预览旁的下拉箭头选择 Word 或 PDF，渲染完成后另存。窄窗口中从更多菜单进入。渲染会执行文档代码，需要 `rmarkdown` 配合 Pandoc 或 Quarto。PDF 还需要 LaTeX。可试用 [R Markdown](./docs/development/openide-report-demo.Rmd) 或 [Quarto](./docs/development/openide-report-demo.qmd) 示例。
- 试用 [R 笔记本](./docs/development/openide-notebook-demo.ipynb)。按 Ctrl+Enter（macOS 为 ⌘Enter）运行并留在当前单元，Shift+Enter 运行后前进。可切换单元编辑器和 JSON 源码。Markdown 在本机预览，打开文件时不会执行已保存的活动内容。安装 DT 后，运行 `DT::datatable(head(iris))` 体验交互表格。会话和查看器历史仍有效时，可从单元格回看或用浏览器打开。保存笔记本时，交互组件只保留文字说明。

## 从源码启动

准备 Git、Make、[指定版本的 Go](./desktop/go.mod)、Rust/Cargo 和系统原生构建工具。macOS 需要 Xcode 命令行工具，Windows 和 Linux 可参考[桌面构建工作流](./.github/workflows/desktop-ci.yml)。首次构建会下载固定版本的 Rust Core 和 Viva。

```bash
git clone -b feat/data-science-workbench https://github.com/caovc/openide.git
cd openide
make build
./scripts/desktop/with-ark.sh run -tags dev ./cmd/openide
```

[macOS Apple Silicon 预览包安装与校验](./docs/development/macos-arm64.md)

### 运行第一个 R 分析

1. 安装 R 4.2 或更新版本。如果 OpenIDE 没有自动找到它，在「设置 → 数据科学 → R」中选择对应的 `Rscript`。在该版本的 R 中运行 `install.packages("jsonlite")`。按需安装 `renv`、`htmlwidgets` 和 `DT`。
2. 打开一个可信的本地项目，创建 `analysis.R`。在编辑器内选中下面的代码，按 **Ctrl+Enter**（macOS 用 **⌘+Enter**）。未选中代码时按光标位置执行当前 R 表达式，工具栏标出将要运行的范围。
3. 在下方的控制台查看输出，打开“变量”中的 `cars` 检查数据，在“图表”里查看散点图。

```r
cars <- subset(mtcars, cyl == 4)
summary(cars$mpg)
plot(cars$wt, cars$mpg, xlab = "Weight", ylab = "MPG")
```

用 `# %%` 或 `# +` 将脚本分成单元。可以运行当前单元、运行上方单元，或按 **Shift+Enter** 运行当前单元并前进。空单元不会触发相邻代码。

左侧 **R 控制台** 使用 R 字标，终端有独立按钮。启动时显示当前 R 的欢迎语、项目和包库。输入未结束的表达式后按 Enter 会自动续行并缩进，错误命令可以取回编辑。控制台输入和已提交的代码沿用编辑器的语法配色。执行 `df <- iris` 后，输入 `df$` 查列名，输入 `stats::rn` 查包导出名。点击花括号按钮也能请求补全。Tab 接受候选，自动弹出时未移动选项直接按 Enter 仍执行当前命令。在变量面板展开列表和数据框，可按需加载子项。将「历史」标签移到其他停靠区，就能一边写代码，一边搜索、预览和复制最近 100 条命令。单击记录仅预览。调回控制台、插入光标处和执行是独立操作。重启会话会清空这份历史。

| 操作 | Windows / Linux | macOS |
| --- | --- | --- |
| 提交完整命令或手动换行 | Enter 或 Shift+Enter | Enter 或 Shift+Enter |
| 手动请求控制台补全 | Ctrl+空格或输入前缀后按 Tab | Ctrl+空格或输入前缀后按 Tab |
| 在 R 控制台查看参数提示 | Ctrl+P | ⌘P |
| 运行当前脚本单元或报告代码块 | Ctrl+Shift+Enter | ⌘⇧Enter |
| 运行上方单元或代码块 | Ctrl+Shift+Alt+P | ⌘⇧⌥P |
| 运行脚本或报告中可批量求值的代码块 | Ctrl+Alt+R | ⌘⌥R |
| 搜索历史，Enter 调回，Tab 插入，Esc 取消 | Ctrl+R | Ctrl+R |
| 清空输出，保留历史和草稿 | Ctrl+L | Ctrl+L，控制台中也可用 ⌘L |
| 在 R 编辑器或控制台插入 `<-` | Alt + 减号键 | Option + 减号键 |
| 插入管道符 | Ctrl+Shift+M | ⌘⇧M |

在「设置 → 数据科学 → R」、编辑器设置或控制台的「…」菜单里可选 R 原生的 `|>`（默认）或 `%>%`。运行含 `%>%` 的代码前请加载 magrittr 或 tidyverse。

图表面板可以浏览历史、缩放和导出。PNG 保留原图，TIFF 无损转换，JPEG 和 BMP 使用白色背景。支持重放的基础 R 图形还能导出为 PDF 和 SVG。SVG 需要 R 支持 Cairo。当 ggplot2 首次打开默认设备，且可使用 R 包 `Cairo` 和 `png` 时，部分标准图形支持 SVG 导出。混合页面、栅格图和自定义绘图回调保留位图导出。详见[适用范围](integrations/r/session/README.md#导出矢量图)。

需要使用控制台里已有的变量时，打开项目内的 R 脚本，在编辑器中右键选择**在当前 R 会话中调试**。也可以从**数据科学**菜单、查找操作或 R 控制台的 **…** 菜单启动。调试器会占用当前空闲会话。停止和重跑都会保留脚本已经写入工作区的内容。控制台的红色停止按钮会中断脚本，并保留输入草稿。若 Ark 无法确认已退出调试，OpenIDE 会断开该内核的补全连接，并提示重启会话。

要隔离调试，请使用**在独立会话中调试 R 脚本**，也可以在快捷键设置中为调试命令绑定 F5。Ark 从项目目录启动独立进程。请在脚本里加载包和数据，按需激活 `renv`。

会话在本机以当前用户权限运行。请只执行可信代码。停止或重启会话会丢弃内存中的对象。执行 `renv` 还原前请检查项目的 `renv.lock`。

[查看历史面板](./docs/screenshots/openide-r-history.png) · [查看断点、调用栈与监视表达式](./docs/screenshots/openide-r-debug.png)

### SAS 分析与自动化

在 Windows 上按 [SAS 配置说明](./integrations/sas/README.md) 准备本机 Workspace。打开 `.sas` 脚本并启动会话，在“逻辑库”里展开 `SASHELP.CLASS`，查看字段、类型与格式。从“任务”选择查询构建器、排序、描述统计、频数、图形、相关、回归、内容或 CSV 导入导出。核对预览代码和输出目标后，可以运行或加入“流程”。

查询设计器支持一张附表、最多 8 对等值联接键、输出列别名，以及独立的输入和输出行数上限。「仅验证」只检查 SELECT。更改条件后应重新验证，确认目标后再写入。

可以在列表和流程图之间切换，重排节点、逐步运行，在失败节点定位日志。流程按顺序执行，遇错停止，可保存为 JSON 文件后重新打开。结果面板保留本次会话近期提交的代码、日志、文本和报表。需要 ODS HTML5 时，在“结果”工具栏开启它，再运行完整文件、完整任务或完整的流程步骤。单行、选区和控制台输入保持原样。

![SAS 查询设计器使用示例表预览分组、筛选和排序代码](./docs/screenshots/sas-tasks-query-light-zh-Hans.png)

### 让智能体操作当前会话

安装 [ACP 插件](./integrations/agents/README.md)，在受信任的本地项目中新建或恢复对话。插件通过 MCP 提供 13 个工具。可以让智能体“列出 R 对象，按 mpg 降序在编辑器打开 cars”，也可以让它“查看 SASHELP.CLASS 的字段，按第 3 列年龄降序显示前 10 行”。表格工具支持全局文本搜索、最多 8 条列筛选和 4 级排序。智能体须明确传入条件，确认框会列出本次读取范围。切换语言前请先停止已运行的会话。每个工具调用都需要在 IDE 内单次授权。返回给智能体的结果可能由其模型服务处理，授权前请检查代码和所涉及的数据。

### 插件安装包

桌面安装包首次启动时默认安装并启用 Ark。仍启用且未经改动的内置插件会随应用更新兼容的补丁。手动安装、禁用、卸载的选择及其他 R 语言服务会保留。交互式控制台需要此构建自带的插件（0.2.15）通过验证。手动安装的用户请使用同一安装包附带的 ZIP 更新。上面的源码启动脚本会嵌入插件，需要 Node.js 20 及以上版本、curl 和系统归档工具。

在仓库根目录按需执行下列命令。前两项打包脚本使用 Node.js 22+。R 插件打包还需要 curl 和 zip/unzip（Windows 上使用 tar.exe），SAS 构建需要 .NET 10 SDK。Linux x86_64 构建机可运行 `bash scripts/openide/setup-cloud-dotnet.sh`，再执行 `source .artifacts/integrations/dotnet/activate.sh` 激活 SDK。构建后在“设置 → 插件”中选择从磁盘安装，使用 `.artifacts/integrations/` 下对应的插件 ZIP 文件。

| 插件 | 构建命令 | 启动 IDE 前的准备 |
| --- | --- | --- |
| R 语言服务与调试 | `node integrations/r/language/package.mjs` | 插件已内置 Ark。选择安装了 `jsonlite` 的 R 所对应的 `Rscript`。如果手动指定 `R_HOME`，使用 `R RHOME` 的输出。 |
| SAS | `node integrations/sas/scripts/package.mjs win-x64` | 配置本机 SAS。在「设置 → 数据科学 → SAS」选择生成的 `OpenIDE.Sas.exe` 并点「应用路径」，也可将其所在目录加入 PATH。 |
| AI | `bash integrations/agents/build.sh` | 准备 [codex-acp](https://github.com/agentclientprotocol/codex-acp) 或 [claude-agent-acp](https://github.com/agentclientprotocol/claude-agent-acp)。 |

## 开发与验收

[数据科学图标与功能对照表](./docs/development/openide-science-icons.md) · [界面检查与对比截图](./docs/development/openide-ui-checks.md) · [网页组件与 Shiny 实测](./docs/development/openide-widget-checks.md) · [Apple Silicon 安装说明](./docs/development/macos-arm64.md)

[数据表查看器 75 项验收清单](./docs/development/openide-grid-gap.md)、[PyCharm 与 JetBrains 表格对照](./docs/development/openide-jetbrains-grid-gap.md)、[R 功能及交互对照](./docs/development/openide-r-gap.md)和 [SAS Enterprise Guide 对照](./docs/development/openide-sas-gap.md)列出当前实现、缺口、优先级、复测操作和资料来源。

## 项目来源和许可

OpenIDE 基于 [1lck/Lithe-IDEA](https://github.com/1lck/Lithe-IDEA) 的 [`520752d1` 版本](https://github.com/1lck/Lithe-IDEA/tree/520752d1ea5cb46828338780d660ddb8b5dadac7) 独立开发，保留了上游的原生 UI、[Rust Core](https://github.com/Lithe-IDEA/Lithe-core-rust) 接口和插件架构。感谢 Lithe-IDEA 的作者和贡献者。R 工作流的交互设计参考 [Positron](https://positron.posit.co/) 和 [JetBrains DataSpell](https://www.jetbrains.com/dataspell/)。

本仓库采用 [Apache License 2.0](./LICENSE)。第三方组件及数据遵循各自的许可条款。
