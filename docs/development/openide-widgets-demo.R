# 在 R 会话中运行本文件以定义 openide_widget()，然后逐条执行
# openide_widget("dt")
# openide_widget("plotly")
# openide_widget("ggplotly")
# openide_widget("dygraphs")
# openide_widget("networkD3")
#
# 每个示例只需安装对应的包。ggplotly 还需要 ggplot2。
# 返回值也可以赋给变量，再从变量面板打开。脚本不会自动安装包。

openide_widget <- function(kind = c("dt", "plotly", "ggplotly", "dygraphs", "networkD3")) {
  kind <- match.arg(kind)
  if (kind == "dt") {
    cities <- data.frame(id = 1:33, city = c("上海", rep("杭州", 32)), score = 33:1)
    return(DT::datatable(cities, rownames = FALSE, extensions = "Select",
      selection = "none", options = list(pageLength = 10, select = "single")))
  }
  if (kind == "plotly") {
    scatter <- plotly::plot_ly(iris, x = ~Sepal.Length, y = ~Petal.Length,
      color = ~Species, type = "scatter", mode = "markers", marker = list(size = 9),
      colors = c("#2366C9", "#007D68", "#A94070"))
    return(plotly::layout(scatter, title = "Iris · Sepal and petal length"))
  }
  if (kind == "ggplotly") {
    p <- ggplot2::ggplot(mtcars, ggplot2::aes(wt, mpg, color = factor(cyl))) +
      ggplot2::geom_point(size = 3) + ggplot2::theme_minimal() +
      ggplot2::labs(title = "Fuel efficiency by vehicle weight", color = "Cylinders")
    return(plotly::ggplotly(p))
  }
  if (kind == "dygraphs") {
    series <- dygraphs::dygraph(AirPassengers, main = "Monthly airline passengers",
      ylab = "Passengers (thousands)")
    return(dygraphs::dyRangeSelector(series))
  }
  edges <- data.frame(from = c(0, 0, 1, 1, 2), to = c(1, 2, 3, 4, 4), value = c(52, 48, 45, 7, 48))
  nodes <- data.frame(name = c("Visits", "Cart", "Browse", "Orders", "Exit"))
  networkD3::sankeyNetwork(Links = edges, Nodes = nodes, Source = "from", Target = "to",
    Value = "value", NodeID = "name", nodeWidth = 24, fontSize = 15)
}
