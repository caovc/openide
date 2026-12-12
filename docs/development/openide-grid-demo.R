# OpenIDE 数据表手动验收样例，配合本目录的 openide-grid-gap.md 使用。
# 在一次性项目中从仓库根目录运行，重复执行会重新创建同名样例对象。
# Rscript --vanilla docs/development/openide-grid-demo.R
# 在 R 控制台运行 source("docs/development/openide-grid-demo.R", encoding = "UTF-8")
# 使用预览包时把脚本复制到项目根目录，运行 source("OpenIDE-Grid-Demo.R", encoding = "UTF-8")
# 然后逐条运行 View(demo)、View(other) 或 View(head(demo))。

# GRID-001 至 008、021、027、040、048、060 至 062
# 保持基表与 openide-r-gap.md 一致。所有额外属性和特殊值都放在副本中。
demo <- data.frame(
  id = 1:120,
  group = rep(c("A", "B", "C"), 40),
  "净 额" = rep(c(10, NA, 30, 10), 30),
  check.names = FALSE, stringsAsFactors = FALSE
)
other <- head(demo, 3)
nested <- list(a = list(data = demo), a = other, "无名" = list(1, 2))
demo_empty <- demo[0, ]
demo_named <- demo
row.names(demo_named) <- sprintf("r%03d", demo$id)
attr(demo_named, "variable.labels") <- c("原编号", "组别", "净额（元）")
attr(demo_named$id, "label") <- "研究编号"

# GRID-009。可在变量树中分别打开 matrix_cases 的子项。
demo_matrix <- matrix(1:12, nrow = 4,
  dimnames = list(c("北区", "东区", "东区", "南区"), c("id", "计数", "得分")))
matrix_cases <- list(
  unnamed = unname(demo_matrix), one_row = demo_matrix[1, , drop = FALSE],
  one_column = demo_matrix[, 2, drop = FALSE], empty = demo_matrix[0, , drop = FALSE]
)

# GRID-010 至 016、023、036、064 至 065。两列同名但位于不同列页。
wide <- as.data.frame(lapply(1:65, function(j) 1000L * j + demo$id))
names(wide) <- paste0("c", 1:65)
wide_dup <- wide
attr(wide_dup[[1]], "label") <- "研究编号"
attr(wide_dup[[31]], "label") <- "组别"
names(wide_dup)[c(1, 31)] <- "code"

# GRID-012、017 至 019、031 至 033。观察数值、文本、类别与时间的不同排序。
demo_types <- data.frame(
  id = 1:6,
  number = c(2, 10, 100, -12.5, NA, NaN),
  special = c(NA, NaN, Inf, -Inf, 0, 1),
  text = c("02", "10", "100", "", " ", "NA"),
  pattern = c("Alpha", "alphabet", "xAlpha", "a.b", "a*b", NA),
  flag = rep(c(TRUE, FALSE, NA), 2),
  group = factor(rep(c("A", "B", "C"), 2), levels = c("C", "A", "B", "D")),
  grade = ordered(rep(c("低", "中", "高"), 2), levels = c("低", "中", "高")),
  day = as.Date("2024-02-28") + 0:5,
  utc = as.POSIXct("2024-02-29", tz = "UTC") + c(-1, 0, 1, 86399, 86400, NA),
  sas_day = c(0, 1, 2, 10, 100, NA),
  agreement = c(1, 0, 2, 1, NA, 0),
  all_missing = NA_real_, constant = 7,
  stringsAsFactors = FALSE
)
attr(demo_types$sas_day, "format.sas") <- "DATE9."
attr(demo_types$agreement, "label") <- "同意"
attr(demo_types$agreement, "labels") <- c(Yes = 1)
attr(demo_types$agreement, "format.sas") <- "BEST8."
attr(demo_types$agreement, "format.spss") <- "F8.0"
attr(demo_types$agreement, "format.stata") <- "%9.0g"
attr(demo_types$number, "label") <- "金额\n（元）"
attr(demo_types$constant, "label") <- strrep("长标签", 100)

# GRID-020 至 021。对照列表内容、矩阵行和嵌套数据框的相同源位置。
demo_complex <- data.frame(id = 1:7, row.names = paste0("visit-", 1:7))
demo_complex$items <- I(list(
  NULL, numeric(), c(2, NA, 10), other,
  list(name = "甲, 乙", scores = 1:10, readings = demo_matrix), NA_real_, NaN
))
demo_complex$bounds <- I(cbind(low = 1:7, high = 11:17))
demo_complex$pair <- data.frame(group = demo$group[1:7], amount = demo[["净 额"]][1:7])
demo_complex$when <- as.POSIXlt(as.POSIXct("2024-02-29", tz = "UTC") + 0:6)

# GRID-024、028、068。稀有值分布在两个分块的交界处和表末。
demo_choices <- data.frame(
  id = 1:8193, n99 = rep_len(1:99, 8193), n100 = rep_len(1:100, 8193),
  n101 = rep_len(1:101, 8193), token = "常见", stringsAsFactors = FALSE
)
demo_choices$token[c(4096, 4097, 8193)] <- c("稀有甲", "稀有乙", "稀有丙")

