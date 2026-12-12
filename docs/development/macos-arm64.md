# OpenIDE for macOS · Apple Silicon

此预览版适用于配备 Apple 芯片、运行 macOS 13 或更新系统的 Mac。应用包含 Posit Ark 语言服务和 R 调试器，另附可选的 ACP 插件。SAS COM 服务仅适用于 Windows。

## 安装和校验

1. 解压从 [OpenIDE 的 GitHub Actions](https://github.com/caovc/openide/actions) 下载的构建产物。在解压目录运行 `shasum -a 256 -c SHA256SUMS.txt`，检查每个文件是否完整。将 `COMMIT.txt` 与构建页的提交号核对。
2. 打开 `OpenIDE-arm64.dmg`，把 OpenIDE 拖进「应用程序」文件夹，推出磁盘映像后从「应用程序」启动。
3. 此版本使用本地临时签名，未经 Apple 公证。如果首次运行时 macOS 提示无法验证开发者，确认来源和校验结果后，可在「系统设置 → 隐私与安全性」为这个应用选择「仍要打开」。请保留系统的全局安全设置。

## 查询图标

双击解压目录中的 `OpenIDE-Icons.html`，可以离线按功能、图标名或编号搜索。例如输入 `RT-09` 查看 R 有序因子，输入 `ST-04` 查看 SAS 数据视图。反馈时写明编号和要调整的操作即可。

## 启动 R 和调试器

1. 安装 [Apple Silicon 版 R](https://cran.r-project.org/bin/macosx/) 4.2 或更高版本，保留共享库。打开 R，运行 `install.packages("jsonlite")`。按需安装 `renv`、`DT` 和 `htmlwidgets`。
2. 首次启动时，应用会从自身内置的归档安装并启用 **R (Posit Ark)**。已有的安装、手动禁用和其他已启用的 R 语言服务会保留。卸载后不会在下次启动自动恢复。要重新安装或替换旧版，请用齿轮打开「设置 → 插件 → 从磁盘安装」，选择随包的 `Plugins/R-Posit-Ark.zip` 并审核权限。
3. 打开一个可信的本地目录或 `.Rproj`。在项目中新建 `analysis.R`，将下面的代码保存到文件。选中两行，按 ⌘ Enter。双击变量面板中的 cars4 可以查看表格，图表面板可导出散点图。

```r
cars4 <- subset(mtcars, cyl == 4)
plot(cars4$wt, cars4$mpg, xlab = "Weight", ylab = "MPG")
```

打开脚本后，观察底部的语言服务状态。输入 `mea` 试补全，悬停在 `mean` 上看帮助。若状态显示 Ark 未安装或已禁用，点击状态栏进入插件设置。若启动失败，查看语言服务日志。应用会查找常用的 R.framework 和 Homebrew 路径。自定义安装可以指定 `R_HOME`。

在第二行左侧点击设置断点，使用调试按钮启动新进程，查看第一行生成的对象。控制台、语言服务和调试器各有自己的 R 环境。若无法启动，请在终端确认 `R RHOME` 和 `Rscript --version` 正常，并确保应用可找到 R，然后重新启动 OpenIDE。

## 控制台和快捷键

在控制台执行 `df <- iris`，输入 `df$` 查看列名。输入 `stats::rn` 可查找 stats 包的导出名。按 Tab 接受候选。按 Ctrl+空格或点击输入区右侧的花括号按钮可以手动请求补全。自动弹出的候选不会拦截 Enter 执行命令。

- 按 Enter 执行，Shift+Enter 换行。按 Ctrl+L 清空输出，保留输入草稿和命令历史。
- 在 R 编辑器或控制台按 Option 加减号键输入 `<-`，按 ⌘⇧M 输入管道。可在编辑器设置中切换 `|>` 和 `%>%`。运行后者前需要加载 magrittr 或 tidyverse。
- 使用「历史」面板搜索、预览、复制和回填命令，也可按 Ctrl+R 快速搜索。

## 可选的 AI 助手

在「设置 → 插件 → 从磁盘安装」中选择 `Plugins/OpenIDE-ACP.zip`，安装并登录使用的命令行代理，如 codex-acp 或 claude-agent-acp。代理调用分析工具需要逐次授权。请在授权前核对代码和可能传给外部模型的数据。
