# OpenIDE 数据表查看器的交互缺口与验收清单

这份清单把 [R 工作流](openide-r-gap.md) 的 R-016 至 R-024、R-048、R-050 和 [SAS 工作流](openide-sas-gap.md) 的 SAS-003、007 至 011、019、022 拆到具体查数操作。每行可以独立登记缺陷。**优先验证显示的数据来自哪张表、哪个版本、哪几行和哪几列。**

另见 [PyCharm 与 JetBrains 通用表格的 21 项对照](openide-jetbrains-grid-gap.md)及[配套 R 样例](openide-jetbrains-grid-demo.R)。跨列页定位、表内查找、按选区筛选、统计和比较的[回归命令](openide-jetbrains-grid-gap.md#回归入口)可一起运行。75 个 GRID 条目中，48 项已有、13 项部分实现、1 项缺失、13 项待验。

## 复测入口

在仓库根目录的 R 会话中运行以下代码。脚本只构造数据并核对基线。按需运行一条 `View()`，切到另一张表前先完成当前操作。

```r
source("docs/development/openide-grid-demo.R", encoding = "UTF-8")
View(demo_named)
View(wide_dup)
View(demo_complex)
```

[演示数据](openide-grid-demo.R)在纯 R 环境可用。安装 haven 后可额外验证带来源格式和变量标签的 SAS 文件。打开[图标对照表](openide-science-icons.md)可以逐项定位入口。

| 对照步骤 | 本轮看到的结果 | 仍需验证 |
| --- | --- | --- |
| GRID-005、006 | [R 会话用例][table-session]覆盖同尺寸改值、换列和删表。刷新时保留能核对的整组规则，任一规则列失配会清除全部列筛选和排序。 | [执行后自动刷新][auto-live]需先在具名 R 表手动开启。在授权 Windows 工作区重建 SAS 表，核对字段移动、格式变更和刷新失败的提示。 |
| GRID-008、013、020、021 | R 4.5 会话按序号保留行名、同名字段标签和嵌套单元格来源。[列表用例][list-drill-test]验证已加载预览展开一层并返回。 | [源表下钻][drill-live]逐层核对行号、重名字段和删除父表后的失效。另验原生窗口读屏及目录跨页导航。 |
| GRID-015、016 | [真实 R 宽表测试][grid-catalog-test]在两个同名 `score` 字段间往返，核对位置、行名、搜索、筛选、暂停条件和多级排序。 | 复测超过 4096 列的本地查找，以及 Windows SAS 取列字典的权限和行序。 |
| GRID-023 至 027 | 在 4,096 行扫描边界之后仍能命中稀有值。A 或 B 组与 id 在 101 至 120 的交集为 13 行。 | SAS 查询逻辑已有自动化测试，需在有许可的 Windows 工作区核对格式与返回值。 |
| GRID-037 至 042、050 | [状态和导出范围](../../desktop/internal/workbench/science_grid_status_test.go)及[上下文菜单](../../desktop/internal/workbench/science_grid_context_test.go)覆盖暂停、恢复、单项清除、跨列页、按值过滤与排序优先级。 | 复测高分屏窄窗、读屏、系统功能键和 Windows SAS 实例。 |
| GRID-036、042、046、051 | [表内查找][grid-find-test]、[选值草稿][grid-keep-test]和[文本比较][grid-compare-test]使用模拟表页。[真实 R 选区统计][grid-aggregate-test]核对合计、均值和字符缺失。 | 在原生窗口验证快捷键、剪贴板与输入法。另用授权 Windows SAS 会话核对数值和日期格式、空白与缺失。 |
| GRID-054、055 | [菜单测试][menu-test]覆盖 500 像素高的保存入口和 320 像素高的滚动操作。[冻结与选区测试][frozen-selection]核对固定参照行后框选的原始数据与行名。[预览测试][preview-test]对照文件字节、范围和表头。 | 另存对话框、表格软件导入和文件权限仍需在各系统复测。 |
| GRID-058 | [全结果导出用例][alltest]验证 R 的 65 列、120 条原始记录和 80 条匹配记录。Ark 回调在读取第 65 列前用同尺寸数据换表，导出中止。[工作台会话用例][jobtest]覆盖取消后继续导出。 | SAS 在 Windows 实机复测单批范围。检查权限、覆盖冲突和磁盘空间不足。 |
| GRID-064 至 071 | [R 连续滚动用例][scrolltest]以 100 万行、40 列为输入，筛选出末尾 1000 行后降序读取，前后滚动并切换列窗口。 | 这组结果只验证筛后窗口。仍需未筛选长距离滚动、并发写入中的 SAS 表、触控板与真机延迟。 |
| GRID-060 至 063 | [R 列统计用例][analysis-test]在筛选并降序的窗口中核对已加载 3 行、全部匹配 8 行和源表 10 行。按区间或类别起草筛选，按源行号定位离群值和重复记录。 | 另验原生窗口键盘焦点、读屏与高分屏。SAS 仅支持单次完整读取的范围，仍需用真实 COM 返回值对照字符空白。 |

## 如何使用

| 查数任务 | 推荐顺序 | 最后回答的问题 |
| --- | --- | --- |
| 从脚本追查异常记录 | GRID-001 → 008 → 023 → 036 → 048 → 051 | 这条记录的原始标识、完整值和命中条件是什么？ |
| 在宽表找变量并核对字典 | GRID-010 → 011 → 014 → 018 → 019 → 020 | 同名、同标签或跨列页时能否确认取的是正确字段？ |
| 过滤人群并核对样本量 | GRID-022 → 025 → 027 → 032 → 037 → 040 → 061 | 候选值来自哪里？过滤后有多少行？缺失率用哪个分母？ |
| 对比两份数据、复现并交付 | GRID-002 → 005 → 042 → 045 → 054 → 056 → 058 | 两个视图是否独立？交付物实际包含哪些记录？ |
| 排查大表卡顿或过期结果 | GRID-006 → 029 → 064 → 066 → 067 → 069 → 071 | 耗时发生在查询、传输还是绘制？旧请求能否污染新页面？ |

复测可从 [SAS 列查询][sas-values]、[R 列查询][r-tests]、[原生表头][header]、[刷新测试][stale-tests]和[本页统计测试][profile-tests]入手。**已有**指列出的范围有代码入口，**部分**指还缺表内指定的能力，**缺失**指尚未找到对应入口，**待验**指正在开发或依赖真机的操作。右两列是目标与复测条件，含尚未实现的行为。仅看到协议、测试代码、截图或参考产品文档都不能记为通过。

- **P0** 优先保护结果正确性、来源、选择范围、权限与基本可用性。未提供的 P0 入口在开放前须通过对应验证。
- **P1** 改善高频探索、键盘效率和分析复现。**P2** 涉及额外产品决策或可选的高级功能。
- 主键在 macOS 指 ⌘，在 Windows 和 Linux 指 Ctrl。明确写出的 Ctrl 在 macOS 仍指 Control。键位目标需验证应用实际绑定和系统冲突。

### 产品证据与边界

| 依据 | 可核实的交互 |
| --- | --- |
| Positron [Data Grid][pos-data-explorer-data-grid] | 列名和类型、行标签、行列固定、长值提示、菜单键位、多列排序序号、矩形及整行整列复制。复制矩形时带列名。 |
| Positron [Filter Bar][pos-data-explorer-filter-bar] 与 [Summary Panel][pos-data-explorer-summary-panel] | 按类型提供条件、闭区间、显示或隐藏条件、剩余行数与占比、筛选和排序转代码。摘要可搜索、排序、定位列，提供缺失比例、频数或直方图及加载提示。 |
| RStudio [Data Viewer][rs-data-viewer] | 命名对象与表达式的刷新差异、列级 `label` 与表级 `variable.labels`、分块看列、直方图取范围、全表搜索叠加列筛选、列表取值路径。 |
| PyCharm 与 JetBrains 通用表格 | [公开源码及证据边界](openide-jetbrains-grid-gap.md#参照来自哪里)区分 Python 调试视图、pandas 后端检查和通用网格动作。不能据此认定它们在某个发行版中全部可用。 |
| JetBrains R 插件 | [右键按值筛选和导出范围][jb24]、[筛选写法][jb22]、[条件取交集][jb23]、[多键排序][jb25]、[界面分页][jb26]、[按 256 行加载][jb27]和[字段变化后的处理][jb28]。具体 DataSpell 版本和键位另按 R-051 实测。 |
| SAS | [SAS 验收依据](openide-sas-gap.md#对照依据)中的 [EG 8.1 公开项目][eg] 可确认查询和任务对象。表格行为以 [OpenIDE SAS 会话][sas] 和[授权 Windows 验收脚本][com]为准。EG 菜单、快捷键与版本差异仍待实机对照。 |

下文的全列取值、多选后联动、来源失效保护、导出范围和性能测量是 OpenIDE 的验收设计。公共文档没有说明的细节以 OpenIDE 实现和验收目标为准。

### 统一样例与核对数字

- **R 基表**沿用 [R 复测准备](openide-r-gap.md#复测准备) 中的 `demo`、`other`、`nested`。每项开始前恢复原样。默认取 100 行、30 列。界面从 1 计数，协议行列偏移从 0 计数，筛选和排序列号从 1 计数。
- **SAS 基表**沿用 [SAS 验收环境](openide-sas-gap.md#验收环境与数据) 的 `WORK.DEMO`。只在有许可的 Windows SAS 环境验证 COM。模拟工作区只验请求、返回值和 UI。
- **补充数据**均使用副本。宽表用 120 行、65 列，列名 c1 至 c65，第 i 行第 j 列为 1000 × j + i。将其中两列改为同名时另存副本。含特殊值的样例只在相应条目中添加。

| 操作 | 预期结果 |
| --- | --- |
| R 原表，单看“净 额” | 120 行。10 有 60 个，30 有 30 个，缺失 30 个。非缺失均值约 16.67。 |
| R 取 group 等于 A，再限定“净 额”非缺失 | 40 行缩到 30 行，占原表 25%。按“净 额”降序、id 升序，首个 id 为 7。 |
| R 取 group 属于 A、B，再限定 id 从 101 到 120，含端点 | 80 行缩到 13 行。首末 id 为 101、119。结果全部在原表第二页。 |
| SAS 取 Age 等于 14 且 Name 包含 R，按 Sex 升序、Name 降序 | 共 3 行，依次是 Carol、Henry、Alfred。单搜 Alfred 后第 3 列 Age 的值为 14。 |

## 打开、对照与刷新

对应 R-016 至 019、SAS-003、007。参考 [RStudio 命名对象][rs-data-viewer]、[Positron 数据变化][pos-data-explorer-data-grid]和 [JB 插件重映射][jb28]。

**何时提示刷新。** 工作台向当前会话提交 R 或 SAS 代码时，先把所有已打开及最近可重开的命名表标为“数据可能已变更”。即使只读、行列数没变或执行中途报错，也会提示。SAS 查询设计器自身的[只读验证][sas-validation]除外。R 的 `View(head(demo))` 等带预览标识的表达式快照独立保留。若同次提交先 `View(demo)` 再执行其他表达式，返回的命名页也会提示刷新。工作台没有监视其他进程对数据的修改。

**刷新时核对哪些列。** 工作台为已应用的列筛选和各级排序保存[列信息][query]。点击表格的“刷新”时，按原始绝对列号去重并核对，包括当前列页之外的键，最多 8 条筛选和 4 个排序键。重新执行 `View(demo)` 会在原标签中打开新的默认页。要检验条件能否保留，请使用“刷新”。

- [R][session] 在原位置核对全表中唯一的列名、类型、来源格式和嵌套标志。列名区分大小写。带类的向量还比较底层 `typeof`，例如同为 `ts` 的数值列变为字符列。矩阵按列名和矩阵的 `typeof` 核对。
- [SAS][sas] 按完整变量字典核对原位置、唯一名称、类型和格式。名称不区分大小写。日期格式改成普通数值格式也会使校验失败。SAS 不使用 R 的底层存储类型，变量长度和显示标签也不参与匹配。
- 原列信息缺失、空名或重名时，桌面端不会提交旧规则。新表缺列或任一项失配时，后端在查询前移除整组列筛选和排序。两种情况都保留全局搜索和每页大小，回到首行、首列，提示无法确认的原列号及已知列名。不会按新位置猜测对应关系。若同名字段在原位换了业务含义、上述属性都相同，仍需人工确认。

| 编号与现状 | 操作 | 通过条件与边界 |
| --- | --- | --- |
| GRID-001 · P0 · 已有 [变量树][objects-view]、[逻辑库][library] | 先从变量树打开 demo，再运行 `View(demo)`。在 SAS 双击 WORK.DEMO。 | 同一命名表复用标签，表名、行列数与会话一致。SAS 要能区分两个库里的同名表。 |
| GRID-002 · P0 · 已有 [表格标签][tabs] | 打开 demo、other，拖入左右编辑器组。左侧翻页，右侧调列宽，再分别点网格和工具栏。 | 左页与右页的筛选、选区、列宽和焦点互不影响。主键+C 和关闭标签只作用于当前组。 |
| GRID-003 · P0 · 已有 [预览][session]、[标签测试][tabs-test] | 依次打开命名表、`View(head(demo))`、同标题的另一表达式及 nested 子表。让一次表达式失败。 | 每次成功的预览单独打开，同名时按预览编号区分。原页的筛选、排序和选区保留，失败不影响原页。关闭后立即重开应保留原预览，翻页不能串到同标题全局对象或另一个会话。 |
| GRID-004 · P0 · 已有 [标签测试][tabs-test] | 打开 8 张不同的表，尝试第 9 张，再重新访问第 1 张。关闭一张后立即重新打开。 | 上限提示不驱逐已有页。原页可聚焦，刚关闭的页可恢复。关闭会话后不可恢复旧数据。 |
| GRID-005 · P0 · 已有 [待刷新提示][grid-view]、[状态测试][stale-tests] | 分别打开 `View(head(demo))` 和 `View(demo)`。命名表筛选 group=A，按 id 降序，选中两行。执行 `demo$group[1] <- "B"` 并刷新，再执行 `demo <- demo[-118, ]` 并刷新。再开启[执行后自动刷新][auto-refresh]，复测后台标签、执行报错和同次提交中先查看再赋值。 | 命名表保留旧页供对照，清除选区、草稿和概览，暂停翻页、取候选、复制和导出。刷新成功从首行首列开始，保留已核对的筛选与排序。两次应分别为 39 行、首个 id 118 和 38 行、首个 id 115。快照仍保留原始第 1 行。另验重开标签和快照来源标识。 |
| GRID-006 · P0 · 已有 [列校验][query]、[R 会话用例][table-session]、[SAS 模拟用例][sas-tests] | 恢复 demo，全局搜 A，第 3 列限定非缺失，按 id 降序。执行 `demo <- demo[c(1, 3, 2)]` 后刷新。独立复测改名、改类型或底层存储、删列、跨列页重名、只改标签和删表。 | “净 额”能按唯一列名、类型、存储与格式核对时，规则从第 3 列移到第 2 列，仍为 30 行，首个 id 为 115。只改标签也保留规则。重命名该列后若找不到原字段，提示列名并清除包括 id 排序在内的整组规则，保留搜索，结果变为 40 行，首个 id 为 1。源表移除且会话仍可用时，刷新失败应保留过期页供重试。会话断开则关闭旧表。 |
| GRID-007 · P0 · 已有 [回包路由][science]、[标签][tabs] | 翻页中切到另一个标签，随后测试关闭原页、停止解释器、重启后创建同名表。 | 首次响应只更新原标签，关闭后迟到的结果不得重开、抢焦点或进入新会话。核对[自动刷新守卫][auto-tests]，后台页多次执行仅在重新可见且空闲后读取一次。在读表时[中断当前读取][interrupt-live]应保留已显示的页面、R 会话和开关状态。再次提交应能正常执行。 |
| GRID-008 · P0 · 已有 [页模型][protocol]、[行号][grid]、[Ark 跨页回归](../../desktop/internal/workbench/science_grid_row_names_session_test.go) | R 先保留自动行号，再设行名 r001 至 r120。按 id 降序，翻到第 2 页，再仅保留 group A。 | 明确区分结果位置与源行名。降序首行是 id 120，第二页首行是 id 20，显式行名应分别为 r120、r020。隐藏行名后核对结果序号 1、101，恢复显示后原始行名不变。 |
| GRID-009 · P0 · 已有 [R 表转换][session]、[Ark 矩阵回归](../../desktop/internal/workbench/science_grid_matrix_session_test.go) | 查看有行列名、无维名、重复行名的矩阵，再看单行、单列、零行矩阵。测试过滤、排序、复制。 | 有行名按原顺序映射，无行名明确显示自动编号，未命名列保留 V1、V2。重复行名不能合并记录。行号不应挤占第一个排序列。默认复制不附行名。实测按第二列 x 升序、第一列 x ≤ 20 过滤，得到来源行 2、1。启用行名后 TSV 保留两条 repeat，另测 0×2、2×0 和 0×0。 |

## 列字典、类型与复杂值

对应 R-016、017、019、024、SAS-007、008。参考 [RStudio 标签与列表][rs-data-viewer]和 [Positron 摘要与定位][pos-data-explorer-summary-panel]。

**先确定要搜索的范围。** [列概览][overview]查字段名和标签。普通搜索先在当前列窗口进行，点击“搜索全部 … 列”才请求[整表列信息][grid-catalog]，不加载其余列的数据行。输入 `#65` 精确查第 65 列，即使其他标签包含这段文字也不会抢占结果。重名标记按当前检索范围计算。[表内查找][grid-find]查已加载的单元格。工具栏的筛选框提交后才会从会话重新取匹配行。

桌面端整表列清单最多 4096 列，R 另限 4 MiB 列信息。超过列数上限仍可切列页。读取失败可重试，原页不变。跨页定位会重新取目标列起的一个数据窗口，核对列信息、行数和重叠记录的显式行名。命名表已有排序、筛选或暂停条件引用重名、空名或无法确认的列时，概览跳转会被阻止。冻结预览继续按预览标识取数。重复行名和未提供行名的表仍需用唯一业务键核对。

| 编号与现状 | 操作 | 通过条件与边界 |
| --- | --- | --- |
| GRID-010 · P0 · 已有 [R 元数据测试][r-tests] | 同名的两列分别加“研究编号”和“组别”标签。用 factor、ordered、Date、POSIXct 和带 SAS 来源格式的数值列测列偏移与零匹配。 | 先读原列属性再切片。名称、类型、标签、来源格式逐一对应，0 行仍有列头。矩阵级标签不扩散到每列。 |
| GRID-011 · P0 · 待验 [SAS 目录][catalog]、[COM 用例][com] | 对照逻辑库字典，筛选 Alfred，仅请求 `columnOffset=2`、`columnLimit=1`。再测 0 行、属性权限不足。 | 第 3 列为 Age，类型 numeric，标签 Age in years，格式 8.2，长度与 schema 字节数一致。附加字段失败仅重查基本定义，缺列名或类型则不读数据。 |
| GRID-012 · P0 · 已有 [元数据测试][r-tests] | 让一列同时有 `label`、`labels` 和三个来源格式。另测换行、多值、NA、超长中文标签及带自定义类的属性。 | 仅用单个变量标签。格式按 SAS、SPSS、Stata 顺序取首个有效值。标签最多 256 字符，格式最多 128 字符，无效值回退，不能调用属性的自定义字符串方法。 |
| GRID-013 · P1 · 已有 [R 列读取][session] | 仅给数据框设置 `variable.labels`，再为单列设不同 `label`，重排并制造重名。 | 列自身的 label 优先。表级属性须和列数一致，按原始列号补缺，重名也能分开。长度不符时忽略表级标签，不借用相邻列。 |
| GRID-014 · P0 · 部分 [表头][header]、[菜单][export] | 同一表切换列名、列标签、列名和标签。混入空标签、同标签不同列名、超长中英文，拖窄列宽。 | 空标签回退列名。键盘聚焦排序或筛选按钮，可查看原始列序、列名、类型与标签，有格式和存储长度时一并显示。长内容按弹层空间省略，固定列和重复标签仍按源列区分。见[键盘与 Ark 回归](../../desktop/internal/workbench/science_grid_header_focus_test.go)和[窄栏截图测试](../../desktop/internal/workbench/science_grid_header_focus_visual_test.go)。切换不查数据、不改顺序、排序、筛选、导出字段名。横向滚动时[重新排布被裁切的表头](../../desktop/internal/workbench/science_grid_header_layout_test.go)，优先保留字段名，随后是排序方向和顺位。320 点窄栏检查 R 的过滤比例与 SAS 未知来源行数，未知分母显示问号。 |
| GRID-015 · P1 · 已有 [列概览][overview]、[键盘测试][grid-catalog-test] | 打开 `wide_dup`，查全部 65 列，输入 `code`。用方向键选第二项，按 Enter。再查“组别”和 `#31`，清空并测试无结果、中文输入法确认和 Esc。 | 两个重名字段为第 1、31 列，标签分别是研究编号和组别。跨页时第 31 列移到窗口首列，首行应为 31001。当前窗口的字段可打开统计或选中已加载的整列。零行可看属性，不能选出数据。名称与类型顺序按需建立并复用，仍可按绝对列号定位。搜索文本缓存上限 2 MiB，超出后完整查找，关闭概览即释放索引。见[宽表测试](../../desktop/internal/workbench/science_grid_overview_index_test.go)及[重绘实测](openide-grid-measurements.md)。 |
| GRID-016 · P1 · 部分 [列清单][grid-catalog]、[页协议][protocol] | 在 `wide` 以 c1 降序、c3 大于等于 3003 筛选。加载全部列信息，查 `#65` 再回 `#1`。另测换页、失败重试、重建同名表及冻结预览。 | 两次定位后均匹配 118 行，首条应依次读到 65120 和 1120。保留已应用查询及视口起点，刷新后重新载入列信息。按名称重排后顺序为 2、4、1、3，按类型重排后顺序为 2、3、4、1，第 3 列保持选中。 |
| GRID-017 · P0 · 部分 [值转换][session]、[详情][detail]、[SAS 空白测试][sas-tests] | 并排核对 R 缺失、字符串 NA、空串、空格、NaN、正负无穷、TRUE 和 FALSE。SAS 单测字符空白和数值缺失。[跨视图测试](../../desktop/internal/workbench/science_grid_missing_test.go)核对 SAS 缺少长度元数据时的空串和普通空格、R 数值 NaN 和文字“NaN”。标签页、右键筛选、质量和统计均保留各自的缺失语义。 | 在“更多”中开启[显示空白字符](../../desktop/internal/workbench/science_grid_whitespace_test.go)，核对单元格和记录详情中的空格、制表、换行、空串、字面缺失符号及不可见 Unicode。搜索、复制、保存仍用原值。Linux 已测真实 R 和模拟 SAS 的窄栏、行名及筛选状态，待实测 SAS COM。分别记录原值、显示、缺失筛选、统计及复制结果。R 数值 NaN 计入缺失，字符或因子中的文字 NaN 保留。原生 SAS 字符空串和纯空格转成缺失。按 GRID-061 对照分母，再检验复制时能否区分空串与缺失。 |
| GRID-018 · P0 · 部分 [数据类型][session]、[SAS 查询][sas] | 对照数字 2、10、文本 02、10，显式设置次序的因子、跨午夜的 UTC 时间及 SAS 日期列。排序、比较、复制。 | 数值按数值排序。用鼠标或键盘聚焦表头，核对[排序提示](../../desktop/internal/workbench/science_grid_order_test.go)。R 因子按水平顺序排序，按标签筛选。字符按 UTF-8 字节排序。时间戳提示区分实际时刻和显示时间。SAS 日期保留 numeric 与格式，按未格式化的值排序。只读快照不提示排序。缺少类型化比较时提示实际比较方式。 |
| GRID-019 · P1 · 已有 [haven 用例][r-tests]、[值标签][value-book]、[桌面测试][value-book-test] | 给数值 1 设值标签 Yes，变量标签设为“同意”。另用 `haven::labelled_spss(c(1,2,3,NA), c(Done=2), na_values=1)`。在列概览中搜索代码或标签，再从列头切换“同时显示代码和值标签”。 | 记录详情可区分第 1 行用户缺失码 1 和第 4 行普通缺失。两行均匹配缺失条件，候选仍是 2 和 3。标签按 R 存储值匹配，复制、筛选与导出沿用原值。实测相邻双精度数、字符空码、带标记的 NA 和闭区间。 |
| GRID-020 · P0 · 已有 [复杂单元格][session]、[详情][detail] | 构造列表列，单元格依次为 NULL、空向量、多元素向量、子表和嵌套列表。再加一个矩阵列，检查第 1 行和末行。 | 列表用结构摘要，矩阵列按行拼接。在主表、切片与转置预览中，[复制摘要](../../desktop/internal/workbench/science_grid_preview_nested_test.go)只取会话返回的文字，窄窗可分行核对原行列位置和页码。行数据不完整时，[未返回的单元格](../../desktop/internal/workbench/science_grid_availability_test.go)与实际缺失值分开标识，并禁用不完整值的复制操作。另验[结构预览][detail]与普通复制独立。应标清摘要、形状和源位置，不能把摘要称为完整原值。含逗号、空值、嵌套矩阵时不串行、不展开成额外观测。 |
| GRID-021 · P1 · 已有 [对象路径][objects]、[本地预览][list-drill]、[源表下钻][drill]、[导航测试][drill-test] | 用下方样例把 `id` 筛到 2 及以下再升序。首行对应源行 2。在 `visits` 的右键菜单或记录详情点“打开源单元格…”。 | 重名的 `visit` 按位置分别打开 120 行和 3 行的子表。进入第一个子表第 51 行的矩阵，值为 51、52。逐层返回时重新核对父表，回到上次浏览的子表页。关闭后保留筛选、排序、选区和滚动位置。 |

**值标签的范围。** 当前列窗口中的 `haven_labelled` 和 `haven_labelled_spss` 可读取代码、值标签和用户缺失规则。[连续滚动测试][value-book-session]核对降序、跨列、补行和淘汰后的位置。每列最多读取前 256 个标签，每段代码或标签最多 512 个 UTF-8 字节。整页附加数据上限为 512 KiB，超限或无效的条目标为不完整，不用截短的代码猜测标签。若整条消息仍超出 16 MiB，会先省略字典，保留原单元格。

### 复测列表列下钻

```r
patients <- data.frame(group = "A", id = c(3, 1, 2))
visit <- data.frame(day = 1:120)
visit$observations <- I(lapply(visit$day, function(n) matrix(c(n, n + 1), nrow = 1)))
patients$visits <- I(list(list(), list(visit = visit, visit = data.frame(day = 3:1)), list()))
View(patients)
```

- **下钻已加载的列表**展开当前页已有的单层文本，不访问会话。
- **打开源单元格**从全局环境中具名的普通 R 数据框读取原始列表项。按源行、绝对列号和字段位置逐层读取，支持列表、数据框及普通矩阵。匿名预览、活动绑定、未求值的延迟绑定及自定义取值方法不参与下钻。字段名始终作为文本显示。
- [会话协议][session]最多保留 8 个父表的身份。执行可能改动工作区的命令、替换或删除父表、重启内核、身份过期后需要刷新。子页失败时仍可返回上一级重新核验，已有的 `View()` 预览保持原样。
- 最深 8 层。桌面每页最多 50 行，常规窗口最多 4 列，窄窗 2 列。服务端单次最多 100 行、16 列。子表原始单元格文本合计上限为 1 MiB。普通因子和有序因子按水平显示，自定义类列可能无法读取。

## 全列取值与组合条件

对应 R-020、021、SAS-008。参考 [Positron 类型条件][pos-data-explorer-filter-bar]、[RStudio 搜索和筛选][rs-data-viewer]和 [JB 插件交集规则][jb23]。新[桌面协议][protocol]有 `columnValues`、`valueColumn`、`valueSearch`、`moreValues`、`upper`、`values`。以下区分**全列查找**、**当前显示的候选**、**已勾选的值**和**已应用的条件**，需要在 R 与 SAS 分别验收。

| 编号与现状 | 操作 | 通过条件与边界 |
| --- | --- | --- |
| GRID-022 · P0 · 已有 [条件编辑][query-view] | 依次从文本、数值、日期、逻辑和类别列的表头添加条件。换字段，再从菜单重开。 | 预选实际列。文本可按包含、开头和结尾筛选，数值有上下界，逻辑有真假与缺失。切换操作符不应提交隐藏的旧上界或旧值集。 |
| GRID-023 · P0 · 已有 [候选协议][protocol] | 留在 demo 第一页，打开 id 的取值清单，搜索 119 并确认。再从宽表第二个列页搜索 c31 的 31119。 | 两次都应命中原表第 119 行。取值不附加可见页偏移。第二次请求使用绝对列 31。只查候选时不改变主表。 |
| GRID-024 · P0 · 部分 [Ark 实测](../../desktop/internal/workbench/science_query_values_boundary_test.go)、[索引基准](../../desktop/internal/workbench/science_query_values_perf_test.go)、[SAS 端][sas] | 对含 99、100、101 个不同值的列分别打开清单。再对高基数列搜末尾特有值。 | 每次最多显示 100 个不同值，超限或省略时提示缩小搜索。不能把 100 当作全列基数。按集合比对，允许两端返回不同顺序。Ark 跨页及横向窗口实测返回 99、100、100 项，仅第三列提示溢出。超过 512 个 UTF-16 单元的值省略并提示，保留原有选择顺序。SAS COM 待实测。 |
| GRID-025 · P0 · 部分 [请求条件][query]、[Ark 工作台实测](../../desktop/internal/workbench/science_query_values_session_test.go) | 应用 group=A 和 id 在 1 至 2 之间。重新编辑 group，先在另一条件草稿里把上界改成 3，暂不应用。 | 已显示数据只有 id 1。取 group 候选时去掉本列条件，保留其他已应用条件，得到 A、B。应用上界 3 后才出现 C。全局搜索也要参与。 |
| GRID-026 · P0 · 已有 [候选清单][value-picker]、[草稿测试][value-picker-test] | 在“属于”的取值清单勾 A，再搜 B 并勾选。切到“仅看已选”，取消 A。清空搜索框并按 Enter，再点“使用所选值”，最后取消外层条件对话框。 | 计数依次为 1、2、1，恢复候选后只勾 B。“清除”按钮会清掉所有勾选。内层确认仅改草稿，取消外层后保留原页码、列窗口、搜索、排序及筛选，不应发出表格请求。 |
| GRID-027 · P0 · 部分 [Ark 工作台](../../desktop/internal/workbench/science_grid_filter_parity_test.go)、[SAS 查询](../../integrations/sas/tests/Program.cs) | 先选择 group 属于 A、B，再叠加 id 闭区间 101 至 120。依次移除区间、改为不属于、清空。 | 结果总数依次为 80、13、80、40、120。组内任一值即可，跨条件取交集。“不属于”不应额外纳入缺失。Ark 逐次应用同一标签页的条件，逐行比对来源序号和 id。SAS 验证计数和取数查询的组合条件，真实 COM 待测。 |
| GRID-028 · P0 · 部分 [边界输入][query-test]、[窄面板交互](../../desktop/internal/workbench/science_query_values_compact_test.go) | 在 120 个不同 id 上“全选可见值”，再搜索未勾选的值。尝试超出 100 个，取消 1 个再加，最后取消全部。 | 全选只追加当前清单中的值，原有选择去重保留。满额有提示，已选仍可取消。0 个值不能生成空集合条件。320 点下保留确认与勾选操作，搜索、全选和清空改为带文字提示的图标。Linux 已测真实 R 和模拟 SAS，Windows COM 待验。 |
| GRID-029 · P0 · 部分 [回包路由][science]、[异步响应与重试](../../desktop/internal/workbench/science_query_values_flow_test.go) | 慢查询期间关取值框再打开同一列，改关键词、切表或换表达式预览。模拟失败再重试。 | 旧响应须同时核对标签、会话、预览、列和请求令牌。离开后不能串入新清单，失败、空结果和仍在加载有不同反馈，重绘不重复查询。 |
| GRID-030 · P0 · 部分 [共用数据与期望](../../integrations/testdata/grid-filter-cases.json)、[序列化测试][protocol-test] | 在 R 列放空串、空格、缺失、文字 NA、逗号、单双引号和中文。SAS 另放 O'Brien、百分号、下划线、宏触发符。 | 空串单独可识别，真正缺失用缺失条件。逗号不能拆值，字符按字面量传输，SAS 空白遵循其缺失规则。R 另测空串、单个空格、缺失和字面 NA，分别命中 1、2、3、4。SAS 的查询测试保留标点，COM 待测。过长值提示省略，不能截断后当原值匹配。 |
| GRID-031 · P0 · 部分 [比较实现][session]、[分箱草稿][analysis-test]、[SQL 生成][sas] | 对 2、10、100 与负数测闭区间、相同上下界、科学计数、缺少上界、上下倒置、无穷和非法数字。再从评分 1 至 7 与 100 的直方图选首箱和末箱。 | 手填 2 至 10 只命中 2、10。相同上下界等同等值。首箱生成 ≥ 1 且 < 20.8，末箱生成闭区间 80.2 至 100。[R 区间回归](../../integrations/r/session/session.test.mjs)覆盖科学计数、单值、负值、漏填和非有限数。数值或时长区间倒置时，R 端返回出错列号与原因。即使区间作用在页外列、前置条件已筛空或用于空表的候选值搜索，也会拒绝。复制数值筛选表达式共用这一校验，并保留原始十进制文本。SAS 模拟工作区生成 `'Amount'n >= 2 and 'Amount'n <= 10`。输入 15 至 14 时返回含 Amount 与 reversed 或“颠倒”的错误，CountQueries 和 DataQueries 都为 0。字符列不在本地判断颠倒。真实行数待 Windows 复测。 |
| GRID-032 · P0 · 部分 [SAS 日期][temporal]、[R 时间][session] | 取闰日 2024-02-29、非法日 2023-02-29、午夜和当天最后一秒。用 R Date、POSIXct 与 SAS DATE、TIME、DATETIME 分开测。 | 表头和筛选器显示 R 时间戳的时区。无法确定具体时区时标为会话时区。Linux [Ark 实测](../../desktop/internal/workbench/science_grid_time_zone_test.go) Asia/Shanghai 闰日 00:00:00 到 23:59:59 含首尾两行，排除次日和缺失。原列改为 UTC 后刷新撤销旧条件、恢复 4 行并提示列名。[R 取值清单](../../desktop/internal/workbench/science_grid_order_test.go)显示完整时间和时区。纽约回拨日两次 01:30:00 含不同小数秒，候选合并成一项，选中后两行都返回并按实际时刻排序，排除后两行都移除。取消选择保留原条件。Windows SAS 仍需真机复测。上下界包含端点，非法日期就地纠错。跨时区复测不能偏一天。按候选值筛选后应找回产生该值的记录。假工作区没有真实 SAS 行数。闰日 2024-02-29 写成 'Day'n >= 23435 and 'Day'n <= 23435，Clock 从 00:00:00 到 23:59:59 写成 'Clock'n >= 0 and 'Clock'n <= 86399。24:00:00 仍非法：le 24:00:00 与从 00:00:00 到 24:00:00 都失败，错误写明 Clock，不改写成颠倒区间，不记为 86400 或次日午夜，且不发出查询。非法日 2023-02-29 在查询前失败并写明 Day。 |
| GRID-033 · P0 · 部分 [R 文本][session]、[SAS COM 测试](../../integrations/sas/tests/com.mjs) | 用 Alpha、alphabet、xAlpha、a.b、a*b 和缺失测开头、结尾、不包含、精确等值。 | 忽略大小写的开头 Alpha 命中前两项，结尾命中第 1、3 项。包含点号只命中 a.b。否定条件不带回缺失。Ark 精确等值 Alpha 命中 1，alpha 命中 0 行。Windows 的 COM 测试复用同一组 18 个请求和预期 id，待实测。 |
| GRID-034 · P0 · 已有 [条件限制][query]、[测试][query-test] | 同列添加上下界，再增加条件至 8 条。试第 9 条、粘贴控制字符、512 与 513 个 UTF-16 码元。 | 保留同列多个条件，超额禁用添加。文本上限包括代理对。无效输入不得覆盖已接受页，修正后可再次应用。 |
| GRID-035 · P1 · 部分 [查询结构][query]、[R 会话][session]、[R 分组][r-tests] | 需要“group=A 或净额缺失”时尝试建组，再给整个组加 id 不大于 12 的条件。 | R 分组显示括号。先得 60 行，再给整组加上 id 不大于 12 后得 6 行。去掉括号后行数变为 42。移除组或切换与、或前现已显示公式预览，确认后才改草稿。生成的查询 SQL 与数据网格路径 integrations/sas/Session.cs 现已同样为 group、or、groupOr 加括号。 |

## 搜索、筛选反馈、排序与复现

对应 R-019 至 021、SAS-008 至 010。对照 [Positron 筛选栏][pos-data-explorer-filter-bar]和 [JB 插件按值操作][jb24]。表格筛选应保持只读，SAS 查询设计器创建结果表需要独立确认。

| 编号与现状 | 操作 | 通过条件与边界 |
| --- | --- | --- |
| GRID-036 · P0 · 已有 [全局筛选][grid-view]、[表内查找][grid-find] | 在 `wide` 首屏分别用主键+F 和工具栏筛选框搜索 65119，再清空。对 demo 设 group=A，再用筛选框搜 119。 | 表内查找只查已加载行列，不加载页外数据，不改变行数。宽表全局筛选应命中第 119 行、第 65 列。demo 返回 0 行，清掉搜索后仍有 group=A 的 40 行。输入筛选草稿不改变结果。 |
| GRID-037 · P0 · 已有 [筛选标志][query]、[分页栏][grid-view] | 应用 group=A 和净额非缺失，缩窄窗口，翻到含其他列的列页，再收起筛选控件。 | 已提交的条件数、暂停数、匹配行数和比例显示在工具栏下。R 返回源行数，示例应为 30 / 120（25%）。SAS 筛选后源行数未知，不用本页长度推算。未提交草稿不影响摘要。窄分栏保留筛选和暂停数量，查找计数和错误支持读屏播报。见[紧凑布局与辅助功能测试](../../desktop/internal/workbench/science_grid_status_compact_test.go)及[两套缩放截图](../../desktop/internal/workbench/science_grid_status_compact_visual_test.go)。 |
| GRID-038 · P1 · 已有 [条件窗][query-view] | 按顺序编辑、暂停、恢复、删除一条条件，再清空所有条件，单独清空排序。 | 列条件可暂停并原位恢复。暂停值只存于当前视图，刷新仍校验列身份。删除净额条件应回到 40 行。取消编辑恢复原状态。可独立清除列筛选、全局搜索和排序。 |
| GRID-039 · P0 · 已有 [空结果][grid-view] | 先查看 0 行表，再对非空表制造 0 匹配、非法条件和服务不可用。 | 无匹配时保留表头并提供清除筛选入口，0 行源表和源总数未知有各自提示。非法条件保留上次成功页，刷新失败标记为过期，会话失效时关闭相关表。 |
| GRID-040 · P0 · 已有 [多键查询][query]、[SAS 用例][com] | 执行两份基准排序，交换两键顺序。另测第 4 键、重复键和缺失值。 | R 首行 id 7，SAS 顺序为 Carol、Henry、Alfred。排序在全部匹配记录上进行，升降序缺失均置后。跨页核对时追加唯一键以消除同值歧义。 |
| GRID-041 · P1 · 已有 [表头排序][grid] | 点击同一表头三次，再在对话框追加次排序，翻到看不到主键的列页，尝试单独取消次键。 | 单击表头在升序、降序、清除间轮转并重置次键。右键可将当前列提升为首键并保留其余顺序，或移除单键。排序摘要按优先级显示全表列序号、名称和方向，含当前列页之外的键。 |
| GRID-042 · P1 · 已有 [单值菜单][grid-context]、[多值条件][grid-keep] | 在 demo 的 group 列框选 A、B、C、A，核对去重项数。缩成 A、B 后，右键选“仅保留匹配行”，再分别取消、应用、移除新增条件、重新选 A 和 B 排除。 | 草稿保留原有条件，确认后按全表列号执行。无其他条件时依次为 120、80、120、40 行。单格仍可按值筛选，文字 NA 保持字面量。含缺失、跨列、长文本和嵌套列按下文验证。 |
| GRID-043 · P1 · 部分 [分布与筛选][profile-view]、[交互用例][analysis-test] | 在 R 的“全部匹配”或“源表”分布选一箱，查看带精确端点的筛选草稿。再对“净 额”用数值条件输入 10 至 30，手动把下界改为 30。 | 选箱与现有条件取交集，末箱含上界，常数生成等值条件，取消不改表。R 和 SAS 数值直方图可拖动两端或用 Tab、方向键、Home 和 End 选择连续分箱，按当前统计范围显示命中数及有效值占比，移动时不查询。已加载窗口和 SAS 按返回文本统计，可在选择连续分箱或完整类别后[选中当前列的匹配单元格](../../desktop/internal/workbench/science_grid_profile_selection_test.go)。确认前不更改选区，确认后保留原有排序与筛选，不发起新读取。R 的“全部匹配”和“源表”可用精确端点生成筛选草稿，确认后才和原条件取交集。源表预览的计数不代表交集行数。[真实 R 测试](../../desktop/internal/workbench/science_grid_profile_range_test.go)中 120 行有 90 个有效值，区间 `[10,30]` 与 `[22,30]` 分别命中 90 和 30 行，降序首行 id 分别为 120 和 119。 |
| GRID-044 · P2 · 部分 [JB 写法][jb22]、[匹配实现](../../desktop/internal/workbench/science_grid_find_match.go) | 用 Ctrl+F 或 ⌘F 测试 `*`、`?`、`_` 等字面文本，单独打开区分大小写、整格匹配和正则模式。也可[只查打开时的列](../../desktop/internal/workbench/science_grid_find_column_test.go)，在命中之间移动不会切换搜索列。用 `E[ae]st` 命中四格，再追加 `[` 查看第 8 个字符附近的错误。 | 默认按字面值查找。正则采用 RE2 语法，最多 512 个字符，每轮查找限时 2 秒。Esc 可取消，逐格检查取消状态，在长值内部也可中止，[不显示半轮结果](../../desktop/internal/workbench/science_grid_find_match_test.go)。[原值与缺失值查找](../../desktop/internal/workbench/science_grid_find_raw_test.go)只匹配已加载的原始文本，不执行 R 或 SAS 代码。跳过没有返回文本的缺失格。搜 `⟨NA⟩` 只命中字面文本，搜 `NaN` 可命中 R 数值 NaN 和同名字符串。R 的 `is.na` 与 SAS 的缺失筛选另按列类型判断。空格标记 `·` 只用于显示，空串与空格仍按原文查找。全表筛选仍用[现有条件][query]。小于 360 的分栏用漏斗展开筛选框，与放大镜的本页查找分开。缩放分栏保留筛选草稿，回车才提交，见[窄栏回归](../../desktop/internal/workbench/science_grid_filter_view_test.go)。 |
| GRID-045 · P1 · 部分 [复制 R 表达式][query-code]、[界面测试][query-code-test]、[会话测试][r-tests] | 在 R 命名表应用基准筛选与多键排序，点条件摘要栏的“预览 R 表达式”，检查已应用的搜索、筛选和排序。点击“复制完整表达式”或直接复制，在相同数据的新会话运行。再试中文、重名列、单引号、嵌套对象和匿名 `View()`。 | 复制时不执行生成代码。重放基准得到 30 行，首行 id 为 7，净额 30。只包含已应用的搜索、筛选与排序，不带页偏移、暂停条件或草稿。重名列用位置，附加包内的数据按包环境查找。以 6,508 列的表和矩阵重放跨列搜索，先应用列条件，再逐列检查尚未命中的行，避免嵌套数千个或运算。普通 Date、POSIXct、POSIXlt 及 haven 导入 SAS TIME 对应的 hms 秒值支持复制搜索、区间、多选和排序。时长分别比较整秒和显示的 9 位小数。以负时长、超过 24 小时和相邻 1 纳秒的区间核对手输、按值勾选及复制结果。核对 340 点窄面板在值清单中能看清时长末位，改选只更新草稿。用纽约回拨日、春季跳时、闰日、缺失和混合键[在另一时区重放](../../integrations/r/session/session.test.mjs)，核对结果的原行号与顺序。重放时区分 POSIXlt 的缺失值和 POSIXct 的 NaN。无法解析时区或不支持某种筛选、排序、搜索时提示原表列号与原因。未绑定的视图提示无法复制。[只读预览](../../desktop/internal/workbench/science_grid_query_preview_test.go)不影响表格、历史或控制台。短表达式显示语法高亮，长表达式按 UTF-8 边界分段，复制仍涵盖全部匹配行。[SAS 查询设计器][designer]尚未自动接入当前条件。 |

**选值后先看条件草稿。** 同列选中至少两格，按返回文本去重，最多 100 种非缺失值。R 用该文本匹配，SAS 按变量类型生成条件。不能用这一路径区分返回文本相同的不同原值。旧会话缺少组合查询能力、跨列选择、嵌套值、非法控制字符、单值超过 512 个 UTF-16 码元或已有 8 条条件时，不能直接新增多值条件。全缺失选区提供缺失和非缺失判断。普通值和缺失并存时，[保留命令](../../desktop/internal/workbench/science_grid_keep_test.go)将“属于所选值”和“缺失”用 OR 放在同一组，再与原有条件取交集。新增两条条件会超过 8 条，或无法保留原有分组时，保留命令不可用。“排除匹配项及缺失值”始终排除缺失，再排除选中的值。

## 键鼠、定位与选择

对应 R-021 至 023、SAS-008。参考 [Positron 行列菜单、固定与选择][pos-data-explorer-data-grid]和 [JB 插件表格操作][jb24]。

| 编号与现状 | 操作 | 通过条件与边界 |
| --- | --- | --- |
| GRID-046 · P0 · 已有 [单元格输入][cells]、[驱动测试][cells-tests] | 单击第 2 行第 2 列，拖到第 3 行第 3 列。反向拖选，再从原点用 Shift+方向键扩展和收缩。 | 三种方式的 2 × 2 选区一致。反向选择不颠倒数据，状态栏同步行列数。普通方向键恢复单格焦点。单格和矩形分别用主键加上下方向键移出、移回焦点，再用主键+C 复制。选区未变时不得扩大为整行。在连续模式还要把未选中的焦点滚出缓存，核对保留的矩形。 |
| GRID-047 · P0 · 已有 [选区测试][cells-tests] | 在网格按主键+A，再在搜索输入框按同一组合。到第二页重复，最后在列概览中选择一列。 | 网格只选本页已加载单元格，demo 首次 100 × 3，末页 20 × 3。输入框只选文本。列选择限定本页，空结果不可选。取单行三列表，单击第二格后按 ↓，应仍只复制第二格。多行表在第三列按两次 Shift+End，仍只复制第三列。选择整列后按 Shift+↓，每次应从顶部缩小一行。按主键+A 才扩到所有已加载的列。 |
| GRID-048 · P0 · 已有 [复制逻辑][grid-view]、[选区编码][export] | 复制第 2 至 3 行的 group 和净额，再用主键+Shift+C 复制当前单元格，菜单复制整行。 | 默认矩形为无列名 TSV，内容为 `B\t\nC\t30`。单格只取当前值，整行含本列页的 id。缺失单格的显示标记与多格中的空字段要分别核对。 |
| GRID-049 · P1 · 已有 [整列选择](../../desktop/internal/workbench/science_grid_column_selection.go)、[驱动用例](../../desktop/internal/workbench/science_grid_column_selection_test.go) | 先固定第 34、32 列，隐藏第 33 列。按住主键依次点第 34、31 列的表头，再按住 Shift 点第 35 列，最后按住主键点第 32 列取消该列。 | 普通单击对全部匹配行排序，页外固定列的标题跳回原列页。主键为 macOS 的 ⌘，其他平台为 Ctrl。主键单击增减整列，Shift 单击从锚点连续选列，主键加 Shift 可追加一段。框选与复制均按可见顺序，示例依次为 34、31，随后为 34、32、31、35，最后为 34、31、35。可用表头菜单增减。只选操作时已加载的行，包含固定行，后续预取不扩大选区。翻页重置选区，连续滚动逐出所选行时提示清除。 |
| GRID-050 · P1 · 已有 [表格工具栏][grid-view] | 分别鼠标右击和在单元格按 Shift+F10、Ctrl+Shift+F10、Alt+Shift+F10，macOS 第三个用 Option。 | 分别打开单元格、列、行菜单。空白处不沿用上次命中。方向键移动，Enter 确认，Esc 只关闭当前层并返回来源。macOS 的功能键映射和系统冲突仍需手测。 |
| GRID-051 · P0 · 已有 [详情][detail]、[分片测试][values-tests] | 双击或 Enter 打开含 emoji、制表符、真实换行和超过 16 KiB 中文的字段，前后翻段，再复制整值。 | 网格可缩略，详情分段无乱码、重叠和漏字。普通文本复制与源值一致。切换到短字段回到起始段，窄窗可返回数据。加载完整列清单后可从[记录视图](../../desktop/internal/workbench/science_grid_record_read_view.go)选择页外字段，用 Enter 或读取按钮取回并复制原值。行身份、字段元数据或会话不一致时不展示结果。 |
| GRID-052 · P1 · 已有 [列宽与滚动][grid-table]、[多列固定](../../desktop/internal/workbench/science_grid_pins_test.go) | 调整列宽、恢复自适应、切换行密度。在当前列页依次固定两个同名字段和一条参照行。拖选相邻固定列，再缩窄、横滚、切换列页并返回。 | 固定列按点击顺序排在索引后，可逐个或全部取消。窄窗优先留出滚动区，末尾固定列暂随滚动，加宽后恢复。换列页重测列宽，R 与 SAS 支持在本次读取中[带回页外固定列](../../desktop/internal/workbench/science_grid_projection_test.go)，按绝对列号和字段信息复核。旧桥、字段不支持或超过预算时仍显示当前列页，提示未带回的列号。框选按显示顺序复制与导出，整行保留当前列页原顺序，不重复附加页外固定列。常量列隐藏原锚点后，Shift 横选保留原选区，重新点选可见列即可继续。行翻页保留列宽。搜索、筛选或排序改变、刷新表格、源行号不符或参照行被逐出时解除[行固定](../../desktop/internal/workbench/science_grid_frozen_selection_test.go)。 |
| GRID-053 · P1 · 部分 [布局][grid-view]、[列概览][overview]、[分屏测试](../../desktop/internal/workbench/science_grid_split_groups_test.go) | 左右分屏，宽度依次经过 580、500、480、300，验证浅色英文、深色中文、1× 与 2× 缩放、键盘和中文输入法。 | 紧凑布局下页码和选区仍可读，工具栏不遮盖首行，菜单不出屏。缩放后冻结列、表头、拖拽命中区对齐。焦点、缺失和排序不能只靠颜色区分。Linux Viva 离屏工作台在 900 与 1440 像素宽下左右分屏，上海第 5 行与北京第 3 行可独立定位。已检查 1× 英文浅色、2× 中文深色、160 至 260 像素窄窗菜单和输入法预编辑。预编辑期间不查找、不提交，取消时恢复。手动滚动或调整分屏宽度仍可定位命中的行。160 与 191 像素下有 8 个生效条件、1 个暂停条件、4 级排序时，折叠栏仍可辨认数量。真实 Ark 已核对筛选和选中行。系统输入法、原生窗口缩放及 SAS COM 仍需实机复验。 |

### 不改行数的查找与比较

- **查找。** 选中一个矩形后点放大镜，或在网格聚焦时按主键+F。对 [`jb` 样例](openide-jetbrains-grid-demo.R)查“上海”，两处命中分别位于第 5、6 行。按 Enter 或 ↓ 前进，Shift+Enter 或 ↑ 后退，Esc 恢复原选区及视口。按单元格计数，忽略大小写，使用字面子串。[命中标记][paint]区分当前格和其他命中。行名、列名、缺失占位符不参与。查找期间暂停连续预取，换页后旧命中失效。
- **比较。** 选 `jb$note` 最后两格，打开“复制、显示和导出选项”中的[比较单元格文本][grid-compare]，第 2 行应分别突出 b 和 c。仅两格或三格可用。会话返回的完整文本决定是否相同，缺失和空串分别处理。显示受每格 16 KiB、512 行及长行缩略限制。超出片段的差异可通过复制普通格的完整文本核实，嵌套值仅供对照摘要。

## 复制、导出与保护原文件

对应 R-022、023、SAS-019。参考 [JB 插件的导出范围][jb24]。分别核实“选区”“所选行”“本页”“全部筛选结果”。SAS 任务导出一张表和桌面导出当前选择是两条路径。

| 编号与现状 | 操作 | 通过条件与边界 |
| --- | --- | --- |
| GRID-054 · P0 · 已有 [文件导出][export]、[预览][preview] | 在 demo 中间正反向框选 2 × 2 区域，分别复制、保存 CSV 和 TSV。固定一条参照行后重复，再到宽表第 2 个列页核对。 | “保存 CSV”和“保存 TSV”仅写选区。在单元格菜单或导出选项中可[连同列名复制选区](../../desktop/internal/workbench/science_grid_copy_names_test.go)，框选按可见列顺序，点行号选整行按原始列序并包含隐藏列。生成的 TSV 对可能被解释为公式的文本加前导单引号。普通复制仍只含原值。即使参照行脱离滚动区域，选中格和行名仍一一对应。选区说明和另存标题按结果集绝对行列号标注，选行不连续时只标出行数。 |
| GRID-055 · P0 · 已有 [菜单测试][menu-test]、[空行测试][export-test] | 点“复制、显示和导出选项”，切换行名显示和列标题，再进“导出选项”切换“复制或导出时包含行名”和“不含列名”。核对排序后的两行、单列空串和缺失、中文、引号、制表符与换行。 | 默认不附带行名。勾选后多一个原始行名字段。显示标签不改快捷保存的列名。[预览][preview-test]按实际写出的表头检查重名，含自动行名字段和公式保护前缀。选择“不含列名”后不检查重名，恢复时按需读取跨页列名。[工作台和真实 Ark 测试](../../desktop/internal/workbench/science_grid_export_options_test.go)分别经保存对话框写出 8 份文件，验证逆序、行名、列标签、中文、引号、制表符和嵌入换行。默认两条单列记录均写为 `""`，CSV 和 TSV 读回仍各有两行。多列文件默认两者都留空，打开区分空字符串的选项后空串写为 `""`，缺失留空。可选的[缺失值标记](../../desktop/internal/workbench/science_grid_missing_export_test.go)将缺失写为 `<NA>`，强制为空串加引号，不影响剪贴板。[SAS 桌面模拟](../../desktop/internal/workbench/science_grid_missing_sas_test.go)验证空白已由 SAS 转为缺失时的 CSV、TSV 保存，不附加行名。标记只替换协议里的缺失，数值 NaN、-Inf 保留原文。Windows COM 待实测。预览仅检查样本，写文件时检查全部导出值和包含的行名，遇到原文 `<NA>` 会拒绝保存并保留旧文件。LibreOfficeDev Calc 26.8 按 UTF-8 导入等价样本，行名和正文保留，两者都显示为空白。需保留缺失语义时，不能依赖表格软件区分这两种文本写法。 |
| GRID-056 · P0 · 已有 [导出快照][export]、[文件测试][values-tests]、[过期测试][stale-tests] | 打开另存为后切换选择，再单独测试对话框尚未返回就执行代码。模拟取消、目标被修改、目录只读或空间不足。 | 只改变选择时以发起时的选区为准。命名表变为待刷新后取消待处理导出，迟到的对话框结果不得再写文件或报成功。已经完成的写入不回滚。文件保护基线取自选择路径后，读入基线后再改写的目标不能被无提示覆盖。[选区写入回归](../../desktop/internal/workbench/science_grid_export_cancel_test.go)覆盖编码时同长度改写、新建同名文件、空文件变动和暂存后取消。[Unix 文件限额测试](../../desktop/internal/workbench/science_grid_export_limit_unix_test.go)在独立子进程中验证短写后保留原文件。 |
| GRID-057 · P0 · 已有 [表格文本保护][csv] | 放入以等号、加号、减号、@、制表符和空格加等号开头的文本，另放 -12.5。分别用默认导出、勾选“原样保留公式文本”以及剪贴板查看文本。 | 默认文件对公式样式文本加保护，负数保留数值。原样导出和普通复制保留原文，连同列名复制使用默认保护。风险样本只用文本编辑器核对。 |
| GRID-058 · P1 · 部分 [全部结果][all]、[进度与取消][job] | 每页 50 行，全部导出 demo，再只导出 group 属于 A、B 的筛选结果。中途取消，或跨列、跨行取数时用同尺寸数据替换源表。 | R 分别为 120 和 80 条，不重复标题，保留多键排序与页外列。导出期间版本不一致、源行号重复或越界时中止并保留原目标文件。SAS 跨页拼接受限。 |
| GRID-059 · P0 · 部分 [SAS 任务][sas-task]、[网格导出][export] | SAS 网格仅选 Alfred，另在任务中选择原 WORK.DEMO 导出。核对两个路径的确认内容。 | 前者按本地已选范围。后者在源表下方明确说明导出整张源表，与表格筛选、选区无关。[任务测试](../../desktop/internal/workbench/science_grid_sas_scope_test.go)核对生成代码及确认框。Windows COM 仍需实机核对导出内容。显示目标、范围及覆盖影响，取消不提交任务。 |

**导出前核对范围。** 在“预览导出”中选择“选区”“已加载”或“全部匹配”，检查实际行列数、列名或标签、重复表头的绝对列序和文件开头。选区和已加载只用本地已接受的数据。预览全部匹配时，若当前窗口已覆盖所有行列就直接使用这份数据，若文件开头在窗口外则明确提示无法预览。保存全部匹配或直接点“导出全部结果”可以包含窗口外的列，使用已应用的搜索、筛选和排序。

**空字符串与缺失。** 多列文件默认将两者都写成空字段。勾选“区分空字符串和缺失值”后，空字符串写成 `""`，缺失仍为空字段。部分解析器会丢弃引号差异。文件只有一列时，两者始终写成 `""`，避免读入时跳过空行。显式附带的行名也算一列。

**跨页读取。** 保存期间占用原会话，取消在请求返回后生效，写入前复查取消状态和目标文件。替换已经完成后不能撤回。

- R 分批取数时要求所有行列窗口和缩小窗口后的重试使用同一导出版本，核对列信息、行数、相交值和返回的源行号。首批之前的改动仍可能发生，这项核对不提供数据库事务快照。拒绝未固定的活动或延迟绑定。特殊 S3 类的取值方法仍可能运行，只在信任的项目中使用。
- 单次 R 数据超过 8 MiB 或响应超过 16 MiB 时缩小读取窗口，最小一格仍超限则停止。单批合并上限 32 MiB，文件上限 1 GiB，最多 1000 万行、16384 列、1 亿格，任一上限生效。
- SAS 每次取数独立查询，重复排序键不能保证跨次顺序。桌面重新读取全部匹配限单次 500 行、100 列。超限仍可导出已加载范围和选区。大表可经 SAS 导出任务处理，任务需单独指定源表和条件。

## 列统计与数据质量

对应 R-024、SAS-007、011。参考 [Positron 统计与缺失图][pos-data-explorer-summary-panel]。SAS 任务能生成独立分析报告，网格内统计仍要按当前视图单独核对。

**先核对选区。** 在 `jb` 中框选前 4 行的 score 和 note，点底部 Σ 打开[选区统计][grid-aggregate]。按列切换，评分应有效 4、合计 10、均值和中位数均为 2.5，备注应有效 3、缺失 1。点击指标复制数值，图钉将单项放在状态栏。非数值列只计数，嵌套列只显示所选数量。选区移出连续滚动缓存后不保留旧摘要。

**再核对列统计。** 在[列概览][overview]选中一个字段，打开[本页统计][profile-view]。默认选中“已加载”，按会话返回的文本计算，使用网格截短前的值。分页模式下，页内滚动、框选或隐藏行名不会改变样本。连续模式按已加载的行范围计算。换页、连续滚动改变缓存范围或表进入待刷新状态时，旧摘要失效。

**极端数值。** 已加载范围使用高精度累加。R 会话范围沿用原生 `mean()`。即使选择了同一批行，量级相差极大的正负数抵消时结果可能不同。以 `c(1e300, 1, -1e300)` 为例，本次实测已加载均值约为 0.3333，R 返回 0。

**切换范围。** R 的“全部匹配”沿用已应用的搜索与筛选，“源表”忽略两者。两者都由[会话][session]计算，排序、行列窗口和每页大小不改变统计范围。当前页只含部分结果时，已加载摘要上方自动显示全部匹配的计数。无筛选和搜索时，两个远端范围共用一次答复。每个范围超过 100,000 行只报行数并说明停止，不从窗口估算。原生 SAS 保留[单次读取][profile-scope]的限制，最多 500 行。

| 统计项 | 计算范围和例外 |
| --- | --- |
| 缺失率 | 缺失数除以所选范围内的行数。零行没有分母，全缺失显示 100%。嵌套预览和缺格的行不提供可靠统计。 |
| 数值摘要和直方图 | 只用有限值计算极值、均值、分箱、R type 7 四分位数与 1.5 倍四分位距围栏。R 的全部匹配和源表使用普通整数列或双精度列的存储值。无穷另计为排除值，仍计入缺失率的分母。 |
| 频数和占比 | 文本、逻辑值、类别和日期时间按有效值计频。分箱或类别占比的分母是该范围内的有效值数。R 先按完整文本计数，再返回最多 32 个最常见的值。界面最多展示 5 项，类别多于 5 种时合并第 5 名及以后各项。 |

选区统计和已加载范围使用会话返回的单元格文本。数值按双精度解析，无法恢复源端已舍入的位数。选区统计对可安全表示的整数保留大整数合计和半整数中位数。选取 `4503599627370496` 和 `4503599627370497` 时，应复制出合计 `9007199254740993`、中位数 `4503599627370496.5`。对 `integer64` 逐个排除绝对值达到或超过 2⁵³ 的输入，避免把相邻整数当作同一个值。

用 `demo_types$special` 核对 [R 的缺失判定][profile]。6 行中 `NA`、数值 `NaN` 各占 1 行，缺失率为 2/6。正负无穷各排除 1 行，剩余 0 和 1 的均值为 0.5。字符空串、空格以及字符或因子里的文字 `"NA"`、`"NaN"` 均保留为普通值。带类的 R 列依据底层存储类型辨别数值 `NaN`。

[原生 SAS 取页][sas]会把字符列中的空串、仅含普通空格的值转成缺失。制表符、不换行空格不按普通空格折算。数值列按提供程序返回的缺失标记处理。SAS 日期时间能识别格式时按显示值计频。通过 haven 读入 R 的对象按 R 页处理，仍需单独核对用户定义缺失码。授权 Windows 环境须再对照 [COM][com-workspace] 原始结果与 SAS 的 `missing()`。

| 编号与现状 | 操作 | 通过条件与边界 |
| --- | --- | --- |
| GRID-060 · P1 · 已有 [列统计][profile-view]、[会话范围][column-profile] | 恢复 demo，默认每页 100 行。对照“净 额”第一页与末页，再把每页改为 250。切换三个范围，在 wide 中从 c1 切换到 c31 后返回。 | 首页有效 75、缺失 25/100，最小 10、最大 30、均值约 16.67。末页有效 15、缺失 5/20。两页的源表均为有效 90、缺失 30/120。在 jsonlite 1.8.4 与 1.9.1 下读取 `c(1, 1 + .Machine$double.eps)`，核对范围和分布上限保留第二个数。用 `.Machine$double.xmax` 核对有限极值。120 行装入一页时不自动读取，显式选择全部匹配或源表仍按存储值计算。宽表首页最小值依次为 1001、31001、1001。若匹配行或源表只有一个非缺失取值，核对[常量提示](../../desktop/internal/workbench/science_grid_profile_constant_test.go)中的范围与缺失说明。只看已加载行、全缺失、统计被截断，或数值只在显示时相同时，均不推断整列为常量。 |
| GRID-061 · P0 · 已有 [本页分母][profile]、[R 会话用例][table-session] | 在“净 额”上比较第一页、末页、group=A、group=A 且净额非缺失和 0 匹配。再看 `demo_types` 的 all_missing 与 special，核对缺失筛选。 | 依次为 25/100、5/20、10/40、0/30 和无分母。全缺失列为 6/6。special 的缺失筛选应命中 2 行，筛后显示 2/2。0 行不显示 0% 或均值 0。另在 SAS 对照字符空白和实际数值缺失。 |
| GRID-062 · P1 · 已有 [分布][profile-view]、[分箱测试][profile-tests] | 比较“净 额”和 group 的首页、全部匹配和源表。再测极端值、常数、未出现的因子水平和转成文本的高基数 id。 | 首页数值分箱合计 75，未筛选时全部匹配和源表均为 90。最多 5 箱，除末箱外左闭右开，末箱含最大值，常数仅 1 箱。A、B、C 首页分别为 34、33、33，全表各 40。只计出现过的值，频数相同按首次出现排序。悬停与键盘聚焦均能查看区间、频数和分母。要单独查看选区，打开底部 Σ 的[分布页](../../desktop/internal/workbench/science_grid_aggregate_distribution.go)。只统计该列选中的已加载行，分别显示有效、缺失和排除数。遇到[很长的小数端点](../../desktop/internal/workbench/science_grid_distribution_edges_test.go)，短标签标明约值。悬停或键盘聚焦可读完整端点，筛选使用未缩短的区间。切列或切换统计页不发起会话请求。 |
| GRID-063 · P1 · 已有 [范围切换][profile-scope]、[交互用例][analysis-test] | 在慢查询期间换列、换范围、切表或关闭摘要。选择 R 全部匹配或源表直方图区间，另选一个类别，点“编辑筛选条件”。 | 迟到的结果不能覆盖当前范围。已有筛选与新条件取交集，应用前不改变网格，取消保留原规则。合并的其余类别、会话截断的标签不能生成筛选。已加载页的数值分箱仅供查看。失败后可关闭并重新打开统计。 |

## 翻页、长宽表与性能

对应 R-018、020、048 和 SAS-008。对照 [RStudio 宽表分块][rs-data-viewer]、[JB 界面分页][jb26]和[后台加载块][jb27]。面向用户的每页行数、后端每批扫描的行数、网格实际绘制行数分别记录。

| 编号与现状 | 操作 | 通过条件与边界 |
| --- | --- | --- |
| GRID-064 · P0 · 已有 [分页控件][grid-view] | 宽表按默认行列窗口翻两次列页和一次行页，再分别跳转到第 120 行、第 65 列。输入 0、负数、非整数与越界位置。 | 行范围为 1–100、101–120，列范围为 1–30、31–60、61–65。右下角值 65120。跳列不能改变行偏移，跳行保留列页。非法位置不可提交。 |
| GRID-065 · P0 · 已有 [请求与回包][grid]、[查询测试][query-test] | 在末页把每页行数依次改为 50、100、250、500。保留 c31 的筛选和 c1 的排序，再切列页申请错误条件。 | 应用新条件时回第一行。翻列页仍按绝对列号查询。仅接受成功回包后才更新页码、选区与箭头，失败不提前改变显示。 |
| GRID-066 · P0 · 部分 [R 往返基准][r-bench]、[R 索引][session]、[四轮 Ark 实测](openide-grid-measurements.md) | 用脚本的 100 万行、6 列混合表跑首屏、深页、重建排序、重建筛选、组合和重复翻页。另按 R-048 加 25 列数值样本。 | 逐页比对唯一 id、条件和顺序。普通跳页无需全表排序。相同查询重复翻页可复用最近的行索引。手动刷新和修改源表后必须重新计算。 |
| GRID-067 · P0 · 已有 [预览与滚动基准][grid-bench]、[可见行测试][grid-test] | 用 100 × 25 和 1000 × 25 的已接受页滚动，比较 500 个单元格的直接格式化和缓存命中。 | 页内滚动不触发新查询。记录每次耗时、字节和分配次数。基准中的总行数为模拟值，不能用其推断百万行 R 查询或 SAS 读取耗时。 |
| GRID-068 · P0 · 部分 [值清单][session]、[SAS DISTINCT][sas]、[百万行实测](openide-grid-measurements.md) | 在 R 表第 4096、4097 和最后一行放稀有值，限定其他列再查找。SAS 用大表找只在末尾出现的分类。 | 未满候选上限时能跨分块命中，重复值不重复列出。只加载限定数量的候选。分别记录短路、无匹配全扫、带条件全扫耗时。SAS 限制返回数不能证明数据库没扫描全表。 |
| GRID-069 · P0 · 已有 [R 窗口][session]、[SAS 读取][sas]、[客户端][client] | 协议层测试 R 的 1000 × 25 和 1000 × 26、257 列、超过 8 MiB 的值。SAS 测 501 行、101 列及大字段。 | R 限 1000 行、256 列、25000 格和 8 MiB 值数据，SAS 限 500 行、100 列。超限返回明确错误，缩小后可继续。16 MiB 通信帧另计，不能把字符数当字节数。 |
| GRID-070 · P1 · 部分 [SAS 取数][com-workspace]、[模拟测试][sas-tests] | 先用模拟工作区请求第 999999 行的两个记录，再用 Windows 真表对照浅页和深页。 | 模拟测试只证明传入 offset 和 limit。真机单独计字典、计数、排序查询、记录集移动及返回耗时。不能把 ADO 的 Move 等同于后端常量时间定位。 |
| GRID-071 · P0 · 部分 [会话生命周期][science]、[标签][tabs]、[十轮实测](openide-grid-measurements.md) | 大表查询期间切换编辑器，关闭或重新打开标签。重复打开 8 张表、换页、关闭并重启会话 10 轮。 | UI 能继续输入和关闭。记录进程、驻留内存、延迟和残留页数。关闭标签不等于取消解释器任务。停止会话须明确工作区影响并清除旧数据。Linux 真实 Ark 十轮后，重启时未见 160 个已读页面残留。另有[双会话及导出验证](../../desktop/internal/workbench/science_grid_retire_test.go)。并发编译下最慢一次取页 6.12 秒，仍需跟踪。 |

### 连续滚动如何验收

默认分页。使用底部的[连续滚动开关][scrollui]在行方向按需读取，列方向仍按窗口切换。每批至多 500 行，按请求大小及格数缩小，R 的[滚动窗口][scroll]至多保留 1500 行。SAS 每次用一条查询读取最多 500 行的新窗口，以视口为中心，靠近首尾时调整偏移。原生视图只绘制可见行。滚动模拟基准的批次数不能换算为真实 R 或 SAS 吞吐量。

1. 跳至中间一行后启用连续滚动，靠近边界后立即反向。取数过程中切换标签或查询。核对视口首行、重复或断开的 id、请求失败时的重试入口。静止时不能反复读取。
2. 框选跨批次的格子再滚动。选择应随原行移动。任何一部分离开缓存时清空并提示，复制不得悄悄缩短。全选只针对当时已加载的行列，新批次不自动加入。
3. 在底部比较“已加载”、匹配行数和源表行数，打开列概览并核对统计分母。试切回分页，再打开新表，核对模式和筛选条件。真实 SAS 还应对照原始顺序以及相同排序键在多次查询间的稳定性。
4. 按 [SAS 重复键模拟用例](../../desktop/internal/workbench/science_grid_scroll_sas_test.go)令排序键全部相同，其他字段不同。第二次查询将重叠区内两行交换或将一个值换为缺失。桌面应保留旧页、提示刷新、清除选区。正常情况下用新查询完整替换可见窗口，不拼接两次查询。该检查只核对重叠行中的已加载字段，无法识别未读字段或不相交区域的修改。

## 信任、自动化与可复测性

对应 R-050、SAS-003、019、022。只在一次性项目中检查。测试记录不要附真实客户数据、凭据或完整业务表。

| 编号与现状 | 操作 | 通过条件与边界 |
| --- | --- | --- |
| GRID-072 · P0 · 已有 [信任检查][science]、[R 对象读取][session] | 在未信任项目打开表，拒绝授权。对带读取计数器的活动绑定检查变量树与候选查询，等待中撤销信任。 | 拒绝后不启动解释器。浏览变量和取候选不触发活动绑定。已授权显式执行与被动浏览分开记录，撤销后不再写入旧结果。 |
| GRID-073 · P0 · 已有 [工具解析][agent]、[批准测试][agent-tests] | 分别请求 `r_table`、`sas_table` 的一个有限窗口。核对项目、表名、行列范围、搜索、排序和是否展示。拒绝一次，批准一次。 | 获批后只返回指定页。静默读取不打开标签，展示请求只打开对应表。拒绝、项目切换、会话忙或关闭时不能误发到其他解释器。 |
| GRID-074 · P1 · 已有 [工具参数][agent]、[协议][protocol] | 对带多值、区间和多级排序的视图，请求 Agent 读取同一筛选结果。 | [工具参数说明](../../integrations/agents/README.md)列出 8 项 AND 条件与 4 级排序。工具须显式传入条件，核对授权预览、匹配数及实际返回 id。旧服务缺少能力声明、列被拒或返回范围越界时不共享。 |
| GRID-075 · P0 · 已有 [会话客户端][client]、[页校验测试][table-validation]、[SAS 元数据][catalog] | 对父表与下钻子表分别模拟缺格、额外列、负偏移、越界、行名数量不符、源行号重复和详情错位。用 [SAS 测试][sas-tests]核对带单引号、& 和 % 的标签。 | 结构错误在显示前被拒绝。允许重复行名、缺失的可选元数据和来源总数未知的筛选结果。源行号按原始表校验，详情按当前页的行列坐标校验。SAS 模拟工作区验证仅用已核验的字段名构造查询，标签和格式未拼入 SQL。 |

### 记录方法

1. 一条记录对应一个 GRID 编号和一个提供程序。记下提交、系统、缩放、语言、主题、R 或 SAS 版本及样例变动。分别标记通过、失败、受阻和未测。保留操作前后行列范围、筛选、排序、选区、预期值和实际值。
2. **结果核对**使用独立 R 计算或获许可 SAS 的对照查询，逐个比对 id 序列、缺失和字段顺序。统计与导出另核对分母和解析后行数。模拟、无头、真实会话、原生窗口、Windows COM 的结论各自记录。
3. **性能核对**在同机同数据下比较基线与候选。分开记录冷启动、首屏、缓存命中、重建索引、取候选与绘制。报告样本数和中位数。测 P95 时保留至少 20 个同类原始样本并注明口径。现有 R 基准输出中位数、最小值和最大值，单次首屏没有 P95。
4. 选区和宽表定位见[配套样例及回归命令](openide-jetbrains-grid-gap.md#回归入口)。其他回归入口见 [R 回归步骤](openide-r-gap.md#记录与回归)与 [SAS 回归步骤](openide-sas-gap.md#回归入口与交付记录)。真实查看器还要复测原生剪贴板、另存为、输入法、跨屏缩放和系统快捷键。自动化通过不替代这些记录。

[agent]: ../../desktop/internal/workbench/science_agent_tools.go
[agent-tests]: ../../desktop/internal/workbench/science_agent_test.go
[catalog]: ../../integrations/sas/Catalog.cs
[cells]: ../../desktop/internal/workbench/science_grid_cells.go
[cells-tests]: ../../desktop/internal/workbench/science_grid_cells_test.go
[client]: ../../desktop/internal/datasession/client.go
[table-validation]: ../../desktop/internal/datasession/table_validation_test.go
[com]: ../../integrations/sas/tests/com.mjs
[com-workspace]: ../../integrations/sas/ComWorkspace.cs
[designer]: ../../integrations/sascode/query.go
[detail]: ../../desktop/internal/workbench/science_grid_detail.go
[eg]: https://github.com/cjdinger/source_control_with_saseg/blob/master/NetflixHistory81.egp
[export]: ../../desktop/internal/workbench/science_grid_export.go
[preview]: ../../desktop/internal/workbench/science_grid_export_preview.go
[preview-test]: ../../desktop/internal/workbench/science_grid_export_preview_test.go
[frozen-selection]: ../../desktop/internal/workbench/science_grid_frozen_selection_test.go
[csv]: ../../desktop/internal/workbench/science_grid_csv.go
[export-test]: ../../desktop/internal/workbench/science_grid_export_test.go
[grid]: ../../desktop/internal/workbench/science_grid.go
[grid-bench]: ../../desktop/internal/workbench/science_grid_bench_test.go
[grid-table]: ../../desktop/internal/workbench/science_grid_table.go
[grid-test]: ../../desktop/internal/workbench/science_grid_test.go
[grid-view]: ../../desktop/internal/workbench/science_grid_view.go
[jb22]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/resources/visualizer/TableViewFilterTooltip.html
[jb23]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/src/org/jetbrains/r/run/visualize/RDataFrameFiltersHandler.kt#L35-L46
[jb24]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/src/org/jetbrains/r/run/visualize/RDataFrameTablePage.kt#L117-L290
[jb25]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/src/org/jetbrains/r/run/visualize/RDataFrameRowSorter.kt#L55-L152
[jb26]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/src/org/jetbrains/r/run/visualize/RDataFrameTablePaginator.kt#L36-L98
[jb27]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/src/org/jetbrains/r/run/visualize/RDataFrameViewerImpl.kt
[jb28]: https://github.com/JetBrains/Rplugin/blob/c3571b9a0806406d565b8d195d42374a541b4f4e/src/org/jetbrains/r/run/visualize/RDataFrameTablePage.kt#L377-L424
[library]: ../../desktop/internal/workbench/science_sas_library_view.go
[objects]: ../../desktop/internal/workbench/science_objects.go
[objects-view]: ../../desktop/internal/workbench/science_objects_view.go
[overview]: ../../desktop/internal/workbench/science_grid_overview.go
[profile]: ../../desktop/internal/workbench/science_grid_overview_profile.go
[profile-tests]: ../../desktop/internal/workbench/science_grid_overview_profile_test.go
[profile-view]: ../../desktop/internal/workbench/science_grid_overview_stats.go
[profile-scope]: ../../desktop/internal/workbench/science_grid_profile_scope.go
[column-profile]: ../../desktop/internal/workbench/science_grid_column_profile.go
[analysis-test]: ../../desktop/internal/workbench/science_grid_analysis_test.go
[value-book]: ../../desktop/internal/workbench/science_grid_value_labels_view.go
[value-book-test]: ../../desktop/internal/workbench/science_grid_value_labels_test.go
[value-book-session]: ../../desktop/internal/workbench/science_grid_value_labels_session_test.go
[pos-data-explorer-data-grid]: https://github.com/posit-dev/positron-website/blob/860f1ec520aa7a5d3229ec85d0fb9c8e3695fc03/data-explorer-data-grid.qmd
[pos-data-explorer-filter-bar]: https://github.com/posit-dev/positron-website/blob/860f1ec520aa7a5d3229ec85d0fb9c8e3695fc03/data-explorer-filter-bar.qmd
[pos-data-explorer-summary-panel]: https://github.com/posit-dev/positron-website/blob/860f1ec520aa7a5d3229ec85d0fb9c8e3695fc03/data-explorer-summary-panel.qmd
[protocol]: ../../desktop/internal/datasession/protocol.go
[protocol-test]: ../../desktop/internal/datasession/protocol_test.go
[query]: ../../desktop/internal/workbench/science_query.go
[value-picker]: ../../desktop/internal/workbench/science_query_values_view.go
[value-picker-test]: ../../desktop/internal/workbench/science_query_values_test.go
[query-code]: ../../desktop/internal/workbench/science_grid_query_code.go
[query-code-test]: ../../desktop/internal/workbench/science_grid_query_code_test.go
[list-drill]: ../../desktop/internal/workbench/science_grid_list_drill.go
[drill]: ../../desktop/internal/workbench/science_grid_drill_view.go
[drill-test]: ../../desktop/internal/workbench/science_grid_drill_test.go
[drill-live]: ../../desktop/internal/workbench/science_grid_drill_session_test.go
[list-drill-test]: ../../desktop/internal/workbench/science_grid_list_drill_test.go
[query-test]: ../../desktop/internal/workbench/science_query_test.go
[query-view]: ../../desktop/internal/workbench/science_query_view.go
[r-bench]: ../../integrations/r/session/benchmark.mjs
[r-tests]: ../../integrations/r/session/session.test.mjs
[rs-data-viewer]: https://github.com/rstudio/rstudio/blob/e07bc05196c8faa79aa08c42a42441f1ab4e0138/docs/user/rstudio/ide/guide/data/data-viewer.qmd
[sas]: ../../integrations/sas/Session.cs
[sas-task]: ../../integrations/sascode/task.go
[sas-tests]: ../../integrations/sas/tests/Program.cs
[sas-validation]: ../../desktop/internal/workbench/science_sas_tasks_validation.go
[science]: ../../desktop/internal/workbench/science.go
[session]: ../../integrations/r/session/session.R
[stale-tests]: ../../desktop/internal/workbench/science_table_stale_test.go
[auto-refresh]: ../../desktop/internal/workbench/science_grid_auto_refresh.go
[auto-tests]: ../../desktop/internal/workbench/science_grid_auto_refresh_test.go
[auto-live]: ../../desktop/internal/workbench/science_grid_auto_refresh_session_test.go
[interrupt-live]: ../../desktop/internal/workbench/science_grid_interrupt_test.go
[table-session]: ../../desktop/internal/workbench/science_table_session_test.go
[tabs]: ../../desktop/internal/workbench/science_table_tab.go
[tabs-test]: ../../desktop/internal/workbench/science_table_tab_test.go
[values-tests]: ../../desktop/internal/workbench/science_grid_values_test.go
[header]: ../../desktop/internal/workbench/science_grid_header.go
[paint]: ../../desktop/internal/workbench/science_grid_paint.go
[menu-test]: ../../desktop/internal/workbench/science_grid_menu_test.go
[sas-values]: ../../integrations/sas/tests/ColumnValueTests.cs
[temporal]: ../../integrations/sas/SasTemporal.cs

[all]: ../../desktop/internal/workbench/science_grid_export_all.go
[alltest]: ../../desktop/internal/workbench/science_grid_export_all_test.go
[job]: ../../desktop/internal/workbench/science_grid_export_job.go
[jobtest]: ../../desktop/internal/workbench/science_grid_export_job_test.go
[scroll]: ../../desktop/internal/workbench/science_grid_scroll.go
[scrollui]: ../../desktop/internal/workbench/science_grid_scroll_view.go
[scrolltest]: ../../desktop/internal/workbench/science_grid_scroll_session_test.go
[grid-context]: ../../desktop/internal/workbench/science_grid_context.go
[grid-catalog]: ../../desktop/internal/workbench/science_grid_catalog.go
[grid-catalog-test]: ../../desktop/internal/workbench/science_grid_catalog_test.go
[grid-find]: ../../desktop/internal/workbench/science_grid_find.go
[grid-find-test]: ../../desktop/internal/workbench/science_grid_find_test.go
[grid-keep]: ../../desktop/internal/workbench/science_grid_keep.go
[grid-keep-test]: ../../desktop/internal/workbench/science_grid_keep_test.go
[grid-aggregate]: ../../desktop/internal/workbench/science_grid_aggregate.go
[grid-aggregate-test]: ../../desktop/internal/workbench/science_grid_aggregate_test.go
[grid-compare]: ../../desktop/internal/workbench/science_grid_compare.go
[grid-compare-test]: ../../desktop/internal/workbench/science_grid_compare_test.go
