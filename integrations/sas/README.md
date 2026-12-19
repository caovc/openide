# OpenIDE SAS

Windows 上的语言插件与本机会话共用一个 .NET 10 程序。打开 `.sas` 文件只启动文本语言服务器。用户执行代码时，工作台另行启动 SAS 会话。

## 构建和安装

在仓库根目录运行以下命令。构建机需要 .NET 10 SDK、Node.js 22 或更新版本、curl 和 tar。

```sh
node integrations/sas/scripts/package.mjs win-x64
```

如果 SAS Integration Technologies Client、SAS IOM OLE DB Provider 只注册了 32 位 COM 接口，请把参数改为 `win-x86`。两个目标使用相同的输出目录，保留多个版本时分别复制产物。

1. 在 IDE 的插件设置中选择从磁盘安装，打开 `.artifacts/integrations/sas/io.github.caovc.sas.zip`，核对并确认权限。插件包含 .NET 运行时。语言服务不要求本机有 SAS 许可证。
2. 运行 SAS 代码需要同一台 Windows 电脑上的已授权 SAS 9.4、SAS Integration Technologies Client、SAS IOM OLE DB Provider 和 Windows ADO。把 `.artifacts/integrations/sas/` 中的 `OpenIDE.Sas.exe` 和许可文件复制到固定目录，在「设置 → 数据科学 → SAS」选择该程序并点「应用路径」。也可以将该目录加入当前用户的 PATH，清空设置中的路径并应用，然后重新启动 IDE。修改程序路径只影响新会话。
3. 在受信任的项目中打开 SAS 文件，选择 SAS 会话并执行代码。会话使用当前 Windows 身份通过本机 COM 协议创建 Workspace。一次会话内保留 WORK、宏和已分配的逻辑库。

```sas
data work.demo;
    set sashelp.class;
run;
proc print data=work.demo;
run;
proc sgplot data=work.demo;
    scatter x=height y=weight;
run;
```

可在逻辑库中选择 `WORK.DEMO`，查看字段属性或在表格中筛选、排序和分页。在 SAS 设置中可选择执行后保留当前面板。此时请主动打开日志与结果查看输出。

表格请求使用从 1 开始的全表列号。当前桥接程序的响应包含 `queryVersion: 1`，用于确认能处理组合筛选和次级排序。请将已配置的 `OpenIDE.Sas.exe` 同步更新。旧服务未声明能力时，桌面端保留上一次成功加载的结果。对筛选后的表，`total` 是匹配行数，未知的 `sourceTotal` 不会用目录估值替代。

查询设计器可将主表与一张附表按 1 至 8 对同类型字段内联接或左联接。别名使用不区分大小写的 SAS V7 名称，限 32 个 ASCII 字符。输入和输出行数上限范围为 1 至 2147483647。未设输出上限且不指定目标表时，运行默认最多返回 100 行。写入目标表时应先核对代码和行数设置。仅验证不会创建目标表。

## 逻辑库和字段

`start`、`objects` 和 `execute` 响应同时返回逻辑库 `libraries` 与数据集 `objects`。逻辑库包含名称、引擎和物理路径，同一库的多个路径用 ` | ` 分隔。列表优先显示 WORK，最多列出 1024 个库和 5000 张用户数据表或视图。地图系统库 MAPS、MAPSGFK 和 MAPSSAS 不参与枚举。

SASHELP 额外提供最多 100 张示例数据表，优先列出 CLASS、CARS 和 HEART 等常用示例。会话只缓存这个示例目录，库路径变化后重新读取。用户库在执行结束或刷新时重新查询。SASHELP 的字典视图不加入示例目录。

发送 `{"id":2,"op":"schema","name":"WORK.DEMO"}` 可按列顺序读取 `schema`。每列包含 `name`、`type`、`label`、`length` 和 `format`，其中类型为 `numeric` 或 `character`，长度为 SAS 存储字节数。未指定的标签和格式为空字符串。字段查询只读取 SAS 元数据。

## HTML 报表

默认执行保留 SAS 日志、Listing 文本与 ODS Graphics PNG。日志与 Listing 各预览前 100 万个 UTF-16 代码单元。服务检查完整日志，即使错误出现在截断位置之后，也会将本次提交标记为失败并返回错误摘要。

需要 HTML5 报表时，对完整的程序提交设置 `html`。例如在启动会话后发送以下一行。

