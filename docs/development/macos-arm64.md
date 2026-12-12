# OpenIDE for macOS · Apple Silicon

此预览版适用于配备 Apple 芯片、运行 macOS 13 或更新系统的 Mac。安装包包含桌面应用和两个可选插件。SAS COM 服务仅适用于 Windows。

## 安装和校验

1. 解压从 [OpenIDE 的 GitHub Actions](https://github.com/caovc/openide/actions) 下载的构建产物。在解压目录运行 `shasum -a 256 -c SHA256SUMS.txt`，检查每个文件是否完整。将 `COMMIT.txt` 与构建页的提交号核对。
2. 打开 `OpenIDE-arm64.dmg`，把 OpenIDE 拖进「应用程序」文件夹，推出磁盘映像后从「应用程序」启动。
3. 此版本使用本地临时签名，未经 Apple 公证。如果首次运行时 macOS 提示无法验证开发者，确认来源和校验结果后，可在「系统设置 → 隐私与安全性」为这个应用选择「仍要打开」。请保留系统的全局安全设置。

## 启动 R 和调试器

1. 安装 [Apple Silicon 版 R](https://cran.r-project.org/bin/macosx/) 4.2 或更高版本，保留共享库。打开 R，运行 `install.packages("jsonlite")`。按需安装 `renv`、`DT` 和 `htmlwidgets`。
2. 在窗口右上角齿轮中打开「设置 → 插件 → 从磁盘安装」，直接选中 `Plugins/R-Posit-Ark.zip`。请保留插件的 ZIP 格式。审核权限并启用。此插件包含 Posit Ark 和调试适配器，使用 0.1.0 的用户需要更新到 0.2.0。
3. 打开一个可信的本地目录或 `.Rproj`。在项目中新建 `analysis.R`，将下面的代码保存到文件。选中两行，按 ⌘ Enter。双击变量面板中的 cars4 可以查看表格，图表面板可导出散点图。

```r
cars4 <- subset(mtcars, cyl == 4)
plot(cars4$wt, cars4$mpg, xlab = "Weight", ylab = "MPG")
```

在第二行左侧点击设置断点，使用调试按钮启动新进程，查看第一行生成的对象。控制台、语言服务和调试器各有自己的 R 环境。若无法启动，请在终端确认 `R RHOME` 和 `Rscript --version` 正常，并确保应用可找到 R，然后重新启动 OpenIDE。

## 控制台和快捷键

- 按 Enter 执行，Shift+Enter 换行。按 Ctrl+L 清空输出，保留输入草稿和命令历史。
- 在 R 编辑器或控制台按 Option 加减号键输入 `<-`，按 ⌘⇧M 输入管道。可在编辑器设置中切换 `|>` 和 `%>%`。运行后者前需要加载 magrittr 或 tidyverse。
- 使用「历史」面板搜索、预览、复制和回填命令，也可按 Ctrl+R 快速搜索。

## 可选的 AI 助手

用相同方式安装 `Plugins/OpenIDE-ACP.zip`，安装并登录使用的命令行代理，如 codex-acp 或 claude-agent-acp。代理调用分析工具需要逐次授权。请在授权前核对代码和可能传给外部模型的数据。
