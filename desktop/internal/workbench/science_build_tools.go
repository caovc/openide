package workbench

import "github.com/caovc/openide/desktop/internal/i18n"

// Pick a tool once, before running any package code. Retrying a failed test
// or documentation pass through another entry point would run it twice.
// For a managed build the runner has already verified the project library.
// Consult only that library for the tools, even when the user's site library
// contains a newer copy. The ordinary R installation keeps its usual paths.
const scienceBuildTools = `local({
  lib <- Sys.getenv("OPENIDE_BUILD_LIBRARY")
  if (nzchar(lib)) {
    if (!dir.exists(lib)) stop(Sys.getenv("OPENIDE_BUILD_RENV_ERROR"), call. = FALSE)
    .libPaths(lib, include.site = FALSE)
  } else {
    lib <- .libPaths()
  }
  has <- function(name) {
    path <- find.package(name, lib.loc = lib, quiet = TRUE)
    if (!length(path) || !requireNamespace(name, quietly = TRUE)) return(FALSE)
    identical(normalizePath(path[[1L]]), normalizePath(getNamespaceInfo(name, "path")))
  }
`

// Keep file and line information in the plain Run log, even on systems
// where the default reporter is interactive or a project prefers silence.
const scienceBuildTests = `
  if (!has("testthat")) stop(Sys.getenv("OPENIDE_BUILD_TOOL_ERROR"), call. = FALSE)
  if (!dir.exists("tests/testthat")) stop(Sys.getenv("OPENIDE_BUILD_NO_TESTS"), call. = FALSE)
  result <- if (has("devtools")) {
    message("devtools::test()")
    devtools::test(pkg = ".", reporter = "summary", stop_on_failure = TRUE)
  } else {
    if (!"test_local" %in% getNamespaceExports("testthat"))
      stop(Sys.getenv("OPENIDE_BUILD_TOOL_ERROR"), call. = FALSE)
    message("testthat::test_local()")
    testthat::test_local(path = ".", reporter = "summary", stop_on_failure = TRUE)
  }
  if (!length(result)) stop(Sys.getenv("OPENIDE_BUILD_NO_TESTS"), call. = FALSE)
  invisible(NULL)
})`

const scienceBuildDocumentation = `
  if (!has("roxygen2")) stop(Sys.getenv("OPENIDE_BUILD_TOOL_ERROR"), call. = FALSE)
  if (has("devtools")) {
    message("devtools::document()")
    devtools::document(pkg = ".")
  } else {
    message("roxygen2::roxygenise()")
    roxygen2::roxygenise(package.dir = ".")
  }
  invisible(NULL)
})`

func (b scienceBuildRequest) developmentScript(env map[string]string) string {
	// Pass translated diagnostics as data. Never interpolate a project path,
	// package name or user-facing message into the R program.
	env["OPENIDE_BUILD_LIBRARY"] = env["R_LIBS"]
	if lib := env["R_LIBS"]; lib != "" {
		env["R_LIBS_SITE"], env["R_LIBS_USER"] = lib, lib
		env["OPENIDE_BUILD_RENV_ERROR"] = i18n.Shared(b.language, "desktop.science.build.renvUnavailable")
	}
	if b.task == rBuildTest {
		env["OPENIDE_BUILD_TOOL_ERROR"] = i18n.Shared(b.language, "desktop.science.build.needTestthat")
		env["OPENIDE_BUILD_NO_TESTS"] = i18n.Shared(b.language, "desktop.science.build.noTests")
		return scienceBuildTools + scienceBuildTests
	}
	env["OPENIDE_BUILD_TOOL_ERROR"] = i18n.Shared(b.language, "desktop.science.build.needRoxygen")
	return scienceBuildTools + scienceBuildDocumentation
}
