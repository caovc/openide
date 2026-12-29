# OpenIDE 的 R 工作流差距与验收清单

2026-12-19 复核了会话、导入、包管理、后台作业、数据查看和调试。范围是 OpenIDE 桌面端 `feat/data-science-workbench` 分支在 [4c4a620][base] 之后的本轮改动。仓库内的相对链接指向当前检出的实现或测试。验收时另记实际提交、操作系统、主题、语言、R 版本和测试数据。编号一经分配不再复用，变更状态时保留原编号。

先走通 **R-001 → R-004 → R-011 → R-016 → R-018 → R-020 → R-022 → R-025 → R-030 → R-006**。先后检查项目、脚本、控制台、变量、数据、图形和帮助，最后重启会话。另行复测多行表达式、执行中断和会话恢复。

- **P0** 涉及执行目标、数据正确性、用户内容或会话恢复。**P1** 涉及日常分析和迁移效率。**P2** 涉及额外运行环境或需要单独确定的产品范围。
- **已有** 表示所列范围有实现和入口。**部分** 表示能完成其中一些操作。**缺失** 表示在对应的 R 工作流里未找到该入口。**待实测** 表示需要指定产品版本、实际平台或运行环境判断。状态不代表本轮测试已经通过。
- 各表的“目标与复测”列是 OpenIDE 的验收设计，包含尚未实现的操作。参考产品的按键只在对照列生效。目标中的“主键”在 macOS 指 ⌘，在 Windows 和 Linux 指 Ctrl。明确写出的 Ctrl 在 macOS 仍指 Control。所有弹窗都要验证 Esc 的作用范围和关闭后的焦点。

数据查看按[表格交互的 75 项验收条件](openide-grid-gap.md)及 [PyCharm 和通用表格对照](openide-jetbrains-grid-gap.md)复测。交互网页的依赖、操作和平台边界见 [htmlwidgets 与 Shiny 验证](openide-widget-checks.md)。界面入口见[图标对照表](openide-science-icons.md)。

## 证据与版本

| 来源 | 可核实的范围 |
| --- | --- |
| Positron 官方网站仓库 [860f1ec][pos-version] | 2026-12-11 的文档快照。下文引用对应提交的 Quarto 原文，涵盖 R、调试、数据探索和笔记本。 |
| RStudio 官方仓库 [e07bc05][rs-version] | 2026-12-11 的 IDE User Guide 源文件。本文采用桌面端可用的操作，服务端作业和共享权限另行判断。两份文档快照都不限定某个二进制发行版。 |
| DataSpell [帮助入口][jb0]、JetBrains SDK [产品代码][jb1]及 [LSP API][jb2] | 本次访问帮助站在 CONNECT 阶段返回 403。可确认 DataSpell 的产品代码 DS 及平台 LSP API，具体 R 功能、内置插件和菜单均待 R-051 实测。 |
| JetBrains [R 插件][jb3] | 2026-10-28 的 `c3571b9a0806`。下文“JB 插件”引用该提交的实现或资源。其[帮助提供者][jb4]指向 PyCharm。插件默认键位、行为及安装条件不能直接归入 DataSpell。 |
| JupyterLab [ba621d8][jb40]、IRkernel [124f234][jb39]、[Ark 0.1.252][jb43] | 分别用于核对文档与内核生命周期、R 内核注册和语言服务进程。有关 DataSpell 的结论仍需单独取证。 |

## 容易混淆的操作

下表按 Windows 默认键位对照。DataSpell 复测时另记实际键位方案，尤其检查 IDE 和插件是否注册了同一个快捷键。

| 任务 | Positron | RStudio | JB 插件 | OpenIDE 复测重点 |
| --- | --- | --- | --- | --- |
| 执行下一段 | [Ctrl+Enter 运行当前语句][pos-keyboard-shortcuts]，脚本中 [Shift+Enter 运行单元并前进][pos-code-cells]。 | [Ctrl+Enter 运行行或选区][rs-execution]，Ctrl+Shift+Enter 在脚本中执行全文，在文档中运行当前块。 | [Ctrl+Enter 运行表达式][jb9]，[Ctrl+Shift+Enter 运行文件][jb10]。 | R-004、005、043。分别把焦点放在脚本、单元和控制台，多行草稿里的 Shift+Enter 应换行。 |
| 查帮助后回到代码 | [F1 打开帮助][pos-help-pane]，Ctrl+K 后按 [F 或 V][pos-keyboard-shortcuts] 分别聚焦控制台或变量窗。 | [F1 查光标处函数][rs-shortcuts]，[Ctrl+1 和 Ctrl+2][rs-console]切到源码和控制台。 | [F1][jb10]及[文档工具窗与浮窗切换][jb21]。 | R-003、030、031。记录原文档、光标和草稿，区分主题查找、页内检索与代码补全弹窗。 |
| 从表格定位异常值 | [Shift+F10 打开单元格菜单][pos-data-explorer-data-grid]，Ctrl+Shift+F10 打开列菜单，复制矩形包含列名。 | [Filter 打开各列筛选器][rs-data-viewer]，数值可按直方图选范围，底部显示筛选前后的记录数。 | [右键按值过滤][jb24]，[下划线与感叹号加下划线][jb22]分别筛选缺失和非缺失值。 | R-019 至 024。区分整页、整行和矩形，核对筛选后行数、列名、空值与导出范围。 |
| 从静态图转到网页 | [绘图窗][pos-plots-pane]提供图形历史和源代码导航，[应用][pos-develop-data-apps]另有启动流程。 | [Plots 与 Viewer][rs-ui-panes]分为两个标签，前者管理静态图，后者显示网页、Shiny 与小部件。 | [图形导出][jb33]与 [HTML 查看器][jb34]独立。 | R-025 至 029。分别验证 PNG 和 DT，切换网页不能改变所选图形或导出目标。 |
| 启动调试 | [脚本断点][pos-guide-r-debugging]经求值或加载后激活，修改脚本会使原断点失效。 | [编辑器断点、browser() 和错误停止][rs-debugging]有不同入口。 | [Ctrl+Alt+Enter 调试选区，Ctrl+Alt+Shift+Enter 调试文件][jb10]。 | R-037 至 040。验证已保存文件、调试进程、暂停位置和栈帧，区分普通控制台与调试求值。 |

## 控制台补充验收

在 [R 脚本和控制台][r-shortcuts]分别测试 Alt 加减号键输入 `<-`，Ctrl+Shift+M 输入管道符。macOS 使用 Option 加减号键及 ⌘⇧M。切换 [R 管道设置][r-pipe]，确认重启后仍记住原生 `|>` 或 magrittr 的 `%>%`。输入中文、粘贴长脚本、撤销和切换明暗主题时，核实[提示符配色][r-colors]与原始文本一致。Ctrl+L 应保留草稿、历史和 R 对象。超长草稿及超长回显可回退为普通文本。

**单项目共享 Ark 内核已接入。** 进入受信任的本地 R 布局时[默认启动](../../desktop/internal/workbench/science_autostart.go)一个交互式会话。关闭「自动启动 R 会话」后可按需启动。普通目录的默认语言、SAS 布局、独立文件和未授权的工作区都不能触发隐式执行。手动停止后切换标签不应重新启动。R 输出、警告和消息进入控制台，SAS 日志独立。

[会话客户端](../../desktop/internal/datasession/ark.go)通过[适配器](../../integrations/r/language/console.go)向同一内核发送 Jupyter 请求。R 控制台、变量、表格、帮助、图表、包管理和授权的代理操作共享对象。编辑器和控制台补全通过 LSP 使用这个内核。控制台执行后，函数参数和命名列表的字段按向量生成索引，保留顺序和单元素数组。验证时在同一个会话中执行 `a <- setNames(as.list(seq_len(4096)), paste0("col", seq_len(4096))); b <- a`，连续运行 `print(42)`，检查输出和两个列表的末尾字段补全。[桌面验收](../../desktop/internal/workbench/science_lsp_visual_test.go)清空本地候选缓存后仅提供名称前缀，验证能补全之前执行的变量。另测先开脚本、后开控制台、执行中重启语言服务、停止控制台后继续编辑、撤销信任。标题栏可启动独立的 Ark 调试内核，也可在脚本右键菜单选择共用当前内核的模式。仅选中数据表等非脚本文档时，调试面板的 R 启动按钮会提示先打开脚本。

Linux 下用 R 4.5.0 和 Ark 0.1.252 验证过 `interactive()` 返回 `TRUE`、赋值后跨命令读取、[同一 PID 内的中断与重连](../../integrations/r/language/console_integration_test.go)以及 [Shiny 本机浏览器](openide-widget-checks.md)。Windows 端仍需真机验证交互、中断及恢复。

**只开控制台也可验收语言服务。** 在受信任的本地项目里切到 R 布局，保持编辑区空白。等状态栏显示「LSP 就绪」，在 R 控制台输入 `estimate_rate <- function(x) mean(x)`，用 Shift+Enter 换行，再输入 `estimate_ra`。点击输入区的花括号按钮或按 Ctrl+空格，确认候选中出现来自 Ark 的 `estimate_rate()`。两行草稿都无需执行。参见 [Linux 下的真实会话截图](../screenshots/checks/openide-r-ark-completion.png)及[对应的补全断言](../../desktop/internal/workbench/science_console_ark_test.go)。

### R 控制台输入与进度

用安装包内的 Ark 插件 0.2.15 启动 R。无需打开脚本。在控制台一次提交以下代码。

```r
for (i in 1:3) {
  cat(sprintf("读取第 %d 批数据\n", i))
  Sys.sleep(1)
}
answer <- readline("显示几行？ ")
print(head(iris, as.integer(answer)))
```

1. [输出预览](../../desktop/internal/datasession/console_stream.go)约每 100 毫秒检查一次 R 已写出的内容。确认能逐条看到进度，最终结果只出现一次。单次最多读取前 256 KiB，超过时保留省略标记。未刷新的外部进程输出不会提前显示。
2. [回答框](../../desktop/internal/workbench/science_interactive.go)出现时，输入 `3` 并按 Enter，应打印三行。按 Ctrl+L 可以清除已显示的内容，后续输出继续追加。回答不进入命令历史。切到其他面板或保留尚未发送的草稿后重复测试。
3. 再次运行。输入时按 Esc，确认可以中断且先前的 `answer` 仍是 `"3"`。再次运行 `readline()`，直接按 Enter 应能提交空字符串。普通回答限一行、4094 个 UTF-8 字节。ACP 发起的命令无法请求控制台输入。
4. 用 `key <- getOption("askpass")("演示密码")` 输入测试字符串。默认 Ark 密码框遮蔽字符，允许首尾空格，最多 4092 个 UTF-8 字节。检查控制台、历史和变量摘要都不自动显示该字符串。受保护的变量在本次会话中按名称隐藏预览。用户自定义的 askpass 回调保持原样。脚本仍可主动读取、输出、复制和保存密码，只对可信代码作答。

[真实内核与桌面交互回归](../../desktop/internal/workbench/science_interactive_test.go)覆盖中文、连续提问、清屏、密码遮蔽和中断后的会话复用。[可视回归](../../desktop/internal/workbench/science_interactive_visual_test.go)同时核对同一语言服务仍可用。

[会话测试](../../desktop/internal/datasession/ark_integration_test.go)还用同一内核依次回答 `menu()`、`askYesNo()` 和 `scan()`。Linux 双倍分辨率截图可对照[普通输入](../screenshots/checks/openide-r-interactive-input.png)和[密码遮蔽](../screenshots/checks/openide-r-interactive-password.png)。

### 在 R 控制台查找输出

在输出区选中单行文本（最多 4096 个 UTF-8 字节），按 ⌘F（Windows 和 Linux 用 Ctrl+F）可带入选区。在输入框内也能打开查找。查找只读取已显示的控制台记录，不读取未执行的草稿或正在填写的回答。可选区分大小写、全词或正则表达式。面板宽度不足 300 点时，计数和导航按钮换到第二行。

按 Enter 查找下一处，Shift+Enter 查找上一处，到首尾时循环。按 Esc 关闭查找，恢复原来的滚动位置或继续跟随最新输出。若此时 R 正在提问，焦点回到回答框。在 R 命令输入框按 Ctrl+R 仍可检索命令历史。

### R-049 单会话重启与长输出实测

2026-12-19 在 Linux x86-64、R 4.5.0、Ark 0.1.252 上，用内置插件 0.2.5 和[可复现的连续启停测试](../../desktop/internal/datasession/ark_restart_test.go)启动、关闭 10 次。每次使用同一项目和新会话，先检查上次的对象不存在，再赋值、回答中文 `readline()`、打印超过 256 KiB 的中文和 emoji。关闭前采样进程常驻内存，关闭后等待客户端回收并检查两个进程及临时目录。启动计时从发出 `start` 请求开始，包含客户端与内核之间的往返，不含创建客户端对象和绘制窗口。

| 操作 | 中位数 | 范围 |
| --- | ---: | ---: |
| 发出 `start` 请求到第一条取 PID 的命令完成 | 1,702 ms | 1,422–1,976 ms |
| 准备下一条命令到收到提问 | 152 ms | 144–209 ms |
| 发送回答后到收到最终输出 | 6.5 ms | 5–13 ms |
| 关闭到会话目录清理完毕 | 20 ms | 16–45 ms |

每轮都确认旧变量未继承，长输出保留空行、完整字符和省略号。内核常驻内存 132.1–132.9 MiB，适配器 7.0–7.1 MiB。每轮结束后两个 PID 均已退出，专用临时目录中没有剩余文件。另用[边界测试](../../integrations/r/session/session.test.mjs)核对切在汉字、emoji 和重音字符中间、刚好填满上限、超出 Unicode 范围的字节以及后续命令。另在 Linux 的 R 4.2.2 和 4.5.0 上分别开启 Go 竞态检测，10 轮均通过。短时采样无法排除长期内存泄漏，macOS 与 Windows 仍需复测。

在已有 R、jsonlite 和 Ark 插件的开发环境中，把 `OPENIDE_TEST_ARK_ADAPTER` 指向解压后的 `bin/openide-ark-lsp` 绝对路径。运行以下命令可以重新采样。

```bash
OPENIDE_TEST_ARK_RESTART=1 ./scripts/desktop/desktop-go.sh test -tags 'dev vivahead' \
  ./internal/datasession -run '^TestArkRepeatedShutdown$' -count=1 -v -timeout=12m
```

### R-049 控制台文本处理

