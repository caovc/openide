# 数据查看器补充对照 · PyCharm 与 JetBrains 通用表格

数据科学工作中最值得补的三件事是 **确认一条记录的身份、直接解释一组选中值、从异常统计回到原始记录**。例如，连续滚到表底之后仍应能核对患者编号，选中测量值就能看到有效数和均值，发现重复时可以跳到原行及其副本。

本页与[数据表 75 项验收清单](openide-grid-gap.md)配合使用。JB 编号记录 JetBrains 视角，每项列出已有 GRID 编号或注明“新增”，重叠项只排一次开发计划。优先级按数据正确性和 R 工作频率排列。状态描述 OpenIDE，交互和验收列是后续产品目标，均适用于只读网格。

21 项对照中，1 项已有、12 项部分实现、8 项缺失。与主清单交叉的条目不能简单相加，也不代表项目完成度。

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

以下图片来自 OpenIDE 的 Linux 无头工作台测试，使用模拟数据。图中显示的功能和后续目标分列记录。

| 当前界面 | 现在可以核对什么 | 下一步 |
| --- | --- | --- |
| [列概览与标签](../screenshots/checks/science-grid-overview-light-zh-Hans.png) | 序号列表图标打开列概览，旁边分栏图标打开行详情。可查当前列页的字段名、标签及类型。 | JB-05、06、20 跨列页定位、固定字段和重名提示。 |
| [连续滚动](../screenshots/checks/science-grid-scroll-light-en.png) | 底部显示已加载第 1 到 200 行、匹配 10000 行。列窗口只含第 1 到 5 列，总计 32 列。 | JB-04、15 按需横向取列和独立的全结果摘要。 |
| [矩形选区](../screenshots/checks/science-grid-range-dark-zh-Hans.png) | 从第 2 行选到第 6 行，覆盖 3 列。状态栏显示 5 × 3。 | JB-10、11 在保留范围提示的同时，提供按列汇总和少量值的差异比较。 |

## 先用一份小数据核对

在仓库根目录用基础 R 运行[样例](openide-jetbrains-grid-demo.R)。脚本先用断言核对期望值。下表列出的新操作在进入对应开发阶段后复测。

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
| JB-03 · P1 · 部分 | [切片输入][slice]。GRID-003、021。R 可通过 [View 和对象路径][session]生成预览，表内缺少可回退的切片栏。 | 选行 2–4、列 1 和 3，预览三行两列，面包屑返回原筛选与滚动位置。列表第 6 行下钻后仍能看到 id 6。任意 R 表达式须通过显式运行，输入和补全阶段不执行。 |
| JB-04 · P0 · 部分 | [二维异步读取][async]与[分页大小][pages]。GRID-064–071 已有[连续行滚动][scroll]。R 预取相邻行，SAS 单次替换窗口并校验重叠内容。横向仍需切列窗口。 | 快速反向滚动并跨第 30、60 列，保留首个可见 id。请求乱序、断线与重试后无重复、无空洞。记录每次请求的行列、缓存峰值和等待时间，滚动条必须能到达末列 65008。 |
| JB-05 · P1 · 部分 | [固定多列][pin]、[列清单][columns]、[只显示所选列][hide]。GRID-015、016、052 现有[列概览][overview]和固定索引。 | 搜标签“随访”定位第 65 列，同时固定第 1、2 列。可隐藏其余、恢复原顺序。窄屏保证至少一个可滚动字段。取消固定、重置和切表不能串用列状态。 |
| JB-06 · P1 · 部分 | [记录视图][record]。GRID-051 已有[行详情][detail]，可选当前列窗口内的字段并查阅完整单元格，缺跨列窗口的记录检索。 | 选中第 8 行打开右侧记录详情，分行展示列名、标签、类型和原值。搜 `score` 得到两个带列序号的字段，上一条和下一条遵循当前排序，关闭后回原格。 |
| JB-07 · P2 · 缺失 | [转置模型][transpose]。新增。 | 在小选区临时互换行列轴，行名转为标题，复制遵循显示方向并提示范围。再次切换还原。超大矩阵先选范围，不能整个拉到客户端。 |

## 从选区得到答案

