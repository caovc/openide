# OpenIDE 与 SAS Enterprise Guide 的功能差距和验收清单

本文供开发和验收使用。编号保持不变，后续新增需求另编号。先验证一条完整的本机分析流程，再扩展可保存的项目对象、连接和自动化。

- **P0** 覆盖数据正确性、执行边界和用户工作保护。失败时应先修复再交付相关入口。
- **P1** 覆盖可重复分析、迁移和协作。逐项开发，分别记录通过条件。
- **P2** 需要额外服务、许可、部署或产品范围决策。确认环境后再安排。
- **已有** 表示当前分支有对应代码和可操作入口。**部分** 表示表内列出的范围尚有缺口。**待开发** 项的入口均是产品建议。三种状态均不能替代真机验证。

## SAS 布局验收

在本地项目标题栏选择 SAS。左侧上方是项目、下方是逻辑库，右上方是流程和任务，右下方是结果，下方是日志和控制台。用分区图标配置面板，隐藏任务或调整逻辑库位置，切到 R 再切回来。核对 R 的变量、帮助和历史位置不受影响。重开项目应保留手动选择。测试见[布局与会话隔离](../../desktop/internal/workbench/science_profile_test.go)和[面板选择](../../desktop/internal/workbench/science_profile_options_test.go)。

在非 Windows 上验证平台提示和返回 R 操作。Windows 上另需运行真实 SAS，确认从已有 R 会话切换到 SAS 时，取消会保留 R 对象，确认才会结束旧会话。切换布局本身不会连接 COM。

## 对照依据

