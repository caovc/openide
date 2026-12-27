# 数据科学工作台界面检查

2026-12-12 在 Linux 环境用 Viva 无头工作台采集。重点检查相同数据在不同宽度、语言和主题下能否看清、辨认和操作。图标编号见[对照表](openide-science-icons.md)，表格中的数据正确性另按[验收清单](openide-grid-gap.md)核对。

## 布局、菜单与会话设置

- 把 R 或 SAS 控制台放在底部和右侧，分别检查 240、430、560 点宽度下的中英文标题。空间不足时状态可缩成圆点，悬停仍能看见说明。多标签可切换为下拉菜单，所有面板和当前会话动作仍能访问。
- 拖动项目树边缘，在 160、176、208、320 点宽度检查标题、更多菜单和隐藏按钮。定位和刷新按空间收起，全部展开和全部折叠成对移入菜单。试着从菜单展开或折叠目录，再拉宽面板，确认操作回到标题栏。

| 检查场景 | 浅色 | 深色 |
| --- | --- | --- |
| R 预设，单独隐藏包管理，保留变量 | [中文](../screenshots/checks/science-profile-options-r-light-zh-Hans.png) | [英文](../screenshots/checks/science-profile-options-r-dark-en.png) |
| SAS 预设，单独隐藏任务，保留流程 | [中文](../screenshots/checks/science-profile-options-sas-light-zh-Hans.png) | [英文](../screenshots/checks/science-profile-options-sas-dark-en.png) |
| 640 × 520 的数据科学菜单，两个设置入口都能直接看到 | [英文](../screenshots/checks/compact-science-menu-light.png) | [中文](../screenshots/checks/compact-science-menu-dark.png) |
| R 设置，实际查找程序、自动补全和管道选择 | [默认](../screenshots/checks/science-settings-r-light-default.png) | [默认](../screenshots/checks/science-settings-r-dark-default.png) |
| R 路径校验，错误信息和按钮不能重叠 | [无效路径](../screenshots/checks/science-settings-r-light-invalid.png) | [无效路径](../screenshots/checks/science-settings-r-dark-invalid.png) |

对照 [SAS 布局](../screenshots/checks/science-profile-preview-light-zh-Hans.png)和[两倍缩放小窗口](../screenshots/checks/science-profile-switch-2x.png)。项目名变长时，标题栏应保留两个切换按钮和选择面板的入口，侧栏最后一个按钮应位于状态栏上方。SAS 设置分别检查 [Windows 界面样例](../screenshots/checks/science-settings-sas-light-default.png)和[其他平台说明](../screenshots/checks/science-settings-sas-platform-default.png)。

[空白编辑区中的 R 控制台与 Ark 状态](../screenshots/checks/openide-r-console-ark.png)来自 Linux 桌面测试，采用两倍缩放。点开右下角的语言服务菜单，检查插件版本和就绪状态。按顺序输出的文字、警告、计算结果都应出现在控制台中。测试中的项目目录和包库为临时路径。

1. 打开可信本地 R 项目，确认控制台自动启动、底栏语言服务就绪。关闭「自动启动 R 会话」后重新打开项目，确认只能手动启动控制台。重新开启并进入 R 布局，运行 `x <- 21`，在控制台输入 `x * 2`，暂时不要提交。切到 SAS，确认日志和逻辑库没有显示 R 的内容。R 布局仅用控制台显示输出、消息、警告和错误，面板选择和菜单均不应有日志入口。切回 R 后提交草稿，结果应为 42。
2. 在 R 布局中移动历史、关闭包管理并调整右侧宽度，切换到 SAS 后单独隐藏结果。重新打开同一项目，应沿用最后选择的布局。只恢复当前布局，另一套布局及普通项目保持原样。
3. 隐藏当前可见的分析页签，同组仍有页签时应自动显示其一。恢复终端按钮时，终端应保持关闭。执行计算或等待代理授权时，不允许更换布局。
4. 保存 `Rscript` 或 SAS 服务的绝对路径后检查当前会话及下次启动。清空路径并点「应用路径」可恢复自动查找。关闭 R 自动补全后按 Ctrl+空格应仍有提示。在 Windows 的 SAS 设置中开启「保持当前面板」，运行脚本后焦点应留在原面板。

[紧凑窗口中的 SAS 逻辑库和 Git](../screenshots/checks/chrome-stripe-sas-git-light-compact.png)可同时选中。检查蓝色背景的间距、键盘焦点、滚动可达性以及拖放位置。右侧帮助和背景弹窗按相同规则复测。

## 包管理和变量

- [多类型筛选](../screenshots/checks/science-objects-filter-light-zh-Hans.png)应显示环境、类别和命中数。确认清空全局用户对象时检查完整范围，包环境不可执行清空操作。
- [批量安装候选](../screenshots/checks/science-install-light-zh-Hans.png)使用离线测试索引。核对分隔符前的包名仍在，候选名、版本和来源对齐。选择候选只能补全，安装由底部按钮提交。
- [文档页内查找](../screenshots/checks/science-help-topic-dark-zh-find.png)检查命中计数、换行和示例代码高亮。复制示例时检查原始文本。
- [包项目构建](../screenshots/checks/science-build-light-zh-Hans.png)检查通用运行配置与包任务可同时访问，构建输出保留在底部。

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

