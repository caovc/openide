# 数据科学工作台界面检查

2026-12-12 在 Linux 环境用 Viva 无头工作台采集。重点检查相同数据在不同宽度、语言和主题下能否看清、辨认和操作。图标编号见[对照表](openide-science-icons.md)，表格中的数据正确性另按[验收清单](openide-grid-gap.md)核对。

## 包管理和变量

| 同一工作台场景 | 调整前 | 调整后 |
| --- | --- | --- |
| 包名、版本、描述、加载状态和三个操作 | [调整前](../screenshots/checks/before-packages.png) | [调整后](../screenshots/checks/after-packages.png) |
| 变量类型、过滤、打开对象和结构检查 | [调整前](../screenshots/checks/before-variables.png) | [调整后](../screenshots/checks/after-variables.png) |

![带类型、层级和独立操作区的变量面板](../screenshots/checks/science-catalog-objects-light-zh-Hans-421.png)

同一列的起点不随相邻内容长度改变。子对象的缩进只占名称栏空间。已加载的包和可加载的包共用状态列。缩窄后先隐藏描述、版本等次要信息，悬停名称可以查看。宽度不足 216 个逻辑像素时，搜索框独占一行，包名和状态占第一行，版本与操作占第二行。

| 检查场景 | 浅色 | 深色 |
| --- | --- | --- |
| 655 宽包列表，验证版本与操作对齐 | [英文](../screenshots/checks/science-catalog-packages-light-en-655.png) | [中文](../screenshots/checks/science-catalog-packages-dark-zh-Hans-655.png) |
| 160 宽包列表，验证搜索、加载、更新、删除可达 | [英文](../screenshots/checks/science-catalog-packages-light-en-160.png) | [中文](../screenshots/checks/science-catalog-packages-dark-zh-Hans-160.png) |
| 655 宽对象类型，验证矩阵、带标签向量、拟合模型、R6 和 S4 | [中文](../screenshots/checks/science-types-light-zh-Hans.png) | [英文](../screenshots/checks/science-types-dark-en.png) |
| SAS 字段，核对字符、数值、百分比、金额和日期 | [中文](../screenshots/checks/science-sas-library-light-zh-Hans.png) | [英文](../screenshots/checks/science-sas-library-dark-en.png) |
| 执行和帮助分离，验证窄栏页签和按钮 | [帮助](../screenshots/checks/science-help-narrow-light-en.png) | [历史](../screenshots/checks/science-history-narrow-dark-zh-Hans.png) |
| 控制台，区分字段、函数和命名空间候选 | [包导出名](../screenshots/checks/science-console-namespace-light-en.png) | [数据框字段](../screenshots/checks/science-console-columns-dark-zh-Hans.png) |

## 数据查看和分析

- [表头模式](../screenshots/openide-grid-headers.png)与[筛选值清单](../screenshots/openide-grid-values.png)分别检查两行文本和跨搜索勾选。列图标、排序方向、过滤按钮与调整列宽的边界需要分开命中。
- [图表导出菜单](../screenshots/checks/science-viewers-formats-dark.png)检查下拉菜单及格式选择。图形适配窗口、在编辑器中查看和在外部浏览器打开使用不同图形。
- [SAS 查询设计器](../screenshots/sas-tasks-query-light-zh-Hans.png)、[流程图及代码](../screenshots/checks/sas-flow-expanded-light-zh-Hans.png)与[窄窗口结果页](../screenshots/checks/openide-sas-narrow-light.png)检查长文件名、操作可达性及首行代码。日志面板单独测试 160、280 和 800 三种宽度，最窄时级别、搜索、操作各占一行。
- 在 [R 断点暂停画面](../screenshots/openide-r-debug.png)与 [SAS 程序画面](../screenshots/checks/openide-sas-narrow-light.png)对照项目树、编辑标签和底部路径。三个位置分别使用同一个蓝色 R 或青色 S 文件图标。另见[浅深色文件图例](../screenshots/science-icons/file.svg)。
- 完整布局见[浅色英文](../screenshots/openide-workspace-light.png)和[深色中文](../screenshots/openide-workspace-dark.png)。工作台案例使用 1440 × 900 逻辑像素，最小窗口案例使用 900 × 600，截图按两倍分辨率输出。局部面板测试保持窗口大小不变，仅改变停靠区宽度。

## 复测

从仓库根目录执行。先按 [R 插件说明](../../integrations/r/language/README.md)准备 Go、R、jsonlite 及 Ark 插件。测试使用临时项目。检查日志中的跳过项和输出目录里的实际图片。

```bash
node scripts/desktop/science-icon-preview.mjs --check
node scripts/desktop/science-icon-preview.mjs --html .artifacts/OpenIDE-Icons.html
node integrations/r/language/package.mjs
export OPENIDE_TEST_R=1
export OPENIDE_TEST_R_PLUGIN="$PWD/.artifacts/integrations/r-language/io.github.caovc.r"
export LITHE_VISUAL_OUTPUT_DIR="$PWD/.artifacts/science-ui"
mkdir -p "$LITHE_VISUAL_OUTPUT_DIR"
./scripts/desktop/desktop-go.sh test -tags 'dev vivahead lithevisual' \
  -count=1 -v -timeout 15m -run '^Test(Science|SAS|VisualScience|VisualSAS)' ./internal/workbench
```

[包与变量对齐测试](../../desktop/internal/workbench/science_catalog_columns_test.go)检查实际文本和按钮的坐标、悬停信息与输入。另有[对象和字段类型映射](../../desktop/internal/workbench/science_icons_test.go)、[窄栏切换](../../desktop/internal/workbench/science_history_test.go)与 [SAS 窄栏测试](../../desktop/internal/workbench/science_sas_layout_test.go)。调试器相关用例另需真实的 R 和 Ark。右键菜单、快捷键、焦点、系统对话框和辅助功能仍需在目标平台实际操作。

## 验证范围

本轮桌面代码与 [9a86755](https://github.com/caovc/openide/commit/9a86755) 一致。上述工作台用例共通过 138 项顶层测试，其中有 18 项视觉测试，生成 117 张截图，没有跳过项。截图用于抽查，布局测试另行检查坐标和操作。R 4.5.0 运行 `node --test integrations/r/session/session.test.mjs` 通过 38 项，包括 haven 数据、对象元数据和绑定识别。离线图册的 242 个完整编号逐项搜索都只显示对应条目。

截图以固定样例覆盖长短文本和空状态，另用真实 R 会话验证取数、对象、控制台与帮助。SAS 工作台截图取自模拟工作区，需在装有 SAS 的 Windows 机器检验 COM 和实际字段格式。AI 对话、附件、命令菜单和历史页做了抽样检查。这里没有把未检查过的插件、所有字体组合或 macOS 原生窗口行为列为通过。
