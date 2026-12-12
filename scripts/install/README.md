# 安装 OpenIDE 桌面版

## Linux

在仓库根目录执行 `sh scripts/install/linux.sh`，默认安装到当前用户的 `~/.local`。可以用 `--prefix /绝对路径` 指定其他目录。运行 `sh scripts/install/linux.sh uninstall` 可卸载，指定过安装目录时应沿用同一 `--prefix`。卸载保留项目和本地设置。

在线安装和卸载都需要仓库已发布稳定更新源。脚本只接受 `caovc/openide` 的 `desktop-v<版本>` 发布包，检查应用 ID、稳定通道、目标架构及 SHA-256 后，再运行压缩包内的安装程序。

在发布首个稳定版之前，可以在已配置构建环境的 Linux 主机上从源码打包，直接使用包内脚本安装。以下命令适用于默认的本机架构和版本。

```sh
make package FORMAT=tar.gz NO_SIGN=1
arch="$(go env GOARCH)"
version="$(make --no-print-directory -s -C desktop version)"
stem="openide-$version-linux-$arch"
dest="$(mktemp -d)"
tar -xzf "dist/desktop/linux-$arch/$stem.tar.gz" -C "$dest"
sh "$dest/$stem/install.sh" install --prefix "$HOME/.local"
```

保留解压目录，卸载时可直接运行 `sh "$dest/$stem/install.sh" uninstall --prefix "$HOME/.local"`。安装后菜单项位于 `share/applications/openide.desktop`，图标位于 `share/icons/hicolor/256x256/apps/openide.png`。

## Windows

在已配置 Windows 构建工具的主机上运行 `make build`。构建脚本调用仓库锁定的 Viva 工具，使用 `desktop/viva.toml` 和 `desktop/assets/icon.png` 为 `.artifacts/desktop/bin/openide.exe` 嵌入图标和版本资源。安装器和运行时使用相同的 `io.github.caovc.openide` 标识注册文件关联。

## 桌面更新

开发版、本地包及未配置验签公钥的包均不会自动更新。正式发布时为 OpenIDE 单独配置 `VIVA_UPDATE_KEY` 密钥和 `LITHE_UPDATE_PUBLIC_KEYS` 公钥。稳定版和 AutoBuild 分别读取 GitHub 仓库 `caovc/openide` 下 `desktop-update-feed` 发布中的 `stable.json` 和 `autobuild.json`。客户端验证签名、应用 ID 和通道。

桌面更新默认只走 GitHub，插件市场的镜像偏好保留。只有同时配置仓库变量 `CNB_MIRROR_REPO` 和密钥 `CNB_TOKEN`，发布工作流才向指定的 CNB 仓库同步。同步后若要让桌面端自动使用该镜像，需在 `desktop/internal/buildinfo/update.go` 设置对应的三个 CNB 地址。
