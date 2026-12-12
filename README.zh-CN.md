# OpenIDE

[English](./README.md) · [项目仓库](https://github.com/caovc/openide) · [问题反馈](https://github.com/caovc/openide/issues)

OpenIDE 是面向 **R 和 SAS 数据分析**的原生桌面 IDE。它沿用 Lithe-IDEA 的编辑器、项目树、搜索、终端、Git 和插件体系，让你在同一个工作区里编写脚本、执行代码、查看对象和核对结果。

项目处于开发阶段。数据科学功能在 [feat/data-science-workbench](https://github.com/caovc/openide/tree/feat/data-science-workbench) 分支开发。目前从源码运行，开发构建生成的可执行文件名为 `openide`。

## 分析工作流

| 功能 | 用法与边界 |
| --- | --- |
| R 项目 | 打开项目文件夹或 `.Rproj`，检查信任提示中的目录。R 会话使用项目目录作为工作目录。 |
| R 编辑 | 安装 R 插件，使用 Posit 开源的 [Ark](https://github.com/posit-dev/ark) 获取代码补全、悬停帮助和诊断。语言服务与交互式 R 控制台各自运行，控制台里临时创建的对象不会自动同步到 Ark。 |
| R 会话 | 在数据科学工具窗口执行代码，查看控制台、日志、变量、帮助和包文档。可加载和管理包，使用 `renv` 初始化环境、检查状态、生成快照和还原项目依赖。 |
| 数据与输出 | 分页查看数据框，按列排序、筛选和复制数据。查看图表历史和 htmlwidgets，缺少内嵌网页支持时可用浏览器打开。 |
| SAS | 仅面向 Windows x64。语言服务和执行服务使用 .NET，执行依赖本机 SAS 和已注册的 Workspace COM 组件。实际 COM 连接仍需 Windows 环境验证。 |
| AI 智能体 | 通过 [ACP](https://agentclientprotocol.com/) 接入 Codex 或 Claude Agent。需要单独安装对应的命令行工具并完成登录。 |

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
3. 在“数据科学”窗口中查看输出，打开“变量”中的 `cars` 检查数据，在“图表”里查看散点图。

```r
cars <- subset(mtcars, cyl == 4)
summary(cars$mpg)
plot(cars$wt, cars$mpg, xlab = "Weight", ylab = "MPG")
```

会话在本机以当前用户权限运行。请只执行可信代码。停止或重启会话会丢弃内存中的对象。执行 `renv` 还原前请检查项目的 `renv.lock`。

### 安装可选插件

在仓库根目录按需执行下列命令。前两项打包脚本使用 Node.js 22+。R 插件打包还需要 curl 和 zip/unzip（Windows 上使用 tar.exe），SAS 构建需要 .NET 10 SDK。构建后在“设置 → 插件”中选择从磁盘安装，使用 `.artifacts/integrations/` 下对应的插件 ZIP 文件。

| 插件 | 构建命令 | 启动 IDE 前的准备 |
| --- | --- | --- |
| R 语言服务 | `node integrations/r/language/package.mjs` | 安装 R 并设置 `R_HOME`。插件已内置 Ark。 |
| SAS | `node integrations/sas/scripts/package.mjs` | 把生成的 `OpenIDE.Sas.exe` 所在目录加入 PATH，并配置本机 SAS。 |
| AI | `bash integrations/agents/build.sh` | 准备 [codex-acp](https://github.com/agentclientprotocol/codex-acp) 或 [claude-agent-acp](https://github.com/agentclientprotocol/claude-agent-acp)。 |

## 项目来源和许可

OpenIDE 基于 [1lck/Lithe-IDEA](https://github.com/1lck/Lithe-IDEA) 的 [`520752d1` 版本](https://github.com/1lck/Lithe-IDEA/tree/520752d1ea5cb46828338780d660ddb8b5dadac7) 独立开发，保留了上游的原生 UI、[Rust Core](https://github.com/Lithe-IDEA/Lithe-core-rust) 接口和插件架构。感谢 Lithe-IDEA 的作者和贡献者。R 工作流的交互设计参考 [Positron](https://positron.posit.co/) 和 [JetBrains DataSpell](https://www.jetbrains.com/dataspell/)。

本仓库采用 [Apache License 2.0](./LICENSE)。第三方组件及数据遵循各自的许可条款。
