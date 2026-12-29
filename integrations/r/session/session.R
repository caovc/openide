# Sourced by Ark with OPENIDE_ARK_SESSION_DIR, or run as Rscript --vanilla session.R OUTPUT_DIR.
# The host owns the lifetime of this private directory and the subprocess.
# Keep protocol helpers outside .GlobalEnv so rm(list = ls()) in the console
# cannot discard them, and user functions named "get" or "print" cannot mask them.
# Rscript evaluates one top-level expression at a time. On R 4.6 for macOS its
# lexer calls Ri18n_wctype for every token of one large braced expression, so
# this file takes about half a minute to start. parse() does not. Load the
# body that way when this file is the --file= target, then leave before the
# REPL reaches it. source() (Ark) skips the branch and parses the body itself.
local({
  file_arg <- grep("^--file=", commandArgs(trailingOnly = FALSE), value = TRUE)
  if (length(file_arg) != 1L) return()
  path <- substring(file_arg, 8L)
  if (startsWith(path, "\"") && endsWith(path, "\"")) path <- substring(path, 2L, nchar(path) - 1L)
  if (!identical(basename(path), "session.R")) return()
  # On Unix, Rscript encodes spaces in --file as ~+~. R decodes them
  # before opening the script, even if a literal ~+~ sibling exists.
  if (.Platform$OS.type == "unix") path <- gsub("~+~", " ", path, fixed = TRUE)
  info <- suppressWarnings(file.info(path, extra_cols = FALSE))
  size <- info$size[[1L]]
  if (length(size) != 1L || is.na(size) || size < 1L) stop("Cannot read the R session")
  raw <- readBin(path, "raw", n = size)
  if (length(raw) != size) stop("Cannot read the R session")
  text <- rawToChar(raw)
  Encoding(text) <- "UTF-8"
  if (!validUTF8(text)) stop("Cannot read the R session")
  lines <- strsplit(text, "\n", fixed = TRUE)[[1L]]
  start <- match("# OPENIDE-SESSION-BODY", lines)
  if (is.na(start) || start >= length(lines)) stop("Cannot read the R session")
  status <- 0L
  tryCatch(eval(parse(text = lines[(start + 1L):length(lines)]), envir = new.env(parent = baseenv())),
           error = function(e) {
             message(conditionMessage(e))
             status <<- 1L
           })
  quit(save = "no", status = status, runLast = FALSE)
})
# OPENIDE-SESSION-BODY
local({
  reply_prefix <- Sys.getenv("OPENIDE_REPLY_PREFIX", unset = "")
  Sys.unsetenv("OPENIDE_REPLY_PREFIX")
  ark_dir <- Sys.getenv("OPENIDE_ARK_SESSION_DIR", unset = "")
  args <- commandArgs(trailingOnly = TRUE)
  # An explicit Rscript directory wins over stale environment inherited from
  # a parent process. Ark calls source() without trailing arguments.
  ark <- !length(args) && nzchar(ark_dir)
  if (ark) args <- ark_dir
  if (length(args) != 1L || !dir.exists(args[[1L]])) {
    stop("Expected the session output directory")
  }
  output_dir <- normalizePath(args[[1L]], winslash = "/")
  password_token <- if (ark) Sys.getenv("OPENIDE_ARK_PASSWORD_TOKEN", unset = "")
  # An inherited RENV_PROFILE would retarget snapshot and restore. The
  # project file is the only profile this process may apply.
  Sys.unsetenv(c("OPENIDE_ARK_SESSION_DIR", "OPENIDE_ARK_PASSWORD_TOKEN", "RENV_PROFILE"))
  # The desktop may retry a missing dependency in a fresh Ark kernel with
  # the user's explicit approval. Never accept an install op from the normal
  # request stream. The plan is created before launch in a new private dir.
  setup_path <- file.path(output_dir, "jsonlite.plan")
  setup <- ark && file.exists(setup_path)
  if (setup || !requireNamespace("jsonlite", quietly = TRUE)) {
    target <- tryCatch({
      user <- strsplit(Sys.getenv("R_LIBS_USER"), .Platform$path.sep, fixed = TRUE)[[1L]][[1L]]
      enc2utf8(c(R.home(), as.character(getRversion()), path.expand(user)))
    }, error = function(e) character())
    if (!setup) {
      if (ark && length(target) == 3L) {
        try(writeLines(target, file.path(output_dir, "jsonlite.target"), useBytes = TRUE), silent = TRUE)
      }
      stop("The R session requires the jsonlite package")
    }

    # Only this kernel's single startup request is expected. Install in the
    # dispatch step so compilation isn't charged against the Ark handshake.
    options(openide.ark.dispatch = function() {
      success <- tryCatch({
        request <- readLines(file.path(output_dir, "request.json"), warn = FALSE)
        plan <- readLines(setup_path, encoding = "UTF-8", warn = FALSE)
        stopifnot(identical(request, '{"id":1,"op":"start"}'),
                  length(plan) == 5L, identical(plan[1:3], target),
                  startsWith(plan[[4L]], "https://"))
        # Build into a disposable sibling. The desktop moves just the
        # verified package after this kernel has released its shared library.
        stage <- plan[[5L]]
        stopifnot(dir.exists(stage), !file.exists(file.path(target[[3L]], "jsonlite")),
                  !requireNamespace("jsonlite", quietly = TRUE))
        options(timeout = 120, install.packages.compile.from.source = "never")
        utils::install.packages("jsonlite", lib = stage, repos = plan[[4L]], dependencies = FALSE)
        requireNamespace("jsonlite", quietly = TRUE, lib.loc = stage)
      }, error = function(e) FALSE)
      result <- if (success) '{"id":1,"ok":true}' else '{"id":1,"ok":false,"errorCode":"jsonliteInstallFailed","error":"Cannot install jsonlite"}'
      writeLines(result, file.path(output_dir, "response.json"), useBytes = TRUE)
      invisible(NULL)
    })
    return(invisible(NULL))
  }
  if (!ark) input <- file("stdin", open = "r", encoding = "UTF-8")
  options(warn = 1, max.print = 2000, help_type = "text", menu.graphics = FALSE)

  # The desktop passes a trusted project root as cwd. Never search outside
  # that root for profiles, and keep it fixed even after a console setwd().
  project <- getwd()
  project_file <- NULL
  # What this process actually did with the selected .Rproj. Indent, history
  # and the requested workspace choice are recorded and not applied. Project
  # scripts, .Rhistory and .RData are not read.
  project_report <- NULL
  initialized <- FALSE
  has_renv <- function() {
    any(file.exists(file.path(project, c("renv.lock", "renv/activate.R", "renv/settings.json"))))
  }

  active_project <- function() {
    if (!"renv" %in% loadedNamespaces() || is.null(renv::project())) return(FALSE)
    identical(normalizePath(renv::project()), normalizePath(project))
  }

  # renv::init() does not read renv/profile, and activate(profile = NULL)
  # deletes that file before writing the default library. Read the file
  # here and pass the same name to load and init. A link, a second line,
  # or a name that is not one path segment is refused before renv creates
  # directories. external.libraries come from that profile's settings.json.
  # renv would create every listed path; this session appends only a
  # directory that already exists and never loads the packages inside it.
  renv_profile_limit <- 128L
  external_library_limit <- 32L
  external_library_path_limit <- 4096L

  renv_profile_name <- function() {
    path <- file.path(project, "renv", "profile")
    link <- suppressWarnings(Sys.readlink(path))
    if (length(link) == 1L && !is.na(link) && nzchar(link)) {
      stop("The renv profile must be a regular file inside the project", call. = FALSE)
    }
    info <- suppressWarnings(file.info(path, extra_cols = FALSE))
    if (length(info$isdir) != 1L || is.na(info$isdir[[1L]])) return(NULL)
    if (isTRUE(info$isdir[[1L]])) {
      stop("The renv profile must be a regular file inside the project", call. = FALSE)
    }
    size <- info$size[[1L]]
    if (length(size) != 1L || is.na(size) || size < 0 || size > renv_profile_limit) {
      stop("The renv profile must be a regular file inside the project", call. = FALSE)
    }
    if (!size) return(NULL)
    raw <- readBin(path, "raw", n = size + 1L)
    if (length(raw) != size) {
      stop("The renv profile must be a regular file inside the project", call. = FALSE)
    }
    # renv keeps only the first line. A later line must not be ignored:
    # it can name a different profile from the one this session would use.
    nl <- which(raw == as.raw(10L) | raw == as.raw(13L))
    if (length(nl)) {
      rest <- raw[-seq_len(nl[[1L]])]
      rest <- rest[rest != as.raw(10L) & rest != as.raw(13L)]
      if (length(rest)) stop("The renv profile must name one profile inside the project", call. = FALSE)
      raw <- if (nl[[1L]] == 1L) raw(0) else raw[seq_len(nl[[1L]] - 1L)]
    }
    if (!length(raw)) return(NULL)
    # rawToChar silently drops trailing NULs and quotes the contents on an
    # embedded NUL. Neither input is a valid profile name.
    if (any(raw == as.raw(0L))) stop("The renv profile must name one profile inside the project", call. = FALSE)
    text <- rawToChar(raw)
    if (!validUTF8(text)) stop("The renv profile must name one profile inside the project", call. = FALSE)
    Encoding(text) <- "UTF-8"
    if (identical(text, "default")) return(NULL)
    if (!grepl("^[A-Za-z0-9._-]{1,32}$", text) || text %in% c(".", "..")) {
      stop("The renv profile must name one profile inside the project", call. = FALSE)
    }
    text
  }

  apply_renv_profile <- function() {
    Sys.unsetenv("RENV_PROFILE")
    name <- renv_profile_name()
    if (!is.null(name)) Sys.setenv(RENV_PROFILE = name)
    name
  }

  # Same file renv reads after the profile is applied. The root settings
  # file is not a fallback for another profile, and the path is not taken
  # from the request.
  external_settings_relative <- function(name) {
    if (is.null(name)) "renv/settings.json" else paste("renv/profiles", name, "renv/settings.json", sep = "/")
  }

  external_settings_full <- function(relative) {
    # One relative string. Splitting it would make file.path return a
    # vector of siblings instead of the nested settings file.
    file.path(project, relative)
  }

  external_library_item <- function(value) {
    if (!is.character(value) || length(value) != 1L || is.na(value) || !nzchar(value) ||
        nchar(value, "bytes") > external_library_path_limit || Encoding(value) == "bytes" ||
        !validUTF8(value) || grepl("[[:cntrl:]]", value)) {
      return(list(status = "rejected"))
    }
    # Absolute paths stay absolute. file.path would bury a leading slash
    # under the project and could miss the directory the file named.
    full <- if (startsWith(value, "/") || grepl("^[A-Za-z]:", value)) value else file.path(project, value)
    link <- suppressWarnings(Sys.readlink(full))
    if (length(link) == 1L && !is.na(link) && nzchar(link)) return(list(path = value, status = "link"))
    info <- suppressWarnings(file.info(full, extra_cols = FALSE))
    if (length(info$isdir) != 1L || is.na(info$isdir[[1L]])) return(list(path = value, status = "missing"))
    if (!isTRUE(info$isdir[[1L]])) return(list(path = value, status = "rejected"))
    normalized <- tryCatch(normalizePath(full, winslash = "/", mustWork = TRUE), error = function(e) "")
    if (!nzchar(normalized)) return(list(path = value, status = "missing"))
    list(path = value, status = "applied", directory = normalized)
  }

  external_libraries_report <- function(name = renv_profile_name()) {
    relative <- external_settings_relative(name)
    full <- external_settings_full(relative)
    link <- suppressWarnings(Sys.readlink(full))
    if (length(link) == 1L && !is.na(link) && nzchar(link)) {
      return(list(path = relative, found = TRUE, problem = "not_file", items = list()))
    }
    info <- suppressWarnings(file.info(full, extra_cols = FALSE))
    if (length(info$isdir) != 1L || is.na(info$isdir[[1L]])) {
      return(list(path = relative, found = FALSE, items = list()))
    }
    if (isTRUE(info$isdir[[1L]])) return(list(path = relative, found = TRUE, problem = "not_file", items = list()))
    loaded <- project_bytes(full)
    if (!is.null(loaded$problem)) return(list(path = relative, found = TRUE, problem = loaded$problem, items = list()))
    text <- loaded$text
    if (startsWith(text, "\ufeff")) text <- substring(text, 2L)
    # Parse only the bounded bytes above. fromJSON also accepts a filename
    # or URL and may follow text from a malformed settings file.
    parsed <- tryCatch(jsonlite::parse_json(text, simplifyVector = FALSE), error = function(e) e)
    if (inherits(parsed, "error") || !is.list(parsed) || is.null(names(parsed))) {
      return(list(path = relative, found = TRUE, problem = "malformed", items = list()))
    }
    if (!"external.libraries" %in% names(parsed) || is.null(parsed[["external.libraries"]])) {
      return(list(path = relative, found = TRUE, items = list()))
    }
    value <- parsed[["external.libraries"]]
    entries <- if (is.character(value)) {
      lapply(seq_along(value), function(i) value[[i]])
    } else if (is.list(value) && is.null(names(value))) {
      value
    } else {
      return(list(path = relative, found = TRUE, problem = "malformed", items = list()))
    }
    truncated <- length(entries) > external_library_limit
    if (truncated) entries <- entries[seq_len(external_library_limit)]
    items <- lapply(entries, external_library_item)
    report <- list(path = relative, found = TRUE, items = items)
    if (truncated) report$truncated <- TRUE
    report
  }

  # Insert after the project library. A path that is already present keeps
  # its place, so this cannot move a shared library ahead of or behind it.
  external_libraries_apply <- function(report) {
    if (!is.null(report$problem) || !length(report$items)) return(invisible(NULL))
    add <- character()
    for (item in report$items) {
      if (identical(item$status, "applied") && nzchar(item$directory)) add <- c(add, item$directory)
    }
    add <- unique(add)
    if (!length(add)) return(invisible(NULL))
    current <- tryCatch(normalizePath(.libPaths(), winslash = "/", mustWork = FALSE), error = function(e) character())
    add <- add[!add %in% current]
    if (!length(add)) return(invisible(NULL))
    libs <- .libPaths()
    if (length(libs)) .libPaths(c(libs[[1L]], add, libs[-1L])) else .libPaths(add)
    invisible(NULL)
  }

  external_libraries_public <- function(report) {
    libraries <- lapply(report$items, function(item) {
      item$directory <- NULL
      item
    })
    result <- list(path = report$path, found = isTRUE(report$found), libraries = libraries)
    if (!is.null(report$problem)) result$problem <- report$problem
    if (isTRUE(report$truncated)) result$librariesTruncated <- TRUE
    result
  }

  # A missing settings file is not one of these. renv::load follows a
  # symlink with readLines, and it creates the project library before this
  # operation can reject the file.
  external_libraries_block_load <- function(report) {
    isTRUE(!is.null(report$problem) && report$problem %in% c("not_file", "malformed", "too_large"))
  }

  publish_external_libraries <- function() {
    report <- external_libraries_report()
    external_libraries_apply(report)
    reply$renvLibraries <<- external_libraries_public(report)
    invisible(TRUE)
  }

  # renv's project argument selects a lockfile. Its write target defaults
  # independently to .libPaths()[1L], which console commands can change.
  project_library <- function() {
    if (!active_project()) stop("Activate renv for this project first")
    lib <- normalizePath(renv::paths$library(project = project), mustWork = TRUE)
    if (!identical(lib, normalizePath(.libPaths()[1L], mustWork = TRUE))) {
      stop("Restore the renv project library to the front of .libPaths() or restart R")
    }
    lib
  }

  project_info <- function() {
    cat("Project: ", if (is.null(project_file)) project else project_file, "\n", sep = "")
    cat("Library: ", .libPaths()[1L], "\n", sep = "")
    if (active_project()) {
      lock <- renv::paths$lockfile(project = project)
      cat("renv: ", if (file.exists(lock)) lock else "active, no lockfile", "\n", sep = "")
    }
  }

  # Rscript starts quietly. Use this interpreter's metadata and the exact
  # paragraph keys from R's message catalog. The trailing blank lines are
  # part of each key, so gettext's default whitespace trimming would miss it.
  welcome <- function() {
    version <- unclass(R.version)
    cat(version$version.string, sep = "")
    if (nzchar(version$nickname)) cat(' -- "', version$nickname, '"', sep = "")
    cat("\nCopyright (C) ", version$year, " The R Foundation for Statistical Computing\n",
        "Platform: ", version$platform, "\n\n", sep = "")
    cat(gettext(
      paste0("R is free software and comes with ABSOLUTELY NO WARRANTY.\n",
             "You are welcome to redistribute it under certain conditions.\n",
             "Type 'license()' or 'licence()' for distribution details.\n\n"),
      paste0("R is a collaborative project with many contributors.\n",
             "Type 'contributors()' for more information and\n",
             "'citation()' on how to cite R or R packages in publications.\n\n"),
      paste0("Type 'demo()' for some demos, 'help()' for on-line help, or\n",
             "'help.start()' for an HTML browser interface to help.\n",
             "Type 'q()' to quit R.\n\n"),
      domain = "R", trim = FALSE
    ), sep = "")
  }

  # Blank lines separate DCF records. The first Encoding entry wins, even
  # when it is empty, so a later record cannot override a damaged one.
  # Only a name R itself accepts is applied. The first indent, history and
  # RestoreWorkspace entries are recorded the same way and are not applied:
  # nothing here reads .Rhistory, loads .RData, or sources a project script.
  project_bytes_limit <- 256L * 1024L
  project_field_limit <- 128L

  project_blank <- function(file = "") {
    list(
      file = file, others = list(), encodingApplied = FALSE, problem = "", line = 0L,
      workspaceRestore = "none", runsProjectScripts = FALSE, adopted = 0L, ignored = 0L,
      fields = list(),
      indent = list(applied = FALSE),
      history = list(applied = FALSE),
      restore = list(applied = "none")
    )
  }

  project_trim <- function(value) {
    gsub("^[ \t\n\v\f\r]+|[ \t\n\v\f\r]+$", "", value, perl = TRUE)
  }

  project_bad_utf8_line <- function(raw) {
    line <- 1L
    i <- 1L
    n <- length(raw)
    while (i <= n) {
      byte <- as.integer(raw[[i]])
      if (byte == 0L) return(line)
      if (byte == 10L) {
        line <- line + 1L
        i <- i + 1L
        next
      }
      need <- if (byte < 128L) 1L else if (byte >= 194L && byte <= 223L) 2L else if (byte >= 224L && byte <= 239L) 3L else if (byte >= 240L && byte <= 244L) 4L else 0L
      if (!need || i + need - 1L > n) return(line)
      if (need > 1L) {
        for (j in seq_len(need - 1L)) {
          cont <- as.integer(raw[[i + j]])
          if (cont < 128L || cont > 191L) return(line)
        }
      }
      i <- i + need
    }
    line
  }

  project_bytes <- function(path) {
    link <- suppressWarnings(Sys.readlink(path))
    if (length(link) == 1L && !is.na(link) && nzchar(link)) return(list(problem = "not_file"))
    info <- suppressWarnings(file.info(path, extra_cols = FALSE))
    if (length(info$isdir) != 1L || is.na(info$isdir[[1L]]) || isTRUE(info$isdir[[1L]])) {
      return(list(problem = "not_file"))
    }
    size <- info$size[[1L]]
    if (length(size) != 1L || is.na(size) || size < 0 || size > project_bytes_limit) {
      return(list(problem = "too_large"))
    }
    raw <- readBin(path, "raw", n = size + 1L)
    if (length(raw) != size) return(list(problem = "malformed", line = 1L))
    if (!length(raw)) return(list(text = ""))
    # rawToChar throws on embedded NUL and includes file content in its error.
    if (any(raw == as.raw(0L))) return(list(problem = "malformed", line = project_bad_utf8_line(raw)))
    text <- rawToChar(raw)
    if (!validUTF8(text)) return(list(problem = "malformed", line = project_bad_utf8_line(raw)))
    Encoding(text) <- "UTF-8"
    list(text = text)
  }

  project_scan <- function(text) {
    if (startsWith(text, "\ufeff")) text <- substring(text, 2L)
    text <- gsub("\r\n", "\n", text, fixed = TRUE)
    text <- gsub("\r", "\n", text, fixed = TRUE)
    lines <- if (nzchar(text)) strsplit(text, "\n", fixed = TRUE)[[1L]] else character()
    malformed <- function(i) {
      warning("Malformed .Rproj field on line ", i, call. = FALSE)
      list(problem = "malformed", line = i)
    }
    records <- list()
    current <- list()
    flush_record <- function() {
      if (!length(current)) return()
      index <- new.env(parent = emptyenv())
      collapsed <- list()
      for (field in current) {
        field$value <- project_trim(field$value)
        slot <- index[[field$name]]
        if (is.null(slot)) {
          collapsed[[length(collapsed) + 1L]] <- field
          index[[field$name]] <- length(collapsed)
        } else collapsed[[slot]] <- field
      }
      records[[length(records) + 1L]] <<- collapsed
      current <<- list()
    }
    for (i in seq_along(lines)) {
      line <- lines[[i]]
      if (!nzchar(project_trim(line))) {
        flush_record()
        next
      }
      if (startsWith(line, "#")) next
      if (startsWith(line, " ") || startsWith(line, "\t")) {
        if (!length(current)) return(malformed(i))
        rest <- sub("^[ \t]+", "", line)
        if (nzchar(rest)) {
          last <- current[[length(current)]]
          last$value <- paste0(last$value, "\n", rest)
          current[[length(current)]] <- last
        }
        next
      }
      colon <- regexpr(":", line, fixed = TRUE)
      if (colon <= 1L) return(malformed(i))
      name <- project_trim(substr(line, 1L, colon - 1L))
      if (!nzchar(name) || nchar(name) > 256L) return(malformed(i))
      current[[length(current) + 1L]] <- list(
        name = name, value = substr(line, colon + 1L, nchar(line)), line = i
      )
    }
    flush_record()
    flat <- list()
    winner <- NULL
    for (record in records) {
      for (field in record) {
        flat[[length(flat) + 1L]] <- field
        if (is.null(winner) && identical(field$name, "Encoding")) winner <- field
      }
    }
    list(fields = flat, winner = winner)
  }

  project_show <- function(value) {
    if (nchar(value) <= 256L) return(value)
    paste0(substr(value, 1L, 255L), "\u2026")
  }

  # Normalized tokens only. The raw text stays in fields, including when it
  # is empty or unusable, and is not copied here.
  project_token <- function(value, allowed) {
    if (!is.character(value) || length(value) != 1L || is.na(value)) return("")
    key <- tolower(value)
    if (key %in% allowed) key else ""
  }

  # 1 through 64 covers a project tab width. Zero, padding and anything
  # larger stay unapplied so a long token cannot become a setting.
  project_spaces <- function(value) {
    if (!is.character(value) || length(value) != 1L || is.na(value)) return(0L)
    if (!grepl("^[1-9][0-9]?$", value)) return(0L)
    spaces <- suppressWarnings(as.integer(value))
    if (length(spaces) != 1L || is.na(spaces) || spaces < 1L || spaces > 64L) return(0L)
    spaces
  }

  project_preferences <- function(report, fields) {
    found <- new.env(parent = emptyenv())
    for (field in fields) {
      if (is.null(found[[field$name]])) found[[field$name]] <- field
    }
    indent <- list(applied = FALSE)
    use <- found[["UseSpacesForTab"]]
    if (!is.null(use)) {
      indent$useSpacesLine <- use$line
      choice <- project_token(use$value, c("yes", "no"))
      if (nzchar(choice)) indent$useSpaces <- identical(choice, "yes") else indent$useSpacesProblem <- "invalid"
    }
    spaces <- found[["NumSpacesForTab"]]
    if (!is.null(spaces)) {
      indent$spacesLine <- spaces$line
      count <- project_spaces(spaces$value)
      if (count > 0L) indent$spaces <- count else indent$spacesProblem <- "invalid"
    }
    report$indent <- indent
    history <- list(applied = FALSE)
    saved <- found[["AlwaysSaveHistory"]]
    if (!is.null(saved)) {
      history$line <- saved$line
      choice <- project_token(saved$value, c("yes", "no", "default"))
      if (nzchar(choice)) history$save <- choice else history$problem <- "invalid"
    }
    report$history <- history
    restore <- list(applied = "none")
    requested <- found[["RestoreWorkspace"]]
    if (!is.null(requested)) {
      restore$line <- requested$line
      choice <- project_token(requested$value, c("yes", "no", "default"))
      if (nzchar(choice)) restore$requested <- choice else restore$problem <- "invalid"
    }
    report$restore <- restore
    report
  }

  read_project <- function() {
    files <- list.files(project, pattern = "\\.Rproj$", ignore.case = TRUE, full.names = TRUE)
    if (!length(files)) return(project_blank())
    preferred <- file.path(project, paste0(basename(project), ".Rproj"))
    project_file <<- if (preferred %in% files) preferred else files[[1L]]
    report <- project_blank(basename(project_file))
    others <- basename(files)
    others <- others[others != report$file]
    if (length(others) > 63L) {
      report$othersTruncated <- TRUE
      others <- utils::head(others, 63L)
    }
    if (length(others)) report$others <- as.list(others)
    loaded <- project_bytes(project_file)
    if (!is.null(loaded$problem)) {
      report$problem <- loaded$problem
      if (!is.null(loaded$line)) report$line <- loaded$line
      return(report)
    }
    # Use the same bounded snapshot for both the field report and the
    # applied value. read.dcf() would reopen the file and reject # comments.
    scanned <- project_scan(loaded$text)
    if (!is.null(scanned$problem)) {
      report$problem <- scanned$problem
      report$line <- scanned$line
      return(report)
    }
    winner <- scanned$winner
    if (!is.null(winner)) {
      report$encoding <- project_show(winner$value)
      report$encodingLine <- winner$line
      report$encodingApplied <- winner$value %in% iconvlist()
      if (report$encodingApplied) {
        options(encoding = winner$value)
      } else {
        report$problem <- "encoding"
        report$line <- winner$line
      }
    }
    listed <- list()
    ignored <- 0L
    adopted <- 0L
    for (field in scanned$fields) {
      status <- "ignored"
      if (!is.null(winner) && identical(field$line, winner$line)) {
        status <- if (report$encodingApplied) "adopted" else "corrupt"
      }
      if (status == "ignored") ignored <- ignored + 1L else if (status == "adopted") adopted <- adopted + 1L
      if (length(listed) >= project_field_limit) {
        report$fieldsTruncated <- TRUE
        next
      }
      listed[[length(listed) + 1L]] <- list(
        name = field$name, value = project_show(field$value), line = field$line, status = status
      )
    }
    report$fields <- listed
    report$adopted <- adopted
    report$ignored <- ignored
    project_preferences(report, scanned$fields)
  }

  initialize_project <- function() {
    project_report <<- read_project()
    if (has_renv()) {
      # Use the installed renv directly. Sourcing activate.R can bootstrap
      # packages from the network before the user has asked for a restore.
      # A profile that is not one safe path segment must not reach renv::load,
      # which would create whatever library path the file names.
      # The desktop starts with a handshake. Validate the selected profile
      # and its settings before any request can activate a project library.
      settings <- tryCatch({
        profile <- apply_renv_profile()
        external_libraries_report(profile)
      }, error = function(e) e)
      if (inherits(settings, "error")) {
        warning(conditionMessage(settings))
      } else if (external_libraries_block_load(settings)) {
        warning("renv could not activate this project", call. = FALSE)
      } else if (requireNamespace("renv", quietly = TRUE)) {
        # renv_init_libpaths creates every external library, including a
        # path that is not on disk yet. Hide the setting for this load.
        held <- options(renv.settings.external.libraries = character())
        on.exit(options(held), add = TRUE)
        # A settings file renv cannot parse must not abort the session.
        # The library report still describes that file and does not apply it.
        loaded <- tryCatch(renv::load(project = project, quiet = TRUE, profile = profile), error = function(e) e)
        if (inherits(loaded, "error")) {
          warning("renv could not activate this project", call. = FALSE)
        } else {
          external_libraries_apply(settings)
        }
      } else {
        warning("This project uses renv. Install the renv package and restart R.")
      }
    }
    initialized <<- TRUE
  }

  renv_action <- function(action) {
    profile <- apply_renv_profile()
    if (!requireNamespace("renv", quietly = TRUE)) {
      stop("Install the renv package and restart R.")
    }
    if (action == "renvInit") {
      if (has_renv() || active_project()) stop("This project already uses renv")
      # A package project normally prompts for its dependency discovery
      # strategy. Use DESCRIPTION in that case and never prompt on stdin.
      snapshot_type <- if (file.exists(file.path(project, "DESCRIPTION"))) "explicit" else "implicit"
      renv::init(project = project, bare = TRUE, restart = FALSE, profile = profile,
                 settings = list(snapshot.type = snapshot_type))
    } else if (action == "renvStatus") {
      renv::status(project = project)
    } else {
      lib <- project_library()
      if (action == "renvSnapshot") {
        renv::snapshot(project = project, library = lib, prompt = FALSE)
      } else {
        if (!file.exists(renv::paths$lockfile(project = project))) stop("Missing renv.lock")
        renv::restore(project = project, library = lib, prompt = FALSE, clean = FALSE)
      }
    }
    project_info()
  }

  text_field <- function(value, required = FALSE) {
    if (is.null(value) && !required) return("")
    if (!is.character(value) || length(value) != 1L || (required && !nzchar(value))) {
      stop("Expected a string")
    }
    value
  }

  index_field <- function(value, default = 0L, maximum = .Machine$integer.max) {
    if (is.null(value)) return(default)
    if (!is.numeric(value) || length(value) != 1L || !is.finite(value) ||
        value < 0 || value > maximum || value != floor(value)) {
      stop("Invalid index or page size")
    }
    if (value == 0) default else as.integer(value)
  }

  shorten <- function(x, width) {
    long <- !is.na(x) & nchar(x) > width
    x[long] <- paste0(substr(x[long], 1L, width - 1L), "\u2026")
    x
  }

  # Both is.matrix() and is.array() can dispatch S3 methods. Even an object's
  # dim attribute can itself carry a class with length() or [ methods.
  object_shape <- function(x) {
    shape <- attr(x, "dim", exact = TRUE)
    if (is.object(shape)) unclass(shape) else shape
  }

  is_matrix <- function(x) length(object_shape(x)) == 2L
  shape_kind <- function(shape) if (length(shape) == 2L) "matrix" else "array"
  is_table <- function(x, shape = object_shape(x)) is.data.frame(x) || length(shape) == 2L

  # Names and classes are display data. Only the root is looked up by name.
  # Descendants use positions to preserve duplicate, blank and non-syntactic names.
  object_depth <- 16L
  # children pages stop at 100 rows. Search may look further, but not past
  # the largest list the browser can already address one page at a time.
  object_find_limit <- 100000L
  object_path <- function(path, members = NULL) {
    if (is.null(path)) path <- list()
    if (!is.list(path) || !is.null(names(path)) || length(path) > object_depth) {
      stop("Invalid object path")
    }
    positions <- vapply(path, function(index) {
      value <- index_field(index)
      if (value == 0L) stop("Expected a one-based object position")
      value
    }, integer(1L))
    if (!is.null(members)) {
      if (!is.list(members) || !is.null(names(members)) || length(members) != length(path)) {
        stop("Invalid object members")
      }
      keys <- vapply(members, function(key) {
        if (!is.character(key) || length(key) != 1L || is.na(key) || Encoding(key) == "bytes" ||
            !validUTF8(key) || nchar(key, "bytes") > 10001L ||
            (nzchar(key) && (!substr(key, 1L, 1L) %in% c("@", "$") || nchar(key) == 1L))) {
          stop("Invalid object member")
        }
        enc2utf8(key)
      }, character(1L))
      if (any(nzchar(keys))) attr(positions, "members") <- keys
    }
    positions
  }
  path_members <- function(path) {
    keys <- attr(path, "members", exact = TRUE)
    if (is.null(keys)) rep("", length(path)) else keys
  }

  system_names <- c(".Last.value", ".Random.seed")
  user_names <- function() setdiff(ls(envir = .GlobalEnv, all.names = TRUE), system_names)

  # Only a trusted desktop file picker can stage an image. No request carries
  # a project path or an expression. Unserialization is explicitly authorized
  # before preview; this environment isolates bindings, not executable content.
  workspace_pending <- NULL
  workspace_password_used <- FALSE
  workspace_limit <- 64 * 1024^2
  workspace_protected <- function(keys) {
    keys[vapply(keys, function(k) {
      k %in% private_names || bindingIsActive(k, .GlobalEnv) || bindingIsLocked(k, .GlobalEnv)
    }, logical(1L), USE.NAMES = FALSE)]
  }
  workspace_names <- function(env) {
    keys <- setdiff(ls(envir = env, all.names = TRUE), system_names)
    if (length(keys) > 10000L || any(!nzchar(keys)) ||
        any(nchar(keys, type = "bytes") > 1024L) || anyNA(keys)) {
      stop("Unsupported R workspace object names or count")
    }
    keys
  }
  # The global catalog repeats names in the object tree and completions.
  # Count escaped bytes before importing anything, including names already
  # in the destination. A tiny compressed image can have enormous metadata.
  workspace_budget <- function(keys) {
    if (length(keys) > 10000L || nchar(encode(keys), type = "bytes") > 1024^2) {
      reply$errorCode <<- "workspaceNames"
      stop("Workspace object names exceed the catalog budget")
    }
  }
  workspace_op <- function(request) {
    op <- request[["op"]]
    id <- text_field(request[["workspaceId"]], required = TRUE)
    allowed <- c("op", "id", "workspaceId", if (op == "workspaceApply") "workspaceReplace",
                 if (op == "workspaceSave") c("workspacePort", "workspacePeer"))
    if (!initialized || !all(names(request) %in% allowed) ||
        !grepl("^[A-Za-z0-9]{26}$", id) || nchar(id, type = "bytes") != 26L) {
      stop("Invalid workspace request")
    }
    path <- file.path(output_dir, paste0("workspace-", id, ".RData"))
    if (op == "workspaceSave") {
      # The catalog redacts bindings, but a password may also be inside an
      # existing list, a closure, a delayed value or an environment. Do not
      # try to discover all such references by traversing user objects.
      if (workspace_password_used || any(user_names() %in% private_names)) {
        reply$errorCode <<- "workspacePrivate"
        stop("Cannot save a workspace containing private data")
      }
      keys <- workspace_names(.GlobalEnv)
      workspace_budget(keys)
      if (!length(keys)) stop("No global objects to save")
      if (any(vapply(keys, bindingIsActive, logical(1L), env = .GlobalEnv))) {
        stop("Cannot save active bindings in the global environment")
      }
      # The desktop bounds this one-shot stream during serialization.
      # Authenticate both directions before writing any workspace data.
      port <- index_field(request[["workspacePort"]], 0L, 65535L)
      peer <- text_field(request[["workspacePeer"]], required = TRUE)
      if (port <= 0L || !grepl("^[A-Za-z0-9]{26}$", peer) || nchar(peer, type = "bytes") != 26L) {
        stop("Invalid workspace transfer")
      }
      target <- socketConnection(host = "127.0.0.1", port = port, blocking = TRUE,
                                 open = "w+b", timeout = 30L)
      on.exit(close(target), add = TRUE)
      writeBin(charToRaw(id), target)
      flush(target)
      if (!identical(readBin(target, "raw", n = 26L), charToRaw(peer))) {
        stop("Invalid workspace receiver")
      }
      base::save(list = keys, file = target, envir = .GlobalEnv, version = 3L,
                 eval.promises = FALSE)
      flush(target)
      return(list(id = id, count = length(keys)))
    }
    if (op == "workspacePreview") {
      link <- suppressWarnings(Sys.readlink(path))
      if ((!is.na(link) && nzchar(link)) || !isTRUE(utils::file_test("-f", path)) ||
          !isTRUE(file.size(path) <= workspace_limit)) stop("Invalid workspace image")
      stage <- new.env(parent = .GlobalEnv)
      base::load(path, envir = stage)
      keys <- workspace_names(stage)
      if (any(vapply(keys, bindingIsActive, logical(1L), env = stage))) {
        stop("Cannot restore active bindings")
      }
      workspace_budget(union(keys, user_names()))
      existing <- intersect(keys, user_names())
      protected <- workspace_protected(existing)
      workspace_pending <<- list(id = id, stage = stage, keys = keys, existing = existing)
      return(list(id = id, count = length(keys), conflicts = length(existing),
                  protected = length(protected), examples = as.list(utils::head(setdiff(keys, existing), 5L)),
                  duplicates = as.list(utils::head(existing, 5L))))
    }
    pending <- workspace_pending
    if (is.null(pending) || !identical(id, pending$id)) stop("The workspace preview expired")
    workspace_pending <<- NULL
    if (op == "workspaceCancel") return(list(id = id, count = 0L))
    replace <- flag(request[["workspaceReplace"]])
    keys <- pending$keys
    workspace_budget(union(keys, user_names()))
    conflicts <- intersect(keys, user_names())
    if (!identical(pending$existing, conflicts) || environmentIsLocked(.GlobalEnv) ||
        (replace && length(workspace_protected(conflicts)))) {
      stop("Cannot replace protected or changed global objects")
    }
    selected <- if (replace) keys else setdiff(keys, conflicts)
    if (length(selected)) {
      # Copy the bindings as a group after checking every target, including
      # hidden names. list2env would force pending promises.
      suspendInterrupts(.Internal(importIntoEnv(.GlobalEnv, selected, pending$stage, selected)))
      resolved <<- list()
      drill_roots <<- list()
    }
    list(id = id, count = length(selected), conflicts = length(conflicts))
  }

  # search() may also contain arbitrary environments named "package:...".
  # Never load a namespace in response to a browser request. Reject aliases,
  # duplicated names and anything other than the currently attached package.
  attached_packages <- function() {
    path <- search()
    labels <- grep("^package:[A-Za-z][A-Za-z0-9.]*$", path, value = TRUE)
    result <- list()
    for (label in labels) {
      positions <- which(path == label)
      if (length(positions) != 1L) next
      env <- as.environment(positions)
      ns <- .getNamespace(substring(label, 9L))
      if (is.null(ns) || !environmentIsLocked(env)) next
      if (label == "package:base") {
        if (!identical(env, baseenv())) next
      } else if (!identical(attr(env, "path", exact = TRUE), getNamespaceInfo(ns, "path"))) next
      result[[label]] <- list(env = env, namespace = ns)
    }
    result
  }

  package_source <- function(label) {
    pkg <- attached_packages()[[label]]
    if (is.null(pkg)) stop("Expected an attached package environment")
    members <- ls(envir = pkg$env, all.names = TRUE)
    if (!identical(pkg$env, baseenv())) {
      # Lazy datasets (including iris) need not be namespace exports.
      data <- getNamespaceInfo(pkg$namespace, "lazydata")
      keys <- getNamespaceExports(pkg$namespace)
      if (is.environment(data)) keys <- c(keys, ls(envir = data, all.names = TRUE))
      members <- intersect(members, keys)
    }
    list(env = pkg$env, members = members)
  }

  clear_objects <- function(expected, remove = expected) {
    if (!is.list(expected) || !is.null(names(expected)) || !length(expected)) {
      stop("Expected a non-empty list of global object names")
    }
    keys <- vapply(expected, text_field, character(1L), required = TRUE)
    if (anyDuplicated(keys) || !setequal(keys, user_names())) {
      stop("Global objects changed. Refresh variables before clearing.")
    }
    # A targeted removal must never fall back to clearing the workspace.
    # Check every target before the first removal, without reading its value.
    if (!is.list(remove) || !is.null(names(remove)) || !length(remove)) {
      stop("Expected objects to remove")
    }
    all_keys <- keys
    keys <- vapply(remove, text_field, character(1L), required = TRUE)
    if (anyDuplicated(keys) || !all(keys %in% all_keys)) stop("Expected unique global object names")
    if (environmentIsLocked(.GlobalEnv) || any(vapply(keys, bindingIsLocked, logical(1L), env = .GlobalEnv))) {
      stop("Cannot clear locked global bindings")
    }
    # Remove bindings by name, including active and delayed bindings. Reading
    # their values to construct a backup would itself run arbitrary code.
    suspendInterrupts(rm(list = keys, envir = .GlobalEnv, inherits = FALSE))
  }

  # Base R has no public promise predicate. On jsonlite-only installations
  # keep package bindings opaque until an explicit resolveObject request.
  lazy_bindings <- if (requireNamespace("rlang", quietly = TRUE)) rlang::env_binding_are_lazy
  resolved <- list()
  binding_snapshot <- function(name, env) {
    # substitute() deliberately skips .GlobalEnv. Copy the binding, not its
    # value, into a private frame using the same primitive as importIntoEnv.
    # A promise yields its unevaluated expression. If the interpreter cannot
    # copy it, treat it as opaque rather than trying get() as a fallback.
    frame <- new.env(hash = FALSE, parent = emptyenv())
    tryCatch({
      .Internal(importIntoEnv(frame, "item", env, name))
      substitute(item, frame)
    }, error = function(e) quote(item))
  }
  # The browser, completion snapshot and agent listings share this guard.
  # Keep names only, even after reassignment. Explicit user output and later
  # transformations in R code cannot be controlled by the object browser.
  private_names <- character()
  read_binding <- function(env, name, lazy = NULL, member = FALSE) {
    if (identical(env, .GlobalEnv) && name %in% private_names) return(list(binding = "private"))
    if (bindingIsActive(name, env)) return(list(binding = "active"))
    if (!is.null(lazy_bindings)) {
      if (is.null(lazy)) lazy <- lazy_bindings(env, name)
      if (isTRUE(lazy)) return(list(binding = "lazy"))
      return(list(value = get(name, envir = env, inherits = FALSE)))
    }
    if (!member && !identical(env, .GlobalEnv)) {
      saved <- resolved[[environmentName(env)]][[name]]
      if (!is.null(saved)) return(saved)
      return(list(binding = "lazy"))
    }
    value <- binding_snapshot(name, env)
    if ((is.call(value) || is.symbol(value)) && !is.object(value)) return(list(binding = "lazy"))
    list(value = value)
  }

  # Do not run a class's length, names, [[, [, dim or format methods while
  # browsing. Most classed lists (including data frames) have a names vector.
  object_length <- function(x) {
    if (!is.object(x)) return(length(x))
    labels <- attr(x, "names", exact = TRUE)
    if (!is.null(labels)) return(length(if (is.object(labels)) unclass(labels) else labels))
    length(unclass(x))
  }

  # Browse an anonymous user environment one level at a time. No parents,
  # search path, namespaces, R6 private state or hidden infrastructure.
  # An input helper can put a password in a pre-existing environment by
  # reference without changing its root binding. Do not revisit its fields.
  environment_keys <- function(x) {
    if (workspace_password_used || identical(x, .GlobalEnv) || identical(x, baseenv()) ||
        identical(x, emptyenv()) || exists(".__NAMESPACE__.", envir = x, inherits = FALSE) ||
        nzchar(environmentName(x)) || inherits(x, "R6ClassGenerator")) return(character())
    keys <- ls(envir = x, all.names = FALSE, sorted = FALSE)
    valid <- !is.na(keys) & nzchar(keys) & Encoding(keys) != "bytes" & validEnc(keys)
    keys <- enc2utf8(keys[valid])
    keys[nchar(keys, "bytes") <= 10000L]
  }
  # Environments can have aliases or cycles. Count their public fields
  # once per request by identity, without sorting or retaining the names.
  # Never reuse a count after code has had a chance to mutate the fields.
  environment_counts <- NULL
  count_environment <- function(x, keys = NULL) {
    if (is.null(environment_counts)) environment_counts <<- utils::hashtab("address")
    if (is.null(keys)) {
      count <- utils::gethash(environment_counts, x)
      if (!is.null(count)) return(count)
      keys <- environment_keys(x)
    }
    count <- length(keys)
    utils::sethash(environment_counts, x, count)
    count
  }
  environment_members <- function(x) {
    keys <- environment_keys(x)
    if (!count_environment(x, keys)) return(character())
    # Independent of the user's collation locale. Paths check the original
    # name too, so inserting an earlier binding cannot redirect a stale click.
    paste0("$", sort(keys, method = "radix"))
  }

  # Only stored slots are safe to browse. Enumerating class definitions or
  # synthesizing .Data can load a namespace or invoke a user-defined method.
  # Keep the exact name separately from the shortened label and the position.
  object_members <- function(x) {
    if (!isS4(x)) return(if (is.environment(x)) environment_members(x))
    slots <- names(attributes(x))
    valid <- !is.na(slots) & nzchar(slots) & Encoding(slots) != "bytes" & validEnc(slots) &
      !slots %in% c("class", ".Data", ".S3Class", ".xData", ".Environment")
    slots <- enc2utf8(slots[valid])
    slots <- slots[nchar(slots, "bytes") <= 10000L]
    if (!length(slots)) return(character())
    paste0("@", slots)
  }
  object_member_value <- function(x, key) {
    name <- substring(key, 2L)
    # The non-generic slot accessor decodes a stored NULL correctly.
    if (startsWith(key, "@")) return(methods::slot(x, name))
    item <- read_binding(x, name, member = TRUE)
    if (!is.null(item$binding)) stop("Evaluate this binding first")
    item$value
  }
  object_member_row <- function(x, key, depth) {
    label <- shorten(key, 256L)
    if (startsWith(key, "@")) {
      item <- object_summary(label, object_member_value(x, key), depth)
    } else {
      # A call frame may contain a missing formal with no default.
      # Leave that binding opaque without dropping its siblings.
      entry <- tryCatch(read_binding(x, substring(key, 2L), member = TRUE),
                        error = function(e) list(binding = "unavailable"))
      item <- if (is.null(entry$binding)) object_summary(label, entry$value, depth) else
        list(name = label, type = entry$binding, binding = entry$binding)
    }
    item$member <- key
    item
  }

  # Only known storage layouts can be split into independent values without
  # letting a class's [ or [[ method run during a passive tree refresh.
  object_vector <- function(x) {
    if (!is.object(x)) return(TRUE)
    if (integer64_column(x)) return(isNamespaceLoaded("bit64"))
    if (standard_labelled(x) || !is.null(temporal_kind(x))) return(TRUE)
    cls <- attr(x, "class", exact = TRUE)
    if (typeof(x) != "integer" ||
        !(identical(cls, "factor") || identical(cls, c("ordered", "factor")))) return(FALSE)
    levels <- attr(x, "levels", exact = TRUE)
    is.character(levels) && !is.object(levels)
  }

  # Never copy names, dimensions, arbitrary attributes or the entire parent.
  # Keep the storage metadata required to inspect the same scalar by path.
  object_element <- function(x, i) {
    value <- .subset2(x, i)
    if (!is.object(x) || !is.atomic(x)) return(value)
    for (key in c("levels", "tzone", "units", "label", "labels")) {
      meta <- attr(x, key, exact = TRUE)
      if (!is.null(meta) && is.atomic(meta) && !is.object(meta)) attr(value, key) <- meta
    }
    attr(value, "class") <- attr(x, "class", exact = TRUE)
    value
  }

  # Search and the parent/child previews must agree on escaping, truncation,
  # factor levels, exact 64-bit IDs and times. Work on the requested slice.
  object_vector_text <- function(x, rows) {
    if (integer64_column(x)) {
      preview <- integer64_preview(x, rows)
    } else if (inherits(x, "factor")) {
      levels <- attr(x, "levels", exact = TRUE)
      codes <- .subset(x, rows)
      # Out-of-range or negative codes must not turn into exclusion indices.
      if (!is.integer(codes) || !is.character(levels)) stop("Invalid factor storage")
      codes[!is.na(codes) & codes <= 0L] <- NA_integer_
      preview <- .subset(levels, codes)
    } else {
      preview <- if (is.object(x)) temporal_text(x, rows)
      if (is.null(preview)) preview <- .subset(x, rows)
    }
    text <- shorten(as.character(preview), 50L)
    if (is.character(x)) text <- encodeString(text, quote = '"', na.encode = FALSE)
    text[is.na(text)] <- "NA"
    text
  }

  child_count <- function(x, shape = object_shape(x)) {
    if (isS4(x)) return(length(object_members(x)))
    if (is.environment(x)) return(count_environment(x))
    if (length(shape) == 2L) return(0L)
    if (typeof(x) == "list") return(object_length(x))
    if (is.atomic(x) && is.null(shape) && object_vector(x)) {
      n <- object_length(x)
      if (n > 1L && n <= .Machine$integer.max) return(n)
    }
    0L
  }

  object_value <- function(name, path, env = .GlobalEnv) {
    item <- read_binding(env, name)
    if (!is.null(item$binding)) stop("Evaluate this binding first")
    value <- item$value
    keys <- path_members(path)
    for (step in seq_along(path)) {
      i <- path[[step]]
      key <- keys[[step]]
      members <- object_members(value)
      if (is.null(members)) {
        if (nzchar(key) || i > child_count(value)) stop("Object changed. Refresh variables.")
        value <- object_element(value, i)
      } else {
        if (i > length(members) || !identical(key, members[[i]])) stop("Object changed. Refresh variables.")
        value <- object_member_value(value, key)
      }
    }
    value
  }

  # The first class remains the display type. An extra icon hint can use
  # an inherited class or storage type without opening slots or bindings.
  known_classes <- c("lm", "glm", "nls", "ggplot", "ggplot2::ggplot", "recordedplot",
                     "htest", "formula", "ts", "xts", "zoo", "ordered", "factor",
                     "Date", "POSIXct", "POSIXlt", "POSIXt", "hms", "difftime",
                     "haven_labelled", "haven_labelled_spss", "labelled")
  object_kind <- function(x, shape) {
    if (is.environment(x)) {
      return(if (inherits(x, c("R6", "R6ClassGenerator"))) "r6" else "environment")
    }
    if (is.function(x)) return("function")
    if (length(shape)) return(shape_kind(shape))
    # Prefer the earliest recognized class, e.g. glm before its parent lm.
    positions <- inherits(x, known_classes, which = TRUE)
    matches <- which(positions > 0L)
    if (length(matches)) {
      kind <- known_classes[matches[which.min(positions[matches])]]
      return(if (kind == "ggplot2::ggplot") "ggplot" else kind)
    }
    storage <- typeof(x)
    if (storage == "double") return("numeric")
    if (storage %in% c("integer", "character", "logical", "complex", "raw", "list", "expression")) storage
  }

  object_summary <- function(name, x, depth = 0L) {
    result <- list(name = name, type = "", summary = "", rows = 0L, columns = 0L,
                   table = FALSE, widget = FALSE, childCount = 0L)
    tryCatch({
      result$type <- shorten(.subset2(class(x), 1L), 100L)
      if (isS4(x) || is.environment(x)) {
        result$kind <- if (isS4(x)) "s4" else object_kind(x, NULL)
        if (depth < object_depth) result$childCount <- child_count(x)
        if (result$childCount > 0L) {
          result$summary <- paste0("[", result$childCount, "]")
          if (isS4(x)) result$searchDescendants <- TRUE
        }
        return(result)
      }
      shape <- object_shape(x)
      result$table <- is_table(x, shape)
      result$widget <- inherits(x, "htmlwidget")
      if (is.object(x) && !result$widget && !is.data.frame(x)) {
        kind <- object_kind(x, shape)
        if (!is.null(kind) && !identical(kind, result$type)) result$kind <- kind
      }
      if (depth < object_depth) result$childCount <- child_count(x, shape)
      if (typeof(x) == "list" && result$childCount > 0L) result$searchDescendants <- TRUE
      if (result$table) {
        if (is.null(shape)) shape <- c(.row_names_info(x, 2L), object_length(x))
        result$rows <- .subset2(shape, 1L)
        result$columns <- .subset2(shape, 2L)
        result$summary <- paste(result$rows, "\u00d7", result$columns)
      } else if (is.function(x)) {
        parameters <- names(formals(x))
        result$summary <- paste0("(", paste(utils::head(parameters, 12L), collapse = ", "),
                                 if (length(parameters) > 12L) ", \u2026", ")")
      } else if (is.null(x)) {
        result$summary <- "NULL"
      } else if (is.atomic(x) || typeof(x) == "list") {
        n <- object_length(x)
        result$summary <- paste0("[", n, "]")
        if (is.atomic(x) && n > 0L) {
          if (integer64_column(x) && !isNamespaceLoaded("bit64")) return(result)
          text <- object_vector_text(x, seq_len(min(4L, n)))
          result$summary <- paste(text, collapse = ", ")
          if (n > 4L) result$summary <- paste0(result$summary, " \u2026 [", n, "]")
        }
      }
      result$summary <- shorten(result$summary, 200L)
      result
    }, error = function(e) {
      result$summary <- shorten(conditionMessage(e), 200L)
      result
    })
  }

  # Completion is a snapshot. Typing in the UI must never evaluate a draft,
  # force a promise or run a user-defined names(), $ or [[ method. Reuse the
  # values already inspected by objects() and bound both names and payload.
  console_budget <- 0L
  console_members <- list()
  console_path <- NULL
  console_names <- function(labels, maximum) {
    if (!is.character(labels) || is.object(labels) || !length(labels)) return(character())
    labels <- .subset(labels, seq_len(min(length(labels), maximum)))
    keep <- !is.na(labels) & nzchar(labels) & nchar(labels, "bytes") <= 256L &
            Encoding(labels) != "bytes" & validEnc(labels)
    labels <- labels[keep]
    labels[!grepl("[[:cntrl:]]", labels)]
  }
  remember_member <- function(name, value) {
    if (console_budget <= 0L || length(console_members) >= 512L || isS4(value)) return()
    # Keep zero and single names as JSON arrays while encoding all keys
    # in one pass. Boxing thousands of fields stalls every execution.
    if (is.function(value)) {
      keys <- console_names(names(formals(value)), min(100L, console_budget))
      item <- list(name = name, arguments = I(keys))
    } else if (typeof(value) == "list") {
      keys <- console_names(attr(value, "names", exact = TRUE), min(4096L, console_budget))
      if (!length(keys)) return()
      item <- list(name = name, fields = I(keys))
    } else return()
    console_members[[length(console_members) + 1L]] <<- item
    console_budget <<- console_budget - length(keys)
  }

  console_index <- function(environments, namespaces) {
    index <- list(members = console_members)
    # The search path can contain user environments named "package:foo".
    # Only report bare completions for the same verified attachments as Variables.
    attached <- sub("^package:", "", environments)
    loaded <- sort(namespaces, method = "radix")
    signature <- list(attached, loaded)
    if (identical(signature, console_path)) return(index)
    # Enumerate names only. Do not load packages or force exported objects.
    remaining <- 16000L
    packages <- list()
    for (pkg in utils::head(unique(c(attached, loaded)), 128L)) {
      if (!remaining) break
      if (!pkg %in% loaded) next
      exports <- sort(getNamespaceExports(pkg), method = "radix")
      exports <- console_names(exports, min(4096L, remaining))
      packages[[length(packages) + 1L]] <- list(name = pkg, attached = pkg %in% attached, exports = I(exports))
      remaining <- remaining - length(exports)
    }
    index$packages <- packages
    console_path <<- signature
    index
  }


  objects <- function(env, keys, builtin = FALSE) {
    lazy <- if (!is.null(lazy_bindings) && length(keys)) lazy_bindings(env, keys)
    lapply(seq_along(keys), function(i) {
      name <- keys[i]
      item <- read_binding(env, name, lazy[i])
      if (is.null(item$binding)) {
        if (!builtin) remember_member(name, item$value)
        result <- object_summary(name, item$value)
      } else {
        result <- list(name = name, type = item$binding, binding = item$binding)
      }
      if (builtin) result$builtin <- TRUE
      result
    })
  }

  object_children <- function(request, name, path, env) {
    if (length(path) >= object_depth) stop("Object path too deep")
    offset <- index_field(request$offset)
    limit <- index_field(request$limit, 50L, 100L)
    x <- object_value(name, path, env)
    members <- object_members(x)
    n <- if (is.null(members)) child_count(x) else length(members)
    count <- min(limit, max(n - offset, 0L))
    labels <- if (is.null(members)) object_find_names(x, count, offset)
    lapply(offset + seq_len(count), function(i) {
      if (!is.null(members)) {
        item <- object_member_row(x, members[[i]], length(path) + 1L)
      } else {
        label <- labels[[i - offset]]
        item <- object_summary(shorten(label, 256L), object_element(x, i), length(path) + 1L)
      }
      if (!identical(env, .GlobalEnv) || name %in% system_names) item$builtin <- TRUE
      item
    })
  }

  # Pages and search use the same positional fallback without dispatching
  # names(). Keep full labels for matching and shorten only the returned rows.
  object_find_names <- function(x, scanned, start = 0L) {
    if (scanned < 1L) return(character())
    shown <- paste0("[[", start + seq_len(scanned), "]]")
    labels <- attr(x, "names", exact = TRUE)
    if (is.object(labels)) labels <- unclass(labels)
    if (!is.character(labels) || length(labels) <= start) return(shown)
    raw <- labels[start + seq_len(min(length(labels) - start, scanned))]
    keep <- which(!is.na(raw) & nzchar(raw))
    if (!length(keep)) return(shown)
    keep <- keep[Encoding(raw[keep]) != "bytes" & validEnc(raw[keep])]
    if (length(keep)) shown[keep] <- enc2utf8(raw[keep])
    shown
  }

  # Descend through list storage (including data frames) and stored slots.
  # A vector contributes its summary, never a scan of its individual cells.
  # Do not follow environments or language objects during a recursive search.
  object_find_recursive <- function(request, x, path, needle, builtin) {
    offset <- index_field(request[["offset"]], 0L, object_find_limit - 1L)
    limit <- index_field(request[["limit"]], 50L, 50L)
    if (typeof(x) != "list" && !isS4(x)) stop("Select a list, data frame or S4 object to search its descendants")
    matched <- scanned <- used <- 0L
    truncated <- depth_limited <- FALSE
    matches <- paths <- list()
    hit <- function(text) {
      if (!is.character(text) || length(text) != 1L || is.na(text) || !nzchar(text)) return(FALSE)
      grepl(needle, chartr("ABCDEFGHIJKLMNOPQRSTUVWXYZ", "abcdefghijklmnopqrstuvwxyz", text), fixed = TRUE)
    }
    # Plain numeric/logical scalars and plain lists have fixed display
    # types and short summaries. Skip construction of a full row for every
    # miss in an unclassed list of many thousands of individual values.
    basic_types <- c(integer = "integer", double = "numeric", logical = "logical", list = "list")
    basic_hits <- vapply(basic_types, hit, logical(1L))
    null_hit <- hit("NULL")
    walk <- function(node, positions, ancestors, keys) {
      depth <- length(positions) + 1L
      members <- object_members(node)
      n <- child_count(node)
      end <- 0L
      for (i in seq_len(n)) {
        if (scanned >= object_find_limit) {
          truncated <<- TRUE
          return(invisible(NULL))
        }
        # Batch label matching without allocating a 100k vector at each
        # depth. Only visited nodes contribute to counts or read a value.
        if (i > end) {
          start <- i - 1L
          size <- min(256L, n - start, object_find_limit - scanned)
          end <- start + size
          labels <- if (is.null(members)) object_find_names(node, size, start) else members[start + seq_len(size)]
          folded <- chartr("ABCDEFGHIJKLMNOPQRSTUVWXYZ", "abcdefghijklmnopqrstuvwxyz", labels)
          name_hits <- grepl(needle, folded, fixed = TRUE)
        }
        scanned <<- scanned + 1L
        label <- labels[[i - start]]
        key <- if (is.null(members)) "" else members[[i]]
        value <- if (is.null(members)) .subset2(node, i) else object_member_value(node, key)
        item <- NULL
        found <- name_hits[[i - start]]
        if (!found) {
          if (is.null(value)) {
            found <- null_hit
          } else if (!is.object(value) && is.null(attr(value, "dim", exact = TRUE)) &&
                     typeof(value) %in% names(basic_hits) && (typeof(value) == "list" || length(value) == 1L)) {
            found <- basic_hits[[typeof(value)]]
            if (!found) {
              text <- if (typeof(value) == "list") paste0("[", length(value), "]") else as.character(value)
              found <- hit(if (is.na(text)) "NA" else text)
            }
          } else {
            item <- object_summary("", value, depth)
            found <- hit(item$type) || hit(item$summary)
          }
        }
        if (found) {
          matched <<- matched + 1L
          if (matched > offset && used < limit) {
            used <<- used + 1L
            if (is.null(item)) item <- object_summary("", value, depth)
            item$name <- shorten(label, 256L)
            item$position <- i
            if (builtin) item$builtin <- TRUE
            if (nzchar(key)) item$member <- key
            matches[[used]] <<- item
            trace <- list(path = as.list(c(positions, i)), ancestors = as.list(ancestors))
            if (nzchar(key) || any(nzchar(keys))) trace$members <- as.list(c(keys, key))
            paths[[used]] <<- trace
          }
        }
        if ((typeof(value) != "list" && !isS4(value)) || !child_count(value)) next
        if (depth >= object_depth) {
          depth_limited <<- TRUE
        } else {
          walk(value, c(positions, i), c(ancestors, shorten(label, 80L)), c(keys, key))
          if (truncated) return(invisible(NULL))
        }
      }
      invisible(NULL)
    }
    walk(x, path, character(), path_members(path))
    result <- list(recursive = TRUE, childCount = child_count(x), scanned = scanned,
                   matched = matched, matches = matches, paths = paths)
    if (truncated) result$truncated <- TRUE
    if (depth_limited) result$depthLimited <- TRUE
    if (matched > offset + used) result$more <- TRUE
    result
  }

  # The variable tree searches only the page it has loaded. This counts
  # names, display types and summaries beyond that page. A value is read
  # only after its name misses, through the same primitive summary a returned
  # row uses. The icon hint is not a search field. ASCII case is folded
  # without tolower, whose locale could change which letters match.
  # Compare the same text that children() displays, without building a
  # complete object row for each of up to 100,000 scalar values. Bound the
  # temporary strings and preserve one absolute index per name/value hit.
  object_vector_hits <- function(x, selected, needle) {
    hit <- function(text) {
      grepl(needle, chartr("ABCDEFGHIJKLMNOPQRSTUVWXYZ", "abcdefghijklmnopqrstuvwxyz", text), fixed = TRUE)
    }
    if (hit(.subset2(class(x), 1L))) return(rep.int(TRUE, length(selected)))
    remaining <- which(!selected)
    for (start in seq.int(1L, length(remaining), by = 1024L)) {
      rows <- remaining[start:min(start + 1023L, length(remaining))]
      selected[rows] <- tryCatch({
        text <- object_vector_text(x, rows)
        hit(shorten(text, 200L))
      }, error = function(e) {
        # Invalid encodings in one cell must not hide valid neighbours.
        vapply(rows, function(i) hit(object_summary("", object_element(x, i))$summary), logical(1L))
      })
    }
    selected
  }

  object_find <- function(request, name, path, env) {
    if (any(c("code", "run", "eval", "render", "knit") %in% names(request))) {
      stop("Object search does not run code")
    }
    query <- request[["query"]]
    if (!is.character(query) || length(query) != 1L || is.na(query) || !nzchar(query) ||
        nchar(query, "bytes") > 256L || Encoding(query) == "bytes" || !validUTF8(query) ||
        grepl("[[:cntrl:]]", query)) {
      stop("Invalid object search")
    }
    if (length(path) >= object_depth) stop("Object path too deep")
    recursive <- flag(request[["recursive"]])
    x <- object_value(name, path, env)
    needle <- chartr("ABCDEFGHIJKLMNOPQRSTUVWXYZ", "abcdefghijklmnopqrstuvwxyz", enc2utf8(query))
    if (recursive) {
      builtin <- !identical(env, .GlobalEnv) || name %in% system_names
      return(object_find_recursive(request, x, path, needle, builtin))
    }
    members <- object_members(x)
    n <- if (is.null(members)) child_count(x) else length(members)
    truncated <- n > object_find_limit
    scanned <- if (truncated) object_find_limit else n
    shown <- if (is.null(members)) object_find_names(x, scanned) else members[seq_len(scanned)]
    folded <- chartr("ABCDEFGHIJKLMNOPQRSTUVWXYZ", "abcdefghijklmnopqrstuvwxyz", shown)
    name_hits <- if (length(folded)) which(grepl(needle, folded, fixed = TRUE)) else integer()
    selected <- rep(FALSE, scanned)
    if (length(name_hits)) selected[name_hits] <- TRUE
    if (length(name_hits) < scanned && is.null(members) && is.atomic(x)) {
      selected <- object_vector_hits(x, selected, needle)
    } else if (length(name_hits) < scanned) {
      fold <- function(text) chartr("ABCDEFGHIJKLMNOPQRSTUVWXYZ", "abcdefghijklmnopqrstuvwxyz", text)
      matches_text <- function(text) {
        if (!is.character(text) || length(text) != 1L || is.na(text) || !nzchar(text)) return(FALSE)
        grepl(needle, fold(text), fixed = TRUE)
      }
      depth <- length(path) + 1L
      for (i in seq_len(scanned)) {
        if (selected[[i]]) next
        if (is.environment(x) && !isS4(x)) {
          item <- object_member_row(x, members[[i]], depth)
          if (matches_text(item$type) || matches_text(item$summary)) selected[[i]] <- TRUE
          next
        }
        value <- if (is.null(members)) .subset2(x, i) else object_member_value(x, members[[i]])
        # A long list of missing elements has one fixed display.
        if (is.null(value)) {
          if (grepl(needle, "null", fixed = TRUE)) selected[[i]] <- TRUE
          next
        }
        item <- object_summary("", value, depth)
        if (matches_text(item$type) || matches_text(item$summary)) selected[[i]] <- TRUE
      }
    }
    hits <- which(selected)
    offset <- index_field(request$offset)
    limit <- index_field(request$limit, 50L, 100L)
    page <- hits[offset + seq_len(min(limit, max(length(hits) - offset, 0L)))]
    depth <- length(path) + 1L
    builtin <- !identical(env, .GlobalEnv) || name %in% system_names
    matches <- lapply(page, function(i) {
      item <- if (is.null(members)) object_summary(shorten(shown[[i]], 256L), object_element(x, i), depth) else
        object_member_row(x, members[[i]], depth)
      item$position <- i
      if (builtin) item$builtin <- TRUE
      item
    })
    result <- list(childCount = n, matched = length(hits), matches = matches)
    if (truncated) result$truncated <- TRUE
    if (length(hits) > offset + length(page)) result$more <- TRUE
    result
  }

  # A request returns at most one preview. Its ID, never the display title,
  # selects its pinned value in this kernel. Drop closed pages on the next
  # desktop operation, without running an extra command or a task callback.
  previews <- list()
  pending_preview <- NULL
  retain_previews <- function(live) {
    # Eight shared editor slots plus this session's last reopenable page.
    if (!is.list(live) || !is.null(names(live)) || length(live) > 9L ||
        !all(vapply(live, function(id) {
          is.character(id) && length(id) == 1L && !is.na(id) &&
            grepl("^[1-9][0-9]{0,9}\\z", id, perl = TRUE)
        }, logical(1L))) || anyDuplicated(live)) {
      stop("Invalid live table preview IDs")
    }
    if (length(previews)) previews <<- previews[names(previews) %in% unlist(live, use.names = FALSE)]
  }
  lookup <- function(name, preview_id = "", label = "") {
    if (nzchar(preview_id)) {
      preview <- previews[[preview_id]]
      if (!identical(preview_id, preview$id) ||
          (!is.null(preview$name) && !identical(name, preview$name)) ||
          (nzchar(label) && !identical(label, preview$environment))) {
        stop("Table preview expired. Run View() again.")
      }
      return(preview$value)
    }
    if (name %in% private_names) stop("Private binding")
    get(name, envir = .GlobalEnv, inherits = FALSE)
  }

  # as.character() uses 15 significant digits and honors OutDec. Keep
  # the short form for common values. Only expand decimals that would not
  # round-trip. The query generator embeds this helper for text comparisons.
  decimal_text <- function(v) {
    text <- base::as.character(v)
    point <- base::getOption("OutDec", ".")
    if (point != ".") text <- base::gsub(point, ".", text, fixed = TRUE)
    if (base::is.double(v)) {
      different <- base::which(base::is.finite(v) & base::as.numeric(text) != v)
      if (base::length(different)) {
        text[different] <- base::chartr(",", ".", base::sprintf("%.17g", v[different]))
      }
    }
    text
  }

  # Shared with the copied expression. as.character.hms() can choose
  # different precision and padding depending on the other rows in view.
  hms_text <- function(column) {
    seconds <- base::round(base::as.numeric(column, units = "secs"), 9L)
    # Missing times have no clock representation. Keep the same tokens as
    # numeric columns so is.na(), value filters and page statistics agree.
    special <- base::which(!base::is.finite(seconds))
    tokens <- base::as.character(seconds[special])
    seconds[special] <- 0
    whole <- base::floor(base::abs(seconds))
    result <- base::paste0(base::ifelse(seconds < 0, "-", ""), base::sprintf("%02.0f:%02.0f:%02.0f",
      whole %/% 3600, (whole %/% 60) %% 60, whole %% 60))
    partial <- base::which(base::abs(seconds) > whole)
    if (base::length(partial)) {
      fraction <- base::sprintf("%09.0f", (base::abs(seconds[partial]) - whole[partial]) * 1e9)
      result[partial] <- base::paste0(result[partial], ".", base::sub("0+$", "", fraction))
    }
    result[special] <- tokens
    result
  }

  # Passive views must not dispatch S3/S4 methods or load packages.
  # Recognize only standard atomic storage, allowing an outer I() wrapper.
  temporal_kind <- function(x) {
    if (!is.object(x) || isS4(x) || !typeof(x) %in% c("integer", "double") ||
        !is.null(attr(x, "dim", exact = TRUE))) return(NULL)
    cls <- attr(x, "class", exact = TRUE)
    if (typeof(cls) != "character" || is.object(cls) || !length(cls) || length(cls) > 3L) return(NULL)
    if (identical(.subset2(cls, 1L), "AsIs")) cls <- .subset(cls, -1L)
    if (identical(cls, "Date")) return("Date")
    if (identical(cls, c("POSIXct", "POSIXt")) || identical(cls, "POSIXct")) {
      zone <- attr(x, "tzone", exact = TRUE)
      if (!is.null(zone)) {
        if (typeof(zone) != "character" || is.object(zone) || !length(zone) %in% c(1L, 3L)) return(NULL)
        # A three-part tzone appends standard and daylight abbreviations.
        name <- .subset2(zone, 1L)
        if (is.na(name) || Encoding(name) == "bytes" || !validEnc(name) || nchar(name, "bytes") > 256L) return(NULL)
      }
      return("POSIXct")
    }
    units <- attr(x, "units", exact = TRUE)
    if (identical(cls, c("hms", "difftime")) && identical(units, "secs")) return("hms")
    if (identical(cls, "difftime") && typeof(units) == "character" && !is.object(units) &&
        length(units) == 1L && units %in% c("secs", "mins", "hours", "days", "weeks")) return("difftime")
    NULL
  }

  temporal_text <- function(x, rows) {
    kind <- temporal_kind(x)
    if (is.null(kind) || is.object(rows) || !typeof(rows) %in% c("integer", "double") ||
        any(!is.finite(rows) | rows < 1 | rows != floor(rows))) return(NULL)
    if (!length(rows)) return(character())
    values <- .subset(x, rows)
    attributes(values) <- NULL
    if (kind == "hms") return(hms_text(values))
    if (kind == "difftime") {
      text <- decimal_text(values)
      keep <- !is.na(text)
      text[keep] <- paste(text[keep], .subset2(attr(x, "units", exact = TRUE), 1L))
      return(text)
    }
    zone <- attr(x, "tzone", exact = TRUE)
    if (kind == "Date") {
      zone <- "UTC"
      values <- floor(values) * 86400
    } else zone <- if (is.null(zone)) "" else .subset2(zone, 1L)
    # A fixed format preserves midnight even when every row has the same time.
    times <- as.POSIXlt.POSIXct(.POSIXct(values, zone), tz = zone)
    format.POSIXlt(times, if (kind == "Date") "%Y-%m-%d" else "%Y-%m-%d %H:%M:%S")
  }

  # integer64 encodes signed integers in double storage. RDS restores
  # the bits and class, but not necessarily the package's subset method.
  integer64_column <- function(column) {
    if (!is.object(column) || !inherits(column, "integer64")) return(FALSE)
    cls <- attr(column, "class", exact = TRUE)
    if (typeof(column) != "double" || isS4(column) || !is.null(attr(column, "dim", exact = TRUE)) ||
        !(identical(cls, "integer64") || identical(cls, c("AsIs", "integer64")))) {
      stop("Unsupported integer64 storage, dimensions or subclass")
    }
    TRUE
  }
  # Reject unsupported matrix storage before a subscript can discard
  # the integer64 class and expose its bits as floating-point numbers.
  check_table <- function(x, shape = object_shape(x)) {
    if (!is_table(x, shape)) stop("Expected a data frame or matrix")
    if (inherits(x, "integer64")) stop("Unsupported integer64 matrix")
  }
  need_bit64 <- function() {
    if (!isNamespaceLoaded("bit64") && !requireNamespace("bit64", quietly = TRUE)) {
      stop("Reading integer64 columns requires the bit64 package")
    }
  }

  # A passive preview must neither attach a package nor call a user's
  # [ or length method. Pass only the validated slice of double storage
  # to the package's own converter. Never print those bits as doubles.
  integer64_preview <- function(column, rows) {
    bit64::as.character.integer64(.subset(column, rows))
  }

  # str() would treat an RDS integer64 as a double until its package
  # registers the str method. Check only the same positional list slices
  # as this explicit inspection; do not force bindings or run getters.
  inspect_object <- function(x) {
    levels <- 3L
    limit <- 100L
    prepare <- function(value, depth) {
      if (integer64_column(value)) return(need_bit64())
      if (depth < levels && typeof(value) %in% c("list", "pairlist")) {
        for (i in seq_len(min(limit, object_length(value)))) {
          prepare(.subset2(value, i), depth + 1L)
        }
      }
      # str prints attributes, including those attached to a leaf.
      if (depth <= levels) {
        for (item in attributes(value)) prepare(item, depth + 1L)
      }
    }
    prepare(x, 0L)
    utils::str(x, max.level = levels, list.len = limit, vec.len = 12L)
  }

  cell_text <- function(column, show_nan = TRUE) {
    if (integer64_column(column)) {
      need_bit64()
      return(bit64::as.character.integer64(column))
    }
    # POSIXt otherwise omits the time on midnight-only pages. hms chooses
    # padding and fractional digits across a vector. Both must be stable when
    # a value is listed, selected and displayed on different page boundaries.
    text <- if (is.object(column) && standard_labelled(column)) {
      # vctrs alone cannot convert a saved haven vector. Keep the same
      # short, option-sensitive text when neither or both packages load.
      column <- unclass(column)
      as.character(column)
    } else if (inherits(column, "POSIXt")) {
      # POSIXct can keep the seasonal abbreviations from a POSIXlt source.
      # Only the first tzone element is a zone argument for format.POSIXct.
      zone <- attr(column, "tzone", exact = TRUE)
      if (identical(temporal_kind(column), "POSIXct") && length(zone) == 3L) {
        format(column, "%Y-%m-%d %H:%M:%S", tz = .subset2(zone, 1L), usetz = FALSE)
      } else format(column, "%Y-%m-%d %H:%M:%S", usetz = FALSE)
    } else if (inherits(column, "hms")) {
      hms_text(column)
    } else if (is.double(column) && !is.object(column)) {
      decimal_text(column)
    } else as.character(column)
    missing <- is.na(column)
    if (show_nan && is.double(column)) missing <- missing & !is.nan(column)
    text[missing] <- NA_character_
    text
  }

  standard_labelled <- function(column) {
    !isS4(column) && typeof(column) %in% c("double", "integer", "character") &&
      identical(attr(column, "class", exact = TRUE), c("haven_labelled", "vctrs_vctr", typeof(column)))
  }

  column_rows <- function(column, rows) {
    if (integer64_column(column)) need_bit64()
    if (nested_column(column)) {
      text <- nested_rows(column, rows)
      # Character scalars in list cells are quoted, so these markers cannot
      # collide with literal strings. Keep them distinct on screen only.
      text[text %in% c("NULL", "NaN")] <- NA_character_
      return(text)
    }
    if (is.null(rows)) return(column)
    selected <- column[rows]
    # An RDS can carry haven labels without the vctrs subset method loaded.
    # Losing the class changes displayed decimals and hence value-list filters.
    if (is.object(column) && !is.object(selected) && typeof(selected) == typeof(column) && standard_labelled(column)) {
      metadata <- attributes(column)
      metadata$names <- names(selected)
      attributes(selected) <- metadata
    }
    selected
  }

  # Indexed matrices can silently reorder an arbitrary row subscript by
  # time. Request their positions in index order through the class getter,
  # then restore the requested order on just the returned column. Never
  # bypass a custom matrix's own getter or expose its underlying storage.
  indexed_matrix <- function(x) {
    cls <- attr(x, "class", exact = TRUE)
    !isS4(x) && (identical(cls, "zoo") || identical(cls, c("xts", "zoo")) ||
                 identical(cls, c("mts", "ts", "matrix", "array")) ||
                 identical(cls, c("mts", "ts", "matrix")) || identical(cls, "ts"))
  }
  matrix_column <- function(x, j, rows) {
    if (!is.object(x) || !indexed_matrix(x)) return(if (is.null(rows)) x[, j] else x[rows, j])
    # An omitted subscript may address a non-existent row for empty
    # time series. Explicit zero-length positions preserve the shape.
    if (is.null(rows)) rows <- seq_len(table_nrow(x))
    index <- if (is.unsorted(rows)) order(rows, method = "radix")
    values <- x[if (is.null(index)) rows else rows[index], j, drop = FALSE]
    size <- length(rows)
    if (length(values) != size || typeof(values) != typeof(x)) stop("Invalid indexed matrix column")
    .subset(values, if (is.null(index)) seq_len(size) else order(index, method = "radix"))
  }
  table_column <- function(x, j, rows = NULL) {
    if (is_matrix(x)) return(column_rows(matrix_column(x, j, rows), NULL))
    column_rows(x[[j]], rows)
  }

  # Metadata is optional display text. Don't dispatch conversion methods on
  # custom attributes, serialize named vectors as objects, or scan a whole
  # value-label dictionary when looking for the singular variable label.
  header_text <- function(value, width) {
    if (typeof(value) != "character" || is.object(value) || length(value) != 1L ||
        !is.null(dim(value))) return(NULL)
    value <- .subset2(value, 1L)
    if (is.na(value) || Encoding(value) == "bytes" || !validEnc(value)) return(NULL)
    value <- substr(value, 1L, width * 4L)
    value <- trimws(gsub("[[:cntrl:][:space:]\\p{Z}]+", " ", value, perl = TRUE))
    if (nzchar(value)) shorten(value, width)
  }

  table_labels <- function(x, width) {
    labels <- attr(x, "variable.labels", exact = TRUE)
    # A stale dictionary may refer to a column that was inserted or removed.
    # Validate against the entire source, even when a page is narrower.
    if (is.object(labels) || !typeof(labels) %in% c("character", "list") ||
        !is.null(dim(labels)) || length(labels) != width) return(NULL)
    labels
  }

  column_header <- function(name, column, labels, j) {
    if (inherits(column, "integer64")) integer64_column(column)
    types <- class(column)
    # The class vector itself can have methods for [ and !=. A schema
    # request must not invoke them, even on a column outside the viewport.
    if (is.object(types)) types <- unclass(types)
    if (inherits(column, "AsIs")) types <- types[types != "AsIs"]
    type <- header_text(types[1L], 100L)
    if (is.null(type)) {
      shape <- object_shape(column)
      if (length(shape)) type <- shape_kind(shape)
    }
    header <- list(name = name, type = if (is.null(type)) typeof(column) else type)
    # A class such as ts or haven_labelled can hold text or numbers. Its
    # name alone cannot tell whether an old comparison is still meaningful.
    if (is.object(column)) header$storage <- typeof(column)
    if (inherits(column, "POSIXt")) {
      # The displayed wall time, comparisons and picker all use cell_text().
      # POSIXlt can carry two additional seasonal abbreviations in tzone.
      # Avoid Sys.timezone() here: it may launch a system probe per column.
      zone <- attr(column, "tzone", exact = TRUE)
      if (is.null(zone) || (is.character(zone) && !is.object(zone) && !isS4(zone))) {
        zone <- if (length(zone)) .subset2(zone, 1L) else ""
        if (identical(zone, "")) zone <- Sys.getenv("TZ")
        header$timeZone <- header_text(zone, 100L)
      }
    }
    header$label <- header_text(attr(column, "label", exact = TRUE), 256L)
    if (is.null(header$label) && !is.null(labels)) {
      header$label <- header_text(.subset2(labels, j), 256L)
    }
    for (key in c("format.sas", "format.spss", "format.stata")) {
      format <- header_text(attr(column, key, exact = TRUE), 128L)
      if (!is.null(format)) {
        header$format <- format
        break
      }
    }
    header
  }

  page_row_names <- function(x, rows) {
    if (!length(rows)) return(NULL)
    if (is_matrix(x)) {
      labels <- nested_axis_labels(x, 1L)
      if (typeof(labels) != "character" || is.object(labels)) return(NULL)
    } else {
      # A negative count denotes automatic row names. The positive compact
      # form c(NA, n) represents explicitly supplied 1:n, even after sorting.
      if (.row_names_info(x, 1L) <= 0L) return(NULL)
      labels <- .row_names_info(x, 0L)
      # Row metadata in nested frames must not dispatch a length, subset
      # or conversion method when opening the source cell.
      if (is.object(labels) || !typeof(labels) %in% c("integer", "character")) return(NULL)
      if (is.integer(labels) && length(labels) == 2L && is.na(labels[1L])) return(as.character(rows))
    }
    text <- as.character(.subset(labels, rows))
    # Keep the source position in sourceRows only. A synthesized number
    # here would be indistinguishable from a real label in Find and TSV.
    # The string-vector protocol uses an empty slot for either absent name.
    text[is.na(text)] <- ""
    unname(text)
  }

  nested_column <- function(x) {
    !is.null(attr(x, "dim", exact = TRUE)) ||
      (typeof(x) %in% c("list", "expression") && !inherits(x, "POSIXlt"))
  }

  nested_axis_labels <- function(x, axis = 2L) {
    axes <- attr(x, "dimnames", exact = TRUE)
    if (typeof(axes) == "list" && !is.object(axes) && length(axes) == 2L) .subset2(axes, axis)
  }

  # Inspect only bounded positional slices. Never print, str(), enumerate
  # bindings or dispatch user subscripting methods on an object inside a cell.
  # A frame/matrix column contributes one row, a list column one element.
  nested_text <- function(x, row = NULL, detail = FALSE, depth = 0L) {
    if (!is.null(row) && !isS4(x) && !is.data.frame(x) && is.null(attr(x, "dim", exact = TRUE)) &&
        typeof(x) %in% c("list", "expression") && !inherits(x, "POSIXlt")) {
      x <- .subset2(x, row)
      row <- NULL
    }
    if (is.null(x)) return("NULL")
    type <- .subset2(class(x), 1L)
    if (is.object(x)) type <- header_text(type, 60L)
    if (is.null(type)) type <- typeof(x)
    if (isS4(x) || !(is.atomic(x) || typeof(x) %in% c("list", "expression"))) {
      return(paste0("<", type, ">"))
    }
    int64 <- integer64_column(x)
    if (int64) {
      if (!isNamespaceLoaded("bit64")) return("<integer64>")
      type <- "integer64"
    }
    shape <- object_shape(x)
    frame <- is.data.frame(x)
    limit <- if (detail) 5L else 3L
    indent <- if (detail) paste0("\n", strrep("  ", depth + 1L)) else " "
    field <- NULL
    if (frame || !is.null(shape)) {
      if (frame) shape <- c(.row_names_info(x, 2L), object_length(x))
      if (type == "AsIs") type <- if (frame) "data.frame" else shape_kind(shape)
      shown <- shape
      if (!is.null(row)) shown[1L] <- 1L
      title <- paste0(type, " [", paste(shown, collapse = " × "), "]")
      if (is.null(row)) {
        if (!detail || depth >= 2L || !shape[1L]) return(title)
        n <- shape[1L]
        limit <- 3L
        field <- function(i) paste0("[", i, "] ", nested_text(x, i, detail, depth + 1L))
      } else {
        n <- prod(shape[-1L])
        labels <- if (frame) attr(x, "names", exact = TRUE) else if (length(shape) == 2L) {
          nested_axis_labels(x)
        }
        child <- if (frame) {
          function(i) nested_text(.subset2(x, i), row, detail, depth + 1L)
        } else {
          function(i) nested_text(.subset2(x, row + (i - 1L) * shape[1L]), NULL, detail, depth + 1L)
        }
      }
    } else if (typeof(x) %in% c("list", "expression") && !inherits(x, "POSIXlt")) {
      n <- object_length(x)
      title <- paste0(type, " [", n, "]")
      labels <- attr(x, "names", exact = TRUE)
      child <- function(i) nested_text(.subset2(x, i), NULL, detail, depth + 1L)
    } else {
      n <- if (!is.null(row)) 1L else if (inherits(x, "POSIXlt")) object_length(.subset2(x, 1L)) else object_length(x)
      indices <- if (is.null(row)) seq_len(min(n, limit)) else row
      if (int64) {
        text <- integer64_preview(x, indices)
      } else if (inherits(x, "POSIXlt")) {
        # POSIXlt stores vectors of time components, not a list of rows.
        parts <- lapply(1:6, function(i) .subset(.subset2(x, i), indices))
        text <- sprintf("%04d-%02d-%02d %02d:%02d:%02d", parts[[6L]] + 1900L, parts[[5L]] + 1L,
                        parts[[4L]], parts[[3L]], parts[[2L]], floor(parts[[1L]]))
        text[is.na(parts[[1L]])] <- NA_character_
      } else if (inherits(x, c("Date", "POSIXct", "difftime", "hms"))) {
        text <- temporal_text(x, indices)
        if (is.null(text)) return(paste0("<", type, ">"))
      } else {
        value <- .subset(x, indices)
        if (inherits(x, "factor")) value <- .subset(attr(x, "levels", exact = TRUE), value)
        text <- shorten(cell_text(value), if (detail) 80L else 40L)
        if (is.character(value)) text <- encodeString(text, quote = '"', na.encode = FALSE)
      }
      if (!detail && n == 1L) return(text)
      title <- paste0(type, " [", n, "]")
      if (n > limit) text <- c(text, "\u2026")
      return(paste0(title, if (depth) " " else indent, paste(text, collapse = ", ")))
    }
    if (!n) return(title)
    if (depth >= (if (detail) 3L else 1L)) return(paste0(title, " \u2026"))
    if (is.null(field)) {
      field <- function(i) {
        label <- if (is.character(labels) && !is.object(labels) && length(labels) >= i) {
          header_text(.subset2(labels, i), 60L)
        }
        if (is.null(label)) label <- paste0("[[", i, "]]")
        paste0(label, " = ", child(i))
      }
    }
    fields <- vapply(seq_len(min(n, limit)), field, character(1L))
    if (n > limit) fields <- c(fields, "\u2026")
    paste0(title, indent, paste(fields, collapse = if (detail) indent else ", "))
  }

  nested_rows <- function(column, rows) {
    if (is.null(rows)) {
      shape <- object_shape(column)
      count <- if (is.data.frame(column)) .row_names_info(column, 2L) else if (length(shape)) {
        shape[1L]
      } else object_length(column)
      rows <- seq_len(count)
    }
    vapply(rows, function(row) {
      tryCatch(shorten(nested_text(column, row), 200L), error = function(e) "<unavailable>")
    }, character(1L), USE.NAMES = FALSE)
  }

  # Keep a bounded set of references to ordinary named data frames.
  # R preserves their original values on copy-on-modify. Never substitute
  # an old value for a missing, active or newly created binding.
  drill_roots <- list()
  drill_kind <- function(x) {
    if (isS4(x)) return(NULL)
    cls <- attr(x, "class", exact = TRUE)
    dims <- attr(x, "dim", exact = TRUE)
    if (typeof(x) == "list" && is.null(dims)) {
      if (identical(cls, "data.frame") || identical(cls, c("tbl_df", "tbl", "data.frame"))) return("data.frame")
      if (is.null(cls) || identical(cls, "AsIs")) return("list")
    }
    if (is.null(cls) && is.atomic(x) && !is.object(dims) && is.integer(dims) &&
        length(dims) == 2L && all(is.finite(dims)) && all(dims >= 0L)) return("matrix")
    NULL
  }

  drill_source <- function(name) {
    if (!nzchar(name) || name %in% system_names || !exists(name, envir = .GlobalEnv, inherits = FALSE)) return(NULL)
    binding <- read_binding(.GlobalEnv, name)
    if (is.null(binding$binding) && identical(drill_kind(binding$value), "data.frame")) binding$value
  }

  drill_same <- function(x, y) {
    identical(x, y, num.eq = FALSE, single.NA = FALSE, attrib.as.set = FALSE)
  }

  drill_register <- function(request, x, window, verified) {
    if (!is.null(request[["previewID"]]) || !identical(drill_kind(x), "data.frame")) return(NULL)
    name <- request[["name"]]
    key <- which(vapply(drill_roots, function(root) identical(root$name, name), logical(1L)))
    if (!length(key) && !length(verified)) return(NULL)
    if (!drill_same(x, drill_source(name))) return(NULL)
    # Keep earlier windows of this snapshot, but revoke a column if a
    # subsequent explicit read no longer agrees with its raw storage.
    if (length(key)) {
      root <- drill_roots[[key]]
      if (drill_same(x, root$source)) {
        root$columns <- c(setdiff(root$columns, window), verified)
        drill_roots[[key]] <<- root
        return(root$token)
      }
      drill_roots <<- drill_roots[-key]
    }
    if (!length(verified)) return(NULL)
    token <- basename(tempfile("nested-"))
    root <- list(name = name, token = token, source = x, columns = verified)
    drill_roots <<- c(list(root), drill_roots[seq_len(min(7L, length(drill_roots)))])
    token
  }

  # Treat structure and data separately. No names are parsed as code,
  # and parent columns and child cells never use S3 extraction methods.
  drill_shape <- function(x, kind) {
    if (kind == "matrix") return(attr(x, "dim", exact = TRUE))
    c(.row_names_info(x, 2L), object_length(x))
  }

  drill_child <- function(parent, step) {
    if (!is.list(step) || is.null(names(step)) || anyDuplicated(names(step))) stop("Invalid nested path")
    kind <- drill_kind(parent)
    if (identical(kind, "list") && identical(names(step), "index")) {
      index <- index_field(step[["index"]])
      if (index > 0L && index <= object_length(parent)) return(.subset2(parent, index))
    }
    if (identical(kind, "data.frame") && length(step) == 2L && all(c("row", "column") %in% names(step))) {
      row <- index_field(step[["row"]])
      column <- index_field(step[["column"]])
      if (row > 0L && row <= .row_names_info(parent, 2L) && column > 0L && column <= object_length(parent)) {
        field <- .subset2(parent, column)
        if (identical(drill_kind(field), "list") && row <= object_length(field)) return(.subset2(field, row))
      }
    }
    stop("Invalid nested path")
  }

  drill_title <- function(labels, index) {
    if (typeof(labels) != "character" || is.object(labels) || index > length(labels)) return("")
    label <- header_text(.subset2(labels, index), 128L)
    if (is.null(label)) "" else label
  }

  drill_preview <- function(x, kind) {
    if (is.null(x)) return("NULL")
    if (integer64_column(x)) {
      if (!isNamespaceLoaded("bit64")) return("<integer64>")
      n <- object_length(x)
      if (n != 1L) return(paste0("integer64 [", n, "]"))
      value <- integer64_preview(x, 1L)
      return(if (is.na(value)) "NA" else value)
    }
    if (standard_labelled(x) && is.null(attr(x, "dim", exact = TRUE))) {
      n <- object_length(x)
      if (n != 1L) return(paste0("haven_labelled [", n, "]"))
      # A numeric code is displayed like the main table, not its value label.
      if (typeof(x) != "character") {
        value <- as.character(.subset(x, 1L))
        return(if (is.na(value)) "NA" else value)
      }
      x <- .subset(x, 1L)
    }
    temporal <- temporal_kind(x)
    if (!is.null(temporal)) {
      n <- object_length(x)
      if (n != 1L) return(paste0(temporal, " [", n, "]"))
      value <- temporal_text(x, 1L)
      return(if (is.na(value)) "NA" else value)
    }
    if (identical(kind, "list")) return(paste0("list [", object_length(x), "]"))
    if (!is.null(kind)) return(paste0(kind, " [", paste(drill_shape(x, kind), collapse = " × "), "]"))
    if (!is.object(x) && is.atomic(x) && is.null(attr(x, "dim", exact = TRUE))) {
      if (length(x) == 1L) {
        if (is.na(x)) return(if (is.nan(x)) "NaN" else "NA")
        if (!is.character(x)) return(decimal_text(.subset(x, 1L)))
        if (Encoding(x) != "bytes" && validEnc(x)) return(encodeString(shorten(.subset(x, 1L), 180L), quote = '"'))
      }
      return(paste0(typeof(x), " [", length(x), "]"))
    }
    paste0("<", typeof(x), ">")
  }

  drill_positions <- function(offset, count, limit) {
    if (offset > count) stop("Nested page outside the data")
    offset + seq_len(min(count - offset, limit))
  }

  drill_budget <- function(text, remaining) {
    if (!length(text)) return(remaining)
    if (any(Encoding(text) == "bytes") || !all(validEnc(text))) stop("Invalid or oversized nested page")
    # A Latin-1 string can double in size when serialized to UTF-8.
    remaining <- remaining - sum(nchar(enc2utf8(text), type = "bytes"), na.rm = TRUE)
    if (remaining < 0L) stop("Invalid or oversized nested page")
    remaining
  }

  drill_table <- function(x, kind, request) {
    shape <- drill_shape(x, kind)
    offset <- index_field(request$offset)
    col_offset <- index_field(request$columnOffset)
    rows <- drill_positions(offset, shape[[1L]], index_field(request$limit, 50L, 100L))
    cols <- drill_positions(col_offset, shape[[2L]], index_field(request$columnLimit, 8L, 16L))
    labels <- if (kind == "matrix") {
      nested_axis_labels(x)
    } else attr(x, "names", exact = TRUE)
    variables <- if (kind == "data.frame") table_labels(x, shape[[2L]])
    columns <- vector("list", length(cols))
    values <- matrix(NA_character_, length(rows), length(cols))
    details <- list()
    row_names <- page_row_names(x, rows)
    budget <- drill_budget(row_names, 1024L * 1024L)
    for (i in seq_along(cols)) {
      j <- cols[[i]]
      column <- if (kind == "matrix") .subset(x, (j - 1) * shape[[1L]] + rows) else .subset2(x, j)
      nested <- identical(drill_kind(column), "list")
      cls <- attr(column, "class", exact = TRUE)
      category <- identical(cls, "factor") || identical(cls, c("ordered", "factor"))
      int64 <- integer64_column(column)
      temporal <- temporal_kind(column)
      labelled <- standard_labelled(column)
      if (!nested && (isS4(column) || !is.atomic(column) || !is.null(attr(column, "dim", exact = TRUE)))) {
        stop("Unsupported nested column")
      }
      type <- if (int64) "integer64" else if (category || labelled) {
        .subset2(cls, 1L)
      } else if (!is.null(temporal)) {
        temporal
      } else if (nested || is.null(cls) || identical(cls, "AsIs")) {
        typeof(column)
      } else stop("Unsupported nested column")
      # Only inspect the positional column already validated above. A
      # matrix's own attributes do not describe its individual columns.
      header <- column_header(drill_title(labels, j), column, variables, j)
      header$type <- type
      header$nested <- nested
      columns[[i]] <- header
      if (nested) {
        text <- character(length(rows))
        for (k in seq_along(rows)) {
          item <- .subset2(column, rows[[k]])
          child <- drill_kind(item)
          text[[k]] <- drill_preview(item, child)
          if (!is.null(child)) {
            details[[length(details) + 1L]] <- list(row = k, column = i, drillKind = child)
          }
        }
      } else if (int64) {
        if (!isNamespaceLoaded("bit64")) stop("Load the bit64 package to inspect integer64 columns")
        text <- integer64_preview(column, rows)
      } else if (labelled) {
        # Saved vectors can outlive the vctrs and haven namespaces. Subset
        # by storage so an installed method cannot change which row we read.
        text <- as.character(.subset(column, rows))
      } else if (!is.null(temporal)) {
        text <- temporal_text(column, rows)
      } else if (category) {
        # Map factor codes directly, without dispatching as.character().
        levels <- attr(column, "levels", exact = TRUE)
        if (!is.character(levels) || is.object(levels) || typeof(column) != "integer") {
          stop("Unsupported nested factor")
        }
        ids <- .subset(column, rows)
        if (any(ids < 1L | ids > length(levels), na.rm = TRUE)) stop("Invalid nested factor")
        text <- .subset(levels, ids)
      } else {
        if (kind != "matrix") column <- .subset(column, rows)
        text <- cell_text(column)
      }
      budget <- drill_budget(text, budget)
      values[, i] <- text
    }
    result <- list(name = kind, offset = offset, total = shape[[1L]], columnOffset = col_offset,
                   totalColumns = shape[[2L]], columns = columns, rows = values, sourceRows = I(rows))
    if (length(row_names)) result$rowNames <- as.list(row_names)
    if (length(details)) result$cellDetails <- details
    result
  }

  table_drill <- function(request, name) {
    token <- text_field(request[["drillToken"]], required = TRUE)
    path <- request[["drillPath"]]
    if (!is.list(path) || !is.null(names(path)) || length(path) < 1L || length(path) > 8L ||
        !all(names(request) %in% c("op", "id", "name", "drillToken", "drillPath", "stableOnly", "mergeConsole",
                                  "limit", "offset", "columnOffset", "columnLimit"))) stop("Invalid nested request")
    key <- which(vapply(drill_roots, function(root) identical(root$token, token) &&
      identical(root$name, name), logical(1L)))
    if (length(key) != 1L) stop("Nested table expired")
    value <- drill_source(name)
    if (!drill_same(value, drill_roots[[key]]$source)) {
      drill_roots <<- drill_roots[-key]
      stop("Nested table expired")
    }
    if (!is.list(path[[1L]]) || !index_field(path[[1L]][["column"]]) %in% drill_roots[[key]]$columns)
      stop("Nested source column was not verified against the displayed table")
    for (step in path) value <- drill_child(value, step)
    kind <- drill_kind(value)
    if (is.null(kind)) stop("Unsupported nested value")
    result <- list(token = token, path = path, kind = kind)
    if (kind == "list") {
      result$total <- object_length(value)
      result$offset <- index_field(request$offset)
      positions <- drill_positions(result$offset, result$total, index_field(request$limit, 50L, 100L))
      labels <- attr(value, "names", exact = TRUE)
      result$items <- lapply(positions, function(i) {
        item <- .subset2(value, i)
        child <- drill_kind(item)
        entry <- list(index = i, name = drill_title(labels, i), preview = drill_preview(item, child))
        entry$kind <- child
        entry
      })
    } else result$table <- drill_table(value, kind, request)
    result
  }

  page_details <- function(nested, count, remaining, drillable = FALSE) {
    columns <- which(!vapply(nested, is.null, logical(1L)))
    if (!length(columns) || !count) return(NULL)
    budget <- min(512L * 1024L, remaining)
    entries <- vector("list", count * length(columns))
    used <- 0L
    for (row in seq_len(count)) {
      for (column in columns) {
        source <- nested[[column]]
        text <- tryCatch(shorten(nested_text(source$data, source$rows[row], TRUE), 1024L),
                         error = function(e) NULL)
        child <- if (source$canDrill) {
          tryCatch({
            item <- .subset2(source$data, source$rows[row])
            kind <- drill_kind(item)
            if (is.null(kind) && is.data.frame(item)) "unverified"
            else if (!is.null(kind) && (!drillable || !source$verified)) "unverified"
            else kind
          }, error = function(e) NULL)
        }
        if (is.null(text) || !grepl("\n", text, fixed = TRUE)) {
          if (is.null(child)) next
          text <- ""
        }
        # Reserve framing and worst-case escaping of printable preview text.
        framing <- if (is.null(child)) 64L else 96L
        budget <- budget - framing - 2L * nchar(text, type = "bytes")
        if (budget < 0L) break
        used <- used + 1L
        entry <- list(row = row, column = column, text = text)
        entry$drillKind <- child
        entries[[used]] <- entry
      }
      if (budget < 0L) break
    }
    if (used) entries[seq_len(used)]
  }

  flag <- function(value) {
    if (is.null(value)) return(FALSE)
    if (!isTRUE(value) && !isFALSE(value)) stop("Expected a boolean")
    value
  }

  filter_value_too_long <- function(value) {
    bytes <- nchar(value, type = "bytes")
    if (bytes <= 512L) return(FALSE)
    if (bytes > 1536L) return(TRUE)
    points <- utf8ToInt(value)
    length(points) + sum(points > 65535L) > 512L
  }

  filter_issue <- function(value) {
    if (filter_value_too_long(value)) return("Filter value exceeds 512 UTF-16 code units")
    points <- utf8ToInt(value)
    if (any(points < 32L | (points >= 127L & points < 160L))) {
      return("Control characters are not allowed in a filter")
    }
    NULL
  }

  filter_text <- function(value, required = FALSE) {
    text <- text_field(value, required)
    issue <- filter_issue(text)
    if (!is.null(issue)) stop(issue)
    text
  }

  table_rules <- function(request, width) {
    entries <- function(items, maximum) {
      if (is.null(items)) return(list())
      if (!is.list(items) || !is.null(names(items)) || length(items) > maximum ||
          !all(vapply(items, function(item) is.list(item) && !is.null(names(item)), logical(1L)))) {
        stop("Expected an array of at most ", maximum, " table rules")
      }
      items
    }
    column <- function(item) {
      i <- index_field(item[["column"]], maximum = width)
      if (i == 0L) stop("Expected a one-based column number")
      i
    }
    primary <- index_field(request$sortColumn, maximum = width)
    keys <- entries(request$sortKeys, 3L)
    if (length(keys) && !primary) stop("Secondary sort requires a primary column")
    if (primary) keys <- c(list(list(column = primary, descending = request$descending)), keys)
    columns <- vapply(keys, column, integer(1L))
    if (anyDuplicated(columns)) stop("Duplicate sort column")
    descending <- vapply(keys, function(item) flag(item[["descending"]]), logical(1L))
    filters <- lapply(entries(request$filters, 8L), function(item) {
      op <- text_field(item[["op"]], required = TRUE)
      if (!op %in% c("contains", "not_contains", "starts", "ends", "in", "not_in",
                     "eq", "ne", "gt", "ge", "lt", "le", "between", "missing", "present")) {
        stop("Unknown column filter")
      }
      value <- filter_text(item[["value"]], required = op == "between")
      if (op == "between") value <- c(value, filter_text(item[["upper"]], required = TRUE))
      if (op %in% c("in", "not_in")) {
        choices <- item[["values"]]
        if (!is.list(choices) || !is.null(names(choices)) || !length(choices) || length(choices) > 100L) {
          stop("Expected 1 to 100 filter values")
        }
        value <- vapply(choices, function(choice) {
          if (is.null(choice)) stop("Expected a string")
          filter_text(choice)
        }, character(1L))
      }
      list(column = column(item), op = op, value = value, group = group_id(item),
           or = optional_flag(item[["or"]]), groupOr = optional_flag(item[["groupOr"]]))
    })
    validate_filter_groups(filters)
    list(columns = columns, descending = descending, filters = filters,
         query = tolower(text_field(request$query)))
  }

  optional_flag <- function(value) {
    if (is.null(value)) return(FALSE)
    flag(value)
  }

  group_id <- function(item) {
    value <- item[["group"]]
    if (is.null(value)) return(0L)
    if (!is.numeric(value) || length(value) != 1L || !is.finite(value) ||
        value < 0 || value > 8 || value != floor(value)) {
      stop("Invalid filter group")
    }
    as.integer(value)
  }

  # A group is one contiguous parenthesized run. Interior connectors are all
  # AND or all OR. The first term cannot open with OR.
  validate_filter_groups <- function(filters) {
    n <- length(filters)
    if (!n) return(invisible())
    seen <- integer()
    i <- 1L
    first_term <- TRUE
    while (i <= n) {
      g <- filters[[i]]$group
      if (g == 0L) {
        if (isTRUE(filters[[i]]$groupOr) || (first_term && isTRUE(filters[[i]]$or))) {
          stop("Invalid filter group")
        }
        first_term <- FALSE
        i <- i + 1L
        next
      }
      if (g %in% seen) stop("Invalid filter group")
      j <- i
      while (j < n && filters[[j + 1L]]$group == g) j <- j + 1L
      if (isTRUE(filters[[i]]$or) || (first_term && isTRUE(filters[[i]]$groupOr))) {
        stop("Invalid filter group")
      }
      exterior <- isTRUE(filters[[i]]$groupOr)
      if (j > i) {
        flags <- vapply(filters[(i + 1L):j], function(f) isTRUE(f$or), logical(1L))
        if (any(flags) && !all(flags)) stop("Invalid filter group")
      }
      for (k in i:j) {
        if (isTRUE(filters[[k]]$groupOr) != exterior) stop("Invalid filter group")
      }
      seen <- c(seen, g)
      first_term <- FALSE
      i <- j + 1L
    }
  }

  # ors[1] is ignored. A later TRUE starts an OR clause; FALSE ANDs into the
  # current clause. A OR B AND C is A OR (B AND C).
  and_or_masks <- function(masks, or_flags) {
    clause <- masks[[1L]]
    acc <- NULL
    n <- length(masks)
    if (n > 1L) {
      for (i in 2L:n) {
        if (isTRUE(or_flags[[i]])) {
          acc <- if (is.null(acc)) clause else acc | clause
          clause <- masks[[i]]
        } else {
          clause <- clause & masks[[i]]
        }
      }
    }
    if (is.null(acc)) clause else acc | clause
  }

  combine_filter_masks <- function(filters, masks) {
    terms <- list()
    term_or <- logical()
    n <- length(filters)
    i <- 1L
    while (i <= n) {
      g <- filters[[i]]$group
      j <- i
      if (g > 0L) {
        while (j < n && filters[[j + 1L]]$group == g) j <- j + 1L
      }
      span <- i:j
      interior <- rep(FALSE, length(span))
      if (length(span) > 1L) {
        interior[-1L] <- vapply(filters[span[-1L]], function(f) isTRUE(f$or), logical(1L))
      }
      terms[[length(terms) + 1L]] <- and_or_masks(masks[span], interior)
      term_or[[length(term_or) + 1L]] <- if (g > 0L) isTRUE(filters[[i]]$groupOr) else isTRUE(filters[[i]]$or)
      i <- j + 1L
    }
    keep <- and_or_masks(terms, term_or)
    keep[is.na(keep)] <- FALSE
    keep
  }

  flat_and <- function(filters) {
    !any(vapply(filters, function(f) f$group > 0L || isTRUE(f$or) || isTRUE(f$groupOr), logical(1L)))
  }

  # Share numeric validation between the actual predicate and Copy R code.
  # Keep the original literals for the copy: deparsing a double can round
  # two distinct endpoints to the same expression.
  numeric_filter_bounds <- function(filter) {
    text <- trimws(filter$value, whitespace = " ")
    decimal <- "^[+-]?(?:[0-9]+(?:\\.[0-9]*)?|\\.[0-9]+)(?:[eE][+-]?[0-9]+)?$"
    if (!all(grepl(decimal, text, perl = TRUE))) stop("Expected a finite decimal number in column ", filter$column)
    values <- as.numeric(text)
    if (!all(is.finite(values))) stop("Expected a finite decimal number in column ", filter$column)
    if (filter$op == "between" && values[1L] > values[2L]) stop("Reversed numeric interval in column ", filter$column)
    list(text = text, values = values)
  }

  integer64_filter_bounds <- function(filter) {
    invalid <- function() stop("Expected an integer from -9223372036854775807 to 9223372036854775807 in column ", filter$column)
    text <- trimws(filter$value, whitespace = " ")
    if (!all(grepl("^[+-]?[0-9]+$", text))) invalid()
    digits <- sub("^[+-]?0*", "", text)
    digits[!nzchar(digits)] <- "0"
    if (any(nchar(digits) > 19L)) invalid()
    text <- ifelse(startsWith(text, "-") & digits != "0", paste0("-", digits), digits)
    # Conversion can saturate at the endpoints. -2^63 is reserved for NA.
    need_bit64()
    values <- bit64::as.integer64(text)
    if (anyNA(values) || any(bit64::as.character.integer64(values) != text)) invalid()
    if (filter$op == "between" && values[1L] > values[2L]) stop("Reversed numeric interval in column ", filter$column)
    list(text = text, values = values)
  }

  duration_filter_bounds <- function(filter) {
    target <- filter$value
    # Durations may be negative or have more than two hour digits.
    # Comparing the formatted strings would put 100:00 before 24:00.
    if (!all(grepl("^[+-]?[0-9]{2,}:[0-5][0-9]:[0-5][0-9]([.][0-9]{1,9})?$", target))) {
      stop("Expected a time in HH:MM:SS format")
    }
    # Never add fractional digits to a large hour count. Adjacent typed
    # nanoseconds can represent the same double after that addition.
    clock <- sub("[.].*$", "", target)
    fraction <- substring(target, nchar(clock) + 2L)
    nanos <- as.integer(substr(paste0(fraction, "000000000"), 1L, 9L))
    parts <- strsplit(sub("^[+-]", "", clock), ":", fixed = TRUE)
    whole <- vapply(parts, function(x) sum(as.numeric(x) * c(3600, 60, 1)), numeric(1L))
    if (!all(is.finite(whole))) stop("Expected a finite time")
    negative <- startsWith(clock, "-")
    whole[negative] <- -whole[negative]
    nanos[negative] <- -nanos[negative]
    if (filter$op == "between" && (whole[1L] > whole[2L] || (whole[1L] == whole[2L] && nanos[1L] > nanos[2L]))) {
      stop("Reversed duration interval in column ", filter$column)
    }
    list(whole = whole, nanos = nanos)
  }

  # Compare by sign. Only values in the same whole second need the signed
  # nine fractional digits printed by hms_text(). No tolerance is used.
  compare_hms <- function(seconds, whole, nanos) {
    delta <- base::trunc(seconds) - whole
    same <- base::which(delta == 0)
    delta[same] <- base::round((seconds[same] - whole) * 1e9) - nanos
    delta
  }

  # R filters compare displayed wall times. UTC here validates the calendar
  # text without resolving an ambiguous local second to a single instant.
  validate_calendar_bounds <- function(target, op, date) {
    pattern <- if (date) "%Y-%m-%d" else "%Y-%m-%d %H:%M:%S"
    parsed <- strptime(target, pattern, tz = "UTC")
    if (anyNA(parsed) || any(format(parsed, pattern) != target)) stop("Invalid date or time")
    if (op == "between" && parsed[1L] > parsed[2L]) stop("Reversed date or time interval")
  }

  filter_matches <- function(column, filter) {
    # A factor created with addNA() can point at an NA level with a
    # non-missing integer code. Use its displayed level for all predicates.
    if (is.factor(column) || is_matrix(column) || (is.list(column) && !inherits(column, "POSIXlt"))) {
      column <- cell_text(column)
    }
    present <- !is.na(column)
    op <- filter$op
    if (op == "missing") return(!present)
    if (op == "present") return(present)
    target <- filter$value
    if (op %in% c("in", "not_in")) {
      selected <- cell_text(column) %in% target
      return(present & if (op == "in") selected else !selected)
    }
    if (op %in% c("contains", "not_contains", "starts", "ends")) {
      if (!nzchar(target)) return(present & op != "not_contains")
      text <- tolower(cell_text(column))
      target <- tolower(target)
      return(present & switch(op, starts = startsWith(text, target), ends = endsWith(text, target),
        contains = grepl(target, text, fixed = TRUE),
        not_contains = !grepl(target, text, fixed = TRUE)))
    }
    if (is.object(column) && standard_labelled(column)) column <- unclass(column)
    if (inherits(column, "hms")) {
      bounds <- duration_filter_bounds(filter)
      seconds <- round(as.numeric(column, units = "secs"), 9L)
      column <- compare_hms(seconds, bounds$whole[1L], bounds$nanos[1L])
      if (op == "between") {
        upper <- compare_hms(seconds, bounds$whole[2L], bounds$nanos[2L])
        return(present & column >= 0 & upper <= 0)
      }
      target <- 0
    } else if (inherits(column, "Date") || inherits(column, "POSIXt")) {
      validate_calendar_bounds(target, op, inherits(column, "Date"))
      column <- cell_text(column)
    } else if (integer64_column(column)) {
      target <- integer64_filter_bounds(filter)$values
    } else if (is.numeric(column)) {
      target <- numeric_filter_bounds(filter)$values
    } else {
      column <- enc2utf8(cell_text(column))
      target <- enc2utf8(target)
      if (op != "eq" && op != "ne") {
        # Use the same byte order as radix sorting regardless of LC_COLLATE.
        levels <- sort(unique(c(column, target)), method = "radix")
        column <- match(column, levels)
        target <- match(target, levels)
      }
    }
    present & switch(op, between = column >= target[1L] & column <= target[2L],
                     eq = column == target, ne = column != target,
                     gt = column > target, ge = column >= target,
                     lt = column < target, le = column <= target)
  }

  # Flat AND still shrinks the row window one column at a time. OR and
  # parentheses need every leaf on that same window: a later OR member can
  # match a row the previous member missed. Without a group, AND binds more
  # tightly than OR, so removing parentheses changes the row count.
  matching_rows <- function(x, rules, rows = NULL) {
    filters <- rules$filters
    mask <- function(filter) {
      matches <- filter_matches(table_column(x, filter$column, rows), filter)
      expected <- if (is.null(rows)) table_nrow(x) else length(rows)
      if (!is.logical(matches) || length(matches) != expected) stop("Invalid table column length")
      if (anyNA(matches)) matches[is.na(matches)] <- FALSE
      matches
    }
    if (length(filters) && flat_and(filters)) {
      for (filter in filters) {
        matches <- mask(filter)
        rows <- if (is.null(rows)) which(matches, useNames = FALSE) else rows[matches]
      }
    } else if (length(filters)) {
      masks <- lapply(filters, mask)
      keep <- combine_filter_masks(filters, masks)
      rows <- if (is.null(rows)) which(keep, useNames = FALSE) else rows[keep]
    }
    if (nzchar(rules$query)) {
      matches <- logical(if (is.null(rows)) nrow(x) else length(rows))
      for (j in seq_len(ncol(x))) {
        values <- tolower(cell_text(table_column(x, j, rows)))
        matches <- matches | grepl(rules$query, values, fixed = TRUE)
        if (all(matches)) break
      }
      rows <- if (is.null(rows)) which(matches, useNames = FALSE) else rows[matches]
    }
    rows
  }

  # NULL denotes the identity order. No whole-table copy or row index is
  # needed to jump to an arbitrary page until the user filters or sorts.
  build_index <- function(x, rules) {
    rows <- matching_rows(x, rules)
    if (length(rules$columns)) {
      keys <- lapply(rules$columns, function(j) {
        values <- table_column(x, j, rows)
        if (integer64_column(values)) {
          # Radix ordering otherwise treats the raw bits as doubles. The
          # quotient fits 47 bits and the signed remainder fits 16.
          return(list(as.double(values %/% 65536L), as.integer(values %% 65536L)))
        }
        # A classed character key makes order() call xtfrm and use the
        # locale, even with method = "radix". Sort stored codes directly.
        if (is.object(values) && standard_labelled(values)) values <- unclass(values)
        if (is.list(values) || is_matrix(values) || is.raw(values) || is.complex(values)) {
          values <- cell_text(values)
        }
        # Preserve the factor's level order. addNA() can encode a missing
        # level with a real ordinal, which would otherwise sort first on DESC.
        if (is.factor(values) && anyNA(levels(values))) {
          keys <- as.integer(values)
          keys[is.na(as.character(values))] <- NA_integer_
          return(list(keys))
        }
        list(if (is.character(values)) enc2utf8(values) else values)
      })
      positions <- do.call(order, c(unlist(keys, recursive = FALSE, use.names = FALSE), list(
        method = "radix", decreasing = rep(rules$descending, lengths(keys)), na.last = TRUE
      )))
      rows <- if (is.null(rows)) positions else rows[positions]
    }
    rows
  }

  # Copy the current filter, sort and free-text query as an R expression.
  # Build text only: do not eval it, assign it, or replace the table.
  # A pinned expression with no binding (View(head(x))) has nothing safe to
  # name, so the caller must not treat the display title as code.
  r_quote <- function(value) encodeString(enc2utf8(value), quote = '"')
  r_syntactic <- function(name) {
    if (!is.character(name) || length(name) != 1L || is.na(name) || !nzchar(name)) return(FALSE)
    if (Encoding(name) == "bytes" || !validUTF8(name)) return(FALSE)
    reserved <- c("if", "else", "repeat", "while", "function", "for", "in", "next", "break",
                  "TRUE", "FALSE", "NULL", "Inf", "NaN", "NA",
                  "NA_integer_", "NA_real_", "NA_complex_", "NA_character_", "...")
    !name %in% reserved && make.names(name) == name
  }
  anchor_expr <- function(anchor) {
    root <- anchor$root
    if (!nzchar(root)) stop("Expected a table name")
    label <- anchor$environment
    if (nzchar(label)) {
      if (!grepl("^package:[A-Za-z][A-Za-z0-9.]*$", label)) stop("Expected an attached package environment")
      expr <- paste0("base::get(", r_quote(root), ", envir = base::as.environment(", r_quote(label), "), inherits = FALSE)")
    } else if (r_syntactic(root)) {
      expr <- root
    } else {
      expr <- paste0("base::get(", r_quote(root), ", envir = base::globalenv())")
    }
    keys <- path_members(anchor$path)
    for (step in seq_along(anchor$path)) {
      key <- keys[[step]]
      expr <- if (startsWith(key, "$")) {
        paste0("base::get(", r_quote(substring(key, 2L)), ", envir = ", expr, ", inherits = FALSE)")
      } else if (startsWith(key, "@")) {
        paste0("methods::slot(", expr, ", ", r_quote(substring(key, 2L)), ")")
      } else paste0(expr, "[[", anchor$path[[step]], "L]]")
    }
    expr
  }
  query_kind <- function(column) {
    if (integer64_column(column)) return("integer64")
    if (nested_column(column)) return("nested")
    if (!is.object(column)) {
      storage <- typeof(column)
      if (storage %in% c("double", "integer")) return("numeric")
      if (storage == "character") return("character")
      if (storage == "logical") return("logical")
      return("other")
    }
    classes <- class(column)
    if (is.object(classes)) classes <- unclass(classes)
    # Only standard haven storage classes. SPSS user-missing codes and
    # subclasses have their own NA and conversion semantics.
    if (any(classes %in% c("haven_labelled", "haven_labelled_spss"))) {
      storage <- typeof(column)
      if (!standard_labelled(column)) return("other")
      return(switch(storage, double = "labelledDouble", integer = "labelledInteger",
                    character = "labelledCharacter", "other"))
    }
    # Only base calendar classes have a known text and ordering contract.
    if (!isS4(column)) {
      if (typeof(column) %in% c("integer", "double")) {
        if (identical(classes, "Date")) return("Date")
        if (identical(classes, c("hms", "difftime")) &&
            identical(attr(column, "units", exact = TRUE), "secs")) return("hms")
        if (identical(classes, c("POSIXct", "POSIXt"))) return("POSIXct")
      }
      if (typeof(column) == "list" && identical(classes, c("POSIXlt", "POSIXt"))) return("POSIXlt")
    }
    if ("factor" %in% classes && !any(classes %in% c("Date", "POSIXt", "POSIXct", "POSIXlt"))) return("factor")
    "other"
  }
  query_kinds <- function(x) {
    if (is_matrix(x)) {
      storage <- typeof(x)
      kind <- if (storage %in% c("double", "integer")) "numeric" else
        if (storage == "character") "character" else if (storage == "logical") "logical" else "other"
      return(rep(kind, ncol(x)))
    }
    vapply(seq_len(ncol(x)), function(j) query_kind(.subset2(x, j)), character(1L))
  }
  refuse_query <- function(code = NULL, column = NULL) {
    if (!is.null(code)) {
      reply$errorCode <<- code
      reply$queryColumn <<- column
    }
    if (identical(code, "queryTimeZone")) {
      stop("Cannot copy this query without a known time zone. Set the timestamp's tzone to an IANA zone.")
    }
    stop("Cannot copy this query")
  }
  query_source <- function(request, name, path, label, env) {
    preview_id <- text_field(request[["previewID"]])
    if (nzchar(preview_id)) {
      list(value = lookup(name, preview_id, label), anchor = previews[[preview_id]]$anchor)
    } else {
      if (!nzchar(name)) stop("Expected a table name")
      list(value = object_value(name, path, env),
           anchor = list(root = name, path = path, environment = label))
    }
  }
  # haven_labelled display text follows as.character(), even for adjacent
  # doubles with the same printed value. Numeric comparisons still use the
  # original vector. Only change replay formatting around a plain vector,
  # never a method call or the evaluation of the source column.
  labelled_query_text <- function(value, point, penalty) {
    plain <- base::unclass(value)
    if (base::is.double(plain)) {
      saved <- base::options("OutDec", "scipen")
      if (!base::identical(saved$OutDec, point) || !base::identical(saved$scipen, penalty)) {
        plain <- base::c(plain, use.names = FALSE)
        base::on.exit(base::options(saved))
        base::options(OutDec = point, scipen = penalty)
      }
    }
    base::as.character(plain)
  }
  labelled_query_call <- function(value) {
    point <- getOption("OutDec", ".")
    penalty <- getOption("scipen", 0L)
    if (is.object(point) || !is.character(point) || length(point) != 1L || is.na(point) ||
        is.object(penalty) || !is.numeric(penalty) || length(penalty) != 1L || !is.finite(penalty)) refuse_query()
    paste0(".openide_labelled_text(", value, ", ", r_quote(point), ", ", as.integer(penalty), "L)")
  }

  # Keep wide searches shallow in base R. Thousands of OR terms exceed R's
  # evaluation depth and retain every formatted timestamp vector at once.
  # Only the rows surviving the column filters need to be scanned.
  wide_query_scan <- function(kinds, matrix, needle, zones, session_zone, filtered) {
    # Without vctrs, [rows] drops the labelled class. Choose its formatter
    # from the original column, but convert only the rows left by the filters.
    labelled <- filtered && any(kinds %in% c("labelledDouble", "labelledInteger", "labelledCharacter"))
    value <- if (labelled) "column[rows]" else if (filtered) {
      if (matrix) "x[rows, j]" else "x[[j]][rows]"
    } else if (matrix) "x[, j]" else "x[[j]]"
    cases <- character()
    if ("numeric" %in% kinds) cases <- c(cases, "    numeric = .openide_decimal_text(value),")
    if ("hms" %in% kinds) cases <- c(cases, "    hms = .openide_hms_text(value),")
    if ("integer64" %in% kinds) cases <- c(cases, "    integer64 = bit64::as.character.integer64(value),")
    if ("labelledDouble" %in% kinds) {
      cases <- c(cases, paste0("    haven_labelled = ", labelled_query_call("value"), ","))
    } else if (any(kinds %in% c("labelledInteger", "labelledCharacter"))) {
      cases <- c(cases, "    haven_labelled = base::as.character(base::unclass(value)),")
    }
    if (length(zones)) {
      pattern <- 'base::format(value, "%Y-%m-%d %H:%M:%S"'
      if (length(zones) == 1L) {
        cases <- c(cases, paste0("    POSIXct = ", pattern, ", tz = ", r_quote(zones), ", usetz = FALSE),"))
      } else {
        cases <- c(cases, "    POSIXct = {",
          '      zone <- base::attr(value, "tzone", exact = TRUE)',
          '      if (base::length(zone) == 3L) zone <- base::.subset2(zone, 1L)',
          if (!is.null(session_zone)) paste0("      if (base::is.null(zone) || !base::nzchar(zone)) zone <- ", r_quote(session_zone)),
          paste0("      ", pattern, ", tz = zone, usetz = FALSE)"), "    },")
      }
    }
    if ("POSIXlt" %in% kinds) {
      cases <- c(cases, '    POSIXlt = base::replace(base::format(value, "%Y-%m-%d %H:%M:%S", usetz = FALSE),',
        '      base::is.na(value), NA_character_),')
    }
    convert <- if (length(cases)) {
      source <- if (labelled) "column" else "value"
      c(paste0("  text <- base::switch(base::class(", source, ")[1L],"), cases, "    base::as.character(value))")
    } else "  text <- base::as.character(value)"
    paste(c("matched <- base::logical(base::length(rows))",
      "for (j in base::seq_len(base::ncol(x))) {",
      "  if (base::all(matched)) break",
      if (labelled) "  column <- x[[j]]",
      paste0("  value <- ", value), convert,
      paste0("  matched <- matched | base::grepl(", needle, ", base::tolower(text), fixed = TRUE)"),
      "}", "rows <- rows[matched]"), collapse = "\n  ")
  }
  query_expression <- function(x, anchor, request) {
    if (is.null(anchor)) return(NULL)
    check_table(x)
    matrix <- is_matrix(x)
    indexed <- matrix && indexed_matrix(x)
    if (matrix && is.object(x) && !indexed && !identical(attr(x, "class", exact = TRUE), c("matrix", "array"))) {
      reply$errorCode <<- "queryMatrixType"
      stop("Cannot guarantee row order when copying a query for this matrix class")
    }
    rules <- table_rules(request, ncol(x))
    kinds <- query_kinds(x)
    layout <- table_layout(x, ncol(x))
    col_at <- function(j) {
      if (matrix) {
        name <- layout$fields[[j]]
        if (!is.null(layout$fields) && !isTRUE(layout$ambiguous[[j]]) &&
            is.character(name) && length(name) == 1L && !is.na(name) && nzchar(name) &&
            Encoding(name) != "bytes" && validUTF8(name)) {
          return(paste0("x[, ", r_quote(name), "]"))
        }
        return(paste0("x[, ", j, "L]"))
      }
      name <- layout$fields[[j]]
      if (!is.null(layout$fields) && !isTRUE(layout$ambiguous[[j]]) &&
          is.character(name) && length(name) == 1L && !is.na(name) && nzchar(name) &&
          Encoding(name) != "bytes" && validUTF8(name)) {
        return(paste0("x[[", r_quote(name), "]]"))
      }
      paste0("x[[", j, "L]]")
    }
    stored_col <- function(j) {
      col <- col_at(j)
      if (kinds[[j]] %in% c("labelledInteger", "labelledDouble", "labelledCharacter")) {
        return(paste0("base::unclass(", col, ")"))
      }
      col
    }
    calendar <- c("Date", "POSIXct", "POSIXlt")
    numbers <- c("numeric", "integer64", "labelledInteger", "labelledDouble")
    usable <- function(kind) kind %in% c(numbers, "character", "labelledCharacter", "logical", "factor", "hms", calendar)
    # One readable local per calendar column. Formatting happens only when
    # the user runs the copied code, never while building its preview.
    displayed <- character(length(kinds))
    compare_duration <- FALSE
    # Capture the display zone even for session-local timestamps. Do not
    # put a host-specific TZ path or an unresolved zone in portable code.
    zones <- session_zone <- NULL
    timestamp_zone <- function(j) {
      tz <- attr(.subset2(x, j), "tzone", exact = TRUE)
      if (is.character(tz) && !is.object(tz) && !isS4(tz) && length(tz) == 3L) tz <- .subset2(tz, 1L)
      if (!is.null(tz) && (is.object(tz) || isS4(tz) || !is.character(tz) || length(tz) != 1L || is.na(tz))) {
        refuse_query("queryTimeZone", j)
      }
      if (is.null(tz) || !nzchar(tz)) {
        if (is.null(session_zone)) {
          session_zone <<- Sys.getenv("TZ")
          if (!nzchar(session_zone)) session_zone <<- suppressWarnings(suppressMessages(Sys.timezone()))
        }
        tz <- session_zone
      }
      if (is.null(zones)) zones <<- c("UTC", "GMT", OlsonNames())
      if (length(tz) != 1L || is.na(tz) || !tz %in% zones) refuse_query("queryTimeZone", j)
      tz
    }
    needs_decimals <- needs_hms <- needs_labelled <- FALSE
    text_of <- function(j) {
      kind <- kinds[[j]]
      if (!usable(kind)) refuse_query()
      col <- col_at(j)
      if (kind == "numeric") {
        needs_decimals <<- TRUE
        return(paste0(".openide_decimal_text(", col, ")"))
      }
      if (kind == "integer64") return(paste0("bit64::as.character.integer64(", col, ")"))
      if (kind %in% c("labelledInteger", "labelledCharacter")) {
        return(paste0("base::as.character(base::unclass(", col, "))"))
      }
      if (kind == "labelledDouble") {
        needs_labelled <<- TRUE
        return(labelled_query_call(col))
      }
      if (kind == "hms") {
        needs_hms <<- TRUE
        return(paste0(".openide_hms_text(", col, ")"))
      }
      if (kind %in% calendar) {
        name <- paste0("displayed_", j)
        if (!nzchar(displayed[[j]])) {
          if (kind == "Date") {
            value <- paste0("base::as.character(", col, ")")
          } else {
            zone <- if (kind == "POSIXct") paste0(", tz = ", r_quote(timestamp_zone(j))) else ""
            value <- paste0("base::format(", col, ', "%Y-%m-%d %H:%M:%S"', zone, ", usetz = FALSE)")
            # cell_text masks list-backed POSIXlt NaN along with NA. Double
            # POSIXct deliberately keeps the literal NaN for a text search.
            if (kind == "POSIXlt") value <- paste0("base::replace(", value, ", base::is.na(", col, "), NA_character_)")
          }
          displayed[[j]] <<- paste0("\n  ", name, " <- ", value)
        }
        return(name)
      }
      paste0("base::as.character(", col, ")")
    }
    r_chars <- function(values) {
      paste0("base::c(", paste(vapply(values, r_quote, character(1L)), collapse = ", "), ")")
    }
    join_or <- function(parts, or_flags) {
      clause <- parts[[1L]]
      acc <- NULL
      if (length(parts) > 1L) {
        for (i in 2L:length(parts)) {
          if (isTRUE(or_flags[[i]])) {
            acc <- if (is.null(acc)) clause else paste0("(", acc, " | ", clause, ")")
            clause <- parts[[i]]
          } else {
            clause <- paste0("(", clause, " & ", parts[[i]], ")")
          }
        }
      }
      if (is.null(acc)) clause else paste0("(", acc, " | ", clause, ")")
    }
    leaf <- function(filter) {
      j <- filter$column
      kind <- kinds[[j]]
      if (!usable(kind)) refuse_query("queryFilterType", j)
      col <- stored_col(j)
      op <- filter$op
      tested <- if (kind == "factor") text_of(j) else col
      if (op == "missing") return(paste0("(base::is.na(", tested, "))"))
      if (op == "present") return(paste0("(!base::is.na(", tested, "))"))
      present <- paste0("!base::is.na(", tested, ")")
      if (op %in% c("in", "not_in")) {
        selected <- paste0("base::enc2utf8(", text_of(j), ") %in% ", r_chars(filter$value))
        return(paste0("(", present, " & ", if (op == "not_in") "!", "(", selected, "))"))
      }
      if (op %in% c("contains", "not_contains", "starts", "ends")) {
        if (!nzchar(filter$value)) return(if (op == "not_contains") "(FALSE)" else paste0("(", present, ")"))
        hay <- paste0("base::tolower(base::enc2utf8(", text_of(j), "))")
        needle <- r_quote(tolower(enc2utf8(filter$value)))
        cmp <- switch(op,
          starts = paste0("base::startsWith(", hay, ", ", needle, ")"),
          ends = paste0("base::endsWith(", hay, ", ", needle, ")"),
          contains = paste0("base::grepl(", needle, ", ", hay, ", fixed = TRUE)"),
          not_contains = paste0("!base::grepl(", needle, ", ", hay, ", fixed = TRUE)"))
        return(paste0("(", present, " & (", cmp, "))"))
      }
      if (kind %in% c(numbers, "hms", calendar)) {
        if (kind == "integer64") {
          values <- integer64_filter_bounds(filter)$text
          bounds <- paste0('bit64::as.integer64("', values, '")')
        } else if (kind %in% numbers) {
          bounds <- numeric_filter_bounds(filter)$text
        } else if (kind == "hms") {
          limit <- duration_filter_bounds(filter)
          name <- paste0("seconds_", j)
          displayed[[j]] <<- paste0("\n  ", name, " <- base::round(base::as.numeric(", col, ', units = "secs"), 9L)')
          compare_duration <<- TRUE
          col <- paste0(".openide_compare_hms(", name, ", ", decimal_text(limit$whole), ", ", limit$nanos, ")")
          if (op == "between") return(paste0("(", present, " & (", col[1L], " >= 0 & ", col[2L], " <= 0))"))
          bounds <- "0"
        } else {
          validate_calendar_bounds(filter$value, op, kind == "Date")
          col <- text_of(j)
          bounds <- vapply(filter$value, r_quote, character(1L))
        }
        cmp <- switch(op,
          eq = paste0(col, " == ", bounds[[1L]]),
          ne = paste0(col, " != ", bounds[[1L]]),
          gt = paste0(col, " > ", bounds[[1L]]),
          ge = paste0(col, " >= ", bounds[[1L]]),
          lt = paste0(col, " < ", bounds[[1L]]),
          le = paste0(col, " <= ", bounds[[1L]]),
          between = paste0(col, " >= ", bounds[[1L]], " & ", col, " <= ", bounds[[2L]]),
          refuse_query())
        return(paste0("(", present, " & (", cmp, "))"))
      }
      shown <- paste0("base::enc2utf8(", text_of(j), ")")
      if (op %in% c("eq", "ne")) {
        cmp <- paste0(shown, if (op == "eq") " == " else " != ", r_quote(enc2utf8(filter$value)))
        return(paste0("(", present, " & (", cmp, "))"))
      }
      targets <- r_chars(enc2utf8(filter$value))
      rank <- paste0("base::local({ column <- ", shown, "; target <- ", targets,
                     "; levels <- base::sort(base::unique(base::c(column, target)), method = \"radix\"); ",
                     "rank <- base::match(column, levels); goal <- base::match(target, levels); ",
                     "base::list(rank = rank, goal = goal) })")
      cmp <- switch(op,
        gt = "rank > goal[[1L]]",
        ge = "rank >= goal[[1L]]",
        lt = "rank < goal[[1L]]",
        le = "rank <= goal[[1L]]",
        between = "rank >= goal[[1L]] & rank <= goal[[2L]]",
        refuse_query())
      paste0("base::local({ scored <- ", rank, "; rank <- scored$rank; goal <- scored$goal; ",
             present, " & (", cmp, ") })")
    }
    mask <- NULL
    if (length(rules$filters)) {
      parts <- lapply(rules$filters, leaf)
      terms <- list()
      term_or <- logical()
      n <- length(rules$filters)
      i <- 1L
      while (i <= n) {
        group <- rules$filters[[i]]$group
        j <- i
        if (group > 0L) while (j < n && rules$filters[[j + 1L]]$group == group) j <- j + 1L
        span <- i:j
        interior <- rep(FALSE, length(span))
        if (length(span) > 1L) {
          interior[-1L] <- vapply(rules$filters[span[-1L]], function(item) isTRUE(item$or), logical(1L))
        }
        terms[[length(terms) + 1L]] <- join_or(parts[span], interior)
        term_or[[length(term_or) + 1L]] <- if (group > 0L) isTRUE(rules$filters[[i]]$groupOr) else isTRUE(rules$filters[[i]]$or)
        i <- j + 1L
      }
      mask <- join_or(terms, term_or)
    }
    scan <- NULL
    if (nzchar(rules$query)) {
      if (!length(kinds)) refuse_query()
      unsupported <- match(FALSE, vapply(kinds, usable, logical(1L)))
      if (!is.na(unsupported)) refuse_query("querySearchType", unsupported)
      needle <- r_quote(rules$query)
      if (length(kinds) <= 8L) {
        # Individual column names keep short expressions easy to edit.
        scans <- lapply(seq_along(kinds), function(j) {
          paste0("base::grepl(", needle, ", base::tolower(", text_of(j), "), fixed = TRUE)")
        })
        search <- paste0("(", paste(scans, collapse = " | "), ")")
        mask <- if (is.null(mask)) search else paste0("(", mask, " & ", search, ")")
      } else {
        # Validate every timestamp before emitting the early-exit loop.
        zones <- unique(vapply(which(kinds == "POSIXct"), timestamp_zone, character(1L)))
        if ("numeric" %in% kinds) needs_decimals <- TRUE
        if ("hms" %in% kinds) needs_hms <- TRUE
        if ("labelledDouble" %in% kinds) needs_labelled <- TRUE
        scan <- wide_query_scan(kinds, matrix, needle, zones, session_zone, filtered = !is.null(mask))
      }
    }
    rows <- if (is.null(mask)) "rows <- base::seq_len(base::nrow(x))" else
      paste0("rows <- base::which(", mask, ", useNames = FALSE)")
    if (!is.null(scan)) rows <- paste0(rows, "\n  ", scan)
    sort_line <- NULL
    if (length(rules$columns)) {
      keys <- lapply(seq_along(rules$columns), function(i) {
        j <- rules$columns[[i]]
        kind <- kinds[[j]]
        if (!usable(kind)) refuse_query("querySortType", j)
        picked <- paste0("(", stored_col(j), ")[rows]")
        if (kind == "integer64") {
          return(c(paste0("base::as.double(", picked, " %/% 65536L)"),
                   paste0("base::as.integer(", picked, " %% 65536L)")))
        }
        if (kind %in% c("character", "labelledCharacter")) picked <- paste0("base::enc2utf8(", picked, ")")
        # R's build_index keeps POSIXct instants but sorts the list-backed
        # POSIXlt by wall time. These differ during a clock rollback.
        if (kind == "POSIXlt") picked <- paste0(text_of(j), "[rows]")
        if (kind == "factor") {
          picked <- paste0("base::local({ f <- ", picked,
                           "; key <- base::as.integer(f); key[base::is.na(base::as.character(f))] <- NA_integer_; key })")
        }
        picked
      })
      descending <- rep(rules$descending, lengths(keys))
      directions <- paste(ifelse(descending, "TRUE", "FALSE"), collapse = ", ")
      sort_line <- paste0("rows <- rows[base::order(", paste(unlist(keys), collapse = ", "),
                          ", decreasing = base::c(", directions, "), method = \"radix\", na.last = TRUE)]")
    }
    helper <- function(name, fn) paste0("\n  ", name, " <- ", paste(deparse(fn), collapse = "\n  "))
    paste0("base::local({\n  x <- ", anchor_expr(anchor),
           # Reorder ordinary matrix positions rather than time-indexed
           # observations, both here and in any subsequent slice.
           if (indexed) paste0("\n  x <- base::unclass(x[base::seq_len(base::nrow(x)), ",
                               "base::seq_len(base::ncol(x)), drop = FALSE])"),
           if ("integer64" %in% kinds) '\n  base::loadNamespace("bit64")',
           if (compare_duration) helper(".openide_compare_hms", compare_hms),
           if (needs_decimals) helper(".openide_decimal_text", decimal_text),
           if (needs_hms) helper(".openide_hms_text", hms_text),
           if (needs_labelled) helper(".openide_labelled_text", labelled_query_text),
           paste(displayed, collapse = ""), "\n  ", rows,
           if (!is.null(sort_line)) paste0("\n  ", sort_line),
           "\n  x[rows, , drop = FALSE]\n})")
  }

  # The picker is independent of the current page and sort order. Scan
  # bounded row blocks, stopping as soon as another distinct choice exists.
  column_values <- function(request, x) {
    check_table(x)
    j <- index_field(request[["valueColumn"]], maximum = ncol(x))
    if (!j) stop("Expected a one-based column number")
    search <- tolower(filter_text(request[["valueSearch"]]))
    rules <- table_rules(request, ncol(x))
    values <- character()
    more <- FALSE
    offset <- 0L
    total <- nrow(x)
    # No chunk is read for an empty source. Still validate typed rules
    # against its zero-length columns, just as the table operation does.
    if (!total && length(rules$filters)) matching_rows(x, rules, integer())
    while (offset < total) {
      rows <- offset + seq_len(min(4096L, total - offset))
      offset <- offset + length(rows)
      rows <- matching_rows(x, rules, rows)
      if (!length(rows)) next
      column <- table_column(x, j, rows)
      if (is.list(column) || is_matrix(column)) column <- cell_text(column)
      text <- cell_text(column)
      choices <- text[!is.na(column) & !is.na(text)]
      choices <- setdiff(choices, values)
      if (nzchar(search)) choices <- choices[grepl(search, tolower(choices), fixed = TRUE)]
      for (choice in choices) {
        if (length(values) >= 100L) return(list(values = values, more = TRUE))
        if (!is.null(filter_issue(choice))) {
          more <- TRUE
        } else {
          values <- c(values, choice)
        }
      }
    }
    list(values = values, more = more)
  }

  table_nrow <- function(x) {
    if (is.data.frame(x)) return(.row_names_info(x, 2L))
    shape <- object_shape(x)
    if (length(shape) >= 1L) shape[[1L]] else 0L
  }

  # Positional extraction. A data-frame [[ method must not run while a
  # summary reads the column it was asked to describe.
  profile_vector <- function(x, j, rows) {
    if (!is.data.frame(x) && length(object_shape(x)) == 2L) {
      height <- object_shape(x)[[1L]]
      index <- if (is.null(rows)) seq_len(height) else rows
      return(.subset(x, index + (j - 1) * height))
    }
    column <- .subset2(x, j)
    if (integer64_column(column)) need_bit64()
    # A matrix indexed with one subscript drops its shape. Check the
    # original before a filter can turn a nested key into a flat vector.
    if (is.null(rows) || nested_column(column)) return(column)
    if (is.object(column)) column_rows(column, rows) else .subset(column, rows)
  }

  # A plain column summary or duplicate lookup keeps at most this many
  # matching source ordinals. Continue counting after the cap, without
  # allocating a mask for every row of a much larger table.
  summary_limit <- 100000L
  summary_rows <- function(x, request) {
    rules <- table_rules(request, ncol(x))
    n <- table_nrow(x)
    if (!length(rules$filters) && !nzchar(rules$query)) return(list(n = n))
    if (n <= summary_limit) {
      rows <- matching_rows(x, rules)
      return(list(n = length(rows), rows = rows))
    }
    offset <- count <- 0L
    kept <- integer(summary_limit)
    while (offset < n) {
      block <- offset + seq_len(min(16384L, n - offset))
      found <- matching_rows(x, rules, block)
      offset <- offset + length(block)
      if (count + length(found) <= summary_limit) kept[count + seq_along(found)] <- found
      count <- count + length(found)
    }
    if (count <= summary_limit) list(n = count, rows = kept[seq_len(count)]) else list(n = count)
  }

  profile_histogram <- function(values, low, high) {
    if (low == high) return(list(list(lower = low, upper = high, count = length(values))))
    # Subtracting opposite extreme doubles can overflow. Interpolate
    # without forming that difference. Adjacent doubles may have fewer
    # than four representable interior boundaries.
    t <- seq_len(4L) / 5
    span <- as.double(high) - as.double(low)
    middle <- if (is.finite(span)) low + span * t else low * (1 - t) + high * t
    edges <- sort(unique(c(low, middle[middle > low & middle < high], high)))
    count <- tabulate(findInterval(values, edges, rightmost.closed = TRUE), nbins = length(edges) - 1L)
    lapply(seq_along(count), function(i) {
      list(lower = edges[[i]], upper = edges[[i + 1L]], count = count[[i]])
    })
  }

  # NaN is missing. Infinity is neither missing nor part of the mean.
  # Quartiles use R type 7 on every finite value already selected for this
  # summary. The loaded page is not an input. A value on a 1.5 IQR fence
  # stays inside; only a finite value strictly beyond it counts as outside.
  profile_numbers <- function(column, values, selected) {
    missing_n <- sum(is.na(values))
    finite <- is.finite(values)
    valid_n <- sum(finite)
    n <- length(values)
    result <- list(column = column, rows = n, mode = "numbers",
                   valid = valid_n, missing = missing_n,
                   excluded = n - missing_n - valid_n)
    if (n) result$missingRate <- missing_n / n
    if (valid_n) {
      kept <- values[finite]
      result$minimum <- unname(min(kept))
      result$maximum <- unname(max(kept))
      result$mean <- mean(kept)
      # Some R builds overflow the accumulator for a column of finite
      # values near double.xmax. Keep normal precision for ordinary data.
      if (!is.finite(result$mean)) {
        scale <- max(abs(result$minimum), abs(result$maximum))
        result$mean <- mean(kept / scale) * scale
      }
      qs <- stats::quantile(kept, probs = c(0.25, 0.75), names = FALSE, type = 7L)
      q1 <- qs[[1L]]
      q3 <- qs[[2L]]
      iqr <- q3 - q1
      # The scaled IQR can overflow even when a fence lies inside the
      # finite range. Subtract the full and half spans in two steps then.
      spread <- 1.5 * iqr
      lower <- if (is.finite(spread)) q1 - spread else (q1 - iqr) - 0.5 * iqr
      upper <- if (is.finite(spread)) q3 + spread else (q3 + iqr) + 0.5 * iqr
      lower <- max(-.Machine$double.xmax, lower)
      upper <- min(.Machine$double.xmax, upper)
      result$q1 <- q1
      result$q3 <- q3
      result$lowerFence <- lower
      result$upperFence <- upper
      outside <- which(finite & (values < lower | values > upper), useNames = FALSE)
      result$outside <- length(outside)
      if (length(outside)) result$outsideRows <- I(if (is.null(selected)) outside else selected[outside])
      # Older jsonlite versions can serialize adjacent doubles as the same
      # endpoint. Confirm a single finite value before encoding the reply.
      if (result$excluded == 0L && result$minimum == result$maximum) result$distinct <- 1L
      result$histogram <- profile_histogram(kept, result$minimum, result$maximum)
    }
    result
  }

  profile_texts <- function(column, text) {
    missing_n <- sum(is.na(text))
    n <- length(text)
    valid_n <- n - missing_n
    result <- list(column = column, rows = n, mode = "values",
                   valid = valid_n, missing = missing_n)
    if (n) result$missingRate <- missing_n / n
    labels <- text[!is.na(text)]
    keys <- unique(labels)
    result$distinct <- length(keys)
    if (!valid_n) return(result)
    counts <- tabulate(match(labels, keys), nbins = length(keys))
    shown <- order(-counts, seq_along(keys), method = "radix")
    if (length(shown) > 32L) {
      shown <- shown[seq_len(32L)]
      result$moreValues <- TRUE
    }
    result$counts <- lapply(shown, function(i) {
      label <- keys[[i]]
      entry <- list(value = label, count = counts[[i]])
      # Preserve frequencies for the complete values even when several
      # labels share a prefix. Shortened labels are never filter operands.
      if (filter_value_too_long(label)) {
        entry$value <- substr(label, 1L, 256L)
        entry$truncated <- TRUE
      }
      entry
    })
    result
  }

  # Every matching row, including rows outside the current page. Limit and
  # offset do not shrink the summary. The table is left unchanged.
  column_profile <- function(request, x) {
    if (any(c("code", "run", "eval", "render", "knit") %in% names(request))) {
      stop("Column profile does not run code")
    }
    check_table(x)
    j <- index_field(request[["profileColumn"]], maximum = ncol(x))
    if (!j) stop("Expected a one-based column number")
    matching <- summary_rows(x, request)
    selected <- matching$rows
    n <- matching$n
    # A mean of only the first rows would disagree with the rest of the
    # column. Above this bound, report the matching count and stop.
    if (n > summary_limit) return(list(column = j, rows = n, truncated = TRUE))
    picked <- profile_vector(x, j, selected)
    if (nested_column(picked)) return(list(column = j, rows = n, nested = TRUE))
    numeric <- !is.object(picked) && typeof(picked) %in% c("integer", "double")
    if (!n) return(list(column = j, rows = 0L, mode = if (numeric) "numbers" else "values"))
    if (length(picked) != n) stop("Invalid table column length")
    if (numeric) return(profile_numbers(j, picked, selected))
    # Pages keep NaN visible. As in the value picker and missing filter,
    # do not count it as a category or offer it as a selectable frequency.
    profile_texts(j, cell_text(picked, show_nan = FALSE))
  }

  # The color scale is the column, not the grid window. Limit, offset, sort,
  # query and filters stay out of the result: a page or a filter would move
  # the endpoints, and that window must not be reported as the stable scale.
  # Past the cap, a minimum taken from the rows already read is not the column.
  column_range <- function(request, x) {
    if (any(c("code", "run", "eval", "render", "knit") %in% names(request))) {
      stop("Column range does not run code")
    }
    check_table(x)
    j <- index_field(request[["rangeColumn"]], maximum = ncol(x))
    if (!j) stop("Expected a one-based column number")
    n <- table_nrow(x)
    if (n > summary_limit) return(list(column = j, rows = n, truncated = TRUE))
    full <- profile_vector(x, j, NULL)
    if (nested_column(full)) return(list(column = j, rows = n, nested = TRUE))
    if (length(full) != n) stop("Invalid table column length")
    # A class can mark stored values as missing. Only a plain integer or
    # double has endpoints this scale can report.
    plain <- !is.object(full) && typeof(full) %in% c("integer", "double")
    if (!plain) return(list(column = j, rows = n, numeric = FALSE))
    missing_n <- sum(is.na(full))
    finite <- is.finite(full)
    valid_n <- sum(finite)
    result <- list(column = j, rows = n, numeric = TRUE,
                   valid = valid_n, missing = missing_n,
                   excluded = n - missing_n - valid_n)
    if (valid_n) {
      kept <- full[finite]
      result$minimum <- unname(min(kept))
      result$maximum <- unname(max(kept))
    }
    result
  }

  # Stored values only. Display text collapses 1.231 and 1.234, and it also
  # collapses values that format() prints the same at the default digit count.
  stored_column <- function(column) {
    if (nested_column(column)) return(NULL)
    if (integer64_column(column)) return(unname(cell_text(column)))
    if (inherits(column, "factor")) return(unname(as.integer(column)))
    if (inherits(column, "POSIXt") || inherits(column, "Date")) return(unname(as.numeric(column)))
    if (inherits(column, "difftime") || inherits(column, "hms")) {
      raw <- unclass(column)
      if (!is.atomic(raw) || is.object(raw) || !is.null(dim(raw))) stop("Cannot compare this column")
      return(unname(as.numeric(raw)))
    }
    if (is.object(column)) {
      raw <- unclass(column)
      if (!is.atomic(raw) || is.object(raw) || !is.null(dim(raw))) stop("Cannot compare this column")
      column <- raw
    }
    if (!is.atomic(column)) stop("Cannot compare this column")
    unname(column)
  }

  duplicate_key_columns <- function(request, width) {
    keys <- request[["keyColumns"]]
    if (is.null(keys)) {
      if (!width) stop("Expected a column to compare")
      return(seq_len(width))
    }
    if (!is.list(keys) || !is.null(names(keys)) || !length(keys) || length(keys) > width) {
      stop("Expected one-based key columns")
    }
    cols <- vapply(keys, function(value) {
      j <- index_field(value, maximum = width)
      if (!j) stop("Expected a one-based column number")
      j
    }, integer(1L))
    if (anyDuplicated(cols)) stop("Duplicate key column")
    cols
  }

  # The page window is not the table. Limit and offset are ignored. Sort order
  # and row names are not compared. A business key, when present, is another
  # comparison. Past either cap, a partial group list would look complete.
  duplicate_groups <- function(request, x) {
    if (any(c("code", "run", "eval", "render", "knit") %in% names(request))) {
      stop("Duplicate groups do not run code")
    }
    check_table(x)
    width <- ncol(x)
    columns <- duplicate_key_columns(request, width)
    matching <- summary_rows(x, request)
    selected <- matching$rows
    n <- matching$n
    if (n > summary_limit) return(list(rows = n, truncated = TRUE))
    # Refine groups one key at a time. match() compares stored values,
    # including NA versus NaN. Sorting the doubles directly puts both in
    # the same bucket and can leave equal rows separated by other keys.
    # Retain one group vector rather than a copy of every selected column.
    groups <- integer(n)
    for (j in columns) {
      column <- profile_vector(x, j, selected)
      if (nested_column(column)) return(list(rows = n, columns = length(columns), nested = TRUE))
      if (length(column) != n) stop("Invalid table column length")
      stored <- stored_column(column)
      if (!typeof(stored) %in% c("logical", "integer", "double", "character")) {
        stop("Cannot compare this column")
      }
      if (length(stored) != n) stop("Invalid table column length")
      if (n < 2L) next
      key <- match(stored, stored)
      ord <- order(groups, key, method = "radix")
      left <- ord[-n]
      right <- ord[-1L]
      changed <- groups[left] != groups[right] | key[left] != key[right]
      groups[ord] <- cumsum(c(TRUE, changed))
    }
    sizes <- tabulate(groups)
    repeated <- which(sizes > 1L)
    if (length(repeated) > 256L) return(list(rows = n, truncated = TRUE))
    collected <- list()
    if (length(repeated)) {
      positions <- if (is.null(selected)) seq_len(n) else unname(selected)
      # Stable radix order keeps the original row order inside each group.
      rows <- positions[order(groups, method = "radix")]
      ends <- cumsum(sizes)
      collected <- lapply(repeated, function(id) rows[ends[id] - sizes[id] + seq_len(sizes[id])])
      collected <- collected[order(vapply(collected, `[[`, integer(1L), 1L))]
    }
    involved <- sum(sizes[repeated])
    list(rows = n, columns = length(columns), groups = length(collected),
         extra = involved - length(collected), involved = involved,
         duplicates = lapply(collected, function(rows) list(rows = rows)))
  }

  # One index covers the full export limit (10 million integer positions).
  # Keep a copy-on-modify reference, not a second copy of the data. Comparing
  # the same object is cheap. A task callback or an S3 reader can replace a
  # binding between two pages without changing its shape or query.
  same_table <- function(x, previous) {
    identical(x, previous, num.eq = FALSE, single.NA = FALSE, attrib.as.set = FALSE)
  }
  index_cache <- NULL
  # Adjacent export windows must come from the same table, including
  # values that were never visible in the editor. The first unrelated
  # operation releases this reference before any more user code runs.
  export_read <- NULL
  export_display <- function(data) {
    # A custom [ or as.character method can be stateful even when no
    # task callbacks are installed. Resolve those columns once in source
    # order, with a separate budget for these exceptional snapshots.
    matrix <- is_matrix(data)
    if (matrix && !is.object(data)) return(NULL)
    columns <- vector("list", ncol(data))
    budget <- 128 * 1024^2
    ordinary <- c("factor", "ordered", "Date", "POSIXct", "POSIXt", "difftime", "AsIs")
    for (j in seq_along(columns)) {
      if (!matrix) {
        column <- .subset2(data, j)
        if (!is.object(column) || all(class(column) %in% ordinary) || nested_column(column)) next
      }
      if (nrow(data) > budget / 8) stop("Export snapshot exceeds the memory limit")
      values <- cell_text(table_column(data, j, seq_len(nrow(data))))
      if (length(values) != nrow(data)) stop("Invalid export column length")
      budget <- budget - as.double(utils::object.size(values))
      if (budget < 0) stop("Export snapshot exceeds the memory limit")
      columns[[j]] <- values
    }
    columns
  }

  export_revision <- function(request, x) {
    key <- list(name = request$name, previewID = request$previewID,
                scipen = getOption("scipen"), decimal = getOption("OutDec"),
                timezone = Sys.getenv("TZ"))
    if (!flag(request[["exportStart"]]) && identical(key, export_read$key) &&
        same_table(x, export_read$source)) {
      return(export_read$id)
    }
    data <- x
    # A table subclass can implement [[ using an external key. Capture
    # those columns once for all row and column windows in this export.
    # Standard data frames only need the copy-on-modify reference above.
    if (is.data.frame(x) && !identical(class(x), "data.frame")) {
      if (inherits(x, "data.table") && length(getTaskCallbackNames())) {
        # A callback can edit a data.table in place between windows.
        if (!"data.table" %in% loadedNamespaces() || utils::object.size(x) > 128 * 1024^2) {
          stop("Cannot snapshot this mutable table with task callbacks enabled")
        }
        data <- data.table::copy(x)
      } else if (!inherits(x, "data.table")) {
        columns <- lapply(seq_len(ncol(x)), function(j) x[[j]])
        data <- structure(columns, names = attr(x, "names", exact = TRUE),
                          row.names = .row_names_info(x, 0L), class = "data.frame")
        attr(data, "variable.labels") <- attr(x, "variable.labels", exact = TRUE)
      }
    }
    export_read <<- list(id = as.character(reply$id), key = key, source = x, data = data,
                         display = export_display(data))
    export_read$id
  }

  table_index <- function(request, x, cacheable) {
    rules <- table_rules(request, ncol(x))
    if (!length(rules$columns) && !length(rules$filters) && !nzchar(rules$query)) {
      index_cache <<- NULL
      return(NULL)
    }
    name <- text_field(request$name)
    key <- list(name = name, previewID = request$previewID, shape = dim(x), rules = rules)
    cacheable <- cacheable && nchar(name, type = "bytes") <= 4096L &&
      nchar(rules$query, type = "bytes") <= 4096L
    # A task callback can mutate data by reference, swap an external S3
    # sort key or change the options used to format a text predicate.
    by_reference <- inherits(x, "data.table")
    if (flag(request[["exportWindow"]])) {
      # A frame-size error drops the general viewport cache. Keep this
      # order with the export instead, including when a query exceeds the
      # viewport's small-key limit. Retrying must not run xtfrm again.
      index_cache <<- NULL
      if (identical(key, export_read$index$key)) return(export_read$index$rows)
      rows <- build_index(x, rules)
      if (length(rows) > 10000000L) stop("Table export exceeds the row limit")
      export_read$index <<- list(key = key, rows = rows)
      return(rows)
    }
    if (length(getTaskCallbackNames())) cacheable <- FALSE
    if (cacheable && identical(key, index_cache$key) && same_table(x, index_cache$source)) {
      return(index_cache$rows)
    }
    index_cache <<- NULL
    rows <- build_index(x, rules)
    if (cacheable && is.integer(rows) && length(rows) <= 10000000L) {
      index_cache <<- list(key = key, rows = rows, source = x, by_reference = by_reference)
    }
    rows
  }

  # Identity is the unique name plus type, storage, format and nested flag.
  # Read by position. A classed `[[` method must not run while a refresh
  # looks for a column that moved, including columns the rules do not use.
  column_guard_matches <- function(x, j, guard, fields, ambiguous) {
    if (j < 1L || j > ncol(x) || !length(fields) || isTRUE(ambiguous[[j]]) ||
        !identical(guard[["name"]], fields[[j]])) return(FALSE)
    if (is_matrix(x)) {
      return(identical(guard[["type"]], typeof(x)) && !flag(guard[["nested"]]) &&
             is.null(guard[["storage"]]) && !nzchar(text_field(guard[["format"]])))
    }
    column <- .subset2(x, j)
    header <- column_header(fields[[j]], column, NULL, j)
    identical(guard[["type"]], header$type) && identical(guard[["storage"]], header$storage) &&
      identical(guard[["format"]], header$format) && identical(guard[["timeZone"]], header$timeZone) &&
      identical(flag(guard[["nested"]]), nested_column(column))
  }

  # The recorded position wins when it still matches, so an unchanged column
  # is not reported as a move. Otherwise accept one other column. A second
  # hit, or none, means the guard cannot be verified.
  locate_guard_column <- function(x, guard, fields, ambiguous, recorded) {
    if (column_guard_matches(x, recorded, guard, fields, ambiguous)) return(recorded)
    found <- 0L
    for (j in seq_len(ncol(x))) {
      if (!column_guard_matches(x, j, guard, fields, ambiguous)) next
      if (found) return(0L)
      found <- j
    }
    found
  }

  remap_table_request <- function(request, moved) {
    keys <- vapply(moved, function(item) as.character(item$column), character(1L))
    values <- vapply(moved, function(item) item$to, integer(1L))
    shift <- function(value) {
      hit <- match(as.character(value), keys)
      if (is.na(hit)) value else values[[hit]]
    }
    if (!is.null(request[["sortColumn"]])) request$sortColumn <- shift(request$sortColumn)
    if (is.list(request[["sortKeys"]])) {
      request$sortKeys <- lapply(request$sortKeys, function(item) {
        item$column <- shift(item[["column"]])
        item
      })
    }
    if (is.list(request[["filters"]])) {
      request$filters <- lapply(request$filters, function(item) {
        item$column <- shift(item[["column"]])
        item
      })
    }
    request
  }

  # A refresh can follow arbitrary changes in the console. Verify saved
  # ordinals before sorting or filtering, including rules on invisible pages.
  # A column that moved is followed only when its identity is unique. One
  # unverified guard drops every filter and sort; keeping the rest would
  # change a compound condition. Free-text search is independent.
  rejected_columns <- function(request, x, fields, ambiguous) {
    guards <- request[["columnGuards"]]
    if (is.null(guards)) return(list(rejected = integer(), moved = list()))
    if (!is.list(guards) || !is.null(names(guards)) || !length(guards) || length(guards) > 12L) {
      stop("Invalid column guards")
    }
    # Old ordinals may now exceed ncol(x). Resolve them only after checking
    # the old rules against the supplied identities.
    rules <- table_rules(request, .Machine$integer.max)
    required <- unique(c(rules$columns, vapply(rules$filters, function(f) f$column, integer(1L))))
    positions <- vapply(guards, function(g) {
      if (!is.list(g)) stop("Invalid column guard")
      index_field(g[["column"]])
    }, integer(1L))
    # A paused condition keeps its column identity across refreshes, even
    # when the column is off screen. It never contributes to the predicate.
    paused <- vapply(guards, function(g) flag(g[["paused"]]), logical(1L))
    if (anyDuplicated(positions) || !setequal(positions[!paused], required)) stop("Incomplete column guards")
    rejected <- integer()
    moved <- list()
    resolved <- integer(length(guards))
    for (i in seq_along(guards)) {
      recorded <- positions[[i]]
      located <- locate_guard_column(x, guards[[i]], fields, ambiguous, recorded)
      resolved[[i]] <- located
      if (!located) {
        rejected[[length(rejected) + 1L]] <- recorded
      } else if (located != recorded) {
        moved[[length(moved) + 1L]] <- list(column = recorded, to = located, name = fields[[located]])
      }
    }
    # Two guards landing on one column are not a unique identity either.
    if (length(rejected) || anyDuplicated(resolved)) {
      return(list(rejected = if (length(rejected)) rejected else positions, moved = list()))
    }
    list(rejected = integer(), moved = moved)
  }

  # Use the same source-wide metadata for a page and for the column
  # navigator. Do not slice rows or dispatch custom dimnames/[[ methods
  # when inspecting a schema, even for a zero-row or list-valued matrix.
  table_layout <- function(x, width) {
    matrix_type <- if (is_matrix(x)) typeof(x)
    fields <- if (is.null(matrix_type)) attr(x, "names", exact = TRUE) else
      .subset2(attr(x, "dimnames", exact = TRUE), 2L)
    if (is.object(fields)) fields <- unclass(fields)
    if (length(fields) != width) fields <- NULL
    ambiguous <- is.na(fields) | !nzchar(fields) | duplicated(fields) | duplicated(fields, fromLast = TRUE)
    list(fields = fields, ambiguous = ambiguous, labels = table_labels(x, width), matrix_type = matrix_type)
  }

  table_header <- function(layout, j, column) {
    name <- layout$fields[[j]]
    if (!length(name) || is.na(name) || !nzchar(name)) name <- paste0("V", j)
    if (is.null(layout$matrix_type)) {
      header <- column_header(name, column, layout$labels, j)
      nested <- nested_column(column)
    } else {
      header <- list(name = name, type = layout$matrix_type)
      nested <- layout$matrix_type %in% c("list", "expression")
    }
    if (!length(layout$fields) || layout$ambiguous[[j]]) header$ambiguous <- TRUE
    if (nested) header$nested <- TRUE
    header
  }

  # Even a plain Date can acquire a user-defined is.na.Date at runtime.
  # Methods in baseenv() resolve directly from our private environment.
  # For generic fallbacks inspect registrations by name, never by forcing
  # a potential promise. Plotting and axis breaks are not table reads.
  refresh_methods <- local({
    builtins <- ls(baseenv(), all.names = TRUE, sorted = FALSE)
    operations <- c(setdiff(builtins, c("plot", "pretty")), "Ops", "Math", "Summary", "Complex")
    function(used) {
      registry <- get0(".__S3MethodsTable__.", envir = baseenv(), inherits = FALSE)
      if (!is.environment(registry)) return(FALSE)
      extra <- setdiff(ls(registry, all.names = TRUE, sorted = FALSE), builtins)
      for (cls in used) {
        methods <- extra[endsWith(extra, paste0(".", cls))]
        if (!length(methods)) next
        generics <- substr(methods, 1L, nchar(methods) - nchar(cls) - 1L)
        if (any(generics %in% operations)) return(FALSE)
      }
      TRUE
    }
  })

  # The ordinary page uses x[[j]]. A raw .subset2 projection must not
  # expose a value masked by a table's own extractor. Inspect bindings
  # without invoking an active getter or forcing a delayed registration.
  native_frame_fields <- local({
    name <- "[[.data.frame"
    original <- substitute(`[[.data.frame`, baseenv())
    getter <- `[[.data.frame`
    methods <- get0(".__S3MethodsTable__.", envir = baseenv(), inherits = FALSE)
    # Base can register the getter lazily, or cache the function itself.
    initial <- if (is.environment(methods) && exists(name, methods, inherits = FALSE) &&
                   !bindingIsActive(name, methods)) substitute(`[[.data.frame`, methods)
    function(x) {
      if (isS4(x) || typeof(x) != "list" ||
          !identical(attr(x, "class", exact = TRUE), "data.frame") ||
          exists(name, envir = .GlobalEnv, inherits = FALSE) ||
          bindingIsActive(name, baseenv()) ||
          !identical(substitute(`[[.data.frame`, baseenv()), original)) return(FALSE)
      registry <- get0(".__S3MethodsTable__.", envir = baseenv(), inherits = FALSE)
      if (!is.environment(registry) || !identical(registry, methods)) return(FALSE)
      if (!exists(name, registry, inherits = FALSE)) return(TRUE)
      if (bindingIsActive(name, registry)) return(FALSE)
      current <- substitute(`[[.data.frame`, registry)
      identical(current, getter) || (is.call(initial) && identical(current, initial))
    }
  })

  # Automatic refresh must not dispatch a getter, force a promise or
  # evaluate the expression behind a preview. Check the entire schema:
  # filtering, sorting and text search can read fields outside the page.
  refresh_schema <- function(x) {
    if (isS4(x) || length(getTaskCallbackNames())) return(FALSE)
    if (!is.object(x)) {
      dims <- attr(x, "dim", exact = TRUE)
      axes <- attr(x, "dimnames", exact = TRUE)
      return(is.atomic(x) && !is.object(dims) && is.integer(dims) && length(dims) == 2L &&
        dims[[2L]] <= 4096L && (is.null(axes) || (!is.object(axes) && typeof(axes) == "list" &&
        length(axes) == 2L && !any(vapply(axes, is.object, logical(1L))))))
    }
    if (!native_frame_fields(x) || is.object(attr(x, "names", exact = TRUE)) ||
        is.object(.row_names_info(x, 0L))) return(FALSE)
    width <- object_length(x)
    if (width > 4096L) return(FALSE)
    used <- c(data.frame = TRUE)
    for (j in seq_len(width)) {
      column <- .subset2(x, j)
      if (isS4(column) || !is.atomic(column) || !is.null(attr(column, "dim", exact = TRUE)) ||
          is.object(attr(column, "names", exact = TRUE))) return(FALSE)
      if (!is.object(column)) next
      cls <- attr(column, "class", exact = TRUE)
      if (identical(cls, "factor") || identical(cls, c("ordered", "factor"))) {
        levels <- attr(column, "levels", exact = TRUE)
        if (typeof(column) != "integer" || !is.character(levels) || is.object(levels)) return(FALSE)
      } else if (identical(cls, "Date") || identical(cls, c("POSIXct", "POSIXt"))) {
        # Formatting and comparisons also construct intermediate times.
        used[c("Date", "POSIXct", "POSIXt", "POSIXlt")] <- TRUE
        zone <- attr(column, "tzone", exact = TRUE)
        if (!typeof(column) %in% c("integer", "double") || is.object(zone) ||
            (!is.null(zone) && !is.character(zone))) return(FALSE)
      } else return(FALSE)
      used[cls] <- TRUE
    }
    refresh_methods(names(used))
  }

  refresh_binding <- function(name, x) {
    if (!nzchar(name) || name %in% system_names ||
        !exists(name, envir = .GlobalEnv, inherits = FALSE)) return(FALSE)
    binding <- read_binding(.GlobalEnv, name)
    is.null(binding$binding) && same_table(x, binding$value)
  }

  # An older adapter simply omits this opt-in capability. A manual read
  # of an active binding cannot upgrade itself by replacing that binding.
  named_table_page <- function(request, x, cacheable = TRUE) {
    page <- table_page(request, x, cacheable)
    if (cacheable && is.null(request[["previewID"]]) && !flag(request[["exportWindow"]]) &&
        tryCatch(refresh_schema(x) && refresh_binding(request$name, x), error = function(e) FALSE)) {
      page$refreshable <- TRUE
    }
    page
  }

  refresh_table <- function(request, name) {
    if (!flag(request[["stableOnly"]]) || !nzchar(name) || name %in% system_names ||
        !all(names(request) %in% c("op", "id", "name", "stableOnly", "mergeConsole", "refresh", "interruptible",
          "offset", "limit", "columnOffset", "columnLimit", "sortColumn", "descending",
          "sortKeys", "query", "filters", "columnGuards", "pinColumns"))) stop("Invalid automatic refresh")
    value <- object_value(name, list())
    if (!refresh_schema(value)) stop("Automatic refresh unavailable for this table")
    page <- table_page(request, value)
    if (!refresh_binding(name, value)) stop("Automatic refresh source changed")
    page$refreshable <- TRUE
    page
  }

  table_schema <- function(x) {
    shape <- object_shape(x)
    check_table(x, shape)
    width <- if (length(shape) == 2L) shape[[2L]] else object_length(x)
    if (width > 4096L) stop("Table schema exceeds 4096 columns")
    layout <- table_layout(x, width)
    # Names are retained verbatim. Check their combined size before
    # serializing, then include JSON escaping and all other metadata.
    budget <- 4 * 1024^2
    if (sum(nchar(layout$fields, "bytes"), na.rm = TRUE) > budget) stop("Table schema exceeds 4 MiB")
    headers <- lapply(seq_len(width), function(j) {
      column <- if (is.null(layout$matrix_type)) .subset2(x, j)
      table_header(layout, j, column)
    })
    if (nchar(encode(headers), "bytes") > budget) stop("Table schema exceeds 4 MiB")
    headers
  }

  # Keep imported code books separate from the variable label and row
  # text. In particular haven renders user-defined SPSS missing codes as
  # NA and may render two distinct doubles as the same short decimal.
  label_codes <- function(x) {
    out <- if (is.character(x)) x else decimal_text(x)
    missing <- is.na(x) & !is.nan(x)
    out[missing] <- "NA"
    if (is.double(x) && any(missing) && isNamespaceLoaded("haven")) {
      tags <- haven::na_tag(x)
      tagged <- !is.na(tags)
      out[tagged] <- paste0("NA(", tags[tagged], ")")
    }
    out
  }

  # Reject long or invalid codes as units. A shortened code could point
  # at another entry. The type check precedes all attribute operations
  # that might dispatch a conversion or subsetting method.
  label_strings <- function(x) {
    valid <- !is.na(x) & nchar(x, type = "bytes") <= 512L
    valid[valid] <- Encoding(x[valid]) != "bytes" & validEnc(x[valid])
    valid[valid] <- nchar(enc2utf8(x[valid]), type = "bytes") <= 512L
    valid
  }

  page_value_labels <- function(column, j, selected, text) {
    meta <- list(column = j)
    labels <- attr(column, "labels", exact = TRUE)
    spss <- inherits(column, "haven_labelled_spss")
    discrete <- if (spss) attr(column, "na_values", exact = TRUE)
    bounds <- if (spss) attr(column, "na_range", exact = TRUE)
    if (is.null(labels) && is.null(discrete) && is.null(bounds)) return(NULL)
    if (!typeof(column) %in% c("integer", "double", "character")) return(NULL)
    supported <- function(x) {
      !is.object(x) && is.null(dim(x)) &&
        if (is.character(column)) is.character(x) else typeof(x) %in% c("integer", "double")
    }
    # .subset reads just the stored page values, even for S3 columns.
    raw <- unname(.subset(column, selected))
    if (!is.null(labels)) {
      names <- attr(labels, "names", exact = TRUE)
      if (!supported(labels) || !is.character(names) || is.object(names) ||
          length(names) != length(labels)) {
        meta$truncated <- TRUE
      } else {
        take <- seq_len(min(256L, length(labels)))
        dict <- unname(.subset(labels, take))
        titles <- unname(.subset(names, take))
        codes <- label_codes(dict)
        native <- is.na(dict)
        keep <- label_strings(titles) & nzchar(titles) & label_strings(codes)
        # Without haven there is no safe way to distinguish NA payloads.
        if (is.double(dict) && !isNamespaceLoaded("haven")) keep <- keep & !native
        keep <- which(keep)
        keep <- keep[!duplicated(paste0(native[keep], codes[keep]))]
        if (length(keep) < length(labels)) meta$truncated <- TRUE
        if (length(keep)) {
          meta$entries <- lapply(keep, function(i) {
            entry <- list(code = codes[[i]], label = titles[[i]])
            if (native[[i]]) entry$missing <- TRUE
            entry
          })
          ids <- match(raw, dict[keep], nomatch = 0L)
          # match() coalesces all tagged NAs. Distinguish them from
          # system NA and from the literal string "NA" in text columns.
          if (anyNA(raw)) {
            missing <- which(native[keep])
            ids[is.na(raw)] <- 0L
            if (length(missing)) {
              pos <- match(label_codes(raw[is.na(raw)]), codes[keep[missing]], nomatch = 0L)
              ids[is.na(raw)] <- c(0L, missing)[pos + 1L]
            }
          }
          meta$codes <- I(ids)
        }
      }
    }
    if (!is.null(discrete)) {
      if (supported(discrete) && length(discrete) <= 3L && !anyNA(discrete) &&
          all(label_strings(values <- label_codes(unname(discrete))))) {
        meta$missingValues <- I(values)
      } else meta$truncated <- TRUE
    }
    if (!is.null(bounds)) {
      if (!is.character(column) && supported(bounds) && length(bounds) == 2L &&
          !anyNA(bounds) && bounds[[1L]] <= bounds[[2L]]) {
        meta$missingRange <- I(label_codes(unname(bounds)))
      } else meta$truncated <- TRUE
    }
    if (spss) {
      rows <- unname(which(is.na(text) & !is.na(raw)))
      if (length(rows)) {
        codes <- label_codes(raw[rows])
        valid <- which(label_strings(codes))
        if (length(valid) < length(rows)) meta$truncated <- TRUE
        if (length(valid)) {
          meta$userMissing <- lapply(valid, function(i) list(row = rows[[i]], code = codes[[i]]))
        }
      }
    }
    if (length(meta) > 1L) meta
  }

  # Read reference fields from exactly the same source and row ordinals
  # as the visible window. A pin never supplies an expression or a name
  # for indexing. Missing or changed fields remain dormant.
  native_pin_source <- function(x) {
    if (is.object(x)) native_frame_fields(x) else is.atomic(x) && !isS4(x)
  }

  table_pins <- function(pins, x, layout, width, page_cols, page_rows, raw_budget) {
    if (!is.list(pins) || !is.null(names(pins)) || length(pins) > 32L)
      stop("Invalid pinned columns")
    ids <- vapply(pins, function(pin) {
      if (!is.list(pin) || !is.list(pin[["field"]])) stop("Invalid pinned column")
      index_field(pin[["column"]])
    }, integer(1L))
    if (any(ids < 1L) || anyDuplicated(ids)) stop("Invalid pinned column index")
    capacity <- min(256L, 25000L %/% max(1L, length(page_rows))) - length(page_cols)
    budget <- min(1024^2, raw_budget) - 2L
    extra <- list()
    for (i in seq_along(ids)) {
      if (length(extra) >= capacity || budget <= 0L) break
      j <- ids[[i]]
      if (j > width || j %in% page_cols) next
      expected <- pins[[i]][["field"]]
      # Only accept basic vectors and the explicit built-in classes safe
      # for automatic refresh. Do not invoke getters on off-screen objects.
      field <- if (is.null(layout$matrix_type)) .subset2(x, j)
      if (!is.null(field)) {
        if (isS4(field) || !is.atomic(field) || !is.null(attr(field, "dim", exact = TRUE)) ||
            is.object(attr(field, "names", exact = TRUE))) next
        if (is.object(field) && !refresh_schema(structure(list(field), class = "data.frame",
                                                          row.names = integer()))) next
      } else if (is.object(x) || !is.atomic(x)) next
      header <- table_header(layout, j, field)
      same <- function(key) {
        actual <- header[[key]]
        wanted <- expected[[key]]
        identical(if (is.null(actual)) "" else actual, if (is.null(wanted)) "" else wanted)
      }
      if (nchar(header$name, "bytes") > budget ||
          !all(vapply(c("name", "type", "storage", "label", "format", "timeZone"), same, logical(1L))) ||
          !identical(isTRUE(expected[["ambiguous"]]), isTRUE(header$ambiguous)) ||
          isTRUE(expected[["nested"]]) || index_field(expected[["length"]]) != 0L) next
      item <- tryCatch({
        data <- if (is.null(field)) .subset(x, page_rows, j) else column_rows(field, page_rows)
        text <- unname(cell_text(data))
        if (length(text) == length(page_rows) && sum(nchar(text, "bytes"), na.rm = TRUE) <= budget)
          list(column = j, field = header, values = I(text))
      }, error = function(e) NULL)
      if (is.null(item)) next
      cost <- nchar(encode(item), type = "bytes") + 1L
      if (cost > budget) next
      budget <- budget - cost
      extra[[length(extra) + 1L]] <- item
    }
    if (length(extra)) extra
  }

  table_page <- function(request, x, cacheable = TRUE) {
    check_table(x)
    pin_source <- !is.null(request[["pinColumns"]]) && native_pin_source(x)
    offset <- index_field(request$offset)
    limit <- index_field(request$limit, 100L, 1000L)
    column_offset <- index_field(request$columnOffset)
    column_limit <- index_field(request$columnLimit, 30L, 256L)
    layout <- table_layout(x, ncol(x))
    guarded <- rejected_columns(request, x, layout$fields, layout$ambiguous)
    rejected <- guarded$rejected
    if (length(rejected)) {
      # Removing just one term would silently change a compound condition.
      # Keep the independent free-text search and return a fresh first page.
      request[c("sortColumn", "sortKeys", "descending", "filters")] <- NULL
      offset <- column_offset <- 0L
      index_cache <<- NULL
    } else if (length(guarded$moved)) {
      request <- remap_table_request(request, guarded$moved)
    }
    indices <- table_index(request, x, cacheable)
    source_total <- nrow(x)
    total <- if (is.null(indices)) source_total else length(indices)
    # A table can shrink after the viewer requests a page, e.g. on a new filter.
    offset <- min(offset, total)
    column_offset <- min(column_offset, ncol(x))
    page_rows <- offset + seq_len(min(total - offset, limit))
    if (!is.null(indices)) page_rows <- indices[page_rows]
    page_cols <- column_offset + seq_len(min(ncol(x) - column_offset, column_limit))
    cell_count <- length(page_cols) * length(page_rows)
    if (cell_count > 25000L) stop("Please request a smaller page")
    columns <- values <- nested <- vector("list", length(page_cols))
    exporting <- flag(request[["exportWindow"]])
    annotations <- list()
    verified <- logical(length(page_cols))
    label_budget <- 512L * 1024L - 64L * length(page_cols) - 2L
    for (i in seq_along(page_cols)) {
      j <- page_cols[[i]]
      if (!is.null(layout$matrix_type)) {
        column <- matrix_column(x, j, page_rows)
        selected <- NULL
      } else {
        # Read metadata before slicing, by position even for duplicate names.
        column <- x[[j]]
        selected <- page_rows
      }
      columns[[i]] <- table_header(layout, j, column)
      if (exporting && !is.null(export_read$display[[j]])) {
        values[[i]] <- export_read$display[[j]][page_rows]
      } else if (isTRUE(columns[[i]]$nested)) {
        if (is.null(selected)) selected <- seq_along(page_rows)
        # The explicit parent read may have invoked a self-replacing active
        # getter. Trust the dispatcher's decision from before that read.
        can_drill <- cacheable && !exporting && identical(drill_kind(column), "list")
        # The visible [[ method can reorder or replace a field. Never
        # call it a second time or give a token access to another field.
        verified[i] <- can_drill && identical(drill_kind(x), "data.frame") &&
          j <= object_length(x) && .row_names_info(x, 2L) == source_total &&
          object_length(column) == source_total && drill_same(column, .subset2(x, j))
        nested[[i]] <- list(data = column, rows = selected, canDrill = can_drill, verified = verified[i])
        values[[i]] <- nested_rows(column, selected)
      } else {
        values[[i]] <- cell_text(column_rows(column, selected))
      }
      if (!exporting && !is.null(selected) &&
          inherits(column, c("haven_labelled", "haven_labelled_spss"))) {
        # Reserve a small marker for every remaining column. Once the
        # budget runs out, avoid reading any more dictionaries.
        partial <- list(column = j, truncated = TRUE)
        meta <- partial
        if (label_budget > 0L) {
          meta <- tryCatch({
            entry <- page_value_labels(column, j, selected, values[[i]])
            if (!is.null(entry)) {
              label_budget <- label_budget - nchar(encode(entry), type = "bytes") - 1L
              if (label_budget < 0L) entry <- partial
            }
            entry
          }, error = function(e) partial)
        }
        if (!is.null(meta)) annotations[[length(annotations) + 1L]] <- meta
      }
    }
    # Retain the entire cell for copy, including tabs, newlines and long
    # descriptions. Reject oversized windows instead of silently changing data.
    if (any(lengths(values) != length(page_rows))) stop("Invalid table column length")
    cells <- if (length(values)) unlist(values, use.names = FALSE) else character()
    row_names <- page_row_names(x, page_rows)
    bytes <- sum(nchar(cells, type = "bytes"), na.rm = TRUE) + sum(nchar(row_names, type = "bytes"))
    if (bytes > 8 * 1024^2) stop("Table data exceeds 8 MiB. Please request a smaller page")
    # jsonlite encodes a character matrix as an array of rows, even for one
    # column, without allocating and serializing a separate list per cell.
    rows <- matrix(cells, nrow = length(page_rows), ncol = length(page_cols))
    page <- list(name = request$name, columns = columns, rows = rows, total = total, sourceTotal = source_total, queryVersion = 1L,
                 totalColumns = ncol(x), offset = offset, columnOffset = column_offset)
    # Match session statistics to original rows even across reordered,
    # filtered or horizontally split pages. Labels are not identifiers.
    page$sourceRows <- I(as.integer(page_rows))
    if (length(annotations)) page$valueLabels <- annotations
    if (length(row_names)) page$rowNames <- as.list(row_names)
    if (cacheable && !exporting && (any(verified) || length(drill_roots))) {
      token <- tryCatch(drill_register(request, x, page_cols, page_cols[verified]), error = function(e) NULL)
      # A record read may address a blocked field outside the original
      # window. Match its snapshot without authorizing the field.
      if (any(!vapply(nested, is.null, logical(1L)))) page$drillToken <- token
    }
    page$cellDetails <- page_details(nested, length(page_rows), 8 * 1024^2 - bytes, !is.null(page$drillToken))
    if (!exporting) {
      page$pinVersion <- 1L
      # Recheck after the explicit page read, which may have changed dispatch.
      if (pin_source && !length(rejected) && native_pin_source(x)) {
        details <- sum(vapply(page$cellDetails, function(d) nchar(d$text, "bytes"), numeric(1L)))
        page$pinColumns <- table_pins(request[["pinColumns"]], x, layout, page$totalColumns,
                                      page_cols, page_rows, 8 * 1024^2 - bytes - details)
      }
    }
    page$previewID <- request$previewID
    if (length(rejected)) page$rejectedColumns <- as.list(rejected)
    else if (length(guarded$moved)) page$remappedColumns <- guarded$moved
    page
  }

  # Keep 'loaded' as the attachment flag used by the console and ACP.
  # Merely resolving pkg::fn loads a namespace without attaching its exports.
  package_list <- function() {
    entries <- utils::installed.packages(fields = "Title", noCache = TRUE)
    entries <- entries[!duplicated(entries[, "Package"]), , drop = FALSE]
    attached <- names(attached_packages())
    dependencies <- setdiff(loadedNamespaces(), sub("^package:", "", attached))
    lapply(order(entries[, "Package"]), function(i) {
      name <- unname(entries[i, "Package"])
      list(name = name, version = unname(entries[i, "Version"]),
           loaded = paste0("package:", name) %in% attached,
           namespaceOnly = name %in% dependencies,
           description = unname(entries[i, "Title"]))
    })
  }

  # Versions from the last index that could be read. Not a copy of the full
  # catalog: only packages that were installed at that read are remembered.
  package_index_cache <- NULL

  # Names whose installer failed, or whose library could not be written, on
  # the last upgrade. A retry installs this set again and does not touch a
  # package that already reached its target, or one that is still outdated
  # but was not part of that failure.
  upgrade_failed <- character()
  # Keep the reviewed targets in the session, never in project files. A
  # newer review replaces the previous one and every approval is single use.
  upgrade_review <- NULL
  upgrade_serial <- 0L

  # Same type choice as installation, including the source fallback for "both".
  package_lookup_type <- function() {
    type <- getOption("pkgType", .Platform$pkgType)
    both <- identical(type, "both")
    if (identical(type, "binary") && .Platform$pkgType == "source") {
      stop("Binary packages are not available on this platform")
    }
    if (both || identical(type, "binary")) type <- .Platform$pkgType
    list(type = type, both = both)
  }

  index_file <- function(url) {
    if (!is.character(url) || length(url) != 1L || is.na(url) || !startsWith(url, "file:")) return("")
    # Match utils::available.packages() for file:/dir and file:///dir.
    path <- if (startsWith(url, "file:///")) substring(url, 8L) else substring(url, 6L)
    # file:///C:/repo leaves a slash in front of the drive letter.
    if (.Platform$OS.type == "windows" && grepl("^/[A-Za-z]:", path)) path <- substring(path, 2L)
    if (!nzchar(path)) return("")
    # A local available.packages() prefers the serialized catalog, even
    # when its plain-text counterpart exists with a different timestamp.
    plain <- file.path(path, "PACKAGES")
    serialized <- paste0(plain, ".rds")
    if (file.exists(serialized)) serialized else plain
  }

  index_time <- function(paths) {
    paths <- unique(paths[nzchar(paths) & file.exists(paths)])
    when <- if (length(paths)) max(file.info(paths)$mtime) else Sys.time()
    format(when, "%Y-%m-%dT%H:%M:%SZ", tz = "UTC")
  }

  fetch_available <- function(repos, type, refresh) {
    args <- list(repos = repos, type = type)
    if (refresh) {
      # Only an explicit update check should bypass R's HTTP cache.
      # Older R versions pass unknown options on to download.file().
      supported <- names(formals(utils::available.packages))
      if ("max_repo_cache_age" %in% supported) args$max_repo_cache_age <- 0
      else if ("ignore_repo_cache" %in% supported) args$ignore_repo_cache <- TRUE
    }
    # A failed download may emit a warning and return a zero-row matrix.
    # A successful, genuinely empty repository remains a valid answer.
    warned <- FALSE
    index <- tryCatch(withCallingHandlers(
      do.call(utils::available.packages, args),
      warning = function(w) {
        warned <<- TRUE
        invokeRestart("muffleWarning")
      }), error = function(e) NULL)
    if (!is.matrix(index) || (warned && !nrow(index))) return(NULL)
    index
  }

  read_package_index <- function(repos, type, refresh = FALSE) {
    # R opens local paths directly. Decode their URI escapes exactly once,
    # without changing the path or query of any remote mirror.
    local <- startsWith(repos, "file:")
    repos[local] <- vapply(repos[local], utils::URLdecode, character(1L))
    files <- vapply(utils::contrib.url(repos, type), index_file, character(1L))
    keep <- !nzchar(files) | file.exists(files)
    repos <- repos[keep]
    files <- files[keep]
    if (!length(repos)) stop("Cannot read the package index")
    index <- fetch_available(repos, type, refresh)
    if (is.null(index) && length(repos) > 1L) {
      # A corrupt local PACKAGES.rds aborts even a combined request.
      # Isolate it only on failure, then let R apply its normal duplicate
      # and platform filters to the usable mirrors in their original order.
      readable <- vapply(repos, function(repo) !is.null(fetch_available(repo, type, refresh)), logical(1L))
      repos <- repos[readable]
      files <- files[readable]
      if (length(repos)) index <- fetch_available(repos, type, refresh)
    }
    if (is.null(index)) stop("Cannot read the package index")
    list(index = index, files = files)
  }

  read_available <- function(repos, type) read_package_index(repos, type)$index

  available_versions <- function(index, wanted) {
    if (!length(wanted) || !nrow(index) || !"Version" %in% colnames(index)) return(character())
    found <- intersect(wanted, rownames(index))
    if (!length(found)) return(character())
    stats::setNames(unname(index[found, "Version"]), found)
  }

  installed_records <- function() {
    entries <- utils::installed.packages(fields = "Title", noCache = TRUE)
    if (!nrow(entries)) return(entries)
    entries[!duplicated(entries[, "Package"]), , drop = FALSE]
  }

  package_updates_from <- function(installed, versions) {
    if (!nrow(installed) || !length(versions)) return(list())
    attached <- names(attached_packages())
    dependencies <- setdiff(loadedNamespaces(), sub("^package:", "", attached))
    updates <- list()
    for (i in seq_len(nrow(installed))) {
      name <- unname(installed[i, "Package"])
      # A missing name on an atomic vector is an error in current R, not NULL.
      if (!is.character(name) || length(name) != 1L || is.na(name) || !name %in% names(versions)) next
      available <- unname(versions[[name]])
      if (length(available) != 1L || is.na(available)) next
      current <- unname(installed[i, "Version"])
      newer <- tryCatch(package_version(current) < package_version(available), error = function(e) FALSE)
      if (!isTRUE(newer)) next
      update <- list(name = name, version = current, available = unname(available),
                     loaded = paste0("package:", name) %in% attached)
      if (name %in% dependencies) update$namespaceOnly <- TRUE
      updates[[length(updates) + 1L]] <- update
    }
    if (!length(updates)) return(list())
    updates[order(vapply(updates, `[[`, character(1L), "name"))]
  }

  # A failed refresh must not erase the previous time or pretend the index
  # is empty. Recompare that index with the packages installed now.
  publish_stale_index <- function() {
    reply$packageIndexError <<- "Cannot read the package index"
    if (is.null(package_index_cache)) return(invisible(NULL))
    reply$packageIndexTime <<- package_index_cache$time
    reply$packageIndexStale <<- TRUE
    reply$updates <<- package_updates_from(installed_records(), package_index_cache$versions)
  }

  package_updates <- function(request) {
    repos <- getOption("repos")
    if ("repositories" %in% names(request)) {
      selected <- package_repositories(request[["repositories"]])
      old <- options(repos = selected, renv.config.repos.override = selected)
      on.exit(options(old), add = TRUE)
      repos <- selected
    }
    if (!is.character(repos) || !length(repos) || anyNA(repos) || any(!nzchar(repos))) {
      stop("Set a package repository before checking updates")
    }
    repos[repos == "@CRAN@"] <- "https://cloud.r-project.org"
    kind <- package_lookup_type()
    installed <- installed_records()
    installed_names <- if (nrow(installed)) unname(installed[, "Package"]) else character()
    index <- tryCatch({
      primary <- read_package_index(repos, kind$type, refresh = TRUE)
      versions <- available_versions(primary$index, installed_names)
      files <- primary$files
      if (kind$both) {
        known <- if (length(versions)) names(versions) else character()
        missing <- setdiff(installed_names, known)
        # Match installation: consult source only for names absent from the
        # platform index, and only when pkgType is "both".
        if (length(missing)) {
          source <- read_package_index(repos, "source", refresh = TRUE)
          extra <- available_versions(source$index, missing)
          if (length(extra)) {
            versions <- if (length(versions)) c(versions, extra) else extra
            files <- c(files, source$files)
          }
        }
      }
      list(versions = versions, time = index_time(files))
    }, error = function(e) e)
    if (inherits(index, "error")) {
      publish_stale_index()
      return(invisible(NULL))
    }
    package_index_cache <<- index
    reply$packageIndexTime <<- index$time
    reply$updates <<- package_updates_from(installed, index$versions)
  }

  repository_ipv4 <- function(host) {
    octets <- strsplit(host, ".", fixed = TRUE)[[1L]]
    length(octets) == 4L && !endsWith(host, ".") &&
      all(grepl("^(0|[1-9][0-9]{0,2})$", octets)) && all(as.integer(octets) <= 255L)
  }

  repository_host <- function(host) {
    if (startsWith(host, "[")) {
      # A bracketed IPv6 literal can omit one run of zeroes and finish
      # with a dotted IPv4 address. Zone identifiers are not URL hosts.
      address <- substr(host, 2L, nchar(host) - 1L)
      if (grepl(".", address, fixed = TRUE)) {
        tail <- sub("^.*:", "", address)
        if (!repository_ipv4(tail)) return(FALSE)
        address <- paste0(substr(address, 1L, nchar(address) - nchar(tail)), "0:0")
      }
      if (grepl(":::|^:[^:]|[^:]:$", address) ||
          length(gregexpr("::", address, fixed = TRUE)[[1L]]) > 1L) return(FALSE)
      parts <- strsplit(address, ":", fixed = TRUE)[[1L]]
      groups <- sum(nzchar(parts))
      if (any(nchar(parts) > 4L)) return(FALSE)
      return(if (grepl("::", address, fixed = TRUE)) groups < 8L else groups == 8L)
    }
    if (grepl("^[0-9.]+$", host)) return(repository_ipv4(host))
    host <- sub("\\.$", "", host)
    labels <- strsplit(host, ".", fixed = TRUE)[[1L]]
    nchar(host) <= 253L && !endsWith(host, ".") &&
      all(grepl("^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$", labels))
  }

  repository_url <- function(url) {
    if (!is.character(url) || length(url) != 1L || is.na(url) || nchar(url, "bytes") > 2048L ||
        grepl("[\\p{Z}\\p{Cc}?#<>\"{}|^\\x60\\\\]|%(?![0-9A-Fa-f]{2})|%([01].|7[Ff]|5[Cc])", url, perl = TRUE)) {
      return(FALSE)
    }
    parts <- regmatches(url, regexec("^https://(\\[[0-9a-fA-F:.]+\\]|[A-Za-z0-9.-]+)(:([0-9]{1,5}))?(/.*)?$", url))[[1L]]
    if (!length(parts) || !repository_host(parts[2L])) return(FALSE)
    # Validate one decoded path, including any escaped separators. Pass
    # the original URL through to R so valid escapes keep their meaning.
    path <- utils::URLdecode(parts[5L])
    if (!validUTF8(path) || grepl("[\\p{Cc}?#]", path, perl = TRUE) ||
        any(strsplit(path, "/", fixed = TRUE)[[1L]] %in% c(".", ".."))) return(FALSE)
    !nzchar(parts[4L]) || (as.integer(parts[4L]) >= 1L && as.integer(parts[4L]) <= 65535L)
  }

  package_repositories <- function(urls) {
    if (!is.list(urls) || !is.null(names(urls)) || !length(urls) || length(urls) > 12L ||
        !all(vapply(urls, repository_url, logical(1L)))) {
      stop("Expected 1 to 12 HTTPS package repositories without credentials, query or fragment")
    }
    repos <- unlist(urls, use.names = FALSE)
    keys <- "CRAN"
    if (length(repos) > 1L) keys <- c(keys, paste0("OpenIDE", seq_len(length(repos) - 1L)))
    names(repos) <- keys
    repos
  }

  package_action <- function(action, name, request) {
    if ("names" %in% names(request)) {
      items <- request[["names"]]
      if (action != "install" || nzchar(name) || !is.list(items) || !is.null(names(items)) ||
          !length(items) || length(items) > 100L) stop("Expected 1 to 100 package names for installation")
      name <- unique(vapply(items, text_field, character(1L), required = TRUE))
    }
    if (any(!grepl("^[A-Za-z][A-Za-z0-9.]*$", name) | endsWith(name, "."))) {
      stop("Invalid package name")
    }
    if ("repositories" %in% names(request)) {
      if (!action %in% c("install", "update")) stop("Unexpected package repositories")
      selected <- package_repositories(request[["repositories"]])
      # renv::update() consults repos before calling install(), which can
      # separately override those URLs. Scope both to this one operation.
      old <- options(repos = selected, renv.config.repos.override = selected)
      on.exit(options(old), add = TRUE)
    }
    if (action == "load") {
      target <- paste0("package:", name)
      if (target %in% search() && !target %in% names(attached_packages())) {
        stop("Cannot attach ", name, ": another environment already uses ", target)
      }
      library(name, character.only = TRUE)
      if (!target %in% names(attached_packages())) stop("Package was not attached: ", name)
      return(invisible(NULL))
    }
    loaded <- intersect(name, loadedNamespaces())
    if (length(loaded)) {
      stop("Restart R before changing a loaded package (", paste(loaded, collapse = ", "),
           "). You can also update these packages in a separate R session before loading them.")
    }
    if ("renv" %in% loadedNamespaces() && !is.null(renv::project())) {
      # renv can resolve archive-like names as local paths. This UI only
      # authorizes repository installs, including after a console setwd().
      if (action %in% c("install", "update") &&
          (any(grepl("\\.(zip|tgz|tar\\.gz)$", name, ignore.case = TRUE)) ||
           any(file.exists(name)) || any(file.exists(file.path(project, name))))) {
        stop("Ambiguous local package path. Choose a repository package name.")
      }
      lib <- project_library()
      switch(action,
        install = renv::install(name, project = project, library = lib, prompt = FALSE),
        update = renv::update(name, project = project, library = lib, prompt = FALSE),
        remove = renv::remove(name, project = project, library = lib)
      )
      return(invisible(NULL))
    }
    if (has_renv() && !identical(name, "renv")) stop("Activate the project's renv library first")
    library_paths <- strsplit(Sys.getenv("R_LIBS_USER"), .Platform$path.sep, fixed = TRUE)[[1L]]
    if (!length(library_paths)) stop("Set R_LIBS_USER to a writable package library")
    lib <- path.expand(library_paths[1L])
    if (!dir.exists(lib)) dir.create(lib, recursive = TRUE)
    if (!dir.exists(lib) || file.access(lib, 2L) != 0L) stop("Cannot write to ", lib)
    .libPaths(c(lib, .libPaths()))
    if (action == "remove") {
      if (!length(find.package(name, lib.loc = lib, quiet = TRUE))) {
        stop("Package is not installed in the user library")
      }
      utils::remove.packages(name, lib = lib)
      if (length(find.package(name, lib.loc = lib, quiet = TRUE))) stop("Package removal failed")
      return(invisible(NULL))
    }
    repos <- getOption("repos")
    repos[repos == "@CRAN@"] <- "https://cloud.r-project.org"
    # With pkgType="both", available.packages() defaults to the source
    # index but install.packages(available=...) switches to the platform
    # binary type. Pass a matching type and index to every installation.
    type <- getOption("pkgType", .Platform$pkgType)
    both <- identical(type, "both")
    if (identical(type, "binary") && .Platform$pkgType == "source") {
      stop("Binary packages are not available on this platform")
    }
    if (both || identical(type, "binary")) type <- .Platform$pkgType
    available <- read_available(repos, type)
    missing <- setdiff(name, rownames(available))
    # Preflight the entire selection before changing the library. A mirror
    # can publish a new package for source before building its binaries.
    if (length(missing)) {
      if (!both || type == "source") stop("Package unavailable in the selected repositories")
      source <- read_available(repos, "source")
      if (!all(missing %in% rownames(source))) stop("Package unavailable in the selected repositories")
    }
    install <- function(packages, type, index) {
      if (!length(packages)) return()
      target <- package_version(index[packages, "Version"])
      if (action == "update" && utils::packageVersion(packages) >= target) return()
      utils::install.packages(packages, lib = lib, repos = repos, available = index, type = type)
      for (i in seq_along(packages)) {
        if (utils::packageVersion(packages[i], lib.loc = lib) < target[i]) stop("Package installation failed")
      }
    }
    install(setdiff(name, missing), type, available)
    if (length(missing)) install(missing, "source", source)
  }

  upgrade_names <- function(request, retry) {
    if (retry) {
      if ("names" %in% names(request) || nzchar(text_field(request[["name"]]))) {
        stop("Retry only the packages that failed the last upgrade")
      }
      selected <- upgrade_failed
    } else if ("names" %in% names(request)) {
      items <- request[["names"]]
      if (nzchar(text_field(request[["name"]])) || !is.list(items) || !is.null(names(items)) ||
          !length(items) || length(items) > 100L) {
        stop("Expected 1 to 100 package names for upgrade")
      }
      selected <- unique(vapply(items, text_field, character(1L), required = TRUE))
    } else {
      selected <- text_field(request[["name"]], required = TRUE)
    }
    if (length(selected) && any(!grepl("^[A-Za-z][A-Za-z0-9.]*$", selected) | endsWith(selected, "."))) {
      stop("Invalid package name")
    }
    selected
  }

  # A plan must not create the library. A missing directory is still a future
  # write when its parent can be written; an upgrade creates it and only then
  # treats the directory itself as the write target.
  upgrade_library <- function(selected, create) {
    active <- "renv" %in% loadedNamespaces() && !is.null(renv::project())
    if (active) {
      # renv can resolve archive-like names as local paths. This operation
      # only authorizes repository installs, including after a console setwd().
      if (any(grepl("\\.(zip|tgz|tar\\.gz)$", selected, ignore.case = TRUE)) ||
          any(file.exists(selected)) || any(file.exists(file.path(project, selected)))) {
        stop("Ambiguous local package path. Choose a repository package name.")
      }
      lib <- project_library()
    } else if (has_renv() && !identical(selected, "renv")) {
      stop("Activate the project's renv library first")
    } else {
      library_paths <- strsplit(Sys.getenv("R_LIBS_USER"), .Platform$path.sep, fixed = TRUE)[[1L]]
      if (!length(library_paths)) stop("Set R_LIBS_USER to a writable package library")
      lib <- path.expand(library_paths[[1L]])
      # normalizePath(mustWork = FALSE) can leave a missing directory
      # relative. Bind even future writes to the reviewed parent directory.
      if (!dir.exists(lib) && dir.exists(dirname(lib))) {
        lib <- file.path(normalizePath(dirname(lib), mustWork = TRUE), basename(lib))
      }
      if (create && !dir.exists(lib)) dir.create(lib, recursive = TRUE)
    }
    if (dir.exists(lib)) {
      writable <- isTRUE(file.access(lib, 2L) == 0L)
    } else if (!create) {
      parent <- dirname(lib)
      writable <- dir.exists(parent) && isTRUE(file.access(parent, 2L) == 0L)
    } else {
      writable <- FALSE
    }
    list(path = lib, shown = normalizePath(lib, winslash = "/", mustWork = FALSE),
         writable = writable, active = active)
  }

  catalog_entries <- function(index, wanted, type, repos) {
    found <- list()
    if (!length(wanted) || !is.matrix(index) || !nrow(index) || !"Version" %in% colnames(index)) return(found)
    urls <- utils::contrib.url(repos, type)
    fallback <- if (length(urls)) unname(urls[[1L]]) else ""
    for (name in intersect(wanted, rownames(index))) {
      version <- unname(index[name, "Version"])
      if (length(version) != 1L || is.na(version) || !nzchar(version)) next
      origin <- fallback
      if ("Repository" %in% colnames(index)) {
        recorded <- unname(index[name, "Repository"])
        if (length(recorded) == 1L && !is.na(recorded) && nzchar(recorded)) origin <- recorded
      }
      metadata <- function(key) {
        if (!key %in% colnames(index)) return("")
        value <- unname(index[name, key])
        if (is.na(value)) "" else value
      }
      found[[name]] <- list(version = version, repository = origin, type = type,
                            file = metadata("File"), checksum = metadata("MD5sum"))
    }
    found
  }

  # Same type choice as an update check: the platform index first, and the
  # source index only for names it does not list when pkgType is "both".
  package_catalog <- function(repos, wanted, refresh = FALSE) {
    kind <- package_lookup_type()
    indexes <- list()
    primary <- read_package_index(repos, kind$type, refresh)$index
    indexes[[kind$type]] <- primary
    entries <- catalog_entries(primary, wanted, kind$type, repos)
    if (isTRUE(kind$both)) {
      missing <- setdiff(wanted, names(entries))
      if (length(missing)) {
        source_index <- read_package_index(repos, "source", refresh)$index
        indexes[["source"]] <- source_index
        entries <- c(entries, catalog_entries(source_index, missing, "source", repos))
      }
    }
    list(entries = entries, indexes = indexes)
  }

  upgrade_result <- function(name, version, available, repository, library, status, error) {
    item <- list(name = name, version = version, available = available,
                 repository = repository, library = library, status = status)
    if (nzchar(error)) item$error <- error
    item
  }

  # The index that supplied the reviewed version also determines the
  # artifact location. A custom File field cannot substitute another file.
  upgrade_source <- function(name, entry, repos) {
    urls <- repos
    local <- startsWith(urls, "file:")
    urls[local] <- vapply(urls[local], utils::URLdecode, character(1L))
    at <- match(entry$repository, utils::contrib.url(urls, entry$type))
    if (is.na(at) || (!local[[at]] && !repository_url(unname(repos[[at]])))) {
      stop("Cannot verify the package source. Select an HTTPS repository or a local package directory.")
    }
    source <- repos[at]
    if (is.null(names(source)) || !nzchar(names(source))) names(source) <- "CRAN"
    extension <- if (identical(entry$type, "source")) ".tar.gz" else if (startsWith(entry$type, "mac.binary")) {
      ".tgz"
    } else if (identical(entry$type, "win.binary")) ".zip" else stop("Unsupported package type")
    filename <- paste0(name, "_", entry$version, extension)
    if (!grepl("^[0-9]+([.-][0-9]+)+$", entry$version) ||
        (nzchar(entry$file) && !identical(entry$file, filename))) {
      stop("Cannot verify the package filename. Review this repository in the R console.")
    }
    list(repos = source, filename = filename, local = local[[at]])
  }

  # Copy into a private directory before reading DESCRIPTION. A local
  # repository can change between inspection and installation too.
  upgrade_archive <- function(name, entry, source, directory, active) {
    path <- file.path(directory, source$filename)
    if (source$local) {
      original <- file.path(dirname(index_file(entry$repository)), source$filename)
      if (!utils::file_test("-f", original) || !file.copy(original, path)) stop("Package archive unavailable in the reviewed repository")
    } else {
      url <- paste0(entry$repository, "/", source$filename)
      if (utils::download.file(url, path, mode = "wb", quiet = TRUE) != 0L) stop("Package download failed")
    }
    if (nzchar(entry$checksum) && !identical(tolower(entry$checksum), unname(tools::md5sum(path)))) {
      stop("The package archive no longer matches the repository index")
    }
    zipped <- identical(entry$type, "win.binary")
    members <- if (zipped) utils::unzip(path, list = TRUE)$Name else
      utils::untar(path, list = TRUE, tar = "internal")
    files <- sub("^\\./", "", members)
    description <- paste0(name, "/DESCRIPTION")
    if (!length(files) || anyNA(files) || sum(files == description) != 1L ||
        any(!startsWith(files, paste0(name, "/")) & files != name) ||
        any(grepl("(^|/)\\.\\.(/|$)|\\\\", files))) {
      stop("Package archive does not match the reviewed package")
    }
    selected <- members[files == description]
    if (zipped) utils::unzip(path, files = selected, exdir = directory) else
      utils::untar(path, files = selected, exdir = directory, tar = "internal")
    target <- file.path(directory, description)
    if (isTRUE(nzchar(Sys.readlink(target), keepNA = TRUE)) || !utils::file_test("-f", target)) stop("Cannot verify the package description")
    fields <- read.dcf(target, fields = c("Package", "Version", "biocViews"))
    if (nrow(fields) != 1L || !identical(unname(fields[1L, "Package"]), name) ||
        !identical(unname(fields[1L, "Version"]), entry$version)) {
      stop("Package archive does not match the reviewed name and version")
    }
    # renv always adds BiocVersion and the Bioconductor manager for this
    # field. They are outside the reviewed selection.
    if (active && !is.na(fields[1L, "biocViews"])) {
      stop("Use the project console to review and install Bioconductor dependencies.")
    }
    path
  }

  upgrade_renv_supported <- function(lib) {
    root <- sub("/+$", "", normalizePath(project, winslash = "/", mustWork = TRUE))
    package_version(getNamespaceVersion("renv")) >= "1.1.2" &&
      identical(project_library(), lib) &&
      startsWith(normalizePath(lib, winslash = "/", mustWork = TRUE), paste0(root, "/"))
  }

  upgrade_renv <- function(name, entry, source, path, lib) {
    # renv::update(name) can consult a cached record, the installed remote
    # or a different mirror. Install only the verified archive and preserve
    # the repository metadata, never a reference to its temporary path.
    if (!upgrade_renv_supported(lib)) {
      stop("Use renv 1.1.2 or later with this project's own library, or update in its R console.")
    }
    old <- options(repos = source$repos, renv.config.repos.override = source$repos,
                   renv.config.pak.enabled = FALSE, renv.config.cache.enabled = FALSE,
                   renv.config.install.remotes = FALSE)
    on.exit(options(old), add = TRUE)
    if (!isFALSE(renv::config$pak.enabled()) || !isFALSE(renv::config$cache.enabled()) ||
        !isFALSE(renv::config$install.remotes())) {
      stop("This renv configuration cannot install a verified archive. Use renv::install() in the project console.")
    }
    record <- list(Package = name, Version = entry$version, Source = "Repository",
                   Repository = names(source$repos)[[1L]], Path = path,
                   RemoteType = "standard", RemotePkgRef = name, RemoteRef = name,
                   RemoteRepos = unname(source$repos[[1L]]), RemoteReposName = names(source$repos)[[1L]],
                   RemotePkgPlatform = if (entry$type == "source") "source" else R.version$platform,
                   RemoteSha = entry$version)
    # renv 1.1.2 expands FALSE to NULL, which falls back to the project's
    # default dependency fields. An empty field name cannot match a DCF
    # entry, so missing dependencies fail without installing other packages.
    renv::install(list(record), project = project, library = lib, repos = source$repos,
                  type = entry$type, dependencies = "", rebuild = TRUE, prompt = FALSE, lock = FALSE)
  }

  upgrade_one <- function(name, entry, lib, repos, indexes, active, guarded) {
    index <- indexes[[entry$type]]
    if (is.null(index)) stop("Package unavailable in the selected repositories")
    target <- package_version(entry$version)
    if (active || guarded) {
      source <- upgrade_source(name, entry, repos)
      directory <- tempfile("package-", output_dir)
      if (!dir.create(directory, mode = "0700")) stop("Cannot prepare the package download")
      on.exit(unlink(directory, recursive = TRUE, force = TRUE), add = TRUE)
      path <- upgrade_archive(name, entry, source, directory, active)
      if (active) {
        upgrade_renv(name, entry, source, path, lib)
      } else {
        utils::install.packages(path, lib = lib, repos = NULL, type = entry$type, dependencies = FALSE)
      }
    } else {
      utils::install.packages(name, lib = lib, repos = repos, available = index, type = entry$type)
    }
    if (utils::packageVersion(name, lib.loc = lib) != target) stop("Installed version differs from the reviewed version")
  }

  # plan lists the installed version, the index version, the repository and
  # the library before any write. One installer failure does not discard a
  # package that already succeeded, and does not stop the rest of the batch.
  package_upgrade <- function(request) {
    planning <- flag(request[["plan"]])
    retry <- flag(request[["retryFailed"]])
    if (planning && retry) stop("A package upgrade plan cannot retry a previous failure")
    selected <- upgrade_names(request, retry)
    guarded <- "upgradePlan" %in% names(request)
    changed <- function() {
      reply$errorCode <<- "upgradePlanChanged"
      stop("The package plan changed. Review the versions, repositories and library again.")
    }
    approved <- NULL
    if (guarded) {
      id <- request[["upgradePlan"]]
      if (planning || is.null(upgrade_review) || !is.numeric(id) || length(id) != 1L ||
          !is.finite(id) || id != upgrade_serial) changed()
      approved <- upgrade_review
      upgrade_review <<- NULL
      if (!identical(selected, approved$selected)) changed()
    } else {
      upgrade_review <<- NULL
    }
    if (!length(selected)) {
      reply$upgrades <<- list()
      return(invisible(NULL))
    }
    if ("repositories" %in% names(request)) {
      chosen <- package_repositories(request[["repositories"]])
      old <- options(repos = chosen, renv.config.repos.override = chosen)
      on.exit(options(old), add = TRUE)
    }
    destination <- upgrade_library(selected, create = !planning && !guarded)
    repos <- getOption("repos")
    repos[repos == "@CRAN@"] <- "https://cloud.r-project.org"
    if (!is.character(repos) || !length(repos) || anyNA(repos) || any(!nzchar(repos))) {
      stop("Set a package repository before checking updates")
    }
    # Pin a file:relative repository to its real directory. A console
    # setwd() or a retargeted symlink must invalidate the review.
    for (i in which(startsWith(repos, "file:"))) {
      path <- dirname(index_file(utils::URLdecode(repos[[i]])))
      if (dir.exists(path)) {
        absolute <- normalizePath(path, winslash = "/", mustWork = TRUE)
        if (!startsWith(absolute, "/")) absolute <- paste0("/", absolute)
        repos[[i]] <- paste0("file://", utils::URLencode(absolute, repeated = TRUE))
      }
    }
    installed <- installed_records()
    installed_names <- if (nrow(installed)) unname(installed[, "Package"]) else character()
    needed <- intersect(selected, installed_names)
    if (guarded && (!identical(repos, approved$repos) || !identical(destination, approved$destination))) changed()
    catalog <- if (length(needed)) {
      package_catalog(repos, needed, refresh = planning || guarded)
    } else list(entries = list(), indexes = list())
    loaded_names <- loadedNamespaces()
    renv_supported <- !destination$active || upgrade_renv_supported(destination$path)
    results <- vector("list", length(selected))
    for (i in seq_along(selected)) {
      name <- selected[[i]]
      version <- ""
      hit <- match(name, installed_names)
      if (!is.na(hit)) {
        recorded <- unname(installed[hit, "Version"])
        if (length(recorded) == 1L && !is.na(recorded) && nzchar(recorded)) version <- recorded
      }
      entry <- catalog$entries[[name]]
      available <- if (is.null(entry)) "" else entry$version
      repository <- if (is.null(entry)) "" else entry$repository
      status <- "planned"
      error <- ""
      if (!nzchar(version)) {
        status <- "missing"
        error <- "Package is not installed"
      } else if (is.null(entry)) {
        status <- "unavailable"
        error <- "Package unavailable in the selected repositories"
      } else if (!isTRUE(tryCatch(package_version(version) < package_version(entry$version),
                                  error = function(e) FALSE))) {
        status <- "current"
      } else if (name %in% loaded_names) {
        status <- "restart"
        error <- paste0("Restart R before changing a loaded package (", name,
                        "). You can also update these packages in a separate R session before loading them.")
      } else if (!destination$writable) {
        status <- "read-only"
        error <- paste0("Cannot write to ", destination$shown)
      } else if (!renv_supported) {
        status <- "unsupported-renv"
        error <- "Use renv 1.1.2 or later with this project's own library, or update in its R console."
      } else if (planning || guarded || destination$active) {
        problem <- tryCatch({ upgrade_source(name, entry, repos); NULL }, error = conditionMessage)
        if (!is.null(problem)) {
          status <- "unsupported-source"
          error <- problem
        }
      }
      results[[i]] <- upgrade_result(name, version, available, repository, destination$shown, status, error)
    }
    # Recompute the complete plan before creating the library or letting
    # any installer run. Never apply a partially changed selection.
    review <- list(selected = selected, repos = repos, destination = destination,
                   entries = catalog$entries, results = results)
    if (planning) {
      upgrade_serial <<- upgrade_serial + 1L
      upgrade_review <<- review
      reply$upgradePlan <<- upgrade_serial
      reply$upgrades <<- results
      return(invisible(NULL))
    }
    if (guarded) {
      if (!identical(approved, review)) changed()
      if (any(vapply(results, function(item) item$status == "planned", logical(1L)))) {
        destination <- upgrade_library(selected, create = TRUE)
        if (!destination$writable || !identical(destination$shown, approved$destination$shown)) changed()
      }
    }
    if (destination$writable && !destination$active) .libPaths(c(destination$path, .libPaths()))
    failed <- character()
    for (i in seq_along(results)) {
      item <- results[[i]]
      if (item$status == "planned") {
        outcome <- tryCatch(
          upgrade_one(item$name, catalog$entries[[item$name]], destination$path, repos, catalog$indexes, destination$active, guarded),
          error = function(e) e)
        if (inherits(outcome, "error")) {
          item$status <- "failed"
          item$error <- conditionMessage(outcome)
        } else {
          item$status <- "upgraded"
        }
        results[[i]] <- item
      }
      if (item$status %in% c("failed", "read-only")) failed <- c(failed, item$name)
    }
    upgrade_failed <<- failed
    reply$upgrades <<- results
  }

  # Search results and package indexes share a line format. The client can
  # follow a link using the qualified topic without interpreting R code.
  topic_index <- function(packages, topics, titles) {
    if (!length(topics)) return("")
    lines <- paste0(packages, "::", topics, "\t", gsub("[\t\r\n]+", " ", titles))
    lines <- utils::head(unique(lines), 5000L)
    paste(lines[cumsum(nchar(lines, "bytes") + 1) <= 1024^2], collapse = "\n")
  }

  help_page <- function(kind, package = "", topic = "") {
    list(kind = kind, package = package, topic = topic, title = topic, version = "",
         description = "", sections = list(), links = list())
  }

  # Structured help is optional. Do not lose an otherwise readable page to
  # unusual Rd, missing metadata, encoding errors or an oversized document.
  publish_help <- function(text, document) {
    reply$document <<- tryCatch({
      if (nchar(encode(document), "bytes") <= 2 * 1024^2) document
    }, error = function(e) NULL)
    text
  }

  search_results <- function(search) {
    hits <- search$matches
    text <- topic_index(hits[, "Package"], hits[, "Topic"], hits[, "Title"])
    publish_help(text, help_page("search", topic = search$pattern))
  }

  valid_help_package <- function(name) {
    grepl("^[A-Za-z][A-Za-z0-9.]*$", name) && !endsWith(name, ".")
  }

  # Read installed help aliases only. An unqualified link can belong to a
  # different package (e.g. base::mean links to stats::weighted.mean).
  help_links <- function(rd, package) {
    refs <- list()
    visit <- function(node) {
      if (!is.list(node) || length(refs) >= 128L) return()
      tag <- attr(node, "Rd_tag")
      if (isTRUE(tag %in% c("\\link", "\\linkS4class"))) {
        label <- trimws(paste(unlist(node, use.names = FALSE), collapse = ""))
        option <- attr(node, "Rd_option")
        pkg <- ""
        topic <- label
        if (length(option)) {
          if (startsWith(option, "=")) {
            topic <- substring(option, 2L)
          } else {
            pkg <- sub(":.*$", "", option)
            if (!valid_help_package(pkg)) return()
            if (grepl(":", option, fixed = TRUE)) topic <- sub("^[^:]+:", "", option)
          }
        }
        if (tag == "\\linkS4class") topic <- paste0(topic, "-class")
        if (nzchar(topic) && nchar(topic, "bytes") <= 512L) {
          refs[[length(refs) + 1L]] <<- list(package = pkg, topic = topic, title = label)
        }
      } else {
        for (child in node) visit(child)
      }
    }
    visit(rd)
    if (!length(refs)) return(list())
    packages <- vapply(refs, "[[", "", "package")
    topics <- vapply(refs, "[[", "", "topic")
    pending <- seq_along(refs)
    # Scan each package index at most once per page, even on link-heavy Rd.
    for (pkg in unique(c(package, loadedNamespaces(), packages))) {
      if (!length(pending)) break
      if (!nzchar(pkg)) next
      requested <- pending[packages[pending] %in% c("", pkg)]
      if (!length(requested)) next
      aliases <- tryCatch(readRDS(file.path(find.package(pkg), "help", "aliases.rds")),
                          error = function(e) NULL)
      matches <- requested[topics[requested] %in% names(aliases)]
      for (i in matches) refs[[i]]$package <- pkg
      pending <- setdiff(pending, matches)
    }
    unique(refs[setdiff(seq_along(refs), pending)])
  }

  # Render fragments with R's own formatter so code, paragraphs and nested
  # lists keep their layout. Do not evaluate render-time \Sexpr directives.
  help_fragment <- function(nodes) {
    utils::capture.output(tools::Rd2txt(
      structure(nodes, class = "Rd"), fragment = TRUE, stages = character(),
      options = list(underline_titles = FALSE, sectionIndent = 0, sectionExtra = 0)))
  }

  help_arguments <- function(node) {
    items <- list()
    for (entry in node) {
      tag <- attr(entry, "Rd_tag")
      if (identical(tag, "COMMENT") || (is.character(entry) && !nzchar(trimws(entry)))) next
      # Keep the formatted section intact if a list also contains prose.
      if (!identical(tag, "\\item") || length(entry) != 2L || length(items) >= 128L) return(list())
      name <- trimws(paste(help_fragment(entry[[1L]]), collapse = " "))
      text <- trimws(paste(help_fragment(entry[[2L]]), collapse = "\n"))
      if (!nzchar(name)) return(list())
      items[[length(items) + 1L]] <- list(name = name, text = text)
    }
    items
  }

  help_topic <- function(files, rd) {
    directory <- dirname(dirname(files[[1L]]))
    package <- basename(directory)
    topic <- attr(files, "topic")
    if (!length(topic)) topic <- basename(files[[1L]])
    page <- help_page("topic", package, topic)
    page$version <- utils::packageDescription(package, lib.loc = dirname(directory), fields = "Version")
    for (node in rd) {
      kind <- tolower(sub("^\\\\", "", attr(node, "Rd_tag")))
      if (!kind %in% c("title", "description", "usage", "arguments", "value", "details", "section",
                       "references", "examples", "seealso", "format", "source", "note", "author")) next
      lines <- help_fragment(list(node))
      if (!length(lines)) next
      text <- trimws(paste(lines[-1L], collapse = "\n"))
      if (!nzchar(text)) next
      if (kind %in% c("title", "description")) {
        page[[kind]] <- text
      } else {
        title <- sub(":$", "", trimws(lines[1L]))
        items <- if (kind == "arguments") help_arguments(node) else list()
        if (length(items)) text <- ""
        section <- list(kind = kind, title = title, text = text, items = items)
        page$sections[[length(page$sections) + 1L]] <- section
      }
    }
    page$links <- tryCatch(help_links(rd, package), error = function(e) list())
    page
  }

  # One alias can resolve to a different file in each package. The installed
  # Rd index supplies the title; rendering a file would also show its examples.
  help_choice_titles <- function(files) {
    directories <- dirname(dirname(files))
    titles <- character(length(files))
    for (directory in unique(directories)) {
      index <- tryCatch(readRDS(file.path(directory, "Meta", "Rd.rds")), error = function(e) NULL)
      rows <- which(directories == directory)
      if (!is.data.frame(index) || is.null(index$Title)) next
      fileNames <- basename(files[rows])
      hit <- match(paste0(fileNames, ".Rd"), index$File)
      missed <- is.na(hit)
      if (any(missed)) hit[missed] <- match(fileNames[missed], index$Name)
      found <- !is.na(hit)
      picked <- as.character(index$Title[hit[found]])
      picked[!nzchar(picked) | is.na(picked)] <- ""
      titles[rows[found]] <- picked
    }
    titles
  }

  help_choices <- function(files) {
    paths <- as.character(files)
    topic <- attr(files, "topic")
    packages <- basename(dirname(dirname(paths)))
    topics <- if (length(topic) == 1L && is.character(topic) && nzchar(topic)) {
      rep(topic, length(paths))
    } else basename(paths)
    titles <- help_choice_titles(paths)
    blank <- !nzchar(titles)
    titles[blank] <- topics[blank]
    label <- if (length(topic) == 1L && is.character(topic)) topic else ""
    publish_help(topic_index(packages, topics, titles), help_page("search", topic = label))
  }

  help_text <- function(files) {
    if (!length(files)) stop("No documentation found")
    if (length(files) > 1L) return(help_choices(files))
    rd <- utils:::.getHelpFile(files[1L])
    lines <- utils::capture.output(tools::Rd2txt(rd, stages = character(), options = list(underline_titles = FALSE)))
    keep <- cumsum(nchar(lines, "bytes") + 1) <= 1024^2
    if (!all(keep)) return(publish_help(paste(c(lines[keep], "\u2026"), collapse = "\n"), NULL))
    publish_help(paste(lines, collapse = "\n"), help_topic(files, rd))
  }

  documentation <- function(package, query) {
    # stats::median and stats:::median already arrive as a package plus the
    # topic. A combined query still has to accept both operators. Splitting
    # only on the first "::" would leave the topic ":median". A topic that is
    # itself "::" or ":::" is written with extra colons (base::::, base:::::)
    # and stays on the two-colon split.
    if (grepl("^[A-Za-z][A-Za-z0-9.]*::", query)) {
      package <- sub("::.*$", "", query)
      rest <- substring(query, nchar(package) + 1L)
      query <- if (startsWith(rest, ":::") && !grepl("^:::+$", rest)) substring(rest, 4L) else substring(rest, 3L)
      if (!nzchar(query)) stop("Expected a help topic")
    }
    if (nzchar(package) && !valid_help_package(package)) stop("Invalid package name")
    if (!nzchar(query)) {
      if (!nzchar(package)) stop("Expected a help topic or package")
      index <- readRDS(file.path(find.package(package), "Meta", "Rd.rds"))
      return(publish_help(topic_index(package, index$Name, index$Title), {
        info <- utils::packageDescription(package, fields = c("Title", "Version", "Description"))
        page <- help_page("package", package)
        page$title <- info$Title
        page$description <- info$Description
        page$version <- info$Version
        page
      }))
    }
    files <- if (nzchar(package)) utils::help(query, package = as.character(package)) else utils::help(query)
    help_text(files)
  }

  # Keep the device open across submissions: lines(), points(), and other
  # incremental drawing operations all need the previous plot's coordinates.
  device <- NULL
  device_details <- NULL
  # Device numbers are recycled. A file device opened by the user can
  # have the same name and slot as our closed PNG but a different filepath.
  managed_device <- function() {
    identical(device, grDevices::dev.cur()) && identical(device_details, baseenv()$.Device)
  }
  last_plot <- NULL
  plots <- list()
  # DAP sources a script in this same kernel, outside process(). Its page
  # hooks can run before the desktop has a chance to request the last page.
  processing <- FALSE
  debug_page <- FALSE
  skipped_debug_plot <- FALSE
  png_device <- function(path, ...) {
    grDevices::png(path, width = 1080, height = 720, res = 120, ...)
  }

  # Only the first automatic device opened by ggplot2 is eligible. The
  # interactive device then stays open for incremental drawing as usual.
  native_pixels <- FALSE
  plot_libraries <- .libPaths()
  plot_hooks <- list(png = getHook(packageEvent("png", "onLoad")),
                     Cairo = getHook(packageEvent("Cairo", "onLoad")),
                     rsvg = getHook(packageEvent("rsvg", "onLoad")))
  plot_load_allowed <- function(pkg) {
    hooks <- getHook(packageEvent(pkg, "onLoad"))
    if (!length(hooks)) return(TRUE)
    # Ark registers the kernel's own notification on every package before
    # sourcing this file. A startup hook alone is not evidence of its origin.
    if (!ark || length(hooks) != 1L || !identical(hooks, plot_hooks[[pkg]])) return(FALSE)
    fn <- hooks[[1L]]
    if (!is.function(fn) || !identical(class(fn), c("ark_onload_hook", "function"))) return(FALSE)
    ns <- environment(fn)
    !is.null(ns) && identical(parent.env(ns), baseenv()) &&
      exists("ark_onload_hook", envir = ns, inherits = FALSE) &&
      !bindingIsActive("ark_onload_hook", ns) &&
      identical(fn, get("ark_onload_hook", envir = ns, inherits = FALSE))
  }
  plot_package_allowed <- function(pkg, libs, managed) {
    dirs <- find.package(pkg, lib.loc = libs, quiet = TRUE)
    if (length(dirs) != 1L) return(FALSE)
    dir <- normalizePath(dirs[[1L]], winslash = "/", mustWork = TRUE)
    root <- sub("/+$", "", normalizePath(project, winslash = "/", mustWork = TRUE))
    prefix <- paste0(root, "/")
    inside <- if (.Platform$OS.type == "windows") {
      startsWith(tolower(dir), tolower(prefix))
    } else startsWith(dir, prefix)
    if (inside || identical(dir, root)) return(FALSE)
    if (pkg %in% loadedNamespaces()) {
      return(identical(normalizePath(getNamespaceInfo(pkg, "path"), winslash = "/"), dir))
    }
    # Never implicitly load from a project, a newly added library or an
    # active renv environment. Do not trigger user-installed package hooks.
    !managed && dirname(dir) %in% plot_libraries && plot_load_allowed(pkg)
  }

  # A cached ggplot is a vetted, self-contained SVG. Offer PDF only if
  # rsvg is in the same trusted library set as the capture device. Do not
  # load it for a capability query. The library can change between the
  # capture and an explicit export, so check again at conversion time.
  plot_pdf_converter <- function(load = FALSE) {
    tryCatch({
      managed <- active_project()
      if (has_renv() && !managed) return(FALSE)
      libs <- .libPaths()
      if (managed) libs <- libs[1L]
      if (!plot_package_allowed("rsvg", libs, managed)) return(FALSE)
      if (!load && !"rsvg" %in% loadedNamespaces()) return(TRUE)
      isTRUE(requireNamespace("rsvg", lib.loc = libs, quietly = TRUE)) &&
        "rsvg_pdf" %in% getNamespaceExports("rsvg")
    }, error = function(e) FALSE)
  }

  optional_plot_device <- function() {
    if (!"ggplot2" %in% loadedNamespaces() || !isTRUE(capabilities("cairo"))) return(FALSE)
    gg <- asNamespace("ggplot2")
    # ggplot2 4.x wraps its S7 print method directly under the namespace.
    from_ggplot <- function(i) {
      env <- environment(sys.function(i))
      identical(env, gg) || (!is.null(env) && !identical(env, emptyenv()) && identical(parent.env(env), gg))
    }
    if (!any(vapply(seq_len(sys.nframe()), from_ggplot, logical(1L)))) return(FALSE)
    managed <- active_project()
    if (has_renv() && !managed) return(FALSE)
    libs <- .libPaths()
    if (managed) libs <- libs[1L]
    # Check both before loading either. Never borrow a host installation
    # when the project has its own library.
    if (!all(vapply(c("png", "Cairo"), plot_package_allowed, logical(1L), libs, managed)) ||
        !requireNamespace("png", lib.loc = libs, quietly = TRUE) ||
        !plot_package_allowed("Cairo", libs, managed) ||
        !requireNamespace("Cairo", lib.loc = libs, quietly = TRUE) ||
        !isTRUE(Cairo::Cairo.capabilities()[["raster"]])) return(FALSE)
    Cairo::Cairo(type = "raster", width = 1080, height = 720, res = 120, bg = "white")
    TRUE
  }

  options(device = function(...) {
    path <- file.path(output_dir, "current.png")
    native_pixels <<- ...length() == 0L && tryCatch(
      suppressWarnings(suppressMessages(optional_plot_device())), error = function(e) FALSE
    )
    if (!native_pixels) png_device(path, ...)
    grDevices::dev.control(displaylist = "enable")
    device <<- grDevices::dev.cur()
    device_details <<- baseenv()$.Device
    last_plot <<- NULL
    debug_page <<- FALSE
  })

  # Base plots can reuse the recorded display list. replayPlot() can
  # also execute recordGraphics expressions and grid grob methods. Only keep
  # known native base-graphics operations with ordinary data arguments.
  vector_formats <- if (isTRUE(capabilities("cairo"))) c("pdf", "svg") else "pdf"
  vector_cache <- list()
  # Declared by the editor for the submission that drew the figure. This is
  # a location and a document version, never the source text or code to replay.
  active_plot_source <- NULL
  plot_sources <- list()
  vector_symbols <- c(
    "C_plot_new", "C_plot_window", "C_plotXY", "C_axis", "C_box", "C_title",
    "C_abline", "C_arrows", "C_clip", "C_layout", "C_mtext", "C_par", "C_path",
    "C_polygon", "C_rect", "C_segments", "C_strHeight", "C_strWidth",
    "C_symbols", "C_text", "C_xspline"
  )
  plain_plot_argument <- function(x, depth = 0L) {
    if (is.null(x)) return(TRUE)
    if (depth > 3L || is.object(x) || isS4(x)) return(FALSE)
    attrs <- attributes(x)
    if (!is.null(attrs)) {
      if (!all(names(attrs) %in% c("names", "dim"))) return(FALSE)
      if (any(vapply(attrs, function(a) !is.null(attributes(a)), logical(1L)))) return(FALSE)
    }
    if (typeof(x) == "list") {
      return(length(x) <= 64L && all(vapply(x, plain_plot_argument, logical(1L), depth + 1L)))
    }
    typeof(x) %in% c("logical", "integer", "double", "character")
  }

  vector_reason <- function(plot) {
    plot <- unclass(plot)
    if (length(plot) != 2L || !is.raw(plot[[2L]]) ||
        !identical(attr(plot[[2L]], "pkgName"), "graphics")) return("unsupported")
    operations <- plot[[1L]]
    if (length(operations) > 512L) return("size")
    for (op in operations) {
      fn <- op[[1L]]
      if (!(identical(fn, .External.graphics) || identical(fn, .External2) ||
            identical(fn, .Call.graphics))) return("unsupported")
      args <- as.list(op[[2L]])
      symbol <- args[[1L]]
      if (typeof(symbol) != "list") return("unsupported")
      id <- .subset2(symbol, "name")
      if (!is.character(id) || length(id) != 1L) return("unsupported")
      if (id %in% c("C_raster", "C_image")) return("raster")
      expected <- if (identical(id, "palette2")) {
        get("C_palette2", envir = asNamespace("grDevices"), inherits = FALSE)
      } else if (id %in% vector_symbols) {
        get(id, envir = asNamespace("graphics"), inherits = FALSE)
      }
      if (!identical(symbol, expected) ||
          !all(vapply(args[-1L], plain_plot_argument, logical(1L)))) return("unsupported")
    }
    ""
  }

  # Loading grid adds two empty slots to the previous base plot. Later,
  # plot.new() can leave the preceding page's grobs there, even after a
  # complete new base plot. Never cache or replay those objects. Only drop
  # non-empty grid state after checking a fresh, entirely native base page.
  base_plot_snapshot <- function(plot) {
    base <- unclass(plot)
    if (length(base) != 3L) return(plot)
    grid <- base[[3L]]
    if (!is.list(grid) || is.object(grid) || length(grid) != 2L ||
        !identical(attr(grid, "pkgName"), "grid")) return(plot)
    base[[3L]] <- NULL
    if (!is.null(grid[[1L]]) || !is.null(grid[[2L]])) {
      ops <- base[[1L]]
      if (!length(ops) || nzchar(vector_reason(base))) return(plot)
      first <- as.list(ops[[1L]][[2L]])[[1L]]
      if (!identical(first, get("C_plot_new", asNamespace("graphics"), inherits = FALSE))) return(plot)
    }
    attr(base, "class") <- attr(plot, "class")
    base
  }

  # ggplot2 builds ordinary gtable pages from named grid primitives. Keep
  # extension grobs with custom drawing methods on the existing PNG path.
  simple_grid_tree <- function(tree) {
    remaining <- 4096L
    plain <- c("zeroGrob", "text", "rect", "polyline", "lines", "points",
               "segments", "polygon", "circle", "rastergrob", "gTree")
    groups <- c("gtable", "absoluteGrob", "titleGrob")
    visit <- function(node, depth) {
      remaining <<- remaining - 1L
      if (remaining < 0L || depth > 24L || typeof(node) != "list") return(FALSE)
      cls <- attr(node, "class", exact = TRUE)
      if (!length(cls) ||
          !(cls[[1L]] %in% plain && identical(cls[-1L], c("grob", "gDesc")) ||
            cls[[1L]] %in% groups && identical(cls[-1L], c("gTree", "grob", "gDesc")))) return(FALSE)
      for (field in c("grobs", "children")) {
        nodes <- .subset2(node, field)
        if (is.null(nodes)) next
        if (typeof(nodes) != "list" || length(unclass(nodes)) > remaining) return(FALSE)
        for (child in unclass(nodes)) if (!visit(child, depth + 1L)) return(FALSE)
      }
      TRUE
    }
    visit(tree, 0L)
  }

  # Only a bare ggplot page can replace the normal PNG device copy. Mixed
  # pages, extra recordGraphics operations and non-grid devices stay bitmap.
  ggplot_page <- function(plot) {
    if (!native_pixels || !all(c("grid", "ggplot2") %in% loadedNamespaces())) return(FALSE)
    page <- unclass(plot)
    if (length(page) != 3L || length(page[[1L]]) != 3L) return(FALSE)
    ops <- page[[1L]]
    if (!identical(ops[[1L]][[1L]], .Call.graphics) ||
        !identical(as.list(ops[[1L]][[2L]])[[1L]], get("C_palette2", asNamespace("grDevices"))) ||
        !is.primitive(ops[[2L]][[1L]]) ||
        !is.primitive(ops[[3L]][[1L]])) return(FALSE)
    setup <- as.list(ops[[2L]][[2L]])
    draw <- as.list(ops[[3L]][[2L]])
    if (!identical(setup[[1L]], quote(requireNamespace("ggplot2", quietly = TRUE))) ||
        !identical(setup[[3L]], asNamespace("ggplot2")) ||
        !identical(draw[[1L]], quote(drawGTree(x))) || !identical(draw[[3L]], asNamespace("grid"))) return(FALSE)
    state <- page[[3L]]
    if (!identical(attr(state, "pkgName"), "grid") || !identical(state[[2L]], 2L)) return(FALSE)
    tree <- state[[1L]][[2L]]
    identical(class(tree), c("gtable", "gTree", "grob", "gDesc")) &&
      identical(.subset2(tree, "name"), "layout") && simple_grid_tree(tree)
  }

  capture_native_png <- function(path) {
    frame <- grDevices::dev.capture(native = TRUE)
    if (!inherits(frame, "nativeRaster") || !identical(dim(frame), c(720L, 1080L))) return(FALSE)
    bytes <- png::writePNG(frame, target = raw(), dpi = 120)
    out <- file(path, "wxb")
    on.exit(close(out))
    writeBin(bytes, out)
    TRUE
  }

  capture_grid_svg <- function() {
    tmp <- tempfile("frame-", output_dir, fileext = ".svg")
    old <- grDevices::dev.cur()
    target <- NULL
    on.exit({
      if (!is.null(target) && target %in% grDevices::dev.list()) grDevices::dev.off(target)
      if (old != grDevices::dev.cur() && old %in% grDevices::dev.list()) grDevices::dev.set(old)
      unlink(tmp)
    })
    grDevices::dev.copy(function(...) {
      grDevices::svg(tmp, width = 9, height = 6, onefile = FALSE, bg = "transparent")
      target <<- grDevices::dev.cur()
    })
    grDevices::dev.off(target)
    target <- NULL
    if (!identical(Sys.readlink(tmp), "") ||
        !identical(dirname(normalizePath(tmp)), normalizePath(output_dir))) return("unsupported")
    size <- file.size(tmp)
    if (is.na(size) || size <= 0 || size > 2 * 1024^2) return("size")
    bytes <- readBin(tmp, "raw", n = size)
    if (length(bytes) != size || any(bytes == as.raw(0))) return("unsupported")
    text <- rawToChar(bytes)
    if (grepl("<image", text, fixed = TRUE)) return("raster")
    if (!validUTF8(text) || !startsWith(text, "<?xml version=") || !grepl("</svg>\\s*$", text, perl = TRUE) ||
        grepl("(?i)<script|<foreignObject|<!|<\\?xml-|[[:space:]]on[a-z]+=|href=(?!\"#)|url\\((?!#)", text, perl = TRUE)) return("unsupported")
    bytes
  }

  remember_plot <- function(path, plot, svg = NULL) {
    reason <- tryCatch(vector_reason(plot), error = function(e) "unsupported")
    bytes <- 0
    if (!nzchar(reason)) {
      bytes <- unclass(utils::object.size(plot))
      if (bytes > 2 * 1024^2) reason <- "size"
    }
    # Bound retained data independently of the number of PNGs the user made.
    entry <- if (nzchar(reason)) list(reason = reason, bytes = 0) else list(plot = plot, bytes = bytes)
    if (is.raw(svg)) entry <- list(svg = svg, bytes = length(svg))
    if (is.character(svg)) entry <- list(reason = svg, bytes = 0)
    vector_cache[[basename(path)]] <<- entry
    while (length(vector_cache) > 25L ||
           sum(vapply(vector_cache, function(x) x$bytes, numeric(1L))) > 32 * 1024^2) {
      dropped <- names(vector_cache)[[1L]]
      vector_cache[[1L]] <<- NULL
      plot_sources[[dropped]] <<- NULL
    }
  }

  # A source path is a relative file inside the trusted project. Links and
  # paths that leave the project are not recorded; the PNG is still kept.
  project_plot_file <- function(path) {
    if (!is.character(path) || length(path) != 1L || is.na(path) || !nzchar(path) ||
        nchar(path, "bytes") > 4096L || Encoding(path) == "bytes" || !validUTF8(path) ||
        grepl("[[:cntrl:]\\\\]", path) || startsWith(path, "/") || grepl("^[A-Za-z]:", path)) {
      return(FALSE)
    }
    parts <- strsplit(path, "/", fixed = TRUE)[[1L]]
    if (!length(parts) || any(!nzchar(parts) | parts %in% c(".", ".."))) return(FALSE)
    full <- file.path(project, path)
    # This R returns "" for an ordinary file. Only a non-empty target is a link.
    link <- suppressWarnings(Sys.readlink(full))
    if (length(link) == 1L && !is.na(link) && nzchar(link)) return(FALSE)
    info <- suppressWarnings(file.info(full, extra_cols = FALSE))
    if (is.na(info$isdir[1L]) || isTRUE(info$isdir[1L])) return(FALSE)
    root <- tryCatch(normalizePath(project, winslash = "/", mustWork = TRUE), error = function(e) "")
    normalized <- tryCatch(normalizePath(full, winslash = "/", mustWork = TRUE), error = function(e) "")
    nzchar(root) && nzchar(normalized) && startsWith(normalized, paste0(root, "/"))
  }

  accepted_plot_source <- function(raw) {
    if (is.null(raw)) return(NULL)
    if (!is.list(raw) || is.null(names(raw)) || anyDuplicated(names(raw)) ||
        !identical(sort(names(raw), method = "radix"), c("line", "path", "version"))) {
      stop("Invalid plot source")
    }
    path <- raw[["path"]]
    version <- raw[["version"]]
    line <- raw[["line"]]
    if (!is.character(path) || length(path) != 1L || is.na(path) ||
        !is.character(version) || length(version) != 1L || is.na(version) || !nzchar(version) ||
        nchar(version, "bytes") > 128L || Encoding(version) == "bytes" || !validUTF8(version) ||
        grepl("[[:cntrl:]]", version) ||
        !is.numeric(line) || length(line) != 1L || is.na(line) || !is.finite(line) ||
        line < 1 || line > 10000000 || line != floor(line)) {
      stop("Invalid plot source")
    }
    if (!project_plot_file(path)) return(NULL)
    list(path = path, line = as.integer(line), version = version)
  }

  publish_plot_source <- function(request, plot_name) {
    if ("code" %in% names(request)) stop("Plot source does not rerun drawing code")
    if (!nzchar(plot_name) || grepl("[/\\\\]", plot_name) || !plot_name %in% names(vector_cache)) {
      stop("Unknown plot")
    }
    version <- request[["version"]]
    if (!is.character(version) || length(version) != 1L || is.na(version) || !nzchar(version) ||
        nchar(version, "bytes") > 128L || Encoding(version) == "bytes" || !validUTF8(version) ||
        grepl("[[:cntrl:]]", version)) {
      stop("Invalid plot source")
    }
    entry <- plot_sources[[plot_name]]
    # Existence is checked again here. The file body is never read or evaluated.
    if (is.null(entry) || !project_plot_file(entry$path)) {
      reply$plotSource <<- list(found = FALSE)
      return(invisible(NULL))
    }
    if (!identical(version, entry$version)) {
      reply$plotSource <<- list(found = TRUE, stale = TRUE, path = entry$path)
      return(invisible(NULL))
    }
    reply$plotSource <<- list(found = TRUE, stale = FALSE, path = entry$path,
                              line = entry$line, version = entry$version)
  }

  # Cairo rejects a page below one point. 32768 inches is the largest
  # page the desktop dialog can request from its pixel and DPI fields.
  # Keep this aligned with datasession.ValidPlotInches.
  plot_page <- function(value) {
    if (is.null(value) || is.object(value) || !is.numeric(value) || length(value) != 1L ||
        !is.finite(value)) stop("Invalid plot page size")
    points <- as.numeric(value) * 72
    if (!is.finite(points) || points + 1e-6 < 1 || value > 32768) stop("Invalid plot page size")
    as.numeric(value)
  }

  # Cairo can write point counts without units. SVG readers then use CSS
  # pixels (96 per inch), and some devices also round the drawing surface
  # to whole points. Set only the physical page dimensions on Cairo's root
  # element. Keep its viewBox, paths and other bytes exactly as rendered.
  write_svg_page <- function(source, path, width, height) {
    input <- if (is.raw(source)) rawConnection(source, "rb") else file(source, "rb")
    on.exit(close(input), add = TRUE)
    prefix <- readBin(input, "raw", n = 4096L)
    start <- grepRaw("<svg[[:space:]]", prefix)
    if (!length(start)) stop("Invalid SVG plot header")
    end <- which(seq_along(prefix) > start & prefix == charToRaw(">"))[1L]
    if (is.na(end)) stop("Invalid SVG plot header")
    root <- rawToChar(prefix[start:end])
    inches <- c(width = width, height = height)
    for (key in names(inches)) {
      field <- paste0('[[:space:]]', key, '="[^"]+"')
      if (!grepl(field, root)) stop("Invalid SVG plot dimensions")
      points <- format(72 * inches[[key]], digits = 15L, trim = TRUE, scientific = FALSE, decimal.mark = ".")
      root <- sub(field, paste0(' ', key, '="', points, 'pt"'), root)
    }
    output <- file(path, "wxb")
    on.exit(close(output), add = TRUE)
    writeBin(prefix[seq_len(start - 1L)], output)
    writeBin(charToRaw(root), output)
    writeBin(prefix[-seq_len(end)], output)
    repeat {
      bytes <- readBin(input, "raw", n = 65536L)
      if (!length(bytes)) break
      writeBin(bytes, output)
    }
    size <- if (is.raw(source)) length(source) else file.size(source)
    size - (end - start + 1L) + nchar(root, type = "bytes")
  }

  # librsvg accepts whole units for the output size. Its Cairo PDF surface
  # uses points. Convert just the bytes from capture_grid_svg, never a path,
  # a user-provided document or a recorded grob.
  write_grid_pdf <- function(bytes, path, width, height) {
    if (!plot_pdf_converter(TRUE)) stop("A trusted rsvg installation is required for this PDF")
    points <- floor(72 * c(width, height) + 0.5)
    pdf <- rsvg::rsvg_pdf(bytes, width = points[[1L]], height = points[[2L]])
    if (!is.raw(pdf) || length(pdf) > 64 * 1024^2 ||
        !identical(pdf[seq_len(5L)], charToRaw("%PDF-"))) stop("Invalid vector PDF")
    output <- file(path, "wxb")
    on.exit(close(output))
    writeBin(pdf, output)
    length(pdf)
  }

  export_plot <- function(name, format, width, height) {
    if (!format %in% vector_formats || !name %in% names(vector_cache)) stop("Unknown plot or format")
    bytes <- vector_cache[[name]][["svg"]]
    if (is.raw(bytes)) {
      path <- tempfile("vector-", output_dir, fileext = paste0(".", format))
      complete <- FALSE
      on.exit(if (!complete) unlink(path))
      expected <- if (identical(format, "pdf")) write_grid_pdf(bytes, path, width, height) else
        write_svg_page(bytes, path, width, height)
      if (!isTRUE(file.size(path) == expected)) stop("Invalid vector plot size")
      complete <- TRUE
      return(path)
    }
    plot <- vector_cache[[name]]$plot
    if (is.null(plot)) stop("Plot cannot be exported as vectors")
    # Write only a session-owned temporary file. The desktop validates it
    # and handles the user-selected destination separately.
    path <- tempfile("vector-", output_dir, fileext = paste0(".", format))
    old <- grDevices::dev.cur()
    target <- NULL
    complete <- FALSE
    on.exit({
      if (!is.null(target) && target %in% grDevices::dev.list()) grDevices::dev.off(target)
      if (old > 1L && old != grDevices::dev.cur() && old %in% grDevices::dev.list()) {
        grDevices::dev.set(old)
      }
      if (!complete) unlink(path)
    })
    # width and height are inches. Omitted request fields stay at the
    # recorded 1080 x 720, 120 dpi device, which is 9 x 6 inches.
    if (format == "svg") {
      grDevices::svg(path, width = width, height = height, onefile = TRUE)
    } else if (isTRUE(capabilities("cairo"))) {
      grDevices::cairo_pdf(path, width = width, height = height, onefile = TRUE)
    } else {
      grDevices::pdf(path, width = width, height = height, paper = "special", onefile = TRUE)
    }
    target <- grDevices::dev.cur()
    grDevices::replayPlot(plot)
    grDevices::dev.off(target)
    target <- NULL
    size <- file.size(path)
    if (is.na(size) || size <= 0 || size > 64 * 1024^2) stop("Invalid vector plot size")
    if (format == "svg") {
      rendered <- path
      on.exit(unlink(rendered), add = TRUE)
      path <- tempfile("vector-", output_dir, fileext = ".svg")
      expected <- write_svg_page(rendered, path, width, height)
      if (expected > 64 * 1024^2 || !isTRUE(file.size(path) == expected)) stop("Invalid vector plot size")
    }
    complete <- TRUE
    path
  }

  capture_plot <- function(passive = ark && !processing) {
    if (!managed_device()) {
      # A script can leave its PDF or other device active. The managed
      # page may still contain debug code when that device later closes.
      if (passive && !is.null(device)) debug_page <<- TRUE
      return(invisible(NULL))
    }
    current <- grDevices::recordPlot()
    current <- tryCatch(base_plot_snapshot(current), error = function(e) current)
    if (identical(current, last_plot) || is.null(current[[1L]])) return(invisible(NULL))
    path <- tempfile("plot-", output_dir, fileext = ".png")
    svg <- NULL
    # Save native pixels first. Capture the SVG instead of copying to a
    # second PNG device, so this never adds a display-list evaluation.
    # Even an SVG failure retains the complete PNG. Later exports only
    # read cached bytes, never a live grob or a recorded grid operation.
    if (passive || debug_page) {
      # Keep this protection when the console later adds points or changes
      # par() on the same page. The hooks release it on the next new page.
      debug_page <<- TRUE
      # A debugger refresh must not evaluate recordGraphics expressions or
      # custom grid methods. Prefer pixels and only copy native base graphics.
      # Do not retry an unsupported page during the next console command.
      last_plot <<- current
      captured <- tryCatch(native_pixels && capture_native_png(path), error = function(e) FALSE)
      if (!captured) {
        if (!identical(vector_reason(current), "")) {
          if (passive) skipped_debug_plot <<- TRUE
          return(invisible(NULL))
        }
        grDevices::dev.copy(png_device, path)
        grDevices::dev.off()
      }
    } else if (tryCatch(ggplot_page(current) && capture_native_png(path), error = function(e) FALSE)) {
      svg <- tryCatch(capture_grid_svg(), error = function(e) "unsupported")
    } else {
      grDevices::dev.copy(png_device, path)
      grDevices::dev.off()
    }
    last_plot <<- current
    # par() records graphics state before drawing. A copy of that state
    # alone does not produce a PNG and must not invalidate the session.
    if (file.exists(path)) {
      if (passive && length(plots) >= 25L) {
        unlink(plots[[1L]], expand = FALSE)
        plots <<- plots[-1L]
      }
      plots[[length(plots) + 1L]] <<- path
      remember_plot(path, current, svg)
      if (!is.null(active_plot_source)) plot_sources[[basename(path)]] <<- active_plot_source
    }
  }
  collect_debug_plot <- function() {
    tryCatch(capture_plot(TRUE), error = function(e) {
      debug_page <<- TRUE
      skipped_debug_plot <<- TRUE
    })
  }
  before_page <- function() {
    if (!managed_device()) return(invisible(NULL))
    if (ark && !processing) collect_debug_plot()
    else capture_plot()
  }
  setHook("before.plot.new", before_page)
  setHook("before.grid.newpage", before_page)
  # before.plot.new also runs for the next panel of mfrow, overlays, and
  # failed page changes. Wait for a successful page start whose display list
  # contains only the native setup operations, even with grid state attached.
  page_started <- function() {
    if (!debug_page || !managed_device()) return(invisible(NULL))
    fresh <- tryCatch({
      page <- unclass(grDevices::recordPlot())
      length(page[[1L]]) <= 2L && !nzchar(vector_reason(page[1:2]))
    }, error = function(e) FALSE)
    if (fresh) debug_page <<- FALSE
  }
  setHook("plot.new", page_started)
  setHook("grid.newpage", page_started)

  save_widget <- function(x) {
    if (!inherits(x, "htmlwidget")) stop("Expected an htmlwidget object")
    dir <- tempfile("widget-", output_dir)
    if (!dir.create(dir)) stop("Cannot create a widget directory")
    path <- file.path(dir, "index.html")
    htmlwidgets::saveWidget(x, path, selfcontained = FALSE)
    path
  }

  reply <- NULL
  hooks <- attach(NULL, name = "tools:openide")
  completed_named_view <- FALSE
  # A script sourced by Ark's debugger runs between ordinary requests.
  # Keep the last table and the viewer's bounded HTML history until detach.
  debug_view <- NULL
  debug_widgets <- list()
  # Preserve the original single widget field for clients and cell links.
  # Lists survive jsonlite's auto_unbox even with just one earlier result.
  publish_widget <- function(path, deferred = FALSE) {
    # Saving can itself call user code. Don't update the history before it
    # succeeds, or publish a nested View() in the wrong order.
    force(path)
    if (deferred) {
      debug_widgets <<- utils::tail(c(debug_widgets, list(path)), 25L)
    } else {
      last <- reply[["widget"]]
      if (!is.null(last)) {
        reply$previousWidgets <<- utils::tail(c(reply[["previousWidgets"]], list(last)), 24L)
      }
      reply$widget <<- path
    }
    invisible(NULL)
  }
  view_hook <- function(x, title = deparse(substitute(x), nlines = 1L)) {
    # The outer call decides whether it published a named page. Forcing x
    # can itself run View(), mutate that table and return a scalar.
    published <- FALSE
    on.exit(completed_named_view <<- published, add = TRUE)
    # Inspect the binding before even inherits() forces x. A getter or a
    # delayed assignment can replace itself during that first read. Use
    # the browser guard so only a plain binding can become a named page.
    expr <- substitute(x)
    deferred <- ark && !processing
    named <- !deferred && is.symbol(expr) && !as.character(expr) %in% system_names && identical(parent.frame(), .GlobalEnv) &&
      exists(as.character(expr), envir = .GlobalEnv, inherits = FALSE) &&
      is.null(read_binding(.GlobalEnv, as.character(expr))[["binding"]])
    if (inherits(x, "htmlwidget")) {
      publish_widget(save_widget(x), deferred)
    } else if (is_table(x)) {
      if (named) {
        view <- list(name = as.character(expr))
      } else {
        caption <- as.character(title)[1L]
        if (is.na(caption)) caption <- deparse(expr, nlines = 1L)[1L]
        view <- list(name = caption, previewID = as.character(reply$id))
      }
      if (deferred) {
        # Render during the explicit call. Never resolve a local, force a
        # binding, or dispatch a formatting method during the quiet refresh.
        # A new preview ID is assigned when that refresh arrives.
        # set() and setnames() can change even a plain data.frame by
        # reference. Pin its columns and names now. Do not load data.table
        # just to show a page, even if the script loads it later.
        if (is.data.frame(x)) {
          if ("data.table" %in% loadedNamespaces()) {
            x <- data.table::copy(x)
          } else if ("rlang" %in% loadedNamespaces()) {
            x <- rlang::duplicate(x, shallow = FALSE)
          } else if (nzchar(system.file(package = "data.table"))) {
            x <- unserialize(serialize(x, NULL, xdr = FALSE))
          }
        }
        view$previewID <- "pending"
        page <- table_page(view, x, cacheable = FALSE)
        debug_view <<- list(page = page, value = x)
        return(invisible(NULL))
      }
      reply$table <<- named_table_page(view, x)
      pending_preview <<- if (!is.null(view$previewID)) list(id = view$previewID, value = x)
      # A registered method can reassign the source while rendering the
      # page. For auto-refreshable pages named_table_page already checked
      # the binding. For other named pages use the same non-forcing guard.
      published <- named && (isTRUE(reply$table$refreshable) ||
        tryCatch(refresh_binding(view$name, x), error = function(e) FALSE))
    } else {
      inspect_object(x)
    }
    invisible(NULL)
  }
  hooks$View <- view_hook

  # Check before evaluation. A wrapper can call the original hook in
  # .GlobalEnv, then mutate the source or even remove its own binding.
  # Neither inspection of the search path nor comparison of the hook
  # may force a promise or invoke an active binding.
  direct_view_hook <- function() {
    env <- .GlobalEnv
    while (!identical(env, hooks)) {
      if (identical(env, emptyenv()) || exists("View", env, inherits = FALSE)) return(FALSE)
      env <- parent.env(env)
    }
    exists("View", hooks, inherits = FALSE) && !bindingIsActive("View", hooks) &&
      identical(substitute(View, hooks), view_hook)
  }

  # A helper can overwrite an existing global through <<- or assign(key, ...).
  # Compare just the first four entries shown in character summaries. Use
  # the browser's binding checks so getters and promises stay untouched.
  # FALSE arms a single expression. Its first prompt captures the old preview
  # and finally drops that snapshot, leaving only the affected names.
  password_before <- NULL
  password_snapshot <- function() {
    keys <- ls(envir = .GlobalEnv, all.names = TRUE)
    lazy <- if (!is.null(lazy_bindings) && length(keys)) lazy_bindings(.GlobalEnv, keys)
    values <- lapply(seq_along(keys), function(i) {
      x <- read_binding(.GlobalEnv, keys[i], lazy[i])[["value"]]
      if (is.character(x) && !is.object(x)) .subset(x, seq_len(min(4L, length(x))))
    })
    structure(values, names = keys)
  }
  changed_password_bindings <- function() {
    now <- password_snapshot()
    old <- match(names(now), names(password_before))
    changed <- vapply(seq_along(now), function(i) {
      j <- old[i]
      is.na(j) || (!is.null(now[[i]]) && !identical(now[[i]], password_before[[j]]))
    }, logical(1L))
    names(now)[changed]
  }
  # Also cover direct assignments of the same value and compound targets.
  protect_assignments <- function(expr) {
    if (!is.call(expr)) return()
    op <- expr[[1L]]
    if (is.symbol(op) && length(expr) >= 3L) {
      name <- if (as.character(op) %in% c("<-", "<<-", "=")) {
        all.vars(expr[[2L]])[1L]
      } else if (identical(op, quote(assign)) && is.character(expr[[2L]])) expr[[2L]]
      if (length(name) == 1L && !is.na(name) && nzchar(name)) {
        private_names <<- union(private_names, name)
      }
    }
    for (i in seq_along(expr)) if (is.call(expr[[i]])) protect_assignments(expr[[i]])
  }
  execute <- function(code) {
    # A named View() can be followed by another assignment (even an error
    # after a partial write) in the same submission. Do not look up the name
    # again here: the binding may have been removed or replaced with a getter.
    terminal_view <- FALSE
    on.exit({
      password_before <<- NULL
      if (!terminal_view && !is.null(reply$table) && is.null(reply$table$previewID)) {
        reply$table$stale <<- TRUE
      }
    }, add = TRUE)
    for (expr in parse(text = code, encoding = "UTF-8")) {
      terminal_view <- FALSE
      direct_view <- is.call(expr) && identical(expr[[1L]], quote(View)) && direct_view_hook()
      if (direct_view) completed_named_view <<- FALSE
      password_before <<- FALSE
      value <- tryCatch(withVisible(eval(expr, envir = .GlobalEnv)), finally = {
        if (is.list(password_before)) suspendInterrupts({
          private_names <<- union(private_names, changed_password_bindings())
          password_before <<- NULL
          protect_assignments(expr)
        })
      })
      # A final View(1) or a shadowed View function leaves the preceding
      # table in the reply. Neither confirms that the binding is current.
      terminal_view <- direct_view && completed_named_view
      # Do not print or retain a password-bearing expression's result.
      if (is.null(password_before)) next
      assign(".Last.value", value$value, envir = .GlobalEnv)
      if (!value$visible) next
      result <- value$value
      if (inherits(result, "htmlwidget")) {
        publish_widget(save_widget(result))
      } else if (inherits(result, "packageInfo")) {
        reply$help <<- documentation(result$name, "")
      } else if (inherits(result, "help_files_with_topic")) {
        reply$help <<- help_text(result)
      } else if (inherits(result, "hsearch")) {
        reply$help <<- search_results(result)
      } else {
        print(result)
      }
    }
  }

  # Preview and import read one project CSV or one Excel worksheet. The
  # returned statement is text for the user to copy: this function never
  # parses or evaluates it, and a code field on the request is ignored.
  # Assignment stores the data.frame already read from the startup project
  # root, so a console setwd() cannot redirect it. The preview limit is left
  # out of the statement, which reads the whole file or the chosen range.
  # .xls and .xlsx go through readxl. A missing readxl package refuses them
  # instead of falling through to read.table. .xlsm and .xlsb are refused so
  # this operation does not open a macro workbook. Column types are a closed
  # set, so a type string cannot select a reader.
  import_byte_limit <- 8L * 1024L^2
  import_column_limit <- 256L
  # Bound the complete header copied into R code, not each CSV name.
  # A wide description in one field must not prevent dropping that field.
  import_header_limit <- 1024L * 1024L
  import_cell_limit <- 1000000L

  import_header <- function(request) {
    if (!"header" %in% names(request)) return(TRUE)
    flag(request[["header"]])
  }

  import_replace <- function(request) {
    if (!"replace" %in% names(request)) return(FALSE)
    flag(request[["replace"]])
  }

  import_encoding <- function(request) {
    if (!"encoding" %in% names(request)) return("UTF-8")
    value <- text_field(request[["encoding"]], required = TRUE)
    if (nchar(value, type = "bytes") > 64L || Encoding(value) == "bytes" || !validUTF8(value) ||
        grepl("[[:cntrl:]]", value)) {
      stop("Unknown import encoding")
    }
    if (inherits(tryCatch(iconv("", from = value, to = "UTF-8"), error = function(e) e), "error")) {
      stop("Unknown import encoding")
    }
    value
  }

  import_delimiter <- function(request) {
    if (!"delimiter" %in% names(request)) return(",")
    value <- text_field(request[["delimiter"]], required = TRUE)
    if (!value %in% c(",", ";", "\t", "|", "auto")) stop("Unsupported import delimiter")
    value
  }

  import_decimal <- function(request) {
    if (!"decimal" %in% names(request)) return(".")
    value <- text_field(request[["decimal"]], required = TRUE)
    if (!value %in% c(".", ",")) stop("Unsupported decimal mark")
    value
  }

  # Only suggest a separator when it gives a consistent width in two or
  # more complete records. Read at most 64 KiB and 128 physical lines, then
  # run the usual full-file shape checks with the chosen literal separator.
  import_detect_delimiter <- function(bytes) {
    sample <- bytes[seq_len(min(length(bytes), 65536L))]
    ends <- which(sample == as.raw(10L) | sample == as.raw(13L))
    if (length(ends) >= 128L || length(sample) < length(bytes)) {
      if (!length(ends)) return(",")
      sample <- sample[seq_len(ends[[min(length(ends), 128L)]])]
    }
    candidates <- c(",", ";", "\t", "|")
    matches <- vapply(candidates, function(separator) {
      input <- rawConnection(sample)
      on.exit(close(input), add = TRUE)
      counts <- tryCatch(suppressWarnings(utils::count.fields(input, sep = separator,
        quote = "\"", comment.char = "")), error = function(e) NULL)
      counts <- counts[!is.na(counts)]
      length(counts) > 1L && counts[[1L]] > 1L && all(counts == counts[[1L]])
    }, logical(1L))
    if (sum(matches) > 1L) {
      reply$errorCode <<- "importAmbiguousDelimiter"
      stop("Several delimiters match. Select one to preview the data.")
    }
    if (any(matches)) candidates[matches] else ","
  }

  import_markers <- function(request) {
    if (!"naStrings" %in% names(request)) return("NA")
    items <- request[["naStrings"]]
    if (!is.list(items) || !is.null(names(items)) || length(items) > 16L) {
      stop("Invalid import missing-value markers")
    }
    if (!length(items)) return(character())
    vapply(items, function(item) {
      if (is.null(item) || !is.character(item) || length(item) != 1L || is.na(item)) {
        stop("Invalid import missing-value marker")
      }
      if (nchar(item, type = "bytes") > 64L || Encoding(item) == "bytes" || !validUTF8(item) ||
          grepl("[[:cntrl:]]", item)) {
        stop("Invalid import missing-value marker")
      }
      item
    }, character(1L))
  }

  import_classes <- function(request) {
    if (!"colClasses" %in% names(request)) return(NULL)
    items <- request[["colClasses"]]
    if (!is.list(items) || !is.null(names(items)) || !length(items) || length(items) > import_column_limit) {
      stop("Invalid import column types")
    }
    allowed <- c("auto", "character", "integer", "numeric", "logical")
    vapply(items, function(item) {
      value <- text_field(item, required = TRUE)
      if (!value %in% allowed) stop("Unsupported import column type")
      if (value == "auto") NA_character_ else value
    }, character(1L))
  }

  import_sample_size <- function(request) {
    if (!"sampleRows" %in% names(request)) return(20L)
    value <- request[["sampleRows"]]
    if (is.object(value) || !is.numeric(value) || length(value) != 1L || !is.finite(value) ||
        value < 1 || value > 100 || value != floor(value)) {
      stop("Invalid import sample size")
    }
    as.integer(value)
  }

  import_skip <- function(request) {
    if (!"skip" %in% names(request)) return(0L)
    value <- request[["skip"]]
    if (is.object(value) || !is.numeric(value) || length(value) != 1L || !is.finite(value) ||
        value < 0 || value > 1048575 || value != floor(value)) {
      stop("Invalid number of rows to skip")
    }
    as.integer(value)
  }

  import_object_name <- function(request, required) {
    raw <- request[["name"]]
    if (is.null(raw) || (is.character(raw) && length(raw) == 1L && !is.na(raw) && !nzchar(raw))) {
      if (required) stop("Expected an object name")
      return("imported")
    }
    name <- text_field(raw, required = TRUE)
    if (nchar(name, type = "bytes") > 256L || Encoding(name) == "bytes" || !validUTF8(name) ||
        grepl("[[:cntrl:]]", name) || name %in% system_names) {
      stop("Invalid object name")
    }
    name
  }

  import_header_size <- function(labels) {
    if (sum(nchar(enc2utf8(labels), type = "bytes")) > import_header_limit) {
      reply$errorCode <<- "importHeaderLimit"
      stop("Column names exceed 1 MiB in total")
    }
  }

  # Keep one entry for each source position. Names alone are ambiguous for
  # duplicated or blank headers. Excluded fields do not impose a user type.
  import_fields <- function(request, classes, automatic) {
    if (!"fields" %in% names(request)) return(list(classes = classes))
    fields <- request[["fields"]]
    if (!is.list(fields) || !is.null(names(fields)) || !length(fields) || length(fields) > import_column_limit ||
        (!is.null(classes) && length(classes) != length(fields))) stop("Invalid import field selection")
    labels <- character(length(fields))
    keep <- logical(length(fields))
    for (i in seq_along(fields)) {
      field <- fields[[i]]
      if (!is.list(field) || length(field) != 2L || !setequal(names(field), c("name", "keep"))) {
        stop("Invalid import field selection")
      }
      label <- field[["name"]]
      checked <- field[["keep"]]
      if (!is.character(label) || length(label) != 1L || is.na(label) || !validUTF8(label) ||
          (!isTRUE(checked) && !isFALSE(checked))) {
        stop("Invalid import field selection")
      }
      labels[[i]] <- label
      keep[[i]] <- checked
    }
    import_header_size(labels)
    if (!any(keep)) stop("Choose at least one import column")
    if (!is.null(classes)) classes[!keep] <- automatic
    list(classes = classes, keep = which(keep), labels = labels)
  }

  # Check before forced conversions, too. A shifted text field can make
  # the numeric read fail before the final projection sees the new header.
  import_check_fields <- function(selection, labels = NULL, width = length(labels)) {
    if (!is.null(selection$keep) && (width != length(selection$labels) ||
        (!is.null(labels) && !identical(labels, selection$labels)))) {
      reply$errorCode <<- "importFieldsChanged"
      stop("The source columns changed. Preview the file again.")
    }
  }

  import_project <- function(frame, columns, selection) {
    keep <- selection$keep
    if (is.null(keep)) return(list(frame = frame, columns = columns))
    import_check_fields(selection, names(frame))
    # [.data.frame repairs duplicate names when selecting columns.
    result <- frame[keep]
    names(result) <- names(frame)[keep]
    list(frame = result, columns = columns[keep], sourceColumns = columns)
  }

  import_assignment <- function(object_name, expression, selection = NULL) {
    if (!is.null(selection$keep)) {
      headers <- vapply(selection$labels, r_quote, character(1L), USE.NAMES = FALSE)
      expression <- paste0("local({\n  keep <- c(", paste(selection$keep, collapse = ", "), ")",
                           "\n  value <- ", expression,
                           "\n  stopifnot(identical(names(value), c(", paste(headers, collapse = ", "), ")))",
                           "\n  result <- value[keep]\n  names(result) <- names(value)[keep]\n  result\n})")
    }
    if (r_syntactic(object_name)) paste0(object_name, " <- ", expression) else
      paste0("base::assign(", r_quote(object_name), ", ", expression, ", envir = base::globalenv())")
  }

  # scan() cannot handle quoted numeric fields when a decimal comma is
  # also the field separator. Let read.table unquote and infer them first,
  # then require a lossless numeric result before converting to double.
  import_decimal_columns <- function(classes, layout) {
    if (layout$decimal != ",") return(integer())
    which(classes == "numeric")
  }

  import_statement <- function(object_name, relative, header, delimiter, encoding, markers, classes, layout, selection) {
    numeric_columns <- import_decimal_columns(classes, layout)
    if (length(numeric_columns)) classes[numeric_columns] <- NA_character_
    filter <- !is.null(layout$lines)
    args <- c(
      if (filter) "text = lines[is.na(fields) | fields > 0L]" else r_quote(relative),
      paste0("header = ", if (header) "TRUE" else "FALSE"),
      if (!filter && layout$skip) paste0("skip = ", layout$skip),
      paste0("sep = ", r_quote(delimiter)),
      if (layout$decimal == ",") 'dec = ","',
      paste0("quote = ", r_quote("\"")),
      'comment.char = ""',
      if (!filter) paste0("fileEncoding = ", r_quote(encoding)),
      if (length(markers)) {
        paste0("na.strings = c(", paste(vapply(markers, r_quote, character(1L)), collapse = ", "), ")")
      } else {
        "na.strings = character()"
      },
      'numerals = "no.loss"',
      "stringsAsFactors = FALSE",
      "check.names = FALSE",
      "fill = TRUE",
      paste0("blank.lines.skip = ", if (layout$skip_blank) "TRUE" else "FALSE")
    )
    if (!is.null(classes)) {
      quoted <- paste(vapply(classes, function(kind) {
        if (is.na(kind)) "NA_character_" else r_quote(kind)
      }, character(1L)), collapse = ", ")
      args <- c(args, paste0("colClasses = c(", quoted, ")"))
    }
    call <- paste0("utils::read.table(", paste(args, collapse = ", "), ")")
    if (filter) {
      call <- paste0(
        "local({\n  input <- file(", r_quote(relative), ", open = \"rt\", encoding = ", r_quote(encoding), ")\n",
        "  on.exit(close(input), add = TRUE)\n",
        "  lines <- readLines(input, warn = FALSE)\n",
        if (layout$skip) paste0("  lines <- lines[-seq_len(", layout$skip, ")]\n") else "",
        "  source <- textConnection(lines)\n",
        "  on.exit(close(source), add = TRUE)\n",
        "  fields <- utils::count.fields(source, sep = ", r_quote(delimiter), ", quote = ", r_quote("\""),
        ", comment.char = \"\", blank.lines.skip = FALSE)\n  ", call, "\n})")
    }
    if (length(numeric_columns)) {
      call <- paste0("local({\n  value <- ", call, "\n  for (j in c(", paste(numeric_columns, collapse = ", "), ")) {\n",
                     "    x <- value[[j]]\n    stopifnot(is.numeric(x) || all(is.na(x)))\n",
                     "    value[[j]] <- as.double(x)\n  }\n  value\n})")
    }
    import_assignment(object_name, call, selection)
  }

  import_read <- function(full, header, delimiter, encoding, markers, classes, nrows, layout) {
    numeric_columns <- import_decimal_columns(classes, layout)
    if (length(numeric_columns)) classes[numeric_columns] <- NA_character_
    args <- list(
      file = full, header = header, sep = delimiter, dec = layout$decimal, quote = "\"", comment.char = "",
      fileEncoding = encoding, na.strings = markers, numerals = "no.loss", stringsAsFactors = FALSE,
      check.names = FALSE, fill = TRUE, blank.lines.skip = layout$skip_blank
    )
    if (!is.null(layout$lines)) {
      args$file <- args$fileEncoding <- NULL
      args$text <- layout$lines
    } else if (layout$skip) args$skip <- layout$skip
    if (!is.null(nrows)) args$nrows <- nrows
    if (!is.null(classes)) args$colClasses <- classes
    frame <- tryCatch(do.call(utils::read.table, args), error = function(e) e)
    if (is.data.frame(frame)) {
      for (j in numeric_columns) {
        x <- .subset2(frame, j)
        if (!is.numeric(x) && !all(is.na(x))) stop("Cannot read the import file")
        frame[[j]] <- as.double(x)
      }
    }
    frame
  }

  # A blank field is missing for numbers and logicals. "NaN" is a real number.
  # A token such as "b" or "1.5" makes read.table fail before this check.
  import_types_fit <- function(chars, typed, classes) {
    if (!is.data.frame(chars) || !is.data.frame(typed) ||
        ncol(chars) != length(classes) || nrow(chars) != nrow(typed)) return(FALSE)
    for (j in seq_along(classes)) {
      original <- .subset2(chars, j)
      result <- .subset2(typed, j)
      kind <- classes[[j]]
      if (is.na(kind)) next
      expected <- switch(kind, character = "character", integer = "integer",
                         numeric = "double", logical = "logical", "")
      if (!identical(typeof(result), expected)) return(FALSE)
      missing <- is.na(result)
      if (kind == "numeric") missing <- missing & !(original %in% "NaN")
      if (kind != "character") missing <- missing & nzchar(original)
      if (any(!is.na(original) & missing, na.rm = TRUE)) return(FALSE)
    }
    TRUE
  }

  import_columns <- function(frame) {
    import_header_size(names(frame))
    lapply(seq_len(ncol(frame)), function(j) {
      column <- .subset2(frame, j)
      label <- names(frame)[[j]]
      if (is.null(label) || length(label) != 1L || is.na(label)) stop("Cannot read the import file")
      label <- enc2utf8(label)
      if (!validUTF8(label)) stop("Cannot read the import file")
      type <- if (is.integer(column)) "integer" else if (is.logical(column)) "logical" else
        if (is.numeric(column)) "numeric" else "character"
      list(name = label, type = type)
    })
  }

  import_rows <- function(frame) {
    if (!nrow(frame) || !ncol(frame)) return(list())
    cells <- unlist(lapply(seq_len(ncol(frame)), function(j) cell_text(.subset2(frame, j))), use.names = FALSE)
    matrix(cells, nrow = nrow(frame), ncol = ncol(frame))
  }

  import_bytes <- function(full, encoding, delimiter, header, commit, skip, decimal) {
    info <- suppressWarnings(file.info(full, extra_cols = FALSE))
    size <- if (is.data.frame(info) && nrow(info) == 1L) info$size[[1L]] else NA_real_
    if (length(size) != 1L || is.na(size) || size > import_byte_limit) stop("Import file exceeds 8 MiB")
    if (size == 0) stop("Cannot read the import file")
    raw <- readBin(full, "raw", n = size + 1)
    if (length(raw) != size) stop("Cannot read the import file")
    if (any(raw == as.raw(0L))) stop("Import file is not text")
    text <- rawToChar(raw)
    Encoding(text) <- "bytes"
    converted <- tryCatch(iconv(text, from = encoding, to = "UTF-8", sub = NA), error = function(e) NULL)
    utf8 <- toupper(encoding) %in% c("UTF-8", "UTF8")
    if (is.null(converted) || length(converted) != 1L || is.na(converted) || !validUTF8(converted)) {
      stop(if (utf8) "Import file is not valid UTF-8" else "Import file does not match the selected encoding")
    }
    # A raw connection looks ahead by one byte at a bare CR. Switching
    # from readLines to readBin would drop that byte after the preamble.
    if (skip) converted <- gsub("\r\n?", "\n", converted)
    bytes <- charToRaw(converted)
    if (skip) {
      # Skip physical lines before inspecting quotes and widths. A preamble
      # may be ordinary prose with unpaired quotes and extra delimiters.
      preamble <- rawConnection(bytes)
      bytes <- tryCatch({
        readLines(preamble, n = skip, warn = FALSE, encoding = "UTF-8")
        readBin(preamble, "raw", n = length(bytes))
      }, finally = close(preamble))
      if (!length(bytes)) stop("No rows remain after skipping the preamble")
      converted <- rawToChar(bytes)
      Encoding(converted) <- "UTF-8"
    }
    # read.table can discard several records on an unterminated quote.
    # Its incomplete-line warning is also emitted for a valid missing final
    # newline. Paired delimiters and doubled quotes each contribute two.
    if (sum(bytes == as.raw(34L)) %% 2L) stop("Cannot read the import file")
    if (delimiter == "auto") delimiter <- import_detect_delimiter(bytes)
    # A small, ragged file can expand far beyond the input byte limit when
    # read.table pads every row. Count complete records before allocating
    # columns. Continuation lines in a quoted field have an NA count.
    # A line containing only "" is a real empty field. read.table drops
    # it with blank.lines.skip=TRUE, even though count.fields counts it.
    skip_blank <- !grepl('(^|[\r\n])""([\r\n]|$)', converted)
    input <- rawConnection(bytes)
    on.exit(close(input), add = TRUE)
    counts <- tryCatch(suppressWarnings(utils::count.fields(input, sep = delimiter, quote = "\"",
      comment.char = "", blank.lines.skip = skip_blank)), error = function(e) NULL)
    lines <- NULL
    if (!skip_blank && any(counts == 0L, na.rm = TRUE)) {
      # Omit only physical blank lines outside quoted multiline values.
      if (length(counts) > import_cell_limit) stop("Import file exceeds 1000000 lines")
      seek(input, where = 0L)
      lines <- readLines(input, warn = FALSE, encoding = "UTF-8")
      if (length(lines) != length(counts)) stop("Cannot read the import file")
      keep <- is.na(counts) | counts > 0L
      lines <- lines[keep]
      counts <- counts[keep]
    }
    if (anyNA(counts)) counts <- counts[!is.na(counts)]
    records <- length(counts)
    if (!records) stop("Cannot read the import file")
    width <- max(counts)
    if (width > import_column_limit) stop("Import file exceeds 256 columns")
    # read.table treats one extra field as implicit row names when a header
    # is present. After it infers the width from its first five records it
    # can split extra fields into a new row. Short rows still use fill=TRUE.
    initial <- if (header) counts[[1L]] else max(counts[seq_len(min(5L, records))])
    if (width > initial) stop("Cannot read the import file")
    # read.table pushes its first few rows back twice. Reading a very long
    # header out of that buffer can take minutes. Check the same unquoted
    # names directly on a fresh connection before paying that cost.
    if (header && length(bytes) > import_header_limit) {
      source <- if (is.null(lines)) rawConnection(bytes) else textConnection(lines)
      labels <- tryCatch(scan(source, what = "", nmax = initial, sep = delimiter, quote = "\"",
                              strip.white = TRUE, blank.lines.skip = skip_blank, na.strings = character(),
                              comment.char = "", quiet = TRUE, encoding = "UTF-8"),
                         error = function(e) NULL, finally = close(source))
      if (is.null(labels)) stop("Cannot read the import file")
      import_header_size(labels)
    }
    if (commit && records > import_cell_limit %/% max(1L, width)) stop("Import file exceeds 1000000 cells")
    list(records = records - as.integer(header), skip_blank = skip_blank, lines = lines,
         skip = skip, delimiter = delimiter, decimal = decimal)
  }

  import_claim <- function(object_name, replace) {
    if (!exists(object_name, envir = .GlobalEnv, inherits = FALSE)) return(invisible(TRUE))
    if (bindingIsActive(object_name, .GlobalEnv) || bindingIsLocked(object_name, .GlobalEnv)) {
      stop("Cannot replace this binding")
    }
    if (!replace) {
      reply$errorCode <<- "importObjectExists"
      stop("Object already exists")
    }
    invisible(TRUE)
  }

  # Sheet names come from the workbook. The request may name one or give its
  # 1-based position. The generated call keeps that choice and does not turn
  # an index into a name, so a later reorder follows the same selector.
  excel_sheet <- function(request, sheets) {
    if (!"sheet" %in% names(request) || is.null(request[["sheet"]])) {
      return(list(value = NULL, name = sheets[[1L]], index = 1L))
    }
    value <- request[["sheet"]]
    if (is.character(value)) {
      if (length(value) != 1L || is.na(value) || !nzchar(value) || nchar(value, type = "bytes") > 256L ||
          Encoding(value) == "bytes" || !validUTF8(value) || grepl("[[:cntrl:]]", value)) {
        stop("Invalid Excel sheet")
      }
      index <- match(enc2utf8(value), sheets)
      if (is.na(index)) stop("Excel sheet was not found")
      return(list(value = sheets[[index]], name = sheets[[index]], index = index))
    }
    if (is.object(value) || !is.numeric(value) || length(value) != 1L || !is.finite(value) ||
        value < 1 || value != floor(value)) {
      stop("Invalid Excel sheet")
    }
    if (value > length(sheets)) stop("Excel sheet was not found")
    index <- as.integer(value)
    list(value = index, name = sheets[[index]], index = index)
  }

  excel_cell <- function(text) {
    found <- regexec("^\\$?([A-Za-z]{1,3})\\$?([1-9][0-9]{0,6})$", text)
    parts <- regmatches(text, found)[[1L]]
    if (length(parts) != 3L) stop("Invalid Excel range")
    letters <- toupper(parts[[2L]])
    column <- 0L
    for (i in seq_len(nchar(letters))) {
      column <- column * 26L + match(substr(letters, i, i), LETTERS)
    }
    row <- as.integer(parts[[3L]])
    if (column < 1L || column > 16384L || is.na(row) || row > 1048576L) stop("Invalid Excel range")
    c(column, row)
  }

  # Dollars are accepted and then removed. The call and the copied statement
  # both use the same A1:B2 text, so preview cells match a later run.
  excel_range <- function(request) {
    if (!"range" %in% names(request) || is.null(request[["range"]])) return(NULL)
    value <- text_field(request[["range"]], required = TRUE)
    if (nchar(value, type = "bytes") > 32L || !grepl("^[A-Za-z0-9:$]+$", value)) stop("Invalid Excel range")
    parts <- strsplit(value, ":", fixed = TRUE)[[1L]]
    if (length(parts) < 1L || length(parts) > 2L || endsWith(value, ":")) stop("Invalid Excel range")
    start <- excel_cell(parts[[1L]])
    if (length(parts) == 2L) {
      end <- excel_cell(parts[[2L]])
      if (end[[1L]] < start[[1L]] || end[[2L]] < start[[2L]]) stop("Invalid Excel range")
      width <- end[[1L]] - start[[1L]] + 1L
      if (width > import_column_limit) stop("Import file exceeds 256 columns")
      if (width * (end[[2L]] - start[[2L]] + 1L) > import_cell_limit) {
        stop("Excel range exceeds 1000000 cells")
      }
    }
    gsub("$", "", value, fixed = TRUE)
  }

  # readxl gives range precedence over n_max. Shorten the reader's
  # rectangle, never the range in the copied expression or the full read.
  excel_read_range <- function(range, header, n_max) {
    if (is.null(n_max) || !grepl(":", range, fixed = TRUE)) return(range)
    parts <- strsplit(range, ":", fixed = TRUE)[[1L]]
    first <- excel_cell(parts[[1L]])[[2L]]
    last <- first + n_max - as.integer(!header)
    if (excel_cell(parts[[2L]])[[2L]] <= last) return(range)
    sub("[0-9]+$", as.character(last), range)
  }

  excel_classes <- function(request) {
    if (!"colClasses" %in% names(request)) return(NULL)
    items <- request[["colClasses"]]
    if (!is.list(items) || !is.null(names(items)) || !length(items) || length(items) > import_column_limit) {
      stop("Invalid import column types")
    }
    allowed <- c("auto", "text", "numeric", "logical", "date")
    vapply(items, function(item) {
      value <- text_field(item, required = TRUE)
      if (!value %in% allowed) stop("Unsupported import column type")
      if (value == "auto") "guess" else value
    }, character(1L))
  }

  excel_sheet_names <- function(full) {
    sheets <- tryCatch(suppressWarnings(suppressMessages(readxl::excel_sheets(full))), error = function(e) NULL)
    if (!is.character(sheets) || !length(sheets) || length(sheets) > 256L || anyNA(sheets) ||
        anyDuplicated(sheets)) {
      stop("Cannot read the Excel workbook")
    }
    sheets <- enc2utf8(sheets)
    for (name in sheets) {
      if (!nzchar(name) || nchar(name, type = "bytes") > 256L || Encoding(name) == "bytes" ||
          !validUTF8(name) || grepl("[[:cntrl:]]", name)) {
        stop("Cannot read the Excel workbook")
      }
    }
    sheets
  }

  excel_size <- function(full) {
    info <- suppressWarnings(file.info(full, extra_cols = FALSE))
    size <- if (is.data.frame(info) && nrow(info) == 1L) info$size[[1L]] else NA_real_
    if (length(size) != 1L || is.na(size) || size <= 0) stop("Cannot read the Excel workbook")
    if (size > import_byte_limit) stop("Import file exceeds 8 MiB")
    invisible(TRUE)
  }

  excel_archive_limit <- function(full) {
    if (grepl("\\.xlsx$", full, ignore.case = TRUE)) {
      # readxl expands shared strings and sheet XML before applying n_max.
      # Inspect the ZIP directory without extracting any member to disk.
      entries <- tryCatch(suppressWarnings(utils::unzip(full, list = TRUE)), error = function(e) NULL)
      lengths <- entries$Length
      if (!is.numeric(lengths) || !length(lengths) || any(!is.finite(lengths)) || any(lengths < 0)) {
        stop("Cannot read the Excel workbook")
      }
      if (sum(as.double(lengths)) > 128 * 1024 * 1024) {
        stop("Excel workbook exceeds 128 MiB after decompression. Save the required sheets in a smaller workbook.")
      }
    }
    invisible(TRUE)
  }

  # Failures from readxl can quote the absolute path or a cell. Callers only
  # see a stable message. Warnings are muffled so a bad type does not copy
  # the cell text into the console log.
  excel_read <- function(full, sheet, range, header, markers, classes, n_max, skip) {
    args <- list(path = full, col_names = header, na = markers, trim_ws = FALSE, skip = skip,
                 progress = FALSE, .name_repair = "minimal")
    # Guessing from readxl's default first 1,000 rows can turn later
    # strings into NA. Inspect the selected rows, still bounding previews.
    if (is.null(classes) || "guess" %in% classes) {
      args$guess_max <- if (is.null(n_max)) 1048576L else n_max
    }
    if (!is.null(sheet)) args$sheet <- sheet
    if (!is.null(range)) args$range <- excel_read_range(range, header, n_max)
    if (!is.null(classes)) args$col_types <- classes
    if (!is.null(n_max)) args$n_max <- n_max
    result <- tryCatch(suppressWarnings(suppressMessages(do.call(readxl::read_excel, args))),
                       error = function(e) e)
    if (inherits(result, "error") || !is.data.frame(result)) {
      stop(if (is.null(range)) "Cannot read the Excel workbook" else "Cannot read the Excel range")
    }
    frame <- as.data.frame(result, optional = TRUE, stringsAsFactors = FALSE)
    if (!ncol(frame)) stop("Cannot read the Excel workbook")
    if (ncol(frame) > import_column_limit) stop("Import file exceeds 256 columns")
    if (nrow(frame) + as.integer(header) > import_cell_limit %/% ncol(frame)) {
      stop("Excel range exceeds 1000000 cells")
    }
    frame
  }

  # A small file can have millions of blank cells between populated rows.
  # n_max alone silently loses a distant last row. Materialize just one
  # column over the entire sheet to measure its height, including headers.
  # Explicit names also check the width when one col_type would be recycled.
  excel_sheet_limit <- function(full, sheet, width, header, skip) {
    args <- list(path = full, col_names = rep("V", width), skip = skip,
                 col_types = c("text", rep("skip", width - 1L)),
                 progress = FALSE, .name_repair = "minimal")
    if (!is.null(sheet)) args$sheet <- sheet
    probe <- tryCatch(suppressWarnings(suppressMessages(do.call(readxl::read_excel, args))),
                      error = function(e) NULL)
    if (!is.data.frame(probe) || ncol(probe) != 1L) {
      stop("Cannot verify Excel sheet dimensions. Select a range of up to 1000000 cells.")
    }
    cap <- import_cell_limit %/% width
    if (nrow(probe) > cap) stop("Excel range exceeds 1000000 cells")
    cap + as.integer(!header)
  }

  # A text read is the source of truth for "this cell had a value". readxl
  # turns an unparseable number or date into NA and only warns, so the typed
  # read alone cannot tell a blank cell from a rejected token.
  excel_types_fit <- function(chars, typed, classes) {
    if (!is.data.frame(chars) || !is.data.frame(typed) ||
        ncol(chars) != length(classes) || nrow(chars) != nrow(typed)) return(FALSE)
    for (j in seq_along(classes)) {
      original <- .subset2(chars, j)
      result <- .subset2(typed, j)
      kind <- classes[[j]]
      if (kind == "guess") next
      ok <- switch(kind,
        text = is.character(result) && !is.object(result),
        numeric = is.double(result) && !is.object(result),
        logical = is.logical(result),
        date = inherits(result, "POSIXct") || inherits(result, "Date"),
        FALSE)
      if (!isTRUE(ok)) return(FALSE)
      if (kind == "text") next
      missing <- is.na(result) & !is.na(original) & nzchar(original)
      if (kind == "numeric") missing <- missing & !(original %in% "NaN")
      if (any(missing, na.rm = TRUE)) return(FALSE)
    }
    TRUE
  }

  excel_prepare_names <- function(frame, header) {
    labels <- if (header) names(frame) else paste0("V", seq_len(ncol(frame)))
    if (length(labels) != ncol(frame)) stop("Cannot read the Excel workbook")
    labels <- enc2utf8(labels)
    for (label in labels) {
      if (length(label) != 1L || is.na(label) || Encoding(label) == "bytes" || !validUTF8(label) ||
          nchar(label, type = "bytes") > 4096L || grepl("[[:cntrl:]]", label)) {
        stop("Cannot read the Excel workbook")
      }
    }
    names(frame) <- labels
    frame
  }

  excel_columns <- function(frame) {
    lapply(seq_len(ncol(frame)), function(j) {
      column <- .subset2(frame, j)
      type <- if (inherits(column, "POSIXct") || inherits(column, "Date")) "date" else
        if (is.logical(column)) "logical" else if (is.integer(column)) "integer" else
          if (is.numeric(column) && !is.object(column)) "numeric" else "character"
      list(name = names(frame)[[j]], type = type)
    })
  }

  excel_statement <- function(object_name, relative, sheet, range, header, markers, classes, skip, selection) {
    args <- c(
      r_quote(relative),
      if (is.numeric(sheet)) paste0("sheet = ", sheet) else if (is.character(sheet)) paste0("sheet = ", r_quote(sheet)),
      if (!is.null(range)) paste0("range = ", r_quote(range)),
      if (skip) paste0("skip = ", skip),
      paste0("col_names = ", if (header) "TRUE" else "FALSE"),
      if (is.null(classes) || "guess" %in% classes) "guess_max = 1048576",
      if (!is.null(classes)) {
        paste0("col_types = c(", paste(vapply(classes, r_quote, character(1L)), collapse = ", "), ")")
      },
      if (length(markers)) {
        paste0("na = c(", paste(vapply(markers, r_quote, character(1L)), collapse = ", "), ")")
      } else "na = character()",
      "trim_ws = FALSE",
      "progress = FALSE",
      ".name_repair = \"minimal\""
    )
    call <- paste0("readxl::read_excel(", paste(args, collapse = ", "), ")")
    frame <- paste0("base::as.data.frame(", call, ", optional = TRUE, stringsAsFactors = FALSE)")
    if (!header) {
      frame <- paste0("local({ value <- ", frame,
                      "; names(value) <- paste0(\"V\", seq_len(ncol(value))); value })")
    }
    import_assignment(object_name, frame, selection)
  }

  publish_excel <- function(request, commit, relative) {
    header <- import_header(request)
    range <- excel_range(request)
    skip <- import_skip(request)
    if (skip && !is.null(range)) stop("Use either an Excel range or rows to skip")
    markers <- import_markers(request)
    selection <- import_fields(request, excel_classes(request), "guess")
    classes <- selection$classes
    sample_n <- import_sample_size(request)
    object_name <- import_object_name(request, required = commit)
    if (commit) import_claim(object_name, import_replace(request))
    full <- file.path(project, relative)
    excel_size(full)
    if (!requireNamespace("readxl", quietly = TRUE)) {
      stop("Install the readxl package and restart R.")
    }
    excel_archive_limit(full)
    sheets <- excel_sheet_names(full)
    # An empty cover sheet or an invalid sheet name must not hide the
    # remaining choices. Do not publish a sample or code when reading fails.
    if (!commit) on.exit({
      if (is.null(reply$importPreview)) reply$excelSheets <<- as.list(sheets)
    }, add = TRUE)
    chosen <- excel_sheet(request, sheets)
    # Without an explicit rectangle, readxl measures the width only in
    # the rows it sees. A merged heading or a blank first row can hide a
    # later column. Use the same bounded window for preview, type checks
    # and the whole-sheet width probe. A range already fixes the width.
    window <- if (is.null(range)) max(32L, sample_n + 1L) else sample_n + 1L
    n_max <- if (commit) NULL else window
    if (is.null(range) && (commit || !is.null(classes))) {
      width <- ncol(excel_read(full, chosen$value, NULL, header, markers, NULL, window, skip))
      if (commit) n_max <- excel_sheet_limit(full, chosen$value, width, header, skip)
    } else if (!is.null(classes)) {
      # A valid rectangle can start with a completely empty row.
      corners <- strsplit(range, ":", fixed = TRUE)[[1L]]
      width <- excel_cell(corners[[length(corners)]])[[1L]] - excel_cell(corners[[1L]])[[1L]] + 1L
    }
    if (is.null(classes)) {
      frame <- excel_read(full, chosen$value, range, header, markers, NULL, n_max, skip)
    } else {
      import_check_fields(selection, width = width)
      if (width != length(classes)) stop("Import column types do not match the file")
      chars <- excel_read(full, chosen$value, range, header, markers, rep("text", length(classes)), n_max, skip)
      if (header) import_check_fields(selection, names(chars))
      frame <- excel_read(full, chosen$value, range, header, markers, classes, n_max, skip)
      if (!excel_types_fit(chars, frame, classes)) stop("Cannot read the import file")
    }
    truncated <- FALSE
    if (!commit && nrow(frame) > sample_n) {
      truncated <- TRUE
      frame <- frame[seq_len(sample_n), , drop = FALSE]
    }
    frame <- excel_prepare_names(frame, header)
    view <- import_project(frame, excel_columns(frame), selection)
    frame <- view$frame
    statement <- excel_statement(object_name, relative, chosen$value, range, header, markers, classes, skip, selection)
    payload <- list(code = statement, columns = view$columns, sheets = as.list(sheets),
                    sheet = chosen$name, sheetIndex = chosen$index)
    if (!commit) payload$sourceColumns <- view$sourceColumns
    if (commit) {
      base::assign(object_name, frame, envir = .GlobalEnv)
      payload$rowCount <- nrow(frame)
      payload$columnCount <- ncol(frame)
    } else {
      payload$sampled <- nrow(frame)
      payload$truncated <- truncated
      payload$rows <- import_rows(frame)
    }
    reply$importPreview <<- payload
    if (commit) reply$imported <<- object_name
    invisible(TRUE)
  }

  # These formats already declare their variables, formats and missing-value
  # conventions. Do not run their columns through CSV inference or coercion.
  publish_haven <- function(request, commit, relative, reader) {
    fail <- function(message, code = "importHavenRead") {
      reply$errorCode <<- code
      stop(message, call. = FALSE)
    }
    if (!import_header(request) || length(request[["naStrings"]]) ||
        any(c("delimiter", "decimal", "skip", "sheet", "range", "colClasses", "fields", "catalog") %in% names(request))) {
      stop("Statistical files use their stored column definitions")
    }
    sample_n <- import_sample_size(request)
    object_name <- import_object_name(request, required = commit)
    if (commit) import_claim(object_name, import_replace(request))
    encoding <- NULL
    if ("encoding" %in% names(request)) {
      if (reader == "read_xpt") stop("The XPT reader does not accept an encoding")
      encoding <- tryCatch(import_encoding(request), error = function(e) {
        fail("Unknown import encoding", "importHavenEncoding")
      })
    }
    catalog <- catalog_encoding <- NULL
    if ("catalogFile" %in% names(request)) {
      catalog <- request[["catalogFile"]]
      if (!project_plot_file(catalog) || grepl(":", catalog, fixed = TRUE) ||
          !grepl("\\.sas7bcat$", catalog, ignore.case = TRUE)) {
        fail("Choose a SAS format catalog in the project", "importCatalogPath")
      }
    }
    if ("catalogEncoding" %in% names(request)) {
      if (is.null(catalog)) fail("Choose a SAS format catalog first", "importCatalogPath")
      catalog_encoding <- tryCatch(import_encoding(list(encoding = request[["catalogEncoding"]])),
        error = function(e) fail("Unknown catalog encoding", "importCatalogEncoding"))
    }
    full <- file.path(project, relative)
    size <- suppressWarnings(file.size(full))
    if (!is.finite(size) || size <= 0) fail("Cannot read the statistical data file")
    if (size > import_byte_limit) fail("Import file exceeds 8 MiB", "importHavenLimit")
    if (!requireNamespace("haven", quietly = TRUE)) {
      fail("Install the haven package in the current R library.", "importHavenMissing")
    }
    # Pass a single bounded snapshot to both reads. This also prevents
    # readr from interpreting the file name as a URL or compression wrapper.
    bytes <- tryCatch(readBin(full, "raw", n = size + 1L), error = function(e) NULL)
    if (length(bytes) != size) fail("Cannot read the statistical data file")
    args <- list(bytes, .name_repair = "minimal")
    if (!is.null(encoding)) args$encoding <- encoding
    if (reader == "read_sav") args$user_na <- TRUE
    # Never search for a sibling catalog. Only the explicitly selected
    # project file is read, under the same byte budget as the dataset.
    if (!is.null(catalog)) {
      source <- file.path(project, catalog)
      available <- suppressWarnings(file.size(source))
      if (!is.finite(available) || available <= 0) fail("Cannot read the SAS format catalog", "importCatalogRead")
      if (available > import_byte_limit - size) fail("SAS files exceed 8 MiB in total", "importCatalogLimit")
      blob <- tryCatch(readBin(source, "raw", n = available + 1L), error = function(e) NULL)
      if (length(blob) != available) fail("Cannot read the SAS format catalog", "importCatalogRead")
      args$catalog_file <- blob
      if (!is.null(catalog_encoding)) args$catalog_encoding <- catalog_encoding
    }
    # ReadStat can return strings marked UTF-8 even when their bytes are
    # invalid. JSON would show replacement characters and R would retain
    # unreadable text. Check value-label names as well as stored values.
    check_text <- function(value) {
      if (is.character(value) && (!all(validUTF8(value)) || any(Encoding(value) == "bytes"))) {
        fail("Invalid text in the statistical data file. Check the character encoding.")
      }
    }
    read <- function(rows) {
      frame <- tryCatch({
        value <- do.call(getExportedValue("haven", reader), c(args, list(n_max = rows)))
        base::as.data.frame(value, optional = TRUE, stringsAsFactors = FALSE)
      }, warning = function(w) NULL, error = function(e) NULL)
      if (!is.data.frame(frame) || !ncol(frame) || nrow(frame) > rows || anyNA(names(frame))) {
        if (!is.null(catalog)) fail("Cannot read the SAS data and format catalog", "importCatalogRead")
        fail("Cannot read the statistical data file")
      }
      if (ncol(frame) > import_column_limit) fail("Import file exceeds 256 columns", "importHavenLimit")
      check_text(names(frame))
      check_text(attr(frame, "label", exact = TRUE))
      for (column in frame) {
        check_text(column)
        for (field in attributes(column)) {
          check_text(field)
          check_text(names(field))
        }
      }
      frame
    }
    schema <- read(0L)
    width <- ncol(schema)
    cap <- if (commit) import_cell_limit %/% width else sample_n
    frame <- read(cap + 1L)
    if (!identical(names(frame), names(schema))) fail("Inconsistent statistical data columns")
    if (commit && nrow(frame) > cap) fail("Import file exceeds 1000000 cells", "importHavenLimit")
    if (utils::object.size(frame) > 64 * 1024^2) {
      fail("Statistical data exceeds 64 MiB in memory", "importHavenLimit")
    }
    columns <- lapply(seq_len(width), function(j) {
      column_header(names(frame)[[j]], .subset2(frame, j), NULL, j)
    })
    call <- paste0("base::as.data.frame(haven::", reader, "(", r_quote(paste0("./", relative)),
                   if (!is.null(catalog)) paste0(", catalog_file = ", r_quote(paste0("./", catalog))),
                   if (!is.null(encoding)) paste0(", encoding = ", r_quote(encoding)),
                   if (!is.null(catalog_encoding)) paste0(", catalog_encoding = ", r_quote(catalog_encoding)),
                   if (reader == "read_sav") ", user_na = TRUE",
                   ', .name_repair = "minimal"), optional = TRUE, stringsAsFactors = FALSE)')
    payload <- list(code = import_assignment(object_name, call), columns = columns)
    if (!is.null(catalog)) {
      matched <- sum(vapply(frame, function(x) length(attr(x, "labels", exact = TRUE)) > 0L, logical(1L)))
      if (!matched) fail("No value labels matched this dataset", "importCatalogNoMatch")
      payload$catalogColumns <- matched
    }
    if (commit) {
      payload$rowCount <- nrow(frame)
      payload$columnCount <- width
      import_claim(object_name, import_replace(request))
      base::assign(object_name, frame, envir = .GlobalEnv)
      reply$imported <<- object_name
    } else {
      payload$truncated <- nrow(frame) > sample_n
      if (payload$truncated) frame <- frame[seq_len(sample_n), , drop = FALSE]
      payload$sampled <- nrow(frame)
      payload$rows <- import_rows(frame)
      if (sum(nchar(payload$rows, type = "bytes"), na.rm = TRUE) > import_byte_limit) {
        fail("Statistical data preview exceeds 8 MiB", "importHavenLimit")
      }
    }
    reply$importPreview <<- payload
    invisible(TRUE)
  }

  publish_import <- function(request, commit) {
    relative <- text_field(request[["path"]], required = TRUE)
    if (!project_plot_file(relative)) stop("Import file must be a regular file inside the project")
    if (grepl("\\.sas7bcat$", relative, ignore.case = TRUE) ||
        (any(c("catalogFile", "catalogEncoding") %in% names(request)) &&
         !grepl("\\.sas7bdat$", relative, ignore.case = TRUE))) {
      stop("SAS format catalogs require a .sas7bdat dataset")
    }
    if (grepl("\\.(xlsm|xlsb)$", relative, ignore.case = TRUE)) stop("This Excel format is not supported")
    if (grepl("\\.(xls|xlsx)$", relative, ignore.case = TRUE)) {
      publish_excel(request, commit, relative)
      return(invisible(TRUE))
    }
    reader <- switch(tolower(tools::file_ext(relative)),
                     sas7bdat = "read_sas", xpt = "read_xpt", sav = "read_sav",
                     zsav = "read_sav", dta = "read_dta", NULL)
    if (!is.null(reader)) return(publish_haven(request, commit, relative, reader))
    header <- import_header(request)
    delimiter <- import_delimiter(request)
    encoding <- import_encoding(request)
    markers <- import_markers(request)
    selection <- import_fields(request, import_classes(request), NA_character_)
    classes <- selection$classes
    sample_n <- import_sample_size(request)
    object_name <- import_object_name(request, required = commit)
    if (commit) import_claim(object_name, import_replace(request))
    full <- file.path(project, relative)
    layout <- import_bytes(full, encoding, delimiter, header, commit, import_skip(request), import_decimal(request))
    delimiter <- layout$delimiter
    records <- layout$records
    nrows <- if (commit) records + 1L else if (header) sample_n + 1L else max(5L, sample_n + 1L)
    chars <- NULL
    if (!is.null(classes)) {
      chars <- import_read(full, header, delimiter, encoding, markers, "character", nrows, layout)
      if (inherits(chars, "error") || !is.data.frame(chars)) stop("Cannot read the import file")
      if (ncol(chars) > import_column_limit) stop("Import file exceeds 256 columns")
      import_check_fields(selection, names(chars))
      if (length(classes) != ncol(chars)) stop("Import column types do not match the file")
    }
    frame <- import_read(full, header, delimiter, encoding, markers, classes, nrows, layout)
    if (inherits(frame, "error") || !is.data.frame(frame)) stop("Cannot read the import file")
    if (nrow(frame) != min(records, nrows)) stop("Cannot read the import file")
    if (ncol(frame) > import_column_limit) stop("Import file exceeds 256 columns")
    if (!is.null(classes) && !import_types_fit(chars, frame, classes)) stop("Cannot read the import file")
    truncated <- FALSE
    if (!commit && nrow(frame) > sample_n) {
      truncated <- TRUE
      frame <- frame[seq_len(sample_n), , drop = FALSE]
    }
    view <- import_project(frame, import_columns(frame), selection)
    frame <- view$frame
    statement <- import_statement(object_name, relative, header, delimiter, encoding, markers, classes, layout, selection)
    if (commit) base::assign(object_name, frame, envir = .GlobalEnv)
    payload <- list(code = statement, columns = view$columns, delimiter = delimiter)
    if (!commit) payload$sourceColumns <- view$sourceColumns
    if (commit) {
      payload$rowCount <- nrow(frame)
      payload$columnCount <- ncol(frame)
    } else {
      payload$sampled <- nrow(frame)
      payload$truncated <- truncated
      payload$rows <- import_rows(frame)
    }
    reply$importPreview <<- payload
    if (commit) reply$imported <<- object_name
    invisible(TRUE)
  }

  # A background job is another Rscript --vanilla process. jobStart can copy
  # an explicit list of ordinary foreground values into that new process.
  # Unnamed values, active bindings, promises, locked bindings, and objects
  # that would carry another environment stay out. A request to send every
  # object is refused. The copy does not change foreground bindings and does
  # not read .Rprofile. A rerun does not take the list, and a job that has
  # already started is not given it. Launch, preview, and rerun do not copy
  # the job's assignments back. A later jobImport with an explicit name list
  # copies only those finished ordinary values. Its stdin is closed, so it
  # cannot read session requests. On Unix it also gets its own process group,
  # so a foreground interrupt is not delivered to it. Cancel, stop, and a
  # normal process exit still terminate it.
  jobs <- list()
  job_seq <- 0L
  job_limit <- 8L
  # Names past this cap are omitted from the object list. That list never
  # stores values, so a preview cannot force a promise by reading it.
  # Ordinary values are written beside it and unserialized only when a copy
  # names them. Active bindings and promises are not written and are not
  # forced. The child may record an integer percent. That name stays off its
  # global environment. Copying does not run .Rprofile, load history, or
  # restore a workspace.
  job_object_limit <- 1024L
  job_value_limit <- 8L * 1024L * 1024L
  job_values_limit <- 32L * 1024L * 1024L
  job_wrapper_lines <- c(
    "local({",
    "  args <- commandArgs(trailingOnly = TRUE)",
    "  if (length(args) != 4L) quit(save = \"no\", status = 2L)",
    "  status <- 0L",
    "  kept_serialize <- base::serialize",
    "  kept_get <- base::get",
    "  kept_writeBin <- base::writeBin",
    "  kept_writeLines <- base::writeLines",
    "  kept_file <- base::file",
    "  kept_close <- base::close",
    "  for (kept_name in c('kept_serialize', 'kept_get', 'kept_writeBin', 'kept_writeLines', 'kept_file', 'kept_close')) {",
    "    lockBinding(kept_name, environment())",
    "  }",
    "  progress_file <- sub('[.]exit$', '.progress', args[[2L]])",
    "  if (grepl('^job-[0-9]+[.]exit$', basename(args[[2L]])) &&",
    "      identical(dirname(progress_file), dirname(args[[2L]])) &&",
    "      grepl('^job-[0-9]+[.]progress$', basename(progress_file))) {",
    "    progress_env <- new.env(parent = baseenv())",
    "    progress_env$jobSetProgress <- function(value) {",
    "      ok <- !is.object(value) && is.numeric(value) && length(value) == 1L &&",
    "        is.finite(value) && value >= 0 && value <= 100 && value == floor(value)",
    "      if (!isTRUE(ok)) return(invisible(NULL))",
    "      link <- suppressWarnings(Sys.readlink(progress_file))",
    "      if (length(link) == 1L && !is.na(link) && nzchar(link)) return(invisible(NULL))",
    "      info <- suppressWarnings(file.info(progress_file, extra_cols = FALSE))",
    "      if (length(info$isdir) != 1L || is.na(info$isdir[[1L]]) || isTRUE(info$isdir[[1L]])) return(invisible(NULL))",
    "      tryCatch(writeLines(as.character(as.integer(value)), progress_file, useBytes = TRUE),",
    "               error = function(e) NULL)",
    "      invisible(NULL)",
    "    }",
    "    suppressWarnings(attach(progress_env, name = 'tools:openide-job', warn.conflicts = FALSE))",
    "  }",
    "  tryCatch({",
    "    input <- args[[4L]]",
    "    if (nzchar(input)) {",
    "      expected <- sub('[.]exit$', '.input', args[[2L]])",
    "      if (!identical(input, expected) ||",
    "          !grepl('^job-[0-9]+[.]input$', basename(input)) ||",
    "          !identical(dirname(input), dirname(args[[2L]]))) stop('Job input is unreadable')",
    "      ilink <- suppressWarnings(base::Sys.readlink(input))",
    "      if (length(ilink) == 1L && !is.na(ilink) && nzchar(ilink)) stop('Job input is unreadable')",
    "      iinfo <- suppressWarnings(base::file.info(input, extra_cols = FALSE))",
    "      if (length(iinfo$isdir) != 1L || is.na(iinfo$isdir[[1L]]) || isTRUE(iinfo$isdir[[1L]])) stop('Job input is unreadable')",
    "      isize <- iinfo$size[[1L]]",
    "      if (length(isize) != 1L || is.na(isize) || isize < 0) stop('Job input is unreadable')",
    paste0("      if (isize > ", job_values_limit, "L) stop('Job input is unreadable')"),
    "      if (isize > 0) {",
    "        raw <- base::readBin(input, 'raw', n = isize + 1L)",
    "        if (length(raw) != isize) stop('Job input is unreadable')",
    "        nl <- match(as.raw(10L), raw)",
    "        if (length(nl) != 1L || is.na(nl) || nl < 2L) stop('Job input is unreadable')",
    "        header <- rawToChar(raw[seq_len(nl - 1L)])",
    "        if (!identical(header, 'openide-job-input-v1')) stop('Job input is unreadable')",
    "        pos <- nl + 1L",
    "        nraw <- length(raw)",
    "        seen <- character()",
    "        records <- 0L",
    "        while (pos <= nraw) {",
    "          records <- records + 1L",
    paste0("          if (records > ", job_object_limit, "L) stop('Job input is unreadable')"),
    "          if (pos + 3L > nraw) stop('Job input is unreadable')",
    "          name_len <- base::readBin(raw[pos:(pos + 3L)], what = 'integer', n = 1L, size = 4L, endian = 'little', signed = TRUE)",
    "          pos <- pos + 4L",
    "          if (length(name_len) != 1L || is.na(name_len) || name_len < 1L || name_len > 256L) stop('Job input is unreadable')",
    "          if (pos + name_len - 1L > nraw) stop('Job input is unreadable')",
    "          name_raw <- raw[pos:(pos + name_len - 1L)]",
    "          pos <- pos + name_len",
    "          if (pos + 3L > nraw) stop('Job input is unreadable')",
    "          payload_len <- base::readBin(raw[pos:(pos + 3L)], what = 'integer', n = 1L, size = 4L, endian = 'little', signed = TRUE)",
    "          pos <- pos + 4L",
    paste0("          if (length(payload_len) != 1L || is.na(payload_len) || payload_len < 1L || payload_len > ", job_value_limit, "L) stop('Job input is unreadable')"),
    "          if (pos + payload_len - 1L > nraw) stop('Job input is unreadable')",
    "          if (any(name_raw == as.raw(0L))) stop('Job input is unreadable')",
    "          name <- rawToChar(name_raw)",
    "          if (!base::validUTF8(name)) stop('Job input is unreadable')",
    "          Encoding(name) <- 'UTF-8'",
    "          name <- base::enc2utf8(name)",
    "          if (!nzchar(name) || base::nchar(name, type = 'bytes') > 256L || grepl('[[:cntrl:]]', name) || name %in% seen) stop('Job input is unreadable')",
    "          seen <- c(seen, name)",
    "          blob <- raw[pos:(pos + payload_len - 1L)]",
    "          pos <- pos + payload_len",
    "          value <- base::unserialize(blob)",
    "          if (identical(typeof(value), 'promise') || base::is.environment(value) || base::is.function(value) || base::is.language(value) || base::is.pairlist(value)) stop('Job input is unreadable')",
    "          base::assign(name, value, envir = globalenv())",
    "        }",
    "        if (pos != nraw + 1L) stop('Job input is unreadable')",
    "      }",
    "    }",
    "    setwd(args[[3L]])",
    "    sys.source(args[[1L]], envir = globalenv())",
    "  }, error = function(e) {",
    "    message(conditionMessage(e))",
    "    status <<- 1L",
    "  })",
    "  tryCatch(local({",
    "    exit <- args[[2L]]",
    "    objects <- sub('[.]exit$', '.objects', exit)",
    "    values <- sub('[.]exit$', '.values', exit)",
    "    if (!grepl('^job-[0-9]+[.]exit$', basename(exit)) || !identical(dirname(objects), dirname(exit))) return()",
    "    link <- suppressWarnings(Sys.readlink(objects))",
    "    info <- suppressWarnings(file.info(objects, extra_cols = FALSE))",
    "    if ((length(link) == 1L && !is.na(link) && nzchar(link)) ||",
    "        length(info$isdir) != 1L || is.na(info$isdir[[1L]]) || isTRUE(info$isdir[[1L]])) return()",
    "    values_ok <- grepl('^job-[0-9]+[.]values$', basename(values)) && identical(dirname(values), dirname(exit))",
    "    if (values_ok) {",
    "      vlink <- suppressWarnings(Sys.readlink(values))",
    "      vinfo <- suppressWarnings(file.info(values, extra_cols = FALSE))",
    "      if ((length(vlink) == 1L && !is.na(vlink) && nzchar(vlink)) ||",
    "          length(vinfo$isdir) != 1L || is.na(vinfo$isdir[[1L]]) || isTRUE(vinfo$isdir[[1L]])) values_ok <- FALSE",
    "    }",
    "    found <- ls(envir = globalenv(), all.names = TRUE)",
    paste0("    truncated <- length(found) > ", job_object_limit, "L"),
    paste0("    if (truncated) found <- utils::head(found, ", job_object_limit, "L)"),
    "    lines <- 'openide-job-objects-v1'",
    "    payloads <- list()",
    "    payload_names <- character()",
    "    written <- nchar('openide-job-values-v1', type = 'bytes') + 1L",
    "    for (name in found) {",
    "      if (!is.character(name) || length(name) != 1L || is.na(name) || !nzchar(name)) next",
    "      if (nchar(name, type = 'bytes') > 256L || Encoding(name) == 'bytes' || !validUTF8(name)) next",
    "      if (grepl('[[:cntrl:]]', name)) next",
    "      kind <- 'value'",
    "      if (bindingIsActive(name, globalenv())) {",
    "        kind <- 'active'",
    "      } else {",
    "        frame <- new.env(hash = FALSE, parent = emptyenv())",
    "        copied <- tryCatch({",
    "          .Internal(importIntoEnv(frame, 'item', globalenv(), name))",
    "          TRUE",
    "        }, error = function(e) FALSE)",
    "        if (!isTRUE(copied)) {",
    "          kind <- 'promise'",
    "        } else {",
    "          value <- substitute(item, frame)",
    "          if ((is.call(value) || is.symbol(value)) && !is.object(value)) {",
    "            kind <- 'promise'",
    "          } else if (isTRUE(values_ok)) {",
    "            blob <- tryCatch(kept_serialize(kept_get('item', envir = frame, inherits = FALSE), NULL, version = 2), error = function(e) NULL)",
    paste0("            if (is.raw(blob) && length(blob) >= 1L && length(blob) <= ", job_value_limit, "L) {"),
    "              name_bytes <- charToRaw(enc2utf8(name))",
    "              extra <- 8L + length(name_bytes) + length(blob)",
    paste0("              if (written + extra <= ", job_values_limit, "L) {"),
    "                payloads[[length(payloads) + 1L]] <- blob",
    "                payload_names[[length(payload_names) + 1L]] <- name",
    "                written <- written + extra",
    "              }",
    "            }",
    "          }",
    "        }",
    "      }",
    "      lines <- c(lines, paste(kind, encodeString(enc2utf8(name), quote = '\"'), sep = '\\t'))",
    "    }",
    "    if (truncated) lines <- c(lines, 'truncated')",
    "    con <- kept_file(objects, open = 'wb')",
    "    on.exit(kept_close(con), add = TRUE)",
    "    kept_writeLines(lines, con, useBytes = TRUE)",
    "    if (isTRUE(values_ok)) {",
    "      vcon <- kept_file(values, open = 'wb')",
    "      on.exit(kept_close(vcon), add = TRUE)",
    "      kept_writeLines('openide-job-values-v1', vcon, useBytes = TRUE)",
    "      for (i in seq_along(payloads)) {",
    "        name_bytes <- charToRaw(enc2utf8(payload_names[[i]]))",
    "        blob <- payloads[[i]]",
    "        kept_writeBin(as.integer(length(name_bytes)), vcon, size = 4L, endian = 'little')",
    "        kept_writeBin(name_bytes, vcon)",
    "        kept_writeBin(as.integer(length(blob)), vcon, size = 4L, endian = 'little')",
    "        kept_writeBin(blob, vcon)",
    "      }",
    "    }",
    "  }), error = function(e) NULL)",
    "  kept_writeLines(as.character(status), args[[2L]])",
    "})",
    "quit(save = \"no\")"
  )

  # Linux may leave an exited job in /proc until the shell's replacement
  # parent reaps it. psnice still succeeds for zombies. Remember the start
  # time too, so cancellation cannot target a later owner of the same PID.
  job_procfs <- identical(Sys.info()[["sysname"]], "Linux") && file.exists("/proc/self/stat")
  job_pid_start <- function(pid) {
    if (!job_procfs) return(NULL)
    stat <- suppressWarnings(tryCatch(readBin(file.path("/proc", pid, "stat"), "raw", n = 4096L),
                                      error = function(e) raw()))
    # comm (field 2) may itself contain spaces, newlines and parentheses.
    end <- which(stat == charToRaw(")"))
    if (!length(end)) return(NA_character_)
    begin <- end[[length(end)]] + 2L
    if (begin > length(stat)) return(NA_character_)
    fields <- strsplit(rawToChar(stat[begin:length(stat)]), " ", fixed = TRUE)[[1L]]
    # State is field 3 and start time is field 22, in clock ticks.
    if (length(fields) < 20L || fields[[1L]] %in% c("Z", "X", "x") ||
        !grepl("^[0-9]+$", fields[[20L]])) return(NA_character_)
    fields[[20L]]
  }

  job_alive <- function(job) {
    pid <- job$pid
    if (!is.numeric(pid) || length(pid) != 1L || is.na(pid) || !is.finite(pid) || pid <= 0) return(FALSE)
    if (job_procfs) {
      return(!is.null(job$pidStart) && !is.na(job$pidStart) && identical(job$pidStart, job_pid_start(pid)))
    }
    # Signal 0 is a terminate call on Windows. psnice only queries priority.
    !is.na(suppressWarnings(tools::psnice(as.integer(pid))))
  }

  job_kill <- function(job) {
    if (!job_alive(job)) return(invisible())
    pid <- as.integer(job$pid)
    tools::pskill(pid, tools::SIGTERM)
    deadline <- proc.time()[[3L]] + 1
    repeat {
      if (!job_alive(job)) return(invisible())
      if (proc.time()[[3L]] >= deadline) break
      base::Sys.sleep(0.02)
    }
    signal <- tools::SIGKILL
    if (is.na(signal)) signal <- tools::SIGTERM
    if (!job_alive(job)) return(invisible())
    tools::pskill(pid, signal)
    end <- proc.time()[[3L]] + 0.2
    repeat {
      if (!job_alive(job)) return(invisible())
      if (proc.time()[[3L]] >= end) return(invisible())
      base::Sys.sleep(0.02)
    }
  }

  job_private_file <- function(id, ext) {
    path <- file.path(output_dir, paste0("job-", id, ".", ext))
    link <- suppressWarnings(Sys.readlink(path))
    if (length(link) == 1L && !is.na(link) && nzchar(link)) stop("Cannot create the job log")
    path
  }

  job_wrapper <- function() {
    path <- file.path(output_dir, "job-wrapper.R")
    link <- suppressWarnings(Sys.readlink(path))
    if (length(link) == 1L && !is.na(link) && nzchar(link)) stop("Cannot prepare the job runner")
    if (!file.exists(path)) writeLines(job_wrapper_lines, path, useBytes = TRUE)
    path
  }

  job_directory <- function(request) {
    if (!"directory" %in% names(request)) return(list(relative = "", full = project))
    relative <- text_field(request[["directory"]], required = TRUE)
    if (!is.character(relative) || length(relative) != 1L || is.na(relative) || !nzchar(relative) ||
        nchar(relative, "bytes") > 4096L || Encoding(relative) == "bytes" || !validUTF8(relative) ||
        grepl("[[:cntrl:]\\\\]", relative) || startsWith(relative, "/") || grepl("^[A-Za-z]:", relative)) {
      stop("Job directory must be a real directory inside the project")
    }
    parts <- strsplit(relative, "/", fixed = TRUE)[[1L]]
    if (!length(parts) || any(!nzchar(parts) | parts %in% c(".", ".."))) {
      stop("Job directory must be a real directory inside the project")
    }
    full <- file.path(project, relative)
    link <- suppressWarnings(Sys.readlink(full))
    if (length(link) == 1L && !is.na(link) && nzchar(link)) {
      stop("Job directory must be a real directory inside the project")
    }
    info <- suppressWarnings(file.info(full, extra_cols = FALSE))
    if (is.na(info$isdir[1L]) || !isTRUE(info$isdir[1L])) {
      stop("Job directory must be a real directory inside the project")
    }
    root <- tryCatch(normalizePath(project, winslash = "/", mustWork = TRUE), error = function(e) "")
    normalized <- tryCatch(normalizePath(full, winslash = "/", mustWork = TRUE), error = function(e) "")
    if (!nzchar(root) || !nzchar(normalized) || !startsWith(normalized, paste0(root, "/"))) {
      stop("Job directory must be a real directory inside the project")
    }
    list(relative = relative, full = normalized)
  }

  # The stored directory is not a new request field. An empty string is the
  # project root. A directory that later became a symlink is rejected here,
  # before a rerun can start.
  job_recorded_directory <- function(relative) {
    if (!is.character(relative) || length(relative) != 1L || is.na(relative)) {
      stop("Job directory must be a real directory inside the project")
    }
    if (!nzchar(relative)) {
      full <- tryCatch(normalizePath(project, winslash = "/", mustWork = TRUE), error = function(e) "")
      if (!nzchar(full)) stop("Job directory must be a real directory inside the project")
      return(list(relative = "", full = full))
    }
    job_directory(list(directory = relative))
  }

  job_name <- function(request, path) {
    if (!"name" %in% names(request) || !nzchar(text_field(request[["name"]]))) return(basename(path))
    name <- text_field(request[["name"]], required = TRUE)
    if (nchar(name, type = "bytes") > 256L || Encoding(name) == "bytes" || !validUTF8(name) ||
        grepl("[[:cntrl:]]", name)) stop("Invalid job name")
    name
  }

  job_script <- function(path) {
    if (!project_plot_file(path) || !grepl("\\.[Rr]$", path)) {
      stop("Job script must be a regular R file inside the project")
    }
    normalizePath(file.path(project, path), winslash = "/", mustWork = TRUE)
  }

  job_store <- function(job) jobs[[as.character(job$id)]] <<- job

  job_forget_pid <- function(job) {
    if (is.character(job$pidfile) && length(job$pidfile) == 1L && nzchar(job$pidfile)) {
      unlink(job$pidfile, expand = FALSE)
    }
    job
  }

  job_log <- function(path) {
    link <- suppressWarnings(Sys.readlink(path))
    if (length(link) == 1L && !is.na(link) && nzchar(link)) return("")
    info <- suppressWarnings(file.info(path, extra_cols = FALSE))
    if (length(info$size) != 1L || is.na(info$size) || info$size <= 0) return("")
    # A long-running job can print far more than one reply can hold. Keep
    # the latest output, including the final error, without reading the file
    # from the beginning. Start on a UTF-8 character boundary.
    limit <- 256L * 1024L
    if (info$size <= limit) return(read_stream(path))
    stream <- file(path, "rb")
    on.exit(close(stream), add = TRUE)
    offset <- info$size - limit
    seek(stream, where = offset, origin = "start")
    for (b in as.integer(readBin(stream, "raw", n = 3L))) {
      if (b < 0x80 || b > 0xbf) break
      offset <- offset + 1L
    }
    seek(stream, where = offset, origin = "start")
    paste0("\u2026\n", read_stream(stream))
  }

  job_elapsed <- function(job) {
    end <- if (is.null(job$ended)) Sys.time() else job$ended
    ms <- as.numeric(difftime(end, job$started, units = "secs")) * 1000
    if (!is.finite(ms) || ms < 0) ms <- 0
    as.integer(min(ms, .Machine$integer.max))
  }

  # One integer percent. The bytes are not parsed as R, and a missing or
  # unreadable file is not reported as zero.
  job_progress <- function(path) {
    if (!is.character(path) || length(path) != 1L || is.na(path) || !nzchar(path)) return(NULL)
    link <- suppressWarnings(Sys.readlink(path))
    if (length(link) == 1L && !is.na(link) && nzchar(link)) return(NULL)
    info <- suppressWarnings(file.info(path, extra_cols = FALSE))
    if (length(info$isdir) != 1L || is.na(info$isdir[[1L]]) || isTRUE(info$isdir[[1L]])) return(NULL)
    size <- info$size[[1L]]
    if (length(size) != 1L || is.na(size) || size <= 0 || size > 16L) return(NULL)
    raw <- readBin(path, "raw", n = size + 1L)
    if (length(raw) != size || any(raw == as.raw(0L))) return(NULL)
    text <- rawToChar(raw)
    text <- gsub("\r\n", "", text, fixed = TRUE)
    text <- gsub("\n", "", text, fixed = TRUE)
    text <- gsub("\r", "", text, fixed = TRUE)
    if (!grepl("^(0|[1-9][0-9]?|100)$", text)) return(NULL)
    as.integer(text)
  }

  job_public <- function(job) {
    alive <- if (identical(job$state, "running")) job_alive(job) else isTRUE(job$alive)
    result <- list(id = job$id, name = job$name, state = job$state, alive = alive,
                   elapsed = job_elapsed(job), path = job$path, directory = job$directory,
                   log = job_log(job$log))
    recorded <- job_progress(job$progress)
    if (!is.null(recorded)) result$progress <- recorded
    result
  }

  job_reap <- function(job) {
    if (!identical(job$state, "running")) return(job)
    # The exit file can precede process exit. A status poll must not hold
    # the foreground console until the child exits or let another launch
    # replace its PID while it is still alive.
    if (job_alive(job)) return(job)
    job$state <- "failed"
    if (file.exists(job$exit)) {
      text <- readLines(job$exit, warn = FALSE, n = 1L)
      if (length(text) && identical(text[[1L]], "0")) job$state <- "finished"
    }
    job$alive <- FALSE
    job$ended <- Sys.time()
    job_store(job_forget_pid(job))
  }

  job_cancel <- function(job) {
    if (!identical(job$state, "running")) return(job)
    job_kill(job)
    # Keep the PID and running state on failure. Stop can then be retried,
    # and the session finalizer still knows about this process.
    if (job_alive(job)) return(job)
    job$state <- "cancelled"
    job$ended <- Sys.time()
    job$alive <- FALSE
    unlink(c(job$input, job$values, job$objects, job$exit), expand = FALSE)
    job_store(job_forget_pid(job))
  }

  job_get <- function(request) {
    id <- request[["job"]]
    if (!is.numeric(id) || length(id) != 1L || is.na(id) || !is.finite(id) ||
        id < 1 || id > .Machine$integer.max || id != floor(id)) stop("Unknown job")
    job <- jobs[[as.character(as.integer(id))]]
    if (is.null(job)) stop("Unknown job")
    job_reap(job)
  }

  job_running <- function() {
    for (id in names(jobs)) {
      job <- job_reap(jobs[[id]])
      if (identical(job$state, "running")) return(job)
    }
    NULL
  }

  job_trim <- function() {
    while (length(jobs) >= job_limit) {
      oldest <- names(jobs)[[1L]]
      item <- jobs[[oldest]]
      unlink(c(item$log, item$exit, item$pidfile, item$objects, item$progress, item$values, item$input), expand = FALSE)
      jobs[[oldest]] <<- NULL
    }
  }

  job_launch <- function(script, exitfile, workdir, log, input) {
    rscript <- file.path(R.home("bin"), if (.Platform$OS.type == "windows") "Rscript.exe" else "Rscript")
    if (!file.exists(rscript)) stop("Rscript is not available for a background job")
    args <- c("--vanilla", job_wrapper(), script, exitfile, workdir, input)
    if (.Platform$OS.type == "windows") {
      pid <- base::system2(rscript, shQuote(args, type = "cmd"),
                           stdin = "NUL", stdout = log, stderr = log, wait = FALSE)
    } else {
      # echo $! is the background process, not the short-lived shell.
      quoted <- paste(shQuote(c(rscript, args)), collapse = " ")
      cmd <- paste("set -m;", quoted, "< /dev/null >", shQuote(log), "2>&1 & echo $!")
      out <- suppressWarnings(base::system(cmd, intern = TRUE))
      line <- out[nzchar(out)]
      pid <- if (length(line)) as.integer(line[[length(line)]]) else NA_integer_
    }
    if (!is.numeric(pid) || length(pid) != 1L || is.na(pid) || pid <= 0) {
      stop("Cannot start the background job")
    }
    as.integer(pid)
  }

  job_shutdown <- function() {
    connection_shutdown()
    for (id in names(jobs)) job_cancel(jobs[[id]])
    invisible()
  }

  # encodeString writes a quoted token. Decode only the escapes it emits for
  # a name that was already checked, and never parse the token as R code.
  job_unquote <- function(text) {
    if (!is.character(text) || length(text) != 1L || is.na(text) || nchar(text) < 2L ||
        !startsWith(text, "\"") || !endsWith(text, "\"")) {
      stop("Job object list is unreadable")
    }
    chars <- strsplit(substr(text, 2L, nchar(text) - 1L), "", fixed = TRUE)[[1L]]
    if (!length(chars)) stop("Job object list is unreadable")
    out <- character(length(chars))
    n <- 0L
    i <- 1L
    while (i <= length(chars)) {
      ch <- chars[[i]]
      if (identical(ch, "\\")) {
        i <- i + 1L
        if (i > length(chars)) stop("Job object list is unreadable")
        ch <- switch(chars[[i]], "\\" = "\\", "\"" = "\"", "n" = "\n", "t" = "\t", "r" = "\r", NULL)
        if (is.null(ch)) stop("Job object list is unreadable")
      } else if (identical(ch, "\"")) stop("Job object list is unreadable")
      n <- n + 1L
      out[[n]] <- ch
      i <- i + 1L
    }
    name <- paste0(out[seq_len(n)], collapse = "")
    if (!nzchar(name) || nchar(name, type = "bytes") > 256L || Encoding(name) == "bytes" ||
        !validUTF8(name) || grepl("[[:cntrl:]]", name)) {
      stop("Job object list is unreadable")
    }
    enc2utf8(name)
  }

  job_object_list <- function(path) {
    if (!is.character(path) || length(path) != 1L || is.na(path) || !nzchar(path)) {
      stop("Job object list is unreadable")
    }
    link <- suppressWarnings(Sys.readlink(path))
    if (length(link) == 1L && !is.na(link) && nzchar(link)) stop("Job object list is unreadable")
    info <- suppressWarnings(file.info(path, extra_cols = FALSE))
    if (length(info$isdir) != 1L || is.na(info$isdir[[1L]]) || isTRUE(info$isdir[[1L]])) {
      stop("Job object list is unreadable")
    }
    size <- info$size[[1L]]
    if (length(size) != 1L || is.na(size) || size < 0 || size > 1024L * 1024L) {
      stop("Job object list is unreadable")
    }
    if (size < 1) stop("Job did not record its objects")
    raw <- readBin(path, "raw", n = size + 1L)
    if (length(raw) != size) stop("Job object list is unreadable")
    text <- rawToChar(raw)
    if (!validUTF8(text)) stop("Job object list is unreadable")
    Encoding(text) <- "UTF-8"
    text <- gsub("\r\n", "\n", text, fixed = TRUE)
    text <- gsub("\r", "\n", text, fixed = TRUE)
    lines <- strsplit(text, "\n", fixed = TRUE)[[1L]]
    if (!length(lines) || !identical(lines[[1L]], "openide-job-objects-v1")) {
      stop("Job object list is unreadable")
    }
    truncated <- FALSE
    items <- list()
    seen <- character()
    for (line in lines[-1L]) {
      if (!nzchar(line)) next
      if (identical(line, "truncated")) {
        truncated <- TRUE
        next
      }
      parts <- strsplit(line, "\t", fixed = TRUE)[[1L]]
      if (length(parts) != 2L || !parts[[1L]] %in% c("value", "active", "promise")) {
        stop("Job object list is unreadable")
      }
      name <- job_unquote(parts[[2L]])
      if (name %in% seen) stop("Job object list is unreadable")
      seen <- c(seen, name)
      items[[length(items) + 1L]] <- list(name = name, kind = parts[[1L]])
    }
    if (length(items) > job_object_limit) stop("Job object list is unreadable")
    list(items = items, truncated = truncated)
  }

  job_import_names <- function(request) {
    if (!"names" %in% names(request)) return(NULL)
    raw <- request[["names"]]
    if (is.character(raw)) raw <- as.list(raw)
    if (!is.list(raw) || !is.null(names(raw)) || length(raw) < 1L || length(raw) > 64L) {
      stop("Invalid job import target")
    }
    out <- character(length(raw))
    for (i in seq_along(raw)) {
      name <- raw[[i]]
      if (!is.character(name) || length(name) != 1L || is.na(name) || !nzchar(name) ||
          nchar(name, type = "bytes") > 256L || Encoding(name) == "bytes" || !validUTF8(name) ||
          grepl("[[:cntrl:]]", name)) {
        stop("Invalid job import target")
      }
      out[[i]] <- enc2utf8(name)
    }
    if (anyDuplicated(out)) stop("Invalid job import target")
    out
  }

  # free: the name is not in the foreground. value: an ordinary binding.
  # Private names, active bindings, promises and locked bindings stay
  # untouched on input and output. These checks never evaluate a binding.
  job_foreground_slot <- function(name) {
    if (name %in% private_names) return("private")
    if (!base::exists(name, envir = .GlobalEnv, inherits = FALSE)) return("free")
    if (base::bindingIsActive(name, .GlobalEnv)) return("active")
    if (base::bindingIsLocked(name, .GlobalEnv)) return("locked")
    frame <- new.env(hash = FALSE, parent = emptyenv())
    copied <- base::tryCatch({
      .Internal(importIntoEnv(frame, "item", .GlobalEnv, name))
      TRUE
    }, error = function(e) FALSE)
    if (!isTRUE(copied)) return("promise")
    bound <- base::substitute(item, frame)
    if ((base::is.call(bound) || base::is.symbol(bound)) && !base::is.object(bound)) return("promise")
    "value"
  }

  # Read one framed file and unserialize only the requested names. Other
  # payloads stay raw bytes, so an unlisted secret is not turned into a value.
  job_load_values <- function(path, wanted) {
    if (!is.character(path) || length(path) != 1L || is.na(path) || !nzchar(path)) {
      stop("Job values are unreadable")
    }
    link <- suppressWarnings(Sys.readlink(path))
    if (length(link) == 1L && !is.na(link) && nzchar(link)) stop("Job values are unreadable")
    info <- suppressWarnings(file.info(path, extra_cols = FALSE))
    if (length(info$isdir) != 1L || is.na(info$isdir[[1L]]) || isTRUE(info$isdir[[1L]])) {
      stop("Job values are unreadable")
    }
    size <- info$size[[1L]]
    if (length(size) != 1L || is.na(size) || size < 1L || size > job_values_limit) {
      stop("Job values are unreadable")
    }
    raw <- readBin(path, "raw", n = size + 1L)
    if (length(raw) != size) stop("Job values are unreadable")
    nl <- match(as.raw(10L), raw)
    if (length(nl) != 1L || is.na(nl) || nl < 2L) stop("Job values are unreadable")
    header <- rawToChar(raw[seq_len(nl - 1L)])
    if (!identical(header, "openide-job-values-v1")) stop("Job values are unreadable")
    pos <- nl + 1L
    n <- length(raw)
    loaded <- new.env(parent = emptyenv())
    bad <- new.env(parent = emptyenv())
    seen <- character()
    records <- 0L
    while (pos <= n) {
      records <- records + 1L
      if (records > job_object_limit) stop("Job values are unreadable")
      if (pos + 3L > n) stop("Job values are unreadable")
      name_len <- readBin(raw[pos:(pos + 3L)], what = "integer", n = 1L, size = 4L, endian = "little", signed = TRUE)
      pos <- pos + 4L
      if (length(name_len) != 1L || is.na(name_len) || name_len < 1L || name_len > 256L) {
        stop("Job values are unreadable")
      }
      if (pos + name_len - 1L > n) stop("Job values are unreadable")
      name_raw <- raw[pos:(pos + name_len - 1L)]
      pos <- pos + name_len
      if (pos + 3L > n) stop("Job values are unreadable")
      payload_len <- readBin(raw[pos:(pos + 3L)], what = "integer", n = 1L, size = 4L, endian = "little", signed = TRUE)
      pos <- pos + 4L
      if (length(payload_len) != 1L || is.na(payload_len) || payload_len < 1L || payload_len > job_value_limit) {
        stop("Job values are unreadable")
      }
      if (pos + payload_len - 1L > n) stop("Job values are unreadable")
      if (any(name_raw == as.raw(0L))) stop("Job values are unreadable")
      name <- rawToChar(name_raw)
      if (!validUTF8(name)) stop("Job values are unreadable")
      Encoding(name) <- "UTF-8"
      name <- enc2utf8(name)
      if (!nzchar(name) || nchar(name, type = "bytes") > 256L || grepl("[[:cntrl:]]", name) || name %in% seen) {
        stop("Job values are unreadable")
      }
      seen <- c(seen, name)
      take <- name %in% wanted
      blob <- if (take) raw[pos:(pos + payload_len - 1L)] else NULL
      pos <- pos + payload_len
      if (!take) next
      value <- tryCatch(base::unserialize(blob), error = function(e) bad)
      if (identical(typeof(value), "promise") || identical(value, bad)) stop("Job values are unreadable")
      base::assign(name, value, envir = loaded)
    }
    if (pos != n + 1L) stop("Job values are unreadable")
    loaded
  }

  # plan: true only lists names. Copying requires the names field and no plan
  # field, and it refuses a request that does not name each object. Ordinary
  # values are assigned. Active bindings, promises, and locked bindings are
  # not forced and are not replaced. .Rprofile is not run.
  job_copy_listed <- function(job, recorded, selected, expected) {
    index <- new.env(parent = emptyenv())
    for (item in recorded$items) index[[item$name]] <- item
    rows <- lapply(selected, function(name) {
      item <- index[[name]]
      if (is.null(item)) return(list(name = name, kind = "missing", conflict = FALSE, action = "skip"))
      slot <- job_foreground_slot(name)
      list(name = name, kind = item$kind, conflict = !identical(slot, "free"),
           action = if (identical(item$kind, "value") && slot %in% c("free", "value")) "copy" else "skip")
    })
    # A desktop copy carries the exact subset of selected names the user
    # approved replacing. Recheck the entire selection before reading any
    # values or assigning the first name. Older callers omit this field.
    if (!is.null(expected)) {
      actual <- selected[vapply(rows, function(item) isTRUE(item$conflict), logical(1L))]
      if (!setequal(actual, expected)) {
        reply$errorCode <<- "jobConflictsChanged"
        stop("Job conflicts changed. Preview the results again.")
      }
    }
    wanted <- character()
    for (item in rows) if (identical(item$action, "copy")) wanted <- c(wanted, item$name)
    loaded <- if (length(wanted)) job_load_values(job$values, wanted) else new.env(parent = emptyenv())
    if (base::environmentIsLocked(.GlobalEnv) &&
        any(vapply(rows, function(item) identical(item$action, "copy") &&
          !item$conflict && base::exists(item$name, envir = loaded, inherits = FALSE), logical(1L)))) {
      stop("Cannot replace this binding")
    }
    copied_names <- character()
    for (name in wanted) {
      if (!base::exists(name, envir = loaded, inherits = FALSE)) next
      slot <- job_foreground_slot(name)
      if (!slot %in% c("free", "value")) next
      if (identical(slot, "free") && base::environmentIsLocked(.GlobalEnv)) stop("Cannot replace this binding")
      base::assign(name, base::get(name, envir = loaded, inherits = FALSE), envir = .GlobalEnv)
      copied_names <- c(copied_names, name)
    }
    objects <- lapply(rows, function(item) {
      list(name = item$name, kind = item$kind, conflict = isTRUE(item$conflict),
           copied = item$name %in% copied_names)
    })
    reply$jobImport <<- list(
      job = job$id, state = job$state, imported = length(copied_names) > 0L,
      truncated = isTRUE(recorded$truncated),
      conflicts = sum(vapply(objects, function(item) isTRUE(item$conflict), logical(1L))),
      objects = objects
    )
    # Send only summaries for bindings actually assigned. A replacement may
    # have a different type, row count or shape from the previously shown one.
    if (!is.null(expected) && length(copied_names)) {
      reply$jobImport$copiedObjects <<- lapply(copied_names, function(name) {
        object_summary(name, base::get(name, envir = loaded, inherits = FALSE))
      })
    }
  }

  publish_job_import <- function(request) {
    if (any(c("code", "run", "eval", "render", "knit", "restore", "import", "replace", "assign",
              "all", "everything") %in% names(request))) {
      stop("Job import only previews name conflicts and does not copy objects")
    }
    planning <- FALSE
    if ("plan" %in% names(request)) {
      if (!flag(request[["plan"]])) stop("Job import only previews name conflicts and does not copy objects")
      planning <- TRUE
    }
    selected <- job_import_names(request)
    if (!planning && is.null(selected)) stop("Job import only previews name conflicts and does not copy objects")
    expected <- NULL
    if ("expectedConflicts" %in% names(request)) {
      conflicts <- request[["expectedConflicts"]]
      if (planning || !is.list(conflicts) || !is.null(names(conflicts))) stop("Invalid job import target")
      expected <- if (length(conflicts)) job_import_names(list(names = conflicts)) else character()
      if (!all(expected %in% selected)) stop("Invalid job import target")
    }
    job <- job_get(request)
    if (identical(job$state, "running")) stop("Job is still running")
    if (!identical(job$state, "finished") && !identical(job$state, "failed")) {
      stop("Job did not record its objects")
    }
    recorded <- job_object_list(job$objects)
    if (!planning) {
      job_copy_listed(job, recorded, selected, expected)
      return(invisible(TRUE))
    }
    shown <- recorded$items
    if (!is.null(selected)) {
      index <- new.env(parent = emptyenv())
      for (item in recorded$items) index[[item$name]] <- item
      shown <- lapply(selected, function(name) {
        item <- index[[name]]
        if (is.null(item)) list(name = name, kind = "missing") else item
      })
    }
    foreground <- ls(envir = .GlobalEnv, all.names = TRUE)
    objects <- lapply(shown, function(item) {
      row <- list(name = item$name, kind = item$kind,
                  conflict = isTRUE(item$kind != "missing" && item$name %in% foreground))
      if (item$name %in% private_names ||
          (row$conflict && !identical(job_foreground_slot(item$name), "value"))) {
        row$protected <- TRUE
      }
      row
    })
    reply$jobImport <<- list(
      job = job$id, state = job$state, imported = FALSE, truncated = isTRUE(recorded$truncated),
      conflicts = sum(vapply(objects, function(item) isTRUE(item$conflict), logical(1L))),
      objects = objects
    )
  }

  # Same shape as an import name list. A character vector is one explicit
  # name, not a request to copy every object.
  job_supply_names <- function(request) {
    raw <- request[["names"]]
    if (base::is.character(raw)) raw <- as.list(raw)
    if (!is.list(raw) || !is.null(names(raw)) || length(raw) < 1L || length(raw) > 64L) {
      stop("Invalid job supply target")
    }
    out <- character(length(raw))
    for (i in seq_along(raw)) {
      name <- raw[[i]]
      if (!base::is.character(name) || length(name) != 1L || base::is.na(name) || !base::nzchar(name) ||
          base::nchar(name, type = "bytes") > 256L || base::Encoding(name) == "bytes" ||
          !base::validUTF8(name) || base::grepl("[[:cntrl:]]", name)) {
        stop("Invalid job supply target")
      }
      out[[i]] <- base::enc2utf8(name)
    }
    if (base::anyDuplicated(out)) stop("Invalid job supply target")
    out
  }

  # Reject values whose serialization can carry another environment. A
  # closure over a local environment would otherwise embed bindings that
  # were not named. .GlobalEnv itself is not walked.
  job_supply_attrs <- function(value, depth) {
    attrs <- base::attributes(value)
    if (base::is.null(attrs)) return(TRUE)
    n <- base::length(attrs)
    if (length(n) != 1L || is.na(n) || n < 0L || n > 64L) return(FALSE)
    if (n == 0L) return(TRUE)
    bare <- base::unclass(attrs)
    for (i in seq_len(n)) {
      if (!isTRUE(job_supply_plain(.subset2(bare, i), depth + 1L))) return(FALSE)
    }
    TRUE
  }

  job_supply_plain <- function(value, depth = 0L) {
    if (!is.numeric(depth) || depth > 8L) return(FALSE)
    if (base::is.null(value)) return(TRUE)
    if (base::isS4(value) || base::is.environment(value) || base::is.function(value) ||
        base::is.language(value) || base::is.pairlist(value) ||
        identical(typeof(value), "externalptr") || identical(typeof(value), "promise") ||
        identical(typeof(value), "weakref")) {
      return(FALSE)
    }
    size <- tryCatch(as.numeric(utils::object.size(value)), error = function(e) NA_real_)
    if (length(size) != 1L || !is.finite(size) || size < 0 || size > job_value_limit) return(FALSE)
    if (base::is.atomic(value)) return(job_supply_attrs(value, depth))
    if (base::is.list(value)) {
      bare <- base::unclass(value)
      n <- base::length(bare)
      if (length(n) != 1L || is.na(n) || n < 0L || n > 10000L) return(FALSE)
      if (n > 0L) {
        for (i in seq_len(n)) {
          if (!isTRUE(job_supply_plain(.subset2(bare, i), depth + 1L))) return(FALSE)
        }
      }
      return(job_supply_attrs(value, depth))
    }
    FALSE
  }

  # Read one ordinary binding without forcing an active binding or a promise
  # and without assigning back into the foreground.
  job_supply_take <- function(name) {
    slot <- job_foreground_slot(name)
    if (!identical(slot, "value")) {
      return(list(kind = if (identical(slot, "free")) "missing" else slot, ok = FALSE))
    }
    frame <- new.env(hash = FALSE, parent = emptyenv())
    copied <- base::tryCatch({
      .Internal(importIntoEnv(frame, "item", .GlobalEnv, name))
      TRUE
    }, error = function(e) FALSE)
    if (!isTRUE(copied)) return(list(kind = "promise", ok = FALSE))
    bound <- base::substitute(item, frame)
    if ((base::is.call(bound) || base::is.symbol(bound)) && !base::is.object(bound)) {
      return(list(kind = "promise", ok = FALSE))
    }
    value <- base::get("item", envir = frame, inherits = FALSE)
    if (!isTRUE(job_supply_plain(value))) return(list(kind = "value", ok = FALSE))
    list(kind = "value", ok = TRUE, value = value)
  }

  job_supply_collect <- function(selected) {
    rows <- list()
    payloads <- list()
    written <- base::nchar("openide-job-input-v1", type = "bytes") + 1L
    for (name in selected) {
      taken <- job_supply_take(name)
      copied <- FALSE
      if (isTRUE(taken$ok)) {
        blob <- base::tryCatch(base::serialize(taken$value, NULL, version = 2), error = function(e) NULL)
        extra <- if (is.raw(blob)) 8L + base::nchar(name, type = "bytes") + length(blob) else NA_integer_
        if (is.raw(blob) && length(blob) >= 1L && length(blob) <= job_value_limit &&
            length(extra) == 1L && !is.na(extra) && written + extra <= job_values_limit) {
          payloads[[length(payloads) + 1L]] <- list(name = name, blob = blob)
          written <- written + extra
          copied <- TRUE
        }
      }
      rows[[length(rows) + 1L]] <- list(name = name, kind = taken$kind, copied = copied)
    }
    list(rows = rows, payloads = payloads)
  }

  job_supply_write <- function(path, payloads) {
    link <- suppressWarnings(base::Sys.readlink(path))
    if (length(link) == 1L && !is.na(link) && nzchar(link)) stop("Cannot record job input")
    info <- suppressWarnings(base::file.info(path, extra_cols = FALSE))
    if (length(info$isdir) != 1L || is.na(info$isdir[[1L]]) || isTRUE(info$isdir[[1L]])) {
      stop("Cannot record job input")
    }
    con <- base::file(path, open = "wb")
    on.exit(base::close(con), add = TRUE)
    base::writeLines("openide-job-input-v1", con, useBytes = TRUE)
    for (item in payloads) {
      name_bytes <- base::charToRaw(base::enc2utf8(item$name))
      base::writeBin(as.integer(length(name_bytes)), con, size = 4L, endian = "little")
      base::writeBin(name_bytes, con)
      base::writeBin(as.integer(length(item$blob)), con, size = 4L, endian = "little")
      base::writeBin(item$blob, con)
    }
    invisible(TRUE)
  }

  publish_job_start <- function(request) {
    if ("code" %in% names(request)) {
      stop("A background job runs a project file and does not evaluate submitted code")
    }
    if ("import" %in% names(request)) {
      stop("Job results stay in the job process until an import target is chosen")
    }
    if (length(object_path(request[["objectPath"]]))) stop("This operation does not accept an object path")
    if (any(c("all", "everything", "importEnv") %in% names(request))) {
      stop("A background job accepts an explicit name list and does not receive every foreground object")
    }
    selected <- NULL
    if ("names" %in% names(request)) selected <- job_supply_names(request)
    if (!is.null(job_running())) stop("A background job is already running")
    relative <- text_field(request[["path"]], required = TRUE)
    script <- job_script(relative)
    directory <- job_directory(request)
    name <- job_name(request, relative)
    prepared <- if (is.null(selected)) NULL else job_supply_collect(selected)
    spawned <- job_spawn(relative, script, directory, name, prepared)
    reply$job <<- spawned
    if (!is.null(prepared)) {
      copied <- vapply(prepared$rows, function(item) isTRUE(item$copied), logical(1L))
      reply$jobSupply <<- list(
        job = spawned$id, supplied = any(copied),
        objects = lapply(prepared$rows, function(item) {
          list(name = item$name, kind = item$kind, copied = isTRUE(item$copied))
        })
      )
    }
    invisible(TRUE)
  }

  # One launcher for a new job and a rerun. Both use Rscript --vanilla, so
  # neither reads .Rprofile, .Rhistory, or .RData, and neither copies the
  # child's objects into this session. supply is this launch's explicit
  # foreground list. A rerun passes NULL, so the child does not see those values.
  job_spawn <- function(relative, script, directory, name, supply = NULL) {
    job_trim()
    job_seq <<- job_seq + 1L
    id <- job_seq
    log <- job_private_file(id, "log")
    exitfile <- job_private_file(id, "exit")
    pidfile <- job_private_file(id, "pid")
    objects <- job_private_file(id, "objects")
    progress <- job_private_file(id, "progress")
    values <- job_private_file(id, "values")
    input <- job_private_file(id, "input")
    file.create(log)
    if (!file.create(objects)) stop("Cannot record job objects")
    if (!file.create(progress)) stop("Cannot record job progress")
    if (!file.create(values)) stop("Cannot record job values")
    if (!file.create(input)) stop("Cannot record job input")
    if (!is.null(supply)) job_supply_write(input, supply$payloads)
    pid <- job_launch(script, exitfile, directory$full, log, input)
    start <- job_pid_start(pid)
    writeLines(as.character(pid), pidfile)
    job_store(list(id = id, name = name, path = relative, directory = directory$relative,
                   pid = pid, pidStart = start, state = "running", started = Sys.time(), ended = NULL,
                   alive = TRUE, log = log, exit = exitfile, pidfile = pidfile, objects = objects,
                   progress = progress, values = values, input = input))
    job_public(job_reap(jobs[[as.character(id)]]))
  }

  # Repeat the script and directory recorded on an earlier job. The request
  # cannot point at another file, submit code, or copy objects back.
  publish_job_rerun <- function(request) {
    if (any(c("code", "run", "eval", "render", "knit", "import", "restore",
              "replace", "assign", "path", "directory", "name", "progress",
              "history", "loadHistory") %in% names(request))) {
      stop("A job rerun repeats the recorded script and does not evaluate submitted code or import objects")
    }
    if (!is.null(job_running())) stop("A background job is already running")
    previous <- job_get(request)
    if (identical(previous$state, "running")) stop("A background job is already running")
    script <- job_script(previous$path)
    directory <- job_recorded_directory(previous$directory)
    spawned <- job_spawn(previous$path, script, directory, previous$name)
    reply$job <<- spawned
    reply$jobRerun <<- list(source = previous$id, job = spawned$id, imported = FALSE)
    invisible(TRUE)
  }

  # Loading into the console is not a build. pkgload or devtools runs here,
  # in this process. Installation, R CMD and project scripts stay unused.
  # A missing loader is named and never installed.
  package_load_linked <- function(path) {
    link <- suppressWarnings(Sys.readlink(path))
    length(link) == 1L && !is.na(link) && nzchar(link)
  }

  package_load_stop <- function() {
    stop("Package path must be a real file or directory inside the project")
  }

  package_load_location <- function(relative) {
    root <- tryCatch(normalizePath(project, winslash = "/", mustWork = TRUE), error = function(e) "")
    if (!nzchar(root)) package_load_stop()
    if (!nzchar(relative)) return(list(full = root, directory = TRUE))
    if (nchar(relative, "bytes") > 4096L || Encoding(relative) == "bytes" || !validUTF8(relative) ||
        grepl("[[:cntrl:]\\\\]", relative) || startsWith(relative, "/") || grepl("^[A-Za-z]:", relative)) {
      package_load_stop()
    }
    parts <- strsplit(relative, "/", fixed = TRUE)[[1L]]
    if (!length(parts) || any(!nzchar(parts) | parts %in% c(".", ".."))) package_load_stop()
    acc <- root
    directory <- TRUE
    for (i in seq_along(parts)) {
      acc <- paste0(acc, "/", parts[[i]])
      if (package_load_linked(acc)) package_load_stop()
      info <- suppressWarnings(file.info(acc, extra_cols = FALSE))
      if (length(info$isdir) != 1L || is.na(info$isdir[[1L]])) package_load_stop()
      directory <- isTRUE(info$isdir[[1L]])
      if (i < length(parts) && !directory) package_load_stop()
    }
    list(full = acc, directory = directory)
  }

  package_load_relative <- function(directory, root) {
    if (identical(directory, root)) return("")
    if (!startsWith(directory, paste0(root, "/"))) package_load_stop()
    substring(directory, nchar(root) + 2L)
  }

  package_load_description <- function(start) {
    root <- tryCatch(normalizePath(project, winslash = "/", mustWork = TRUE), error = function(e) "")
    current <- tryCatch(normalizePath(start, winslash = "/", mustWork = TRUE), error = function(e) "")
    if (!nzchar(root) || !nzchar(current) ||
        (!identical(current, root) && !startsWith(current, paste0(root, "/")))) {
      package_load_stop()
    }
    repeat {
      desc <- paste0(current, "/DESCRIPTION")
      if (package_load_linked(desc)) stop("Package description must be a regular file inside the project")
      info <- suppressWarnings(file.info(desc, extra_cols = FALSE))
      if (length(info$isdir) == 1L && !is.na(info$isdir[[1L]])) {
        if (isTRUE(info$isdir[[1L]])) stop("Package description must be a regular file inside the project")
        return(list(directory = current, description = desc, relative = package_load_relative(current, root)))
      }
      if (identical(current, root)) stop("Expected a package directory with a DESCRIPTION file")
      parent <- dirname(current)
      if (!nzchar(parent) || identical(parent, current) ||
          (!identical(parent, root) && !startsWith(parent, paste0(root, "/")))) {
        stop("Expected a package directory with a DESCRIPTION file")
      }
      current <- parent
    }
  }

  package_load_identity <- function(desc) {
    info <- suppressWarnings(file.info(desc, extra_cols = FALSE))
    size <- if (is.data.frame(info) && nrow(info) == 1L) info$size[[1L]] else NA_real_
    if (length(size) != 1L || is.na(size) || size <= 0 || size > 1024^2) {
      stop("Cannot read the package description")
    }
    settings <- tryCatch(read.dcf(desc), error = function(e) NULL)
    if (is.null(settings) || !is.matrix(settings) || !nrow(settings) || !"Package" %in% colnames(settings)) {
      stop("Cannot read the package description")
    }
    name <- settings[[1L, "Package"]]
    if (!is.character(name) || length(name) != 1L || is.na(name) ||
        !grepl("^[A-Za-z][A-Za-z0-9.]*[A-Za-z0-9]$", name)) {
      stop("Invalid package name")
    }
    if ("Type" %in% colnames(settings)) {
      kind <- settings[[1L, "Type"]]
      if (is.character(kind) && length(kind) == 1L && !is.na(kind) && nzchar(kind) && kind != "Package") {
        stop("Expected an R package")
      }
    }
    version <- ""
    if ("Version" %in% colnames(settings)) {
      value <- settings[[1L, "Version"]]
      if (is.character(value) && length(value) == 1L && !is.na(value)) version <- value
    }
    if (nzchar(version) && (nchar(version, "bytes") > 64L || !grepl("^[0-9A-Za-z.+-]+$", version))) {
      stop("Invalid package version")
    }
    list(name = name, version = version)
  }

  package_load_error <- function(message, root_full, root_relative) {
    hit <- regexpr("[A-Za-z0-9_./\\\\-]+\\.R:[0-9]+", message)
    if (hit < 0L) {
      return(if (nzchar(root_relative)) paste0(root_relative, ": ", message) else message)
    }
    token <- substr(message, hit, hit + attr(hit, "match.length") - 1L)
    file <- gsub("\\\\", "/", sub(":[0-9]+$", "", token))
    if (!file.exists(paste0(root_full, "/", file))) {
      return(if (nzchar(root_relative)) paste0(root_relative, ": ", message) else message)
    }
    if (!nzchar(root_relative)) return(message)
    line <- sub("^.*:", "", token)
    qualified <- paste0(root_relative, "/", file, ":", line)
    if (grepl(qualified, message, fixed = TRUE)) return(message)
    rest <- substr(message, hit + attr(hit, "match.length"), nchar(message))
    paste0(substr(message, 1L, hit - 1L), qualified, rest)
  }

  package_load_run <- function(directory) {
    args <- list(path = directory, reset = TRUE, compile = FALSE, attach = TRUE,
                 export_all = FALSE, helpers = FALSE, quiet = TRUE, warn_conflicts = FALSE)
    if (requireNamespace("pkgload", quietly = TRUE)) {
      do.call(pkgload::load_all, args)
    } else {
      do.call(devtools::load_all, args)
    }
  }

  publish_package_load <- function(request) {
    if ("code" %in% names(request)) stop("This operation does not evaluate submitted code")
    if ("install" %in% names(request)) stop("This operation does not install packages")
    if (any(c("build", "check", "document") %in% names(request))) {
      stop("This operation loads into the current session and does not start R CMD")
    }
    loading <- flag(request[["load"]])
    located <- package_load_location(text_field(request[["path"]]))
    found <- package_load_description(if (located$directory) located$full else dirname(located$full))
    identity <- package_load_identity(found$description)
    if ("name" %in% names(request) && !identical(text_field(request[["name"]], required = TRUE), identity$name)) {
      stop("Package description changed")
    }
    record <- list(name = identity$name, version = identity$version, root = found$relative,
                   loaded = FALSE, session = TRUE, pid = Sys.getpid())
    if (!loading) {
      reply$packageLoad <<- record
      return(invisible(TRUE))
    }
    if (!requireNamespace("pkgload", quietly = TRUE) && !requireNamespace("devtools", quietly = TRUE)) {
      reply$packageLoad <<- record
      reply$errorCode <<- "packageLoaderMissing"
      stop("Install the pkgload or devtools package and restart R.")
    }
    # load_all() can register a namespace before .onLoad() finishes. Clean
    # up on both errors and user interrupts. Never unload an earlier namespace
    # or a package loaded from a different library just because its name fits.
    previous <- if (isNamespaceLoaded(identity$name)) getNamespace(identity$name)
    on.exit({
      if (!record$loaded && isNamespaceLoaded(identity$name)) {
        tryCatch({
          ns <- getNamespace(identity$name)
          ns_path <- getNamespaceInfo(ns, "path")
          if (!identical(ns, previous) && length(ns_path) == 1L &&
              identical(normalizePath(ns_path, winslash = "/", mustWork = TRUE),
                        normalizePath(found$directory, winslash = "/", mustWork = TRUE)) &&
              isNamespaceLoaded("pkgload")) {
            pkgload::unload(identity$name, quiet = TRUE)
          }
        }, error = function(e) NULL)
      }
    }, add = TRUE)
    outcome <- tryCatch(package_load_run(found$directory), error = function(e) e)
    if (inherits(outcome, "error")) {
      reply$packageLoad <<- record
      message <- package_load_error(conditionMessage(outcome), found$directory, found$relative)
      if (nchar(message, "bytes") <= cmd_source_limit && validUTF8(message)) {
        log <- gsub(paste0(found$directory, "/"), "", chartr("\\", "/", message), fixed = TRUE)
        locations <- cmd_source_collect(log, found$relative)
        reply$cmdSource <<- c(list(path = "", package = found$relative), locations)
      }
      stop(message, call. = FALSE)
    }
    record$loaded <- TRUE
    reply$packageLoad <<- record
    invisible(TRUE)
  }

  # Check and test logs name a file and a line. This reads one project log
  # and resolves those names. It does not run R CMD, source the log, or
  # read package code. A symlink or a log over 256 KiB is refused before
  # the bytes are read. A bare file name is used only when one regular file
  # under that package matches. Lines over 4 KiB are skipped so one line
  # cannot dominate the scan.
  cmd_source_limit <- 256L * 1024L
  cmd_source_line_limit <- 4096L
  cmd_source_location_limit <- 32L
  cmd_source_match_limit <- 256L

  cmd_source_read <- function(relative) {
    located <- tryCatch(package_load_location(relative), error = function(e) e)
    if (inherits(located, "error") || isTRUE(located$directory)) {
      stop("Log must be a regular file inside the project")
    }
    info <- suppressWarnings(file.info(located$full, extra_cols = FALSE))
    size <- if (is.data.frame(info) && nrow(info) == 1L) info$size[[1L]] else NA_real_
    if (length(size) != 1L || is.na(size) || size < 0) stop("Cannot read the log")
    if (size > cmd_source_limit) stop("Log exceeds 256 KiB")
    if (size == 0) return("")
    raw <- readBin(located$full, "raw", n = size + 1L)
    if (length(raw) != size) stop("Cannot read the log")
    if (any(raw == as.raw(0L))) stop("Log is not valid UTF-8")
    text <- rawToChar(raw)
    Encoding(text) <- "UTF-8"
    if (!validUTF8(text)) stop("Log is not valid UTF-8")
    text
  }

  cmd_source_package <- function(request) {
    if (!"package" %in% names(request)) {
      root <- tryCatch(normalizePath(project, winslash = "/", mustWork = TRUE), error = function(e) "")
      if (!nzchar(root)) stop("Expected a package directory with a DESCRIPTION file")
      return(package_load_description(root))
    }
    relative <- text_field(request[["package"]], required = TRUE)
    located <- package_load_location(relative)
    start <- if (located$directory) located$full else dirname(located$full)
    package_load_description(start)
  }

  cmd_source_ext <- function(path) {
    name <- sub(".*/", "", path)
    found <- regexpr("\\.[^.]+$", name)
    if (found < 1L) return("")
    tolower(substring(name, found + 1L))
  }

  cmd_source_number <- function(text, maximum) {
    if (!grepl("^[0-9]+$", text) || nchar(text) > 8L) return(NA_integer_)
    value <- suppressWarnings(as.integer(text))
    if (length(value) != 1L || is.na(value) || value < 0L || value > maximum) return(NA_integer_)
    value
  }

  cmd_source_line_matches <- function(line) {
    pattern <- paste0(
      "(?:^|[^A-Za-z0-9_./-])",
      "((?:[A-Za-z0-9_.-]+/)*)",
      "([A-Za-z0-9_.-]+\\.(?:Rmd|rmd|qmd|Qmd|Rd|rd|R|r))",
      "[:#]([0-9]{1,8})",
      "(?:[:]([0-9]{1,7}))?"
    )
    found <- gregexpr(pattern, line, perl = TRUE)[[1L]]
    if (length(found) < 1L || found[[1L]] < 0L) return(list())
    starts <- attr(found, "capture.start")
    lengths <- attr(found, "capture.length")
    if (is.null(starts) || !length(starts)) return(list())
    if (is.null(dim(starts))) {
      starts <- matrix(as.integer(starts), nrow = 1L)
      lengths <- matrix(as.integer(lengths), nrow = 1L)
    }
    if (ncol(starts) < 4L) return(list())
    items <- list()
    for (i in seq_len(nrow(starts))) {
      piece <- function(col) {
        start <- starts[[i, col]]
        len <- lengths[[i, col]]
        if (is.na(start) || is.na(len) || start < 1L || len < 1L) return("")
        substr(line, start, start + len - 1L)
      }
      file <- piece(2L)
      if (!nzchar(file)) next
      items[[length(items) + 1L]] <- list(path = paste0(piece(1L), file), line = piece(3L), column = piece(4L))
    }
    items
  }

  cmd_source_matches <- function(text) {
    if (!nzchar(text)) return(list())
    text <- gsub("\r\n", "\n", text, fixed = TRUE)
    text <- gsub("\r", "\n", text, fixed = TRUE)
    items <- list()
    for (line in strsplit(text, "\n", fixed = TRUE)[[1L]]) {
      if (!nzchar(line) || nchar(line, "bytes") > cmd_source_line_limit) next
      for (item in cmd_source_line_matches(line)) {
        items[[length(items) + 1L]] <- item
        if (length(items) > cmd_source_match_limit) return(items)
      }
    }
    items
  }

  cmd_source_hit <- function(relative) {
    if (!nzchar(relative) || !project_plot_file(relative)) return("")
    relative
  }

  cmd_source_resolve <- function(rel, package_relative) {
    if (!nzchar(rel) || nchar(rel, "bytes") > 4096L || Encoding(rel) == "bytes" ||
        !validUTF8(rel) || grepl("[[:cntrl:]\\\\]", rel) || startsWith(rel, "/") ||
        grepl("^[A-Za-z]:", rel)) {
      return("")
    }
    parts <- strsplit(rel, "/", fixed = TRUE)[[1L]]
    if (!length(parts) || any(!nzchar(parts) | parts %in% c(".", ".."))) return("")
    if (!cmd_source_ext(rel) %in% c("r", "rd", "rmd", "qmd")) return("")
    prefixed <- if (nzchar(package_relative)) paste0(package_relative, "/", rel) else rel
    hit <- cmd_source_hit(prefixed)
    if (nzchar(hit)) return(hit)
    if (!identical(prefixed, rel)) {
      hit <- cmd_source_hit(rel)
      if (nzchar(hit)) return(hit)
    }
    if (length(parts) != 1L) return("")
    found <- character()
    for (subdir in c("tests/testthat", "tests", "R", "man", "vignettes", "src", "exec")) {
      candidate <- if (nzchar(package_relative)) {
        paste0(package_relative, "/", subdir, "/", parts[[1L]])
      } else {
        paste0(subdir, "/", parts[[1L]])
      }
      if (nzchar(cmd_source_hit(candidate))) found[[length(found) + 1L]] <- candidate
      if (length(found) > 1L) return("")
    }
    if (length(found) == 1L) found[[1L]] else ""
  }

  cmd_source_collect <- function(text, package_relative) {
    matches <- cmd_source_matches(text)
    locations <- list()
    seen <- new.env(parent = emptyenv())
    truncated <- FALSE
    examined <- 0L
    for (token in matches) {
      if (examined >= cmd_source_match_limit) {
        truncated <- TRUE
        break
      }
      examined <- examined + 1L
      resolved <- cmd_source_resolve(token$path, package_relative)
      if (!nzchar(resolved)) next
      line <- cmd_source_number(token$line, 10000000L)
      if (is.na(line) || line < 1L) next
      column <- NA_integer_
      if (nzchar(token$column)) {
        column <- cmd_source_number(token$column, 1000000L)
        if (is.na(column)) next
      }
      key <- paste(resolved, line, if (is.na(column)) "" else as.character(column), sep = "\n")
      if (exists(key, envir = seen, inherits = FALSE)) next
      assign(key, TRUE, envir = seen)
      if (length(locations) >= cmd_source_location_limit) {
        truncated <- TRUE
        break
      }
      item <- list(path = resolved, line = line)
      if (!is.na(column)) item$column <- column
      locations[[length(locations) + 1L]] <- item
    }
    list(locations = locations, truncated = truncated)
  }

  publish_cmd_source <- function(request) {
    if (any(c("code", "run", "eval", "render", "knit") %in% names(request))) {
      stop("This operation does not evaluate submitted code")
    }
    if (any(c("build", "check", "document", "install", "test") %in% names(request))) {
      stop("This operation does not start R CMD")
    }
    if ("logText" %in% names(request)) {
      if ("path" %in% names(request)) stop("Choose one log source")
      relative <- ""
      text <- text_field(request[["logText"]], required = TRUE)
      if (nchar(text, "bytes") > cmd_source_limit) stop("Log exceeds 256 KiB")
      if (Encoding(text) == "bytes" || !validUTF8(text)) stop("Log is not valid UTF-8")
    } else {
      relative <- text_field(request[["path"]], required = TRUE)
      text <- cmd_source_read(relative)
    }
    package <- cmd_source_package(request)
    found <- cmd_source_collect(text, package$relative)
    result <- list(path = relative, package = package$relative, locations = found$locations)
    if (isTRUE(found$truncated)) result$truncated <- TRUE
    reply$cmdSource <<- result
    invisible(TRUE)
  }

  # A Quarto or R Markdown chunk is a span of source lines. Nothing here
  # knits, renders, parses, or runs that span, and a child= option is not
  # opened. Only the body of one closed ```{r} fence is returned as code.
  # Another engine, an engine= or child= option, a missing closer, or a
  # body over 256 KiB returns the location without the text.
  chunk_document_limit <- 1024L^2
  chunk_code_limit <- 256L * 1024L

  # Comments can start after prose, or reopen after an earlier closer
  # on the same line. Ignore these delimiters inside fenced source.
  chunk_open_comment <- function(line) {
    markers <- gregexpr("<!--|-->", line)[[1L]]
    last <- markers[[length(markers)]]
    last > 0L && substr(line, last, last + 3L) == "<!--"
  }

  chunk_begin <- function(line) {
    # Treat ordinary Markdown code fences (including examples of R chunks)
    # as opaque until their own delimiter closes. Four spaces mark indented
    # code rather than an executable chunk.
    trimmed <- trimws(line)
    if (grepl("^ {0,3}<", line)) {
      # A comment inside raw HTML cannot close its enclosing element.
      tag <- regexec("^<(pre|script|style|textarea)([[:space:]>]|$)", trimmed, ignore.case = TRUE)
      parts <- regmatches(trimmed, tag)[[1L]]
      if (length(parts) >= 2L) {
        end <- paste0("</", parts[[2L]], "[[:space:]]*>")
        if (!grepl(end, trimmed, ignore.case = TRUE)) return(list(engine = "", html = end))
        line <- sub(paste0("^.*", end), "", line, ignore.case = TRUE)
      }
    }
    if (grepl("<!--", line, fixed = TRUE) && !grepl("^ {0,3}(`{3,}|~{3,})", line) && chunk_open_comment(line)) {
      return(list(engine = "", html = "-->"))
    }
    if (!grepl("^ {0,3}[`~]", line)) return(NULL)
    fence <- regmatches(trimmed, regexpr("^(`{3,}|~{3,})", trimmed))
    if (!length(fence)) return(NULL)
    found <- regexec("^ {0,3}`{3,}\\s*\\{([A-Za-z0-9_]+)(\\s*[, ].*)?\\}\\s*$", line)
    parts <- regmatches(line, found)[[1L]]
    if (length(parts) < 2L) return(list(fence = fence, engine = "", options = ""))
    options <- ""
    if (length(parts) >= 3L && !is.na(parts[[3L]]) && nzchar(parts[[3L]])) options <- parts[[3L]]
    list(fence = fence, engine = parts[[2L]], options = options)
  }

  chunk_end <- function(line, header) {
    if (identical(header$html, "-->")) return(grepl("-->", line, fixed = TRUE) && !chunk_open_comment(line))
    if (!is.null(header$html)) return(grepl(header$html, line, ignore.case = TRUE))
    if (!grepl("^ {0,3}[`~]", line)) return(FALSE)
    trimmed <- trimws(line)
    startsWith(trimmed, header$fence) && grepl("^(`+|~+)$", trimmed)
  }

  chunk_label <- function(options) {
    # TRE does not treat \s as whitespace inside a bracket expression.
    if (!nzchar(options) || grepl("^[[:space:]]*,", options)) return("")
    found <- regexec("^[[:space:]]*([^[:space:],]+)", options)
    parts <- regmatches(options, found)[[1L]]
    if (length(parts) < 2L || is.na(parts[[2L]])) return("")
    label <- parts[[2L]]
    if (nchar(label, "bytes") > 128L || !grepl("^[A-Za-z0-9._-]+$", label)) return("")
    label
  }

  chunk_foreign <- function(options) {
    grepl("(^|[[:space:],])['`\"]?(engine|child)['`\"]?[[:space:]]*=", options)
  }

  # knitr accepts both YAML mappings and comma-separated R options on #| lines.
  chunk_option_key <- "^[[:blank:]]*#\\|[[:blank:]]*(.*[,{][[:blank:]]*)?['`\"]?"

  # Run Current Chunk stays explicit. For batches, accept a single true
  # literal only. Never evaluate expressions, tags or multiline options.
  chunk_eval_disabled <- function(options, code) {
    key <- "(^|[[:space:],{])['`\"]?eval['`\"]?[[:blank:]]*[:=]"
    prefix <- "^[[:blank:]]*#\\|"
    lines <- strsplit(code, "\n", fixed = TRUE)[[1L]]
    fields <- c(options, sub(prefix, "", grep(prefix, lines, value = TRUE)))
    matches <- grep(key, fields, ignore.case = TRUE, value = TRUE)
    if (!length(matches)) return(FALSE)
    if (length(matches) != 1L) return(TRUE)
    found <- gregexpr(key, matches, ignore.case = TRUE)[[1L]]
    if (length(found) != 1L) return(TRUE)
    value <- substring(matches, found[[1L]] + attr(found, "match.length")[[1L]])
    !grepl("^[[:blank:]]*true[[:blank:]]*([,}]|$)", value, ignore.case = TRUE)
  }

  chunk_document <- function(relative) {
    if (!grepl("\\.(rmd|qmd)$", relative, ignore.case = TRUE) || !project_plot_file(relative)) {
      stop("Document must be a regular R Markdown or Quarto file inside the project")
    }
    full <- file.path(project, relative)
    info <- suppressWarnings(file.info(full, extra_cols = FALSE))
    size <- if (is.data.frame(info) && nrow(info) == 1L) info$size[[1L]] else NA_real_
    if (length(size) != 1L || is.na(size) || size < 0) stop("Cannot read the document")
    if (size > chunk_document_limit) stop("Document exceeds 1 MiB")
    if (size == 0) return(character())
    raw <- readBin(full, "raw", n = size + 1L)
    if (length(raw) != size) stop("Cannot read the document")
    if (any(raw == as.raw(0L))) stop("Document is not valid UTF-8")
    if (length(raw) >= 3L && identical(raw[1:3], as.raw(c(0xef, 0xbb, 0xbf)))) raw <- raw[-c(1L, 2L, 3L)]
    if (!length(raw)) return(character())
    text <- rawToChar(raw)
    Encoding(text) <- "UTF-8"
    if (!validUTF8(text)) stop("Document is not valid UTF-8")
    text <- gsub("\r\n", "\n", text, fixed = TRUE)
    text <- gsub("\r", "\n", text, fixed = TRUE)
    strsplit(text, "\n", fixed = TRUE)[[1L]]
  }

  chunk_located <- function(lines, relative, open, close, engine, options, closed) {
    foreign <- chunk_foreign(options)
    truncated <- FALSE
    code <- NULL
    if (closed && close > open + 1L) {
      body <- lines[seq.int(open + 1L, close - 1L)]
      if (any(grepl(paste0(chunk_option_key, "(engine|child)['`\"]?[[:blank:]]*[:=]"), body))) foreign <- TRUE
      if (sum(nchar(body, type = "bytes")) + length(body) - 1L > chunk_code_limit) truncated <- TRUE
      else if (identical(engine, "r") && !foreign) code <- paste(body, collapse = "\n")
    }
    runnable <- closed && identical(engine, "r") && !foreign && !truncated
    if (runnable && is.null(code)) code <- ""
    result <- list(found = TRUE, path = relative, engine = engine, runnable = runnable,
                   closed = closed, line = open, endLine = close)
    label <- chunk_label(options)
    if (nzchar(label)) result$label <- label
    if (truncated) result$truncated <- TRUE
    if (runnable) result$code <- code
    result
  }

  # Current and above must agree about fences and exclusions. Neither
  # operation evaluates code. For "above", the closing fence must itself
  # be above the cursor, even when the cursor is on a closing fence.
  chunk_scan <- function(lines, relative, line, above) {
    items <- if (above) list() else list(found = FALSE, path = relative)
    n <- length(lines)
    if (!n) return(items)
    fences <- grep("^ {0,3}(`{3,}|~{3,}|<)|<!--|-->|</(pre|script|style|textarea)[[:space:]]*>", lines, ignore.case = TRUE)
    if (grepl("^---[[:space:]]*$", lines[[1L]])) {
      endings <- grep("^(---|\\.\\.\\.)[[:space:]]*$", lines)
      if (length(endings) < 2L) return(items)
      fences <- fences[fences > endings[[2L]]]
    }
    header <- NULL
    for (i in fences) {
      if (is.null(header)) {
        if (i > line) break
        header <- chunk_begin(lines[[i]])
        open <- i
        next
      }
      if (!chunk_end(lines[[i]], header)) next
      wanted <- if (above) i < line else line <= i
      if (nzchar(header$engine) && wanted) {
        located <- chunk_located(lines, relative, open, i, header$engine, header$options, TRUE)
        if (!above) return(located)
        if (located$runnable && !chunk_eval_disabled(header$options, located$code)) {
          item <- list(line = located$line, endLine = located$endLine, code = located$code)
          if (!is.null(located$label)) item$label <- located$label
          items[[length(items) + 1L]] <- item
        }
      }
      header <- NULL
      if (i >= line) break
    }
    if (!above && !is.null(header) && nzchar(header$engine) && line <= n) {
      return(chunk_located(lines, relative, open, n, header$engine, header$options, FALSE))
    }
    items
  }

  chunk_at <- function(lines, relative, line) chunk_scan(lines, relative, line, FALSE)
  chunks_above <- function(lines, relative, line) chunk_scan(lines, relative, line, TRUE)

  publish_chunks_above <- function(request) {
    if (any(c("code", "run", "eval", "render", "knit") %in% names(request))) {
      stop("Chunks above does not evaluate submitted code")
    }
    if (!"line" %in% names(request)) stop("Invalid chunk line")
    line <- index_field(request[["line"]], 0L, 10000000L)
    if (line < 1L) stop("Invalid chunk line")
    relative <- text_field(request[["path"]], required = TRUE)
    reply$chunksAbove <<- list(
      path = relative, line = line,
      chunks = chunks_above(chunk_document(relative), relative, line)
    )
    invisible(TRUE)
  }

  publish_chunk_source <- function(request) {
    if (any(c("code", "run", "eval", "render", "knit") %in% names(request))) {
      stop("Chunk source does not evaluate submitted code")
    }
    if (!"line" %in% names(request)) stop("Invalid chunk line")
    line <- index_field(request[["line"]], 0L, 10000000L)
    if (line < 1L) stop("Invalid chunk line")
    relative <- text_field(request[["path"]], required = TRUE)
    reply$chunkSource <<- chunk_at(chunk_document(relative), relative, line)
  }

  # Which tool would render this document, and which format the front matter
  # names. Quarto is not started and rmarkdown is not loaded; a request field
  # cannot override the file. A .qmd reports Quarto or no engine. An .Rmd
  # reports rmarkdown, or Quarto only when that package is not installed.
  # Only a closed front matter block is read, and only a plain or one-level
  # nested format/output key. Folded YAML and later fences are ignored.
  render_matter_limit <- 256L

  render_extension <- function(relative) tolower(tools::file_ext(relative))

  render_fence <- function(line) {
    grepl("^---[[:space:]]*$", line) || grepl("^\\.\\.\\.[[:space:]]*$", line)
  }

  render_name <- function(text) {
    text <- project_trim(text)
    if (startsWith(text, "\"") || startsWith(text, "'")) {
      quote <- substr(text, 1L, 1L)
      inner <- substr(text, 2L, nchar(text))
      close <- regexpr(quote, inner, fixed = TRUE)
      if (close < 1L) return("")
      text <- substr(inner, 1L, close - 1L)
    } else {
      text <- sub("[[:space:]]+#.*$", "", text)
      text <- sub("[[:space:]].*$", "", text)
    }
    text <- sub(":[[:space:]]*$", "", text)
    if (!grepl("^[A-Za-z][A-Za-z0-9_-]{0,63}$", text)) return("")
    if (endsWith(text, "_document")) {
      short <- substr(text, 1L, nchar(text) - nchar("_document"))
      if (grepl("^[A-Za-z][A-Za-z0-9_-]{0,63}$", short)) return(short)
    }
    text
  }

  render_key <- function(lines, key) {
    if (!length(lines)) return("")
    prefix <- paste0("^", key, "[[:space:]]*:[[:space:]]*")
    for (i in seq_along(lines)) {
      line <- lines[[i]]
      if (!grepl(paste0("^", key, "[[:space:]]*:"), line)) next
      rest <- sub(prefix, "", line)
      trimmed <- project_trim(rest)
      if (nzchar(trimmed) && !startsWith(trimmed, "#")) return(render_name(rest))
      if (i == length(lines)) return("")
      nxt <- lines[[i + 1L]]
      if (!grepl("^[[:space:]]+[^[:space:]#]", nxt)) return("")
      token <- sub("^[[:space:]]+", "", nxt)
      token <- sub("[[:space:]:#].*$", "", token)
      return(render_name(token))
    }
    ""
  }

  render_matter <- function(lines) {
    empty <- list(format = "", output = "")
    if (!length(lines) || !grepl("^---[[:space:]]*$", lines[[1L]])) return(empty)
    end <- 0L
    last <- min(length(lines), render_matter_limit)
    if (last >= 2L) {
      for (i in seq.int(2L, last)) {
        if (render_fence(lines[[i]])) {
          end <- i
          break
        }
      }
    }
    if (end < 3L) return(empty)
    body <- lines[seq.int(2L, end - 1L)]
    list(format = render_key(body, "format"), output = render_key(body, "output"))
  }

  render_has_quarto <- function() {
    found <- Sys.which("quarto")
    length(found) == 1L && !is.na(found[[1L]]) && nzchar(found[[1L]])
  }

  render_has_rmarkdown <- function() {
    length(suppressWarnings(find.package("rmarkdown", quiet = TRUE))) > 0L
  }

  render_engine_for <- function(relative, quarto, rmarkdown) {
    ext <- render_extension(relative)
    if (identical(ext, "qmd")) if (quarto) return("quarto") else return("")
    if (identical(ext, "rmd") && rmarkdown) return("rmarkdown")
    if (identical(ext, "rmd") && quarto) return("quarto")
    ""
  }

  render_format_for <- function(relative, matter) {
    ext <- render_extension(relative)
    if (identical(ext, "qmd")) {
      if (nzchar(matter$format)) return(matter$format)
      return(matter$output)
    }
    if (nzchar(matter$output)) matter$output else matter$format
  }

  render_missing <- function(relative) {
    if (identical(render_extension(relative), "qmd")) {
      "Install Quarto to render this document"
    } else {
      "Install the rmarkdown package or Quarto"
    }
  }

  publish_render_engine <- function(request) {
    if (any(c("code", "run", "eval", "render", "knit") %in% names(request))) {
      stop("Render engine does not render or evaluate submitted code")
    }
    relative <- text_field(request[["path"]], required = TRUE)
    lines <- chunk_document(relative)
    matter <- render_matter(lines)
    quarto <- render_has_quarto()
    rmarkdown <- render_has_rmarkdown()
    engine <- render_engine_for(relative, quarto, rmarkdown)
    result <- list(
      path = relative, format = render_format_for(relative, matter), engine = engine,
      quarto = quarto, rmarkdown = rmarkdown
    )
    if (!nzchar(engine)) result$missing <- render_missing(relative)
    reply$renderEngine <<- result
    invisible(TRUE)
  }

  # Knitr records a failed chunk as "Quitting from <file>:<start>-<end>".
  # The file and those lines name the chunk. The log is not parsed as R,
  # Quarto is not started, and rmarkdown is not loaded. The chunk body is
  # not returned and not evaluated. A bracketed label in the log is ignored
  # so it cannot replace the label read from the document.
  render_error_limit <- 256L * 1024L
  render_error_line_limit <- 4096L

  render_error_read <- function(relative) {
    if (!project_plot_file(relative)) stop("Log must be a regular file inside the project")
    full <- file.path(project, relative)
    info <- suppressWarnings(file.info(full, extra_cols = FALSE))
    size <- if (is.data.frame(info) && nrow(info) == 1L) info$size[[1L]] else NA_real_
    if (length(size) != 1L || is.na(size) || size < 0) stop("Cannot read the log")
    if (size > render_error_limit) stop("Log exceeds 256 KiB")
    if (size == 0) return("")
    raw <- readBin(full, "raw", n = size + 1L)
    if (length(raw) != size) stop("Cannot read the log")
    if (length(raw) >= 3L && identical(raw[1:3], as.raw(c(0xef, 0xbb, 0xbf)))) raw <- raw[-c(1L, 2L, 3L)]
    if (!length(raw)) return("")
    if (any(raw == as.raw(0L))) stop("Log is not valid UTF-8")
    text <- rawToChar(raw)
    Encoding(text) <- "UTF-8"
    if (!validUTF8(text)) stop("Log is not valid UTF-8")
    text
  }

  render_error_number <- function(text) {
    if (!grepl("^[0-9]+$", text) || nchar(text) > 8L) return(NA_integer_)
    value <- suppressWarnings(as.integer(text))
    if (length(value) != 1L || is.na(value) || value < 1L || value > 10000000L) return(NA_integer_)
    value
  }

  render_error_line <- function(line) {
    found <- regexec(
      "(?:^|[[:space:]])Quitting from (.+):([0-9]{1,8})-([0-9]{1,8})(?=$|[[:space:]]|\\[)",
      line, perl = TRUE
    )
    parts <- regmatches(line, found)[[1L]]
    if (length(parts) < 4L) return(NULL)
    list(path = parts[[2L]], start = parts[[3L]], end = parts[[4L]])
  }

  render_error_relative <- function(token) {
    if (!is.character(token) || length(token) != 1L || is.na(token)) return("")
    token <- project_trim(gsub("\\", "/", token, fixed = TRUE))
    if (startsWith(token, "./")) token <- substring(token, 3L)
    if (!nzchar(token) || nchar(token, "bytes") > 4096L || Encoding(token) == "bytes" ||
        !validUTF8(token) || grepl("[[:cntrl:]]", token)) return("")
    document <- function(relative) {
      if (!nzchar(relative) || !project_plot_file(relative)) return("")
      if (!grepl("\\.(rmd|qmd)$", relative, ignore.case = TRUE)) return("")
      relative
    }
    found <- document(token)
    if (nzchar(found)) return(found)
    if (!(startsWith(token, "/") || grepl("^[A-Za-z]:/", token))) return("")
    link <- suppressWarnings(Sys.readlink(token))
    if (length(link) == 1L && !is.na(link) && nzchar(link)) return("")
    root <- tryCatch(normalizePath(project, winslash = "/", mustWork = TRUE), error = function(e) "")
    full <- tryCatch(normalizePath(token, winslash = "/", mustWork = TRUE), error = function(e) "")
    if (!nzchar(root) || !nzchar(full)) return("")
    Encoding(root) <- "UTF-8"
    Encoding(full) <- "UTF-8"
    if (!startsWith(full, paste0(root, "/"))) return("")
    document(substring(full, nchar(root) + 2L))
  }

  render_error_view <- function(relative, start, end, located) {
    result <- list(found = TRUE, path = relative, line = start, endLine = end,
                   inChunk = isTRUE(located$found))
    if (!isTRUE(located$found)) return(result)
    result$engine <- located$engine
    result$chunkLine <- located$line
    result$chunkEnd <- located$endLine
    result$closed <- isTRUE(located$closed)
    if (!is.null(located$label) && nzchar(located$label)) result$label <- located$label
    result
  }

  render_error_collect <- function(text) {
    if (!nzchar(text)) return(list(found = FALSE))
    text <- gsub("\r\n", "\n", text, fixed = TRUE)
    text <- gsub("\r", "\n", text, fixed = TRUE)
    for (line in strsplit(text, "\n", fixed = TRUE)[[1L]]) {
      if (!nzchar(line) || nchar(line, "bytes") > render_error_line_limit) next
      token <- render_error_line(line)
      if (is.null(token)) next
      relative <- render_error_relative(token$path)
      if (!nzchar(relative)) next
      start <- render_error_number(token$start)
      end <- render_error_number(token$end)
      if (is.na(start) || is.na(end) || end < start) next
      # The start line picks the chunk. The log text is not evaluated, and
      # the body that chunk source would return is left out of this reply.
      located <- chunk_at(chunk_document(relative), relative, start)
      return(render_error_view(relative, start, end, located))
    }
    list(found = FALSE)
  }

  publish_render_error <- function(request) {
    if (any(c("code", "run", "eval", "render", "knit") %in% names(request))) {
      stop("Render error does not render or evaluate submitted code")
    }
    relative <- text_field(request[["path"]], required = TRUE)
    reply$renderError <<- render_error_collect(render_error_read(relative))
    invisible(TRUE)
  }

  # A SQLite preview reads one project file. Submitted SQL is refused, the
  # password is never stored or copied into the expression, and nothing is
  # assigned in the global environment. The expression quotes identifiers and
  # has no row cap, so running it later reads the whole table. The preview
  # itself stops at the cap. Closing the connection drops that id.
  connections <- list()
  connection_seq <- 0L
  connection_limit <- 8L
  connection_preview_cap <- 100L
  connection_import_rows <- 100000L

  connection_stop <- function(message, secret) {
    if (nzchar(secret)) message <- gsub(secret, "[redacted]", message, fixed = TRUE)
    stop(message, call. = FALSE)
  }

  connection_secret <- function(request) {
    if (!"password" %in% names(request)) return("")
    value <- request[["password"]]
    if (is.null(value)) return("")
    if (!is.character(value) || length(value) != 1L || is.na(value) ||
        nchar(value, "bytes") > 4096L || Encoding(value) == "bytes" || !validUTF8(value) ||
        grepl("[[:cntrl:]]", value)) {
      stop("Expected a string")
    }
    value
  }

  connection_refuse_code <- function(request, secret) {
    if ("code" %in% names(request) || "sql" %in% names(request)) {
      connection_stop("A database connection does not evaluate submitted code", secret)
    }
  }

  connection_guard <- function(expr, secret) {
    tryCatch(expr, error = function(e) connection_stop(conditionMessage(e), secret))
  }

  connection_type <- function(declared) {
    if (!is.character(declared) || length(declared) != 1L || is.na(declared)) return("other")
    key <- toupper(trimws(declared))
    if (!nzchar(key)) return("other")
    if (grepl("INT", key, fixed = TRUE)) return("integer")
    if (grepl("REAL", key, fixed = TRUE) || grepl("FLOA", key, fixed = TRUE) ||
        grepl("DOUB", key, fixed = TRUE) || grepl("NUM", key, fixed = TRUE)) return("numeric")
    if (grepl("CHAR", key, fixed = TRUE) || grepl("CLOB", key, fixed = TRUE) ||
        grepl("TEXT", key, fixed = TRUE)) return("character")
    if (grepl("BOOL", key, fixed = TRUE) || grepl("LOGICAL", key, fixed = TRUE)) return("logical")
    "other"
  }

  connection_labels <- function(values, secret) {
    if (!is.character(values) || anyNA(values)) connection_stop("Cannot read the database catalog", secret)
    values <- enc2utf8(values)
    if (length(values) && (any(Encoding(values) == "bytes") || any(!validUTF8(values)) ||
                           any(nchar(values, "bytes") > 4096L))) {
      connection_stop("Cannot read the database catalog", secret)
    }
    values
  }

  connection_catalog <- function(con, secret) {
    found <- DBI::dbListTables(con)
    found <- found[!startsWith(found, "sqlite_")]
    if (length(found) > 256L) connection_stop("Database has too many tables", secret)
    found <- sort(connection_labels(found, secret), method = "radix")
    lapply(found, function(table_name) {
      quoted <- as.character(DBI::dbQuoteIdentifier(con, table_name))
      info <- DBI::dbGetQuery(con, paste0("PRAGMA table_info(", quoted, ")"))
      columns <- list()
      if (nrow(info)) {
        labels <- connection_labels(as.character(info$name), secret)
        if (length(labels) > 256L) connection_stop("Table has too many columns", secret)
        types <- as.character(info$type)
        columns <- lapply(seq_along(labels), function(j) {
          list(name = labels[[j]], type = connection_type(types[[j]]))
        })
      }
      list(name = table_name, columns = columns)
    })
  }

  # R reserves -2^31 for NA_integer_. Even RSQLite's character mode
  # treats -2^63 as the bit64 NA sentinel. Convert the entire affected
  # column in SQLite, before the first value crosses the driver boundary.
  # SQLite also permits text in a column with numeric affinity. A driver
  # can coerce it to zero if the first row is numeric. NULL has no type.
  # Never CAST a BLOB as text. Embedded zero bytes would be truncated
  # before RSQLite can report an incompatible storage class.
  # Reject embedded NULs in TEXT at the source (2). For a column requiring
  # text conversion (1), keep the 17 digits needed to round-trip a double.
  connection_probe <- paste0(
    "CASE WHEN max(typeof(%1$s) = 'text' AND instr(%1$s, char(0)) > 0) THEN 2 ",
    "WHEN NOT max(typeof(%1$s) = 'blob') AND (",
    "max(typeof(%1$s) = 'integer' AND %1$s NOT BETWEEN -2147483647 AND 2147483647)",
    " OR (max(typeof(%1$s) = 'text') AND max(typeof(%1$s) IN ('integer', 'real')))) THEN 1 ELSE 0 END"
  )
  connection_text <- paste0(
    "CASE typeof(%1$s) WHEN 'real' THEN printf('%%!.17g', %1$s) ",
    "ELSE CAST(%1$s AS TEXT) END AS %1$s"
  )
  connection_nul_error <- "SQLite text contains an embedded NUL byte"

  # Check all rows when the copied expression is run. An out-of-range ID
  # might occur after the preview, even in a column declared as NUMERIC.
  connection_code <- function(relative, fields, source) {
    paste0(
      "local({\n  con <- DBI::dbConnect(RSQLite::SQLite(), ", r_quote(relative),
      ", flags = RSQLite::SQLITE_RO, bigint = \"character\")\n",
      "  on.exit(DBI::dbDisconnect(con), add = TRUE)\n",
      "  fields <- c(", paste(vapply(fields, r_quote, character(1L)), collapse = ", "), ")\n",
      "  read_cols <- function(x) withCallingHandlers(DBI::dbGetQuery(con, paste0(\"SELECT \", paste(x, collapse = \", \"), ",
      r_quote(paste0(" FROM ", source)), ")), warning = function(w) stop(conditionMessage(w)))\n",
      "  DBI::dbWithTransaction(con, {\n",
      "    probe <- unlist(read_cols(sprintf(", r_quote(connection_probe), ", fields)))\n",
      "    if (any(probe == 2L)) stop(", r_quote(connection_nul_error), ")\n",
      "    wide <- which(probe == 1L)\n",
      "    fields[wide] <- sprintf(", r_quote(connection_text), ", fields[wide])\n",
      "    read_cols(fields)\n  })\n})"
    )
  }

  connection_schema <- function(con) DBI::dbGetQuery(con, "PRAGMA main.schema_version")[[1L]]

  # Each fetch is its own R call, so a pending interrupt can cancel the
  # preview before a partial page is published. A locked file returns at
  # once instead of stalling the session.
  connection_fetch <- function(con, sql, limit) {
    result <- NULL
    on.exit(if (!is.null(result)) tryCatch(DBI::dbClearResult(result), error = function(e) NULL), add = TRUE)
    result <- DBI::dbSendQuery(con, paste0(sql, " LIMIT ", limit + 1L))
    frame <- NULL
    repeat {
      batch <- DBI::dbFetch(result, n = 32L)
      if (!nrow(batch)) {
        if (is.null(frame)) frame <- batch
        break
      }
      frame <- if (is.null(frame)) batch else rbind(frame, batch)
      if (nrow(frame) > limit) break
    }
    truncated <- nrow(frame) > limit
    if (truncated) frame <- frame[seq_len(limit), , drop = FALSE]
    list(frame = frame, truncated = truncated)
  }

  connection_id <- function(request) {
    value <- request[["connection"]]
    if (!is.numeric(value) || length(value) != 1L || is.na(value) || !is.finite(value) ||
        value < 1 || value > .Machine$integer.max || value != floor(value)) {
      stop("Unknown connection")
    }
    as.character(as.integer(value))
  }

  connection_drop <- function(id) {
    item <- connections[[id]]
    connections[[id]] <<- NULL
    if (!is.null(item)) tryCatch(DBI::dbDisconnect(item$con), error = function(e) NULL)
  }

  connection_shutdown <- function() {
    for (id in names(connections)) connection_drop(id)
  }

  publish_connection_open <- function(request) {
    secret <- connection_secret(request)
    connection_refuse_code(request, secret)
    relative <- text_field(request[["path"]], required = TRUE)
    if (!grepl("\\.(sqlite3|sqlite|db)$", relative, ignore.case = TRUE) || !project_plot_file(relative)) {
      connection_stop("Database file must be a regular SQLite file inside the project", secret)
    }
    if (!requireNamespace("RSQLite", quietly = TRUE)) {
      connection_stop("Install the RSQLite package and restart R.", secret)
    }
    if (length(connections) >= connection_limit) connection_stop("Close a database connection first", secret)
    full <- file.path(project, relative)
    con <- NULL
    kept <- FALSE
    on.exit({
      if (!kept && !is.null(con)) tryCatch(DBI::dbDisconnect(con), error = function(e) NULL)
    }, add = TRUE)
    con <- connection_guard(
      DBI::dbConnect(RSQLite::SQLite(), full, flags = RSQLite::SQLITE_RO, bigint = "character"),
      secret
    )
    connection_guard(RSQLite::sqliteSetBusyHandler(con, function(...) 0L), secret)
    catalog <- connection_guard(DBI::dbWithTransaction(con, {
      list(version = connection_schema(con), tables = connection_catalog(con, secret))
    }), secret)
    tables <- catalog$tables
    connection_seq <<- connection_seq + 1L
    id <- connection_seq
    connections[[as.character(id)]] <<- list(con = con, path = relative, tables = tables, version = catalog$version)
    kept <- TRUE
    reply$connection <<- list(id = id, path = relative, tables = tables)
  }

  # Only catalog entries can reach dbQuoteIdentifier. Omission means all
  # columns for older clients. An empty explicit projection is never "all".
  connection_selection <- function(request, columns, secret) {
    if (!"selectedColumns" %in% names(request)) return(columns)
    items <- request[["selectedColumns"]]
    invalid <- function() connection_stop("Invalid SQLite column selection", secret)
    if (!is.list(items) || !is.null(names(items)) || !length(items) || length(items) > length(columns)) {
      invalid()
    }
    chosen <- vapply(items, function(item) {
      if (!is.character(item) || length(item) != 1L || is.na(item) || nchar(item, "bytes") > 4096L ||
          Encoding(item) == "bytes" || !validUTF8(item)) invalid()
      item
    }, character(1L))
    at <- match(chosen, vapply(columns, function(column) column$name, character(1L)))
    if (anyNA(at) || anyDuplicated(at)) invalid()
    columns[at]
  }

  connection_sql <- function(fields, source) {
    paste0("SELECT ", paste(fields, collapse = ", "), " FROM ", source)
  }

  # Check the projected values in SQLite before copying them into R. Both
  # reads use the same snapshot, so a concurrent writer cannot invalidate
  # the budget check. A full import never assigns a truncated result.
  connection_read <- function(id, item, fields, source, limit = NULL) {
    con <- item$con
    preview <- !is.null(limit)
    cap <- if (preview) limit else min(connection_import_rows, import_cell_limit %/% length(fields))
    bytes <- paste0("coalesce(length(CAST(", fields, " AS BLOB)), 0)", collapse = " + ")
    probe <- paste(sprintf(connection_probe, fields), collapse = ", ")
    size_query <- paste0("SELECT count(*), total(", bytes, "), ", probe, " FROM (SELECT ",
                         paste(fields, collapse = ", "), " FROM ", source, " LIMIT ", cap + 1L, ")")
    # A read-only snapshot also has to end on an interrupt, which is not
    # an error condition in R. Release it even if a fetch was cancelled.
    DBI::dbBegin(con)
    on.exit(DBI::dbRollback(con), add = TRUE)
    if (!identical(item$version, connection_schema(con))) {
      on.exit(connection_drop(id), add = TRUE, after = TRUE)
      reply$errorCode <<- "connectionSchemaChanged"
      stop("The SQLite schema changed. Reconnect and preview the table again.")
    }
    size <- DBI::dbGetQuery(con, size_query)
    if (preview) {
      if (size[[2L]] > import_byte_limit) stop("SQLite preview exceeds 8 MiB")
    } else if (size[[1L]] > cap || size[[2L]] > import_byte_limit) {
      reply$errorCode <<- "connectionImportLimit"
      stop("SQLite import exceeds the row, cell or byte limit")
    }
    storage <- unlist(size[-(1:2)], use.names = FALSE)
    if (any(storage == 2L)) stop(connection_nul_error)
    wide <- which(storage == 1L)
    fields[wide] <- sprintf(connection_text, fields[wide])
    sql <- connection_sql(fields, source)
    # A driver warning about a further incompatible storage class must
    # never turn into an apparently successful, partially coerced import.
    result <- withCallingHandlers({
      if (preview) {
        connection_fetch(con, sql, limit)
      } else {
        frame <- DBI::dbGetQuery(con, paste0(sql, " LIMIT ", cap + 1L))
        if (nrow(frame) != size[[1L]]) stop("The SQLite table changed during import")
        list(frame = frame)
      }
    }, warning = function(w) stop("Cannot read SQLite values without loss"))
    result$wide <- wide
    result
  }

  publish_connection_data <- function(request, commit) {
    secret <- connection_secret(request)
    connection_refuse_code(request, secret)
    id <- connection_id(request)
    item <- connections[[id]]
    if (is.null(item)) connection_stop("Unknown connection", secret)
    name <- connection_labels(text_field(request[["table"]], required = TRUE), secret)
    found <- NULL
    for (candidate in item$tables) {
      if (identical(candidate$name, name)) found <- candidate
    }
    if (is.null(found) || !length(found$columns)) connection_stop("Unknown table", secret)
    options <- c("id", "op", "connection", "table", "name", "selectedColumns",
                 if (commit) "replace" else c("limit", "password", "interruptible"))
    if (!all(names(request) %in% options)) {
      connection_stop("Unexpected SQLite import option", secret)
    }
    columns <- connection_selection(request, found$columns, secret)
    labels <- vapply(columns, function(column) column$name, character(1L))
    fields <- as.character(DBI::dbQuoteIdentifier(item$con, labels))
    source <- as.character(DBI::dbQuoteIdentifier(item$con, name))
    # SQL keeps SQLite's native values. The R expression also guards
    # against driver coercion when the full projection is read into R.
    sql <- connection_sql(fields, source)
    code <- connection_code(item$path, fields, source)
    if (commit || "name" %in% names(request)) {
      object_name <- import_object_name(request, required = TRUE)
      code <- import_assignment(object_name, code)
    }
    if (nzchar(secret) && any(grepl(secret, c(code, sql), fixed = TRUE))) {
      connection_stop("Cannot copy this query", secret)
    }
    if (commit) import_claim(object_name, import_replace(request))
    limit <- if (commit) NULL else index_field(request[["limit"]], 50L, connection_preview_cap)
    fetched <- connection_guard(connection_read(id, item, fields, source, limit), secret)
    frame <- fetched$frame
    for (i in fetched$wide) columns[[i]]$type <- "character"
    payload <- list(code = code, sql = sql, columns = columns, textColumns = as.list(labels[fetched$wide]))
    if (commit) {
      payload$rowCount <- nrow(frame)
      payload$columnCount <- ncol(frame)
      base::assign(object_name, frame, envir = .GlobalEnv)
      reply$importPreview <<- payload
      reply$imported <<- object_name
      return(invisible(TRUE))
    }
    # Publish only after the fetch finishes, so an interrupt cannot leave a partial page.
    payload$connection <- as.integer(id)
    payload$table <- name
    payload$rows <- import_rows(frame)
    payload$sampled <- nrow(frame)
    payload$truncated <- fetched$truncated
    reply$connectionPreview <<- payload
  }

  publish_connection_close <- function(request) {
    secret <- connection_secret(request)
    connection_refuse_code(request, secret)
    id <- connection_id(request)
    if (is.null(connections[[id]])) connection_stop("Unknown connection", secret)
    connection_drop(id)
    reply$connection <<- list(id = as.integer(id), open = FALSE)
  }

  dispatch <- function(request) {
    op <- text_field(request$op, required = TRUE)
    if (op %in% c("workspacePreview", "workspaceApply", "workspaceCancel", "workspaceSave")) {
      if (op %in% c("workspacePreview", "workspaceSave")) workspace_pending <<- NULL
      index_cache <<- NULL
      export_read <<- NULL
      reply$workspace <<- workspace_op(request)
      return(invisible(TRUE))
    }
    # Any other foreground request releases the preview and makes a late
    # confirmation harmless. A background job status poll does not execute.
    if (!is.null(workspace_pending) && op != "jobStatus") workspace_pending <<- NULL
    if (op == "refreshTable" && !is.null(export_read)) stop("Table export is active")
    exporting <- op == "table" && flag(request[["exportWindow"]])
    if (op %in% c("execute", "load", "loadAll", "clearObjects", "removeObjects", "resolveObject", "cmdSource",
                  "importData", "jobImport", "connectionImport")) drill_roots <<- list()
    if (!exporting && op != "jobStatus") export_read <<- NULL
    if (op == "table") {
      if (flag(request$refresh)) index_cache <<- NULL
    } else if (op != "jobStatus" && (isTRUE(index_cache$by_reference) ||
               !op %in% c("columnValues", "columnProfile", "columnRange", "duplicateGroups", "schema", "queryCode", "tableDrill"))) {
      index_cache <<- NULL
    }
    name <- text_field(request[["name"]])
    query <- text_field(request$query)
    path <- object_path(request[["objectPath"]], request[["objectMembers"]])
    label <- text_field(request[["environment"]], required = "environment" %in% names(request))
    env <- .GlobalEnv
    preview_id <- text_field(request[["previewID"]])
    if (op == "exportPlot" && (!initialized || !all(names(request) %in% c("id", "op", "name", "format", "width", "height")))) {
      stop("Invalid plot export request")
    }
    if (op == "removeObjects" && !all(names(request) %in% c("id", "op", "expectedObjects", "names"))) {
      stop("Expected only global object names")
    }
    if (op == "clearObjects" && !all(names(request) %in% c("id", "op", "expectedObjects"))) {
      stop("Expected only global object names")
    }
    if (!initialized && op != "stop") initialize_project()
    if (op %in% c("load", "execute")) resolved <<- list()
    if (nzchar(label) || op %in% c("environment", "resolveObject")) {
      if (!op %in% c("environment", "resolveObject", "children", "objectFind", "inspect", "table", "columnValues", "columnProfile", "columnRange", "duplicateGroups", "schema", "widget", "queryCode")) {
        stop("This operation does not accept a package environment")
      }
      pkg <- package_source(label)
      env <- pkg$env
      if (op != "environment" && !(op %in% c("table", "columnValues", "columnProfile", "columnRange", "duplicateGroups", "schema", "queryCode") && nzchar(preview_id)) &&
          !name %in% pkg$members) stop("Expected an attached package object")
      reply$environment <<- label
    }
    switch(op,
      start = {
        welcome()
        project_info()
        reply$rscriptPath <<- file.path(R.home("bin"), if (.Platform$OS.type == "windows") "Rscript.exe" else "Rscript")
        reply$rVersion <<- as.character(getRversion())
        reply$project <<- project_report
      },
      projectFile = {
        if (length(path)) stop("This operation does not accept an object path")
        if (any(c("code", "restore", "run", "render", "eval", "knit",
                  "history", "indent", "loadHistory", "saveHistory") %in% names(request))) {
          stop("This operation does not restore the workspace or run project scripts")
        }
        reply$project <<- project_report
      },
      execute = {
        if ("chunkPath" %in% names(request)) {
          relative <- text_field(request[["chunkPath"]], required = TRUE)
          if (!grepl("\\.(qmd|rmd|ipynb)$", relative, ignore.case = TRUE) || !project_plot_file(relative)) {
            stop("Expected a document inside the project")
          }
          # Keep the startup project fixed for lookups and project libraries.
          # Resolve relative input independently for each dedicated execution.
          setwd(dirname(file.path(project, relative)))
        }
        active_plot_source <<- accepted_plot_source(request[["plotSource"]])
        execute(text_field(request$code, required = TRUE))
      },
      exportPlot = {
        format <- text_field(request[["format"]], required = TRUE)
        # Both edges travel together. Omitting them keeps the recorded page.
        page <- c(9, 6)
        if ("width" %in% names(request) || "height" %in% names(request)) {
          if (!all(c("width", "height") %in% names(request))) stop("Invalid plot page size")
          page <- c(plot_page(request[["width"]]), plot_page(request[["height"]]))
        }
        reply$plotExport <<- export_plot(name, format, page[[1L]], page[[2L]])
      },
      plotSource = publish_plot_source(request, name),
      chunkSource = {
        if (length(path)) stop("This operation does not accept an object path")
        publish_chunk_source(request)
      },
      chunksAbove = {
        if (length(path)) stop("This operation does not accept an object path")
        publish_chunks_above(request)
      },
      renderEngine = {
        if (length(path)) stop("This operation does not accept an object path")
        publish_render_engine(request)
      },
      renderError = {
        if (length(path)) stop("This operation does not accept an object path")
        publish_render_error(request)
      },
      objects = NULL,
      clearObjects = clear_objects(request[["expectedObjects"]]),
      removeObjects = clear_objects(request[["expectedObjects"]], request[["names"]]),
      environment = reply$environmentObjects <<- objects(env, pkg$members, TRUE),
      resolveObject = {
        if (length(path) || bindingIsActive(name, env)) stop("Cannot resolve this binding")
        value <- get(name, envir = env, inherits = FALSE)
        if (is.null(lazy_bindings)) resolved[[environmentName(env)]][[name]] <<- list(value = value)
        result <- object_summary(name, value)
        result$builtin <- TRUE
        reply$resolvedObject <<- result
      },
      children = reply$children <<- object_children(request, name, path, env),
      objectFind = reply$objectFind <<- object_find(request, name, path, env),
      inspect = inspect_object(object_value(name, path, env)),
      schema = {
        if (!flag(request[["stableOnly"]]) || length(path) ||
            (!nzchar(preview_id) && (!nzchar(name) || nzchar(label)))) {
          stop("Expected a stable named table or pinned preview")
        }
        source <- if (nzchar(preview_id)) lookup(name, preview_id, label) else object_value(name, path, env)
        reply$schema <<- table_schema(source)
      },
      columnValues = {
        source <- if (nzchar(preview_id)) lookup(name, preview_id, label) else object_value(name, path, env)
        result <- column_values(request, source)
        reply$values <<- as.list(result$values)
        reply$moreValues <<- result$more
      },
      columnProfile = {
        source <- if (nzchar(preview_id)) lookup(name, preview_id, label) else object_value(name, path, env)
        reply$columnProfile <<- column_profile(request, source)
      },
      columnRange = {
        source <- if (nzchar(preview_id)) lookup(name, preview_id, label) else object_value(name, path, env)
        reply$columnRange <<- column_range(request, source)
      },
      duplicateGroups = {
        source <- if (nzchar(preview_id)) lookup(name, preview_id, label) else object_value(name, path, env)
        reply$duplicateGroups <<- duplicate_groups(request, source)
      },
      tableDrill = {
        reply$drill <<- table_drill(request, name)
      },
      # The dispatch preamble dropped both the export reference and index.
      releaseTableExport = invisible(NULL),
      refreshTable = reply$table <<- refresh_table(request, name),
      table = {
        stable <- flag(request[["stableOnly"]])
        if (exporting && (!stable || length(path) || nzchar(label) ||
                          (name %in% system_names && !nzchar(preview_id)))) {
          stop("Expected a stable named table or pinned preview")
        }
        # An active binding can mutate other tables, replace itself, or throw
        # during lookup. Decide whether to reuse an index before reading it.
        if ((length(path) || nzchar(label) || name %in% system_names) && !nzchar(preview_id)) {
          # Resolve a nested table once. Subsequent pages use the same
          # snapshot even if the containing list changes between requests.
          value <- object_value(name, path, env)
          request$name <- if (nzchar(label)) paste0(label, "::", name) else name
          keys <- path_members(path)
          for (step in seq_along(path)) {
            part <- if (nzchar(keys[[step]])) shorten(keys[[step]], 256L) else paste0("[[", path[[step]], "]]")
            request$name <- paste0(request$name, part)
          }
          request$previewID <- as.character(reply$id)
          reply$table <<- table_page(request, value)
          # Keep the binding and positions. The display name is not code.
          pending_preview <<- list(id = request$previewID, value = value, name = request$name, environment = label,
                                   anchor = list(root = name, path = path, environment = label))
          return(invisible(NULL))
        }
        active <- !stable && !nzchar(preview_id) && bindingIsActive(name, .GlobalEnv)
        if (active || !identical(name, index_cache$key$name) ||
            !identical(request$previewID, index_cache$key$previewID)) {
          index_cache <<- NULL
        }
        # Background pages, exports and agent reads must never invoke a
        # getter or force a promise. Explicit fresh reads retain that option.
        source <- if (stable && !nzchar(preview_id)) object_value(name, path, env) else lookup(name, preview_id, label)
        if (exporting) {
          revision <- export_revision(request, source)
          source <- export_read$data
        }
        reply$table <<- named_table_page(request, source, cacheable = !active)
        if (exporting) reply$table$exportRevision <<- revision
      },
      queryCode = {
        # Translating a query must not run it or publish a page.
        source <- query_source(request, name, path, label, env)
        if (is.null(source$anchor)) {
          reply$queryUnnamed <<- TRUE
        } else {
          reply$queryCode <<- query_expression(source$value, source$anchor, request)
        }
      },
      packages = {
        # Mirrors apply only to an explicit index check. A plain package list
        # stays local and ignores a repositories field it does not use.
        if (flag(request[["checkUpdates"]])) package_updates(request)
      },
      install = , update = , remove = , load = package_action(op, name, request),
      upgrade = package_upgrade(request),
      renvLibraries = {
        if (length(path)) stop("This operation does not accept an object path")
        if (any(c("code", "run", "eval", "render", "knit", "install", "load", "restore",
                  "libraries", "path", "external.libraries") %in% names(request))) {
          stop("External libraries are read from renv settings and are not loaded from submitted code")
        }
        publish_external_libraries()
      },
      renvStatus = , renvInit = , renvSnapshot = , renvRestore = renv_action(op),
      help = reply$help <<- documentation(name, query),
      search = reply$help <<- search_results(utils::help.search(query, agrep = FALSE)),
      widget = publish_widget(save_widget(object_value(name, path, env))),
      importPreview = {
        if (length(path)) stop("This operation does not accept an object path")
        publish_import(request, FALSE)
      },
      importData = {
        if (length(path)) stop("This operation does not accept an object path")
        publish_import(request, TRUE)
      },
      jobStart = {
        if (length(path)) stop("This operation does not accept an object path")
        publish_job_start(request)
      },
      jobRerun = {
        if (length(path)) stop("This operation does not accept an object path")
        publish_job_rerun(request)
      },
      jobStatus = reply$job <<- job_public(job_get(request)),
      jobCancel = reply$job <<- job_public(job_cancel(job_get(request))),
      jobImport = {
        if (length(path)) stop("This operation does not accept an object path")
        publish_job_import(request)
      },
      cmdSource = {
        if (length(path)) stop("This operation does not accept an object path")
        publish_cmd_source(request)
      },
      loadAll = {
        if (length(path)) stop("This operation does not accept an object path")
        publish_package_load(request)
      },
      connectionOpen = {
        if (length(path)) stop("This operation does not accept an object path")
        publish_connection_open(request)
      },
      connectionPreview = , connectionImport = {
        if (length(path)) stop("This operation does not accept an object path")
        publish_connection_data(request, identical(op, "connectionImport"))
      },
      connectionClose = {
        if (length(path)) stop("This operation does not accept an object path")
        publish_connection_close(request)
      },
      stop = job_shutdown(),
      stop("Unknown session operation")
    )
  }

  read_stream <- function(path) {
    limit <- 256L * 1024L
    # Look ahead by up to three bytes, the longest possible UTF-8 tail.
    # Drop only a character that actually straddles the preview boundary.
    # A stray continuation byte just past the cap must not eat valid text.
    bytes <- readBin(path, "raw", n = limit + 3L)
    bytes[bytes == as.raw(0)] <- charToRaw("?")
    truncated <- length(bytes) > limit
    if (truncated) {
      end <- limit
      for (i in (limit - 2L):limit) {
        lead <- as.integer(bytes[i])
        if (lead < 0xc2 || lead > 0xf4) next
        last <- i + if (lead < 0xe0) 1L else if (lead < 0xf0) 2L else 3L
        if (last > limit && last <= length(bytes) && validUTF8(rawToChar(bytes[i:last]))) {
          end <- i - 1L
          break
        }
      }
      bytes <- bytes[seq_len(end)]
    }
    value <- iconv(rawToChar(bytes), from = "UTF-8", to = "UTF-8", sub = "?")
    # Some iconv implementations accept sequences above U+10FFFF when
    # converting UTF-8 to itself. Ark requires a valid UTF-8 JSON frame.
    if (!validUTF8(value)) {
      value <- gsub("(?:\\xF4[\\x90-\\xBF]|[\\xF5-\\xFF])[\\x80-\\xBF]*",
                    "?", value, perl = TRUE, useBytes = TRUE)
      Encoding(value) <- "UTF-8"
    }
    if (truncated) paste0(value, "\n\u2026") else value
  }

  # The entire session runs inside one top-level repeat. With warn=0 R
  # would otherwise flush deferred warnings only after the session ends.
  # Give each desktop submission a boundary without changing the option
  # or interfering with inner handlers, custom warning expressions or errors.
  dispatch_console <- function(request) {
    pending <- list()
    on.exit({
      if (length(pending)) writeLines(utils::capture.output(print.warnings(pending)), stderr())
    })
    withCallingHandlers(dispatch(request), warning = function(w) {
      if (!isTRUE(getOption("warn") == 0L) || !is.null(getOption("warning.expression")) ||
          !inherits(w, "simpleWarning")) return()
      restart <- findRestart("muffleWarning", w)
      if (is.null(restart)) return()
      if (length(pending) < min(50L, getOption("nwarnings", 50L))) {
        text <- substr(conditionMessage(w), 1L, getOption("warning.length", 1000L))
        pending <<- c(pending, structure(list(conditionCall(w)), names = text))
      }
      invokeRestart(restart)
    })
  }

  # The desktop can watch an execution sink or wait for R to enter a read.
  # These private markers are optional. An existing file (including a symlink)
  # must never be opened for writing or deleted by this request.
  publish_marker <- function(name, path = NULL) {
    marker <- file.path(output_dir, name)
    created <- FALSE
    tryCatch(suppressWarnings({
      handle <- file(marker, open = "wx")
      created <- TRUE
      tryCatch(if (!is.null(path)) cat(basename(path), file = handle), finally = close(handle))
    }), error = function(e) NULL)
    if (created) marker
  }

  process <- function(request) {
    on.exit(environment_counts <<- NULL, add = TRUE)
    view <- debug_view
    widgets <- debug_widgets
    debug_view <<- NULL
    debug_widgets <<- list()
    reply <<- list(id = index_field(request$id), ok = TRUE)
    merge <- flag(request[["mergeConsole"]])
    stream <- flag(request[["streamConsole"]]) && ark && merge && reply$id > 0L &&
      identical(request[["op"]], "execute")
    request[["mergeConsole"]] <- NULL
    request[["streamConsole"]] <- NULL
    request[["interactiveInput"]] <- NULL
    if ("livePreviewIDs" %in% names(request)) {
      retain_previews(request[["livePreviewIDs"]])
      request[["livePreviewIDs"]] <- NULL
    }
    after_debug <- ark && identical(request[["op"]], "objects") && isTRUE(request[["afterDebug"]])
    if (after_debug) {
      drill_roots <<- list()
      resolved <<- list()
    } else {
      plots <<- list()
    }
    processing <<- TRUE
    on.exit({
      active_plot_source <<- NULL
      plots <<- list()
      skipped_debug_plot <<- FALSE
      processing <<- FALSE
    }, add = TRUE)
    if (!ark && isTRUE(request$op %in% c("execute", "importPreview", "connectionPreview", "table", "refreshTable", "objectFind")) &&
        isTRUE(request[["interruptible"]]) && nzchar(reply_prefix)) {
      # Only the desktop opts into this extra frame. It must match both
      # the submitted request and the host-owned process before SIGINT.
      cat("\n", reply_prefix, encode(list(id = reply$id, executingPID = Sys.getpid())), "\n", sep = "")
      flush(stdout())
    }
    out <- tempfile("console-", output_dir)
    log <- if (!merge) tempfile("messages-", output_dir)
    marker <- NULL
    # Keep user output and diagnostics off the JSON stream. Read only a bounded
    # prefix back from disk, even if a command prints millions of rows.
    output <- file(out, open = if (stream) "wx" else "wt", encoding = "UTF-8")
    on.exit(unlink(c(marker, out, log), expand = FALSE), add = TRUE)
    # One open connection preserves interleaved writes, including partial
    # lines. Other callers (including ACP) still receive separate streams.
    destination <- if (merge) output else file(log, open = "wt", encoding = "UTF-8")
    # The interactive kernel can already have its own output diversions.
    depth <- sink.number()
    message_id <- sink.number(type = "message")
    previous <- if (message_id != 2L) getConnection(message_id)
    sink(output)
    sink(destination, type = "message")
    tryCatch({
      if (stream) marker <- publish_marker(paste0("stream-", reply$id, ".txt"), out)
      if (ark && reply$id > 0L && isTRUE(request[["interruptible"]]) &&
          isTRUE(request$op %in% c("table", "refreshTable", "objectFind"))) {
        marker <- publish_marker(paste0("reading-", reply$id, ".ready"))
      }
      tryCatch(allowInterrupts(if (merge) dispatch_console(request) else dispatch(request)), interrupt = function(e) {
        if (!identical(request$op, "schema")) index_cache <<- NULL
        reply$ok <<- FALSE
        reply$interrupted <<- TRUE
      }, error = function(e) {
        if (!isTRUE(request$op %in% c("columnValues", "columnProfile", "columnRange", "duplicateGroups", "schema", "queryCode"))) index_cache <<- NULL
        reply$ok <<- FALSE
        reply$error <<- conditionMessage(e)
      })
      if (identical(request$op, "execute") || after_debug) {
        if (after_debug) {
          collect_debug_plot()
          if (skipped_debug_plot) reply$debugPlotSkipped <<- TRUE
          if (isTRUE(reply$ok) && reply$id > 0L) {
            for (saved in widgets) publish_widget(saved)
            if (!is.null(view)) {
              id <- as.character(reply$id)
              reply$table <<- view$page
              reply$table$previewID <<- id
              pending_preview <<- list(id = id, value = view$value)
            }
          }
        } else capture_plot()
        available <- reasons <- structure(list(), names = character())
        whole_points <- list()
        convertible <- NULL
        for (key in names(vector_cache)) {
          item <- vector_cache[[key]]
          if (is.raw(item$svg)) {
            if (is.null(convertible)) convertible <- plot_pdf_converter()
            available[[key]] <- if (convertible) list("svg", "pdf") else list("svg")
            if (convertible) whole_points[[length(whole_points) + 1L]] <- key
          } else if (is.null(item$plot)) {
            reasons[[key]] <- item$reason
          } else {
            available[[key]] <- as.list(vector_formats)
          }
        }
        reply$vectorPlots <<- available
        reply$vectorPlotReasons <<- reasons
        reply$wholePointPDFs <<- whole_points
      }
      reply$plots <<- plots
      imported <- isTRUE(reply$ok) && isTRUE(request$op %in% c("importData", "connectionImport"))
      if (imported || isTRUE(request$op %in% c("start", "execute", "objects", "load", "loadAll", "clearObjects", "removeObjects", "resolveObject")) ||
          (isTRUE(reply$ok) && identical(request$op, "workspaceApply"))) {
        console_members <<- list()
        console_budget <<- 8192L
        keys <- ls(envir = .GlobalEnv, all.names = TRUE)
        reply$objects <<- objects(.GlobalEnv, setdiff(keys, system_names))
        reply$builtinObjects <<- objects(.GlobalEnv, intersect(keys, system_names), TRUE)
        verified <- names(attached_packages())
        namespaces <- loadedNamespaces()
        reply$environments <<- as.list(verified)
        # The completion index may be omitted or truncated. The Packages
        # panel must also see import-only dependencies and unloads.
        reply$namespaces <<- as.list(namespaces)
        reply$consoleIndex <<- console_index(verified, namespaces)
      }
      if (isTRUE(request$op %in% c("packages", "install", "update", "upgrade", "remove", "load",
                                  "renvInit", "renvSnapshot", "renvRestore"))) {
        reply$packages <<- package_list()
      }
    }, finally = {
      sink(previous, type = "message")
      while (sink.number() > depth) sink()
      if (!merge) close(destination)
      close(output)
    })
    reply$output <<- read_stream(out)
    reply$log <<- if (merge) "" else read_stream(log)
    # Ark runs top-level task callbacks even after an operation that
    # refused its read. Tell the UI before it can schedule that operation.
    if (!length(getTaskCallbackNames())) {
      reply$allowAutoRefresh <<- TRUE
    } else if (!is.null(reply[["table"]])) {
      reply$table$refreshable <<- NULL
    }
    reply
  }

  # A large catalog is an array of scalar records. Let jsonlite encode the
  # columns in batches instead of dispatching once per field per object.
  # Missing optional keys become NA and are omitted by the data-frame
  # writer. Callers with real NA values keep the ordinary null encoding.
  catalog_records <- function(items) {
    keys <- unique(unlist(lapply(items, names), use.names = FALSE))
    columns <- lapply(keys, function(key) {
      blank <- switch(key,
        name = , type = , summary = , binding = , kind = NA_character_,
        rows = , columns = , childCount = NA_real_,
        NA)
      vapply(items, function(item) {
        value <- item[[key]]
        if (is.null(value)) blank else value
      }, blank, USE.NAMES = FALSE)
    })
    structure(columns, names = keys, class = "data.frame",
              row.names = c(NA_integer_, -length(items)))
  }

  # Before 1.8.5 jsonlite capped even digits=17 at 15 significant digits.
  # That can collapse adjacent endpoints or send double.xmax as infinity.
  # Numeric summaries contain only internal records and primitive values.
  # Reject incoming classes before enabling verbatim JSON, except the
  # integer vector that keeps outsideRows an array even for one outlier.
  legacy_jsonlite_numbers <- numeric_version(getNamespaceVersion("jsonlite")) < "1.8.5"
  exact_summary_numbers <- function(x) {
    if (is.object(x)) {
      if (identical(class(x), "AsIs") && typeof(x) == "integer") return(x)
      stop("Unexpected class in numeric summary")
    }
    if (is.list(x)) return(lapply(x, exact_summary_numbers))
    if (is.double(x) && length(x) == 1L && is.finite(x)) {
      return(structure(chartr(",", ".", sprintf("%.17g", x)), class = "json"))
    }
    x
  }

  encode <- function(response) {
    if (is.list(response)) {
      if (legacy_jsonlite_numbers && (identical(response[["columnProfile"]]$mode, "numbers") ||
          isTRUE(response[["columnRange"]]$numeric))) {
        return(jsonlite::toJSON(exact_summary_numbers(response), json_verbatim = TRUE,
                                auto_unbox = TRUE, digits = 17L, na = "null", null = "null"))
      }
      for (key in c("objects", "environmentObjects")) {
        if (length(response[[key]]) < 512L) next
        if (anyNA(response, recursive = TRUE)) break
        records <- tryCatch(catalog_records(response[[key]]), error = function(e) NULL)
        if (!is.null(records)) {
          response[[key]] <- records
          return(jsonlite::toJSON(response, auto_unbox = TRUE, digits = 17L, null = "null"))
        }
      }
    }
    # Four decimal places (jsonlite's default) can reduce a complete
    # column range to zero. Keep enough significant digits for doubles.
    jsonlite::toJSON(response, auto_unbox = TRUE, digits = 17L, na = "null", null = "null")
  }

  # Include the host's marker and both line breaks, reserving CRLF on Windows.
  payload_limit <- 16 * 1024^2 - nchar(reply_prefix, type = "bytes") - 4L
  process_frame <- function(line) {
    request <- NULL
    id <- 0L
    # After importIntoEnv succeeds, optional object descriptions must not
    # turn the confirmed mutation into a reported failure. Discard both
    # catalog caches and return just the receipt if refresh or encoding fails.
    workspace_applied <- function() {
      is.list(request) && identical(request[["op"]], "workspaceApply") &&
        isTRUE(reply$ok) && identical(id, reply$id) && !is.null(reply[["workspace"]]) &&
        identical(request[["workspaceId"]], reply$workspace$id)
    }
    workspace_receipt <- function() {
      console_path <<- NULL
      console_members <<- list()
      encode(list(id = id, ok = TRUE, objects = list(), builtinObjects = list(),
                  workspace = c(reply$workspace, list(catalogOmitted = TRUE))))
    }
    encoded <- tryCatch({
      request <- jsonlite::parse_json(line, simplifyVector = FALSE)
      id <- index_field(request$id)
      result <- process(request)
      if (workspace_password_used) result$workspaceBlocked <- TRUE
      payload <- encode(result)
      # Drop optional references before touching the requested window.
      if (!is.null(result[["table"]]$pinVersion) && nchar(payload, type = "bytes") > payload_limit) {
        if (!is.null(result$table$pinColumns)) {
          result$table$pinColumns <- NULL
          payload <- encode(result)
        }
        if (nchar(payload, type = "bytes") > payload_limit) {
          result$table$pinVersion <- NULL
          payload <- encode(result)
        }
      }
      # Escaped quotes can nearly double a valid 8 MiB cell window.
      # Optional annotations must never displace an otherwise valid page.
      if ((!is.null(result[["table"]]$valueLabels) || !is.null(result[["table"]]$drillToken)) &&
          nchar(payload, type = "bytes") > payload_limit) {
        result$table$valueLabels <- NULL
        if (!is.null(result$table$drillToken)) {
          result$table$drillToken <- NULL
          result$table$cellDetails <- NULL
        }
        payload <- encode(result)
      }
      # A catalog accompanies most executions, including failed ones. It
      # must never turn successful code into a failure or hide its original
      # error. Retain every name and its action guards in the compact form.
      if (!is.null(result[["objects"]]) && nchar(payload, type = "bytes") > payload_limit) {
        result$objects <- lapply(result$objects, function(item) {
          item$summary <- NULL
          item
        })
        result$catalogStatus <- "compact"
        payload <- encode(result)
        if (nchar(payload, type = "bytes") > payload_limit) {
          console_path <<- NULL
          result$consoleIndex <- list(members = list(), packages = list())
          payload <- encode(result)
        }
        if (nchar(payload, type = "bytes") > payload_limit && !workspace_applied()) {
          # Never send a partial list that could later be used to clear a
          # different set of objects. Discard stale names on the desktop.
          result$objects <- result$builtinObjects <- list()
          result$catalogStatus <- "omitted"
          payload <- encode(result)
        }
      }
      payload
    }, error = function(e) {
      if (!is.list(request) || !identical(request$op, "schema")) index_cache <<- NULL
      pending_preview <<- NULL
      if (workspace_applied()) workspace_receipt() else encode(list(id = id, ok = FALSE, error = conditionMessage(e)))
    })
    # Avoid losing an index update after a rejected oversized response.
    if (nchar(encoded, type = "bytes") > payload_limit) {
      console_path <<- NULL
      if (!is.list(request) || !identical(request$op, "schema")) index_cache <<- NULL
      encoded <- if (workspace_applied()) workspace_receipt() else encode(list(id = id, ok = FALSE, error = "Session result exceeds 16 MiB"))
    } else if (!is.null(pending_preview) && identical(reply$table$previewID, pending_preview$id)) {
      # Publish only a visible, encodable result. A legacy client has one
      # temporary tab. The desktop acknowledges a new tab on its next request.
      if (is.null(request[["livePreviewIDs"]])) {
        previews <<- list()
      } else {
        pending_preview$name <<- reply$table$name
      }
      previews[[pending_preview$id]] <<- pending_preview
    }
    pending_preview <<- NULL
    list(encoded = encoded, stop = is.list(request) && identical(request$op, "stop"))
  }

  # Ark owns the console, stdin, and signal delivery. Each kernel execution
  # invokes this closure once, within the same live R workspace. Exchange
  # complete UTF-8 files in the adapter's private directory, even after setwd().
  ark_dispatch <- function() {
    suspendInterrupts({
      path <- file.path(output_dir, "request.json")
      response <- file.path(output_dir, "response.json")
      if (unlink(response, expand = FALSE) != 0L) stop("Cannot clear the previous session response")
      link <- Sys.readlink(path)
      size <- file.size(path)
      if ((!is.na(link) && nzchar(link)) || is.na(size) || size < 1 || size > 16 * 1024^2 ||
          dir.exists(path)) stop("Invalid Ark session request file")
      bytes <- readBin(path, "raw", n = size + 1L)
      if (length(bytes) != size) stop("Incomplete Ark session request")
      line <- rawToChar(bytes)
      Encoding(line) <- "UTF-8"
      if (!validUTF8(line)) stop("Invalid Ark session request encoding")
      frame <- process_frame(line)

      tmp <- tempfile("response-", output_dir, fileext = ".json")
      out <- file(tmp, open = "wxb")
      on.exit(unlink(tmp, expand = FALSE), add = TRUE)
      tryCatch(writeBin(charToRaw(enc2utf8(frame$encoded)), out), finally = close(out))
      if (!file.rename(tmp, response)) stop("Cannot publish the Ark session response")
    })
    invisible(NULL)
  }

  # Ark returns from this frame after installing its callback. A normal
  # process exit still has to stop a job the stop request did not reach.
  reg.finalizer(environment(), function(e) {
    fn <- e[["job_shutdown"]]
    if (is.function(fn)) tryCatch(fn(), error = function(err) NULL)
  }, onexit = TRUE)

  if (ark) {
    # Ark normally delegates these callbacks to Positron's UI comm. Only
    # replace its built-in handlers, preserving user-defined functions.
    ark_callback <- function(fn, call, argument = "url") {
      if (!is.function(fn) || !identical(names(formals(fn)), argument)) return(FALSE)
      expr <- body(fn)
      is.call(expr) && length(expr) == 2L && identical(expr[[1L]], as.name("{")) &&
        identical(expr[[2L]], call)
    }
    askpass <- getOption("askpass")
    if (ark_callback(askpass, quote(.ps.ui.askForPassword(prompt)), "prompt") ||
        ark_callback(askpass, quote(.ps.Call("ps_ui_ask_for_password", prompt)), "prompt")) {
      options(askpass = function(prompt) {
        if (!nzchar(password_token)) stop("Password input is unavailable")
        # Keep the per-session marker at the beginning of one bounded line.
        label <- gsub("[\r\n]+", " ", substr(text_field(prompt), 1L, 1000L))
        if (identical(password_before, FALSE)) password_before <<- password_snapshot()
        answer <- base::readline(paste0("[openide:password:", password_token, "]", label))
        # The adapter adds one non-space byte at each end because readline()
        # strips whitespace. An empty answer is "~~", distinct from no reply.
        n <- nchar(answer, type = "bytes")
        if (n < 2L || n > 4094L || !startsWith(answer, "~") || !endsWith(answer, "~")) {
          stop("Password input is unavailable")
        }
        # Keep only a one-way session flag. Renaming or deleting a binding
        # cannot prove that no other reachable reference remains.
        if (n > 2L) workspace_password_used <<- TRUE
        invisible(substr(answer, 2L, nchar(answer) - 1L))
      })
    }
    # Shiny uses standard loopback origins. Leave other URLs to Ark.
    original_browser <- getOption("browser")
    if (ark_callback(original_browser, quote(.ps.Call("ps_browse_url", as.character(url))))) {
      options(browser = function(url) {
        if (is.character(url) && !is.object(url) && length(url) == 1L && !is.na(url)) {
          origin <- "^http://(127\\.0\\.0\\.1|localhost|\\[::1\\]):([1-9][0-9]{0,4})/?\\z"
          parts <- regmatches(url, regexec(origin, url, perl = TRUE))[[1L]]
          if (length(parts) && as.integer(parts[[3L]]) <= 65535L) {
            browser <- if (.Platform$OS.type == "windows") NULL else if (Sys.info()[["sysname"]] == "Darwin") {
              "/usr/bin/open"
            } else "xdg-open"
            return(utils::browseURL(url, browser = browser))
          }
        }
        original_browser(url)
      })
    }
    if (ark_callback(getOption("shiny.launch.browser"), quote(.ps.ui.showUrl(url)))) {
      # TRUE uses the current browser option, including later user overrides.
      options(shiny.launch.browser = TRUE)
    }
    options(openide.ark.dispatch = ark_dispatch)
  } else {
    # Protect the frame reader, sinks, bookkeeping and reply writer even if
    # evaluation finishes just as the host sends its signal. The host retires
    # the previous interrupt handle before writing another request. Run R's
    # event check with zero delay to consume a pending signal before arming it.
    suspendInterrupts(repeat {
      line <- readLines(input, n = 1L, warn = FALSE)
      if (!length(line)) break
      tryCatch(allowInterrupts(Sys.sleep(0)), interrupt = function(e) NULL)
      frame <- process_frame(line)
      # A subprocess or a user calling sink() can bypass output capture and
      # leave stdout mid-line. Always begin the response on a fresh line.
      cat("\n", reply_prefix, frame$encoded, "\n", sep = "")
      flush(stdout())
      if (frame$stop) break
    })
    job_shutdown()
    close(input)
  }
}, envir = new.env(parent = baseenv()))