| 依据 | 能确认的内容 | 边界 |
| --- | --- | --- |
| E1 [公开的 NetflixHistory81.egp](https://github.com/cjdinger/source_control_with_saseg/blob/master/NetflixHistory81.egp) 和 [项目说明](https://github.com/cjdinger/source_control_with_saseg/blob/master/README) | 只读检查该文件的 `project.xml`。版本为 8.1。99 个顶层项目元素中有 2 个流程容器、8 条连接、3 个查询、10 个任务、2 个导入任务、5 个代码任务、20 个日志、11 个 ODS 结果和 1 个备注。项目说明举例使用相对路径组织外部 SAS 程序和 Excel 文件。 | 仅代表这份样例。计数未推断执行顺序、并行调度、运行成功或所有版本的文件规范。未运行样例代码。 |
| E2 [社区维护的 EG 自动化对象参考](https://github.com/cjdinger/sas-eg-powershell/blob/main/SAS_EG_Automation_Reference.md) 和 [PowerShell 示例](https://github.com/cjdinger/sas-eg-powershell/tree/main/powershell-automation) | 对象参考说明 `Project`、`Container`、`Link`、`Query.Validate`、`Task`、`ProjectParameter`、`Log`、`Result` 等接口。示例列出连接配置、提取代码与日志、批量运行程序。 | 文档自述源于脚本 API 帮助 4.2.0.0，示例使用 EG 8.1 的 COM 标识。接口和示例不能确定具体版本的菜单、默认值和可用许可证。 |
| E3 [SAS 与 Git 工作坊](https://github.com/sascommunities/git-workshop/blob/main/exercises/02-connect-sas-to-git-eg.md) | 教程说明了 EG 中管理 Git 连接和使用本机 Git 的步骤。 | 教程中的 Git 配置与 SAS 服务连接用途不同。SAS 服务登录、团队权限和凭证迁移需独立验证。 |
| E4 [EG 自动化示例集](https://github.com/cjdinger/sas-eg-automation) | 提供调度及其他自动化示例。 | 不据此推断 OpenIDE 已支持 Windows 计划任务、COM 自动化或无人值守执行。 |

E1 的样例 SHA-256 为 `ec52951b763763b1f9bbf1684f865ef1df26ddacc107d8bd5f6a698d297e58f3`。本次未能访问 SAS 官方帮助主站。以下操作使用 OpenIDE 中文入口，标明“建议”的操作属于拟议设计。EG 菜单位置、快捷键、拖放语义、默认错误处理和版本差异，需在授权安装中记录版本与截图后再确认。

## 验收环境与数据

1. **本机** 使用有许可的 Windows SAS 9.4，安装 SAS Integration Technologies Client、SAS IOM OLE DB Provider 和 Windows ADO。按 [SAS 集成说明](../../integrations/sas/README.md) 匹配 x86 或 x64，部署 `OpenIDE.Sas.exe`。在「设置 → 数据科学 → SAS」选择它并应用，或清空路径并应用以使用 PATH。语言服务另行安装。OpenIDE 直接使用本机 Workspace COM，验证这条路径无需安装 EG。
2. **无头** 可在 Linux 用测试夹具指定 SAS，检查布局、交互和状态。产品只在 Windows 的 [Providers](../../integrations/runtimes.go) 中列出 SAS 会话。其他平台可按文本打开 `.sas`。无头测试无法证明 COM 注册、授权、系统文件对话框、原生网页预览或真实 SAS 结果。
3. **对照** 仅在有相应版本和许可的 EG 环境中核实菜单与执行差异。需要服务器、调度或发布的项，使用专用测试账号、测试服务和隔离目录。未提供环境时标记“未验证”并记录缺少的条件。
4. **数据** 使用空的新会话和一次性项目目录。确认 `SASHELP.CLASS` 可用，将它复制到 `WORK.DEMO`。以下面数据为准核对分组、过滤和排序。CSV 和临时报告只写到测试目录。禁止覆盖个人项目或生产表。

```sas
data work.demo;
  set sashelp.class;
  label Age='Age in years';
  format Age 8.2;
run;
```

## 项目、连接和程序

| 编号与优先级 | 当前实现与差距 | 入口、操作及预期 | 失败与取消 |
| --- | --- | --- | --- |
| SAS-001 · P0 | 已有。单个本地流程保存为版本 1 JSON，只含步骤名称和代码。[文件处理](../../desktop/internal/workbench/science_sas_flow_files.go) | 本机或无头。流程 → 添加步骤 → 流程另存为 → 打开流程。核对名称、Unicode、换行和顺序。打开时无提交、无新会话。 | 有改动时，新建或打开另一文件应允许取消或放弃。关闭项目时另有保存选项。覆盖确认框出现后，在外部修改目标再确认，保存应失败且保留草稿与磁盘修改。 |
| SAS-002 · P1 | 待开发。E1 有多个流程、备注和外部文件，E2 有项目集合。当前 [流程格式](../../integrations/sasflow/flow.go) 没有这些对象，也未提供 EGP 导入或回写。 | 建议在项目树新建分析项目，添加两个流程、独立备注和相对路径程序。移动整个目录后重新打开，核对引用。若规划 EGP 迁移，先评估公开接口及许可，再提供只读清单和导入预览。 | 缺失引用应逐项提示重新定位。异常、受保护或不支持的项目应列明原因，保持原文件，打开和迁移均不执行代码。 |
| SAS-003 · P0 | 已有。单项目共用一个解释器，本机访问使用当前 Windows 身份。[连接](../../integrations/sas/ComWorkspace.cs) · [信任与会话](../../desktop/internal/workbench/science.go) · [SAS 设置](../screenshots/checks/science-settings-sas-light-default.png) | 本机。控制台选择 SAS，启动后创建 `WORK.DEMO`，再次提交读取同一张表。切换「保持当前面板」并分别复测正常运行和出错。应用新路径不应丢失表。停止并重启后核对新程序路径及原 WORK 对象失效。 | 安全模式取消信任时不启动服务。分别测试找不到程序和 COM 位数不符。会话切换、项目关闭或撤销信任后，旧响应不能继续流程。 |
| SAS-004 · P1 | 待开发。E2 有配置枚举及切换示例。`OpenLocal` 仅创建本机 Workspace，未提供远端服务器配置。本地桥接程序的路径仅控制要启动的可执行文件。 | 建议通过控制台连接管理器新增、测试并选中一个已授权的服务配置。显示当前环境及服务器，再刷新逻辑库。 | 无权限、认证失效、服务不可达应给出重新连接入口。切换前确认对当前会话的影响，不把密钥写入项目、历史或日志，不静默转到本机执行。 |
| SAS-005 · P0 | 部分。Windows 文本语言服务提供补全、悬停、签名、符号、当前文件定义和有限语法诊断。[语言服务](../../integrations/sas/LanguageServer.cs) | 打开 `.sas`，检查函数提示与未闭合引号诊断。选区运行只提交选中代码，完整程序运行可使用 ODS HTML5。 | 单独打开文件不应启动 SAS。宏展开、数据和过程错误应通过本次提交日志确认。缺少语言服务时保留可编辑文本。 |
| SAS-006 · P1 | 部分。E1 和 E3 展示源码与版本管理。现有工作台有 Git，流程中的程序为代码副本。 | 建议让步骤引用项目内的 `.sas` 文件，在现有 Git 视图检查修改，再重新载入并显示即将提交的版本。 | 外部文件变化应提示检查差异，未保存编辑不得被替换。取消后不提交代码、不上传项目数据。 |

## 数据、查询与任务

| 编号与优先级 | 当前实现与差距 | 入口、操作及预期 | 失败与取消 |
| --- | --- | --- | --- |
| SAS-007 · P0 | 已有。[逻辑库树](../../desktop/internal/workbench/science_sas_library_view.go) 读取 [目录](../../integrations/sas/Catalog.cs)。最多 1024 个库、5000 张用户表或视图、100 张 SASHELP 样本表。 | 本机。逻辑库 → 刷新 → 搜索 DEMO → 展开表 → 选择 Age 字段。核对数值类型、标签、长度和格式。双击表名打开数据表，再刷新目录。 | 超出用户表上限时核对截断提示。样本目录查询失败仍应可访问用户库。刷新后不得显示另一张表的列属性。 |
| SAS-008 · P0 | 已有。[表格](../../desktop/internal/workbench/science_query.go) 支持 8 个同时成立的条件和 4 个排序列，可按类型筛选、搜索值清单。见[表格验收清单](openide-grid-gap.md)和[图标对照](openide-science-icons.md)。服务端单页上限 500 行和 100 列，桌面端默认每次取 30 列。[分页与比较](../../integrations/sas/Session.cs) | 本机。打开 DEMO → 筛选与排序，设 Age ≥ 14、Age ≤ 14、Name 包含 R，按 Sex 升序、Name 降序。标准 CLASS 样本的 Name 列应依次为 Carol、Henry、Alfred。再用较大样本测试跨页、空结果和缺失值。 | 非数字比较、重复排序列和无效列号应拒绝查询。清空条件后能重新加载。不要把当前页行数显示成全部结果数。 |
| SAS-009 · P0 | 部分。[查询设计器](../../desktop/internal/workbench/science_sas_tasks_fields.go) 和 [SQL 生成](../../integrations/sascode/query.go) 可选列、筛选、排序、单列分组与单个统计量，支持一张附表、内联接或左联接，使用 1 至 8 对同类型等值键。明细、分组或统计输出可设别名。 | 本机。任务 → 查询设计器。源表选 DEMO，按 Sex 分组求 Height 均值。先留空输出表，核对代码含 `outobs=100`。再指定新的 WORK 表并确认写入，刷新逻辑库核对值。 | 联接键类型不匹配、同名输出列或目标与输入冲突应阻止执行。更换目标后必须重新确认。 |
| SAS-010 · P1 | 部分。查询设计器的[仅验证](../../desktop/internal/workbench/science_sas_tasks_dialog.go)通过 SAS 的 `PROC SQL VALIDATE` 检查生成的 SELECT。验证日志与程序预览分开展示。无服务时保留查询草稿。可独立指定输入 INOBS 和输出 OUTOBS。更改键、别名、行数或目标会清除旧验证和写入确认。[SQL 生成](../../integrations/sascode/query.go)现可发出三张及以上表的 PROC SQL 联接，别名 c–h，连源表最多 8 张；计算列可写加、减、乘、除的数值表达式，也可调用固定函数 SUM、MEAN、COUNT、N、NMISS、UPCASE、LOWCASE、STRIP、SUBSTR、COALESCE、IFN、IFC，以及带括号的搜索 CASE，例如 `(case when (not missing(a.'region'n) and a.'region'n = 'EAST') then a.'amount'n else sum(a.'qty'n, 1) end)`；联接支持非等值运算符 `ne`、`<`、`<=`、`>`、`>=`；WHERE 与 ON 可按顺序写 OR，也可发出括号分组，例如 `(A and B) or (C and D)`，绑定不依赖 PROC SQL 的 AND 先于 OR。一组可以只含谓词，或只含一层子组，从而发出 `((A or B) and (C or D)) or (E and F)`；每一层都加括号，原有一层分组的 SQL 不变。子组可以再含一层谓词组；WHERE，以及第一张联接表和后续表的 ON，都会发出 `(((A or B) and (C or D)) or (E and F))`，每一层都加括号，这一层以及 `((A or B) and (C or D)) or (E and F)` 的 SQL 不变。子组还可以再含一层谓词组；WHERE 与两处 ON 都会发出 `((((A or B) and (C or D)) or (E and F)))`，每一层都加括号，这一层以及更浅分组的 SQL 不变。子组还可以再含一层谓词组；WHERE 与两处 ON 都会发出 `(((((A or B) and (C or D)) or (E and F))))`，每一层都加括号。再深一层仍被拒绝，Build 与 BuildValidation 不写出 SQL。见[高级查询测试](../../integrations/sascode/query_advanced_test.go)。查询设计器仍不能录入这些函数、搜索 CASE 和这些嵌套分组。Windows SAS 9.4 复测仍未标记通过。 | 先完成本地检查，在可信项目点「仅验证」。核对 SELECT 和日志，确认没有创建或覆盖目标表。故意引用不存在的列，修正后重新验证。再改联接检查旧日志是否消失。 | 空日志或本地检查不能视为服务端通过。查询设计器仍不能录入这些函数、搜索 CASE 和这些嵌套分组。比 `(((((A or B) and (C or D)) or (E and F))))` 再深一层仍被拒绝，Build 与 BuildValidation 不写出 SQL。界面和协议已用夹具验证，Windows SAS 9.4 复测仍未标记通过。 |
| SAS-011 · P0 | 已有。[任务目录](../../desktop/internal/workbench/science_sas_tasks.go) 提供排序、表属性、汇总、频数、直方图与条形图等图形、相关分析、线性回归、查询及 CSV 导入导出。[程序生成](../../integrations/sascode/task.go) | 本机。任务 → 汇总统计，按 Sex 汇总 Height。图形选散点图，配置 Height 与 Weight。核对代码预览、复制、加入流程和直接运行的源代码一致，加入流程不运行。 | 数值角色选择字符列、回归因变量兼作自变量或重复列时禁用执行。缺少过程许可时保留日志和代码，不宣告成功。 |
| SAS-012 · P1 | 待开发。E1 和 E2 将查询、任务、生成代码和输出作为可关联对象。当前将生成代码加入流程后只能编辑程序文本。 | 建议双击查询或任务节点还原数据源、列角色、联接和输出设置。修改一项后比较生成代码差异，再另存并重开。 | 数据源列改名或类型改变时提示重新绑定。手工编辑过的代码保留独立版本，取消重新生成不得丢失修改。 |

## 流程、诊断与结果

| 编号与优先级 | 当前实现与差距 | 入口、操作及预期 | 失败与取消 |
| --- | --- | --- | --- |
| SAS-013 · P0 | 已有。[流程视图](../../desktop/internal/workbench/science_sas_flow_view.go) 与 [运行控制](../../desktop/internal/workbench/science_sas_flow.go) 共用串行顺序。上限 256 步、每步代码 4 MiB、文件 16 MiB。 | 本机或无头。加入两个同名步骤、一个汇总和一个绘图。切换流程图与列表，拖动末项到首位，再用 Alt 加方向键移动。双击或 Enter 编辑。放大面板检查所选代码，宽屏预览上限 4 KiB。 | 检查其他步骤相对顺序和选中项。窄面板可滚动到末项。运行中禁止重排和编辑。超限阻止保存并保留草稿。 |
| SAS-014 · P0 | 已有。[Sequence](../../integrations/sasflow/flow.go) 每次仅一个在途请求。支持运行步骤、从此处运行、全部运行、当前步骤完成后停止。 | 本机。第一步创建 DEMO，第二步访问不存在的 WORK 表，第三步生成汇总。运行全部，等待第二步失败。点击失败定位及查看步骤日志，再修正并从第二步运行。 | 第三步被跳过。停止只阻止后续步骤。已执行的 SAS 副作用不会回滚。撤销信任或重启会话后不得重放旧请求。 |
| SAS-015 · P1 | 部分。E1 有显式连接，E2 的 `Link` 描述依赖。[调度](../../integrations/sasflow/schedule.go)只把显式先决边当作依赖：每次在就绪步骤中取最小步骤下标，所以两个任务依赖同一输入时保持下标顺序，链接的书写顺序不改变结果；没有链接时仍按版本 1 的下标顺序，失败也不构成先决条件。[调度测试](../../integrations/sasflow/schedule_test.go)拒绝循环和悬空边；先决步骤失败时只把本次已排队的下游标为受阻，未入队的步骤保持就绪，没有这条依赖的后续步骤继续运行。工作台[运行控制](../../desktop/internal/workbench/science_sas_flow.go)在有链接时按调度顺序运行，没有链接时按文件顺序运行；从此处运行不会停掉不依赖失败步骤的后续步骤。[流程运行测试](../../desktop/internal/workbench/science_sas_flow_test.go)中 TaskA 失败后 TaskB 仍完成，只跳过已排队的下游 Output。现有流程界面可为当前步骤选择一个前置步骤或无，保存后重新打开能读回该链接；会形成循环的选择被拒绝并保留原链接，见[前置步骤测试](../../desktop/internal/workbench/science_sas_flow_test.go)。一条链接可以只在前置步骤失败后运行：JSON 字段 `when` 为 `failed`，缺省省略，仍表示成功后运行。[调度测试](../../integrations/sasflow/schedule_test.go)里，前置失败时会接着运行失败分支，成功分支及它的下游标为先决失败且原因是该前置步骤；前置成功时会接着运行成功分支，失败分支及它的下游标为未进入且原因是该前置步骤。被选中的分支自己失败时，只阻断该分支的下游。停止不会把已跳过的步骤改成未进入。运行前列出的受影响节点仍包含两条分支。同一对步骤不能有两条链接。流程界面在已有前置步骤时可以选择失败：选中失败把这条链接的 `when` 写成 `failed`，清除该选择则省略 `when`，链接仍只在前置步骤成功后运行。没有前置步骤时不写出 `when`。更换前置步骤会保留已选的 `when`，版本 1 文件仍可打开。见[失败条件测试](../../desktop/internal/workbench/science_sas_flow_test.go)。按文件区间、且区间不等于受影响闭包时，工作台仍把每条链接当成成功后继续。[调度测试](../../integrations/sasflow/schedule_test.go)里，互斥的成功分支和失败分支可以汇合到同一步：决策失败后只跑失败分支，该分支成功后汇合步骤及其下游会运行；决策成功后只跑成功分支，该分支成功后同一个汇合步骤会运行。未进入的分支不挡住汇合。被选中的分支自己失败时，汇合步骤及其下游仍标为先决失败，原因是这一步。两条都省略 `when` 的入边仍要都成功，其中一条失败会挡住汇合，没有这条依赖的同级步骤继续运行。只从失败结果连出的两条边，在决策成功时不会把汇合步骤跑起来。版本 1 文件仍可打开。并行、流程图画布，以及在界面中连接输入、任务和输出仍缺。 | 选中一步，在前置步骤中选择另一已有步骤或无，保存后重新打开，核对这条链接仍在。再选择会成环的步骤，界面拒绝并保留原链接。有前置步骤时选择失败，保存后重新打开，核对 `when` 为 `failed`；清除该选择后文件省略 `when`，步骤仍只在成功后运行。版本 1 的无链接文件仍可打开。建议仍在流程中连接源表、任务和输出，并创建两个依赖同一输入的任务。调度可以在运行前列出受影响的节点。流程图画布尚未提供。调度文件里把一条链接的 `when` 写成 `failed` 时，前置失败只运行该分支，前置成功只运行省略 `when` 的分支。两条互斥分支都连到同一步时，被选中的分支成功结束后该步及其下游会运行；被选中的分支失败则该步不运行。 | 循环和悬空依赖在调度与保存时拒绝；流程界面选择循环前置步骤时同样拒绝并保留原链接。先决步骤失败只阻断已排队的下游，并标明受阻原因。从此处运行时，不依赖该失败的后续步骤仍会完成。界面选择失败会写入 `when` 为 `failed`，清除后省略 `when`。被选中的分支失败时，汇合步骤不运行。并行仍缺。只有服务端提供隔离与资源调度后才考虑并行。 |
| SAS-016 · P0 | 已有。[结果历史](../../desktop/internal/workbench/science_sas_results.go) 按提交关联源代码、文本、日志和 HTML。最多 30 条，文本预算 8 MiB，最新一条即使超限也保留。 | 本机，或用无头夹具模拟响应。连续提交相同程序，故意让其中一次失败。打开对应步骤日志，再在“结果”切换提交历史、代码和文本输出。核对查看操作没有重复提交。 | 同名步骤不能串用日志。历史淘汰后隐藏失效链接。用 [长日志场景](../../integrations/sas/tests/com.mjs) 验证日志和 Listing 各截取前 100 万个 UTF-16 代码单元后，尾部错误仍使本次失败。 |
| SAS-017 · P1 | 部分。本机支持 Listing、PNG 和可选 [ODS HTML5](../../integrations/sas/OdsHtml.cs)。E2 还列出 PDF、RTF 和 SAS 报告等结果格式。 | 本机。结果 → 为完整程序生成 ODS HTML5 报表。运行打印和绘图过程，核对内嵌图、PNG 与文本。建议增加可选格式、样式和持久导出。 | ODS 打开失败时不得执行用户程序。关闭失败保留日志，不自动重试。会话停止后旧 HTML 失效，不能把临时路径当作已导出的报告。 |
| SAS-018 · P1 | 部分。日志支持错误、警告、说明筛选和搜索，会话内可跨运行检索。勾选的多条保留记录按历史顺序一次导出，最新在前，同名步骤仍分开。[多记录导出](../../desktop/internal/workbench/science_sas_results_test.go)写出两条勾选日志，写入失败后记录仍在。历史仍只留在本次会话。截断会提示。源码已变化时不跳转，打开源码行仍不能跳到流程外的编辑器文件。清除前询问范围。切换所选记录时清除 revealLine。E1 存在项目日志及备注，E2 提供日志另存。 | 建议增加跨运行的项目日志，按流程、步骤和运行编号检索。跳到匹配版本的代码。勾选的多条记录一次导出，最新在前。 | 日志截断显式提示，源码已变化时避免跳到错误行。清除前确认范围。写入失败时勾选记录仍留在内存。 |

## 传输、参数和自动化

| 编号与优先级 | 当前实现与差距 | 入口、操作及预期 | 失败与取消 |
| --- | --- | --- | --- |
| SAS-019 · P0 | 部分。[任务对话框](../../desktop/internal/workbench/science_sas_tasks_dialog.go) 生成 CSV 导入导出程序。[表格导出](../../desktop/internal/workbench/science_grid_export.go) 处理本地选择。[全部结果](../../desktop/internal/workbench/science_grid_export_all.go)仅在能单次读完时可用，上限 500 行、100 列，跨次查询无稳定行标识。E1 另含 Excel 外部源。 | 本机。任务 → 导出 CSV，选择测试文件，再导入到不同的 WORK 表。比较列名、行数、中文、引号和缺失值。另用表格仅导出所选行，核对范围。 | 未确认创建或覆盖目标前不得运行写入任务。取消文件选择时不写盘。手写或重新打开的流程仅保存代码，执行前需复核实际路径和覆盖语句。 |
| SAS-020 · P1 | 待开发。尚无 Excel 工作表选择及字段映射向导。E2 的 `Data.SaveAsDataset` 提及服务器和目标库。 | 建议在导入预览中选择工作表、标题行、编码和列类型，展示转换样例。另提供复制到指定逻辑库的目标确认。 | 驱动缺失、日期格式不兼容、字符截断和目标只读时标明具体列或目标。取消不得修改原文件。 |
| SAS-021 · P1 | 待开发。E2 有项目参数及默认值。当前流程不保存参数定义。 | 建议在流程运行前编辑必填日期、数值和枚举参数，展示生效范围，再用两组值运行并核对输出。 | 缺失、类型不符或取消时不提交。敏感值不写入流程文件、预览或历史。 |
| SAS-022 · P2 | 待开发。E2、E4 展示脚本自动化。现有 [Agent 工具](../../desktop/internal/workbench/science_agent.go) 受工作区信任、逐次批准和会话忙状态约束。 | 建议先实现只读流程清单和受控批运行，明确输入版本、输出目录、退出状态和运行记录。计划任务需单独配置允许执行的账号、时段和最大运行时长。 | 未授权、运行冲突或取消时不新建作业。失败提供节点、退出状态与日志。不得借自动化跳过信任、覆盖确认或对外发布审批。 |
| SAS-023 · P2 | 待开发。E2 列出 `StoredProcess`、`Cube`、`InformationMapCollection` 和 `PublishAction`。当前 [服务协议](../../integrations/sas/Session.cs) 没有对应请求。 | 建议先核对用户部署及许可，再分别验证浏览授权元数据、传参运行存储过程和预览待发布文件。每项独立记录可用性。 | 资源不可见、账号无权或预览失效时明确原因。发布前确认接收范围和具体内容。取消或没有明确授权时，不向外部渠道发送文件。 |

## 回归入口与交付记录

- 在仓库根按 [构建说明](../../integrations/sas/README.md) 准备依赖。服务端替身测试用 `dotnet run --project integrations/sas/tests -c Release`，语言服务用 `node --test integrations/sas/tests/lsp.test.mjs`。前者只证明可控 Workspace 的行为。
- Windows 本机打包并满足以上 SAS 条件后执行 `node integrations/sas/tests/com.mjs`。该用例访问授权环境并在新会话的 WORK 中创建测试数据。还需手工检查信任提示、模态框、拖放、保存冲突和原生 HTML 显示。
- 桌面回归可用 `LITHE_VISUAL_OUTPUT_DIR="$PWD/.artifacts/sas-check" ./scripts/desktop/desktop-go.sh test -count=1 -tags 'dev vivahead lithevisual' -run 'SAS' ./internal/workbench`。检查中英文、深浅色、窄面板与放大后的实际截图。跳过的用例单列。
- 每项记录编号、提交、平台与位数、SAS 版本、许可与组件、输入数据、执行顺序、观察结果、对照证据及清理结果。记录“通过”“失败”“未验证”或“不适用”，附原因和复现路径。报告中只使用脱敏数据。
