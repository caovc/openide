# %% 1  同名的两张 iris 表
# 在新会话中从上到下按 Shift+Enter。请勿在存有重要对象的会话里试用清空。
# 在「变量」中切换全局环境与 package:datasets，分别查看 6 行和 150 行的 iris。
{
  if (any(c("iris", "iris_lengths", "iris_groups", ".iris_note") %in% ls(all.names = TRUE))) {
    stop("已有同名对象。请在新会话中运行，或直接查看下一单元。")
  }
  iris <- datasets::iris[c(1, 2, 51, 52, 101, 102), ]
  iris_lengths <- iris$Sepal.Length
  iris_groups <- split(iris, iris$Species)
  .iris_note <- "每个品种取前两行"
  c(global = nrow(iris), datasets = nrow(datasets::iris))
}

# %% 2  搜索、类型筛选与隐藏对象
# 回到全局环境，搜索 iris，分别筛选数据表、向量和列表。
# 重置筛选条件后，将「隐藏名称（. 开头）」设为「仅显示」，应能看到 .iris_note。
stopifnot(
  identical(dim(iris), c(6L, 5L)), nrow(datasets::iris) == 150L,
  length(iris_groups) == 3L, all(vapply(iris_groups, nrow, integer(1)) == 2L),
  identical(iris_lengths, iris$Sepal.Length), nzchar(.iris_note)
)
table(iris$Species)
round(mean(iris_lengths), 2)

# %% 3  ?mean 查看函数文档
# OpenIDE 捕获控制台输出，并把帮助对象交给「帮助」面板。
# Rscript 直接运行时只检查查询结果，避免调用外部分页器或浏览器。
local({
  page <- (?mean)
  stopifnot(inherits(page, "help_files_with_topic"), length(page) > 0L)
  if (interactive() || sink.number() > 0L) page
})

# %% 4  help(package = "stats") 浏览包索引
local({
  index <- help(package = "stats")
  stopifnot(inherits(index, "packageInfo"), identical(index$name, "stats"))
  if (interactive() || sink.number() > 0L) index
})

# %% 5  ??median 搜索相关主题
local({
  results <- (??median)
  hits <- results$matches
  stopifnot(inherits(results, "hsearch"),
            any(hits[, "Package"] == "stats" & hits[, "Topic"] == "median"))
  if (interactive() || sink.number() > 0L) results
})
