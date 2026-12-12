# <img src="./desktop/assets/icon.png" width="38" height="38" alt=""> OpenIDE

[English](./README.md) · [项目仓库](https://github.com/caovc/openide) · [问题反馈](https://github.com/caovc/openide/issues)

OpenIDE 是面向 **R 和 SAS 数据分析**的原生桌面 IDE。它沿用 Lithe-IDEA 的编辑器、项目树、搜索、终端、Git 和插件体系，让你在同一个工作区里编写脚本、执行代码、查看对象和核对结果。

项目处于开发阶段。数据科学功能在 [feat/data-science-workbench](https://github.com/caovc/openide/tree/feat/data-science-workbench) 分支开发。目前从源码运行，开发构建生成的可执行文件名为 `openide`。

![OpenIDE 中文工作台中的 R 数据框、变量、控制台和散点图](./docs/screenshots/openide-workspace-dark.png)

## 分析工作流

| 功能 | 用法与边界 |
| --- | --- |
| R 项目 | 打开项目文件夹或 `.Rproj`，检查信任提示中的目录。R 会话使用项目目录作为工作目录。 |
| R 编辑 | 安装 R 插件，使用 Posit 开源的 [Ark](https://github.com/posit-dev/ark) 获取代码补全、悬停帮助和诊断。语言服务与交互式 R 控制台各自运行，控制台里临时创建的对象不会自动同步到 Ark。 |
| R 会话 | 在数据科学工具窗口执行代码，查看控制台、日志、变量、帮助和包文档。可加载和管理包，使用 `renv` 初始化环境、检查状态、生成快照和还原项目依赖。 |
| 数据与输出 | 分页查看数据框，按列排序、筛选和复制数据。查看图表历史和 htmlwidgets，缺少内嵌网页支持时可用浏览器打开。 |
| SAS | Windows 专用的 .NET 语言服务和执行服务。按本机 COM 位数选择 x64 或 x86。可浏览逻辑库、生成查询和分析程序、组织流程、检查日志和报表。实际 COM 连接仍需 Windows 环境验证。 |
| AI 智能体 | 通过 [ACP](https://agentclientprotocol.com/) 接入 Codex 或 Claude Agent。需要单独安装对应的命令行工具并完成登录。 |

## 工作台布局

打开本地分析项目或脚本后，项目树在左侧，编辑器在中央，控制台和日志在下方，变量与包在右上方，图表、查看器和帮助在右下方。拖动侧栏图标，或从窗格的 **… → 移动到** 选择停靠区。右上角的箭头可以最大化窗格。用 **… → 恢复数据科学布局** 还原默认排布。

双击数据框或 SAS 表，在编辑器标签页中查看数据。可以拖动标签到另一个编辑器分栏，拖动列边界调整宽度、双击自适应，组合最多 8 条筛选条件和 4 个排序键。行详情可查看完整单元格。CSV、TSV 导出仅包含当前页选区和当前列页，默认防止电子表格执行公式。缺失值和空字符串都会导出为空字段。用 R 读回单列数据时，设置 `blank.lines.skip = FALSE` 保留空白记录。

## 从源码启动

准备 Git、Make、[指定版本的 Go](./desktop/go.mod)、Rust/Cargo 和系统原生构建工具。macOS 需要 Xcode 命令行工具，Windows 和 Linux 可参考[桌面构建工作流](./.github/workflows/desktop-ci.yml)。首次构建会下载固定版本的 Rust Core 和 Viva。

```bash
git clone -b feat/data-science-workbench https://github.com/caovc/openide.git
cd openide
make build
./scripts/desktop/desktop-go.sh run ./cmd/openide
```

### 运行第一个 R 分析

1. 安装 R，确保启动 IDE 的环境能找到 `Rscript`。在 R 中运行 `install.packages("jsonlite")`。按需安装 `renv`、`htmlwidgets` 和 `DT`。
2. 打开一个可信的本地项目，创建 `analysis.R`。在编辑器内选中下面的代码，按 **Ctrl+Enter**（macOS 用 **⌘+Enter**）。未选中代码时执行当前行。
3. 在下方的控制台查看输出，打开“变量”中的 `cars` 检查数据，在“图表”里查看散点图。

```r
cars <- subset(mtcars, cyl == 4)
summary(cars$mpg)
plot(cars$wt, cars$mpg, xlab = "Weight", ylab = "MPG")
```

会话在本机以当前用户权限运行。请只执行可信代码。停止或重启会话会丢弃内存中的对象。执行 `renv` 还原前请检查项目的 `renv.lock`。

### SAS 分析与自动化

在 Windows 上按 [SAS 配置说明](./integrations/sas/README.md) 准备本机 Workspace。打开 `.sas` 脚本并启动会话，在“逻辑库”里展开 `SASHELP.CLASS`，查看字段、类型与格式。从“任务”选择查询构建器、排序、描述统计、频数、图形、相关、回归、内容或 CSV 导入导出。核对预览代码和输出目标后，可以运行或加入“流程”。

流程是可以保存和重新打开的 JSON 文件，支持重排、逐步运行和遇错停止。结果面板保留本次会话近期提交的代码、日志、文本和报表。需要 ODS HTML5 时，在“结果”工具栏开启它，再运行完整文件、完整任务或完整的流程步骤。单行、选区和控制台输入保持原样。

![SAS 查询设计器使用示例表预览分组、筛选和排序代码](./docs/screenshots/sas-tasks-query-light-zh-Hans.png)

### 让智能体操作当前会话

安装 [ACP 插件](./integrations/agents/README.md)，在受信任的本地项目中新建或恢复对话。插件通过 MCP 提供 13 个工具。可以让智能体“列出 R 对象，按 mpg 降序在编辑器打开 cars”，也可以让它“查看 SASHELP.CLASS 的字段，按年龄筛选并显示前 20 行”。每个工具调用都需要在 IDE 内单次授权。返回给智能体的结果可能由其模型服务处理，授权前请检查代码和所涉及的数据。

### 安装可选插件

在仓库根目录按需执行下列命令。前两项打包脚本使用 Node.js 22+。R 插件打包还需要 curl 和 zip/unzip（Windows 上使用 tar.exe），SAS 构建需要 .NET 10 SDK。Linux x86_64 构建机可运行 `bash scripts/openide/setup-cloud-dotnet.sh`，再执行 `source .artifacts/integrations/dotnet/activate.sh` 激活 SDK。构建后在“设置 → 插件”中选择从磁盘安装，使用 `.artifacts/integrations/` 下对应的插件 ZIP 文件。

| 插件 | 构建命令 | 启动 IDE 前的准备 |
| --- | --- | --- |
| R 语言服务 | `node integrations/r/language/package.mjs` | 安装 R 并设置 `R_HOME`。插件已内置 Ark。 |
| SAS | `node integrations/sas/scripts/package.mjs win-x64` | 把生成的 `OpenIDE.Sas.exe` 所在目录加入 PATH，并配置本机 SAS。 |
| AI | `bash integrations/agents/build.sh` | 准备 [codex-acp](https://github.com/agentclientprotocol/codex-acp) 或 [claude-agent-acp](https://github.com/agentclientprotocol/claude-agent-acp)。 |

## 项目来源和许可

OpenIDE 基于 [1lck/Lithe-IDEA](https://github.com/1lck/Lithe-IDEA) 的 [`520752d1` 版本](https://github.com/1lck/Lithe-IDEA/tree/520752d1ea5cb46828338780d660ddb8b5dadac7) 独立开发，保留了上游的原生 UI、[Rust Core](https://github.com/Lithe-IDEA/Lithe-core-rust) 接口和插件架构。感谢 Lithe-IDEA 的作者和贡献者。R 工作流的交互设计参考 [Positron](https://positron.posit.co/) 和 [JetBrains DataSpell](https://www.jetbrains.com/dataspell/)。

本仓库采用 [Apache License 2.0](./LICENSE)。第三方组件及数据遵循各自的许可条款。
