# OpenIDE for macOS · Apple Silicon

此预览版适用于配备 Apple 芯片、运行 macOS 13 或更新系统的 Mac。应用包含 Posit Ark 语言服务和 R 调试器，另附可选的 ACP 插件。SAS COM 服务仅适用于 Windows。

OpenIDE 从 0.1.0 开始独立编号。若安装过显示 0.8.32 的旧预览版，请先退出应用，再手动替换。更新检查不会将较小的版本号视为升级。OpenIDE 的应用更新来自 caovc/openide，插件市场仍用 Lithe-IDEA 官方索引和 Lithe Store。为兼容已有配置，当前版本与原客户端共用 `~/Library/Application Support/Lithe Desktop` 中的配置和插件。两者并用时请先备份该目录。

## 安装和校验

1. 解压从 [OpenIDE 的 GitHub Actions](https://github.com/caovc/openide/actions) 下载的构建产物。在解压目录运行 `shasum -a 256 -c SHA256SUMS.txt`，检查每个文件是否完整。`VERSION.txt` 记录应用版本，`COMMIT.txt` 记录构建页上的提交号。
2. 打开 `OpenIDE-arm64.dmg`，把 OpenIDE 拖进「应用程序」文件夹，推出磁盘映像后从「应用程序」启动。
3. 此版本使用本地临时签名，未经 Apple 公证。如果首次运行时 macOS 提示无法验证开发者，确认来源和校验结果后，可在「系统设置 → 隐私与安全性」为这个应用选择「仍要打开」。请保留系统的全局安全设置。

## 菜单与本机会话

在 macOS 菜单栏点「OpenIDE → 设置」或按 ⌘,。这里也可以查看版本、使用系统服务或退出。此预览包没有配置自动更新签名密钥，「检查更新」不可用。新版预览包请从 [GitHub Actions](https://github.com/caovc/openide/actions/workflows/openide-macos-arm64.yml) 获取。用「窗口」菜单管理窗口，用「帮助」菜单打开文档或报告问题。

在「设置 → 数据科学 → R」可切换管道符和控制台自动补全，也可直接从「数据科学」菜单进入 R 或 SAS 设置。需要指定 R 版本时，选择本机 `Rscript` 的绝对路径，例如 `/Library/Frameworks/R.framework/Resources/bin/Rscript`，再点「应用路径」。清空路径并应用可恢复自动查找。修改路径只影响下次启动的会话，当前对象会保留。该路径不会修改 Ark 的语言服务或调试配置。关闭自动补全后仍可按 Control+空格手动请求提示，系统输入法可能占用该快捷键。

在本地项目里，从「数据科学」菜单可以运行当前行、选区或整个脚本，管理会话并打开变量、包管理、图表等面板。SAS 设置在 Mac 上显示平台说明，连接 SAS 需要 Windows。

## 切换 R 与 SAS 布局

在本地项目标题栏单击 **R** 或 **SAS**。点击旁边的分区图标，在「选择布局面板」中勾选工具。拖动侧栏按钮改变停靠位置，拖动分隔条调节宽度或高度。两套布局各自保存，单击「恢复此布局」只重置当前一套。

可以用 `x <- 42` 验证。运行后在控制台留一段未发送的代码，点击 SAS 布局，左侧显示项目和逻辑库，右侧显示流程、任务和结果，下方显示日志与控制台。Mac 会提示 SAS 仅支持 Windows。在标题栏点 R，原控制台草稿应还在。改为输入 `x` 并执行，应返回 42。退出并重新打开这个项目会沿用手动选择的布局，已结束的会话不会恢复。

## 查询图标

双击解压目录中的 `OpenIDE-Icons.html`，可以离线按功能、图标名或编号搜索。例如输入 `RT-09` 查看 R 有序因子，输入 `ST-04` 查看 SAS 数据视图。反馈时写明编号和要调整的操作即可。

## 启动 R 和调试器

1. 安装 [Apple Silicon 版 R](https://cran.r-project.org/bin/macosx/) 4.2 或更高版本，保留共享库。打开 R，运行 `install.packages("jsonlite")`。按需安装 `renv`、`DT` 和 `htmlwidgets`。
2. 首次启动时，应用会从自身内置的归档安装并启用 **R (Posit Ark)**。上次由应用安装、仍启用且文件未改动的插件，可在同一主次版本内自动更新补丁。其他 R 语言服务优先，手动安装、禁用和卸载的选择都会保留。卸载后不会在下次启动自动恢复。要重新安装或替换旧版，请用齿轮打开「设置 → 插件 → 从磁盘安装」，选择随包的 `Plugins/R-Posit-Ark.zip` 并审核权限。
3. 打开一个可信的本地目录或 `.Rproj`。在项目中新建 `analysis.R`，将下面的代码保存到文件。选中两行，按 ⌘ Enter。双击变量面板中的 cars4 可以查看表格，图表面板可导出散点图。

```r
cars4 <- subset(mtcars, cyl == 4)
plot(cars4$wt, cars4$mpg, xlab = "Weight", ylab = "MPG")
```

打开脚本后，观察底部的语言服务状态。输入 `mea` 试补全，悬停在 `mean` 上看帮助。若状态显示 Ark 未安装或已禁用，点击状态栏进入插件设置。若启动失败，查看语言服务日志。应用会查找常用的 R.framework 和 Homebrew 路径。自定义安装可以指定 `R_HOME`。

如果日志提示 `Can't detect R version`，且找不到 `Cellar/r/…/library/base/DESCRIPTION`，请检查「设置 → 插件」中的 R 插件版本。0.2.1 起会核对 R 的基础包与共享库。换包后若仍显示 0.2.0 或更早版本，可从磁盘安装本包的 `Plugins/R-Posit-Ark.zip`，再重启语言服务。在终端执行 `R RHOME` 可查看真实运行目录，Homebrew 通常指向 `…/lib/R`。手工设置过 `R_HOME` 时应与它一致。

在第二行左侧点击设置断点，使用调试按钮启动新进程，查看第一行生成的对象。控制台、语言服务和调试器各有自己的 R 环境。若无法启动，请在终端确认 `R RHOME` 和 `Rscript --version` 正常，并确保应用可找到 R，然后重新启动 OpenIDE。

## 控制台和快捷键

在控制台执行 `df <- iris`，输入 `df$` 查看列名。输入 `stats::rn` 可查找 stats 包的导出名。按 Tab 接受候选。按 Ctrl+空格或点击输入区右侧的花括号按钮可以手动请求补全。自动弹出的候选不会拦截 Enter 执行命令。

- 按 Enter 执行，Shift+Enter 换行。按 Ctrl+L 清空输出，保留输入草稿和命令历史。
- 在 R 编辑器或控制台按 Option 加减号键输入 `<-`，按 ⌘⇧M 输入管道。可在编辑器设置中切换 `|>` 和 `%>%`。运行后者前需要加载 magrittr 或 tidyverse。
- 使用「历史」面板搜索、预览、复制和回填命令，也可按 Ctrl+R 快速搜索。
- 运行 `Sys.sleep(15)`，在控制台输入框按 Esc 或点击「中断 R 计算」。计算结束后运行 `nrow(df)` 仍应得到 150。按 Esc 会先关闭候选或历史搜索。中断不会撤销已执行的修改。停止会话会丢弃内存中的对象。

## 试用数据查看器

把解压目录里的 `OpenIDE-Grid-Demo.R` 复制到一个空白项目，打开并运行整个文件。脚本会在当前 R 会话重新创建同名示例对象。基础样例无需额外包。若已安装 haven，还可以查看带变量标签的向量和示例 SAS 数据。

1. 在变量面板展开 `nested`，选择第二个同名的 `a`，右键选择「插入 R 控制台」。确认插入 `nested[[2]]`，按 Enter 才取值。搜索仅覆盖已加载的对象。
2. 单独执行 `View(demo_named)`，按 id 降序查看行名。通过「… → 列标题」切换列名和标签。执行 `View(demo_complex)` 后双击嵌套单元格查看结构。
3. 单独执行 `View(demo)`，打开列概览的「净 额 → 本页统计」。默认第一页有 100 行，缺失 25 个值。全表有 120 行，缺失 30 个值。两个比例均为 25%，请留意分母。
4. 在「净 额」设置筛选，然后执行 `demo <- demo[c(1, 3, 2)]`。旧页会提示刷新。刷新后原第 3 列已变化，应看到列筛选和排序已清除的提示。可重新运行样例文件还原对象。

## 试用网页组件和 Shiny

把 `OpenIDE-Widgets-Demo.R` 和 `OpenIDE-Shiny-Demo.R` 复制到项目根目录，确认 R 的工作目录指向这里。示例不会自动安装依赖。

1. 安装 DT 后，运行 `source("OpenIDE-Widgets-Demo.R", encoding = "UTF-8")`，再单独执行 `openide_widget("dt")`。在查看器中点击列头排序、翻页，搜索「上海」。点击「在浏览器中打开」可在默认浏览器里操作同一份数据。浏览器中的选择与筛选独立于面板。清除预览记录或停止会话后，临时网址会失效。
2. 把参数改为 `"plotly"`、`"ggplotly"`、`"dygraphs"` 或 `"networkD3"` 可试用交互图。前两项需要 plotly，第二项还需要 ggplot2，后两项各需要同名包。
3. 安装 shiny 后执行 `source("OpenIDE-Shiny-Demo.R", encoding = "UTF-8")`。示例会启动本机服务并打开默认浏览器。把 20 改为 21，结果应从 40 变成 42。点击网页里的「停止应用」后可以继续使用当前 R 控制台。单独关闭网页不会停止服务，必要时在控制台中断计算。

## 可选的 AI 助手

在「设置 → 插件 → 从磁盘安装」中选择 `Plugins/OpenIDE-ACP.zip`，安装并登录使用的命令行代理，如 codex-acp 或 claude-agent-acp。代理调用分析工具需要逐次授权。请在授权前核对代码和可能传给外部模型的数据。
