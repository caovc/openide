# 数据查看器补充对照 · PyCharm 与 JetBrains 通用表格

要核对两列同名的评分，先用**列概览**查列号和标签。想在保留所有行的情况下找一个值，用**表内查找**。拿到目标记录后，可直接比较两三格文本、统计选区，或用同一列的多个值起草筛选条件。

本页与[数据表 75 项验收清单](openide-grid-gap.md)配合使用。JB 编号记录 JetBrains 视角，重叠项只排一次开发计划。21 项中，**8 项已有、13 项部分实现、0 项缺失**。状态指 OpenIDE 只读网格在下文指定范围内的实现情况，各平台实测另记。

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
| JB-02 · P1 · 部分 | [调试变量入口][open]。新增。已有 [R 调试][debug]和[变量浏览][objects]，需核对暂停帧到数据表的完整联动。 | 函数局部和全局各有同名表。暂停后从局部打开，标题标出帧与对象。切帧、继续后冻结或失效，严禁退回同名全局表。 |
| JB-03 · P1 · 部分 | [切片输入][slice]。GRID-003、021。R 可通过 [View 和对象路径][session]生成预览。已加载页可回退地预览当前窗口里点名的行和列，列之间可以留空；表达式不运行，页外行列被拒绝。已加载页上的列表可以下钻一层，字段来自当前页已有预览，不发送表格请求，也不运行 R 表达式。显式运行一条 R 表达式仍未做。 | 选行 2–4、列 1 和 3，预览三行两列，面包屑返回原筛选与滚动位置。列表第 6 行下钻后仍能看到 id 6。任意 R 表达式须通过显式运行，输入和补全阶段不执行。已加载页上，行 2–4 与列 1、3 预览为三行两列：2/20、字面 NA / 缺失、4 / 原值 1.231。列 2（备注 skip2、skip3、skip4）不是预览列。网格单元格仍把该评分显示为 1.23，存储值保持 1.231。返回把网格滚动从 4 恢复到 36。表达式被拒绝且不执行，输入或补全草稿不会预览。第 65 列、窗口前一行，以及写成 1-3 的列范围都被拒绝。不发送表格或会话请求。查询保持 East，筛选第 31 列等于 A，第 2 列降序，Total 保持 100，SourceTotal 保持空。打开另一张表会清除预览。12×12 转置上限及其测试不变。已加载列表在绝对第 6 行下钻后仍显示 id 6，不发送表格请求，不运行 R 表达式，返回把滚动从 4 恢复到 36。显式运行一条 R 表达式仍未做。这不是 SAS 行数。 |
| JB-04 · P0 · 已有 | [二维异步读取][async]与[分页大小][pages]。GRID-064–071 已有[连续行滚动][scroll]。横向每次替换一个 30 列窗口：贴右缘读下一窗（先 30 再 60），只有真正向左滚动才读上一窗，两窗不拼接。过期或乱序回包不绘制。R 仍预取相邻行，SAS 列窗整段替换并校验重叠。 | 快速反向滚动并跨第 30、60 列，保留首个可见 id。贴右缘到达第 60 列窗口，向左滚回上一窗。请求乱序、断线与重试后无重复、无空洞。记录每次请求的行列、缓存峰值和等待时间，滚动条必须能到达末列 65008。 |
| JB-05 · P1 · 部分 | [固定多列][pin]、[列清单][columns]、[只显示所选列][hide]。GRID-015、016、052 已有[跨页列概览][overview]和固定索引。 | 打开 `jb_wide` 的列概览，点“搜索全部 65 列”。输入“随访”或 `#65`，按 Enter 后第 65 列排在新窗口首列。仍缺固定业务列。隐藏其他列后，视图显示行号，城市（绝对第 32 列）和评分（绝对第 33 列）仍可见，两条备注列不显示。原先固定的第 4 列被释放。复制为 Nanjing/1006、Hangzhou/1005、Suzhou/1004。查询保持 East，第 2 列保持降序，筛选保持第 31 列等于 A，列窗口仍从 30 开始。Total 保持 3，SourceTotal 保持空，不发送表格请求。恢复后回到备注、城市、评分、备注。下一行页仍只显示这两列，城市变为 Nanjing-2。列偏移 60 清除隐藏，单元格为 p61 和 p62。这不是 SAS 行数。 |
| JB-06 · P1 · 部分 | [记录视图][record]。GRID-051 已有[行详情][detail]，可选当前列窗口内的字段并查阅完整单元格。记录检索可按列名和标签点到窗口外的列，但不读取未加载原值。 | 8 行降序表的当前列窗口只有绝对第 2 列 `score`。第 8 行是 `case-1`，该格原值 2008。搜 `score` 列出第 2 列原值 2008，以及未加载的第 65 列。第 65 列保持空白，界面说明该列不在当前列窗口、未读取原值，不得显示成 65008。搜 2008、65008、numeric 或 `case-1` 不命中列。上一条从 `case-1` 到 `case-2`，已加载的 `score` 为 1006。排序、筛选和这 8 行不变。上一条停在首行，下一条停在末行。关闭后回到第 8 行第 2 列，仍是 2008。这不是 SAS 行数。 |
| JB-07 · P2 · 部分 | [转置模型][transpose]。已加载页可临时互换不超过 12×12 的矩形，不发新的表格请求。大于 12×12 的已加载选区被拒绝，页上没有的范围不读取。这不是全表转置。 | 在小选区临时互换行列轴，行名转为标题，复制遵循显示方向并提示范围。再次切换还原。超大矩阵先选范围，不能整个拉到客户端。已加载的 3×2 矩形互换后，列标题变为行名 case-02、case-03，未命名行用绝对行号 7；新行是 city（Nanjing、NA、Suzhou）和 score（1006、缺失、原值 1.231）。复制从已加载选区起笔（行 5–7、列 31–32），并说明这不是源表行数，方向跟随互换后的表。再次切换还原为 Nanjing / 1006、NA / 空、Suzhou / 1.231。13 行选区、非矩形和已加载行全选都被拒绝。只读页上已有单元格，不发新的表格请求。查询保持 East，筛选第 31 列等于 A，第 2 列降序，行偏移 4，列窗口从 30 开始，Total 保持 100，SourceTotal 保持空。两位小数预览仍只作用于原网格单元格。打开另一张表会清除互换。大于 12×12 的已加载选区被拒绝，页外范围不读取。这不是全表转置，也不是 SAS 行数。 |

