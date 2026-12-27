# 数据查看器补充对照 · PyCharm 与 JetBrains 通用表格

要核对两列同名的评分，先用**列概览**查列号和标签。想在保留所有行的情况下找一个值，用**表内查找**。拿到目标记录后，可直接比较两三格文本、统计选区，或用同一列的多个值起草筛选条件。

本页与[数据表 75 项验收清单](openide-grid-gap.md)配合使用。JB 编号记录 JetBrains 视角，重叠项只排一次开发计划。21 项中，**12 项已有、9 项部分实现、0 项缺失**。状态指 OpenIDE 只读网格在下文指定范围内的实现情况，各平台实测另记。

## 参照来自哪里

截至 2026-12-12，使用 JetBrains 官方 [intellij-community 源码快照][repo]。本次环境未能访问 JetBrains 帮助站，也未运行 PyCharm、DataSpell 或 DataGrip，**未核实发布版的菜单名称、默认快捷键和版本授权差异**。下列链接定位到固定提交，便于别人重查。

| 证据层次 | 能确认的内容 | 如何用于 OpenIDE |
| --- | --- | --- |
| PyCharm 公开 Python 插件 | [从调试变量打开][open]、[按控制台管理标签][tabs]、[表达式补全与格式栏][slice]、[颜色和列宽开关][dialog]。另有[面板提供方选择逻辑][provider]。 | 对照从 R 变量和调试环境打开、切片预览和显示选项。面板实现可能因安装的组件而不同。 |
| Python 数组视图 | [异步模型][async]按行列坐标缓存 30 × 30 块，[渲染器][color]按范围着色。 | 借鉴只读可见区域和相邻块的策略。块大小由 R、SAS 协议和实测决定。 |
| Python 表格后端 | [命令分发][api]、[pandas 概述与分布][describe]、[质量检查][checks]、[值格式化][fmt]。 | 后端能计算的指标可作数值参照。不能据此断言所有指标都有同样的产品入口，或套用 pandas 的缺失语义。 |
| JetBrains 多款 IDE 共用的 [Grid 模块][grid] | 列固定、记录视图、转置、查找、选区聚合、值比较、刷新和导出。下表按动作链接源码。 | 作为 DataGrip 等工具的数据网格交互参照。某项是否出现在特定版本的 PyCharm DataFrame 视图中，需单独实测。 |
| DataSpell / R | 既有[产品证据与边界](openide-grid-gap.md#产品证据与边界)包括 JetBrains R 插件的筛选、排序、导出及分块加载用例。 | 沿用原清单中的 RStudio、Positron 和 SAS EG 对照，补充下表的操作路径。 |

## 对照当前界面

以下截图来自 OpenIDE 的 Linux 无头界面测试，使用模拟表。真实 R 会话和 Windows SAS 的验证范围见[回归入口](#回归入口)。

| 入口 | 截图中可核对的结果 | 范围 |
| --- | --- | --- |
| [列概览](../screenshots/checks/science-grid-catalog-light-zh-Hans.png) | 搜 `score`，第 2 列为“基线分数”，第 65 列为“随访分数”。选后者可跨列页跳转。 | 先查当前列页。按需读取整张表的列信息，最多 4096 列。 |
| [表内查找](../screenshots/checks/science-grid-find-dark-zh.png) | “上海”命中两格，切换命中时保留 8 行。 | 只查已加载的行和列。 |
| [按所选值筛选](../screenshots/checks/science-grid-keep-draft-light-zh-Hans.png) | 三个单元格去重为 Aspen 和 Maple 两项，草稿中仍有原条件。 | 确认后由会话对全部记录应用条件。 |
| [选区统计](../screenshots/checks/science-grid-aggregate-dark-zh.png) | 给评分和备注框选同一组行，可按列切换统计。 | 只统计选中的格子，每次一列。 |
| [比较单元格文本](../screenshots/checks/science-grid-compare-wide-light-zh-Hans.png) | 第 31 列的三条记录，第 2 行分别有 b、c 和 Δ。 | 只比较会话已返回的文本。 |
| [连续滚动](../screenshots/checks/science-grid-scroll-light-en.png) | 已加载第 1 至 200 行、匹配 10000 行，当前显示第 1 至 5 列。 | 数据按行预取，切换列窗口需另发请求。 |

## 先用一份小数据核对

在仓库根目录用基础 R 运行[样例](openide-jetbrains-grid-demo.R)。脚本用断言核对期望值。每次只运行需要查看的那一条 `View()`，再执行其他代码时，已打开的命名表会提示刷新。

```r
source("docs/development/openide-jetbrains-grid-demo.R", encoding = "UTF-8")
View(jb)
View(jb_wide)
View(jb_dup)
View(jb_edge)
View(jb_nested)
```

- `jb` 有 8 行，行名为 `case-01` 到 `case-08`。评分合计 128，均值 16。A 组的 4 条评分合计 16，均值 4。备注含真正缺失、文字 `NA`、空串、单空格、重复中文和换行。
- `jb_wide` 的第 2 和第 65 列都叫 `score`，标签和数值不同。第 8 行两列分别为 2008、65008。`jb_dup` 在表尾追加第 2、2、6 行。行名不参与比较。
- `jb_edge` 含舍入后相同的数、无穷和 NaN。`jb_nested` 的每行均包含列表和一个内嵌数据框。SAS 对照只使用可表达的字段，另测字符空白、特殊缺失和格式化日期。

**已有**表示指定范围有实现，**部分**表示能走完一部分操作，**缺失**表示当前找不到该操作，**待验**表示需要指定平台或实际会话证据。P0 保护正确性，P1 是高频查数，P2 先验证收益与成本。

## 从打开表格到定位一条记录

| 编号与状态 | 参考及当前实现 | 操作和验收 |
| --- | --- | --- |
| JB-01 · P0 · 已有 | [控制台标签][tabs]。GRID-001–007 已有[独立表格标签][otabs]及命名对象失效提示。 | 从变量打开 `jb`，再看 `View(jb[jb$id > 4, ])`。分别筛选、切回、重建同名对象。命名表提示刷新，表达式保留当时结果或显示已失效，禁止错接新会话。 |
| JB-02 · P1 · 部分 | [调试变量入口][open]。已实现[暂停帧读取](../../desktop/internal/rdebugtable/inspect_test.go)，每次最多 50 行、12 列。因子缺失级别显示 `<NA>`，缺失编码显示 `⟨NA⟩`。时间戳显示 UTC，时间差保留单位。按绑定名精确读取，拒绝活动绑定，不会到父环境找同名对象。在 [R 调试][debug] 的变量列表右键点击当前帧的数据框、矩阵或向量，选择「在 R 中求值并以表格查看…」。[暂停帧表格](../../desktop/internal/workbench/science_debug_table_visual_test.go)支持行列翻页、单元格详情、复制和全选本页。「视图选项」可切换列名与列标签，显示或隐藏行名，调整列宽、行距和空白字符标记。这些操作只改变当前预览。切帧、继续或停止时关闭该表。暂停帧中暂不支持排序、筛选或导出。在当前 R 会话调试的脚本中显式调用 [`View(x)`](../../desktop/internal/workbench/science_debug_views_visual_test.go)，调试结束后可在表格编辑器继续查看快照。多次调用保留最后一张表。 | 在函数内外创建同名表。暂停后从局部打开，核对帧名、列标签和行名。按 Ctrl+A 或 ⌘A 只选中本页。继续执行 `View(x)` 后修改局部变量，退出时核对快照后续页仍保留调用时的值。 |
| JB-03 · P1 · 部分 | [切片输入][slice]。GRID-003、021。可将当前选区填入草稿，在当前页调整行和列的顺序，再应用。输入 `2-4,8 | 5-7,1,3` 检查行列混合区间，按输入顺序预览 4 行 5 列。输入错误时保留上一份有效切片与光标，明确标记草稿未应用。返回时恢复父表。切片和转置共用[虚拟表格](../../desktop/internal/workbench/science_grid_preview_table.go)，支持键盘移动和复制。点选只露出一部分的列会滚动到完整可见，方向按钮仅在该侧仍有隐藏区域时出现。显示空白标记不改变复制的原值。调整窗格或切换空白标记时保持当前可见格。按 Enter 打开[值详情](../../desktop/internal/workbench/science_grid_preview_detail.go)，核对来源行列和长文本，复制原始值后按 Esc 返回。嵌套列显示和复制的是摘要，窄窗分行显示来源与页码。在预览或值详情中按 Shift+Enter 可以[定位到原表单元格](../../desktop/internal/workbench/science_grid_preview_jump_test.go)，保留筛选和排序，继续用方向键浏览原表。在切片中按 Ctrl+C（macOS 为 ⌘C）只取当前格。从菜单选择[复制整个切片为 TSV](../../desktop/internal/workbench/science_grid_slice_copy_test.go)可复制表头、可选行名和全部已预览的行列，沿用公式防护。若仍在修改输入，菜单标明复制的是上次切片和对应尺寸。转置预览按转置后的顺序复制选区。换页、父表失效和关闭标签时清除旧预览。见[重绘实测](openide-grid-measurements.md#已加载切片与转置的重绘)。另有[按源行打开列表项](openide-grid-gap.md#复测列表列下钻)，[R 会话][session]按字段位置只读访问真实子表。具名 R 表可[复制切片的 R 表达式](../../desktop/internal/workbench/science_grid_slice_code_test.go)，先重放生效的筛选与排序，再按位置还原已应用的行列顺序。未应用的草稿、匿名快照和嵌套表没有该操作。`zoo`、`xts`、`ts` 矩阵重放为普通矩阵，保留当前行列顺序。自定义矩阵无法保证顺序时提示原因。网格内不执行任意 R 表达式。 | 选行 2–4、列 1 和 3，显示三行两列。`2-4 | 1-3` 预览 3 行 3 列。页外位置、表达式、形如 `1-3-5` 的多重连字符、重叠范围 `1-3,3` 和列名 `dose-mg` 均被拒绝。仅本地预览时不请求会话，保留 East 查询、第 31 列的 A 条件和第 2 列降序。另按 GRID-021 验证重名字段、子页定位、返回和父表失效。 |
| JB-04 · P0 · 已有 | [二维异步读取][async]与[分页大小][pages]。GRID-064–071 已有[连续行滚动][scroll]。横向每次替换一个 30 列窗口：贴右缘读下一窗（先 30 再 60），只有真正向左滚动才读上一窗，两窗不拼接。过期或乱序回包不绘制。R 仍预取相邻行，SAS 列窗整段替换并校验重叠。 | 快速反向滚动并跨第 30、60 列，保留首个可见 id。贴右缘到达第 60 列窗口，向左滚回上一窗。请求乱序、断线与重试后无重复、无空洞。记录每次请求的行列、缓存峰值和等待时间，滚动条必须能到达末列 65008。 |
| JB-05 · P1 · 已有 | [固定多列][pin]、[列清单][columns]、[只显示所选列][hide]。GRID-015、016、052 支持[跨页列概览][overview]和[多列固定][pin-test]。R 与 SAS 可在同一次读表中[带回页外固定列][pin-proj]。 | 在 `jb_wide` 先固定第 4、2 列。列概览搜“随访”或 `#65` 并跳转，按[列跳转用例][catalogtest]核对首行 `case-07` 的 4007、2007、65007。两个同名的 `score` 分别是基线与随访分数。再跳回第 2 列，先前两项依次对应本窗口第 3、1 列。按[冻结选区用例][frozen-selection]固定第 4 行，拖选滚动区第 3 至 5 行，复制与导出只含第 3、5 行及对应行名。 |
| JB-06 · P1 · 部分 | [记录视图][record]。GRID-051 已有[行详情][detail]，可查阅当前列页和已带回的页外固定字段。记录检索按列名和标签匹配其他列。详情关闭时不遍历整行。展开后保留匹配的字段序号和列名引用，滚动时按需读取可见值。切换列字典或关闭视图会释放索引。[关闭表格标签](../../desktop/internal/workbench/science_grid_record_close_test.go)也会释放索引，同时保留可恢复的搜索和选择。检索时复用不超过 2 MiB 的列名与标签等小写文本。[4,096 列输入与退格基准](../../desktop/internal/workbench/science_grid_record_typing_test.go)在 Linux Viva 离屏驱动中预热后，单 CPU 串行对照时 `sc` → `sco` → `sc` 一轮的中位耗时从 8.42 毫秒降到 1.59 毫秒，分配从 915,956 字节降到 1,732 字节。[4,096 列基准](../../desktop/internal/workbench/science_grid_record_index_test.go)在 Linux Viva 离屏驱动中预热后，上下键各一次含重绘，50 次平均 2.238 毫秒。仅选择页外字段不读取原值。按 Enter 或点击读取后，按原查询和绝对列号[核对行身份并读取](../../desktop/internal/workbench/science_grid_record_read.go)，不移动主表。页外字段若是 R 列表，可查阅和复制[结构摘要](../../desktop/internal/workbench/science_grid_record_nested_test.go)，从该行实际返回的子表继续查看数据。[带类型的缺失值](../../desktop/internal/workbench/science_grid_record_nested_test.go)仍可检查其结构，缺失单元格不会被当作可打开的子表。记录内可[读取全部列名并查找](../../desktop/internal/workbench/science_grid_record_search_test.go)，按 Enter 选中匹配项，另按一次才读取页外值。[记录复制](../../desktop/internal/workbench/science_grid_record_copy_test.go)只取当前字段已核对的值或结构，未读取时禁用，避免误复制主表原来的单元格。[窄面板](../../desktop/internal/workbench/science_grid_record_compact_test.go)显示列表摘要后会把所选字段完整滚入列表可见区，悬停可查看完整提示。 | 8 行降序表的当前列窗口只有绝对第 2 列 `score`。第 8 行是 `case-1`，该格原值 2008。搜 `score` 列出第 2 列原值 2008，以及未加载的第 65 列。主动读取前，第 65 列保持空白，提示该列在当前窗口之外。[真实 R 验证](../../desktop/internal/workbench/science_grid_record_read_test.go)在另一份有筛选的 65 列表中打开 `case-6`，第 2 列 `score` 为 2006，读取第 65 列 `score` 后在详情中得到 65006。读到的值可单独复制。仅有行名时，必须完整载入所有匹配行，并核实行名非空且唯一。缺少源行号和行名时，需核实已完整加载的记录唯一，且提供方支持一次带回核对列和目标列。SAS 仅完成模拟验证。搜 2008、65008、numeric 或 `case-1` 不命中列。上一条从 `case-1` 到 `case-2`，已加载的 `score` 为 1006。排序、筛选和这 8 行不变。上一条停在首行，下一条停在末行。关闭后回到第 8 行第 2 列，仍是 2008。[按记录跨页](../../desktop/internal/workbench/science_grid_record_page_test.go)可从当前页末尾进入下一页首条，或从页首回到上一条。分页模式读取相邻页。连续滚动时，详情占满窄栏也可以前后跨过已加载范围。R 合并相邻行，最多保留 1,500 行，SAS 仅替换窗口。两种模式均保留字段检索和原列，重新核对重叠行。关闭详情、切走记录或更换会话后收到的旧结果不再接管视图。 |
| JB-07 · P2 · 部分 | [转置模型][transpose]。可在当前已加载页中临时转置最多 **500 行 × 50 列** 的矩形选区，不发额外的表格请求。详见[边界与真实 R 会话测试](../../desktop/internal/workbench/science_grid_transpose_wide_test.go)。 | 切片和转置都可用 Ctrl/⌘+←/→ 跳到首末列。在 [160 pt 窄栏](../../desktop/internal/workbench/science_grid_preview_axes_visual_test.go)中，自动定位时单列占满行名以外的可见宽度，仍可横向滚动。转置时，列名或标签、行名的显示设置会同步更新预览标题和按当前方向复制的 TSV。转置复制保留原值。切片按独立的导出选项决定是否复制行名，整块复制默认保护以公式字符开头的文本。在小选区临时互换行列轴，行名转为标题，复制遵循显示方向并提示范围。再次切换还原。超大矩阵先选范围，不能整个拉到客户端。已加载的 3×2 矩形互换后，列标题变为行名 case-02、case-03，未命名行用绝对行号 7；新行是 city（Nanjing、NA、Suzhou）和 score（1006、缺失、原值 1.231）。复制从已加载选区起笔（行 5–7、列 31–32），并说明这不是源表行数，方向跟随互换后的表。再次切换还原为 Nanjing / 1006、NA / 空、Suzhou / 1.231。13×13 和 500×50 矩形可正常预览和复制。501 行、51 列、非矩形和不指定列的整行选择均不生效。只读页上已有单元格，不发新的表格请求。查询保持 East，筛选第 31 列等于 A，第 2 列降序，行偏移 4，列窗口从 30 开始，Total 保持 1000，SourceTotal 保持空。两位小数预览仍只作用于原网格单元格。打开另一张表会清除互换。分页外的数据保持未加载，预览尺寸仅对应当前选区。 |

## 从选区得到答案

| 编号与状态 | 参考及当前实现 | 操作和验收 |
| --- | --- | --- |
| JB-08 · P1 · 部分 | [网格查找][find]与[匹配项选择][matches]。[表内查找][ofind]只检查已加载的单元格，支持字面值、区分大小写、整格和正则。可在全部已加载列和查找开始时的单列之间切换，按钮显示列号。用 Enter / ↓ 和 Shift+Enter / ↑ 导航，Esc 恢复选区和位置。[手动翻行或跳到指定行](../../desktop/internal/workbench/science_grid_find_page_test.go)以及[翻列、跳列](../../desktop/internal/workbench/science_grid_find_column_page_test.go)时，保留查找词与选项，仅在当前窗口内匹配。单列查找移出指定列时显示列号并暂停，回到同一列且身份可核对时恢复，不扩大到其他列。跳到当前窗口的首列不会重新读取，原选区和命中保持不变。Esc 只恢复新页位置。关闭重开查找或切换查询会结束原查找。按 Alt+Enter 或点击[选中当前列的匹配项](../../desktop/internal/workbench/science_grid_find_selection_test.go)，选中当前列全部命中并关闭查找。选择本身不改变[全局筛选][oview]，通过“仅保留”生成草稿并应用后才查询整表。[冻结行导航](../../desktop/internal/workbench/science_grid_frozen_navigation_test.go)支持向下移到当前可见区首行、从表体首行向上返回，以及用 Home 或 End 到达表体两端。按住 Ctrl 或 ⌘ 只移动焦点。另可从[冻结行](../../desktop/internal/workbench/science_grid_occurrences_frozen_test.go)、普通单元格、多列和整行中选择相同项，[一次遍历](../../desktop/internal/workbench/science_grid_occurrences_batch_test.go)完成全选，支持逐步撤销。 | 在 `jb` 网格按 ⌘F 或 Ctrl+F 搜索“上海”，核对第 5、6 行。另从第 5 行城市格添加下一项，再次扩选会绕回第 1 行。逐步撤回保留第 5 行原格。只选城市格并全选相同项会复制三行上海，同时选城市和备注则跳过备注不同的第 6 行。缺失格只匹配其他缺失格，不能匹配文本 NA。全选相同项在 macOS 用 Control+Command+G，其他平台用 Ctrl+Alt+Shift+J。另在 [Ark 实测](../../desktop/internal/workbench/science_grid_find_selection_test.go)中，从首批 50 行里按 Alt+Enter 选中城市列 East 和 East Bay，跳过另一列的 East。应用“仅保留”后得到第 118、116 和 5 号记录，撤销恢复 120 行及原排序。 |
| JB-09 · P1 · 部分 | [按所选值建立条件][local]。GRID-023、026、042 的[多值操作][okeep]先打开[条件草稿][query]。 | 同列至少选两格，右键或按 Shift+F10 打开[单元格菜单][context]。选 `jb$note` 第 5、6 格，“仅保留匹配行”应得到一个去重值，应用后保留两行。取消草稿不改表，应用后可移除新增条件。备注列同时选中缺失、上海和字面 NA，且已有第 31 列等于 A 时，草稿为 `(32 note Is one of "上海", "NA" Or 32 note Is missing) And (31 note Equals "A")`，缺失与普通值留在同一组括号里。本地三行掩码在这组括号下命中 2 行；去掉括号、把各子句逐条 AND 后命中 0 行。这不是 SAS 查询行数。已接受的筛选在确认前不变。排除匹配仍只追加一条 not_in。已有 7 条条件时这两条不会追加。字符列的 "NaN"、"NA"、空串和空格仍是字面值。一次撤销发出表格请求，筛选只剩第 31 列等于 "A"。查询保持 East，第 2 列保持降序，行偏移为 0，列窗口仍从 30 开始。已加载页不改写，Total 保持 3，SourceTotal 保持空。取消草稿不会留下这一步撤销。之后的排序变化丢掉这一步。这不是 SAS 行数。 |
| JB-10 · P1 · 已有 | [聚合视图][agg]和[选择计算项][choose]。`integer64` 选区以整数和有理数计算合计及中位数，均值需要舍入时标明保留 16 位小数。绝对值达到 2⁵³ 的编号按原值统计频数。[选区统计][oagg]包含指标与[分布](../../desktop/internal/workbench/science_grid_aggregate_distribution_test.go)。列选择器可以在框选的多列间切换，数值列显示直方图，文本列显示频数。单击[分布柱](../../desktop/internal/workbench/science_grid_aggregate_selection_test.go)或用方向键选中后按 Enter 可回到原表对应单元格，合并项、截断值与空箱禁用回选。框选两列数值，在 Σ 中切到[散点图](../../desktop/internal/workbench/science_grid_aggregate_scatter_test.go)可核对每个点的源行和坐标。单击选点或拖框，也可用方向键移动、Shift 扩展选框并按 Enter 回选原表。键盘按数据坐标判定选区，即便纵轴跨度很大、相邻点投影到同一像素，也能保留准确的上下界。未返回、缺失和无效的行分开计数。只读取选区，不改变 GRID-060–062 的[整页统计][profile]。 | [框选][cells] `jb$score` 前 4 格，底部点 Σ。有效 4、合计 10、均值与中位数 2.5、最小值 1、最大值 4。点击指标复制数值，图钉将单项放到状态栏。跨列选中时切换到 `note`，应有效 3、缺失 1。选区被逐出后旧结果消失。 |
| JB-11 · P1 · 已有 | [两格或三格比较][diff]。新增[比较单元格文本][ocompare]，长值另见 GRID-051 的[详情][detail]。 | 选 `jb$note` 最后两格，点工具栏“…”中的“比较单元格文本”。第 2 行突出 b 和 c。再选三格核对行列号、列名和可用的行名。窄窗上下排布。一格或超过三格时入口停用。关闭保留选区。 |
| JB-12 · P1 · 已有 | [数值着色][color]与[显隐开关][dialog]。在 R 数值列表头选择[按数值着色][scale]，或在源表统计里启用。每张网格同时显示一列，图例列出源表有限值数、行数与端点。 | 源表端点为 -4 和 100 时，筛到一行仍沿用两端点。常数取中间色，缺失、无穷、全缺失列不着色。翻页、排序或筛选保持范围，刷新、来源或字段改变时清除。超过 100,000 行没有色阶。检查深浅色、冻结行列、选区与[离群标记][paint]，点击图例右侧关闭按钮应立即移除着色且不重新取数。 |
| JB-13 · P1 · 部分 | [格式字段][slice]与[后端格式化][fmt]。GRID-017–019 识别[原始类型和 SAS 格式][header]，可在[列菜单][display-format]或单元格右键菜单设置 0 至 8 位小数，也可应用部分 SAS 格式。R 的 [haven 值标签][value-book]可对照代码、标签和用户缺失区间。SAS 自定义格式仍待扩展。 | 将 `jb_edge$amount` 设为两位小数。前两格均显示 1.23，详情、复制、筛选和导出仍区分 1.231 与 1.234。恢复默认后原文可见。再按[下表](#逐列复测显示格式)核对日期、百分数及货币。按 GRID-019 的 SPSS 示例核对用户缺失码与普通 NA。 |
| JB-14 · P0 · 已有 | [提取器选择][extract]与[导出对话框][dump]。GRID-054–059 的[快捷保存][export]只写选区。已应用的切片另有[整块 TSV 复制](../../desktop/internal/workbench/science_grid_slice_copy_test.go)和[切片导出](../../desktop/internal/workbench/science_grid_slice_export_test.go)。从切片打开导出预览时，只写出当前切片，保留行列顺序和父表的独立导出设置。[预览导出][preview]可选选区、已加载或[全部匹配][result]，核对文件行列数、列名或标签、行名和文件开头。 | 用 `jb_wide` 核对两个 `score` 的绝对列序。另测 `row.names` 与生成行名字段重名、公式保护后重名和不含表头。用 `jb` 只选备注一列，再附带行名，对照空串和缺失的编码说明。跨窗读取中换表、目标改变或取消时不得发布半份结果。SAS 不拼接多次独立查询。 |

### 固定、框选与隐藏列

- [固定列测试][pin-test]在列偏移 30 的模拟表先固定第 34、32 列。两列都叫 `note`。拖选第一行的这两个字段，勾选附带行名后，依次复制 `case-1`、`approved`、`intake`。预览按 34、32 标出重名。取消固定后仍只选中两格，第 33 列不应高亮。选整行恢复加载时的字段顺序。[隐藏列计数和一键恢复](../../desktop/internal/workbench/science_grid_hidden_columns_test.go)适用于手动隐藏与隐藏常量列，按列去重。如果当前只剩行号也可以一键找回字段。常量列被隐藏后，若选区锚点已不可见，Shift 加方向键或 Shift 点选不会把其他隐藏字段带入剪贴板。
- [窄窗截图][pin-visual]覆盖浅色英文、深色中文和 380 像素宽的分屏。空间不足时较晚固定的列先随表格滚动，加宽后恢复。取消所有列固定不会取消参照行。[固定参照行时的跳转](../../desktop/internal/workbench/science_grid_frozen_jump_test.go)会核对真实数据行。反向滚动过程中[避免预取淘汰仍露出部分的行](../../desktop/internal/workbench/science_grid_frozen_reverse_test.go)。[手动翻列](../../desktop/internal/workbench/science_grid_manual_rows_test.go)保持首条可见记录和滚动偏移，行详情打开时也会跟随原记录。两页均提供嵌套数据版本标识且标识不同，即使源行号一致，翻列或跨页切换记录时也会保留旧页并提示刷新。
- [跨页选区][pin-proj]改用第 61、62 列的窗口，模拟第 34、32 列已更新。按显示顺序框选 34、32、61，带行名复制应依次得到 `case-1`、`confirmed`、空字段、`Lyon`。表内查找 `confirmed` 定位至第 34 列。点该列标题可跳到原列页。还可在当前窗口对[页外固定列筛选](../../desktop/internal/workbench/science_grid_projection_filter_test.go)，选中值后仅保留或排除。重名列按绝对列号定位，应用和撤销都不必改变列窗口。选整行只复制 61、62 及可选的行名。取消页外固定时清除涉及该列的活动选区，已经打开的导出快照保持原值。
- [读表协议][pin-wire]按固定顺序最多附加 32 项，每项都要核对绝对列号和字段信息。附加数据最多 1 MiB，当前列页与附加列合计最多 25,000 格，R 最多 256 列，SAS 最多 100 列。旧版桥、字段信息不符、R 嵌套或自定义类型、超出限额时，保留当前列页，提示缺少的固定列号。不会补发请求或借用旧页的值。[SAS 用例][pin-sas]用模拟工作区核对同一条 SQL 和行顺序，真实 Windows COM 待验。
- [隐藏其他列][hide-test]使用另一张模拟表。仅保留城市和评分后，第 34 列解除固定。复制三行依次为 Nanjing/1006、Hangzhou/1005、Suzhou/1004。查询 East、第 2 列降序、第 31 列等于 A、列偏移 30 均不变。恢复后按备注、城市、评分、备注排列。隐藏状态保留到下一行页，列偏移改为 60 时清除。

### 逐列复测显示格式

下表使用 JB-13 的模拟表，核对网格单行预览。切换格式不发送表格请求，详情、复制、筛选、排序与导出沿用会话返回的文本。还原后，列中原来的数值和精度应重新可见。字段改名或日期格式变更后，原设置失效。

| 操作或列格式 | 输入 | 网格中的预期显示 |
| --- | --- | --- |
| [两位小数](../../desktop/internal/workbench/science_grid_format_test.go) | `1.231`、`1.234` | 都显示 `1.23`。科学计数 `1.231e1`、缺失、`.A`、字符 `NA`、POSIXct 时刻和 haven 标签保持原样。 |
| [COMMA12.4](../../desktop/internal/workbench/science_grid_format_decimals_test.go) | `1.231`、`1.234` | `1.2310`、`1.2340`。不对字符列、日期时间、`BEST12.` 套用精度。 |
| [PERCENT8.2、PERCENTN8.2](../../desktop/internal/workbench/science_grid_format_percent_test.go) | `0.1231`、`0.1234`、`-0.05`、`0.2` | PERCENT 的前 3 项为 `12.31%`、`12.34%`、`(5.00%)`。PERCENTN 的后 2 项为 `-5.00%`、`20.00%`。普通小数不乘以 100。 |
| [DOLLAR12.4](../../desktop/internal/workbench/science_grid_format_dollar_test.go)、[DOLLARX12.4](../../desktop/internal/workbench/science_grid_format_dollarx_test.go) | `1234.5`、`-50.25` | DOLLAR 为 `$1,234.5000`、`($50.2500)`。DOLLARX 为 `$1.234,5000`、`($50,2500)`。 |
| [EURO12.4](../../desktop/internal/workbench/science_grid_format_euro_test.go)、[EUROX12.4](../../desktop/internal/workbench/science_grid_format_eurox_test.go) | `1234.5`、`-50.25` | EURO 为 `€1,234.5000`、`(€50.2500)`。EUROX 为 `€1.234,5000`、`(€50,2500)`。 |
| [DATE9.](../../desktop/internal/workbench/science_grid_format_date_test.go)、[DATE11.](../../desktop/internal/workbench/science_grid_format_date11_test.go) | SAS 日数 0、730 | DATE9 为 `01JAN1960`、`31DEC1961`。DATE11 为 `01-JAN-1960`、`31-DEC-1961`。 |
| [YYMMDD10.](../../desktop/internal/workbench/science_grid_format_yymmdd_test.go)、[MONYY7.](../../desktop/internal/workbench/science_grid_format_monyy_test.go) | SAS 日数 0、730 | YYMMDD10 为 `1960-01-01`、`1961-12-31`。MONYY7 为 `JAN1960`、`DEC1961`。 |
| [MMDDYY10.](../../desktop/internal/workbench/science_grid_format_mmddyy_test.go)、[DDMMYY10.](../../desktop/internal/workbench/science_grid_format_ddmmyy_test.go) | SAS 日数 0、730 | 第一项均为 `01/01/1960`，第二项分别为 `12/31/1961`、`31/12/1961`。 |

- **边界。** `TIME8.` 的 `24:00:00` 和小数天 `730.5` 保留原文。仅有列标签、没有 SAS 长度、带值标签的列不能据此推定货币或日期格式。其余日期格式、NLDOLLAR、NLMNY 和未指定小数位的 `PERCENT8.` 不提供对应预览。显式小数位只支持结尾的单个数字 0 至 8。
- **检查原值。** 货币列另取 `1234.5` 和 `1234.6`，核对导出没有额外金额符号。各用例保持查询 `East`、第 31 列等于 A、第 2 列降序。小数、百分数、货币、日期样例的 `Total` 分别为 5、6、7、8，`SourceTotal` 均为空。这些数字只表示测试样例的行数。

### 哪些结论可以从选区得到

- **表内查找**按单元格计数，用忽略大小写的字面子串匹配。它从左到右、逐行检查网格缩略前的返回文本，跳过空缺的字段和界面生成的缺失占位符，行名与表头也不参与。连续滚动时，打开查找栏会暂停自动预取。
- **按值筛选**以同一列返回的完整文本去重，最多 100 个非缺失值，仍受 8 条条件总数和单值 512 个 UTF-16 码元限制。多列、嵌套值或含控制字符的值不能直接生成这类条件。全缺失时可选缺失或非缺失。混选时可用“排除匹配项及缺失值”。即便选择中没有缺失，排除条件也只保留未命中的非缺失行。R 按返回文本匹配值集，SAS 依字段类型构造查询。两种底层值若被格式化为同一文本，无法靠这次选择拆开。
- **选区统计**只对可识别的数值列计算合计、均值、中位数和极值。计算从会话返回的文本解析双精度数，已发生的舍入无法恢复。无穷、无法解析的数值和绝对值达到或超过 2⁵³ 的 `integer64` 计入排除数。R 数值 `NaN` 计缺失，字符 `"NA"`、空串和空格仍计有效。SAS 字符空串及纯普通空格按缺失处理。日期、逻辑、类别和文本只计数，嵌套摘要只报选中数。
- **比较**先核对完整返回文本，区分缺失、空串和字面值。界面按换行位置对齐，突出公共前后缀之间的差异，每格最多显示开头 16 KiB、512 行，长行还会缩略。改动在片段外也会提示文本不同，可复制非缺失普通格的完整返回文本核对。嵌套值仅展示摘要，无法判定对象是否相同。

## 让统计结果可查证

以下指标源于 [pandas 表格检查函数][checks]。点击结果回到网格、筛选、解释分母的行为是 OpenIDE 的设计目标。**不能用滚动缓冲区代替全部结果**。全量操作应在会话侧按已接受的筛选计算，显示范围、进度和取消入口。估计值标出抽样量及算法。此处的字段编号按界面从 1 起算。

| 编号与状态 | 参考及当前实现 | 操作和验收 |
| --- | --- | --- |
| JB-15 · P0 · 已有 | [摘要与分布][describe]。可右键表头或在网格中按 Ctrl+Shift+F10 打开[当前列表头菜单](../../desktop/internal/workbench/science_grid_profile_header_test.go)，直接查看[列统计][profileui]。读取尚未返回时按 Esc，也应[把焦点还给原单元格](../../desktop/internal/workbench/science_grid_profile_focus_busy_test.go)，迟到的统计不重新打开面板。支持已加载、全部匹配和源表三种范围。用统计栏的[上一列和下一列](../../desktop/internal/workbench/science_grid_profile_browse.go)按已加载列原始顺序浏览，包含已隐藏列。切换时保留原选区和筛选。R 从存储值计算数值分布，频数先按完整文本计数。可从紧凑条形图进入[频数清单](../../desktop/internal/workbench/science_grid_profile_frequencies.go)，在已加载的类别或 R 返回的前 32 个类别中搜索。标记为截断的文本不能用于生成筛选。超过 100,000 行仅报告范围行数和停止原因。 | 评分全表 8 行均值 16，筛 A 后 4 行均值 4，切回源表仍为 16。数值最多分 5 箱，除末箱外左闭右开，末箱含最大值。常数和相邻双精度数可少于 5 箱。选择区间或类别起草筛选，条件与已有规则取交集，取消后网格不变。已加载范围可从分箱或完整类别[选中匹配单元格](../../desktop/internal/workbench/science_grid_profile_selection.go)，保留排序和筛选。合并项和截断标签不能生成条件。先后切换列与范围，旧答复不得覆盖当前统计。 |
| JB-16 · P0 · 已有 | [逐列缺失检查][missing]。[已加载行质量面板](../../desktop/internal/workbench/science_grid_quality.go)按缺失率从高到低排列各列。在列概览切换到[缺失优先](../../desktop/internal/workbench/science_grid_overview_missing_test.go)也可排序，范围始终标为已加载行，无法统计的列显示横线并放到末尾。默认点击缺失数会选中该列第一个缺失单元格。勾选[全选缺失格](../../desktop/internal/workbench/science_grid_quality_selection_test.go)后，点击缺失数或按回车可以选中该列在已加载行中的所有缺失格，保留筛选和列窗口。如果列被隐藏，只展开命中的那一列。列概览与表内查找也能[定位隐藏列](../../desktop/internal/workbench/science_grid_hidden_jump_test.go)，取消查找后恢复原列和选区。如果改在质量面板选中缺失格，[新选区](../../desktop/internal/workbench/science_grid_quality_find_test.go)会结束查找并只保留目标列。 | 在质量面板按缺失率排序，备注 1/8，blank 8/8，零行显示无分母。点击备注的 1 跳到 case-01。另用 127 行结果验证范围。首批 50 行中有一个 NaN 和一个 NA，全选缺失格只选这两格。选择“仅保留”并确认筛选后得到全部 3 行，包括未加载的第 50 号记录，撤销恢复降序的 127 行。分别验证文字 NA、空格、数值 NaN、SAS 空白和 haven 用户缺失，保留各自语义。即使 SAS 目录没有返回字符长度，空串和仅含普通空格的字符值仍计为缺失，制表符和不换行空格保留。R 数值 NaN 计入缺失，文本“NaN”作为有效值。 |
| JB-17 · P1 · 已有 | [重复记录][duplicates]。R 的[重复组][duplicate-view]默认按源表所有列比较存储值，可改选业务键或限定为全部匹配。排序、行名和显示舍入不参与比较。键列按绝对序号选择，支持跨列页，最多 4096 列。 | 在只显示 1 行和第 3 列的窗口打开 `jb_dup`，首次只发一次整表比较，键为第 1 至 6 列。展开 2 组应见源行 [2, 9, 10] 和 [6, 11]，其中首条记录各保留一次，额外重复 3 条，涉及 5 条。更改键后取消不重算。已加载源行可原地选中，页外行可按源表顺序打开，撤销筛选可恢复原条件和排序。超过 100,000 行或 256 组时停止，绝不显示部分组。 |
| JB-18 · P1 · 已有 | [离群值][outlier]。已加载按当前窗口计算，R 的[全部匹配和源表][column-profile]按各自范围计算。有限值使用 R type 7 四分位数和 1.5 倍四分位距围栏。已加载范围可[一键选中离群单元格](../../desktop/internal/workbench/science_grid_profile_outliers.go)，不改当前筛选。更大范围通过[源行号][source-records]标记与定位，不依据舍入文本或自定义行名猜测。 | 评分 1 至 7 与 100 的 Q1 为 2.75、Q3 为 6.25，围栏为 -2.5 和 11.5，只标出 100。0、1、2、3、6 的上围栏为 6，边界不标记。正负无穷排除，数值 NaN 计缺失。逻辑列没有围栏。另验 20 行源表上下围栏均为 4 时越界 7 行。点击“查看源表行”定位，核对筛选、倒序及冻结后的标记。截断时不显示部分统计或标记，围栏字段不全也不补零。 |
| JB-19 · P1 · 部分 | [常量列][constant]。[已加载行质量面板](../../desktop/internal/workbench/science_grid_quality.go)在已加载页用与缺失计数相同的规则标出全列相同、非缺失值恒定和全缺失。已加载页可以临时隐藏全列相同列和非缺失值恒定列，全缺失列仍显示。这仍只是已加载页，不是全表扫描。 | 已加载三行：fixed 三格都是 3，标为 Entire column 3 / 全列相同 3。blank 三格都缺失，标为 All missing / 全缺失，不是常量。part 有一个非缺失 3，其余缺失，标为 Non-missing constant 3 / 非缺失值恒定 3，不是全列相同。字面 NA 仍是全列相同 NA。数值 NaN 和 SAS 空白计为全缺失。Inf 是全列相同 Inf。A、B、C 不是常量。缺失不计入常量。查询保持 East。Total 保持 3。SourceTotal 保持空。不发送新的表格请求。原表不变。这不是全表扫描，也不是 SAS 行数。已加载页可以临时隐藏全列相同列和非缺失值恒定列，全缺失列仍显示，显示后恢复源列顺序，列偏移 60 会清除隐藏，查询、Total 与 SourceTotal 不变且不发送新的表格请求。 |
| JB-20 · P0 · 已有 | [重名列位置][duplicatecols]。GRID-012–016 的[列清单][ocatalog]按绝对列号区分重名，跨页提示需先读取整表列信息。 | `jb_wide` 搜 `score`，在两个同名项之间用 ↓ 和 ↑ 切换。跳到第 65 列后，三种表头模式下排序都应指向第 65 列。已有规则引用重名列时，命名表的概览跳转受限。刷新时无法核对身份的规则会整组移除并提示。 |
| JB-21 · P2 · 部分 | [仅在可见时定时刷新和暂停][refresh]。GRID-005–007、071 保留[手动刷新与过期保护][otabs]。具名 R 表可在“复制、显示和导出选项”中开启[执行后自动刷新][auto-refresh]，默认关闭。可以单独中断当前读取或关闭自动刷新。当前按执行完成触发，尚无定时轮询。 | 仅当表格可见且 R 空闲时读取，连续执行合并。笔记本批量运行、调试、作业及导出期间不发请求。表达式预览与活动绑定无此选项。核对改列、删表、失败保留旧值与上次成功时间、关闭开关和隐藏页重新显示。 |

## 回归入口

在仓库根目录运行。先配置桌面工具链、带 `jsonlite` 的 R 环境及[配套的 Ark 插件](../../integrations/r/language/README.md)。运行 haven 样例需安装 `haven`。下列命令按 Linux 或 macOS 的适配器路径填写，Windows 可执行文件带 `.exe`。截图仅作为本次测试输出保存在 `.artifacts/grid-viewer`。

```bash
Rscript --vanilla docs/development/openide-jetbrains-grid-demo.R
node --test --test-name-pattern='^(schema |table pins |refreshTable |guarded refresh checks the full schema|column profile|column range|columns at the floating point limits|extreme integers|duplicate (groups|keys)|columnValues|query code quotes|haven (read_sas|value label)|tableDrill|nested frames|variable tree reads bounded positional)' integrations/r/session/session.test.mjs
plugin="$PWD/.artifacts/integrations/r-language/io.github.caovc.r"
OPENIDE_TEST_R_PLUGIN="$plugin" OPENIDE_TEST_ARK_ADAPTER="$plugin/bin/openide-ark-lsp" \
OPENIDE_TEST_R=1 LITHE_VISUAL_OUTPUT_DIR="$PWD/.artifacts/grid-viewer" \
  ./scripts/desktop/desktop-go.sh test -tags 'dev vivahead lithevisual openide_bundled_plugin' -count=1 -v \
  -run '^Test(VisualScienceGrid|ScienceGrid|ScienceQueryValues|ScienceTableGuardedRSession)' ./internal/workbench
```

- **真实 R 会话。** [列跳转测试][catalogtest]核对降序和筛选后的 `case-07` 到 `case-04`，从含第 2 列的窗口跳至第 65 列再返回第 2 列。冻结预览另验全局对象被替换后末行仍是 65008。[选区统计测试][aggtest]验证前四个评分的合计和均值，以及备注中缺失与空串的区别。[会话测试][rtests]覆盖隐藏列元数据、活动和延迟绑定、超限和过期预览。[列统计和查重用例][analysis-test]在 10 行源表中筛选 8 行，降序载入 3 行，核对源表端点 -999 和 999、唯一离群值 100、页外业务键命中的源行 [2, 5, 10]。跳到第 5 行后，撤销应恢复原先的源行 [10, 9, 7]。
- **无头界面。** [查找][findtest]、[按值筛选草稿][keeptest]、[单元格比较][comparetest]使用构造的表页。[色阶用例][scale-test]核对表头开关、截断、极值、翻页与连续滚动。各项 `TestVisualScienceGrid…` 使用模拟数据生成截图，[统计面板][analysis-visual]覆盖亮色英文、暗色中文、窄屏与冻结行列。Linux 上通过这组测试不能确认 macOS 或 Windows 系统快捷键与剪贴板，也没有连接真实 SAS 工作区。
- **宽表边界。** R 的 `schema` 只读列信息，上限 4096 列、4 MiB 元数据。桌面端在记录与列概览[提示超宽表的查询范围](../../desktop/internal/workbench/science_grid_catalog_limit_test.go)，对更宽的表保留当前列页查找。列概览可输入绝对列号（如 `#6508`），按 Enter 或点击跳转才[读取对应列页](../../desktop/internal/workbench/science_grid_catalog_number_test.go)，保留筛选和滚动位置，输入过程中不请求数据。[固定列跳转](../../desktop/internal/workbench/science_grid_projection_jump_test.go)也核对目标字段。若源表在跳转、单条检查或[滚动途中](../../desktop/internal/workbench/science_grid_scroll_remap_test.go)改变了查询列的位置，保留旧页面并要求刷新。手动翻行和翻列时也会[核对排序和筛选字段](../../desktop/internal/workbench/science_grid_paging_guards_test.go)。只在[显式刷新](../../desktop/internal/workbench/science_grid_catalog_remap_test.go)时更新排序和筛选对应的列号。跳转成功后保留查询、排序与视口起点，核对可见列信息，有显式行名时核对重叠记录。匿名行、重复行名或不同查询间发生的外部改动仍需用唯一业务键复核。尤其要在授权 Windows SAS 工作区核对重复排序键与字段格式。

## 后续验证与实机记录

优先补查 JB-04、14–16 的跨窗口记录身份、全结果统计范围与缺失分母。再核对跨列页固定字段、记录详情、批量选择命中及筛选撤销。JB-17–19 的告警需能解释规则、范围和排除值，点击后能回到原始记录。

实测记录每次至少写明产品及完整版本、插件或授权版本、平台和缩放、入口（控制台、断点、Notebook 或数据库）、对象与维度、加载范围、操作、预期和实测值。PyCharm 用 pandas DataFrame 和 NumPy 数组分别验证，DataSpell 核对 R 和 Notebook 入口，DataGrip 用只读结果集核对通用操作。找不到入口时记录具体版本及上下文。数据库写回、提交事务和任意脚本提取器不列入 R / SAS 只读网格的默认需求。

[repo]: https://github.com/JetBrains/intellij-community/tree/40988a74498f5e5dbdd981cf0d52999a7b734eac
[open]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/python/src/com/jetbrains/python/debugger/containerview/PyViewNumericContainerAction.java
[tabs]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/python/src/com/jetbrains/python/debugger/containerview/PyDataView.kt#L79-L165
[slice]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/python/src/com/jetbrains/python/debugger/containerview/PyDataViewerCommunityPanel.kt#L43-L104
[dialog]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/python/src/com/jetbrains/python/debugger/containerview/PyDataViewDialog.kt#L63-L86
[provider]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/python/src/com/jetbrains/python/debugger/containerview/PyDataViewerPanel.kt#L55-L98
[async]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/python/src/com/jetbrains/python/debugger/array/AsyncArrayTableModel.java#L41-L122
[color]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/python/src/com/jetbrains/python/debugger/array/ArrayTableCellRenderer.java#L25-L60
[api]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/python/helpers/pydev/_pydevd_bundle/pydevd_tables.py#L52-L131
[grid]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/grid/README.md
[pin]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/grid/impl/src/run/actions/ColumnPinActions.kt#L17-L85
[columns]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/grid/impl/src/run/actions/ColumnsListAction.kt
[hide]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/grid/impl/src/run/actions/HideOtherColumnsAction.java
[record]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/grid/impl/src/actions/ShowRecordViewAction.kt
[transpose]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/grid/impl/src/run/ui/table/TransposedGridTableModel.java
[find]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/grid/impl/src/run/actions/FindInGridAction.java
[matches]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/grid/impl/src/actions/GridOccurrenceSelectionAction.java
[local]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/grid/impl/src/run/actions/ColumnLocalFilterWithCellAction.kt#L15-L49
[agg]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/grid/impl/src/actions/ShowAggregateViewAction.java
[choose]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/grid/impl/src/run/actions/ChooseAggregatorsAction.java#L143-L185
[diff]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/grid/impl/src/run/actions/CompareCellsAction.java#L40-L66
[pages]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/grid/impl/src/run/actions/ChangePageSizeAction.kt#L20-L66
[extract]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/grid/impl/src/run/actions/ChooseExtractorAction.java
[dump]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/grid/impl/src/dump/ShowDumpDialogGridAction.java
[refresh]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/grid/impl/src/run/actions/GridAutoRefresher.kt#L44-L114
[describe]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/python/helpers/pydev/_pydevd_bundle/tables/pydevd_pandas.py#L122-L147
[checks]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/python/helpers/pydev/_pydevd_bundle/tables/pydevd_pandas.py#L190-L295
[fmt]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/python/helpers/pydev/_pydevd_bundle/tables/pydevd_pandas.py#L334-L364
[missing]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/python/helpers/pydev/_pydevd_bundle/tables/pydevd_pandas.py#L190-L207
[duplicates]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/python/helpers/pydev/_pydevd_bundle/tables/pydevd_pandas.py#L210-L218
[outlier]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/python/helpers/pydev/_pydevd_bundle/tables/pydevd_pandas.py#L221-L256
[constant]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/python/helpers/pydev/_pydevd_bundle/tables/pydevd_pandas.py#L258-L276
[duplicatecols]: https://github.com/JetBrains/intellij-community/blob/40988a74498f5e5dbdd981cf0d52999a7b734eac/python/helpers/pydev/_pydevd_bundle/tables/pydevd_pandas.py#L277-L295
[otabs]: ../../desktop/internal/workbench/science_table_tab.go
[auto-refresh]: ../../desktop/internal/workbench/science_grid_auto_refresh.go
[debug]: ../../desktop/internal/workbench/science_debug.go
[objects]: ../../desktop/internal/workbench/science_objects_view.go
[scroll]: ../../desktop/internal/workbench/science_grid_scroll.go
[overview]: ../../desktop/internal/workbench/science_grid_overview.go
[detail]: ../../desktop/internal/workbench/science_grid_detail.go
[oview]: ../../desktop/internal/workbench/science_grid_view.go
[context]: ../../desktop/internal/workbench/science_grid_context.go
[query]: ../../desktop/internal/workbench/science_query_view.go
[cells]: ../../desktop/internal/workbench/science_grid_cells.go
[profile]: ../../desktop/internal/workbench/science_grid_overview_profile.go
[display-format]: ../../desktop/internal/workbench/science_grid_format.go
[paint]: ../../desktop/internal/workbench/science_grid_paint.go
[header]: ../../desktop/internal/workbench/science_grid_header.go
[export]: ../../desktop/internal/workbench/science_grid_export.go
[preview]: ../../desktop/internal/workbench/science_grid_export_preview.go
[result]: ../../desktop/internal/workbench/science_grid_export_all.go
[profileui]: ../../desktop/internal/workbench/science_grid_overview_stats.go
[pin-test]: ../../desktop/internal/workbench/science_grid_pins_test.go
[pin-proj]: ../../desktop/internal/workbench/science_grid_projection_test.go
[pin-wire]: ../../desktop/internal/datasession/pinned_columns_test.go
[pin-sas]: ../../integrations/sas/tests/Program.cs
[pin-visual]: ../../desktop/internal/workbench/science_grid_pins_visual_test.go
[hide-test]: ../../desktop/internal/workbench/science_grid_hide_test.go
[frozen-selection]: ../../desktop/internal/workbench/science_grid_frozen_selection_test.go
[scale]: ../../desktop/internal/workbench/science_grid_scale.go
[scale-test]: ../../desktop/internal/workbench/science_grid_scale_test.go
[column-profile]: ../../desktop/internal/workbench/science_grid_column_profile.go
[duplicate-view]: ../../desktop/internal/workbench/science_grid_duplicate_groups_view.go
[source-records]: ../../desktop/internal/workbench/science_grid_source_records.go
[analysis-test]: ../../desktop/internal/workbench/science_grid_analysis_test.go
[value-book]: ../../desktop/internal/workbench/science_grid_value_labels_view.go
[analysis-visual]: ../../desktop/internal/workbench/science_grid_analysis_visual_test.go
[session]: ../../integrations/r/session/session.R

[ocatalog]: ../../desktop/internal/workbench/science_grid_catalog.go
[ofind]: ../../desktop/internal/workbench/science_grid_find.go
[okeep]: ../../desktop/internal/workbench/science_grid_keep.go
[oagg]: ../../desktop/internal/workbench/science_grid_aggregate.go
[ocompare]: ../../desktop/internal/workbench/science_grid_compare.go
[catalogtest]: ../../desktop/internal/workbench/science_grid_catalog_test.go
[findtest]: ../../desktop/internal/workbench/science_grid_find_test.go
[keeptest]: ../../desktop/internal/workbench/science_grid_keep_test.go
[aggtest]: ../../desktop/internal/workbench/science_grid_aggregate_test.go
[comparetest]: ../../desktop/internal/workbench/science_grid_compare_test.go
[rtests]: ../../integrations/r/session/session.test.mjs
