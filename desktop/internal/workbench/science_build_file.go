package workbench

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/i18n"
)

var errRBuildTestFile = errors.New("unsafe or missing R test file")

// Keep exact project-relative paths, including the case of the extension.
// No glob, regexp, partial match or directory scan may widen a single test.
type scienceBuildFile struct {
	current, test, peer string
}

func scienceBuildFilePair(path string) (scienceBuildFile, bool) {
	const tests = "tests/testthat/test-"
	name, fromTest := strings.CutPrefix(path, tests)
	if !fromTest {
		var source bool
		if name, source = strings.CutPrefix(path, "R/"); !source {
			return scienceBuildFile{}, false
		}
	}
	if len(name) < 3 || len(path) > 4096 || !utf8.ValidString(name) || name[0] == '.' ||
		!strings.EqualFold(filepath.Ext(name), ".R") || strings.ContainsAny(name, "/\\:") ||
		strings.IndexFunc(name, unicode.IsControl) >= 0 || !filepath.IsLocal(name) {
		return scienceBuildFile{}, false
	}
	if fromTest {
		return scienceBuildFile{current: path, test: path, peer: "R/" + name}, true
	}
	test := tests + name
	return scienceBuildFile{current: path, test: test, peer: test}, true
}

func (f scienceBuildFile) valid(root string) bool {
	if pair, ok := scienceBuildFilePair(f.current); !ok || pair != f {
		return false
	}
	if _, ok := scienceBuildProjectFile(root, f.current); !ok {
		return false
	}
	if f.current != f.test {
		_, ok := scienceBuildProjectFile(root, f.test)
		return ok
	}
	return true
}

// Only inspect the editor path and the cached DESCRIPTION on the UI thread.
// A script can be opened before the Build tool window has ever been shown.
func (a *App) scienceBuildFileFor(p *project, d *document) scienceBuildFile {
	if !a.localScienceBuild(p) || !scienceRSectionDocument(p, d) || d.scratch {
		return scienceBuildFile{}
	}
	if dir := filepath.Base(filepath.Dir(d.path)); dir != "R" && dir != "testthat" {
		return scienceBuildFile{}
	}
	relative, err := filepath.Rel(p.root, d.path)
	if err != nil {
		return scienceBuildFile{}
	}
	f, ok := scienceBuildFilePair(filepath.ToSlash(relative))
	if !ok {
		return scienceBuildFile{}
	}
	a.ensureScienceBuild(p)
	if pkg := p.build.rPackage.pkg; pkg.name == "" || pkg.built {
		return scienceBuildFile{}
	}
	return f
}

func (a *App) useScienceBuildFile(p *project, d *document, f scienceBuildFile, test bool) {
	if d == nil || f.current == "" || a.scienceBuildFileFor(p, d) != f {
		return
	}
	root, state := p.root, p.build.rPackage
	revision := d.view.Revision()
	current := func() bool {
		return a.localScienceBuild(p) && p.root == root && p.build.rPackage == state &&
			p.selectedDocument(p.docs.group) == d && a.scienceBuildFileFor(p, d) == f &&
			d.view.Revision() == revision && !d.view.IsComposing()
	}
	if !current() {
		return
	}
	if test {
		a.requestScienceBuildTarget(p, state.pkg, rBuildTest, f, current)
		return
	}
	// Opening a counterpart is a read-only editor action. Do not launch R
	// or create files, even in a project that has already been trusted.
	a.background(p, 10*time.Second, func(context.Context) func(*App) {
		_, ok := scienceBuildProjectFile(root, f.current)
		if ok {
			_, ok = scienceBuildProjectFile(root, f.peer)
		}
		return func(a *App) {
			if !current() {
				return
			}
			if !ok {
				a.operationRejected("science_build_peer", "invalid_file")
				a.notifyError(scienceBuildFileUnavailable(a.language(), f.peer))
				return
			}
			a.openFile(p, filepath.Join(root, filepath.FromSlash(f.peer)))
		}
	})
}

func scienceBuildFileUnavailable(lang i18n.Language, path string) string {
	return i18n.SharedFormat(lang, "desktop.science.buildFile.unavailable", map[string]string{"path": path})
}

func (b scienceBuildRequest) taskTitle(lang i18n.Language) string {
	if b.file.test != "" {
		return i18n.SharedFormat(lang, "desktop.science.buildFile.test", map[string]string{"file": b.file.test})
	}
	return scienceBuildActions(lang)[b.task].title
}

// Select one file by name. Loading the project from source gives testthat
// access to unexported functions and helpers, just like test_local().
const scienceBuildOneTest = `
  path <- Sys.getenv("OPENIDE_BUILD_TEST_FILE")
  expected <- file.path(root, path)
  if (!file_test("-f", path) || !identical(expected, normalizePath(path, winslash = "/")))
    stop(Sys.getenv("OPENIDE_BUILD_FILE_ERROR"), call. = FALSE)
  Sys.setenv(NOT_CRAN = "true")
  message("testthat::test_file()")
  result <- testthat::test_file(path = path, package = Sys.getenv("OPENIDE_BUILD_PACKAGE"),
                                load_package = "source", reporter = "summary", stop_on_failure = TRUE)
  if (!length(result)) stop(Sys.getenv("OPENIDE_BUILD_NO_TESTS"), call. = FALSE)
  invisible(NULL)
})`