## 从选区得到答案

| 编号与状态 | 参考及当前实现 | 操作和验收 |
| --- | --- | --- |
| JB-08 · P1 · 部分 | [网格查找][find]与[匹配项选择][matches]。新增[表内查找][ofind]，与 GRID-036 的[全局筛选][oview]分开。 | 聚焦 `jb` 网格后按 ⌘F 或 Ctrl+F，或点放大镜。查“上海”得到 1 / 2，用 Enter / ↓ 和 Shift+Enter / ↑ 在第 5、6 行间循环。Esc 恢复原选区和位置。只选中第 5 行城市格“上海”时，菜单沿用“添加下一处匹配”，第一次落到第 6 行，仍是上海，第二次绕回第 1 行，不选中南京、杭州、北京、成都或武汉。城市和备注同时选中时跳过第 6 行，因为备注不同。缺失格匹配另一处缺失，不匹配字面 NA。macOS 快捷键是 Control+Shift+G，菜单沿用 desktop.command.unselectOccurrence。第一次撤回去掉绕回的第 1 行，留下第 5、6 行；第二次去掉第 6 行，只留第 5 行的上海，原格仍在。撤回缺失格时不选中字面 NA，焦点回到原来的缺失格。表保持 8 行，查询 East、降序和第 2 行南京不变。这不是 SAS 行数。全选命中与添加下一处使用同一比较和顺序：只选中第 5 行城市格“上海”时，一次选中第 5 行、第 6 行，再绕回第 1 行。复制得到三行上海，不选中南京、杭州、北京、成都或武汉。城市和备注同时选中时只留下第 1 行和第 5 行（上海 / 甲），跳过第 6 行。缺失格匹配另一处缺失，复制是两个空字段，不匹配字面 NA。表保持 8 行，查询保持 East，排序保持降序，第 2 行仍是南京。已提交的下一处和撤回没有减弱。菜单沿用 desktop.command.selectAllOccurrences。macOS 快捷键是 Control+Command+G，其他平台是 Control+Alt+Shift+J。没有新生成界面文案。这不是 SAS 行数。 |
| JB-09 · P1 · 部分 | [按所选值建立条件][local]。GRID-023、026、042 的[多值操作][okeep]先打开[条件草稿][query]。 | 同列至少选两格，右键或按 Shift+F10 打开[单元格菜单][context]。选 `jb$note` 第 5、6 格，“仅保留匹配行”应得到一个去重值，应用后保留两行。取消草稿不改表，应用后可移除新增条件。备注列同时选中缺失、上海和字面 NA，且已有第 31 列等于 A 时，草稿为 `(32 note Is one of "上海", "NA" Or 32 note Is missing) And (31 note Equals "A")`，缺失与普通值留在同一组括号里。本地三行掩码在这组括号下命中 2 行；去掉括号、把各子句逐条 AND 后命中 0 行。这不是 SAS 查询行数。已接受的筛选在确认前不变。排除匹配仍只追加一条 not_in。已有 7 条条件时这两条不会追加。字符列的 "NaN"、"NA"、空串和空格仍是字面值。一次撤销发出表格请求，筛选只剩第 31 列等于 "A"。查询保持 East，第 2 列保持降序，行偏移为 0，列窗口仍从 30 开始。已加载页不改写，Total 保持 3，SourceTotal 保持空。取消草稿不会留下这一步撤销。之后的排序变化丢掉这一步。这不是 SAS 行数。 |
| JB-10 · P1 · 已有 | [聚合视图][agg]和[选择计算项][choose]。新增[选区统计][oagg]，与 GRID-060–062 的[整页统计][profile]分开。 | [框选][cells] `jb$score` 前 4 格，底部点 Σ。有效 4、合计 10、均值与中位数 2.5、最小值 1、最大值 4。点击指标复制数值，图钉将单项放到状态栏。跨列选中时切换到 `note`，应有效 3、缺失 1。选区被逐出后旧结果消失。 |
| JB-11 · P1 · 已有 | [两格或三格比较][diff]。新增[比较单元格文本][ocompare]，长值另见 GRID-051 的[详情][detail]。 | 选 `jb$note` 最后两格，点工具栏“…”中的“比较单元格文本”。第 2 行突出 b 和 c。再选三格核对行列号、列名和可用的行名。窄窗上下排布。一格或超过三格时入口停用。关闭保留选区。 |
| JB-12 · P1 · 部分 | [数值着色][color]与[显隐开关][dialog]。新增，已有[选中与缺失样式][paint]。 | 表头开关切换列色阶，图例说明范围、极值和分母。全缺失、常数、无穷分别处理。切换页或筛选时不得暗改色阶范围。深浅色下焦点框、选中色和缺失标记保持可辨。筛到只剩一行的页面时，整列仍得到最小值 -4 和最大值 100；100001 行被截断且没有端点。网格仍不着色。筛选后的页面仍显示最小值 -4 和最大值 100，截断回复不显示端点，也不给单元格着色。 |
| JB-13 · P1 · 部分 | [格式字段][slice]与[后端格式化][fmt]。GRID-017–019 已识别[原始类型和 SAS 格式][header]，缺逐列显示设置。 | 将 `jb_edge$amount` 设为两位小数，前两格均显示 1.23。详情、复制、过滤、排序和导出仍用返回文本 1.231 和 1.234。1.231e1、缺失、.A、字符 NA、POSIXct 时刻和 haven 标签不被改写。恢复默认后再次显示 1.231 和 1.234。列改名后该格式不再套用。这不是 SAS 行数。COMMA12.4 的网格预览把 1.231 和 1.234 显示为 1.2310 和 1.2340。详情、复制、过滤和导出仍用返回文本 1.231 和 1.234，原值不改写。同格式的字符列、POSIXct 列、日期时间格式和 BEST12. 不改写。单独的两位小数操作不变。不发送表格请求。查询保持 East，筛选第 31 列等于 A，第 2 列降序，Total 保持 5，SourceTotal 保持空。PERCENT8.2 把 0.1231、0.1234 和 -0.05 显示为 12.31%、12.34% 和 (5.00%)。PERCENTN8.2 把 -0.05 和 0.2 显示为 -5.00% 和 20.00%。详情、复制、过滤和导出仍保留 0.1231、0.1234 和 -0.05。不发送表格请求。查询保持 East，筛选第 31 列等于 A，第 2 列降序，Total 保持 6，SourceTotal 保持空。TIME8. 的 24:00:00 不变。两位小数和 COMMA12.4 不乘以 100。PERCENT8. 不是预览。DATE9. 把日计数 0 和 730 在网格中显示为 01JAN1960 和 31DEC1961，详情、复制、过滤和导出仍保留原始 0 和 730，24:00:00 不变。不发送表格请求。查询保持 East，第 2 列降序，筛选第 31 列等于 A，Total 保持 8，SourceTotal 保持空。列改名或改为 TIME8. 后不再预览。YYMMDD10.、带标签列和没有 SAS 长度的 DATE9. 列不预览。DOLLAR12.4 把 1234.5 显示为 $1,234.5000，把 -50.25 显示为 ($50.2500)。详情仍是 1234.5，复制和过滤包含 1234.5 与 1234.6，导出含这些文本且没有 $，24:00:00 不变。不发送表格请求。查询保持 East，第 2 列降序，筛选第 31 列等于 A，Total 保持 7，SourceTotal 保持空。两位小数和普通四位小数不添加 $。DOLLARX12.4 只在网格把 1234.5 显示为 $1.234,5000、把 -50.25 显示为 ($50,2500)，千位之间用句点、小数前用逗号。详情、复制、过滤和导出仍保留 1234.5 与 1234.6。普通 DOLLAR 列仍把 1234.5 显示为 $1,234.5000，不用 DOLLARX 分隔符。24:00:00 不变。不发送表格请求。查询保持 East，第 2 列降序，筛选第 31 列等于 A，Total 保持 7，SourceTotal 保持空。EURO12.4 只在网格把 1234.5 显示为 €1,234.5000、把 -50.25 显示为 (€50.2500)。详情、复制、过滤和导出仍保留 1234.5 与 1234.6，导出不含 €。普通 DOLLAR 列仍显示 $1,234.5000，DOLLARX 列仍显示 $1.234,5000。24:00:00 不变。不发送表格请求。查询保持 East，第 2 列降序，筛选第 31 列等于 A，Total 保持 7，SourceTotal 保持空。EUROX12.4 只在网格把 1234.5 显示为 €1.234,5000、把 -50.25 显示为 (€50,2500)，千位之间用句点、小数前用逗号。详情、复制、过滤和导出仍保留 1234.5 与 1234.6。EURO 仍为 €1,234.5000 与 (€50.2500)，DOLLAR 仍为 $1,234.5000 与 ($50.2500)，DOLLARX 仍为 $1.234,5000 与 ($50,2500)。24:00:00 不变。不发送表格请求。查询保持 East，筛选第 31 列等于 A，第 2 列降序，Total 保持 7，SourceTotal 保持空。NLMNY、NLDOLLAR、仅有列标签、haven_labelled 列和没有 SAS 长度的 EURO、EUROX 或 DOLLAR 格式不预览。YYMMDD10. 把日计数 0 和 730 在网格中显示为 1960-01-01 和 1961-12-31，详情、复制、过滤和导出仍保留原始 0 和 730，DATE9 仍为 01JAN1960 和 31DEC1961，24:00:00 不变。不发送表格请求。查询保持 East，第 2 列降序，筛选第 31 列等于 A，Total 保持 8，SourceTotal 保持空。列改名或改为 DATE9.、TIME8. 后不再预览。MMDDYY10. 把日计数 0 和 730 在网格中显示为 01/01/1960 和 12/31/1961，详情、复制、过滤和导出仍保留原始 0 和 730，YYMMDD10 仍为 1960-01-01 和 1961-12-31，DATE9 仍为 01JAN1960 和 31DEC1961，24:00:00 不变。DDMMYY10. 把日计数 0 和 730 在网格中显示为 01/01/1960 和 31/12/1961，同页 MMDDYY10 仍把 730 显示为 12/31/1961，详情、复制、过滤和导出仍保留原始 0 和 730，24:00:00 不变，不发送表格请求，查询保持 East，第 2 列降序，筛选第 31 列等于 A，Total 保持 8，SourceTotal 保持空。DATE11. 把日计数 0 和 730 在网格中显示为 01-JAN-1960 和 31-DEC-1961，同页 MMDDYY10 仍把 730 显示为 12/31/1961，DDMMYY10 仍把 730 显示为 31/12/1961，详情、复制、过滤和导出仍保留原始 730，730.5 保持原样，24:00:00 不变，不发送表格请求，查询保持 East，第 2 列降序，筛选第 31 列等于 A，Total 保持 8，SourceTotal 保持空。MONYY7. 把日计数 730 在网格中显示为 DEC1961，详情、复制、过滤和导出仍保留原始 730，同页 DATE11 仍为 31-DEC-1961，MMDDYY 仍为 12/31/1961，DDMMYY 仍为 31/12/1961。时间、NLDOLLAR、NLMNY、带标签值、小数天和其他日期格式的显示，以及不以单个 0 到 8 小数位结尾的格式仍未做。这不是 SAS 行数。 |
| JB-14 · P0 · 已有 | [提取器选择][extract]与[导出对话框][dump]。GRID-054–059 已有[选区导出][export]和[全部结果][result]。保存前预览选区、已加载或全部匹配的行列数和文件前几行，并明确列名或标签、行名、空串与缺失编码。重复名按绝对列序核对。源或目标改变、取消时不发布半份结果；SAS 无稳定快照时不拼接多次查询。 | 预览文件前几行及实际行列数，明确“选区 / 已加载 / 全部匹配”、列名或标签、行名、空串与缺失编码。按绝对列序核对重复名。源或目标改变、取消时不发布半份结果。SAS 无稳定快照时严禁拼接多次独立查询。 |

