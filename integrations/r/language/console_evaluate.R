base::evalq(function(src) {
    target <- parent.frame()
    # A paused frame can be marked for single stepping. A bare block or
    # conditional in that frame can stop again inside Ark's synchronous
    # evaluate request and prevent even the debugger's Quit from arriving.
    # Evaluate each statement in the selected frame, never a copy.
    direct <- function(x) {
        if (!is.call(x)) return(FALSE)
        op <- x[[1L]]
        if (is.symbol(op)) {
            name <- as.character(op)
            if (name %in% c("function", "quote", "expression", "substitute", "~")) return(FALSE)
            if (name %in% c("{", "if", "for", "while", "repeat", "browser")) return(TRUE)
        } else if (is.call(op) && identical(op[[1L]], quote(`::`)) &&
                   identical(op[[3L]], quote(browser))) return(TRUE)
        any(vapply(as.list(x), direct, TRUE))
    }
    run <- function(x) {
        if (is.call(x)) {
            op <- x[[1L]]
            if (identical(op, quote(`{`))) {
                value <- NULL
                for (i in seq_along(x)[-1L]) value <- run(x[[i]])
                return(value)
            }
            if (identical(op, quote(`if`))) {
                if (run(x[[2L]])) return(run(x[[3L]]))
                if (length(x) == 4L) return(run(x[[4L]]))
                return(NULL)
            }
            if (direct(x)) stop("Nested R debugging is unavailable. Run control flow in a function or source file.", call. = FALSE)
        }
        eval(x, envir = target)
    }
    result <- NULL
    for (expr in parse(text = src, keep.source = FALSE)) result <- run(expr)
    result
}, NULL, NULL)
