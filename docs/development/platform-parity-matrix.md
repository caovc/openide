# macOS / Windows 功能矩阵

[当前仓库的平台能力清单](../../shared/platform-feature-matrix/features/)随代码一起维护。用下方命令生成当前提交的 HTML、Markdown、CSV 和 JSON 视图。

PR 对应的矩阵可在 **Verify Platform Feature Matrix** 工作流中下载。

源数据位于 [能力目录](../../shared/platform-feature-matrix/features/)，维护方式见 [功能对齐说明](platform-parity.md)。

本地运行 `node scripts/platform-feature-matrix/generate-platform-feature-matrix.mjs`，打开 `.artifacts/platform-feature-matrix/index.html`。生成文件不提交到 Git。