# GRID-030、034、051、055、057。用纯文本编辑器核对导出文件中的公式样式文本。
demo_text <- data.frame(
  id = 1:16,
  value = c(NA, "NA", "", " ", "甲,乙", "O'Brien", '含"引号"', "中文",
            "第一行\n第二行\t🙂", strrep("汉", 6000), strrep("🙂", 256),
            paste0(strrep("🙂", 256), "x"), "a*b", "_", "?", "100%"),
  export = c("=1+1", "+1+1", "-1+1", "@sum(1)", "\t=1+1", " =1+1", "-12.5", rep("", 9)),
  stringsAsFactors = FALSE
)

# 可选的真实 haven 向量和包内 SAS 文件。脚本不联网，也不安装包。
if (requireNamespace("haven", quietly = TRUE)) {
  demo_haven <- data.frame(id = 1:4)
  demo_haven$code <- haven::labelled(c(1, 0, 2, NA), c(Yes = 1), label = "同意")
  demo_haven$stage <- haven::labelled_spss(
    c(1, 2, 9, NA), c(Open = 1, Done = 2), na_values = 9, label = "阶段"
  )
  demo_sas <- local({
    path <- system.file("examples", "iris.sas7bdat", package = "haven")
    if (nzchar(path)) haven::read_sas(path)
  })
  stopifnot(identical(attr(demo_haven$code, "label", exact = TRUE), "同意"),
            identical(which(is.na(demo_haven$stage)), 3:4))
}

# 独立核对样本量、排序、选择、分页及边界。临时计算不占用变量面板。
local({
  amount <- demo[["净 额"]]
  a <- demo$group == "A"
  ab <- demo$group %in% c("A", "B")
  valid <- which(a & !is.na(amount))
  ordered_ids <- demo$id[valid[order(-amount[valid], demo$id[valid])]]
  last_ids <- demo$id[ab & demo$id >= 101 & demo$id <= 120]
  reverse_names <- row.names(demo_named)[order(-demo_named$id)]
  stopifnot(
    identical(dim(demo), c(120L, 3L)), nrow(other) == 3, nrow(demo_empty) == 0,
    nrow(nested[[1]]$data) == 120, nrow(nested[[2]]) == 3,
    all(table(demo$group) == 40), sum(is.na(amount)) == 30,
    sum(amount == 10, na.rm = TRUE) == 60, sum(amount == 30, na.rm = TRUE) == 30,
    round(mean(amount, na.rm = TRUE), 2) == 16.67, sum(is.na(amount[1:100])) == 25,
    sum(a) == 40, length(valid) == 30, length(valid) / nrow(demo) == 0.25,
    ordered_ids[1] == 7, sum(ab) == 80, length(last_ids) == 13,
    identical(last_ids[c(1, 13)], c(101L, 119L)),
    sum(a | is.na(amount)) == 60, sum((a | is.na(amount)) & demo$id <= 12) == 6,
    identical(reverse_names[c(1, 101)], c("r120", "r020")),
    identical(dim(wide), c(120L, 65L)), wide$c31[119] == 31119,
    wide$c65[119] == 65119, wide$c65[120] == 65120,
    identical(which(names(wide_dup) == "code"), c(1L, 31L)),
    identical(which(demo_choices$token != "常见"), c(4096L, 4097L, 8193L)),
    nchar(demo_text$value[10], type = "bytes") > 16 * 1024,
    is.null(demo_complex$items[[1]]), nrow(demo_complex$items[[4]]) == 3
  )
})

cat(
  "样例数据校验通过。请在 R 控制台逐条运行以下命令核对查看器。\n",
  "View(demo)       120 行，净额缺失 30 行，非缺失均值 16.67。\n",
  "                 A 组非缺失 30 行，净额降序、id 升序首个 id 为 7。\n",
  "                 A 或 B 组且 id 在 101 至 120 之间共 13 行。\n",
  "View(demo_named) 按 id 降序核对 r120 和第二页的 r020。\n",
  "View(wide)       第 119 行 c31 为 31119，第 120 行 c65 为 65120。\n",
  "View(wide_dup)   第 1、31 列同名 code，标签分别为研究编号、组别。\n",
  "View(demo_types) 核对缺失、类型、闰日和来源格式。\n",
  "View(demo_complex) 查看第 4 行子表及第 5 行嵌套列表。\n",
  "View(demo_matrix) 核对重复行名。另可展开 matrix_cases。\n",
  "View(demo_text)  第 10 行为超过 16 KiB 的中文文本。\n",
  "View(demo_choices) 搜索稀有值，核对第 4096、4097 和 8193 行。\n",
  sep = ""
)
if (requireNamespace("haven", quietly = TRUE)) {
  cat("View(demo_haven) 核对变量标签、值标签和自定义缺失码。\n")
  if (!is.null(demo_sas)) cat("View(demo_sas)   查看 haven 自带的 iris.sas7bdat。\n")
}
