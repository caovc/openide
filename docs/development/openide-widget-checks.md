# R 网页组件和 Shiny 实测

2026-12-19 在 Linux 上用 R 4.5.0 和 Chromium 156 复测。五个 htmlwidgets 示例在查看器资源通路和外部浏览器各运行一次。使用 OpenIDE 的 Ark 插件 0.2.4 与单独的 Rscript 各跑一轮，两轮共 20 项通过。另用交互式 Ark 会话验证了两个 Shiny 应用。

## 已验证的交互

[示例脚本](openide-widgets-demo.R)只定义函数。用 OpenIDE 打开项目，在 R 控制台依次执行以下两行。第二行换成表中任一调用即可切换示例。每例用到的包需预先安装。

```r
source("docs/development/openide-widgets-demo.R", encoding = "UTF-8")
openide_widget("dt")
```

| 示例 | 在查看器和浏览器分别检查 | 实测截图 |
| --- | --- | --- |
| `openide_widget("dt")`，DT 0.33 | 33 行数据，每页 10 行。按 score 升序，首行 id 为 33，下一页首行为 23。搜索「上海」只剩 id 为 1 的行，点击可单选。使用 DT 的 Select 扩展。 | [筛选与选中](../screenshots/checks/widget-dt.png) |
| `openide_widget("plotly")`，plotly 4.10.4 | 显示 iris 的 150 个点。悬停查看物种和坐标，用工具栏放大后检查坐标范围。 | [散点图](../screenshots/checks/widget-plotly.png) |
| `openide_widget("ggplotly")`，plotly 和 ggplot2 | mtcars 的 32 个点均可渲染。悬停查看车重、油耗和气缸数，再放大。 | [转换后的图](../screenshots/checks/widget-ggplotly.png) |
| `openide_widget("dygraphs")`，dygraphs 1.1.1.6 | 悬停查看 1954 年 6 月的数值 264。拖动底部选择器缩小日期范围。 | [日期选择器](../screenshots/checks/widget-dygraphs.png) |
| `openide_widget("networkD3")`，networkD3 0.4.1 | 检查 5 个节点和 5 条连线，向上拖动 Browse 节点并检查位置变化。 | [桑基图](../screenshots/checks/widget-networkD3.png) |

每例均改变窗口宽度，检查组件是否重新布局。[自动化用例](../../desktop/internal/webpreview/widget_integration_test.go)用真实的 R 会话生成文件。查看器测试经由 Core 和面板使用的资源处理代码，再由无头 HTTP 测试服务交给 Chromium。外部测试直接访问[产品的本机预览服务](../../desktop/internal/webpreview/widget_browser.go)。[浏览器测试脚本](../../integrations/r/session/widget-browser.cjs)阻止跨站加载并检查脚本异常和资源错误。截图来自外部浏览器。

这些用例尚未覆盖 WKWebView、WebView2 和 Linux 原生嵌入控件的焦点、导航与多个项目间切换。真机复测还需检查默认浏览器启动、键盘操作、系统缩放、连续切换和清除历史后的行为。依赖远端地图瓦片或其他外部网络资源的组件需要另外验证。

## 在浏览器打开

在查看器选择历史条目，再点「在浏览器中打开」。每个静态组件用独立的本机地址提供当前页面及配套资源。新打开的浏览器页面有自己的缩放、选择和搜索状态。历史记录最多保留 25 项。清除该记录、记录被淘汰、会话退出或项目关闭后，本机地址不能再次加载。已经下载到浏览器的页面可能仍可操作。

临时网址仅供本机使用。分享结果时不要转发这个地址。只运行可信项目生成的交互脚本。

## Shiny 的启动和停止

进入可信的 R 布局后，等待 Ark 就绪。执行 `interactive()` 应看到 `TRUE`，直接输入 `interactive` 会打印函数定义。安装 shiny 后执行包文档中的示例。默认回调会把 Shiny 的本机地址交给系统浏览器，显式设置 `launch.browser = FALSE` 会关闭这一行为。

```r
if (interactive()) shiny::runExample("01_hello")
```

