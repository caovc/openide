# Invoked by one explicit table inspection in a paused Ark frame. The
# caller supplies an environment, an exact local name and one-based starts.
# Never attach packages or ask the ordinary console for a same-named object.
(function(e, n, firstRow, firstColumn) {
  reject <- function(reason) paste0("ODF1:", reason)
  if (!exists(n, envir = e, inherits = FALSE) || bindingIsActive(n, e)) return(reject("binding"))
  box <- new.env(parent = emptyenv())
  .Internal(importIntoEnv(box, "item", e, n))
  v <- substitute(item, box)
  if (is.call(v) || is.symbol(v)) {
    if (!isNamespaceLoaded("rlang") || !("env_binding_are_lazy" %in% getNamespaceExports("rlang")) ||
        !identical(unname(rlang::env_binding_are_lazy(box, "item")), FALSE)) return(reject("binding"))
    v <- get("item", envir = box, inherits = FALSE)
  }

  # Only stored data is inspected. Avoid S3 access, formatting and length
  # methods, including on attributes and names. Never dispatch a print method.
  primitive <- function(x, type) typeof(x) == type && !is.object(x) && !isS4(x)
  at <- function(names, k, fallback = "") {
    if (!primitive(names, "character") || k > length(names)) return(fallback)
    name <- .subset2(names, k)
    if (is.na(name)) fallback else name
  }
  if (isS4(v)) return(reject("type"))
  frame <- typeof(v) == "list" && inherits(v, "data.frame")
  dims <- attr(v, "dim", exact = TRUE)
  if (frame) {
    headings <- attr(v, "names", exact = TRUE)
    if (!primitive(headings, "character")) return(reject("type"))
    nc <- length(headings)
    nr <- .row_names_info(v, 2L)
    keys <- if (.row_names_info(v, 1L) > 0L) attr(v, "row.names", exact = TRUE)
  } else if (primitive(dims, "integer") && length(dims) == 2L && !is.object(v)) {
    nr <- .subset2(dims, 1L)
    nc <- .subset2(dims, 2L)
    dn <- attr(v, "dimnames", exact = TRUE)
    if (!is.null(dn) && (!primitive(dn, "list") || length(dn) != 2L)) return(reject("type"))
    keys <- if (!is.null(dn)) .subset2(dn, 1L)
    headings <- if (!is.null(dn)) .subset2(dn, 2L)
  } else if (is.null(dims) && !is.object(v) && typeof(v) %in% c("integer", "double", "character", "logical", "complex", "raw")) {
    nr <- length(v)
    nc <- 1L
    headings <- n
    keys <- attr(v, "names", exact = TRUE)
  } else {
    return(reject("type"))
  }
  if (nr == 0L || nc == 0L) return(reject("empty"))
  if (nr > .Machine$integer.max || nc > .Machine$integer.max ||
      firstRow > nr || firstColumn > nc) return(reject("changed"))
  ii <- seq.int(firstRow, min(nr, as.double(firstRow) + 49))
  jj <- seq.int(firstColumn, min(nc, as.double(firstColumn) + 11))
  key <- function(i) {
    if (primitive(keys, "integer") && i <= length(keys)) return(as.character(.subset2(keys, i)))
    at(keys, i, as.character(i))
  }

  # A single watch string has no quoting convention for literal newlines or
  # embedded quotes. Encode text fields, with "-" reserved for a missing cell.
  hex <- function(s) {
    if (is.na(s)) return("-")
    if (Encoding(s) == "bytes" || nchar(s, type = "bytes") > 4096L) stop("size")
    raw <- charToRaw(enc2utf8(s))
    if (length(raw) > 4096L) stop("size")
    paste(as.character(raw), collapse = "")
  }
  fields <- c("ODF1", nr, nc, firstRow, firstColumn, length(ii), length(jj),
              if (is.null(keys)) "0" else "1")
  if (!is.null(keys)) fields <- c(fields, vapply(ii, function(i) hex(key(i)), ""))
  for (j in jj) {
    x <- if (frame) .subset2(v, j) else v
    kind <- typeof(x)
    label <- attr(x, "label", exact = TRUE)
    title <- at(headings, j, paste0("V", j))
    factor <- !isS4(x) && inherits(x, "factor") && kind == "integer"
    levels <- if (factor) attr(x, "levels", exact = TRUE)
    if (factor && !primitive(levels, "character")) return(reject("type"))
    if (isS4(x) || (frame && !is.null(attr(x, "dim", exact = TRUE))) ||
        !(kind %in% c("integer", "double", "logical", "character", "complex", "raw", "list")) ||
        inherits(x, "integer64")) return(reject("type"))
    if (!is.object(x) && frame && length(x) != nr) return(reject("changed"))
    nested <- kind == "list"
    cls <- if (factor) "factor" else if (kind == "double") "numeric" else kind
    if (inherits(x, "Date") && kind %in% c("double", "integer")) cls <- "Date"
    cell <- function(i) {
      k <- if (frame) i else (j - 1) * nr + i
      value <- .subset2(x, k)
      if (nested) return(hex(paste0("<", typeof(value), ">")))
      if (is.na(value)) return(if (kind == "double" && is.nan(value)) hex("NaN") else "-")
      if (factor) return(hex(at(levels, value)))
      if (cls == "Date") return(hex(format.Date(structure(value, class = "Date"), "%Y-%m-%d")))
      if (kind == "double" && is.finite(value)) {
        shown <- as.character(value)
        if (!identical(suppressWarnings(as.numeric(shown)), value)) shown <- sprintf("%.17g", value)
        return(hex(shown))
      }
      hex(as.character(value))
    }
    fields <- c(fields, hex(title), hex(at(label, 1L)), cls, vapply(ii, cell, ""))
    if (sum(nchar(fields, type = "bytes")) > 240000L) return(reject("size"))
  }
  paste(c(fields, "END"), collapse = ":")
})(e, n, firstRow, firstColumn)
