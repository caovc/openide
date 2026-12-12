# OpenIDE SAS

Windows 上的语言插件与本机会话共用一个 .NET 10 程序。打开 `.sas` 文件只启动文本语言服务器。用户执行代码时，工作台另行启动 SAS 会话。

## 构建和安装

在仓库根目录运行以下命令。构建机需要 .NET 10 SDK、Node.js 22 或更新版本、curl 和 tar。

```sh
node integrations/sas/scripts/package.mjs win-x64
```

如果 SAS Integration Technologies Client、SAS IOM OLE DB Provider 只注册了 32 位 COM 接口，请把参数改为 `win-x86`。两个目标使用相同的输出目录，保留多个版本时分别复制产物。

1. 在 IDE 的插件设置中选择从磁盘安装，打开 `.artifacts/integrations/sas/io.github.caovc.sas.zip`，核对并确认权限。插件包含 .NET 运行时。语言服务不要求本机有 SAS 许可证。
2. 运行 SAS 代码需要同一台 Windows 电脑上的已授权 SAS 9.4、SAS Integration Technologies Client、SAS IOM OLE DB Provider 和 Windows ADO。把 `.artifacts/integrations/sas/` 中的 `OpenIDE.Sas.exe` 和许可文件复制到固定目录，将该目录加入当前用户的 PATH，重新启动 IDE。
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

可在对象列表中选择 `WORK.DEMO`，在表格中筛选、排序和分页。列表默认显示 WORK 及用户分配的库，省略系统库。图形使用会话输出目录中的 ODS Listing PNG，用户代码可以改变 ODS 目的地。

## 表格查询

SAS 对整张表执行筛选和排序，随后读取指定行列。每页最多 500 行、100 列。会话协议中的列号从 1 开始，指向原表中的列，翻页后保持不变。每次查询都重新读取数据。

- `sortColumn` 和 `descending` 指定主排序列及方向。`sortKeys` 可按优先级追加最多 3 个排序列，每项使用 `column` 和 `descending`。各列不能重复，升序和降序都将缺失值放在最后。
- `filters` 最多包含 8 项，每项使用 `column`、`op` 和 `value`。所有条件必须同时满足，同一列可设置多个条件。例如对 `WORK.DEMO` 第 3 列 Age 同时指定 `ge` 和 `le`，就能选择一个年龄区间。
- `eq`、`ne`、`gt`、`ge`、`lt`、`le` 按列类型比较。数字接受有限十进制数和科学记数法，字符使用 SAS 的排序规则，区分大小写。`contains` 和全表搜索 `query` 均忽略大小写，按字面匹配，数值列使用 BEST32. 转为文本。全表搜索只需任一列匹配。
- 普通比较和搜索会跳过缺失值。用 `missing` 或 `present` 单独筛选缺失或非缺失项，省略 `value`。SAS 将全空格的字符值视为缺失值。筛选值与搜索词各限 512 个 UTF-16 代码单元，不允许控制字符。

## 验证

```sh
dotnet run --project integrations/sas/tests -c Release
node --test integrations/sas/tests/lsp.test.mjs
```

Windows 上安装 SAS 并完成打包后，用 `node integrations/sas/tests/com.mjs` 启动一次真实会话，检查日志、输出、对象元数据、组合筛选和多列排序。它只在新会话的 WORK 库里建立测试表。

| 能力 | 范围 | 验证入口 |
| --- | --- | --- |
| 语法高亮、注释、括号 | Windows 插件 | `plugin/plugin.json`、`plugin/grammars`，在 Lithe 中打开 SAS 文件 |
| 上下文补全、悬停、函数签名、文档符号、当前文件定义跳转和语法诊断 | Windows 插件，协议测试可在 Linux 运行 | `tests/lsp.test.mjs` |
| 会话、输出、日志、对象、筛选与分页 | Windows 本机 COM | `tests/Program.cs` 使用可控的 Workspace，`tests/com.mjs` 使用真实 SAS |
| ODS PNG 图形 | Windows 本机 COM | 上方 SGPLOT 示例，检查图表面板 |

语言服务按源文件文本工作。括号、引号、注释等诊断只覆盖一部分语法，宏展开和实际执行结果以 SAS 日志为准。语言服务诊断支持中文和英文，函数及过程说明沿用 SAS 的英文参考资料。

## 构建资源与进程

- `scripts/catalog.mjs` 按提交和 SHA-256 校验 Apache-2.0 授权的 SAS 官方参考资料，提取过程、语句与函数索引，编入程序集。首轮构建需访问 GitHub 的 codeload 和 NuGet。源归档保存在本项目的 `obj/reference`，相同锁定版本可复用。安装包包含 SAS 资料和 .NET 运行时的许可声明。运行时无需下载。
- 声明式插件 `io.github.caovc.sas` 使用 Lithe Core `0dfed6a` 的 API 0、`languages` 0 和 `languageServers` 1。唯一权限 `languageServer.launch` 用于 `--lsp`，标准输入输出使用 LSP 帧。宿主和 Core 在 `plugins/io.github.caovc.sas/host` 记录启动成功或解析、启动、退出、初始化和超时错误。日常补全与悬停不记录成功事件。
- `--session OUTPUT_DIR` 使用工作台会话协议，每行一条 JSON，按顺序处理请求。语言服务与会话均不写入安装目录。COM 在 STA 线程上运行，停止或输入流关闭时释放 ADO 连接和 Workspace。SAS 业务日志经会话返回给工作台。