```json
{"id":3,"op":"execute","html":true,"code":"proc print data=sashelp.class; run;"}
```

服务单独打开命名的 ODS HTML5 目的地，原样提交一次代码，最后只关闭该目的地。报表使用 UTF-8，位图和 SVG 内嵌。响应的 `widget` 字段是本次运行独立目录下 `index.html` 的绝对路径，文件随会话结束清理。没有生成文件时省略该字段。用户代码可自行修改 ODS 输出设置。

报表要求本机 SAS 支持 ODS HTML5。如果打开目的地失败，服务提示错误并跳过用户代码。执行或关闭时报错会保留日志与文本，清理未完成的报表，不自动重试。分段提交未结束的语句、宏或过程时，建议关闭 HTML 选项，以免 ODS 控制语句进入尚未完成的程序。

## 表格查询

SAS 对整张表执行筛选和排序，随后读取指定行列。每页最多 500 行、100 列。会话协议中的列号从 1 开始，指向原表中的列，翻页后保持不变。每次查询都重新读取数据。

### 表头与变量属性

`table.columns` 和 `schema` 共用变量属性。每页按 `SASHELP.VCOLUMN` 的 `varnum` 顺序一次读取列定义，使用同一组列生成数据查询和表头。读取标签不需要遍历观测。以 `WORK.DEMO` 为例，`columnOffset=2`、`columnLimit=1` 只返回第 3 列。即使筛选结果为空，表头仍保留这列的属性。

`type` 为 `numeric` 或 `character`。日期和时间仍保留数值类型，通过 `format` 区分，例如 `DATE9.` 和 `DATETIME20.`。`label` 保留变量标签，`length` 表示存储字节数。若提供程序拒绝读取附加属性，会话仅重试一次列名与类型查询，未获取的标签和格式为空串、长度为 0。若连列名或类型也无法获取，返回错误并停止读取数据。

从 SAS 桥 0.1.1 开始，横向切页可以带回原先固定的字段。当前窗口和页外固定列在同一条查询中读取，共用行顺序。最多带回 32 个额外字段和 1 MiB 的数据，合计不超过 100 列和 25,000 个单元格。列号或元数据已变化、列名有歧义、超过限额或使用旧版桥时，只显示本次能核实的字段。缺失字段会在查看器里提示，不会填入前一页的值。

### 排序与筛选

- `sortColumn` 和 `descending` 指定主排序列及方向。`sortKeys` 可按优先级追加最多 3 个排序列，每项使用 `column` 和 `descending`。各列不能重复，升序和降序都将缺失值放在最后。
- `filters` 最多包含 8 项，每项指定 `column`、`op` 和相应参数。可选的 `group`、`or`、`groupOr` 与 R 会话相同：相同的正整数 `group`（1 至 8，且只出现一次）是一对括号，组内 `or` 表示或，`groupOr` 把整组接到前一项。没有分组时各项按书写顺序连接，与先于或。省略这些字段时各项仍用与连接。同一列可设置多个条件。全表搜索 `query` 再与整段筛选结果取与。
- `eq`、`ne`、`gt`、`ge`、`lt`、`le` 按列类型比较 `value`。`between` 使用非空的 `value` 和 `upper`，包含两端。数值、日期、时间和日期时间列的下界大于上界时不查询，错误写明列名；相等的两端按等值处理。字符列仍交给 SAS 排序，不在本地判断颠倒。`in` 和 `not_in` 用 `values` 数组指定 1 至 100 个值。数字接受有限十进制数和科学记数法，字符使用 SAS 的排序规则，区分大小写。非法数值或无法识别的日期时间同样写明列名，且不发出数据查询。
- `contains`、`not_contains`、`starts`、`ends` 和全表搜索 `query` 忽略大小写，按字面匹配，百分号和下划线也按普通文字处理。普通数值列使用 BEST32. 转为文本。全表搜索只需任一列匹配。
- 普通比较和搜索会跳过缺失值。用 `missing` 或 `present` 单独筛选缺失或非缺失项，省略 `value`。SAS 将全空格的字符值视为缺失值。筛选值与搜索词各限 512 个 UTF-16 代码单元，不允许控制字符。

### 列值与时间

`columnValues` 根据原表列号 `valueColumn` 查询不同的非缺失值。传入全表搜索词 `query` 和其他列的 `filters`，可用 `valueSearch` 在候选值内继续做不区分大小写的子串搜索。例如先取得 14 至 15 岁学生的姓名候选，再按选中的姓名筛选。