### 哪些结论可以从选区得到

- **表内查找**按单元格计数，用忽略大小写的字面子串匹配。它从左到右、逐行检查网格缩略前的返回文本，跳过空缺的字段和界面生成的缺失占位符，行名与表头也不参与。连续滚动时，打开查找栏会暂停自动预取。
- **按值筛选**以同一列返回的完整文本去重，最多 100 个非缺失值，仍受 8 条条件总数和单值 512 个 UTF-16 码元限制。多列、嵌套值或含控制字符的值不能直接生成这类条件。全缺失时可选缺失或非缺失。混选时可用“排除匹配项及缺失值”。即便选择中没有缺失，排除条件也只保留未命中的非缺失行。R 按返回文本匹配值集，SAS 依字段类型构造查询。两种底层值若被格式化为同一文本，无法靠这次选择拆开。
- **选区统计**只对可识别的数值列计算合计、均值、中位数和极值。计算从会话返回的文本解析双精度数，已发生的舍入无法恢复。无穷、无法解析的数值和绝对值达到或超过 2⁵³ 的 `integer64` 计入排除数。R 数值 `NaN` 计缺失，字符 `"NA"`、空串和空格仍计有效。SAS 字符空串及纯普通空格按缺失处理。日期、逻辑、类别和文本只计数，嵌套摘要只报选中数。
- **比较**先核对完整返回文本，区分缺失、空串和字面值。界面按换行位置对齐，突出公共前后缀之间的差异，每格最多显示开头 16 KiB、512 行，长行还会缩略。改动在片段外也会提示文本不同，可复制非缺失普通格的完整返回文本核对。嵌套值仅展示摘要，无法判定对象是否相同。