Linux 上使用 shiny 1.10.0 运行[真实应用测试](../../desktop/internal/webpreview/shiny_integration_linux_test.go)。测试捕获交给 `xdg-open` 的本机地址，再用无头 Chromium 打开。把分箱数从 30 改成 6，直方图随之重绘。通过 Ark 中断应用后，原 R 进程继续运行，变量 `shiny_state` 仍为 42，监听端口已释放。此测试没有操作系统默认浏览器选择器。这个示例使用外部浏览器，内嵌 HTML 查看器不会自动显示它。

在已安装 shiny 的 R 会话中执行以下命令。项目工作目录应为仓库根目录。

```r
source("docs/development/openide-shiny-demo.R", encoding = "UTF-8")
```

[Shiny 示例](openide-shiny-demo.R)在当前 R 会话中运行，监听 127.0.0.1 的空闲端口，将页面交给外部浏览器。使用 shiny 1.10.0 测试时，浏览器首次显示输入 20、输出 40。把输入改为 21 后，结果变为 [42](../screenshots/checks/widget-shiny.png)。点「停止应用」后原会话可以继续计算，服务端口已释放。

### 从查看器运行本地应用

1. 在可信的本地项目中打开并保存 `app.R`。双文件应用需在同一目录保存 `ui.R` 和 `server.R`，再选中其中一个文件。目录中混用两种入口时，请明确选择 `app.R`。
2. 打开 **查看器**，点击绿色的 **运行 Shiny 应用**。当前 R 会话运行该应用并监听 `127.0.0.1` 的可用端口。
3. 状态变为运行中后，点击 **在查看器中打开**。若当前窗口无法隔离应用，使用 **在浏览器中打开**。工具栏上的 **在浏览器中打开 Shiny** 始终可用，悬停可核对本次监听地址。
4. 点击 **关闭 Shiny 预览** 只关闭页面。切换 R 会话也会关闭预览，回到原会话后可以重新打开。点击 **停止 Shiny 应用** 中断该次调用，或使用应用自身提供的停止操作。回到 R 控制台可继续使用原变量。

运行中的应用占用所属控制台。查看器只接受本次启动回调写入 Ark 私有目录的一次性地址。即使应用自行打印监听地址或启动日志超过 256 KiB，仍以该回执为准。每次预览使用独立的临时存储和本机代理，仅转发到该端口的网页资源和同源 WebSocket。外站资源、重定向、子框架、弹窗和下载均受限。需要这些功能时可选择系统浏览器。停止应用、撤销项目信任或关闭项目都会断开预览。预览不进入 htmlwidgets 历史，不会自动重连。