| 编号与状态 | 参考及当前实现 | 操作和验收 |
| --- | --- | --- |
| JB-08 · P1 · 缺失 | [网格查找][find]与[匹配项选择][matches]。新增，区别于 GRID-036 的[全局筛选][oview]。 | 查“上海”，显示第 1/2 处，前后跳转到第 5、6 行，8 行仍在。可追加下一个命中、撤销上个、选全部命中。明确区分已加载区与全部结果。Esc 恢复原光标，查找不改变筛选。 |
| JB-09 · P1 · 部分 | [按所选值建立本地条件][local]。GRID-023、026、042 已有[单值菜单][context]和[取值多选][query]。 | 在同一列选两个不同类别，右键“仅保留所选值”或“排除所选值”。预览去重后的值和缺失条件。不同列禁用并说明原因。明确本地范围或会话全结果，撤销恢复原有条件。 |
| JB-10 · P1 · 缺失 | [聚合视图][agg]和[选择计算项][choose]。新增，当前[选区][cells]与[列统计][profile]独立。 | 选评分前 4 格，状态栏应显示有效 4、合计 10、均值 2.5。切换展示中位数、最小值、最大值、缺失数，单击复制指标。选中混合类型按列拆分，跳过值须显示原因。选区被逐出时立即清空旧结果。 |
| JB-11 · P1 · 缺失 | [两格或三格比较][diff]。新增，GRID-051 已有[完整值查看][detail]。 | 选备注最后两格打开并排差异，标出第 2 行的 b 和 c。再加第三格，标题写明行名、列名与位置。单格、四格及以上禁用。相同显示精度的值仍可比较原始文本，截短预览不得判为相等。 |
| JB-12 · P1 · 缺失 | [数值着色][color]与[显隐开关][dialog]。新增，已有[选中与缺失样式][paint]。 | 表头开关切换列色阶，图例说明范围、极值和分母。全缺失、常数、无穷分别处理。切换页或筛选时不得暗改色阶范围。深浅色下焦点框、选中色和缺失标记保持可辨。 |
| JB-13 · P1 · 部分 | [格式字段][slice]与[后端格式化][fmt]。GRID-017–019 已识别[原始类型和 SAS 格式][header]，缺逐列显示设置。 | 将 `jb_edge$amount` 设为两位小数，前两格均显示 1.23。详情、排序、过滤、导出原值仍区分 1.231 和 1.234。另验科学计数、时区、haven 标签和 SAS 特殊缺失。提供恢复默认。 |
| JB-14 · P0 · 部分 | [提取器选择][extract]与[导出对话框][dump]。GRID-054–059 已有[选区导出][export]和[全部结果][result]。 | 预览文件前几行及实际行列数，明确“选区 / 已加载 / 全部匹配”、列名或标签、行名、空串与缺失编码。按绝对列序核对重复名。源或目标改变、取消时不发布半份结果。SAS 无稳定快照时严禁拼接多次独立查询。 |

## 让统计结果可查证

以下指标源于 [pandas 表格检查函数][checks]。点击结果回到网格、筛选、解释分母的行为是 OpenIDE 的设计目标。**不能用滚动缓冲区代替全部结果**。全量操作应在会话侧按已接受的筛选计算，显示范围、进度和取消入口。估计值标出抽样量及算法。此处的字段编号按界面从 1 起算。

| 编号与状态 | 参考及当前实现 | 操作和验收 |
| --- | --- | --- |
| JB-15 · P0 · 部分 | [摘要与分布][describe]。GRID-060–063 已有[本页或已加载区域统计][profileui]。 | 同时提供已加载、全部匹配、源表三个范围。评分全表 8 行均值 16，筛 A 后为 4 行均值 4，切回源表仍为 16。频数图选一个类别先预览条件，取消不变。旧查询的响应不能覆盖新摘要。 |
| JB-16 · P0 · 部分 | [逐列缺失检查][missing]。GRID-017、061 有单列计数。 | 在质量面板按缺失率排序，备注 1/8，blank 8/8，零行显示无分母。点击备注的 1 跳到 case-01。分别验证文字 NA、空格、数值 NaN、SAS 空白和 haven 用户缺失，保留各自语义。 |
| JB-17 · P1 · 缺失 | [重复记录][duplicates]。新增。 | 扫描 `jb_dup` 全部字段，标出 2 组、3 条额外重复、5 条涉及记录。展开每组时保留首条，列出第 2、9、10 行与第 6、11 行。选业务键后另算，行名、排序和显示舍入不应参与默认比较。 |
| JB-18 · P1 · 缺失 | [离群值][outlier]。新增。 | 对有限实数显示 Q1、Q3、1.5 倍四分位距围栏。按 R type 7，评分的 Q1=2.75、Q3=6.25，上界 11.5，仅 100 越界。边界样本 6 等于上界，不能标红。记录剔除数，逻辑列不作数值诊断。 |
| JB-19 · P1 · 缺失 | [常量列][constant]。新增。 | 全表扫描时标出 fixed 为常量 3、blank 为全缺失。列只有一个非缺失值且另含 NA 时区分“非缺失值恒定”和“全列相同”。解释是否计入缺失，允许临时隐藏，不能修改原表。 |
| JB-20 · P0 · 部分 | [重名列位置][duplicatecols]。GRID-012–016 已有[绝对列号][overview]，缺跨列页集中提示。 | 在列概览标出 `score` 的第 2 和 65 列，跳转时展示各自标签。切换列名、标签、二者并列三种显示方式后，对随访列排序不得作用到基线列。刷新后序号变化须提示重新确认。 |
| JB-21 · P2 · 部分 | [仅在可见时定时刷新和暂停][refresh]。GRID-005–007、071 已有[手动刷新与过期保护][otabs]。 | 仅对可稳定读取的命名表显式启用，默认关闭。隐藏、断连、会话忙、导出或预览表达式时暂停。重新可见只发一次，失败保留上次结果与时间，禁止循环触发活动绑定或自动重跑表达式。 |

## 建议开发顺序与实机记录

1. **先保护记录身份与统计范围。** 合并 JB-04、14、15、16、20 与 GRID-006、058、063。保留会话、源版本、筛选排序、原始列序和可核对的行标识。独立查询只有排序键、且键可重复时，无法保证两批是相同记录。先验证 R 命名表与冻结预览，再用 Windows SAS 的重复键和同值边界列对照。
2. **优先缩短高频查数路径。** 先做 JB-05、08、10、11，实现固定 ID、查找不删行、选中即汇总、比较两格。随后做 JB-06、09、13，让记录详情、筛选与原值复制共用同一来源。保留现有键位，焦点在编辑器或控制台时不能被表格截获。
3. **再加质量面板和显示增强。** JB-17–19 的每条告警须能解释规则、范围和排除值，点击回原始记录。JB-12 着色不得替代数值。调试切片、转置和自动刷新单独复测信任与大对象开销。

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