## 让统计结果可查证

以下指标源于 [pandas 表格检查函数][checks]。点击结果回到网格、筛选、解释分母的行为是 OpenIDE 的设计目标。**不能用滚动缓冲区代替全部结果**。全量操作应在会话侧按已接受的筛选计算，显示范围、进度和取消入口。估计值标出抽样量及算法。此处的字段编号按界面从 1 起算。

| 编号与状态 | 参考及当前实现 | 操作和验收 |
| --- | --- | --- |
| JB-15 · P0 · 已有 | [摘要与分布][describe]。[列统计范围](../../desktop/internal/workbench/science_grid_profile_scope.go)提供已加载（当前窗口里的行）、全部匹配（已生效筛选下的全部命中）和源表（忽略筛选的原表）。换了列或范围之后，旧的列摘要回包会被丢掉，不会盖住新摘要，也不会改网格。频数图选一个类别先预览条件，取消后筛选与网格不变。 | 评分全表 8 行均值 16，筛 A 后为 4 行均值 4，切回源表仍为 16。频数图选一个类别先预览条件，取消不变。旧查询的响应不能覆盖新摘要。 |
| JB-16 · P0 · 已有 | [逐列缺失检查][missing]。[已加载行质量面板](../../desktop/internal/workbench/science_grid_quality.go)按缺失率从高到低排列各列。点击缺失数会选中该列第一个缺失单元格，不改变筛选和列窗口。 | 在质量面板按缺失率排序，备注 1/8，blank 8/8，零行显示无分母。点击备注的 1 跳到 case-01。分别验证文字 NA、空格、数值 NaN、SAS 空白和 haven 用户缺失，保留各自语义。 |
| JB-17 · P1 · 部分 | [重复记录][duplicates]。R 会话已按存储值扫描整表重复组；limit、offset 和排序不缩小扫描，行名不参与比较。打开重复记录时，网格对整表发送一次 duplicateGroups，不带页窗口、limit、offset、排序、查询、筛选或已提交代码。截断回复只显示停止说明，同包中的组列表不展示，也不再发请求。展开一组、跳回原记录和业务键编辑仍未做。 | 扫描 `jb_dup` 全部字段，标出 2 组、3 条额外重复、5 条涉及记录。展开每组时保留首条，列出第 2、9、10 行与第 6、11 行。选业务键后另算，行名、排序和显示舍入不应参与默认比较。一页只有 1 行、全表 11 行时，按评分降序的 duplicateGroups 仍返回完整两组 [2, 9, 10] 与 [6, 11]（2 组、3 条额外、5 条涉及）；100001 行返回 { rows: 100001, truncated: true }，没有组列表。打开重复记录对整表只发一次 duplicateGroups：op 为 duplicateGroups，name 为 jb_dup，stableOnly 为 true，keyColumns 为 [1, 2, 3, 4, 5, 6]，id 为 0。请求不带 limit、offset、sortColumn、descending、code、列窗口、查询或筛选。当前页窗口只有绝对第 3 列时，第 4 列仍留在主键列表里。已加载页保持 11 行中的 1 行，第 3 列降序。面板显示 2 组、3 条额外重复、5 条涉及记录，行为第 2、9、10 行与第 6、11 行，并说明不在当前页上的主键列为 1、2、4、5、6。只含备注的主键 [4] 不会发出，也不显示第 5、6、11 行。100001 行或 514 行的截断回复只显示停止说明，同包中的组列表被丢弃，没有后续请求。已提交的代码不会发出。展开一组、跳回一条记录和业务键编辑仍未做。这不是 SAS 行数。 |
| JB-18 · P1 · 部分 | [离群值][outlier]。[已加载页列摘要](../../desktop/internal/workbench/science_grid_overview_profile.go)对当前摘要里的有限值计算 R type 7 四分位数和 1.5 倍四分位距围栏，并标出严格越出围栏的格子。R 会话对筛选后的全部匹配和未筛选的源列，用 type 7 在每个有限值上计算四分位数和 1.5 倍四分位距围栏；limit、offset 和排序不缩小这次计算。网格仍不显示、也不标记这些会话围栏算出的格子。列摘要仍没有全部匹配或源表的围栏项。 | 评分 1 到 7 与 100 的 Q1 为 2.75、Q3 为 6.25，上围栏为 11.5，只标出 100。数值 6 落在围栏 6 上，不标出。Inf 与 -Inf 的排除数为 2，且不是离群值。NaN 仍是数值缺失。逻辑列没有数值围栏。查询保持 East。Total 保持 8。SourceTotal 保持空。不发送新的表格请求。这不是 SAS 行数。筛选 group 等于 A、limit 为 1 且降序被忽略时，Q1 为 2.75、Q3 为 6.25，围栏为 -2.5 和 11.5，outside 为 1。未筛选的源列共 20 行，Q1 为 4、Q3 为 4，围栏为 4 和 4，outside 为 7。0、1、2、3、6 的上围栏为 6，outside 为 0。Inf 与 -Inf 被排除。NaN 计为缺失。有限值 1 到 5 都在围栏内。逻辑列和带类的 bomb 列没有围栏。quantile.bomb 没有运行，hits 仍为 0。100001 行只返回 { column, rows, truncated }，没有四分位数。code 字段被拒绝，表不变。objectFind、jobStart、jobImport 和 jobRerun 未改。一次 columnProfile 回复在 q1、q3、lowerFence、upperFence 和 outside 都在时，列摘要显示 Q1、Q3、下围栏、上围栏和越界数。缺任一字段则隐藏该行，不补零。截断回复只显示停止说明，不显示 2.75 和 11.5，均值和全部围栏数字都隐藏，且不发送后续请求。单元格仍未按这些围栏标记。直方图仍是已加载页。 |
| JB-19 · P1 · 部分 | [常量列][constant]。[已加载行质量面板](../../desktop/internal/workbench/science_grid_quality.go)在已加载页用与缺失计数相同的规则标出全列相同、非缺失值恒定和全缺失。已加载页可以临时隐藏全列相同列和非缺失值恒定列，全缺失列仍显示。这仍只是已加载页，不是全表扫描。 | 已加载三行：fixed 三格都是 3，标为 Entire column 3 / 全列相同 3。blank 三格都缺失，标为 All missing / 全缺失，不是常量。part 有一个非缺失 3，其余缺失，标为 Non-missing constant 3 / 非缺失值恒定 3，不是全列相同。字面 NA 仍是全列相同 NA。数值 NaN 和 SAS 空白计为全缺失。Inf 是全列相同 Inf。A、B、C 不是常量。缺失不计入常量。查询保持 East。Total 保持 3。SourceTotal 保持空。不发送新的表格请求。原表不变。这不是全表扫描，也不是 SAS 行数。已加载页可以临时隐藏全列相同列和非缺失值恒定列，全缺失列仍显示，显示后恢复源列顺序，列偏移 60 会清除隐藏，查询、Total 与 SourceTotal 不变且不发送新的表格请求。 |
| JB-20 · P0 · 已有 | [重名列位置][duplicatecols]。GRID-012–016 的[列清单][ocatalog]按绝对列号区分重名，跨页提示需先读取整表列信息。 | `jb_wide` 搜 `score`，在两个同名项之间用 ↓ 和 ↑ 切换。跳到第 65 列后，三种表头模式下排序都应指向第 65 列。已有规则引用重名列时，命名表的概览跳转受限。刷新时无法核对身份的规则会整组移除并提示。 |
| JB-21 · P2 · 部分 | [仅在可见时定时刷新和暂停][refresh]。GRID-005–007、071 已有[手动刷新与过期保护][otabs]。 | 仅对可稳定读取的命名表显式启用，默认关闭。隐藏、断连、会话忙、导出或预览表达式时暂停。重新可见只发一次，失败保留上次结果与时间，禁止循环触发活动绑定或自动重跑表达式。 |

