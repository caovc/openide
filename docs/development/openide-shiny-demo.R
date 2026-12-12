# 在项目根目录的 R 控制台运行
# source("docs/development/openide-shiny-demo.R", encoding = "UTF-8")
# 使用预览包时把脚本复制到项目根目录，运行 source("OpenIDE-Shiny-Demo.R", encoding = "UTF-8")
# 首次使用前如有需要，先在控制台运行 install.packages("shiny")。
#
# Shiny 会自动选择空闲端口，只监听本机，并在默认浏览器打开页面。
# 运行期间这个 R 会话会一直忙碌。把 20 改成 21，结果应从 40 变成 42。
# 单击网页上的“停止应用”后即可继续使用控制台。只关闭网页不会停止应用，
# 若误关网页，请重新打开页面停止应用，或在 macOS 和 Linux 中断当前命令。
# 在 Windows 强制停止整个 R 会话会丢失内存中的对象。

local({
  if (!requireNamespace("shiny", quietly = TRUE)) {
    stop('请先运行 install.packages("shiny")。', call. = FALSE)
  }

  app <- shiny::shinyApp(
    ui = shiny::fluidPage(
      shiny::titlePanel("OpenIDE Shiny demo"),
      shiny::numericInput("n", "输入一个数字", value = 20),
      shiny::strong("两倍的值"),
      shiny::textOutput("result"),
      shiny::hr(),
      shiny::actionButton("stop", "停止应用"),
      shiny::p("停止后，请返回 OpenIDE 的 R 控制台。")
    ),
    server = function(input, output, session) {
      output$result <- shiny::renderText({
        shiny::req(is.finite(input$n))
        2 * input$n
      })
      shiny::observeEvent(input$stop, {
        shiny::stopApp("stopped")
      }, ignoreInit = TRUE)
    }
  )

  shiny::runApp(app, host = "127.0.0.1", port = NULL, launch.browser = TRUE)
  cat("OpenIDE Shiny demo stopped\n")
})