对照[列概览、连续滚动和矩形选区的当前界面](openide-jetbrains-grid-gap.md#对照当前界面)，确认加载范围与匹配行数各自可读。

- [浅色列概览](../screenshots/checks/science-grid-profile-light-zh-Hans.png)和[深色列概览](../screenshots/checks/science-grid-profile-dark-en.png)基于当前页。检查缺失值、数值分布和样本范围的标注。
- [会话对象](../screenshots/checks/science-objects-dark-zh-Hans.png)、[运行中的 R 控制台](../screenshots/checks/science-interrupt-busy-dark-zh-Hans.png)和 [SAS 任务校验](../screenshots/checks/sas-tasks-validation-light-zh-Hans.png)分别检查对象层级、中断入口和校验反馈。
- [表头模式](../screenshots/openide-grid-headers.png)与[筛选值清单](../screenshots/openide-grid-values.png)分别检查两行文本和跨搜索勾选。列图标、排序方向、过滤按钮与调整列宽的边界需要分开命中。
- 连续绘制三张图后，在图表历史中打开缩略图。右下方面板宽度为 420 点时，最新两张排在首行，最早一张在第二行，三张图均可点击。用返回按钮保留原先的选择和缩放。
- 在图表面板中缩小显示比例，点「复制图表为图片」并粘贴到图像编辑器，确认仍是原始分辨率。按住复制按钮期间若出现新图，松开后剪贴板内容应保持不变。
- [图表导出菜单](../screenshots/checks/science-viewers-formats-dark.png)检查下拉菜单及格式选择。图形适配窗口、在编辑器中查看和在外部浏览器打开使用不同图形。
- [SAS 查询设计器](../screenshots/sas-tasks-query-light-zh-Hans.png)、[流程图及代码](../screenshots/checks/sas-flow-expanded-light-zh-Hans.png)与[窄窗口结果页](../screenshots/checks/openide-sas-narrow-light.png)检查长文件名、操作可达性及首行代码。日志面板单独测试 160、280 和 800 三种宽度，最窄时级别、搜索、操作各占一行。
- 在 [R 断点暂停画面](../screenshots/openide-r-debug.png)与 [SAS 程序画面](../screenshots/checks/openide-sas-narrow-light.png)对照项目树、编辑标签和底部路径。三个位置分别使用同一个蓝色 R 或青色 S 文件图标。另见[浅深色文件图例](../screenshots/science-icons/file.svg)。
- 完整布局见[浅色英文](../screenshots/openide-workspace-light.png)和[深色中文](../screenshots/openide-workspace-dark.png)。工作台案例使用 1440 × 900 逻辑像素，最小窗口案例使用 900 × 600，截图按两倍分辨率输出。局部面板测试保持窗口大小不变，仅改变停靠区宽度。

## 复测

从仓库根目录执行。先按 [R 插件说明](../../integrations/r/language/README.md)准备 Go、R、jsonlite 及 Ark 插件。测试使用临时项目。检查日志中的跳过项和输出目录里的实际图片。

```bash
node scripts/desktop/science-icon-preview.mjs --check
node scripts/desktop/science-icon-preview.mjs --html .artifacts/OpenIDE-Icons.html
export LITHE_VISUAL_OUTPUT_DIR="$PWD/.artifacts/science-ui"
mkdir -p "$LITHE_VISUAL_OUTPUT_DIR"
./scripts/desktop/with-ark.sh test -tags 'dev vivahead lithevisual' \
  -count=1 -v -timeout 15m -run '^Test(Science|SAS|VisualScience|VisualSAS|DesktopMenus|VisualDesktopMenus|NativeMenu|StatusBar|VisualStatusBar|VisualStatusPath|ChromeStripe|VisualChromeStripe)' ./internal/workbench
./scripts/desktop/desktop-go.sh test -tags 'dev vivahead lithevisual' \
  -count=1 -v -run '^Test(Visual)?ScienceSettings' ./internal/settingswindow
```

[包与变量对齐测试](../../desktop/internal/workbench/science_catalog_columns_test.go)检查实际文本和按钮的坐标、悬停信息与输入。另有[对象和字段类型映射](../../desktop/internal/workbench/science_icons_test.go)、[窄栏切换](../../desktop/internal/workbench/science_history_test.go)与 [SAS 窄栏测试](../../desktop/internal/workbench/science_sas_layout_test.go)。调试器相关用例另需真实的 R 和 Ark。

## 验证范围

本轮在 Linux 上分批执行回归和视觉用例，按顶层测试名去重，工作台共通过 304 项，无跳过项。其中 200 项属于数据科学和 SAS，其余覆盖菜单、项目、终端、代理历史、状态栏和设置保存等功能。上面的命令可复测与界面直接相关的部分。包含两倍缩放检查在内，共 27 项工作台测试生成了 157 张截图。设置窗口另有 6 张截图。本文列出供复核的代表场景。布局测试另行检查按钮坐标、选中状态和点击结果。

R 4.5.0 运行 `node --test integrations/r/session/session.test.mjs` 通过 42 项，包括 haven 数据、对象元数据和绑定识别。离线图册的 254 个完整编号逐项搜索都只显示对应条目。网页组件和 Shiny 的实测方式及适用边界见[浏览器测试记录](openide-widget-checks.md)。

截图以固定样例覆盖长短文本和空状态。真实 R 会话用于验证取数、对象、控制台、帮助和切换布局后的对象与草稿保留。SAS 界面使用模拟工作区，COM 和实际字段格式仍需在装有 SAS 的 Windows 机器上验证。Apple Silicon 预览构建另用 [AppKit 测试程序](../../desktop/internal/macmenu/testdata/menu_check.m)检查原生菜单和命令派发。原生窗口的键盘、焦点、弹窗和辅助功能需要在目标系统手工验收。
