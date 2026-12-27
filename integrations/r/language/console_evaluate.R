base::evalq(function(src) {
    target <- parent.frame()
    # A paused frame can be marked for single stepping. A bare block or
    # conditional in that frame can stop again inside Ark's synchronous
    # evaluate request and prevent even the debugger's Quit from arriving.
    # Evaluate each statement in the selected frame, never a copy.
    # Inspect the whole request before running any prefix. A later
    # unsupported control must not leave earlier assignments behind.
    blocked <- function(x, top = FALSE, closure = FALSE) {
        nested <- function(y) blocked(y, FALSE, closure)
        if (is.pairlist(x)) return(any(vapply(as.list(x), nested, TRUE)))
        if (!is.call(x)) return(FALSE)
        op <- x[[1L]]
        if (top && (identical(op, quote(`{`)) || identical(op, quote(`if`)))) {
            return(any(vapply(as.list(x)[-1L], blocked, TRUE, top = TRUE)))
        }
        while (is.call(op) && identical(op[[1L]], quote(`(`)) && length(op) == 2L)
            op <- op[[2L]]
        if (is.call(op) && length(op) == 3L &&
            (identical(op[[1L]], quote(`::`)) || identical(op[[1L]], quote(`:::`)))) op <- op[[3L]]
        if (is.symbol(op) || (is.character(op) && length(op) == 1L)) {
            name <- as.character(op)
            if (name %in% c("quote", "expression", "substitute", "~")) return(FALSE)
            if (name %in% c("browser", "debug", "debugonce")) return(TRUE)
            if (!closure && name %in% c("{", "if", "for", "while", "repeat")) return(TRUE)
            if (name == "function") closure <- TRUE
        }
        any(vapply(as.list(x), nested, TRUE))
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
        }
        eval(x, envir = target)
    }
    exprs <- parse(text = src, keep.source = FALSE)
    if (any(vapply(exprs, blocked, TRUE, top = TRUE))) {
        stop("Nested R debugging is unavailable. Run control flow in a function or source file.", call. = FALSE)
    }
    result <- NULL
    for (expr in exprs) result <- run(expr)
    result
}, NULL, NULL)
