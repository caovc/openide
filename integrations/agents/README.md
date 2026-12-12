# OpenIDE ACP

在现有 Agent 工具窗口使用 Codex 或 Claude Agent。插件使用固定版本的 Lithe Core Go SDK 和 `github.com/coder/acp-go-sdk`，通过标准输入输出连接 ACP v1。工具栏、对话、权限弹窗和主题均由桌面端绘制。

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

## 行为与边界

- 对话支持流式文本、工具调用、执行计划、文件链接、停止和权限选项。斜杠命令、模型、模式、推理强度和上下文用量由 Agent 实际上报的能力决定。
- 插件只向所选 CLI 传递文件 URI，未开放 ACP 客户端文件系统和终端接口。CLI 可以按自己的运行权限访问文件或执行程序。只有 CLI 发起的权限请求才会显示在 IDE 中，需核对 CLI 自身的沙箱和授权设置。
- 插件不会自动批准请求。取消、无法展示、收到无效选项或重复请求时会撤销对应授权请求。登录失败请回到 CLI 完成登录，再打开新会话。服务在初始化或取消时长时间无响应，也需重开会话。
- 当前使用 Core 原生 Agent 后端的进程和流管理。SDK 处理启动函数和回调诊断，插件不单独记录对话、密钥或文件内容。Agent 自己的认证、历史和日志由相应 CLI 管理。

## 验证

```sh
cd integrations/agents
go test -race -count=1 -timeout=30s ./...
go vet ./...
```

测试直接驱动 SDK 的逐行消息入口，涵盖握手、流式返回、权限、取消、配置和超时，无需登录。安装包会同时包含 ACP Go SDK 的 Apache 2.0 许可文本。
