# OpenIDE 数据科学图标对照表

每个编号标记一个用途，替换图形时保留原编号。可在本页搜索功能名、编号或图标名。macOS 预览包中的 `OpenIDE-Icons.html` 还支持离线组合搜索，输入 `SAS 日期` 可以同时找到日期和日期时间。

**按类型查找**　[R 数据类型与对象](#r-数据类型与对象) · [SAS 类型、格式与目录对象](#sas-数据类型格式与目录对象) · [共用列类型](#r-对象与-rsas-共用的列类型) · [脚本与文件](#脚本项目和数据文件)

**按界面查找**　[侧栏](#侧栏与停靠区) · [变量](#变量树与对象操作) · [数据表](#r-与-sas-共用数据表) · [包与帮助](#r-包管理renv-与帮助) · [控制台与历史](#会话控制台与命令历史) · [调试](#r-调试工具栏) · [图表与查看器](#图表和-html-查看器) · [SAS 数据源与任务](#sas-数据源和任务) · [SAS 流程与结果](#sas-流程结果和日志)

## 先看截图里的四处入口

| 位置 | 编号 | 现在的图形 | 使用方式 |
| --- | --- | --- | --- |
| 变量名前 | OBJ-01 | 带表头的网格 `Sheet` | 识别数据框。点击行选中，双击打开。 |
| 搜索框右侧 | OBJ-02 | 漏斗 `Filter` | 开关“仅显示表格”，再次点击恢复。 |
| 变量行末 | OBJ-03 | 眼睛 `Eye` | 在工作台查看该对象。 |
| 面板标题栏 | OBJ-04 | 历史时钟 `History` | 重新打开最近的数据表。没有可恢复的表时隐藏。 |

**反馈示例**　“把 OBJ-02 换成带表格的漏斗，保留 GRID-04 的普通漏斗。”如果希望跨入口统一，可指明“同步修改 OBJ-01、GRID-01、TYPE-09、SAS-04”。同一形状可用于多个入口，编号能把它们区分开。

R 控制台使用 OpenIDE 绘制的[椭圆弧与 R 字标](../../desktop/internal/icons/r_console.go)。其他工作台图标取自应用使用的 Lucide 矢量路径（`icons.*`），文件图标取自 OpenIDE 的浅色和深色主题图形（`fileicons.*`）。实际尺寸、颜色、选中态和省略方式请看[工作台截图](openide-ui-checks.md)。

## 侧栏与停靠区

![预览](../screenshots/science-icons/nav.svg)

| 编号 | 功能 | 图标 | 交互与状态 |
| --- | --- | --- | --- |
| NAV-01 | R 控制台 | `RConsole` | 进入 R 交互会话。侧栏和数据科学菜单使用同一个 R 标识，系统终端另有独立入口。 |
| NAV-02 | SAS 日志 | `ScrollText` | SAS 布局提供独立日志，可按级别筛选。R 的消息、警告和错误直接显示在 R 控制台。 |
| NAV-03 | R 历史 | `History` | 打开 R 命令历史面板，可先预览再决定是否执行。 |
| NAV-04 | R 变量 | `Variable` | 查看当前会话中的对象，按名称或类型搜索。 |
| NAV-05 | R 包管理 | `Package` | 列出已安装的包，可加载、更新、管理项目环境。 |
| NAV-06 | 图表 | `ChartLine` | 浏览绘图历史，查看、缩放或导出。 |
| NAV-07 | 网页查看器 | `AppWindow` | 在 IDE 内查看 HTML 小组件。外部浏览器另有跳转按钮。 |
| NAV-08 | R 帮助 | `BookOpen` | 查阅函数或包的文档。 |
| NAV-09 | SAS 数据源 | `Database` | 切换到 SAS 后，变量入口显示服务器、逻辑库和数据集。 |
| NAV-10 | SAS 任务 | `ListChecks` | 在 SAS 工作区和流程共用右上停靠区，提供查询、统计和导入导出任务。 |
| NAV-11 | SAS 结果 | `FileChartColumn` | 查看提交结果、源程序、报告或日志。 |
| NAV-12 | SAS 流程 | `Workflow` | 在 SAS 工作区右上方管理和运行步骤。 |
| NAV-13 | 最大化 | `Maximize2` | 扩大当前面板。窄栏时移入面板菜单。 |
| NAV-14 | 还原 | `Minimize2` | 恢复原有停靠布局。 |
| NAV-15 | 面板选项 | `Ellipsis` | 打开面板菜单，可调整停靠位置。窄栏额外收纳快捷操作。 |
| NAV-16 | 选择布局面板 | `PanelsTopLeft` | 点击标题栏 R / SAS 旁的分区图标，分别勾选分析面板和工作区工具。 |
| NAV-17 | 恢复此布局 | `RotateCcw` | 恢复当前布局，保留另一套布局的配置。 |
| NAV-18 | SAS 控制台 | `SquareTerminal` | SAS 布局中的独立控制台入口。切换布局时，标题和图标一起切换。 |

[布局切换](../../desktop/internal/workbench/science_profile_switch.go) · [面板配置](../../desktop/internal/workbench/science_profile_options.go) · [侧栏默认项](../../desktop/internal/workbench/catalog.go) · [按布局切换](../../desktop/internal/workbench/science_icons.go) · [面板标题](../../desktop/internal/workbench/science_sas_results.go) · [停靠和窄栏](../../desktop/internal/workbench/science_layout.go)

## 变量树与对象操作

![预览](../screenshots/science-icons/obj.svg)

| 编号 | 功能 | 图标 | 交互与状态 |
| --- | --- | --- | --- |
| OBJ-01 | 数据框 | `Sheet` | 数据框和可按表查看的自定义对象。图形表示对象类型，真实类名见类型列或悬停提示。 |
| OBJ-02 | 仅看表格 | `Filter` | 切换仅显示表格对象，保留搜索词。选中态表示过滤已生效。 |
| OBJ-03 | 打开预览 | `Eye` | 打开表格或 HTML 小组件，具体动作由提示区分。SAS 表格用同一手势。 |
| OBJ-04 | 重开上表 | `History` | 从变量面板标题栏找回最近的数据表。窄栏时移入更多菜单。 |
| OBJ-05 | 对象详情 | `Info` | 查看对象结构和摘要。与打开数据表分开。 |
| OBJ-06 | 对象搜索 | `Search` | 按名称、类型或值搜索已加载的对象，保留命中项的祖先。按 Esc 清除搜索。 |
| OBJ-07 | 清空搜索 | `X` | 只重置搜索词，保留“仅看表格”的状态。 |
| OBJ-08 | 全部折叠 | `ChevronsDownUp` | 收起展开的子树，没有展开项时不可用。 |
| OBJ-09 | 刷新对象 | `RefreshCw` | 从当前会话重新获取对象。 |
| OBJ-10 | 上批子项 | `ChevronLeft` | 查看前一批子对象，到开头禁用。 |
| OBJ-11 | 下批子项 | `ChevronRight` | 查看后一批子对象，到末尾禁用。 |
| OBJ-12 | 活动绑定 | `Zap` | 只标记活动绑定，浏览对象列表时不调用绑定函数。 |
| OBJ-13 | 延迟绑定 | `Clock` | 标记尚未求值的绑定，浏览时保留其状态。 |
| OBJ-14 | 网页组件 | `AppWindow` | 表示可以在查看器中显示的 htmlwidget。 |
| OBJ-15 | 复制取值表达式 | `Copy` | 选中对象后从底栏或右键菜单复制。在列表中按位置取值，重名第二项可得到 `nested[[2]]`。 |
| OBJ-16 | 插入控制台 | `TextCursorInput` | 在 R 控制台光标处插入取值表达式，保留草稿，等待用户执行。输入法组字期间禁用。 |
| OBJ-17 | 受保护的值 | `Lock` | 输入密码后，变量面板隐藏受保护对象的值，不提供展开或详情预览。 |
| OBJ-18 | R 工作区文件 | `Archive` | 打开当前会话的工作区菜单。仅在可信 R 会话的全局环境中可用。 |
| OBJ-19 | 载入工作区 | `FolderOpen` | 选择可信的 R 工作区文件，确认后预览新名称和重名项。 |
| OBJ-20 | 保存全局对象 | `Save` | 保存当前会话全部可导出的全局对象，不受过滤条件影响。 |
| OBJ-21 | 工作区受保护 | `Lock` | 在输入过密码的会话中替换保存图标，点击说明隐私限制。 |
| OBJ-22 | 移除全局对象 | `Trash2` | 右键移除单个对象，或在过滤菜单中移除匹配组。确认框显示目标名称和数量，默认选择取消。 |

[变量树](../../desktop/internal/workbench/science_objects_view.go) · [对象图形](../../desktop/internal/workbench/science_icons.go) · [共用搜索栏](../../desktop/internal/workbench/science_panels_catalog.go) · [重新打开](../../desktop/internal/workbench/science_layout.go)

## R 对象与 R、SAS 共用的列类型

![预览](../screenshots/science-icons/type.svg)

| 编号 | 功能 | 图标 | 交互与状态 |
| --- | --- | --- | --- |
| TYPE-01 | 数值 | `Hash` | 数值、整数、双精度等。SAS 具有时间格式的数值列按时间含义显示。 |
| TYPE-02 | 文本 | `Type` | 字符串或 SAS 字符列。 |
| TYPE-03 | 逻辑 | `ToggleLeft` | TRUE、FALSE 等逻辑值。缺失值另设条件。 |
| TYPE-04 | 类别 | `Tag` | 因子及 haven 标记向量。有序因子见 RT-09。变量标签和数值标签是不同属性。 |
| TYPE-05 | 日期 | `CalendarDays` | 只有日期部分，包含可识别的 SAS 日期格式。 |
| TYPE-06 | 日期时间 | `CalendarClock` | 同时含日期和时间。 |
| TYPE-07 | 时间或时长 | `Clock` | 包括 SAS 时刻和 R 的 hms 时长。两者的范围规则不同。 |
| TYPE-08 | 二维矩阵 | `Grid3x3` | 用均匀网格与数据框区分。多维数组见 RT-21。 |
| TYPE-09 | 嵌套数据框 | `Sheet` | 子表保留在原单元格，可在详情中查看结构预览。 |
| TYPE-10 | 列表 | `ListTree` | 列表、配对列表或 AsIs 类对象。复杂列支持有限的结构预览。 |
| TYPE-11 | 函数 | `SquareFunction` | 函数、闭包或内置函数。与控制台函数候选使用相同图形。 |
| TYPE-12 | 环境 | `Layers` | 表示 R 环境，不表示正在加载。 |
| TYPE-13 | 复数 | `Variable` | 标记 complex 类型，具体值见单元格。 |
| TYPE-14 | 其他类型 | `Braces` | 未单列映射的对象，按提示中的真实类型判断。 |

[类型判定与提示](../../desktop/internal/workbench/science_grid_header.go) · [列头绘制](../../desktop/internal/workbench/science_grid_paint.go) · [对象标识](../../desktop/internal/workbench/science_icons.go) · [SAS 字段](../../desktop/internal/workbench/science_sas_library_view.go)

## R 数据类型与对象

对照[浅色变量树](../screenshots/checks/science-types-light-zh-Hans.png)和[深色变量树](../screenshots/checks/science-types-dark-en.png)时，先看左侧图标判断结构，再看类型列确认实际类名。例如 `data.frame`、`tbl_df` 和 `data.table` 都能在数据表中打开，使用相同的表格轮廓。自定义类继承 `glm` 时保留类名，并显示回归模型图标。

![预览](../screenshots/science-icons/rt.svg)

| 编号 | 功能 | 图标 | 交互与状态 |
| --- | --- | --- | --- |
| RT-01 | 整数 | `Hash` | integer、integer64。与实数共用数值图形，原类型保留在类型列或提示里。 |
| RT-02 | 实数 | `Hash` | numeric、double。长度、维度和样例值见摘要，标量和向量按同一存储类型显示。 |
| RT-03 | 字符串 | `Type` | character。空串与字符 NA 仍是文本，缺失标记由单元格表达。 |
| RT-04 | 逻辑值 | `ToggleLeft` | logical。TRUE、FALSE 和缺失共用列类型，真假由值本身显示。 |
| RT-05 | 复数 | `Variable` | complex。沿用变量符号，避免误解成普通数值。 |
| RT-06 | 原始字节 | `Binary` | raw。标记二进制向量，常见于序列化结果。 |
| RT-07 | 空对象 | `CircleSlash` | NULL。区分空对象与某一列中的缺失值。 |
| RT-08 | 无序因子 | `Tag` | factor。类别图形指向离散水平，水平顺序使用 R 语义。 |
| RT-09 | 有序因子 | `ListOrdered` | ordered。带序号的列表表示水平有次序。 |
| RT-10 | 带值标签 | `Tag` | haven_labelled、haven_labelled_spss 或 labelled 列。标签图形说明类别语义，变量标签另在表头显示。 |
| RT-11 | 日期 | `CalendarDays` | Date。仅包含日期。 |
| RT-12 | 日期时间 | `CalendarClock` | POSIXct、POSIXlt、POSIXt。具体类名和可用格式见原始元数据。 |
| RT-13 | 时刻与时长 | `Clock` | hms。可以表示跨日或负时长，小数秒仍保留。 |
| RT-14 | 时间差 | `Timer` | difftime。单位由原对象决定，图形不强制换算成秒。 |
| RT-15 | 时间序列 | `ChartLine` | ts、zoo 等时间序列。一旦对象以矩阵或表格形式返回，优先使用其可浏览的结构。 |
| RT-16 | 基础数据框 | `Sheet` | data.frame。展开查看字段，双击或点击眼睛打开数据表。 |
| RT-17 | Tibble | `Sheet` | tbl_df、tbl。沿用数据框的打开操作，类型文字保留原类名。 |
| RT-18 | 高效数据表 | `Sheet` | data.table。保留类名、行列数和字段层次。 |
| RT-19 | 自定义数据框 | `Sheet` | 继承 data.frame 的类按会话返回的表格能力处理，包括符合条件的空间数据框。 |
| RT-20 | 二维矩阵 | `Grid3x3` | matrix。等距网格表示二维数据，打开表格时可显示行名。 |
| RT-21 | 多维数组 | `Box` | array。立方体标识多维结构，不保证能在二维表格中展开。 |
| RT-22 | 列表 | `ListTree` | list、pairlist。按实际返回的子项数展开。结构预览保留原单元格位置。 |
| RT-23 | 函数 | `SquareFunction` | function、closure 等。摘要可显示形参，浏览对象时不调用函数。 |
| RT-24 | 表达式 | `Parentheses` | expression、call、name 等语言对象。查看结构不会执行表达式。 |
| RT-25 | 模型公式 | `SquareSigma` | formula。区分模型规格和拟合结果。 |
| RT-26 | 回归模型 | `TrendingUp` | lm、glm、nls 等拟合对象。自定义子类按识别到的模型基类归类。 |
| RT-27 | 假设检验 | `FlaskConical` | htest。查看 t 检验等统计检验的返回对象。 |
| RT-28 | 图形对象 | `ChartColumn` | ggplot、ggplot2::ggplot、recordedplot。标记内存中的图形对象，绘图历史单独打开。 |
| RT-29 | 交互组件 | `AppWindow` | htmlwidget 及 plotly 等子类。实际是否可预览取决于组件标志。 |
| RT-30 | 环境 | `Layers` | environment。只按既有元数据识别，不遍历环境查找类型。 |
| RT-31 | R6 对象 | `Boxes` | R6 实例或类生成器。类型栏保留自定义类名。 |
| RT-32 | S4 对象 | `Component` | 正式 S4 对象统一使用组件图形，包括 Matrix 包的 S4 稀疏矩阵。此图形不表示可以打开表格。 |
| RT-33 | 活动绑定 | `Zap` | active binding。浏览时不调用其函数。 |
| RT-34 | 延迟求值 | `Clock` | 会话可识别的 lazy binding。在控制台求值前不提供预览动作。 |
| RT-35 | 未知对象 | `Braces` | 优先采用已有的基类提示。没有匹配项时保留原始类名，并显示中性图形。 |

在新 R 会话里运行下面的例子。展开 `icon_examples`，依次对照 RT-16、RT-20、RT-21、RT-09 和 RT-26。双击第一项打开数据框，第二项打开矩阵。更多列类型和行名示例见[表格样例](openide-grid-demo.R)。

```r
icon_examples <- list(
  frame = head(iris),
  matrix = as.matrix(iris[1:6, 1:4]),
  array = array(1:8, dim = c(2, 2, 2)),
  grade = ordered(c("A", "B", "C")),
  fit = lm(Sepal.Length ~ Petal.Length, data = iris)
)
```

[R 元数据](../../integrations/r/session/session.R) · [对象图标](../../desktop/internal/workbench/science_icons.go) · [按类名分配图形](../../desktop/internal/workbench/science_grid_header.go) · [对象展示](../../desktop/internal/workbench/science_objects_view.go)

## SAS 数据类型、格式与目录对象

在[逻辑库示例](../screenshots/checks/science-sas-library-light-zh-Hans.png)中，先区分 DATA 和 VIEW，再展开查看字段。字段的类型、格式、标签和存储长度各自独立。数值字段带有可识别的显示格式和有效存储长度时，图形会提示该字段代表的含义。

![预览](../screenshots/science-icons/st.svg)

| 编号 | 功能 | 图标 | 交互与状态 |
| --- | --- | --- | --- |
| ST-01 | 服务器 | `Server` | 当前 SAS Workspace，根节点展示可见逻辑库。 |
| ST-02 | 逻辑库 | `Folder` | 例如 WORK、SASHELP。展开后改为打开的文件夹，属性中保留引擎和路径。 |
| ST-03 | 物理数据集 | `Sheet` | 以目录成员类型 DATA 判断。进入数据表后与 R 共用查看、筛选和导出。 |
| ST-04 | 数据视图 | `TableProperties` | 以目录成员类型 VIEW 判断。即使数据集名叫 VIEW，也不会据名称把它认成视图。 |
| ST-05 | 字符字段 | `Type` | character、CHAR 或目录中的 char。$CHAR、$ 等字符格式保留文本语义。 |
| ST-06 | 普通数值 | `Hash` | numeric。包括 BEST、COMMA 等不单独映射的显示格式。长度以字节计。 |
| ST-07 | 日期字段 | `CalendarDays` | 识别 DATE、YYMMDD、MMDDYY、DDMMYY 和 E8601DA 等日期格式。 |
| ST-08 | 时间字段 | `Clock` | 识别 TIME、TIMEAMPM、HHMM、E8601TM 等时间格式，按 SAS 时刻校验。 |
| ST-09 | 日期时间 | `CalendarClock` | 识别 DATETIME、E8601DT、B8601DT 等格式，保留原数值类型和格式。 |
| ST-10 | 百分比 | `Percent` | PERCENT、PERCENTN 显示百分比图形。筛选数字不自动乘除 100。 |
| ST-11 | 金额 | `Banknote` | DOLLAR、DOLLARX、EURO、EUROX、NLDOLLAR 或 NLMNY。图形不推断货币单位或汇率。 |
| ST-12 | 自定义格式 | `Hash` | 未识别的数值格式保留数值图形和原格式名。字符格式继续用文本图形。 |

**同一份 SAS 数据在 R 中显示什么图标？** 例如 SAS 中带 `DOLLAR12.2` 格式的数值字段显示 ST-11 金额图标。用 haven 导入后，若 R 列为普通 `numeric`，显示 RT-02 数值图标。若带值标签并归类为 `haven_labelled`，则显示 RT-10。原始 `format.sas` 可在提示中查看，不会改变数值或筛选单位。

[SAS 目录元数据](../../integrations/sas/Catalog.cs) · [目录和字段](../../desktop/internal/workbench/science_sas_library_view.go) · [SAS 格式判定](../../desktop/internal/workbench/science_grid_header.go) · [成员类型](../../desktop/internal/workbench/science_icons.go)

## R 与 SAS 共用数据表

![预览](../screenshots/science-icons/grid.svg)

| 编号 | 功能 | 图标 | 交互与状态 |
| --- | --- | --- | --- |
| GRID-01 | 数据表标签 | `Sheet` | 在编辑区区分数据表和代码文件。这里显示的是已打开的表。 |
| GRID-02 | 搜索行 | `Search` | 输入全表匹配文本，按 Enter 应用。只读预览的来源决定可检索范围。 |
| GRID-03 | 应用搜索 | `ListFilter` | 提交当前搜索词。已生效的词会保留选中状态。 |
| GRID-04 | 列过滤 | `Filter` | 表头右侧的漏斗只针对本列。已应用的列会标亮，可切换条件或选择值清单。 |
| GRID-05 | 筛选与排序 | `ArrowDownAZ` | 打开高级条件编辑，最多八个同时成立的条件和四个排序键。 |
| GRID-06 | 升序 | `ArrowUp` | 标在已排序的列头。多列排序时同时标出优先级。 |
| GRID-07 | 降序 | `ArrowDown` | 与升序使用相同位置，方向相反。 |
| GRID-08 | 列概览 | `ListOrdered` | 按列序号浏览当前列页，与右侧的行详情按钮区分。可按名称、标签或类型查找，再定位到列。 |
| GRID-09 | 列标签 | `CornerDownRight` | 在概览中提示第二行是该列的注释或标签。 |
| GRID-10 | 行详情 | `PanelRight` | 展开或收起记录与单元格详情。空表禁用。 |
| GRID-11 | 更多操作 | `Ellipsis` | 打开复制、列宽、标题、行名和导出选项。 |
| GRID-12 | 重新读取 | `RefreshCw` | 按已接受的条件重新读取当前数据。 |
| GRID-13 | 复制选区 | `Copy` | 复制当前页的实际选区。结构预览里的复制键只复制预览文本。 |
| GRID-14 | 完整单元格 | `FileText` | 复制焦点单元格的文本，不受可见列宽限制。复杂对象按可传输的文本表示。 |
| GRID-15 | 复制所选行 | `ScrollText` | 按 TSV 复制所选行，范围是当前列页。 |
| GRID-16 | 选择本页 | `SquareDashedMousePointer` | 选中本页数据，不会扩大到其他页。 |
| GRID-17 | 自动列宽 | `ArrowLeftRight` | 按当前内容和表头重新计算可见列宽。 |
| GRID-18 | 表头模式 | `Tag` | 有变量标签时才显示。可以选列名、标签或同时显示，缺少标签时回退到列名。 |
| GRID-19 | 导出选区 | `Download` | 另存当前页选区为 CSV 或 TSV。行名、表头、公式文本处理可单独选择。 |
| GRID-20 | 上一页 | `ChevronLeft` | 用所在位置区分行页、列页与长文本的上一段。 |
| GRID-21 | 下一页 | `ChevronRight` | 到达最后一页或最后一段时禁用。 |
| GRID-22 | 跳到位置 | `ArrowRight` | 输入行号或列号，合法时跳至相应位置。 |
| GRID-23 | 添加条件 | `Plus` | 在条件、排序编辑区中增加一项，达到上限后禁用。 |
| GRID-24 | 提高优先级 | `ArrowUp` | 在编辑器内上移条件或排序键。与列头的升序标记分属不同位置。 |
| GRID-25 | 移除或关闭 | `X` | 按所在区域清空输入、移除一条规则或关闭详情，不会删除底层数据。 |
| GRID-26 | 本页统计 | `ChartColumn` | 在列概览中查看当前页或连续滚动已加载范围的缺失数、频数或直方图。嵌套预览不参与统计。 |
| GRID-27 | 返回列概览 | `ChevronLeft` | 从统计详情回到列列表，保留列搜索。 |
| GRID-28 | 待刷新或规则失效 | `CircleAlert` | 命名表可能已变更时暂停操作。刷新后若无法核对原列，提示已清除列筛选与排序。 |
| GRID-29 | 刷新来源 | `RefreshCw` | 从提示栏重新读取命名表。失败时保留旧页和警示，禁止把旧页当作新结果导出。 |
| GRID-30 | 关闭规则提示 | `X` | 关闭失效列的提示，已清除的规则不会恢复。待刷新的提示需成功刷新才能解除。 |
| GRID-31 | 连续滚动 | `ChevronsUpDown` | 底部切换分页和双向滚动，窄窗保留图标与提示。 |
| GRID-32 | 导出全部结果 | `Sheet` | 显示全部匹配行数与总列数，按已应用的筛选与排序导出。 |
| GRID-33 | 取消导出 | `X` | 在导出进度栏取消，当前会话请求完成后停止。 |
| GRID-34 | 粘贴取值 | `ListPlus` | 向列筛选清单批量添加值。合并前核对新增数和重复数，按当前列类型校验。 |
| GRID-35 | 导出切片 | `Download` | 将已应用的切片按当前行列顺序预览并保存为 CSV 或 TSV。 |
| GRID-36 | 仅查找行名 | `Tag` | 在已加载范围内查找行名，跳过数据单元格。高亮表示只查行名。 |
| GRID-37 | 复制所选行名 | `Tag` | 将所选行的名称按表中顺序复制为一列，保留重复项。 |

[标签](../../desktop/internal/workbench/tabstrip.go) · [工具栏与分页](../../desktop/internal/workbench/science_grid_view.go) · [表头](../../desktop/internal/workbench/science_grid_paint.go) · [条件编辑](../../desktop/internal/workbench/science_query_view.go) · [列概览](../../desktop/internal/workbench/science_grid_overview.go) · [记录详情](../../desktop/internal/workbench/science_grid_detail.go) · [菜单和导出](../../desktop/internal/workbench/science_grid_export.go)

## R 包管理、renv 与帮助

![预览](../screenshots/science-icons/pkg.svg)

| 编号 | 功能 | 图标 | 交互与状态 |
| --- | --- | --- | --- |
| PKG-01 | 包搜索 | `Search` | 在已安装的包中查找，帮助面板的放大镜则搜索主题。 |
| PKG-02 | 安装包 | `PackagePlus` | 打开安装入口，确认包名和来源后才执行。 |
| PKG-03 | 项目环境 | `Layers` | 在紧凑工具栏打开 renv 操作菜单，宽栏显示完整文字。 |
| PKG-04 | 展开环境 | `ChevronDown` | 宽栏打开同一个 renv 菜单，包括状态、快照和还原等操作。 |
| PKG-05 | 刷新列表 | `RefreshCw` | 重新读取已安装的包，不升级软件包。 |
| PKG-06 | 附加包 | `PackageOpen` | 加载尚未载入的包，并附加到当前会话搜索路径。 |
| PKG-07 | 已附加 | `CircleCheck` | 窄栏使用绿色对勾，宽栏用同一列的状态文字。此处是只读标识。 |
| PKG-08 | 包文档 | `BookOpen` | 打开选中包的帮助索引。帮助面板窄栏也用此图标打开指定主题。 |
| PKG-09 | 更新包 | `CircleArrowUp` | 进入当前包的更新确认步骤。 |
| PKG-10 | 移除包 | `Trash2` | 确认后从库中移除包。与删除搜索词、清空日志区分。 |
| PKG-11 | 返回帮助 | `ChevronLeft` | 回到上一个帮助页面，历史为空时禁用。 |
| PKG-12 | 追加示例到 R 控制台草稿 | `TextCursorInput` | 追加帮助页示例，保留草稿，不执行。会话忙碌或正在调试时禁用。 |
| PKG-13 | 仅命名空间 | `Component` | 蓝色表示已载入命名空间，尚未附加到搜索路径。点击可附加该包。 |
| PKG-14 | 核对已选包 | `ListChecks` | 查看本批次已安装与源码版本，手工输入但未收录的名称仍保留。 |
| PKG-15 | 排除已安装项 | `ListFilter` | 只修改安装清单，不卸载包。 |
| PKG-16 | 移除所选包 | `X` | 只从草稿移除该包的所有同名项。 |

[列表和帮助](../../desktop/internal/workbench/science_panels_catalog.go) · [包操作](../../desktop/internal/workbench/science_panels.go)

## 会话、控制台与命令历史

执行按钮按动作选用主题颜色。绿色表示启动、执行或继续，蓝色表示重启会话，琥珀色表示暂停或中断，红色表示停止。悬停时保留颜色，禁用时灰显。图形和提示文字也能区分动作。例如中断保留 R 会话，红色方框会停止会话。运行配置、构建、调试、Git 控制台与端口操作沿用相同的运行和停止颜色。纯导航、视图切换、清空输出仍用中性色。

![预览](../screenshots/science-icons/run.svg)

| 编号 | 功能 | 图标 | 交互与状态 |
| --- | --- | --- | --- |
| RUN-01 | 会话状态 | `CircleDot` | 结合状态文字区分是否已启动或正在忙。语言服务状态另见底栏。 |
| RUN-02 | 启动 R 会话 | `RConsole` | 在 R 控制台内启动 R 会话。 |
| RUN-03 | 重启会话 | `RotateCcw` | 重建会话。内存对象和会话内命令历史会重置。 |
| RUN-04 | 停止会话 | `Square` | 终止当前会话，与清空输出区分。 |
| RUN-05 | 运行代码 | `Play` | 工具栏执行选区或当前代码，控制台执行输入，历史页执行所选记录。 |
| RUN-06 | 运行文件 | `FileCode` | 把活动脚本作为文件运行。 |
| RUN-07 | 调试文件 | `Bug` | 在支持调试的 R 脚本上进入调试流程。 |
| RUN-08 | 请求补全 | `Braces` | 打开候选列表，也可用 Ctrl+Space。手动请求会同时查找本地索引和已就绪的 Ark 候选。Tab 接受候选。 |
| RUN-09 | 列候选 | `Columns2` | 表示字段，例如在数据框名和美元符号后输入前缀。 |
| RUN-10 | 函数候选 | `SquareFunction` | 识别函数候选，右侧标出来源。 |
| RUN-11 | 变量和参数 | `Variable` | 结合来源与类型说明区分变量、参数和未分类的导出项。 |
| RUN-12 | 包名候选 | `Package` | 选择 R 包名，与包管理入口一致。 |
| RUN-13 | 历史命令 | `History` | 快速查找近期命令。列表中此图形标识历史来源。 |
| RUN-14 | 自动换行 | `WrapText` | 切换控制台或日志的长行显示。 |
| RUN-15 | 跟随输出 | `ArrowDownToLine` | 跳到输出末尾并继续跟随新增内容。 |
| RUN-16 | 清空输出 | `Eraser` | 只清当前输出区。历史面板使用独立的清空确认。 |
| RUN-17 | 调回命令 | `RConsole` | 将选中命令带回 R 控制台输入区，留待检查或修改。 |
| RUN-18 | 在光标插入 | `TextCursorInput` | 将选中历史命令插到草稿中，不执行。 |
| RUN-19 | 复制文本 | `Copy` | 历史页复制选中命令，SAS 日志页复制全部日志。 |
| RUN-20 | 查找记录 | `Search` | 按文本缩小历史或日志显示范围。 |
| RUN-21 | 清空查找 | `X` | 清空历史面板的搜索词，保留历史记录。 |
| RUN-22 | 语言服务 | `Settings` | 在 R 语言服务菜单进入相关设置，启动项使用播放键。 |
| RUN-23 | 中断 R 计算 | `CircleSlash` | macOS 和 Linux 上执行代码时可用。控制台输入框中也可按 Esc。保留会话，已执行的修改不会回滚。 |
| RUN-24 | 正在中断 | `LoaderCircle` | 等待 R 返回提示符，期间禁用重复中断。 |
| RUN-25 | 启动 SAS 会话 | `SquareTerminal` | 在 SAS 控制台内连接本机 SAS 会话。 |
| RUN-26 | 载入 R 历史 | `FolderOpen` | 选择 `.Rhistory`，核对新增和将被移除的条数。确认后追加到当前会话，命令不会自动运行。 |
| RUN-27 | 保存 R 历史 | `Save` | 保存当前 R 会话的全部历史，忽略面板搜索条件，不含草稿和输出。写入前提示是否覆盖。 |
| RUN-28 | 运行上方代码块 | `ArrowUp` | 从文档开头运行到光标之前，跳过当前块、非 R 块和禁止求值的块。 |
| RUN-29 | 运行下方代码块 | `ArrowDown` | 按文档顺序运行光标下方已启用的 R 代码块，跳过当前块。 |

[会话](../../desktop/internal/workbench/science_view.go) · [控制台与日志](../../desktop/internal/workbench/science_panels.go) · [补全和快速历史](../../desktop/internal/workbench/science_console_view.go) · [历史面板](../../desktop/internal/workbench/science_history.go) · [历史文件](../../desktop/internal/workbench/science_history_file.go) · [语言服务](../../desktop/internal/workbench/science_lsp.go)

## R 调试工具栏

![预览](../screenshots/science-icons/dbg.svg)

| 编号 | 功能 | 图标 | 交互与状态 |
| --- | --- | --- | --- |
| DBG-01 | 开始调试 | `Bug` | 发起调试。可用动作由调试适配器和当前状态决定。 |
| DBG-02 | 重新调试 | `RotateCcw` | 用当前配置再次启动。 |
| DBG-03 | 停止调试 | `Square` | 结束调试会话。 |
| DBG-04 | 继续运行 | `Play` | 从暂停处继续运行。调试当前 R 会话时，控制台也显示此操作。 |
| DBG-05 | 请求暂停 | `Pause` | 运行时从调试器或共享 R 控制台请求暂停，收到停止事件后切换为继续。 |
| DBG-06 | 单步跳过 | `RedoDot` | 在调试器或共享 R 控制台中，执行当前语句并停在下一步。 |
| DBG-07 | 单步进入 | `ArrowDownToDot` | 从调试栏或暂停的 R 控制台进入被调用函数。 |
| DBG-08 | 单步跳出 | `ArrowUpFromDot` | 在调试栏或暂停的 R 控制台从当前调用返回上层。 |
| DBG-09 | 查看断点 | `CircleDot` | 打开断点列表。 |
| DBG-10 | 静音断点 | `CircleSlash` | 临时切换断点启用状态，保留断点记录。 |
| DBG-11 | 更多动作 | `EllipsisVertical` | 展开调试操作菜单。 |
| DBG-12 | 在当前 R 会话中调试 | `Bug` | 绿色按钮使用已启动的 Ark 会话，暂停时变黄，点击可返回当前暂停帧。 |
| DBG-13 | 在选中栈帧求值 | `SquareDashedMousePointer` | 在当前暂停帧求值控制台选区或草稿，保留原输入。切换栈帧后重新确认目标。 |
| DBG-14 | 选择控制台目标栈帧 | `ChevronDown` | 打开函数和源码位置列表，切换时保留草稿和光标，更新已设置的监视。 |
| DBG-15 | 查看本帧求值结果 | `Variable` | 点击查看上次结果，不重复求值。可公开的数值和布尔值沿用变量类型图标。 |
| DBG-16 | 查看本帧求值错误 | `CircleAlert` | 上一次求值出错后显示，打开错误详情时不重新运行。 |
| DBG-17 | 复制调试输出行 | `Copy` | 复制保留的当前行全文。切换会话或该行被移除时取消。 |
| DBG-18 | 移除 R 断点 | `Trash2` | 只移除当前行对应的断点。点击行内其他区域跳转到源码。 |
| DBG-19 | 添加条件或日志断点 | `CircleDot` | 在 R 行号栏右键打开编辑框，保存前不会创建普通断点。 |
| DBG-20 | 调试至此行 | `Bug` | 从空闲的 R 控制台启动脚本并临时指定位置，首次暂停后自动撤销。 |

**调试结果与对象类型**

- **局部变量与子项**沿用[变量树](#变量树与对象操作)的类型图标和主题颜色。数据框用 `Sheet`（OBJ-01），列表用 `ListTree`（TYPE-10），活动绑定用 `Zap`（OBJ-12）。作用域用 `Folder`，监视结果的树根用 `Eye`。
- **监视表达式**优先显示展开或收起箭头 `ChevronRight`、`ChevronDown`。普通结果显示[对象类型](#r-数据类型与对象)，没有类型时保留 `Eye`。
- **表达式求值**显示结果类型，例如数值用 `Hash`（TYPE-01），逻辑值用 `ToggleLeft`（TYPE-03）。求值中显示进度，打印输出和无类型结果用 `Variable`。

图标只使用 Ark 已返回的信息，不会为判断类型额外执行 R 表达式。若 Ark 只报告 `<integer>`，矩阵也会显示为整数。类型和值相同时，行内只显示一次，如 `model = <list>`。

[调试控制](../../desktop/internal/workbench/debug_view.go) · [调试区](../../desktop/internal/workbench/debug_sections_view.go) · [调试类型](../../desktop/internal/workbench/science_debug_result_type.go) · [监视与求值](../../desktop/internal/workbench/debug_watch.go)

## 图表和 HTML 查看器

![预览](../screenshots/science-icons/plot.svg)

| 编号 | 功能 | 图标 | 交互与状态 |
| --- | --- | --- | --- |
| PLOT-01 | 上一项 | `ChevronLeft` | 查看上一张图或上一个网页组件。 |
| PLOT-02 | 下一项 | `ChevronRight` | 查看下一张图或下一个网页组件。 |
| PLOT-03 | 历史列表 | `History` | 窄栏从历史菜单选择某一项。宽栏显示名称与下拉箭头。 |
| PLOT-04 | 放大 | `ZoomIn` | 放大当前图形。 |
| PLOT-05 | 缩小 | `ZoomOut` | 缩小当前图形。 |
| PLOT-06 | 适合窗口 | `Scan` | 按当前面板大小重新适配图形。 |
| PLOT-07 | 在编辑区看 | `PanelsTopLeft` | 在工作台编辑区打开图形预览。 |
| PLOT-08 | 导出图形 | `Download` | 选择输出格式和路径，可用格式取决于图形是否支持重放。 |
| PLOT-09 | 移除当前 | `Trash2` | 从浏览历史移除当前图形。 |
| PLOT-10 | 清空历史 | `Eraser` | 清空当前图表或组件列表。 |
| PLOT-11 | 更多操作 | `Ellipsis` | 窄栏收纳缩放、适配、编辑区查看和移除动作。 |
| PLOT-12 | 刷新网页 | `RefreshCw` | 重新加载当前 HTML 预览。 |
| PLOT-13 | 外部浏览器 | `ExternalLink` | 在系统浏览器打开当前组件。R 网页组件使用临时本机地址，清除记录或停止会话后失效。 |
| PLOT-14 | 回看交互结果 | `AppWindow` | 从 Notebook 单元格或 R Markdown、Quarto 代码块历史重新打开对应结果。若来自其他会话，提示将切换到哪个会话。 |
| PLOT-15 | 用浏览器打开交互结果 | `ExternalLink` | 在系统浏览器打开当前会话中对应单元格或代码块的 HTML 组件，无需重新执行。 |
| PLOT-16 | 复制图表为图片 | `Copy` | 把当前图表的原始 PNG 复制到系统剪贴板。缩放只影响显示，不改变复制分辨率。 |
| PLOT-17 | 转到绘图源码 | `FileCode` | 定位生成此图的脚本与行号。只有记录了来源的图表才提供此入口。 |
| PLOT-18 | 查看图表缩略图 | `LayoutGrid` | 按新到旧排列当前会话的历史图。选中图有勾选标记，点击缩略图回到单图。 |
| PLOT-19 | 返回当前图表 | `ChevronLeft` | 退出缩略图列表，保留原图的缩放位置。 |

[图表和网页](../../desktop/internal/workbench/science_viewers_view.go) · [导出](../../desktop/internal/workbench/science_plot_export.go)


## SAS 数据源和任务

![预览](../screenshots/science-icons/sas.svg)

| 编号 | 功能 | 图标 | 交互与状态 |
| --- | --- | --- | --- |
| SAS-01 | 服务器 | `Server` | 在根节点查看逻辑库数量，展开或折叠整棵树。 |
| SAS-02 | 逻辑库 | `Folder` | 表示已折叠或为空的库。选中后可查看引擎和路径。 |
| SAS-03 | 展开的库 | `FolderOpen` | 列出库中的表和视图，再次单击可折叠。 |
| SAS-04 | 数据集 | `Sheet` | 单击查看表属性，双击打开数据。右侧显示行数和列数。 |
| SAS-05 | 查看数据 | `Eye` | 打开选中的表。选中字段时打开该字段所属的表。 |
| SAS-06 | 字段列表 | `ListTree` | 展开或收起表的字段。选中字段可查看标签、类型、长度和格式。 |
| SAS-07 | 数值字段 | `Hash` | 标识普通数值字段，右侧显示存储长度。 |
| SAS-08 | 字符字段 | `Type` | 标识字符字段，右侧显示存储长度。 |
| SAS-09 | 日期字段 | `CalendarDays` | 标识使用可识别 SAS 日期格式的数值字段。 |
| SAS-10 | 时间字段 | `Clock` | 标识使用可识别 SAS 时间格式的数值字段。 |
| SAS-11 | 日期时间 | `CalendarClock` | 标识同时包含日期和时间的字段。 |
| SAS-12 | 搜索库表 | `Search` | 按库名、表名或表标签筛选，自动展开匹配的库。 |
| SAS-13 | 清除搜索 | `X` | 输入搜索词后出现，单击恢复完整目录。 |
| SAS-14 | 全部折叠 | `ChevronsDownUp` | 收起各库和已展开的字段，保留当前搜索词。 |
| SAS-15 | 刷新目录 | `RefreshCw` | 从 SAS 会话重新读取库表目录，会话忙时禁用。 |
| SAS-16 | 查询设计器 | `ListFilter` | 以当前表为数据源，配置连接、列、筛选和排序，预览 SQL。 |
| SAS-17 | 数据排序 | `ArrowDownAZ` | 选择排序列和方向，指定 SORT 输出表。 |
| SAS-18 | 表属性 | `Info` | 预览用于查看表及字段属性的 CONTENTS 程序。 |
| SAS-19 | 汇总统计 | `Sigma` | 从库表或任务入口选择数值列和分组，预览 MEANS 程序。 |
| SAS-20 | 频数表 | `ChartColumn` | 选择统计列和分组，设置 FREQ 是否计入缺失值。 |
| SAS-21 | 图形 | `ChartNoAxesColumn` | 选择直方图、条形图、散点图或折线图，配置 SGPLOT 变量。 |
| SAS-22 | 相关分析 | `ChartScatter` | 选择多个数值变量，预览 CORR 程序。 |
| SAS-23 | 线性回归 | `TrendingUp` | 指定因变量和自变量，预览 REG 程序。 |
| SAS-24 | 导入 CSV | `FileInput` | 选择 CSV 文件和目标表。即使未选源表，也可打开导入任务。 |
| SAS-25 | 导出 CSV | `FileOutput` | 选择源表和 CSV 文件路径，确认写入目标后可运行。 |
| SAS-26 | 浏览文件 | `FolderOpen` | 选择导入或导出路径，实际读写在程序运行时进行。 |
| SAS-27 | 添加一项 | `Plus` | 在对应分区添加输出列、筛选条件或排序键。 |
| SAS-28 | 上移一项 | `ArrowUp` | 将输出列或排序键上移一位，首项禁用。 |
| SAS-29 | 移除一项 | `X` | 移除所在行的列、筛选条件或排序键，更新代码预览。 |
| SAS-30 | 预览换行 | `WrapText` | 切换程序预览的自动换行，复制和执行时保留原始代码。 |
| SAS-31 | 复制代码 | `Copy` | 复制生成的完整程序。没有有效预览时禁用。 |
| SAS-32 | 加入流程 | `ListPlus` | 把预览程序追加为流程步骤，留待之后执行。有写入目标时需先确认。 |
| SAS-33 | 运行任务 | `Play` | 提交预览程序。会话忙、程序无效或写入目标尚未确认时禁用。 |
| SAS-34 | 仅验证 | `ListChecks` | 验证查询设计器生成的 SELECT，不创建输出表。保留草稿并显示 SAS 验证日志，缺少日志时结果未知。 |

[来源](../../desktop/internal/workbench/science_sas_library_view.go) · [任务目录](../../desktop/internal/workbench/science_sas_tasks.go) · [任务配置](../../desktop/internal/workbench/science_sas_tasks_fields.go) · [程序预览](../../desktop/internal/workbench/science_sas_tasks_dialog.go)

## SAS 流程、结果和日志

![预览](../screenshots/science-icons/flow.svg)

| 编号 | 功能 | 图标 | 交互与状态 |
| --- | --- | --- | --- |
| FLOW-01 | 新建流程 | `File` | 创建空流程。当前流程有未保存的修改时先请求确认。 |
| FLOW-02 | 打开流程 | `FolderOpen` | 校验并载入 JSON 流程文件，打开后可先检查各步代码。 |
| FLOW-03 | 流程另存为 | `Save` | 选择 JSON 保存位置。覆盖已有文件前请求确认，遇到外部改动时停止保存。 |
| FLOW-04 | 添加步骤 | `Plus` | 打开步骤编辑器，填写标题和 SAS 程序后追加到末尾。 |
| FLOW-05 | 全部运行 | `ListVideo` | 通过项目信任检查后，从第一步依次执行，遇到失败即停止后续步骤。 |
| FLOW-06 | 停止流程 | `Square` | 等待当前步骤结束，停止派发后续步骤。请求停止后按钮禁用。 |
| FLOW-07 | 流程说明 | `Info` | 悬停查看流程图中的执行顺序和操作说明。 |
| FLOW-08 | 定位步骤 | `Locate` | 跳至正在执行或执行失败的步骤，失败时使用错误色。 |
| FLOW-09 | 调整顺序 | `GripVertical` | 拖动步骤改变执行顺序。仅有一步或流程锁定时隐藏。 |
| FLOW-10 | 执行方向 | `ArrowDown` | 连接相邻步骤，前一步成功后箭头变为成功色。 |
| FLOW-11 | 就绪 | `CircleDot` | 标记当前未排队且没有运行结果的步骤。 |
| FLOW-12 | 排队中 | `Clock` | 标记本次运行范围内仍在等待的步骤。 |
| FLOW-13 | 执行中 | `Play` | 用强调色标记当前执行的步骤。 |
| FLOW-14 | 已完成 | `CircleCheck` | 标记已成功完成的步骤。 |
| FLOW-15 | 失败 | `CircleX` | 标记出错步骤，流程图同步突出该节点的边框。 |
| FLOW-16 | 已跳过 | `Pause` | 标记流程停止或失败后未执行的排队步骤。 |
| FLOW-17 | 代码预览 | `FileCode` | 宽面板展示选中步骤的代码。超长程序可在步骤编辑器中完整查看。 |
| FLOW-18 | 编辑步骤 | `Pencil` | 打开选中步骤的标题和程序，流程锁定时禁用。 |
| FLOW-19 | 上移步骤 | `ArrowUp` | 将选中步骤前移一位，第一步禁用。 |
| FLOW-20 | 下移步骤 | `ArrowDown` | 将选中步骤后移一位，最后一步禁用。 |
| FLOW-21 | 删除步骤 | `Trash2` | 确认后移除选中步骤，取消则保留原顺序。 |
| FLOW-22 | 运行步骤 | `Play` | 仅提交选中的步骤，结束后停在该步。 |
| FLOW-23 | 从此处运行 | `ArrowDownToLine` | 从选中步骤按顺序执行到末尾，跳过之前的步骤。 |
| FLOW-24 | 查看结果 | `FileText` | 打开选中步骤对应的历史提交，只有保留了该次提交时才显示。 |
| FLOW-25 | 查看错误 | `ScrollText` | 从失败步骤直接打开该次提交的日志。 |
| FLOW-26 | 加入流程 | `ListPlus` | 将当前历史提交的源程序追加到流程，流程锁定时禁用。 |
| FLOW-27 | HTML 输出 | `FileCode` | 切换后续完整程序的 ODS HTML5 输出，会话忙时禁用。 |
| FLOW-28 | 搜索日志 | `Search` | 在当前日志级别内按关键词筛选，忽略大小写。 |
| FLOW-29 | 复制文本 | `Copy` | 在预览中复制完整程序，在结果中复制当前文本页，在日志中复制筛选后的行。 |
| FLOW-30 | 自动换行 | `WrapText` | 切换步骤预览或会话日志的换行显示，高亮表示已开启。 |
| FLOW-31 | 滚至末尾 | `ArrowDownToLine` | 跳到当前日志末尾并恢复跟随新增内容。 |
| FLOW-32 | 清空日志 | `Eraser` | 清空会话日志，已保留的历史提交仍可查看各自的日志。 |
| FLOW-33 | 空流程 | `ListChecks` | 流程中没有步骤时显示，提示添加步骤或打开已保存的流程。 |

[来源](../../desktop/internal/workbench/science_sas_flow_view.go) · [流程运行](../../desktop/internal/workbench/science_sas_flow.go) · [流程文件](../../desktop/internal/workbench/science_sas_flow_files.go) · [结果和日志](../../desktop/internal/workbench/science_sas_results.go)

## 脚本、项目和数据文件

![预览](../screenshots/science-icons/file.svg)

每项左侧为浅色主题，右侧为深色主题。项目树、编辑器标签、路径栏和搜索结果使用同一套分类。文件图标按文件名识别，打开数据后按变量的实际类型显示 RT 或 ST 图标。

| 编号 | 功能 | 图标 | 文件名和识别规则 |
| --- | --- | --- | --- |
| FILE-01 | R 脚本 | `RScript` | 蓝色 R 文档，适用于 .R、.Rscript 和 .Rprofile。 |
| FILE-02 | SAS 程序 | `SasScript` | 青色 S 文档，适用于 .sas。样式文件 .sass 仍沿用原有图标。 |
| FILE-03 | RStudio 项目 | `RProject` | 蓝色 R 文件夹，适用于 .Rproj 项目文件。 |
| FILE-04 | 表格数据文件 | `DataSet` | 绿色表格，适用于 .sas7bdat、.sas7bvew、.xpt、.parquet 和 .feather。 |
| FILE-05 | Jupyter 笔记本 | `Notebook` | 橙色线圈本，适用于 .ipynb。单元格编辑器只运行声明为 R 的笔记本。 |

沿用已有图形的文件包括 Markdown 文档（`.Rmd`、`.qmd`）、数据存储（`.rds`、`.rda`、`.RData`）、分隔文本（`.csv`、`.tsv`）、配置（`.Renviron`）、命令历史（`.Rhistory`）和依赖锁（`renv.lock`）。

[文件分类规则](../../desktop/internal/fileicons/fileicons.go) · [浅色和深色 SVG 源文件](../../desktop/internal/fileicons/svg/science) · [生成脚本](../../scripts/desktop/generate-desktop-file-icons.sh)（运行时加 `--science-only`）

## 如何调整和复核

1. 反馈时给出编号、所在面板和希望表达的动作。例如“PKG-06 在小尺寸下看不清，换一个更简单的加载图形”。如果只在某个主题或宽度下出现，请一并说明。
2. 修改实现时，优先从[现有图标](../../desktop/internal/icons/icons.go)选取。如需新的 Lucide 图标，在[生成脚本](../../scripts/desktop/generate-desktop-icons.sh)的 `ICONS` 列表补充名字并运行脚本。原始图形来自 [Lucide 0.469.0](https://github.com/lucide-icons/lucide/tree/0.469.0/icons)，见[许可声明](../../desktop/internal/icons/NOTICE)。R 控制台字标单独维护在 [r_console.go](../../desktop/internal/icons/r_console.go)，预览脚本直接读取同一组路径。
3. 同步更新上表。编号随用途保留，新增用途用本节下一个空号，删除的编号不再复用。执行 `node scripts/desktop/science-icon-preview.mjs` 刷新图集，执行 `node scripts/desktop/science-icon-preview.mjs --check` 核对路径和编号。
4. 在实际面板中复核浅色和深色、中英文、紧凑宽度、悬停提示、选中态和禁用态。图集便于比对轮廓，点击行为和对齐以工作台用例为准。

相关文档有[表格验收清单](openide-grid-gap.md)、[R 功能对照](openide-r-gap.md)和 [SAS 功能对照](openide-sas-gap.md)。