在同一台 Linux 主机上，按[控制台基准用例](../../desktop/internal/workbench/science_transcript_limit_test.go)交替测量原版和修订版的文本追加、脚本回显与行索引，单核心各 6 次，每组 350 ms，取中位数。对照使用 [6319eee](https://github.com/caovc/openide/commit/6319eee) 的同名操作，单独编译两组实现并省略未显示的选择和查找控件。每次包含初始行索引的创建。未测量 Ark 传输或窗口绘制时间。

| 操作 | 修改前 | 修改后 | 修改前后每次分配次数 |
| --- | ---: | ---: | ---: |
| 4,000 行后追加一行 | 167 μs | 95 μs | 18 → 3 |
| 一次写入 131,072 个短行 | 10.46 ms | 3.10 ms | 29 → 1 |
| 一行 37,000 组汉字和 emoji | 666 μs | 657 μs | 2 → 2 |
| 旧内容接近上限，再追加中文和空行 | 59.84 ms | 17.33 ms | 66 → 3 |
| 回显 235,000 行脚本 | 9.47 ms | 3.98 ms | 30 → 2 |

工作台保留最多 1 MiB 的 UTF-8 尾部并另加省略提示。大段脚本回显按尾部预算处理换行。对上述脚本，单次分配量从约 17.7 MiB 降至 1.95 MiB。测试还核对了向上滚动时不抢视口、回到底部继续跟随、清空后已发出的查找快照仍可读取。可用以下命令在当前工作台代码上复测。

```bash
GOMAXPROCS=1 ./scripts/desktop/desktop-go.sh test -tags 'dev vivahead' \
  ./internal/workbench -run '^TestScienceTranscript' -bench '^BenchmarkScienceTranscript$' \
  -count=6 -benchtime=350ms -benchmem
```

### 通用工作台性能

在相同 Linux 云主机上用 [77aa321](https://github.com/caovc/openide/commit/77aa321) 的测试代码运行 `GOFLAGS='-p=3 -tags=dev,vivahead' GOMAXPROCS=4 scripts/desktop/perf/workbench-bench.sh run --count 6`。28 个场景各有 6 个有效样本。表内数值均取各次测量的中位数。下表与本分支开发早期的同机基线对照，覆盖多个批次的变更。通用运行窗口的测量不计入 Ark 的计算和传输时间。

| 已有 4,000 行输出 | 基线 | 本轮 | 本轮每次分配 |
| --- | ---: | ---: | ---: |
| 追加单行 | 1.99 ms | 1.22 ms | 57 KiB |
| 追加 64 KiB | 16.8 ms | 5.49 ms | 1.09 MiB |
| 滚动一步 | 2.12 ms | 1.04 ms | 53.4 KiB |

云主机为 Intel Xeon，参考机为 Apple M4，28 项实测耗时都未用于判定绝对时间预算。按内存分配和规模比等可比指标，19 项符合预算，7 项无法判定，2 项超出预算。

- 项目树从 1,000 行增至 20,000 行时，展开并折叠同一个含 100 个文件的文件夹耗时增至 15.41 倍，预算为 1.5 倍。
- 两万行项目树滚动时，6 次测量的每步分配量中位数从 49.7 KiB 增至 120 KiB，超过 64 KiB 预算。还需区分每帧分配与加载项目后仍在运行的后台任务。
- 热搜索的规模比为 3.56 倍，预算为 4 倍。对比工具按每次操作的分配次数最大值标记了 14 项回退，其中包括追加单行和滚动。按 6 次测量的中位数对照，分配次数增加的有 16 项。

上一轮项目树滚动有一次断言失败，旧报告作废。滚动一次的距离为 66 点，行高为 24 点，视口上方另保留两行，滚到离顶部一步时仍会报告第 0 行可见。测试现在每 100 步换向时核对行号变化。两种规模分别固定 199、200、201、202 步复测均通过。性能工具会拒绝含失败样本的基线和本次结果。

复测时可在 `run --count 6` 后加 `--base <同机基线文件>` 比较两次测量。各项计量范围见[工作台基准](../../desktop/internal/workbench/perf_bench_test.go)。

### 快捷键查找优化复测

在同一台 Linux 主机上对 [80fb34e](https://github.com/caovc/openide/commit/80fb34e) 按上述方法再跑 28 个场景，每个 6 次。与 [77aa321](https://github.com/caovc/openide/commit/77aa321) 的结果对照。绘制快捷键标签时，[`Find`](../../desktop/internal/shortcuts/shortcuts.go) 直接查找内置动作，未命中再读取当前插件动作。用 `BenchmarkFind` 分别测内置动作、插件动作和未命中，各 3 轮，每次查找的堆分配均从 4,864 字节降至 0。

| 操作 | 每步分配量中位数，改动前 → 后 | 耗时中位数，改动前 → 后 |
| --- | ---: | ---: |
| 项目树滚动，1,000 行 | 50.5 → 17.2 KiB | 1.11 → 1.17 ms |
| 项目树滚动，20,000 行 | 120 → 92.6 KiB | 1.20 → 1.56 ms |
| 输出区滚动，已有 4,000 行 | 53.4 → 15.4 KiB | 1.04 → 1.06 ms |
| 输出区追加单行，已有 4,000 行 | 57 → 19 KiB | 1.22 → 1.24 ms |

两轮各有 19 项符合预算、7 项无法判定。项目树展开的规模比（12.40 倍）和大树滚动的每步分配量依然超限。表中各项分配量下降，耗时未改善。对比工具还提示 6 处耗时增幅超过 15%，涵盖欢迎页、小树展开、大树滚动和 3 个编辑器输入场景，另有 6 处分配次数最大值上升。这些数据不足以判断耗时差异的原因。

另用 `-benchtime=200x` 固定步数，针对上表的两万行项目树和输出区交替运行改动前后两个版本，共 6 对，每对交换先后顺序。每步分配量中位数分别从 122.8 降至 88.9 KiB、从 53.4 降至 15.4 KiB。耗时中位数分别从 1.32 变为 1.26 ms、从 1.21 变为 1.18 ms。两组测量都显示分配量下降，耗时变化方向不一致。

### 项目树局部刷新复测

这次单独记录[初次加载和滚动](https://github.com/caovc/openide/commit/598278d)。初次读取的内存不计入滚动。前后两组都用同一份工作台和基准，基线将项目树相关实现还原至 [967fea7](https://github.com/caovc/openide/commit/967fea7)，再与[分支布局](https://github.com/caovc/openide/commit/10fe288)和[目录标记与宽度更新](https://github.com/caovc/openide/commit/2b8163b)比较。下表取 6 次测量的中位数。

| 操作 | 优化前 | 优化后 |
| --- | ---: | ---: |
| 1,000 行，展开再收起含 100 个文件的目录 | 23.15 ms | 12.42 ms |
| 20,000 行，展开再收起同样大小的目录 | 187.37 ms | 12.99 ms |
| 20,000 行，每轮展开与收起的分配量 | 19.2 MiB，57,102 次 | 219 KiB，1,110 次 |
| 20,000 行，初次加载至元数据就绪 | 847.5 ms | 702 ms |
| 20,000 行，选择 | 10.07 ms | 10.13 ms |
| 20,000 行，滚动一步 | 1.27 ms，16.4 KiB | 1.36 ms，12.0 KiB |

展开的规模比从 8.09 倍降至 1.05 倍，低于 1.5 倍的预算。两万行滚动时，两组每步分配都低于 64 KiB。滚动耗时未见改善。1,000 行滚动在 200 ms 采样中从 1.26 ms 增至 1.49 ms，另按每轮 1,000 步交替运行 4 组后为 1.366 ms 与 1.372 ms。此次主机为 Linux amd64、Xeon Platinum 8573C，Go 1.27.4。参考机为 Apple M4，绝对耗时不参与预算判断。6 组中 4 组的相对指标或分配量符合预算，另 2 组无可判项目。

复测时保持同一版基准，分别将两个版本的输出写入不同文件，再用 `report` 对照。实测预编译两个工作台测试程序，在没有其他编译或测试的时段串行运行。

```sh
export GOMAXPROCS=3 GOMEMLIMIT=13GiB LITHE_DESKTOP_CORE_PROFILE=release
export GOFLAGS='-p=2 -tags=dev,vivahead'
scripts/desktop/perf/workbench-bench.sh run --bench '^BenchmarkWorkbenchTree' \
    --count 6 --benchtime 200ms --out .artifacts/workbench-perf/tree-final.txt
scripts/desktop/perf/workbench-bench.sh report .artifacts/workbench-perf/tree-final.txt \
    --base .artifacts/workbench-perf/tree-base.txt
```

### R-008 多版本实测与后续验收

同一项目最多保留四个 R 会话，各自保留控制台、草稿、历史、对象、补全索引和错误命令取回条。在 Linux 上用真实 Ark 运行[跨版本测试](../../desktop/internal/workbench/science_r_session_integration_test.go)，R 4.5.0 加载 jsonlite 1.9.1，R 4.2.2 加载 jsonlite 1.8.4。第一个内核等待输入时，另一个内核可使用同名变量绘图。将 `OPENIDE_TEST_R_ALTERNATE` 设为另一版本的 Rscript 绝对路径即可重测。软链接安装路径另有[库路径回归测试](../../desktop/internal/datasession/ark_test.go)。

2026-12-25 在 Linux 用 0.2.6 插件完成[同名表跨版本测试](../../desktop/internal/workbench/science_r_session_tables_ark_test.go)。R 4.5.0 和 R 4.2.2 均打开 `demo`。前者按 id ≥ 3 降序，改值后刷新，首行由 5 变为 30，命中从 3 增到 4。后者另行刷新，首行仍为 91。停止后者只关闭它的表。对另一个会话的表格可选“切换到 R 1”回到原进程。项目共用八个表格标签名额，未完成的读写、筛选弹层和输入法组字会暂时阻止切换。[生命周期测试](../../desktop/internal/workbench/science_r_session_tables_test.go)检查后台回复、重启、撤权以及自动刷新。

以下为包含待验场景的操作清单。

1. 在控制台选择「新建会话」，选择已检测的 R 安装或浏览到其他路径。可并行创建两个同版本会话和一个其他版本会话，显示名称、版本、路径、忙闲和启动失败原因。
2. 分别定义同名对象并打印不同值，切换后核对控制台输出、未提交草稿、历史、对象、表格、图表和浏览器记录。编辑器运行目标和 Ark 补全跟随当前会话。旧回调只能更新原会话。
3. 在会话 A 运行 Shiny，在 B 继续分析。中断、重启和停止只作用于指定会话。关闭前提示目标名称、未提交草稿和内存对象。代理请求绑定到审批时的会话，切换目标需重新授权。
4. 关闭项目或撤销信任时结束该项目所有内核并释放临时文件。重新打开项目只恢复配置，明确说明未持久化的对象不会恢复。

## 复测准备

1. 在一次性本机目录中创建下方的 `demo.R`，新建同名项目文件如 `demo.Rproj`，内容为两行 `Version: 1.0` 和 `Encoding: UTF-8`。日常测试使用装有 `jsonlite` 的 R。另用空个人包库[测试首次启动](../../desktop/internal/workbench/science_r_setup_visual_test.go)，取消后目录仍为空。确认安装后应进入新的交互会话，原命令没有执行。改选 R、包源、会话或重新授权后需再次确认。若包已成功写入而重启条件已改变，移除安装入口，用户可手动启动会话。在 PATH 中提供 `Rscript` 或在「设置 → 数据科学 → R」选择可执行文件并应用。先以未信任状态打开目录，再授权启动。独立文件、远程目录和另一个本机项目作为负例。
2. 安装包首次启动会安装并启用 [Ark 插件][ark]。源码运行使用 `scripts/desktop/with-ark.sh` 嵌入匹配的插件。按需准备 `DT`、`htmlwidgets`、`renv` 和独立可写的测试包库。记录缺少的依赖。安装、快照、恢复和删除只在一次性目录操作。初始脚本只用基础 R。
3. 分别使用鼠标和键盘走关键步骤。保留窄栏、正常宽度、中文输入法组合中、浅色英文和深色中文的复测结果。失败时记下当前焦点、最后一个成功请求以及切回项目后的可见内容。

```r
demo <- data.frame(
  id = 1:120,
  group = rep(c("A", "B", "C"), 40),
  "净 额" = rep(c(10, NA, 30, 10), 30),
  check.names = FALSE
)
other <- head(demo, 3)
nested <- list(a = list(data = demo), a = other, "无名" = list(1, 2))
score <- function(x) {
  y <- mean(x, na.rm = TRUE)
  round(y, 2)
}
score(demo[["净 额"]])
```

基准值为 120 行、30 个缺失值、均值 16.67。按 group 等于 A 且净额非缺失筛选得到 30 行。降序排列净额、再升序排列 id 时，首个 id 为 7。另存导出时同时校验行数和原始值。

2026-12-12 在 Linux 的 R 4.5.0 上，用[仓库内的 R 会话脚本][session]直接复测了上述数据。均值、筛选行数和首行 id 符合基准，按位置访问两个同名节点分别得到 120 行和 3 行。`stats::median` 返回帮助正文，三次增量绘图各产生一张 PNG，DT 生成 HTML。网页交互的独立复测见下文 R-027 至 R-029。

## 打开项目、执行和恢复

| 编号与状态 | 对照与 OpenIDE 证据 | 目标与复测 |
| --- | --- | --- |
| R-001 · P0 · 已有 | [RStudio 项目][rs-projects]管理工作目录和启动状态。[Positron 迁移说明][pos-migrate-rstudio-rproj]采用工作区。[项目识别][projects]与[会话初始化][session]识别根目录和项目编码。 | 从目录打开 demo，检查项目路径、R 版本、库路径及 `getwd()`。拒绝信任后不得启动。切到同名文件的另一个项目后，变量和输出不能串到新项目。 |
| R-002 · P1 · 部分 | [RStudio 项目][rs-projects]可设置历史、工作区恢复等。[Positron 会话钩子][pos-guide-r-session-hooks]区分启动与重连。[变量面板](../../desktop/internal/workbench/science_rproj.go)写出选中的 .Rproj、会话将读取的 Encoding 和已忽略字段，并说明不恢复工作区、不执行项目脚本。[本机会话][session]仍以 `--vanilla` 启动。两个 .Rproj 并存时选中与目录同名的 project.Rproj，第 9 行 `Encoding: UTF-8` 被采用，`workspaceRestore` 为 none。`RestoreWorkspace: Yes` 不恢复工作区。`.Rprofile` 不执行，`.RData` 里的 keep 不加载。第 1 行空的 Encoding 挡住后面的 UTF-8。带 code、restore、run 或 render 的 projectFile 请求被拒绝。报告记下缩进空格 8 与历史保存选择 "no"，applied 为 false，restore 的 applied 为 "none"，且不读取 .Rhistory 或 .RData。此处的 applied 为 R 进程报告。可信本地项目的 [R 脚本编辑器](../../desktop/internal/workbench/science_rproj_indent.go)另行采纳 `UseSpacesForTab` 和 `NumSpacesForTab`，支持 Tab 或 1 至 64 个空格，未指定空格数时默认 2。手动设置的文件缩进优先，变更不改写已有文本。历史与工作区仍不自动恢复。[变量面板](../../desktop/internal/workbench/science_r_workspace.go)支持显式载入 `.RData` 或 `.rda`。先确认可信来源，再预览冲突和样例。可只添加新对象或替换未受保护的同名对象。文件不超过 64 MiB，合并后最多 10,000 个对象。输入过非空密码的会话拒绝保存整个工作区。取消、会话替换或撤销信任会丢弃待处理操作。见[测试](../../desktop/internal/workbench/science_r_workspace_test.go)。可从历史面板选择并确认载入项目的 `.Rhistory`，只影响当前 R 会话，见 R-013。工作台的项目预览与 R 均接受整行注释，并按行拒绝非法字节。R 从同一次读取中提取配置和编码，错误日志不回显损坏行。[会话测试](../../integrations/r/session/session.test.mjs)核对上述选择与编码。 | 打开两个 .Rproj 并存的目录，列出选中的文件、已采用和忽略的字段。损坏的编码条目可定位到文件。提供明确的恢复选项，未授权时不执行项目配置脚本。 |
| R-003 · P1 · 已有 | [Positron 布局][pos-layout]提供布局预设和重置。[OpenIDE 布局测试][layout-tests]覆盖工具窗位置、显式关闭和重开。[标题栏预设](../../desktop/internal/workbench/science_profile_switch.go)可一键切换 R 和 SAS，[面板选择](../../desktop/internal/workbench/science_profile_options.go)分别保存分析面板和常用工具。[布局键](../../desktop/internal/sciencework/work.go)把脚本留在历史文件 `r`，笔记本另存为 `r-notebook`，[测试](../../desktop/internal/sciencework/work_test.go)确认这两份文件分开保存。[Ctrl+1 至 Ctrl+4](../../desktop/internal/workbench/science_shortcuts.go)聚焦编辑器、控制台、变量和图形，[聚焦](../../desktop/internal/workbench/science_profile_work.go)不移动光标、不改写文档、不清空草稿。控制台宽度低于 320 点时，会话按钮进入[溢出菜单](../../desktop/internal/workbench/science_layout.go)。 | 切换编辑器、下方控制台、右侧变量及图形，最大化后还原。移动工具窗、关闭变量再切项目，原布局应保留。在笔记本中关闭分析面板后回到脚本，脚本文件应仍是原来的安排。Ctrl+1 至 Ctrl+4 后编辑器光标和控制台草稿保持不变。把控制台收到 320 点以下，从溢出菜单找到运行、启动和停止。 |
| R-004 · P0 · 已有 | [RStudio 脚本执行][rs-execution]支持行、选区及整份源文件。OpenIDE [数据科学菜单](../../desktop/internal/workbench/science_desktop_menu.go)与快捷键通过 [runScience][science] 发送当前编辑缓冲区中的物理行、选区或全文，单次代码上限 4 MiB。[按住运行](../../desktop/internal/workbench/science_console_press_test.go)期间切换文件、改变选区、编辑内容或更换会话时取消旧操作。连续切换两次文档、先隐藏再显示按钮也不会改为运行新目标。 | 选中多行按主键+Enter，只有选区执行。无选区执行单行后光标下移。未保存修改后运行全文应得到 16.67。超限、忙碌或拒绝授权时不执行，选区和文档保持不变。 |
| R-005 · P0 · 已有 | [Positron 执行命令][pos-keyboard-shortcuts]及 JB 插件的[选区][jb8]和[语法范围][jb9]支持完整语句。当前[编辑器执行](../../desktop/internal/workbench/science_r_execution.go)以[词法扫描](../../integrations/rcode/expression.go)识别当前表达式，优先执行选区。工具栏预览行列范围。完整语法仍由 R 校验。 | 在 `score` 函数体中间、跨行管道和分号连接的语句上分别按主键+Enter。显示即将运行的范围，一次执行一个完整表达式，滚动到下一处。空行、注释和未闭合括号不应误送半条命令。 |
| R-006 · P0 · 已有 | [Positron 解释器管理][pos-managing-interpreters]区分忙碌和停止。[OpenIDE 会话][science]按本机项目持有活动客户端，停止、重启或切换前确认。[R 设置](../screenshots/checks/science-settings-r-dark-default.png)可指定新会话的 Rscript，清空并应用恢复自动查找。 | 建立变量后运行短暂的 `Sys.sleep(2)`，再次执行应提示忙碌。取消重启仍能读取 demo，确认重启后旧结果标签和对象失效。延迟到达的旧响应不得重建它们。更改路径后当前会话仍可读到对象。重启时必须使用新路径，无效路径不能悄悄改用其他 R。 |
| R-007 · P0 · 部分 | [RStudio 控制台][rs-console]有中断按钮和 Esc。JB 插件[区分选择与中断][jb13]。OpenIDE 在 macOS 和 Linux 支持从[控制台][interrupt]中断当前 R 代码执行。[客户端][interrupt-client]按本次执行编号发送签名中断请求，等待 Ark 恢复空闲。Ark 适配器 0.2.6 增加[读表中断](../../desktop/internal/workbench/science_grid_interrupt.go)。手动读表或自动刷新期间可保留旧结果、取消本次操作并重试。中断只在收到对应读取已开始的标记后发送。Windows 端有协议实现，仍需真机验收。 | 执行 `Sys.sleep(15)`，分别用中断按钮和输入框内的 Esc 复测。[中断测试][interrupt-tests]检查防重复、草稿及会话保留。补全、历史、弹窗和输入法组字优先处理 Esc。中断后 `nrow(demo)` 仍应为 120。若计算不响应，仍可确认停止整个会话，内存对象会丢失。 |
| R-008 · P1 · 部分 | [Positron 解释器][pos-managing-interpreters]和 [JB 插件控制台管理][jb15]支持选择多个会话。[会话菜单](../../desktop/internal/workbench/science_r_session_view.go)在同一项目中管理至多四个 Ark 会话，可选择发现的 R 或指定 Rscript。各自保留路径、版本、输入、历史、变量、最近表格与图形。Linux 已验证 R 4.5.0 和 R 4.2.2 同时运行、等待输入时切换、绘图、系统库与包库隔离。独立构建跟随活动会话选择，已双向核对 Rscript、R CMD 和 renv 的实际运行版本、R.home 与 jsonlite 来源。开着数据表也可切换会话，表格的标签、筛选、选区与刷新请求按会话隔离。仍需在 macOS 和 Windows 核对双版本安装。 | 选择两个不同 R，显示可执行路径、版本、会话名、运行状态和最后输出。对同一变量赋不同值，切换后执行位置、变量、补全和历史须同步。关闭当前会话时说明将终止哪个进程。 |

## 编辑、控制台与历史

| 编号与状态 | 对照与 OpenIDE 证据 | 目标与复测 |
| --- | --- | --- |
| R-009 · P1 · 部分 | [JB 插件编辑支持][jb7]覆盖函数签名、跳转及检查。OpenIDE 有[内置高亮测试][syntax]与[Ark 集成测试][ark-tests]。[工作台测试](../../desktop/internal/workbench/science_lsp_visual_test.go)从空白项目启动 R 控制台，核对 Ark 就绪、草稿补全，再打开脚本复用连接。语言服务与活动 R 控制台共用 Ark 内核。内核运行且 Ark 已附着时，普通控制台输入向同一服务请求 textDocument/completion。[编辑器补全脚注](../../desktop/internal/workbench/pluginsemantics_view.go)显示 Documentation。[悬停测试](../../desktop/internal/workbench/science_lsp_test.go)把指针停在 `mean(c(1, 2))` 的 mean 上，请求 textDocument/hover，悬停显示 `mean(x, na.rm = FALSE)`，高亮覆盖 mean（0..4）。指针离开后，晚到的 `sum(x)` 不得打开悬停，也不得显示 sum。[签名测试](../../desktop/internal/workbench/science_lsp_test.go)在 R 脚本的 mean 末尾输入 `(`，请求 textDocument/signatureHelp。弹窗显示 `mean(x, na.rm = FALSE)`。活动参数 x（字节 5..6）在活动背景上为粗体，`mean(` 保持正常字重。输入 `,` 再次触发，弹窗仍显示 mean。按 Esc 后，晚到的 `sum(x)` 不得重新打开签名，也不得显示 sum。[跳转测试](../../desktop/internal/workbench/science_lsp_test.go)在 R 脚本第三行 `mean(c(1, 2))` 的 mean 上按 F12（第 2 行第 2 列），向该脚本文档请求 textDocument/definition，而不是控制台。光标落到 0:0，即 `mean <- function(x, na.rm = FALSE) x` 的起点。光标右移到第 2 行第 3 列后，晚到的 `sum <- function(x) x`（1:0）不得跳转，光标停在 2:3。[语法错误回收测试](../../desktop/internal/workbench/science_lsp_test.go)对脚本 `x <- )` 的版本 1 显示 unexpected ')'，从第 0 行第 5 列到第 6 列，严重级别为错误。把 `)` 改成 `1` 后脚本为 `x <- 1`，版本 2 的空诊断清除该标记。晚到的版本 1 unexpected ')' 不再出现。[关闭项目诊断测试](../../desktop/internal/workbench/science_lsp_test.go)同时打开 alpha 和 beta。alpha 的 analysis.R 是 `x <- )`，显示 unexpected ')'，从第 0 行第 5 列到第 6 列，严重级别为错误。beta 的 analysis.R 是 `y`，显示 object 'y' not found，从第 0 行第 0 列到第 1 列。两个语言服务替身都使用插件 id `dev.lithe.test.r-diagnostics`。当前项目是 beta。beta 的版本 2 空诊断只清除 beta。来自 beta 语言服务、指向 alpha 的发布（版本 3 的空诊断，然后版本 4 的 object 'y' not found）不会替换 alpha，因为该服务绑定在 beta，不是 alpha 的当前语言服务。beta 关闭后，alpha 仍显示 unexpected ')'，脚本仍是 `x <- )`。beta 自己的诊断为空。 | 关闭插件检查 R、Rprofile、R Markdown 和 Quarto 着色。安装后在脚本试补全、悬停、签名、跳转和语法错误回收。关闭当前项目的诊断不影响另一项目。说明编辑器与控制台可见对象的差异。 |
| R-010 · P1 · 部分 | [Positron R][pos-guide-r]支持赋值、可选管道和包开发命令，[Air][pos-guide-r-air]提供格式化。JB 插件有[默认操作][jb10]。[插入操作](../../desktop/internal/workbench/science_operator.go)在控制台、R 脚本、笔记本代码单元和已闭合的 Quarto 或 R Markdown 的 R 代码块中可用。已有键位优先。字符串、反引号、注释、未结束的中缀运算符和输入法组合均不拦截。多光标按各自相邻字符补空格，遇到非代码端点会放弃整次操作。在 R 设置中选定 Posit Air 后，[格式化](../../desktop/internal/workbench/science_air.go)可读取项目的 air.toml 与编辑器内的未保存内容。支持受信任的本地 .R 或 .Rscript 文件（最多 4 MiB），可格式化全文件或按整行选中的一段完整语句。遇到影响选区的 `# fmt: skip` 或 `# fmt: skip file` 时提示改为格式化全文，以便 Air 获得完整上下文。改动可一次撤销，光标或文档已变化时丢弃迟到的结果。未配置 Air 时沿用语言服务。 | 在 R 代码中用 Alt/⌥+减号插入带空格的赋值，主键+Shift+M 插入选定的原生或 magrittr 管道。多光标操作一次撤销。格式化保留 UTF-8、注释与光标。文本、字符串和输入法组合中不抢键。 |
| R-011 · P0 · 已有 | [RStudio 控制台][rs-console]有补全列表。控制台内核运行且 Ark 已附着时，普通输入向同一服务请求 textDocument/completion，本地[会话快照][suggest]只在该服务缺席时使用。[AppendArkCandidate](../../integrations/console_ark.go)保留包名、`::`、`:::`、引号名、参数文本、`$` / `[[` 列，以及 Detail 和 Documentation。[控制台行](../../desktop/internal/workbench/science_console_view.go)显示 Documentation。手动 Return 等待 Ark，自动弹窗的 Enter 仍执行草稿。[键鼠测试][console-tests]覆盖快照候选，[Ark 补全测试](../../desktop/internal/workbench/science_console_ark_test.go)覆盖等待中的 Return 与自动弹窗 Enter。 | 创建 demo 后直接输入 `demo$`，选择“净 额”。检查反引号和撤销。在 `x <- c(abvar=100L, other=200L); abvar <- 2L` 后输入 `x[[abv`，选择 `"abvar"` 应得到 100，选择变量 `abvar` 应得到 200。无论 Ark 返回顺序如何都应保留两个候选。[适配器](../../integrations/r/language/completion.go)在界面限制候选数之前按 Ark 的 `sortText` 排序。`[[` 同时匹配字段和函数时，反复按 Tab 应得到同一个默认候选。另测试 `$`、`@` 和 `[[` 后跟行尾注释、连续空行再换行，核对包含反斜杠的名称。`$`、`@` 与成员名间的空行只在发给 Ark 的补全文档里合并，保留控制台原始草稿和替换范围。鼠标或 Tab 接受候选。自动补全未移动选项时 Enter 仍提交草稿，主动请求或移动后才接受候选。另测 `stats::rn`。输入 mea 接受 mean 后光标在括号内。在 R 设置中关闭自动建议，继续输入应无弹窗。Ctrl+Space 主动请求，Esc 关闭。其他表、注释、字符串和输入法组字不得误选。 |
| R-012 · P1 · 部分 | [RStudio 参数补全][rs-console]展示形参与说明。OpenIDE [控制台](../../desktop/internal/workbench/science_console_ark.go)向同一 Ark 会话查询当前命名空间、调试帧候选和 `textDocument/signatureHelp`。[Ark 成员补全](../../integrations/console_ark_test.go)区分 S4 的 `@`、列表与数据框的 `$` 和带双引号的 `[[` 下标。Tab 接受候选时保留原始名称中的反斜杠、引号和空格，槽使用单独的类型图标和标签，不借用同名全局变量的预览。在 `(`、逗号或手动按 Ctrl / ⌘ + P 后，[用法行](../../desktop/internal/workbench/science_console_signature.go)高亮活动参数并显示参数文档。长签名在窄控制台中优先保留当前形参，省略前后相邻内容，折行时保持高亮。适配器 0.2.7 将 Ark 0.1.252 的 UTF-8 字节位置转成 LSP 所需的 UTF-16 偏移，超长签名在编辑器截断前保留当前参数及其文档。[重连实测](../../integrations/r/language/console_integration_test.go)覆盖同一内核连续两次连接，活动参数位于 60 个英文参数之后。没有活动索引时不猜测。选中函数可看真实签名与帮助，数据框或向量预览来自有效的会话快照，不求值输入。[单测](../../desktop/internal/workbench/science_console_ark_test.go)覆盖过期回复与对象移除，[真实 Ark 测试](../../desktop/internal/workbench/science_console_signature_visual_test.go)检查 `na.rm`。接受函数和具名参数补全后，控制台与[笔记本](../../desktop/internal/workbench/science_notebook_language_visual_test.go)继续显示参数说明。光标在未闭合调用末尾的空格后时，仅在发给 Ark 的临时文档里补上末尾右括号。实测 `stats::median(x, na.rm = ` 和 `stats::rnorm(n = 12, sd = `，高亮分别是 `na.rm = FALSE` 和 `sd = 1`，草稿不变。未附着时仅有[本地候选][suggest]。 | 输入 `stats::median(` 时列出真实形参、来源和简短说明。切换参数高亮当前位置。旧请求晚到、对象被删除或提示符已改变时不覆盖新输入。禁止通过求值任意用户表达式生成候选。 |
| R-013 · P0 · 已有 | [RStudio 历史][rs-console]支持前缀查找。OpenIDE [历史与输入][console]和[草稿状态][panels]按子串搜索，最多保留 100 条，跳过超 64 KiB 的命令。[历史文件](../../desktop/internal/workbench/science_history_file.go)支持手动载入和保存 UTF-8 的 `.Rhistory`，输入文件上限 8 MiB。按 R 控制台的续行规则合并多行输入，独立完整行分别载入，合并相邻重复项，详见[解析测试](../../integrations/rcode/history_test.go)。确认载入前显示将被移除和跳过的数量，载入不执行代码。保存只写当前会话已提交的全部历史，草稿、输出和搜索条件不写入。若目标有未保存的编辑或已被外部修改，会中止写入，见[文件回归](../../desktop/internal/workbench/science_history_file_test.go)。[独立历史窗口][history-pane]可以拖到其他停靠区。浏览历史时从脚本运行代码、增删历史或清空列表，仍能找回暂存草稿和光标。原生输入法提交后编辑的文本也会独立保留。 | 输入草稿，在第一行按 ↑，在末行按 ↓ 回到草稿及原光标。Ctrl+R 或历史按钮检索，方向键和翻页键定位，Enter 取回整条，Tab 替换选区，均不执行。无匹配时 Enter 保持查询，Esc 返回提示符。拖动历史窗口，单击记录只预览。依次测试复制、插入、调回和运行，再检查清空历史的取消与确认。将面板缩至 160，搜索和清除搜索保留第一行，载入、保存与清空历史移至第二行。清除搜索后记录仍在。高度进一步缩至 96 时，文件和命令操作收入“预览与历史操作”，打开菜单仅预览，清空仍需确认。 |
| R-014 · P0 · 已有 | [JB 插件回车处理][jb12]判断输入是否完整。[控制台按键][console]区分候选、历史和提交，[R 端][session]按请求整体解析。[续行](../../desktop/internal/workbench/science_console_continuation.go)在括号、字符串或运算符未结束时追加缩进与 + 提示，错误可取回修改。 | 末行输入 `mean(c(1,` 后按 Enter，应保留文本、缩进并显示续行提示。补齐后仅提交一次。Shift+Enter 手动换行。语法错误提供位置和取回入口，插入多行时不得自行执行。 |
| R-015 · P1 · 已有 | [RStudio 输出查找][rs-console]支持匹配跳转。OpenIDE 的[查找栏](../../desktop/internal/workbench/science_console_find.go)在合并的输出、消息、警告和错误中按文本或正则表达式查找。达到匹配上限时会标明截断。 | 从输入框和选中的文本分别按主键+F，按 Enter 和 Shift+Enter 双向跳转。[交互测试](../../desktop/internal/workbench/science_console_find_test.go)检查中文、组合音标、超长行、追加输出、清屏、提问期间不误提交、关闭后恢复草稿和滚动位置。 |

## 变量、表格与导出

| 编号与状态 | 对照与 OpenIDE 证据 | 目标与复测 |
| --- | --- | --- |
| R-016 · P0 · 已有 | [Positron 变量窗][pos-variables-pane]区分数据与其他对象。OpenIDE [变量树][objects-view]有[类型图标](openide-science-icons.md)、名称、类型、摘要、只看表格和对象检查，[测试][objects-tests]覆盖子页和刷新。可用[环境选择器](../../desktop/internal/workbench/science_objects_environment.go)查看已附加包，按类型、类名、隐藏或内置状态过滤。[清空操作](../../desktop/internal/workbench/science_objects_clear.go)只适用于全局用户对象，确认时核对完整清单。也可右键[移除一个对象](../../desktop/internal/workbench/science_objects_remove.go)，或从过滤菜单移除直接匹配的一组顶层对象。仅因子项匹配才显示的父对象、包环境和内置对象都排除在外。遇到锁定的目标或已变化的清单时整批取消。 | 用全局和 package:datasets 下的同名 iris 验证来源。在过滤状态下取消清空，检查未命中对象仍在。再按名称、类型筛选，展开 nested 的两个 a，确认首个内含 120 行表，另一个只有 3 行。用左右键展开收起，打开子表后修改根对象，已打开的快照不能跳到另一个同名节点。 |
| R-017 · P0 · 部分 | [Positron 对象浏览器][pos-object-explorer]保留命中项的父路径并能复制取值代码。OpenIDE [变量树][objects]在已加载项中搜索名称、类型和摘要，保留祖先。选定可展开的分支后，可在 R 端按名称、类型和显示摘要搜索该层前 10 万个子项，每次显示 50 个匹配项，超限时有提示。可直接展开和搜索普通向量、因子、有序因子、Date、POSIXct、hms、difftime、标准 haven_labelled 和已载入 bit64 的 integer64，单值按原始类型显示。[桌面回归](../../desktop/internal/workbench/science_objects_vector_ark_test.go)从数据框展开后跨页查找并复制第 120 项的取值表达式。向量按批匹配，[Ark 回归](../../desktop/internal/datasession/object_vector_test.go)核对跨页命中位置、同一项名称和值重复命中时只计一次、搜索与展开内容一致。临时结果可继续展开，按 Esc 返回原选中项与滚动位置。重名子项可按位置复制或插入表达式，搜索不会强制读取受保护绑定。[桌面测试](../../desktop/internal/workbench/science_objects_find_scope_test.go)覆盖长名、同名、翻页、迟到回复和窄栏。达到 10 万个子项的扫描上限时，仍能翻页浏览已扫描范围内的匹配项。跨层搜索结果支持直接检查对象、打开嵌套表，Enter 和双击沿用同一操作。Linux [Ark 实测](../../desktop/internal/workbench/science_objects_recursive_test.go)核对中文重名分支与过期响应，按原始位置和路径取值。选中列表、数据框或模型等底层列表对象，可启用[含子层](../../desktop/internal/workbench/science_objects_recursive_view.go)，依次搜索各级名称、类型和显示摘要。整个分支扫描至多 10 万项、16 层，超限时说明原因。[已存储的 S4 槽与附加属性](../../desktop/internal/workbench/science_objects_members_test.go)可展开、跨层搜索、复制或插入表达式，嵌套数据框可以直接打开并继续查询。含重名列表和特殊字符的槽按原始位置和全名核对。浏览和查找不调用用户的访问方法，不读取合成的 `.Data`。[匿名环境与 R6 实例](../../desktop/internal/workbench/science_objects_fields_test.go)按层查看公开字段和方法，支持跨页搜索、按名称复制取值表达式和打开嵌套表。跨层搜索不会自动进入环境，避免访问父环境和循环引用。选中环境里的一张表、列表或 S4 对象后仍可从那里跨层查找。活动绑定与未求值的承诺不展开，向量只检索摘要。跨页或跨层搜索时用变量工具栏的[停止对象搜索](../../desktop/internal/workbench/science_objects_interrupt_test.go)中断当前扫描，保留上一页，并可从原偏移重试。修改查询或折叠分支会中断过期搜索，不结束 R 会话。[交互测试](../../desktop/internal/workbench/science_objects_recursive_test.go)覆盖重名路径、按位置复制、插入和返回原分支。 | 给 120 项列表的末项起唯一名称，翻到末页后再搜索，核对范围。在搜索框按 Esc 清空查询，确认恢复原选中项和滚动位置。从右键菜单或底栏[复制或插入][object-commands]第二个 a，表达式应为 `nested[[2]]`。浏览历史时先恢复原草稿，再在光标处插入，不执行。复制活动绑定的表达式不得触发取值。 |
| R-018 · P0 · 已有 | [RStudio 数据查看器][rs-data-viewer]区分命名对象与表达式。OpenIDE [表格标签][tabs]最多同时打开 8 个表格标签，表达式、局部变量和嵌套表各自保留[独立预览](../../desktop/internal/workbench/science_table_tab_test.go)。同名预览在标题里追加编号，请求按所属会话与预览编号读取。标题为 NULL 或 NA 时采用表达式。选中包环境后执行 View() 仍可翻页，R Markdown 和 Quarto 运行全部块时保留各次预览与报告焦点。等待结果时切到其他编辑器，新预览可用“重新打开”取回，已更改或已关闭的源文档不会弹出旧表格。已满 8 页时可关闭一页后[取回后台结果](../../desktop/internal/workbench/science_table_pending_test.go)，已存在的命名表复用原标签。 | 依次运行 `View(demo)`、`View(other)`，拖到不同编辑器组，改变各自列宽、选区与页码。分别运行两次 `View(head(demo))`，把两个同名预览拖到并排组后独立排序。翻页请求期间关闭标签，响应不得重开。达到上限应提示且保留现有页面。 |
| R-019 · P0 · 部分 | [RStudio 命名表刷新][rs-data-viewer]跟踪对象变化，JB 插件有[重映射规则][jb28]。执行 R 代码后[命名表][tabs]显示待刷新。刷新时核对列名、类型和格式，仅对可确认的列恢复或重映射规则。改变行身份会使滚动拼接、冻结行或源行跳转失效。表达式预览保留静态结果。具名普通数据框或矩阵可在各标签菜单开启[执行后自动刷新](../../desktop/internal/workbench/science_grid_auto_refresh.go)，默认关闭。仅表格可见且 R 空闲时读取，失败保留旧结果。存在回调、活动绑定或自定义方法时不自动读取。 | [实测命名表][table-session]时先原位改值，列结构未变应保留条件。再试列重排、删列和重名列。只要有一列无法核实，就[提示原列并整组清除筛选和排序][table-stale]，保留文本搜索。`rm(demo)` 后刷新失败，旧页仍标为过期。[同一次提交](../../desktop/internal/workbench/science_grid_view_submission_test.go)先 `View(demo)` 再修改或删除对象，旧页会提示待刷新。最后再调用 `View(1L)` 也不会冲掉提示。已启用自动刷新时会重新读取，`View(head(demo))` 的静态结果仍保留。活动绑定或延迟赋值首次取值时可能自我替换，`View()` 为其保留独立快照。普通命名对象的显示方法在读表时改写源对象，也会标为待刷新。 |
| R-020 · P0 · 已有 | [Positron 筛选栏][pos-data-explorer-filter-bar]按类型构建条件，JB 插件[按列组合][jb23]并支持[三键排序][jb25]。OpenIDE [查询框][query]支持按类型比较、闭区间、搜索值清单、8 条与条件、4 个排序键、每页 50/100/250/500 行。 | 对照基准值组合过滤和二级排序，核对缺失与非缺失、方向和优先级。改成非法数字或取消对话框，已接受的结果、条件、页码不变。清空条件、只保留排序再翻页，检查跨页无重项。 |
| R-021 · P1 · 部分 | [Positron 网格][pos-data-explorer-data-grid]和[筛选栏][pos-data-explorer-filter-bar]提供固定项、单元格菜单和代码生成。OpenIDE 支持固定行列、矩形选择、按值筛选和多列排序。横向切页时 [页外固定列](../../desktop/internal/workbench/science_grid_projection.go)随同一次 R 或 SAS 请求返回，核对列号和字段信息。固定列可参与框选、查找、复制和记录详情。遇到旧版桥、字段变化和容量上限时标出缺少的列号。对自定义数据框或被替换的字段访问方法不读取页外固定值，防止绕过方法的显示规则。右键或 Shift+F10 打开菜单，固定行下的选择、查找、缺失值导航和键盘焦点均按实际位置换算。可复制已应用规则对应的 R 表达式，匿名快照、部分复杂列和 SAS 暂不生成代码。每个分屏独立折叠筛选和排序条件，折叠后保留生效、暂停和排序数。Tab 聚焦，Enter 或空格切换。[容量测试](../../desktop/internal/workbench/science_grid_status_capacity_test.go)覆盖 160 至 960 像素宽、8 个生效条件、1 个暂停条件、4 级排序和 12,345,678 行表尾。 | 鼠标右键或 Shift+F10 打开单元格菜单，显示按当前值过滤、复制、固定列和添加排序。滚动后验证固定项。可隐藏条件栏但保留生效数。预览筛选代码时正确引用中文、空格与 NA，复制到新会话复现基准结果。 |
| R-022 · P0 · 已有 | [Positron 网格][pos-data-explorer-data-grid]和 [JB 插件表格][jb24]支持单元格选区。OpenIDE [选区实现][cells]和[测试][cells-tests]区分矩形和整行。 | 先点单元格，用 Shift+方向键扩展，再反向收缩，校验状态栏行列数。主键+C 复制选区，主键+Shift+C 复制当前单元格，双击或 Enter 查完整值。对含换行、制表符、双引号和超长中文的字段比对原值。 |
| R-023 · P0 · 部分 | [JB 导出][jb24]按视图或选区处理。[导出实现][export]保留已加载选区，[全部结果](../../desktop/internal/workbench/science_grid_export_all.go)跨页读取 R 表格并校验同一版本、列结构和源行号。窗口过大自动减半重试。预览根据实际写出的行名列、标签和公式保护后的表头检查重名。会话繁忙时保留等待状态，空闲后再取得字段。CSV 和 TSV 共用[预览编码器](../../desktop/internal/workbench/science_grid_csv.go)，支持列名或标签、行名、空字段选项与默认公式保护。要在读回时区分缺失与空串，可选用 `<NA>` 标记。若导出值或行名已有该字面值则拒绝写入。取消、来源变化或写入失败不替换原文件。SAS 只支持单次可读取的全部结果，特殊文本和单列空值有格式限制。详见[导出范围](../../integrations/r/session/README.md#导出全部匹配行)。 | 存盘前显示范围、列数和行数。导出 2 行 2 列选区，切页后文件仍对应原选区。覆盖空字段、负数、以等号开头的文本。“导出全部结果”跨页验证 120 行和筛选后的 80 行，取消或写满磁盘时不损坏原文件。 |
| R-024 · P1 · 部分 | [Positron 列摘要][pos-data-explorer-summary-panel]显示缺失率、频数和分布。[列概览][overview]可在已加载行、全部匹配行和原表间切换，标出样本范围和上限。列概览的[缺失优先](../../desktop/internal/workbench/science_grid_overview_missing.go)只对已加载行计算缺失率，无法统计的列排在末尾。拖动[直方图区间](../../desktop/internal/workbench/science_grid_profile_range.go)两端或用键盘微调可预览有效值命中数及占比。在已加载范围内可直接[选中匹配单元格](../../desktop/internal/workbench/science_grid_profile_selection.go)，两列数值还可在[选区散点图](../../desktop/internal/workbench/science_grid_aggregate_scatter.go)中框选并返回原表。在全部匹配行和源表范围内可按频数或精确区间起草筛选。可在[频数清单](../../desktop/internal/workbench/science_grid_profile_frequencies_test.go)里搜索类别，R 服务端最多返回频数最高的 32 类。长类别按实际返回的前缀匹配，缩略显示添加的引号和省略号不参与搜索。支持查看离群值和重复键涉及的源行、跳转后返回，以及数值列着色。[工作台测试](../../desktop/internal/workbench/science_grid_analysis_test.go)覆盖数据变化、范围切换和无匹配结果。完整匹配和原表分析仍受服务端与数据量限制，SAS 以已加载数据为主。 | 每页 100 行，核对“净 额”首页有效 75、缺失 25/100、均值约 16.67，次页有效 15、缺失 5/20。零行不报缺失率，全缺失报 100%。[与缺失筛选对照][table-session]时，数值 NaN 计入缺失，Inf 从数值汇总排除，字符 `"NaN"`、`"NA"` 和空串保留。嵌套预览不推算统计。 |

## 图形、Viewer 与帮助

| 编号与状态 | 对照与 OpenIDE 证据 | 目标与复测 |
| --- | --- | --- |
| R-025 · P0 · 已有 | [Positron 图形历史][pos-plots-pane]和 [JB 插件绘图窗][jb32]支持历史、放大和清理。[R 图形设备][session]跨提交保留设备。在图表历史中选择[查看图表缩略图](../../desktop/internal/workbench/science_plot_gallery.go)，可浏览最近 25 张图。单击缩略图切换图形，返回按钮保留当前图的缩放。缩略图按面板宽度换行，缓存随历史淘汰或切换会话释放。[图形工具栏][viewers-ui]和[历史][viewers]管理快照。 | 分三次执行 `plot(1:5)`、`lines(1:5)`、`hist(demo$id)`。在宽栏与窄栏前后浏览、跳选、适应窗口、放大、删除单张与清空，核对序号、边界按钮及空状态。检查图形操作不清空 Viewer。 |
| R-026 · P1 · 部分 | [Positron 图形][pos-plots-pane]可回源、复制、导出 SVG/PDF。[JB 插件导出][jb33]有比例锁和 DPI。图表工具栏的「复制图表为图片」按[首次显示的像素尺寸](../../desktop/internal/workbench/science_plot_clipboard_test.go)把当前 PNG 写入系统剪贴板，无需再次运行 R。OpenIDE [导出][plot-export]支持 PNG、JPEG、TIFF、BMP，可设宽度、高度、宽高比、DPI 并预览。导出钉住打开对话框时选中的那张图。[测试][plot-tests]校验源文件替换。部分基础 R 图形支持 PDF 和 SVG，SVG 要求 Cairo。导出时按像素与 DPI 换算英寸，默认 9×6 英寸。SVG 根元素显式写入点数，保留原 viewBox 和路径。真实 R 4.5.0 和 Cairo 1.18.4 已验证 8.27×11.69 英寸对应 595.44×841.68 pt。R 重放已记录的图形，不重新执行用户代码。[标准 ggplot2 页面](../../integrations/r/session/README.md#导出矢量图)可在首次自动启动图形设备且 Cairo、png 可用时缓存 SVG。真实 Ark 与 ggplot2 3.5.1、4.0.5 已核对路径、透明度、历史图形及回调。当前 R 会话可用 rsvg 时，[导出 PDF](../../desktop/internal/datasession/plot_export_test.go)只使用已捕获的 SVG。预览按整磅显示转换尺寸，827×1169 像素和 100 DPI 应为 595×842 磅。解除比例锁并把横图导出到竖版页面时，快照保留原比例，在页内居中留白。换库、钩子或缺少依赖时保留 SVG。自定义图层、混合页面和栅格图仍提供位图。首次加载 grid 不会重复保存前一张图。在 ggplot2 之后另画的独立基础图仍可导出矢量文件。会话在 execute 包含 plotSource 时只接受项目内的普通相对路径，并记录行号与文档版本。[会话测试](../../integrations/r/session/session.test.mjs)核对：版本匹配时返回该行；版本 v2 的查询返回 plotSource `{ found: true, stale: true, path: "analysis.R" }`，不返回行号。源文件删除后查询返回 `{ found: false }`，原 PNG 字节不变，绘图代码不重跑。带 code 的查询失败且不执行。`../secret.R` 不记录。非法行号类型不运行绘图代码。PDF 仍由设备按指定的英寸尺寸生成。工作台图表面板支持[定位已保存的脚本](../../desktop/internal/workbench/science_plot_source.go)，可重开匹配的项目文件。会话、图形、源文件、权限或用户焦点发生变化时不会跳转。若 R 注册了顶层任务回调，[客户端](../../desktop/internal/datasession/plot_export.go)会暂停请求脚本定位和矢量重绘。仍可导出已捕获的位图。 | 打开导出后切换图形，确认仍写入先前选中的原图。核对透明度、扩展名和不可用原因。在不同 DPI 下核对导出尺寸与预览比例。回源前校验文档版本，找不到源时保留图像，禁止自动重跑绘图代码。 |
| R-027 · P0 · 已有 | [HTML Widgets][jb44]输出交互网页。JB 插件有[网页查看面板][jb34]。OpenIDE 将可见的 htmlwidget 返回值、`View(w)` 或变量面板打开的组件保存到独立目录。[Viewer][widgets]保留最近 25 项。[同一请求的多个结果](../../desktop/internal/workbench/science_widget_history_test.go)按生成顺序加入，默认选中末项。R 调试结束时也能取回显式 `View()` 的多个组件。笔记本和报告块的链接指向末项，后台结果保留尚未移出历史的当前选择。清空历史会撤销浏览器预览服务。会话退出时才清理临时目录，25 项只限制历史条数。点击[在浏览器中打开][widget-external]后才启动该组件的本机预览服务。 | 逐条运行[组件示例][widgets-demo]，在加载中[切换历史并重试][widget-tests]，确认[每页只读取自己的资源][viewer-tests]且不重跑 R。切换后，已打开的外部网页仍可刷新。历史项被淘汰、清空历史或停止会话后，[检查原地址失效][widget-revoke]。不要在日志中记录带令牌的地址。 |
| R-028 · P0 · 部分 | [集成测试][widget-integration]在交互式 Ark 和 Rscript 中分别生成 DT、Plotly、ggplotly、dygraphs 和 networkD3 页面。[Chromium 脚本][widget-driver]分别通过查看器资源通路与外部浏览器本机服务验证页面交互。Linux 已跑通两轮共 20 个组合。[WebKitGTK 实测](openide-widget-checks.md#复验静态-htmlwidgets)发现当前 Viva 依赖会丢失本地脚本的 HTTP 类型，DT 首屏空白。保留类型后，五种组件都通过了原生交互测试。这个修复仅在独立依赖副本验证，待上游合入后再升级复测。操作系统默认浏览器和其他平台仍需真机复测。 | 按[网页验证步骤](openide-widget-checks.md)检查中文搜索、排序、翻页、行选择、悬停、缩放、日期范围、节点拖动和窗口尺寸变化。各目标系统另测 Tab 进入网页再返回编辑器、无内嵌引擎时的外部打开，以及[隐藏、恢复、替换和关闭][widget-life]后的页面状态与资源释放。 |
| R-029 · P2 · 部分 | [Positron 数据应用][pos-develop-data-apps]及 [R 调试][pos-guide-r-debugging]覆盖 Shiny。[查看器](../../desktop/internal/workbench/science_shiny.go)可在受信任的本地项目中运行已保存的 `app.R` 或成对的 `ui.R` 和 `server.R`，仅监听本机。打开浏览器由用户确认，停止操作中断所属请求。[工作台测试](../../desktop/internal/workbench/science_shiny_visual_test.go)检查传给浏览器的地址、原进程与变量。[Chromium 测试](../../desktop/internal/webpreview/shiny_integration_linux_test.go)覆盖[示例][shiny-demo]网页停止、官方直方图重绘和 Ark 中断。应用占用所属 R 会话。可在[隔离的查看器](openide-widget-checks.md)中打开本次回调确认的地址。已实测 Linux WebKitGTK 及 Chromium 同源 WebSocket，Windows WebView2 待复测。macOS 和 Linux 默认 X11 后端使用系统浏览器。切换会话会关闭内嵌页面，回到原会话后可手动重新打开。 | 将 20 改成 21，结果应从 40 变成 42。点击网页的“停止应用”，确认同一控制台恢复。仅关闭网页不会停止应用。页面不可用时按 R-007 处理中断或停止。若需同时使用项目控制台，可在独立终端运行 `Rscript docs/development/openide-shiny-demo.R`，该进程独占自己的 R 会话。 |
| R-030 · P0 · 已有 | [Positron 帮助][pos-help-pane]支持 R 主题。[OpenIDE 帮助面板][catalog]和[链接测试][panels-tests]提供主题、关键词、包索引、前进后退和[结构化文档](../../desktop/internal/workbench/science_help_topic.go)，R 端从已安装的 Rd 提取用法、参数、示例和链接。[追加示例到控制台草稿](../../desktop/internal/workbench/science_help_example_test.go)会保留现有输入和选择的文本，整段可撤销，不自动执行。文档里的 `## Not run:` 多行区间在草稿中保持注释，复制原文不受影响。 | 输入 `stats::median` 回车，搜索 median 并点击限定主题链接，再后退。试 `?paste0` 和不存在的包，失败后可重试。文档中的示例文本不得自行执行，滚动和选择不能改变控制台草稿。 |
| R-031 · P1 · 已有 | [Positron 帮助][pos-help-pane]有 F1、页内检索和前进后退，JB 插件有[本地文档提供者][jb20]。当前[帮助栏](../../desktop/internal/workbench/science_help_browser.go)已有双向导航与[页内检索](../../desktop/internal/workbench/science_help_topic_find.go)。[前进与后退](../../desktop/internal/workbench/science_help_topic_test.go)按主题恢复阅读位置。按住复制按钮时如果文档切换，该次操作取消。编辑器和 [R 控制台草稿](../../desktop/internal/workbench/science_console_help_test.go)都可在光标处按 F1 打开帮助。支持 `包::主题`，保留草稿、光标和历史，不执行命令。等待密码、输入法组字或会话忙碌时不会发送查询。未限定的名称若在多个包中都有帮助，[session.R](../../integrations/r/session/session.R) 会发布既有搜索页，每行给出包名和标题（`包::主题<TAB>标题`）。 | 光标停在 `stats::median` 上按 F1，直接定位限定主题。未限定且重名时列出包名与摘要。页内主键+F 查找，Esc 返回原位置。后退后改查另一主题应清除旧前进分支。 |

## 安装包、项目依赖与后台任务

| 编号与状态 | 对照与 OpenIDE 证据 | 目标与复测 |
| --- | --- | --- |
| R-032 · P0 · 已有 | [Positron 包窗][pos-packages-pane]区分已附加与依赖加载。[包界面][catalog]与 [package_action][session]支持搜索、加载、[安装候选和批量安装](../../desktop/internal/workbench/science_package_install.go)、逐包更新和删除。可按“仅命名空间”筛选依赖，点击该行的蓝色组件按钮即可附加。`pkg::fn`、`library()`、`detach()`、`unloadNamespace()` 后都按当前会话更新。手工挂载的同名普通环境不会提供包的裸函数补全，附加冲突会提示。 | 在一次性包库中安装测试包，核对版本、帮助及附加状态。仅加载命名空间时不可误标已附加。已加载时尝试修改应提示重启。取消删除、只读库、离线和包不存在时不得显示成功。 |
| R-033 · P1 · 部分 | [RStudio 仓库管理][rs-packages]、[Positron 更新筛选][pos-packages-pane]和 [JB 插件任务进度][jb38]覆盖仓库、过期包或批处理。[R 设置](../../desktop/internal/scienceprefs/repositories.go)可指定 CRAN 和其他包源。索引按源顺序去重，批量安装上限 100 个不同包。按住确认键期间更改输入、包源或会话，会取消该次点击。候选列表换源后要重新选择。点击[已选包数](../../desktop/internal/workbench/science_package_selection_test.go)，按输入顺序查看当前安装版本与源码索引、包源主机，逐项移除或排除已安装项。未收录的名称可手工保留，最终平台版本由 R 或 renv 解析。[包面板](../../desktop/internal/workbench/science_package_updates_view.go)按会话检查更新，支持搜索、勾选和逐包预览版本、来源与写入库。缺少索引、离线沿用历史索引或写入受限时分别说明。执行前重新核对预览，保留逐包结果，仅重试失败项，避免 renv 缓存覆盖批准的版本。见[真实包源与失败恢复测试](../../integrations/r/session/repositories.test.mjs)。在包管理的 renv 菜单查看[项目锁定的包源](../../desktop/internal/workbench/science_package_sources_view.go)，支持当前配置目录及根目录的 renv.lock。只显示可核实的 HTTPS 主机名和匹配的设置项序号。这是锁文件的快照，实时会话可以使用其他来源。 | 过滤已附加、可升级包。批量变更前列出当前与目标版本、来源和写入路径。试一项成功一项失败，保留逐项结果且只重试失败项。离线时标明元数据时间，项目配置的只读来源需解释。 |
| R-034 · P0 · 已有 | [RStudio renv][rs-renv]描述项目自动激活。[OpenIDE 初始化][session]直接调用已安装的 renv，支持初始化、状态、快照与非清理式恢复。首次启动握手也会在加载前检查所选配置，拒绝链接文件、超限内容和无效 JSON。[面板测试][panels-tests]覆盖确认。 | 在一次性项目初始化并快照，对比 renv.lock 和实际库。重启后运行 `setwd(tempdir())`，检查仍指向原项目。缺锁文件、缺 renv、库顺序被改时给出修复路径，不能误写全局库或自动联网引导安装。 |
| R-035 · P1 · 部分 | [Positron 包命令][pos-guide-r]覆盖开发时加载与构建任务。OpenIDE [构建面板](../../desktop/internal/workbench/science_build_runner.go)可生成源码包或二进制包、检查、安装、测试和生成文档。[开发工具](../../desktop/internal/workbench/science_build_tools.go)优先使用 devtools，缺少时可独立调用 testthat 测试或 roxygen2 生成文档。运行测试会查找 `tests/testthat/`，普通 `tests/*.R` 可用“检查包”。在构建面板和 R 脚本菜单中，可在 `R/<name>.R` 与 `tests/testthat/test-<name>.R` 之间跳转，并用 testthat [只运行对应测试文件](../../desktop/internal/workbench/science_build_file_tool_test.go)。仅匹配已有常规文件，不穿过符号链接或嵌套包。测试和文档任务在独立 R 进程内运行，依包配置可能编译本机代码。renv 工程只使用通过核验的项目库。[加载到当前会话](../../desktop/internal/workbench/science_build_load.go)在受信任项目中点击后调用 pkgload 或 devtools，保留原 Ark 会话和变量，关闭本次自动编译。要更新本机代码，先单独构建并安装。可以从最近一次失败输出或项目内检查日志跳到 R、Rd 和 qmd 文件的行列。选择日志、加载与跳转都重新核对项目信任、会话和路径。[集成测试](../../desktop/internal/workbench/science_build_load_test.go)覆盖加载成功、重载语法错误及在 `.onLoad` 内中断。中断后移除本次新注册的项目命名空间，核对原进程、变量及重试。已执行的用户代码产生的其他副作用仍可能保留。仍需在 macOS 和 Windows 实测原生工具链。 | 打开含 DESCRIPTION 的包项目，显示实际包根目录。区分加载到会话和独立构建进程。测试失败条目可回文件行号，保留日志。没有 devtools 时验证独立测试与文档工具。缺少对应依赖时提示，不自行安装。 |
| R-036 · P1 · 部分 | [RStudio 后台作业][rs-jobs]和 [JB 插件作业动作][jb17]允许选择脚本、目录与输入对象。[作业面板](../../desktop/internal/workbench/science_jobs_view.go)用独立 Rscript 进程运行，显示进度、日志、重跑与取消。按名称显式传入对象。导回前展示结果与现有绑定，覆盖需要逐次确认，活动绑定等受保护对象不可覆盖。完成后保留有界结果供导回，取消时清理传输文件，Linux 还核对进程的启动时间和退出状态。[取消和重跑测试](../../integrations/r/session/session.test.mjs)会检查已退出但尚未被父进程回收的作业，仍在运行、睡眠或挂起的进程不能通过。 | 独立运行长脚本，同时用前台查询 demo。显示作业名、耗时、进度、日志及重跑。缺省不改前台对象，导入结果须选择目标并预览冲突。取消作业、关项目或脚本报错均释放子进程。 |

## 调试与调用栈

| 编号与状态 | 对照与 OpenIDE 证据 | 目标与复测 |
| --- | --- | --- |
| R-037 · P0 · 部分 | [RStudio 断点][rs-debugging]和 [Positron 调试][pos-guide-r-debugging]可从源码暂停。[R 文件入口][debug]从标题栏或 R 控制台启动独立的 Ark 调试内核。当前 Ark 控制台空闲时可右键脚本行号[调试至此行](../../desktop/internal/workbench/science_debug_until.go)，首次暂停即撤销一次性位置，已有断点和重新运行不受影响。不可执行行可能被 Ark 跳过。[0.2.15 调试通道](../../integrations/r/language/console_debug.go)支持在已有交互内核中运行脚本。打开项目内的 R 脚本，用[脚本工具栏](../../desktop/internal/workbench/science_debug_script.go)上的绿色调试按钮启动，暂停后同一按钮变为黄色并可返回调试视图。窄栏可从更多菜单进入。也可在数据科学菜单、查找操作、脚本右键菜单或 R 控制台菜单选择[在当前 R 会话中调试](../../desktop/internal/workbench/science_debug_session.go)。暂停帧明确标出所属会话。变量面板标明调试前快照并提供“查看局部变量”入口。控制台与 ACP 在调试期间不提交代码。暂停时在编辑器明确选中 R 代码，按 Ctrl+Enter 或 macOS 上的 ⌘Enter 在当前栈帧求值一次。改绑后不抢键，独立调试保留原控制台快捷键。控制台的停止按钮只停止调试。退出时核对清理回执，刷新全局变量和正在浏览的包环境。清理失败时停止向故障内核查询补全，须由用户确认重启。[共享会话实测](../../desktop/internal/workbench/science_debug_session_visual_test.go)核对原 PID、原有变量、断点内求值、继续和重跑。在暂停帧选中 R 表达式，可在数据科学菜单或查找操作中按帧号求值。切换文档、栈帧或选区后原操作失效。调试占用会话时在控制台按 Enter 会提示切换到调试帧求值，保留输入草稿，不执行也不追加历史。[调试结束后的图表](../../desktop/internal/workbench/science_debug_plots_visual_test.go)保留最近 25 页，更新包加载标识，不抢占当前面板。基础图可导出 PNG 和矢量 PDF。含自定义绘制代码且无法直接取像素的页面会提示另存，避免刷新时重复执行。分栏和叠图不会提前解除这一保护。用户脚本关闭默认绘图设备后，即使新开 PNG 文件复用了原设备编号，也不会被收进图表历史。[断点批量回归](../../desktop/internal/datasession/ark_debug_input_test.go)覆盖 120 个文件共 9600 个断点。发送队列上限 16 MiB，超限拒绝本次写入，不阻塞接收线程。适配器测试在同一进程反复调试，核对工作目录、断点与条件清理、异常退出和中断。首次运行和重新运行都在自动保存前校验项目根目录与脚本真实路径。跳出项目的软链接不会触发其他文件保存。[首次调试和重跑](../../desktop/internal/workbench/science_debug_visual_test.go)会等待保存完成，切换到别的标签不会改变启动目标。原标签关闭或被替换、保存失败、项目撤销信任后即使再信任，都会取消[待启动的请求](../../desktop/internal/workbench/science_debug_target_test.go)。实际修改脚本后重跑，断点处的 n 从 8 变成 6，退出时得到 `score=3`。窄面板菜单与高分屏按钮已通过[桌面回归](../../desktop/internal/workbench/science_debug_header_test.go)，[实际右键调试](../../desktop/internal/workbench/science_debug_condition_visual_test.go)已覆盖脚本启动、警告、外部文件抛错及返回项目用户帧。 | 先在控制台创建脚本需要的数据，选择共享会话调试，核对调试中已完成的赋值在停止后仍可见。暂停后选择重新运行，确认[同一 R 进程](../../desktop/internal/workbench/science_debug_rerun_visual_test.go)先同步上一次的图表和对象，再进入新一轮调试。若脚本被移走，保留会话并提示，避免重复执行。再保存 demo.R，在 round 行设断点，从「运行 → 调试」、已绑定的 F5、编辑器右键菜单或“运行文件”旁的调试按钮启动独立 Ark 内核。未打开过调试面板时也应能启动当前 R 文件。若已选择其他运行配置则尊重该配置。进入暂停后，核对命中行、局部 y、单步、继续和退出。未保存修改须说明执行版本。拒绝信任、无适配器、项目外路径不能启动或误选其他语言。 |
| R-038 · P1 · 部分 | [Positron 断点][pos-guide-r-debugging]区分待激活、有效、编辑失效和不可命中。无需先打开调试窗口，在 R 脚本行号栏右键可[直接添加条件、命中次数或日志断点](../../desktop/internal/workbench/science_debug_gutter.go)。保存后才提交，取消、输入法组词中或按住保存后修改字段都不会写入。OpenIDE 显示 [Ark DAP][dap] 确认的实际位置，空行和跨行表达式可调整，无法命中的闭括号显示拒绝原因。若 Ark 把单行代码块后的第一条语句误判成闭括号，[断点提示](../../desktop/internal/workbench/science_debug_inline_breakpoint.go)会建议将闭括号移到单独一行，或在断点前留一空行。连续收到相同拒绝原因时，提示仍随实际行号更新。提示不会改写用户脚本。断点来自不同目录下的同名文件时，[断点列表](../../desktop/internal/workbench/science_debug_hover_visual_test.go)显示项目相对路径，编辑或禁用只影响选中的脚本。[单击断点或按 Enter](../../desktop/internal/workbench/science_debug_breakpoint_rows_test.go)打开请求的源码行，移除使用行末独立按钮。若 Ark 另选可执行行，断点菜单可直接跳到实际绑定行。源码、会话或绑定改变后旧菜单失效。脚本加载后新增的断点若仍未获 Ark 确认，会提示未命中时重新调试，保留用户断点，等待用户决定何时重跑。面板变窄时优先保留能区分两个文件的上级目录、文件名及行号。Ark 的长警告会给原文件名和行号留出空间，悬停可查看[完整路径和警告](../../desktop/internal/workbench/science_debug_condition_visual_test.go)。首次编辑启动后由 `source()` 加载的辅助脚本会撤销当前行和旧断点。保存、关闭标签或迟到的响应都不会在运行中的旧代码上恢复断点。重开未改动的文件时，即使由栈帧跳转先完成内容核对，也会补发等待生效的断点。重开可编辑的无标签预览也核对内容。同一会话同一文件的排队设置只发送最新版本，见[脚本编辑与队列测试](../../desktop/internal/workbench/debug_script_edits_test.go)。在行号边栏悬停可看状态和原因，运行中更新时跟随变化。键盘也可从断点对话框查看原因，见[悬停测试](../../desktop/internal/workbench/science_debug_hover_visual_test.go)。R 命中次数仅接受非负整数，从第 N 次条件匹配起触发。行号悬停和断点列表会展示条件、起始命中次数与日志模板。查看提示不会执行任何表达式，移动到可执行行的日志点标明实际记录位置。Ark 将条件、计数或日志断点与其他断点确认到同一行时，[重叠提示](../../desktop/internal/workbench/science_debug_overlap_test.go)列出原始行号，提醒同一表达式可能漏停或漏记。内置 Ark 不支持按函数名绑定断点，弹窗引导在函数体内设置行断点，保留其他调试适配器的配置。组合条件、计数和日志点已在[真实工作台](../../desktop/internal/workbench/science_debug_hit_count_visual_test.go)与[插件](../../integrations/r/language/ark.test.mjs)实测，日志中的终端链接仅显示为文本。 | [真实 Ark 工作台](../../desktop/internal/workbench/science_debug_condition_visual_test.go)验证普通 `source("helper.R")` 的断点在编辑、保存及重跑后的行为。显式传入 `keep.source` 的脚本由 Ark 决定能否绑定。Ark 将源路径按文件 URI 解码。同目录中若 `src%20name.R` 和 `src name.R` 等不同文件在解码后冲突，OpenIDE 会[阻止误命中](../../desktop/internal/workbench/science_debug_paths_test.go)，提示重命名并重跑。只清除本次会话可能误命中的文件断点，保留编辑器里的行号、条件和日志模板。检查覆盖 `#`、`?` 及百分号转义，包括 `src.R#1.txt` 这类无标准扩展名的脚本、带孤立百分号的文件名，以及宿主系统允许的 `src.R#v:1`、尾随空格和制表符。警告转义控制字符，不会放宽打开脚本的路径限制。每个目录最多读取 8192 项。单独含特殊字符的文件仍交给 Ark 确认。另在空行、闭括号和多行调用中设点。状态以运行时确认行号为准，悬停或键盘聚焦可读原因。修改已设点的文件应标为待重新加载，复跑后校准行号，避免显示错误的当前行。 |
| R-039 · P0 · 部分 | [Positron][pos-guide-r-debugging]随栈帧切换控制台、变量和补全，[RStudio][rs-debugging]保留原控制台环境。调试当前会话并暂停后，可以在 R 控制台用[栈帧求值按钮](../../desktop/internal/workbench/science_debug_draft.go)检查选中的表达式，无选区时使用整份草稿。[栈帧选择器](../../desktop/internal/workbench/science_debug_frame_picker.go)列出函数、帧号和文件行，可直接切换目标。切到调用者，在控制台的 `sales$` 后按 Ctrl+Space 或 Tab，可从所选栈帧已确认的列表或数据框引用[读取成员补全](../../desktop/internal/workbench/science_debug_members.go)。不执行求值，重复名和过期请求不合并到候选中。选择后保留草稿、选区与输入焦点，局部变量和已有监视随帧刷新，不执行草稿，也不重跑单次求值。[共享调试控制台](../../desktop/internal/workbench/science_debug_execution_console_test.go)暂停时提供继续、单步跳过、进入和跳出，窄栏菜单可执行同一动作。状态栏显示所选栈帧的文件和行号，空间不足可悬停查看，源码修改后撤掉旧行号。脚本运行时也可从[控制台请求暂停](../../desktop/internal/workbench/science_debug_console_pause_visual_test.go)，确认停下后显示继续与单步，保留同一进程及草稿。求值会保留输入和焦点，直接回车不会把草稿发往正在调试的全局环境。暂停时可在控制台显式选中表达式并按 [Ctrl/⌘+Enter](../../desktop/internal/workbench/science_debug_console_shortcut_test.go) 在所选帧求值。没有有效选区时不会执行整篇草稿，快捷键沿用运行选区配置。状态栏提供[本帧最近一次控制台求值的详情](../../desktop/internal/workbench/science_debug_console_result.go)，可查看值或错误，不再次执行表达式。仅在确认名称和结果都是可显示的普通标量时预览数值。切帧或继续执行后入口失效。切换到外层调用时，[控制台补全](../../desktop/internal/workbench/science_debug_suggestions.go)只提供当前 Ark 调试帧中已加载的局部名和字段，以及 R 基础词表。补全条目标明帧号、类型和对象图标。普通数值与布尔值可预览，活动绑定、延迟求值、受保护数据和来源不明确的值不自动展开。返回栈顶后使用 Ark 语言服务。外层帧暂不提供参数签名和未加载的成员。遇到深调用栈时，OpenIDE 自动滚至选中的用户帧，手动滚动后保持当前位置。[悬停查看局部值](../../desktop/internal/workbench/science_debug_local_hover_test.go)只读取当前暂停行、当前栈帧中已取回的直接引用，不执行鼠标下的表达式。区分 `TRUE`、`NULL` 等常量和反引号引用的同名变量。源码已变化、上下文不明确或超过扫描范围时保留常规编辑器帮助。不同目录下的同名脚本会在[调用栈](../../desktop/internal/workbench/science_debug_condition_visual_test.go)中显示目录，复制位置保留项目子目录。使用[返回所选栈帧](../../desktop/internal/workbench/science_debug_return_test.go)可从其他编辑器回到当前暂停位置。警告和错误窗口中的[所选栈帧](../../desktop/internal/workbench/debug_condition_frame_test.go)可回到项目内当前调用者，外部抛错时也不会把调用者标成错误源。[筛选暂停帧变量](../../desktop/internal/workbench/science_debug_variable_filter_test.go)只匹配已展示变量的名称和类型，保留父级路径，不要求额外展开或求值。[定位局部变量](../../desktop/internal/workbench/science_debug_local_hover_test.go)可从暂停位置的编辑器选区跳到已加载的直接局部符号，包括已被监视的对象，不触发重新求值。[局部表格](../../desktop/internal/workbench/science_debug_table_test.go)在暂停的变量菜单支持数据框、矩阵（包括 raw）和多元素向量。此命令会在所选调用帧中执行 R 表达式，明确点击后才求值。辅助函数在基础环境中创建，但初次 `::` 查找仍可能命中外层环境的自定义绑定。显示栈帧、行名、列标签和类型图标。暂停帧的 `POSIXct` 按 UTC 展示，列提示明确标出 UTC，日历日期与时长不附加时区。换页仅查询当前栈帧，切帧后旧窗口失效。[编辑已有 R 监视](../../desktop/internal/workbench/science_debug_watch_edit_test.go)时，按 Enter 才会应用并求值。撤销历史只在本次编辑内生效。[R 调试结果图标](../../desktop/internal/workbench/science_debug_result_type_test.go)与变量面板共用类型标识，折叠重复的类型前缀，保留原始值供复制。失焦保留草稿，切换调用帧不执行草稿。[监视结果展开](../../desktop/internal/workbench/science_debug_watch_tree_test.go)按 Ark 返回的引用读取列表和数据框，展开多个表达式不重复运行这些表达式，刷新、切帧或重新求值后旧引用失效。[条件类型](../../desktop/internal/workbench/science_debug_condition_test.go)在受信任且插件版本为 0.2.11 及以上时按需从 Ark 读取，旧版只显示原消息。可在「更多」里[折叠项目外的调用](../../desktop/internal/workbench/science_debug_stack_test.go)，默认关闭。折叠时保留首帧、选中帧和原始编号，点击省略段可临时展开。可将当前线程已载入的可见调用栈复制为文本，菜单打开后若暂停位置已变化，取消此次复制。普通 R 控制台有[返回独立调试会话](../../desktop/internal/workbench/science_debug_header_test.go)的入口，提示暂停帧名称。窄面板可从菜单打开。切回时不会重启控制台或提交当前草稿。按下按钮后调试结束或切换会话，松开鼠标不会触发新会话中的操作。监视列表独立滚动，长表达式会给结果和删除按钮留出空间。暂停时求值后，原有监视会标为“旧结果”，可以只重新计算一条。求值菜单可分别复制表达式、结果或失败消息。需要查看模型或表格的 R 打印格式时，显式选择“求值并打印输出”。该操作会执行草稿和相应的 `print` 方法一次。再次打开只读输出和复制文本均不重复执行。若 Ark 为结果返回子项引用，可在[只读结果树](../../desktop/internal/workbench/science_debug_completion_visual_test.go)展开列表和数据框，不重算原表达式，也不把临时结果写入监视。同一批返回的重名同值成员按原位置保留。适配器可请求后续页，当前 Ark 也可能一次返回全部成员。暂停帧中单项监视出错后，右键可只重试这条表达式，其他带副作用的监视不会一起执行。请求期间显示“正在求值”，旧值不可复制。其余监视与草稿不变。[实际会话测试](../../desktop/internal/workbench/science_debug_completion_visual_test.go)验证其他带副作用的监视没有被重复执行。OpenIDE [真实双内核测试](../../desktop/internal/workbench/science_debug_console_visual_test.go)中，原控制台的 x 为 91，暂停帧和调用方的 x 分别为 2 和 3。调试控制台标明独立内核与帧，源码、监视和求值同步更新，排队继续或等待 Ark 恢复执行期间，旧值有标记，暂停切帧、编辑求值和刷新监视。继续、单步、进入和跳出按请求编号配对。栈未到达或读取失败时也按停点限制为一个控制请求。等待期间阻止重复操作，超时或被拒可在原帧重试。重试或切换停点清除该次控制失败的提示，保留其他错误。迟到的拒绝不干扰新请求，继续后清空过期结果。[时序测试](../../desktop/internal/workbench/debug_inspection_order_test.go)覆盖旧请求迟到、检查超时和切帧时取消排队写入。R 条件停止时优先选择项目内有源码的帧，仍可手选库帧。删除、重新添加或改写同名监视时只接收对应条目的结果，旧按钮的松开动作也不会落到新条目上。排队的继续操作取消或被拒绝后可以恢复刷新。切换栈帧、线程或会话后，旧菜单不会改写变量或监视项。监视编辑草稿保留，返回并重新聚焦后再提交。从局部变量菜单添加监视时锁定当前栈帧，变量不存在时不回退到全局同名对象。[同前缀的长变量名](../../desktop/internal/workbench/science_debug_local_visual_test.go)保留首尾，换行按转义形式显示，复制保留原始名称。含控制字符的字段不自动生成监视表达式。在暂停行选中直接引用的局部变量名，可从编辑器菜单添加监视。每次命中时只在当前帧核对同名绑定，不执行选中的源码。历史菜单区分局部监视和手写调用。选择一项只回填原始表达式。用上下方向键回看历史后，可恢复原草稿和光标。正在输入法组字或有选区时，方向键仍供编辑器使用。对原始表达式为调用或符号的函数实参，仅在已加载的 `rlang` 证实绑定已求值时读取。不确定时显示单独提示，与 R 的 `NULL` 和用户符号区分。检查不会主动加载包或强制求值。展开局部数据框或列表，右键具名字段可复制精确取值表达式或添加监视。[字段监视](../../desktop/internal/workbench/science_debug_local_visual_test.go)按完整名称在对应帧取值，避免部分匹配和自定义 `[[` 方法的副作用。手写表达式按 R 原有作用域求值。暂停求值、打印和监视支持[由简单语句组成的独立外层代码块](../../integrations/rcode/paused.go)，保留输入原文，一次提交内部语句并显示末项值。直接调用 if、for、while、repeat 或其他嵌套块可能触发 Ark 再次暂停，识别后会在本地提示。暂停帧中直接调用 `browser()`、`debug()` 或 `debugonce()` 可能卡住调试内核，[求值入口](../../integrations/rcode/paused_test.go)在发送前也会拦截这些调用。检查能识别带反引号或引号的调用名及转义写法，单独传入同名参数仍可用。成员函数名和匿名函数返回的字符串不会被当成直接的调试调用。此检查不分析动态生成的代码或间接调用。[停点超时](../../desktop/internal/workbench/debug_inspection_timeout_test.go)后保留现场，可手动停止调试再重跑。若同一请求随后收到 Ark 明确的成功或拒绝回复，未响应提示会消失，迟到的值不会写回。在编辑器选中一段 R 代码，点击当前栈帧标题旁的[计算编辑器选区](../../desktop/internal/workbench/science_debug_completion_visual_test.go)，只在标出的帧运行一次，保留求值草稿与历史。编辑器右键菜单标明目标帧，可只求值或[求值并打印选区](../../desktop/internal/workbench/science_debug_completion_visual_test.go)。打印会显示表格或模型的多行输出，只执行一次选择的代码。切换脚本、栈帧或选区会使旧点击失效。Ark 未声明通用调试补全能力。暂停后可在求值框用 Ctrl+Space 或变量按钮筛选本帧已加载的局部名称。展开当前帧内的 data.frame 或 list 后，也可在 `$` 后补全已加载的具名字段，支持连续沿展开的层级补全（例如从 model 到 `拟合 甲`、result 和 `净 额`）。任意一层折叠或重名时不会猜测下一层。跳过重复名称和纯数字占位符，对含空格的名字补反引号。选中只修改草稿，不触发求值、不查询原 R 控制台。求值框运行命令后重读当前帧变量，也可手动刷新以取回已改变的值和子项。刷新不会重跑命令或监视。切帧关闭旧候选并保留输入，见[调试补全测试](../../desktop/internal/workbench/science_debug_completion_visual_test.go)。暂停时自动定位项目内有源码的帧。未打开的脚本沿用编辑器解码，测试包含带字节序标记的 UTF-16LE。二进制内容和无法无损解码的文件不会自动打开。点击项目内的调用帧可切到对应脚本的行和列。在真实 Ark 中来回切换 `project_step()` 和 `caller()` 时，局部变量和监视值同步从 13 变为 7，再回到 13。[嵌套字段](../../desktop/internal/workbench/science_debug_local_visual_test.go)可从已展开的局部变量树复制访问表达式或直接监视。每一层都需载入完整且键名唯一。自动生成的监视在换帧后重新核对绑定和字段名。活动绑定、尚未求值的调用或符号、重名字段、环境成员不自动取值，也不调用自定义 `[[` 方法。手写求值仍按原表达式运行。实测 `model[["拟合 甲"]][["result"]][["净 额"]]` 在数据框中读到 34，切换帧不回退到全局同名对象。未完成的读取不会覆盖后来选中的帧。切到其他调试会话再返回，先前发出的栈请求也不会把编辑器带到旧位置。跨文件可后退到原光标，连续单步不逐行占用历史。未改动的脚本关闭后重开，核对文本一致后保留断点和执行位置。关闭期间内容变更会使旧位置失效。通过符号链接打开项目目录时，可将 Ark 返回的真实路径映回启动时的项目标签。回读时再次核对根目录身份。外部文件、项目内额外的符号链接、已改源码和待恢复草稿不自动打开，见[定位测试](../../desktop/internal/workbench/science_debug_source_test.go)。 | 新建外层函数调用 score，两个函数中设置同名局部变量。切帧时源码、调试变量、求值框和监视必须标明当前帧并只显示该帧结果。普通控制台保留原会话并显示区别。恢复执行后清掉过期值，保留监视表达式。 |
| R-040 · P1 · 部分 | [Positron 调试][pos-guide-r-debugging]支持错误、警告与暂停。OpenIDE 为 Ark 的错误、警告与中断开关提供中英文说明。当前唯一的 Ark 脚本自然结束并[返回非零退出码](../../desktop/internal/workbench/science_debug_exit_test.go)时，调试面板显示退出码和错误输出。焦点在输出列表时用主键+C 复制原行，右键或 Shift+F10 可[复制本行或当前保留的全部输出](../../desktop/internal/workbench/science_debug_output_view_test.go)。复制内容可能含自行打印的敏感值。选中行有底色，长行保留 512 字预览。转义后超过 4 MiB 会提示并保持剪贴板原样。主动停止和停放的其他会话不会抢走当前视图。[调试结束后](../../desktop/internal/workbench/science_debug_filters_visual_test.go)仍显示 Ark 已确认支持的开关，可为下次调试调整暂停条件。暂停期间也可从[调试控制台](../../desktop/internal/workbench/science_debug_pause_visual_test.go)查看和复制当前条件，保留原有输出。OpenIDE [暂停控制](../../desktop/internal/workbench/debug_pause.go)收到内核停止事件后才显示暂停，拒绝、迟到或超时可恢复操作，仍可终止程序。[原生调试测试](../../desktop/internal/workbench/science_debug_pause_visual_test.go)已在 Linux 用 Ark 0.2.5 步进、暂停长循环、查看用户变量、终止并传播未捕获的错误。主动暂停长循环时优先显示有项目源码的用户帧。收到 Ark 的 R 条件说明后，可在暂停期间查看并复制完整的多行消息，包括换行和空格。继续运行或切换线程、会话时关闭旧提示。Ark 0.2.6 已验证暂停后直接定位到 `bounded()` 并读取变量，无需再手选调用帧。脚本自然结束时允许本地适配器自行回收内核进程。Linux 上 R 插件 0.2.6 的[跨文件测试](../../desktop/internal/workbench/science_debug_condition_visual_test.go)已验证警告帧中的 `marker=13`。外部脚本报错时先选项目调用方 `marker=7`，仍可手选外部帧查看 `marker=77`。暂停时修改断点、静音或条件开关，继续与单步会等这些更改发出。等待恢复执行的确认时，暂停帧的操作暂不可用。如果此时控制台菜单发生变化，松开“返回调试器”不会误触“停止”。更换会话、结束暂停或发送失败会丢弃旧的继续指令，见[请求顺序回归](../../desktop/internal/workbench/debug_inspection_order_test.go)。真实 Ark 在第一次警告暂停后关闭警告开关并立即继续，同一轮跳过了第二次警告。[长计算暂停测试](../../desktop/internal/workbench/science_debug_pause_visual_test.go)覆盖 Ark 将用户中断报告为 step 的场景。若 `proc.time()[3]` 与调用函数位于同一行列，仅在索引帧没有局部变量而调用帧有变量时改选调用帧，仍保留两层供手动选择。原生代码中断时机和其他平台仍需复测。 | 按协商能力展示开关。分别触发 warning、stop 和长计算，记录能否定位用户帧、查看条件文本、继续传播及退出。拒绝或超时时保留终止操作，不能假装已暂停。 |

## 数据导入、连接与可复现文档

| 编号与状态 | 对照与 OpenIDE 证据 | 目标与复测 |
| --- | --- | --- |
| R-041 · P1 · 部分 | [RStudio 本地导入][rs-data-local]和 [Positron 导入][pos-import-data]有预览与可复制代码，JB 插件有 [CSV][jb30] 和 [Excel][jb31] 设置。[导入向导](../../desktop/internal/workbench/science_import_view.go)从项目树和变量窗打开。可逐列选择自动推断或显式类型，修改 CSV 解析选项、Excel 工作表或范围后重新核对预览与 R 代码。自动范围先探测至少 32 行，未命名的晚出现列超出窗口时拒绝截列并提示选择 A1 范围。同名对象需确认，取消或失败保留设置。真实回归覆盖超长编号、未闭合引号、单列引号空记录、末尾无换行、Excel 空白首行、合并标题和第 1001 行的混合文本。Excel 需要 readxl。首张表为空时仍可切换工作表。Excel 与分隔文本可跳过开头的说明行，Excel 范围与跳行互斥。文本分隔符可手选或参考开头最多 128 行、64 KiB 自动检测，检测有歧义时需手选。预览时可切换点号或逗号作为小数点。按[源文件列号](../../desktop/internal/workbench/science_import_fields.go)勾选 CSV 或 Excel 字段，搜索只筛选左侧列表，全选或清空只影响匹配项。预览、复制代码和实际导入保留源文件顺序、重复列名和空列名，读取限额仍按全文件计算。只导入部分列时会重新核对列名和位置，表头变化需重新预览。分隔文本列名合计上限为 1 MiB。使用 [haven](../../desktop/internal/workbench/science_import_haven.go) 可导入 SAS、XPT、SPSS、压缩 SAV 和 Stata。可预览变量标签与格式并保留特殊缺失值。导入 SAS 数据集时可手动选择项目内的格式目录文件，单设目录编码并预览匹配到值标签的列数。编码错误会提示核对，XPT 按 haven 默认方式读取。[已验证](../../desktop/internal/workbench/science_import_haven_test.go)项目内本地文件、8 MiB 文件限制和错误时保留原对象。 | 从文件树与变量窗启动同一向导。CSV 修改分隔、编码、标题、列类型与缺失标记，Excel 选择工作表和范围。预览标注采样数，代码同步变化。复制不执行，导入前确认同名对象，失败保留配置。 |
| R-042 · P2 · 部分 | [Positron 连接面板][pos-connections-pane]与 [RStudio 数据连接][rs-data-connections]支持连接和模式浏览。OpenIDE 的[导入向导](../../desktop/internal/workbench/science_import_view.go)通过 DBI 和 RSQLite 只读浏览项目内的 SQLite 文件，支持选表、[搜索和勾选字段](../../desktop/internal/workbench/science_import_sqlite.go)、限行预览、复制带引用的 SQL 和 R 代码、导入和断开。投影变化使旧预览失效，清空选择不会触发全表读取。[真实测试](../../desktop/internal/workbench/science_import_selection_test.go)核对预览、实际导入和复制代码的结果。结构变化后须重连。超出 R 整数范围的编号和混合文本列按文本读取，有损转换会阻止导入。当前仅支持本地 SQLite。 | 用临时 SQLite 库从 R 建连接，展开表与列，限行预览、复制带引用的查询、断开后清空关联预览。慢请求可取消，重连不可复用旧结果或记录明文凭据。 |
| R-043 · P1 · 已有 | [Positron 脚本单元][pos-code-cells]支持 `# %%`、`# +` 及运行上方单元。[RStudio 章节][rs-code-sections]支持标题导航和折叠。[单元命令](../../desktop/internal/workbench/science_r_execution_view.go)提供当前、上方、运行后前进与范围显示。识别顶层标记，保留空单元边界。[章节菜单](../../desktop/internal/workbench/science_r_sections_view.go)可定位或折叠 RStudio 风格标题，支持 `----`、`====` 和 `####`。已跳过未完成的表达式、字符串与调用内的注释。[脚本操作](../../desktop/internal/workbench/science_r_script_actions.go)提供当前单元、运行上方、运行整个脚本、插入单元和章节。默认键分别为 Ctrl+Shift+Enter、Ctrl+Shift+Alt+P、Ctrl+Alt+R、Ctrl+Shift+I、Ctrl+Shift+R，macOS 使用 Command 和 Option。用户或插件占用快捷键时保留已有绑定。可用 Ctrl+PageUp 或 PageDown 在单元间移动，Ctrl+Alt+P 或 N 运行紧邻的上一或下一单元，Ctrl+Alt+Shift+N 运行下方所有完整的单元。跳转能到达空单元，运行不跳过空单元去找下一段代码。 | 写两段单元和章节标题，显示当前单元范围及运行、运行上方、运行后前进。Shift+Enter 只执行当前单元并移至下一段。注释字符串、空段和最后一段不应误执行相邻代码。 |
| R-044 · P1 · 部分 | [Positron Quarto][pos-quarto]与 [RStudio 可视编辑器][rs-visual-editor]支持文档开发。[按住代码块操作](../../desktop/internal/workbench/science_r_chunks_press_test.go)期间切换文档、选区、会话或正在运行的任务，释放时不会执行或停止新目标。OpenIDE 的 [R 代码块工具栏](../../desktop/internal/workbench/science_r_chunks.go)支持在已保存的 `.qmd` 和 `.Rmd` 文档中执行当前、上方、下方或全部 R 代码块，并查询渲染引擎。当前块由用户显式运行，批量执行会跳过禁用求值的块，失败后停止并支持回到来源行。执行当前、上方、下方、全部和插入代码块的默认键依次为 Ctrl+Shift+Enter、Ctrl+Alt+Shift+P、Ctrl+Alt+Shift+N、Ctrl+Alt+R、Ctrl+Alt+I。上方和下方都不包含当前块。macOS 使用 Command 和 Option。聚焦 R 脚本、报告或笔记本时，⌥⌘R 可以运行整个文件。macOS 的默认调试键也使用这一组合，启动调试到会话结束期间[优先留给“继续”](../../desktop/internal/workbench/science_r_script_actions_test.go)。已被用户或插件占用的键不再触发代码块操作，菜单和工具栏同步隐藏其提示。切换会话或关闭文档会取消后续调度。窄分栏将次要命令收入更多菜单，160 点宽度仍可运行、选择会话、回看和清空结果。[会话][session]只在查询阶段读取文件，执行交给当前受信的 Ark 会话。[真实测试](../../desktop/internal/workbench/science_r_chunks_test.go)覆盖光标定位、首次启动、会话警告和过期请求。[单文档预览](../../desktop/internal/workbench/science_r_render_runner.go)使用当前选定的 R、Quarto 或 rmarkdown 渲染独立 HTML，可在查看器打开、停止任务、查看日志并另存。源文档的目标格式不变，执行的用户代码仍能写文件。[真实渲染测试](../../desktop/internal/workbench/science_r_render_visual_test.go)覆盖相对资源及错误位置。[结构面板](../../desktop/internal/workbench/science_r_outline.go)按标题层级列出已闭合的 R 围栏、标签和批量跳过状态，支持搜索、折叠及转到来源。浏览未保存的修改或只读文档时无需启动 R。从 HTML 按钮旁的下拉菜单或窄窗口的更多菜单渲染 Word 与 PDF，成功后可另存文件。源文件的默认格式不变。每次渲染会执行文档代码，另存不重跑。用相对路径引用文档目录中的 PNG，四种导出组合都应包含图片。二进制报告上限 8 MiB，独立于 HTML 查看器，见[实际渲染和另存测试](../../desktop/internal/workbench/science_r_render_report_visual_test.go)。Linux 实测 [R Markdown](openide-report-demo.Rmd) 和 [Quarto](openide-report-demo.qmd) 的四份文件均含自动挡 17.1、手动挡 24.4 mpg。尚未覆盖站点构建和可视编辑。 | 在同一文档混排 R、普通 Markdown 和其他语言围栏。工具栏可插入、运行当前块、运行上方和清空输出。展示实际渲染引擎、格式与路径。缺 Quarto 或 rmarkdown 时保留源码，错误能跳回相应块。 |
| R-045 · P1 · 部分 | [Positron 行内输出][pos-quarto-inline-output]强调文档与控制台配对。OpenIDE 的 [Quarto 与 R Markdown 编辑器](../../desktop/internal/workbench/science_r_chunks_view.go)支持选用当前控制台或独立的 Ark 会话。`.qmd` 默认独立，`.Rmd` 默认沿用当前控制台。独立执行以文档所在目录为工作目录。输出区提供可折叠文本、图表轮播、过期标识和图表面板入口。[代码块历史](../../desktop/internal/workbench/science_r_chunk_history.go)保留每块最近一次结果，可切换查看、定位、单独清除或合并查看上次批量运行。已用[真实会话](../../desktop/internal/workbench/science_r_document_session_test.go)验证两份同名文档、交互读入、切换与重连。[行内摘要](../../desktop/internal/workbench/science_r_chunks_inline.go)在各块结束围栏旁显示最近一次的单行输出、图表数、错误或中断状态。折叠后仍可查看，不写入源文件。已有 CodeLens 或 Git 行内注释时保留原注释。多行文本与图片在输出区查看。[交互结果](../../desktop/internal/workbench/science_r_chunk_widget_test.go)归属运行时的文档和会话。在历史中选中单个代码块，即可重开对应的 htmlwidget 或用浏览器打开。若已切换会话，先确认切回。查看器历史清空、淘汰或原会话结束后，旧入口失效。 | 同时打开不同子目录的两份 .qmd，各设 x 为不同值，核对相对路径和结果归属。改动后旧输出标为过期。折叠、清空、重新执行图表块时焦点留在文档，交互式读入不应卡住进程。 |
| R-046 · P1 · 部分 | [Positron 笔记本][pos-jupyter-notebooks]整合变量与帮助。[IRkernel][jb39]和 [Ark][jb43]都能注册 R 内核。OpenIDE 的 [文件读写模块](../../desktop/internal/rnotebook/book.go)支持识别 Jupyter v4 R 文档、局部编辑单元格和更新输出。保留其余元数据，图片只解析 PNG，不执行保存的活动内容。在本地项目树新建或打开 R 笔记本，可通过[单元格视图](../../desktop/internal/workbench/science_notebook_view.go)和 JSON 源码切换、调整单元顺序、查看结果。可用文档专属会话或当前 R 控制台，[交给 Ark 执行](../../desktop/internal/workbench/science_notebook_execution.go)单元或全部代码，出错即停。Ctrl 或 Command+Enter 留在当前单元，Shift+Enter 前进。编辑后迟到的结果不会覆盖新内容，保存时检查输入法和外部冲突。[代码提示](../../desktop/internal/workbench/science_notebook_language.go)使用该单元对应会话的 Ark，支持 Ctrl+空格、Tab、参数提示和 F1 查帮助。未连接专属会话时仅提供静态名称。状态栏及转到行跟随当前单元格的 UTF-16 坐标，语言服务指向已配对的 Ark。切到源码后回到 JSON 的坐标与服务。[Markdown 单元格](../../desktop/internal/workbench/science_notebook_markdown.go)用预览按钮或主键+Enter 开关实时预览。最多 64 KiB、2,048 行，不读取图片、不打开链接、不运行围栏。可直接打开[示例](openide-notebook-demo.ipynb)。[单元格交互结果](../../desktop/internal/workbench/science_notebook_widget.go)可回到该单元最近一次成功执行生成的最后一个 htmlwidget。可用查看器或外部浏览器打开，切换到其他会话后需先明确切回所属会话。保存为 `text/plain` 说明，不写入交互页面或会话地址。编辑代码、查看原始 JSON、清空历史或关闭会话后不能从旧链接打开。未实现任意 Jupyter 前端组件通信。[真实 DT 测试](../../desktop/internal/workbench/science_notebook_widget_test.go)核对两份结果、跨会话、单元格重排、清除与浏览器地址。 | 从新建或打开 .ipynb 开始，区分同名不同路径的内核。主键+Enter 运行并留在本格，Shift+Enter 前进。乱序执行核对计数，保存后重开保留文本、错误和图像。未信任时不自动运行活动输出。 |
| R-047 · P1 · 部分 | [Positron 解释器][pos-managing-interpreters]和 [JupyterLab 运行列表][jb42]区分关闭编辑器与结束内核。OpenIDE 的 [文档会话](../../desktop/internal/workbench/science_r_document_session_close.go)可保留、停止或返回文档，忙碌时保护正在执行的操作。有未提交的控制台输入时，关闭确认也会说明草稿的保留范围。保留后凭相对路径和当前进程身份主动重连，重启或换名不会误连同名控制台。还需补跨项目会话管理。 | 标明文档、控制台和内核对应关系。关闭最后一个关联文档时明确询问是否保留内核，有持续任务时可返回文档。重连需验证内核标识，重启后清空计数和过期变量，不能误关项目控制台。 |

## 性能、权限与外部产品复测

| 编号与状态 | 对照与 OpenIDE 证据 | 目标与复测 |
| --- | --- | --- |
| R-048 · P0 · 部分 | [Positron 网格][pos-data-explorer-data-grid]面向大型数据集。JB 插件将[加载块][jb27]和[界面分页][jb26]分开。[OpenIDE 基准][grid-bench]测量预览和滚动，[连续滚动](../../desktop/internal/workbench/science_grid_scroll_session_test.go)覆盖百万行表筛选后双向预取与切列。[R 端][session]限制单页最多 1000 行、256 列、25000 个单元格、8 MiB 值数据。 | 在同机基线与候选版本各运行多轮。使用 100 万行、25 列数值表，分别记录首次取页、重复翻页、过滤排序后翻页的中位数和 P95。滚动另记每帧耗时和分配量。超限页需提示缩小范围且保留上页。[实测与复测命令](openide-grid-measurements.md)分别记录桌面滚动和四轮真实 Ark 往返。 |
| R-049 · P0 · 部分 | [输出组件][panels]追加时复用已有行。Linux 的[会话实测](openide-grid-measurements.md)记录十轮启动、输入和回收。[R 端][session]单次读取每个输出流最多 256 KiB，[工作台][science]保留约 1 MiB 尾部，[客户端][client]帧上限 16 MiB。 | 连续打印含 emoji、中文、空行及长行的输出。校验截断提示、UTF-8 边界、手动向上滚动和恢复跟随。连续重启 10 次，记录进程数、内存、临时文件数及输入延迟。若持续增长，分开检查进程回收与缓存留存。 |
| R-050 · P0 · 已有 | [Positron Assistant 上下文][pos-assistant-chat-context]包括解释器、数据和当前图形。OpenIDE [工具解析][agent]与[授权测试][agent-tests]校验对象名、请求字段及用户同意。 | 分别请求读取表、图形、日志和执行 R 代码。核对预览中的项目、范围、代码与实际请求。拒绝授权、授权后切项目、撤回信任及会话忙碌时均不应向另一会话发送请求。 |
| R-051 · P1 · 待实测 | [DataSpell 帮助][jb0]待核实。[JB 插件说明][jb3]、[插件键位表][jb10]和 [JupyterLab 内核管理][jb41]只提供对照线索。 | 在指定 DataSpell 构建中记录 About、系统、键位方案、插件名称与版本、内置或另装、R 路径及内核列表。先打开 .R 试运行选区、变量、表格和调试，再独立用 .ipynb 选 R 内核执行。采集菜单路径、禁用原因、快捷键、截图和帮助链接。缺插件、缺内核、产品不支持分开记录，不互相推断。 |

## 记录与回归

2026-12-12 在 Linux、R 4.5.0 和 Chromium 156.0.8078.79 上，`TestWidgetInteractions` 的 5 个示例各通过 2 条访问路径，共 10 项。测试限制 Chromium 只能读取本次预览的同源本机资源。

- `viewer` 通过测试用 HTTP 服务把 Chromium 的请求交给[内嵌预览的文档和资源处理逻辑][widget-site]。这覆盖了资源解析、加载和网页交互，原生 WebView 的私有协议和键盘焦点仍需真机复测。
- `external` 直接访问[外部预览服务][widget-server]为该组件创建的本机地址。测试主动驱动 Chromium，系统默认浏览器能否被唤起需另测。

Shiny 单独复测。示例在外部 Chromium 中从 40 更新到 42，点击“停止应用”后原 R 会话继续响应，本机端口关闭。该过程使用运行中的 Shiny 服务，未计入上述 10 项。

在仓库根目录使用已配置的桌面开发环境。真实会话测试需在当前环境可访问 R、jsonlite、DT 和相关依赖。未设置 `OPENIDE_TEST_R` 时跳过的用例需单列。网页集成测试需另设 `OPENIDE_TEST_WIDGETS=1`，按[网页验证步骤](openide-widget-checks.md)准备示例包、Node.js、Playwright 和 Chromium。[真实 R 调试测试][debug-real]还需要按 [Ark 说明][ark]构建插件并设置 `OPENIDE_TEST_R_PLUGIN`，单独运行 `TestVisualScienceDebugR`。图形快照与内嵌网页真机复测分开记录。

```sh
./scripts/desktop/desktop-go.sh test -run '^TestConsoleSuggestions' github.com/caovc/openide/integrations
./scripts/desktop/with-ark.sh test -tags 'dev vivahead lithevisual' -count=1 -v \
  -run '^Test(Ark|InterruptScope|SessionRInterrupt)' -timeout 300s ./internal/datasession
./scripts/desktop/with-ark.sh test -tags 'dev vivahead lithevisual' -count=1 -v \
  -run '^TestScience(AutoStart|Ark|ProjectSession|Interrupt|Interactive|Console|Panels|Layout|Objects|Table|Grid|Query|Plot|Viewers|Widget|Debug|Agent|Transcript)' ./internal/workbench
OPENIDE_TEST_WIDGETS=1 ./scripts/desktop/desktop-go.sh test -tags 'dev vivahead lithevisual' -count=1 -v \
  -run '^TestWidgetInteractions$' ./internal/webpreview
./scripts/desktop/desktop-go.sh test -tags 'dev vivahead lithevisual' -run '^$' \
  -bench '^BenchmarkScienceGrid' -benchmem -count=6 ./internal/workbench
```

在 Apple 芯片的 Mac 上可直接运行 `./scripts/ci/openide-macos-arm64/preview.sh` 打包并完成校验。若按 CI 分开执行 `adapter` 和 `desktop`，请先将 `OPENIDE_PREVIEW_LIBRARY` 导出为同一个可写目录的绝对路径，让两步共用安装了 `jsonlite` 的包库。

按编号留存一条复测记录，包含提交、环境、样例变化、执行步骤、实际输出、预期差异、失败日志或截图、通过或阻塞原因。复现数据相关缺陷时同时附上所选页、行列范围和原始 R 结果。性能记录附上相同机器、相同参数的基线，分别报告 UI 绘制和内核耗时。

[base]: https://github.com/caovc/openide/blob/4c4a6201f6fd3472b678b94a93b3081b5455b7fd/README.zh-CN.md
[pos-version]: https://github.com/posit-dev/positron-website/commit/860f1ec520aa7a5d3229ec85d0fb9c8e3695fc03
[pos-assistant-chat-context]: https://github.com/posit-dev/positron-website/blob/860f1ec520aa7a5d3229ec85d0fb9c8e3695fc03/assistant-chat-context.qmd
[pos-code-cells]: https://github.com/posit-dev/positron-website/blob/860f1ec520aa7a5d3229ec85d0fb9c8e3695fc03/code-cells.qmd
[pos-connections-pane]: https://github.com/posit-dev/positron-website/blob/860f1ec520aa7a5d3229ec85d0fb9c8e3695fc03/connections-pane.qmd
[pos-data-explorer-data-grid]: https://github.com/posit-dev/positron-website/blob/860f1ec520aa7a5d3229ec85d0fb9c8e3695fc03/data-explorer-data-grid.qmd
[pos-data-explorer-filter-bar]: https://github.com/posit-dev/positron-website/blob/860f1ec520aa7a5d3229ec85d0fb9c8e3695fc03/data-explorer-filter-bar.qmd
[pos-data-explorer-summary-panel]: https://github.com/posit-dev/positron-website/blob/860f1ec520aa7a5d3229ec85d0fb9c8e3695fc03/data-explorer-summary-panel.qmd
[pos-develop-data-apps]: https://github.com/posit-dev/positron-website/blob/860f1ec520aa7a5d3229ec85d0fb9c8e3695fc03/develop-data-apps.qmd
[pos-guide-r-air]: https://github.com/posit-dev/positron-website/blob/860f1ec520aa7a5d3229ec85d0fb9c8e3695fc03/guide-r-air.qmd
[pos-guide-r-debugging]: https://github.com/posit-dev/positron-website/blob/860f1ec520aa7a5d3229ec85d0fb9c8e3695fc03/guide-r-debugging.qmd
[pos-guide-r-session-hooks]: https://github.com/posit-dev/positron-website/blob/860f1ec520aa7a5d3229ec85d0fb9c8e3695fc03/guide-r-session-hooks.qmd
[pos-guide-r]: https://github.com/posit-dev/positron-website/blob/860f1ec520aa7a5d3229ec85d0fb9c8e3695fc03/guide-r.qmd
[pos-help-pane]: https://github.com/posit-dev/positron-website/blob/860f1ec520aa7a5d3229ec85d0fb9c8e3695fc03/help-pane.qmd
[pos-import-data]: https://github.com/posit-dev/positron-website/blob/860f1ec520aa7a5d3229ec85d0fb9c8e3695fc03/import-data.qmd
[pos-jupyter-notebooks]: https://github.com/posit-dev/positron-website/blob/860f1ec520aa7a5d3229ec85d0fb9c8e3695fc03/jupyter-notebooks.qmd
[pos-keyboard-shortcuts]: https://github.com/posit-dev/positron-website/blob/860f1ec520aa7a5d3229ec85d0fb9c8e3695fc03/keyboard-shortcuts.qmd
[pos-layout]: https://github.com/posit-dev/positron-website/blob/860f1ec520aa7a5d3229ec85d0fb9c8e3695fc03/layout.qmd
[pos-managing-interpreters]: https://github.com/posit-dev/positron-website/blob/860f1ec520aa7a5d3229ec85d0fb9c8e3695fc03/managing-interpreters.qmd
[pos-migrate-rstudio-rproj]: https://github.com/posit-dev/positron-website/blob/860f1ec520aa7a5d3229ec85d0fb9c8e3695fc03/migrate-rstudio-rproj.qmd
[pos-object-explorer]: https://github.com/posit-dev/positron-website/blob/860f1ec520aa7a5d3229ec85d0fb9c8e3695fc03/object-explorer.qmd
[pos-packages-pane]: https://github.com/posit-dev/positron-website/blob/860f1ec520aa7a5d3229ec85d0fb9c8e3695fc03/packages-pane.qmd
[pos-plots-pane]: https://github.com/posit-dev/positron-website/blob/860f1ec520aa7a5d3229ec85d0fb9c8e3695fc03/plots-pane.qmd
[pos-quarto-inline-output]: https://github.com/posit-dev/positron-website/blob/860f1ec520aa7a5d3229ec85d0fb9c8e3695fc03/quarto-inline-output.qmd
[pos-quarto]: https://github.com/posit-dev/positron-website/blob/860f1ec520aa7a5d3229ec85d0fb9c8e3695fc03/quarto.qmd
[pos-variables-pane]: https://github.com/posit-dev/positron-website/blob/860f1ec520aa7a5d3229ec85d0fb9c8e3695fc03/variables-pane.qmd
[rs-version]: https://github.com/rstudio/rstudio/commit/e07bc05196c8faa79aa08c42a42441f1ab4e0138
[rs-code-sections]: https://github.com/rstudio/rstudio/blob/e07bc05196c8faa79aa08c42a42441f1ab4e0138/docs/user/rstudio/ide/guide/code/code-sections.qmd
[rs-console]: https://github.com/rstudio/rstudio/blob/e07bc05196c8faa79aa08c42a42441f1ab4e0138/docs/user/rstudio/ide/guide/code/console.qmd
[rs-data-connections]: https://github.com/rstudio/rstudio/blob/e07bc05196c8faa79aa08c42a42441f1ab4e0138/docs/user/rstudio/ide/guide/data/data-connections.qmd
[rs-data-local]: https://github.com/rstudio/rstudio/blob/e07bc05196c8faa79aa08c42a42441f1ab4e0138/docs/user/rstudio/ide/guide/data/data-local.qmd
[rs-data-viewer]: https://github.com/rstudio/rstudio/blob/e07bc05196c8faa79aa08c42a42441f1ab4e0138/docs/user/rstudio/ide/guide/data/data-viewer.qmd
[rs-debugging]: https://github.com/rstudio/rstudio/blob/e07bc05196c8faa79aa08c42a42441f1ab4e0138/docs/user/rstudio/ide/guide/code/debugging.qmd
[rs-execution]: https://github.com/rstudio/rstudio/blob/e07bc05196c8faa79aa08c42a42441f1ab4e0138/docs/user/rstudio/ide/guide/code/execution.qmd
[rs-jobs]: https://github.com/rstudio/rstudio/blob/e07bc05196c8faa79aa08c42a42441f1ab4e0138/docs/user/rstudio/ide/guide/tools/jobs.qmd
[rs-packages]: https://github.com/rstudio/rstudio/blob/e07bc05196c8faa79aa08c42a42441f1ab4e0138/docs/user/rstudio/ide/guide/environments/r/packages.qmd
[rs-projects]: https://github.com/rstudio/rstudio/blob/e07bc05196c8faa79aa08c42a42441f1ab4e0138/docs/user/rstudio/ide/guide/code/projects.qmd
[rs-renv]: https://github.com/rstudio/rstudio/blob/e07bc05196c8faa79aa08c42a42441f1ab4e0138/docs/user/rstudio/ide/guide/environments/r/renv.qmd
[rs-shortcuts]: https://github.com/rstudio/rstudio/blob/e07bc05196c8faa79aa08c42a42441f1ab4e0138/docs/user/rstudio/ide/reference/shortcuts.qmd
[rs-ui-panes]: https://github.com/rstudio/rstudio/blob/e07bc05196c8faa79aa08c42a42441f1ab4e0138/docs/user/rstudio/ide/guide/ui/ui-panes.qmd
[rs-visual-editor]: https://github.com/rstudio/rstudio/blob/e07bc05196c8faa79aa08c42a42441f1ab4e0138/docs/user/rstudio/ide/guide/documents/visual-editor.qmd
[jb0]: https://www.jetbrains.com/help/dataspell/
[jb1]: https://github.com/JetBrains/intellij-sdk-docs/blob/f14ee662d203df47791dd1e1d3f0d7dd89f2c78f/topics/appendix/tools/intellij_platform_gradle_plugin/tools_intellij_platform_gradle_plugin_types.md#L101
[jb2]: https://github.com/JetBrains/intellij-sdk-docs/blob/f14ee662d203df47791dd1e1d3f0d7dd89f2c78f/topics/reference_guide/custom_language_support/language_server_protocol.md#L27-L36
[jb3]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/README.md
[jb4]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/src/org/jetbrains/r/help/RWebHelpProvider.kt#L11-L19
[jb7]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/docs/editor_support.md
[jb8]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/src/org/jetbrains/r/actions/RunSelection.kt#L41-L65
[jb9]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/src/org/jetbrains/r/actions/REditorActionUtil.kt#L36-L141
[jb10]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/resources/META-INF/rplugin-common.xml#L95-L277
[jb12]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/src/org/jetbrains/r/console/RConsoleEnterHandler.kt#L29-L96
[jb13]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/src/org/jetbrains/r/console/RConsoleViewImpl.kt#L214-L242
[jb15]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/src/org/jetbrains/r/console/RConsoleManagerImpl.kt#L44-L134
[jb17]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/psi/resources/messages/RPluginBundle.properties#L497-L526
[jb20]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/src/org/jetbrains/r/documentation/RDocumentationProvider.kt#L121-L244
[jb21]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/src/org/jetbrains/r/documentation/RDocToolWindowManager.kt#L22-L56
[jb22]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/resources/visualizer/TableViewFilterTooltip.html
[jb23]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/src/org/jetbrains/r/run/visualize/RDataFrameFiltersHandler.kt#L35-L46
[jb24]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/src/org/jetbrains/r/run/visualize/RDataFrameTablePage.kt#L117-L290
[jb25]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/src/org/jetbrains/r/run/visualize/RDataFrameRowSorter.kt#L55-L152
[jb26]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/src/org/jetbrains/r/run/visualize/RDataFrameTablePaginator.kt#L36-L98
[jb27]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/src/org/jetbrains/r/run/visualize/RDataFrameViewerImpl.kt
[jb28]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/src/org/jetbrains/r/run/visualize/RDataFrameTablePage.kt#L377-L424
[jb30]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/src/org/jetbrains/r/run/visualize/RImportCsvDataDialog.kt#L20-L47
[jb31]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/src/org/jetbrains/r/run/visualize/RImportExcelDataDialog.kt#L24-L80
[jb32]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/src/org/jetbrains/r/run/graphics/ui/RGraphicsToolWindow.kt#L179-L271
[jb33]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/src/org/jetbrains/r/run/graphics/ui/RGraphicsExportDialog.kt#L80-L200
[jb34]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/psi/src/com/intellij/r/psi/run/viewer/ui/RViewerPanel.kt#L37-L82
[jb38]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/psi/resources/messages/RPluginBundle.properties#L528-L555
[jb39]: https://github.com/IRkernel/IRkernel/blob/124f2347f15cfadeabc6738868e05e6087f4c456/README.md
[jb40]: https://github.com/jupyterlab/jupyterlab/blob/ba621d8f7928c5fcc43020c4f207208ff4fb7e3d/docs/source/user/notebook.md
[jb41]: https://github.com/jupyterlab/jupyterlab/blob/ba621d8f7928c5fcc43020c4f207208ff4fb7e3d/docs/source/user/documents_kernels.md
[jb42]: https://github.com/jupyterlab/jupyterlab/blob/ba621d8f7928c5fcc43020c4f207208ff4fb7e3d/docs/source/user/running.md
[jb43]: https://github.com/posit-dev/ark/blob/0.1.252/README.md
[jb44]: https://github.com/ramnathv/htmlwidgets/blob/08ad901d46f53e24f66ec9ca59ed06efe94d02eb/README.md
[ark]: ../../integrations/r/language/README.md
[projects]: ../../integrations/projects.go
[session]: ../../integrations/r/session/session.R
[syntax]: ../../desktop/internal/editor/syntax/science_test.go
[suggest]: ../../integrations/console.go
[runtime]: ../../integrations/runtimes.go
[client]: ../../desktop/internal/datasession/client.go
[dap]: ../../integrations/r/language/dap.go
[ark-tests]: ../../integrations/r/language/ark.test.mjs
[layout-tests]: ../../desktop/internal/workbench/science_layout_test.go
[science]: ../../desktop/internal/workbench/science.go
[interrupt]: ../../desktop/internal/workbench/science_interrupt.go
[interrupt-client]: ../../desktop/internal/datasession/interrupt.go
[interrupt-tests]: ../../desktop/internal/workbench/science_interrupt_test.go
[history-pane]: ../../desktop/internal/workbench/science_history.go
[r-shortcuts]: ../../desktop/internal/workbench/science_shortcuts.go
[r-pipe]: ../../desktop/internal/workbench/science_pipe.go
[r-colors]: ../../desktop/internal/workbench/science_highlight.go
[console-tests]: ../../desktop/internal/workbench/science_console_test.go
[console]: ../../desktop/internal/workbench/science_console.go
[panels]: ../../desktop/internal/workbench/science_panels.go
[objects-view]: ../../desktop/internal/workbench/science_objects_view.go
[objects-tests]: ../../desktop/internal/workbench/science_objects_test.go
[objects]: ../../desktop/internal/workbench/science_objects.go
[object-commands]: ../../desktop/internal/workbench/science_objects_commands.go
[tabs]: ../../desktop/internal/workbench/science_table_tab.go
[table-session]: ../../desktop/internal/workbench/science_table_session_test.go
[table-stale]: ../../desktop/internal/workbench/science_table_stale_test.go
[query]: ../../desktop/internal/workbench/science_query.go
[grid-table]: ../../desktop/internal/workbench/science_grid_table.go
[cells]: ../../desktop/internal/workbench/science_grid_cells.go
[cells-tests]: ../../desktop/internal/workbench/science_grid_cells_test.go
[export]: ../../desktop/internal/workbench/science_grid_export.go
[overview]: ../../desktop/internal/workbench/science_grid_overview.go
[profile]: ../../desktop/internal/workbench/science_grid_overview_profile.go
[viewers-ui]: ../../desktop/internal/workbench/science_viewers_view.go
[viewers]: ../../desktop/internal/workbench/science_viewers.go
[plot-export]: ../../desktop/internal/workbench/science_plot_export.go
[plot-tests]: ../../desktop/internal/workbench/science_plot_export_test.go
[widgets]: ../../desktop/internal/workbench/science_viewers_widget.go
[widgets-demo]: openide-widgets-demo.R
[shiny-demo]: openide-shiny-demo.R
[widget-external]: ../../desktop/internal/workbench/science_widget_browser.go
[widget-revoke]: ../../desktop/internal/workbench/science_widget_browser_test.go
[widget-site]: ../../desktop/internal/webpreview/site.go
[widget-server]: ../../desktop/internal/webpreview/widget_browser.go
[widget-integration]: ../../desktop/internal/webpreview/widget_integration_test.go
[widget-driver]: ../../integrations/r/session/widget-browser.cjs
[widget-tests]: ../../desktop/internal/workbench/science_widget_history_test.go
[widget-life]: ../../desktop/internal/workbench/science_viewers_lifecycle_test.go
[viewer-tests]: ../../desktop/internal/workbench/science_viewers_test.go
[catalog]: ../../desktop/internal/workbench/science_panels_catalog.go
[panels-tests]: ../../desktop/internal/workbench/science_panels_test.go
[debug]: ../../desktop/internal/workbench/science_debug.go
[debug-tests]: ../../desktop/internal/workbench/science_debug_test.go
[debug-real]: ../../desktop/internal/workbench/science_debug_visual_test.go
[breakpoints]: ../../desktop/internal/workbench/debug_breakpoints.go
[watch]: ../../desktop/internal/workbench/debug_watch.go
[grid-bench]: ../../desktop/internal/workbench/science_grid_bench_test.go
[agent]: ../../desktop/internal/workbench/science_agent_tools.go
[agent-tests]: ../../desktop/internal/workbench/science_agent_test.go