## 回归入口

在仓库根目录、已配置桌面工具链和带 `jsonlite` 的 R 环境下运行。截图仅作为本次测试输出保存在 `.artifacts/grid-viewer`。

```bash
Rscript --vanilla docs/development/openide-jetbrains-grid-demo.R
node --test --test-name-pattern='schema' integrations/r/session/session.test.mjs
OPENIDE_TEST_R=1 LITHE_VISUAL_OUTPUT_DIR="$PWD/.artifacts/grid-viewer" \
  ./scripts/desktop/desktop-go.sh test -tags 'dev vivahead lithevisual' -count=1 -v \
  -run '^Test(Visual)?ScienceGrid(Catalog|Find|Keep|Aggregate|Compare)' ./internal/workbench
```

- **真实 R 会话。** [列跳转测试][catalogtest]核对降序和筛选后的 `case-07` 到 `case-04`，从含第 2 列的窗口跳至第 65 列再返回第 2 列。冻结预览另验全局对象被替换后末行仍是 65008。[选区统计测试][aggtest]验证前四个评分的合计和均值，以及备注中缺失与空串的区别。[会话测试][rtests]覆盖隐藏列元数据、活动和延迟绑定、超限和过期预览。
- **无头界面。** [查找][findtest]、[按值筛选草稿][keeptest]、[单元格比较][comparetest]使用构造的表页。各项 `TestVisualScienceGrid…` 使用模拟数据生成截图。Linux 上通过这组测试不能确认 macOS 或 Windows 系统快捷键与剪贴板，也没有连接真实 SAS 工作区。
- **宽表边界。** R 的 `schema` 只读列信息，上限 4096 列、4 MiB 元数据。桌面端对更宽的表保留当前列页查找。跳转成功后保留查询、排序与视口起点，核对可见列信息，有显式行名时核对重叠记录。匿名行、重复行名或不同查询间发生的外部改动仍需用唯一业务键复核。尤其要在授权 Windows SAS 工作区核对重复排序键与字段格式。

## 后续验证与实机记录

优先补查 JB-04、14–16 的跨窗口记录身份、全结果统计范围与缺失分母。再核对固定业务列、记录详情、批量选择命中及筛选撤销。JB-17–19 的告警需能解释规则、范围和排除值，点击后能回到原始记录。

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
[paint]: ../../desktop/internal/workbench/science_grid_paint.go
[header]: ../../desktop/internal/workbench/science_grid_header.go
[export]: ../../desktop/internal/workbench/science_grid_export.go
[result]: ../../desktop/internal/workbench/science_grid_export_all.go
[profileui]: ../../desktop/internal/workbench/science_grid_overview_stats.go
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