```json
{"id":3,"op":"columnValues","name":"WORK.DEMO","valueColumn":1,"valueSearch":"re","filters":[{"column":3,"op":"between","value":"14","upper":"15"}]}
{"id":4,"op":"table","name":"WORK.DEMO","filters":[{"column":3,"op":"between","value":"14","upper":"15"},{"column":1,"op":"in","values":["Alfred"]}]}
```

服务端在 SAS 中执行 `DISTINCT` 和排序，读取最多 101 条，响应顶层的 `values` 数组最多包含 100 个可直接回填的完整值。超过上限或跳过超长、含控制字符等无法回填的值时，`moreValues` 为 `true`。候选查询不会取回整张表，SAS 仍可能需要扫描数据或排序。

已识别的数值格式支持输入日期 `YYYY-MM-DD`、时间 `HH:MM:SS` 和日期时间 `YYYY-MM-DD HH:MM:SS`。例如 `DATE9.`、`YYMMDD10.`、`TIME8.`、`DATETIME20.` 和 `E8601DT26.6`，完整列表见 [SasTemporal.cs](SasTemporal.cs)。SAS 日期以 1960 年 1 月 1 日为第 0 天，日期时间以该日午夜为第 0 秒，时间以当天午夜为第 0 秒。非整日、非整秒和超出显示范围的值保留数值，重新选择时不会因舍入而改变筛选结果。自定义和带时区的格式可直接输入 SAS 数值。

## 验证

```sh
dotnet run --project integrations/sas/tests -c Release
node --test integrations/sas/tests/lsp.test.mjs
```

Windows 上安装 SAS 并完成打包后，用 `node integrations/sas/tests/com.mjs` 启动一次真实会话，检查逻辑库、列属性、组合筛选、多列排序、HTML5 报表及 PNG。它只在新会话的 WORK 库里建立测试表，并故意查询一次不存在的数据表，检查错误日志、报表清理和后续执行。

| 能力 | 范围 | 验证入口 |
| --- | --- | --- |
| 语法高亮、注释、括号 | Windows 插件 | `plugin/plugin.json`、`plugin/grammars`，在 Lithe 中打开 SAS 文件 |
| 上下文补全、悬停、函数签名、文档符号、当前文件定义跳转和语法诊断 | Windows 插件，协议测试可在 Linux 运行 | `tests/lsp.test.mjs` |
| 会话、输出、日志、对象、筛选与分页 | Windows 本机 COM | `tests/Program.cs` 和 `tests/ColumnValueTests.cs` 使用可控的 Workspace，`tests/com.mjs` 使用真实 SAS |
| ODS HTML5 和 PNG 图形 | Windows 本机 COM | `tests/OdsTests.cs` 模拟目的地生命周期，`tests/com.mjs` 检查真实报表与图形 |

语言服务按源文件文本工作。括号、引号、注释等诊断只覆盖一部分语法，宏展开和实际执行结果以 SAS 日志为准。语言服务诊断支持中文和英文，函数及过程说明沿用 SAS 的英文参考资料。

## 构建资源与进程

- `scripts/catalog.mjs` 按提交和 SHA-256 校验 Apache-2.0 授权的 SAS 官方参考资料，提取过程、语句与函数索引，编入程序集。首轮构建需访问 GitHub 的 codeload 和 NuGet。源归档保存在本项目的 `obj/reference`，相同锁定版本可复用。安装包包含 SAS 资料和 .NET 运行时的许可声明。运行时无需下载。
- 声明式插件 `io.github.caovc.sas` 使用 Lithe Core `0dfed6a` 的 API 0、`languages` 0 和 `languageServers` 1。唯一权限 `languageServer.launch` 用于 `--lsp`，标准输入输出使用 LSP 帧。宿主和 Core 在 `plugins/io.github.caovc.sas/host` 记录启动成功或解析、启动、退出、初始化和超时错误。日常补全与悬停不记录成功事件。
- `--session OUTPUT_DIR` 使用工作台会话协议，每行一条 JSON，按顺序处理请求。语言服务与会话均不写入安装目录。COM 在 STA 线程上运行，停止或输入流关闭时释放 ADO 连接和 Workspace。SAS 业务日志经会话返回给工作台。