| 平台 | 内嵌预览 |
| --- | --- |
| Linux | 默认 X11 后端使用外部浏览器。GTK 后端可内嵌 Shiny。静态 htmlwidgets 在 WebKitGTK 2.52.6 上有[脚本加载问题](#复验静态-htmlwidgets)，遇到空白请用“在浏览器中打开”。 |
| Windows | 需要支持独立临时存储和按页面强制代理的 WebView2。尚待 Windows 真机验证。 |
| macOS | 当前 Viva 的 WKWebView 后端无法强制所有流量经过指定代理，使用外部浏览器。 |

[工作台测试](../../desktop/internal/workbench/science_shiny_visual_test.go)在 Linux 上使用 Ark 插件 0.2.6 与 shiny 1.10.0，向控制台额外输出一条错误的监听地址，检查打开的是实际监听端口。测试用替身记录网页打开和关闭，随后中断应用并核对进程号与变量。下方的 Chromium 和 WebKitGTK 测试另行验证页面交互。

## 重跑网页组件测试

先按[构建说明](../../README.zh-CN.md)准备工具链和 Core。安装 R 包 jsonlite、htmlwidgets、DT、plotly、ggplot2、dygraphs、networkD3。确保 Node 可以加载 playwright，并准备 Chromium。在仓库根目录运行以下命令。使用 Playwright 自带浏览器时可省略 `OPENIDE_TEST_CHROMIUM`。

```sh
export OPENIDE_TEST_WIDGETS=1
export OPENIDE_TEST_CHROMIUM=/usr/bin/chromium
export OPENIDE_WIDGET_SCREENSHOTS="$PWD/.artifacts/widget-checks"
./scripts/desktop/desktop-go.sh test -tags 'dev vivahead' -count=1 -timeout 13m \
  -run '^TestWidgetInteractions$' -v ./internal/webpreview
```

逐项核对五个组件的 `viewer` 和 `external` 子测试。未设置 `OPENIDE_TEST_WIDGETS` 时该用例会跳过。未指定 Ark 适配器时使用 Rscript。要通过实际的 Ark 会话运行，请预先安装或构建插件，将下面的适配器路径改为本机绝对路径。Linux 还可借助 shiny 和支持 `routeWebSocket` 的 Playwright 1.48 以上版本同时验证 Shiny。

```sh
export OPENIDE_TEST_ARK_ADAPTER="$PWD/.artifacts/integrations/r-language/io.github.caovc.r/bin/openide-ark-lsp"
export OPENIDE_TEST_SHINY=1
./scripts/desktop/desktop-go.sh test -tags 'dev vivahead' -count=1 -timeout 13m \
  -run '^Test(Widget(Interactions|ShinySession)|ShinyPreview.*|ShinyReceipt.*|ArkShinyReceiptLifecycle)$' -v \
  ./internal/webpreview ./internal/datasession
```

`TestWidgetShinySession` 用 Chromium 打开捕获的本机地址。`TestShinyPreviewSession` 让 Chromium 的网页资源和 WebSocket 均经过查看器的专用代理。两组测试依次打开仓库示例和官方直方图，在网页内停止前者，通过 Ark 中断后者。查看器再关闭并重新打开直方图，验证新的连接也能更新分箱数。两个应用结束后都检查原进程、原变量及端口。[回执测试](../../desktop/internal/datasession/shiny_integration_test.go)在同一内核中依次验证启动失败、启动日志超过 256 KiB 以及再次启动，逐次检查回执已清理。静态组件仍通过独立的只读资源通路加载。

### 复验 Linux 原生查看器

[原生窗口测试](../../desktop/internal/webpreview/shiny_native_linux_test.go)使用 Viva 的 GTK 后端，在 WebKitGTK 中打开仓库的 Shiny 示例。它先检查输入 20、输出 40，再改为 21，等输出更新到 42 才点击网页的停止按钮。最后在同一 R 进程中计算 `6 * 7`。

实测环境为 Debian 13、WebKitGTK 2.52.6、R 4.5.0、shiny 1.10.0 和 Ark 插件 0.2.6。准备 GTK 3、WebKitGTK 4.1、Xvfb、xauth 和 dbus-run-session，沿用上面的 `OPENIDE_TEST_ARK_ADAPTER`。在独立的虚拟显示器中执行以下命令。该测试无需 Chromium 或 Playwright。

```sh
OPENIDE_TEST_SHINY_GTK=1 xvfb-run -a dbus-run-session -- \
  ./scripts/desktop/desktop-go.sh test -tags 'dev vivagtk' -count=1 -timeout 3m \
  -run '^TestShinyPreviewNativeGTK$' -v ./internal/webpreview
```

### 复验静态 htmlwidgets

[GTK 集成测试](../../desktop/internal/webpreview/widget_native_linux_test.go)在同一个窗口中依次替换页面。它用[测试脚本](../../desktop/internal/webpreview/testdata/widget-gtk.js)核对 DT 的排序、翻页、焦点、搜索“上海”和选行，放大含 150 个点的 Plotly 与 32 个点的 ggplotly 图，拖动 dygraphs 的时间范围和 networkD3 的节点。关闭窗口后再次检查 Ark 的进程号、交互模式和计算结果。沿用上面的虚拟显示器和 Ark 设置，另装五种示例的依赖包。

```sh
OPENIDE_TEST_WIDGETS_GTK=1 xvfb-run -a dbus-run-session -- \
  ./scripts/desktop/desktop-go.sh test -tags 'dev vivagtk' -count=1 -timeout 5m \
  -run '^TestWidgetPreviewNativeGTK$' -v ./internal/webpreview
```

在 Debian 13、WebKitGTK 2.52.6、R 4.5.0 和 Ark 插件 0.2.7 上，当前锁定的 Viva `4871f65e66f4` 可复现 `dt: failed-initial`。Core 已返回脚本，GTK 自定义协议的 HTTP 响应头却少了 `Content-Type`。WebKitGTK 会按 `nosniff` 拒绝执行这些脚本。用独立 Viva 副本保留响应头后，上述五组操作全部通过，包括启用 Go 竞态检测的复测。正式构建仍使用原依赖。该问题与通过本机 HTTP 服务打开的 Shiny 及外部浏览器路径分开验收。
