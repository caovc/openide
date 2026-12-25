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

// testthat loads source via pkgload from its test directory. A nested
// package (even one with the same name) can otherwise silently replace the
// package detected by Build. Check before any helper or package code runs.
const scienceBuildTestTools = `
  if (!has("testthat") || !has("pkgload") || utils::packageVersion("testthat") < "3.0.0")
    stop(Sys.getenv("OPENIDE_BUILD_TOOL_ERROR"), call. = FALSE)
  if (!dir.exists("tests/testthat")) stop(Sys.getenv("OPENIDE_BUILD_NO_TESTS"), call. = FALSE)
  root <- normalizePath(".", winslash = "/")
  tests <- normalizePath("tests/testthat", winslash = "/")
  if (!identical(tests, file.path(root, "tests", "testthat")) ||
      !identical(root, tryCatch(normalizePath(pkgload::pkg_path(tests), winslash = "/"), error = function(e) "")))
    stop(Sys.getenv("OPENIDE_BUILD_TEST_ROOT_ERROR"), call. = FALSE)
`

// Keep file and line information in the plain Run log, even on systems
// where the default reporter is interactive or a project prefers silence.
const scienceBuildTests = `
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
		env["OPENIDE_BUILD_TEST_ROOT_ERROR"] = i18n.Shared(b.language, "desktop.science.buildFile.testRoot")
		if b.file.test != "" {
			env["OPENIDE_BUILD_TEST_FILE"] = b.file.test
			env["OPENIDE_BUILD_PACKAGE"] = b.pkg.name
			env["OPENIDE_BUILD_FILE_ERROR"] = scienceBuildFileUnavailable(b.language, b.file.test)
			return scienceBuildTools + scienceBuildTestTools + scienceBuildOneTest
		}
		return scienceBuildTools + scienceBuildTestTools + scienceBuildTests
	}
	env["OPENIDE_BUILD_TOOL_ERROR"] = i18n.Shared(b.language, "desktop.science.build.needRoxygen")
	return scienceBuildTools + scienceBuildDocumentation
}
