# Base R only. Source this file in a disposable session and call View() explicitly.
jb <- data.frame(
  id = 1:8,
  group = factor(c("A", "B", "A", "B", "A", "B", "A", "B")),
  score = c(1:7, 100),
  note = c(NA_character_, "NA", "", " ", "上海", "上海", "a\nb", "a\nc"),
  fixed = 3L, blank = NA_real_,
  row.names = sprintf("case-%02d", 1:8)
)
attr(jb$score, "label") <- "评分"
jb_dup <- rbind(jb, jb[c(2, 2, 6), , drop = FALSE])
jb_wide <- as.data.frame(lapply(1:65, function(i) i * 1000L + jb$id))
names(jb_wide) <- paste0("v", 1:65)
names(jb_wide)[c(2, 65)] <- "score"
attr(jb_wide[[2]], "label") <- "基线分数"
attr(jb_wide[[65]], "label") <- "随访分数"
jb_edge <- data.frame(x = c(0, 1, 2, 3, 6), amount = c(1.231, 1.234, Inf, -Inf, NaN))
jb_nested <- jb[c("id", "score")]
jb_nested$details <- I(lapply(jb$id, function(i) list(id = i, measurements = jb[i, 2:4])))
stopifnot(
  identical(which(duplicated(jb_dup)), 9:11),
  identical(which(names(jb_wide) == "score"), c(2L, 65L)),
  jb_wide[[65]][8] == 65008L, sum(is.na(jb$note)) == 1L,
  identical(which(jb$note == "上海"), 5:6), sum(jb$score) == 128,
  mean(jb$score) == 16, sum(jb$score[jb$group == "A"]) == 16,
  identical(unname(quantile(jb$score, c(.25, .75), type = 7)), c(2.75, 6.25)),
  identical(which(jb$score > 11.5), 8L),
  quantile(jb_edge$x, .75) + 1.5 * IQR(jb_edge$x) == 6,
  identical(jb_nested$details[[6]]$id, 6L)
)
