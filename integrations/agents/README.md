# OpenIDE ACP

在现有 Agent 工具窗口使用 Codex 或 Claude Agent。插件使用固定版本的 Lithe Core Go SDK、`github.com/coder/acp-go-sdk` 和官方 MCP Go SDK，通过标准输入输出连接 ACP v1 与 MCP。工具栏、对话、权限弹窗和主题均由桌面端绘制。

## 安装

在仓库根目录用 Bash、Go 1.27.4 和 Info-ZIP 构建当前系统的插件。首次构建会准备桌面端固定的 Core 源码和 Go 模块。

```sh
bash integrations/agents/build.sh
```

1. 在 IDE 的插件设置中选择「从磁盘安装插件」，打开 `.artifacts/integrations/agents.zip`。核对启动后端、运行 Agent 和读写原生会话的权限后启用。
2. 按需安装 [Codex ACP](https://github.com/agentclientprotocol/codex-acp) 或 [Claude Agent ACP](https://github.com/agentclientprotocol/claude-agent-acp)。下面两组 npm 命令任选一组，已用 Node.js 24 验证版本探测和初始化。

```sh
npm install -g @agentclientprotocol/codex-acp@2.14.0
codex-acp --version
```

```sh
npm install -g @agentclientprotocol/claude-agent-acp@0.117.1
claude-agent-acp --version
```

3. 按所选服务的说明在同一用户账户中登录 Codex CLI 或 Claude Code。确保 IDE 启动环境的 PATH 能找到相应的 ACP 命令和 Node.js。更新 PATH 后重新启动 IDE。
4. 打开受信任的本地项目，在 Agent 窗口选择 **Codex (ACP)** 或 **Claude Agent (ACP)** 并新建对话。可先让它解释一个 R 函数，再附加项目文件。请确认当前项目的数据可以交给选定服务处理。

## 操作当前 R 或 SAS 会话

在受信任的本地项目中新建或继续对话时，插件会寻找与项目对应的桌面窗口。发现唯一可用窗口后，插件在 ACP 的 `session/new` 或 `session/load` 中注册 `openide` 工具服务。Agent 通过标准输入输出启动插件自身的 `--openide-mcp` 模式。无需单独安装或配置 MCP 服务。

可以让 Agent “用 OpenIDE 查看当前会话，运行 `iris_df <- datasets::iris`，在表格查看器打开 iris_df 前 20 行”，或者在 Windows 的 SAS 会话中让它“查看 SASHELP.CLASS 的列，按第 3 列倒序显示前 10 行”。每次读取或执行都需要在 IDE 中单独批准。请检查目标项目、工具、代码和数据范围。允许执行的代码可以读写文件、访问网络或更改会话，返回的数据会交给所选 Agent。

| 工具 | 参数与行为 |
| --- | --- |
| `session_status` | 查看当前语言、会话运行状态和对象等数量 |
| `session_log` | `lines` 可选，默认 100，最多 1,000 行，日志片段最多 32 KiB |
| `r_objects`、`r_packages`、`sas_libraries` | 列出当前 R 对象、已安装的 R 包或 SAS 库 |
| `r_execute`、`sas_execute` | `code` 为要执行的完整代码，最多 64 KiB |
| `r_table`、`sas_table` | `name` 为对象名或 `库名.表名`，可分页、筛选、排序，传 `show: true` 在 IDE 打开表格 |
| `r_help` | `query` 为 R 帮助主题 |
| `r_plot` | `index` 从 1 开始，默认当前图。在 IDE 中显示，返回序号和总数 |
| `r_widget` | `name` 为当前 R 会话已有的 htmlwidget 对象名 |
| `sas_columns` | `name` 为 SAS 的 `库名.表名`，返回列信息 |

表格参数 `offset`、`columnOffset` 从 0 开始。`limit` 默认 100 行，上限 500 行。`columnLimit` 默认 30 列，上限 100 列。R 单页最多 25,000 个单元格。`query` 按文本在全部列中搜索，忽略大小写。R 搜索词上限为 4,096 个 UTF-8 字节，SAS 搜索词上限为 512 个 UTF-16 码元，且不能包含控制字符。`sortColumn` 是从 1 开始的绝对列号，0 表示不排序。`descending` 控制降序。单次工具返回值最多 256 KiB JSON，数据过大时请缩小范围。

列筛选 `filters` 最多 8 项，按 AND 合并，`column` 从 1 开始且按全表编号。区间用 `between` 配合 `value` 与 `upper`，多选用 `in` 或 `not_in` 配合最多 100 项的 `values`，缺失判断用 `missing` 或 `present`。先指定 `sortColumn`，再用 `sortKeys` 追加最多 3 个互不重复的排序键。例如，按 iris 的 Species 和 Sepal.Length 筛选两类记录，并按两列排序。

```json
{
  "name": "iris",
  "filters": [
    {"column": 5, "op": "in", "values": ["setosa", "versicolor"]},
    {"column": 1, "op": "between", "value": "4.9", "upper": "5.4"}
  ],
  "sortColumn": 1,
  "descending": true,
  "sortKeys": [{"column": 2}],
  "limit": 10,
  "show": true
}
```

调用时须传入具体条件。工具不会自动复制活动标签的草稿或读取已暂停的条件。确认框展示实际范围和条件。返回内容含所选页的列头、可用行名、匹配行数与总列数。复杂单元格的展开明细和过滤前的源总行数保留在 IDE。旧版 SAS 桥无法确认筛选或排序能力时，操作会失败，请更新 `OpenIDE.Sas.exe`。

工具请求有 120 秒时限，同一项目同时只处理一个请求。取消会关闭尚未确认的请求。已经批准并开始执行的代码可能继续运行，需要在 IDE 中明确停止解释器。SAS 需要 Windows 和可用的本地 SAS COM 环境。

## 工作区隔离

- 桌面端只监听 `127.0.0.1` 的临时端口，每次启动都生成新的 TLS 证书和 256 位随机令牌。客户端验证该实例的证书，禁用代理和重定向。服务拒绝浏览器来源请求和不匹配的 Host。
- 系统用户缓存目录下的 `openide-bridge-v1` 按规范项目路径的 SHA-256 摘要分组。凭据文件原子发布，在 Unix 上目录权限为 0700、文件为 0600，在 Windows 上只向当前用户授予访问权。命令行仅携带项目摘要和实例编号。插件不会把令牌写入项目、Agent 配置或日志。能以同一系统账户读取缓存的其他进程也能发起申请，桌面端的逐次确认仍然必要。
- 项目关闭、撤销信任或凭据满 24 小时后，桥接停止。服务失联时，原对话不能自动连接另一个窗口。如果同一个项目开了多个可用窗口、缓存位于项目中或没有可用服务，普通 ACP 对话仍可使用。请关闭重复窗口，确认项目受信任并重新打开对话。

## 行为与边界

- 对话支持流式文本、工具调用、执行计划、文件链接、停止和权限选项。斜杠命令、模型、模式、推理强度和上下文用量由 Agent 实际上报的能力决定。
- 附件通过文件 URI 传给所选 CLI。插件未开放 ACP 客户端文件系统和终端接口。CLI 可以按自己的运行权限访问文件或执行程序，请核对 CLI 自身的沙箱和授权设置。CLI 的权限请求与上述 IDE 工具确认各自独立。
- 插件不会自动批准请求。取消、无法展示、收到无效选项或重复请求时会撤销对应授权请求。登录失败请回到 CLI 完成登录，再打开新会话。服务在初始化或取消时长时间无响应，也需重开会话。
- 当前使用 Core 原生 Agent 后端的进程和流管理。SDK 处理启动函数和回调诊断，插件不单独记录对话、密钥或文件内容。Agent 自己的认证、历史和日志由相应 CLI 管理。

## 验证

```sh
cd integrations
go test -race -count=1 -timeout=30s ./bridge
go vet ./bridge
cd agents
go test -race -count=1 -timeout=30s ./...
go vet ./...
```

测试直接驱动 SDK 的逐行消息入口，涵盖握手、流式返回、权限、取消、配置和超时。`TestACPToMCPChildAndDesktopBridge` 使用 ACP 返回的命令启动实际 MCP 子进程，验证工具列表、批准与拒绝、参数校验、取消和失联。测试中的工作区和授权处理器独立创建，无需登录。安装包包含 ACP、MCP SDK 及相关依赖的许可文本。
