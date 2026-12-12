# OpenIDE 桌面版本

OpenIDE 从 0.1.0 开始独立编号。当前预览包来自 GitHub Actions。仓库中的版本号表示开发目标，实际发布记录以 [OpenIDE Releases](https://github.com/caovc/openide/releases) 为准。

[桌面清单](../../desktop/viva.toml)中 `[app]` 的 `version` 供「关于」、`openide --version` 和安装包共同使用。正式发布使用 `desktop-v<version>` 标签，发布脚本会检查标签与清单一致。自动构建可加 `-autobuild.<时间戳>` 后缀。R 插件、ACP 插件、Viva 和内核各自维护版本。

从原项目继承的[历史发布说明](upstream/)仅作溯源。准备 OpenIDE 正式发布时，用[双语模板](TEMPLATE.md)在本目录撰写 `v<version>.md`，逐项核对本次构建产物和已验证平台。

旧预览若显示 0.8.32，请用新的 OpenIDE 安装包手动替换。两次预览使用同一个 OpenIDE 应用标识，无需删除用户设置。
