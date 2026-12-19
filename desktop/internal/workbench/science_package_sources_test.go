package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/scienceprefs"
	"github.com/vivaui/viva/gfx"
)

const packageSourceFixture = `{"R":{"Repositories":[
  {"URL":"https://lab.example.org/stable"},
  {"URL":"https://another.example.org"},
  {"URL":"https://user:private-password@demo.example.org"},
  {"URL":"https://cran.example.org/?token=private-token"}
]}}`

func openPackageSourceFixture(t *testing.T, h *harness) *sciencePackageSourceDialog {
	t.Helper()
	a, p := h.app, h.app.project
	a.settings.Science.CRANMirror = "https://cloud.r-project.org"
	a.settings.Science.RRepositories = "https://lab.example.org/stable"
	// Opening an empty package tool normally asks R for installed packages.
	// Seed that list to isolate the source inspector's own behavior.
	p.science.packages = []datasession.Package{{Name: "renv", Version: "1.1.2"}}
	a.openToolWindow(itemSciencePackages)
	h.redraw()
	h.settleChain()
	// A project with a selected profile also shows a tree row named renv.
	label := h.shared("desktop.science.panels.renv")
	for _, hit := range h.driver.Snapshot().Hits {
		if hit.Label == label && hit.Role == gfx.RoleButton && !hit.IsLabel {
			h.click(center(hit.Bounds))
			break
		}
	}
	h.click(center(h.popupHit(h.shared("desktop.science.sources.title"))))
	h.settleChain()
	d := p.science.panels.installer.sources
	if !a.currentPackageSources(p, d) || d.cancel != nil || p.science.client != nil {
		t.Fatal("the read-only source inspector should open without starting R")
	}
	return d
}

func TestSciencePackageSourcesMenuAndReload(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	p := h.app.project
	lock := filepath.Join(p.root, "renv.lock")
	marker := filepath.Join(p.root, "executed")
	if err := os.WriteFile(filepath.Join(p.root, ".Rprofile"), []byte("file.create('executed')"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lock, []byte(packageSourceFixture), 0600); err != nil {
		t.Fatal(err)
	}
	d := openPackageSourceFixture(t, h)
	if d.problem != nil || len(d.snapshot.Sources) != 4 || d.snapshot.Sources[0].Configured != 2 ||
		d.snapshot.Sources[1].Configured != 0 || d.snapshot.Sources[2].Host != "" || d.snapshot.Sources[3].Host != "" {
		t.Fatalf("did not distinguish configured, other and private repositories: %+v", d.snapshot)
	}
	for _, text := range h.driver.Snapshot().Texts {
		if strings.Contains(text.Value, "private-") || strings.Contains(text.Value, "/stable") {
			t.Fatal("repository paths or credentials leaked into the dialog")
		}
	}
	if data, err := os.ReadFile(lock); err != nil || string(data) != packageSourceFixture {
		t.Fatal("source inspection rewrote renv.lock")
	}
	if err := os.WriteFile(lock, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	h.click(center(h.popupHit(h.shared("ui.refresh"))))
	h.settleChain()
	if d.problem != scienceprefs.ErrProjectSources || len(d.snapshot.Sources) != 0 || s.client != nil {
		t.Fatal("refresh retained addresses from the old lockfile or ran R")
	}
	h.click(center(h.popupHit(h.shared("ui.done"))))
	h.settleChain()
	if s.panels.pending.Op != "" || s.panels.installer.sources != nil || s.client != nil {
		t.Fatal("closing the dialog retained work")
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("source inspection ran project code")
	}
}

func TestSciencePackageSourcesTrustAndLateRead(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	d := openPackageSourceFixture(t, h)
	if d.problem != nil || !d.snapshot.Missing {
		t.Fatal("a missing lock should not be treated as a malformed lock")
	}
	a.readPackageSources(p, d)
	p.trust.codeAllowed.Store(false)
	p.trust.revision++
	h.redraw()
	h.settleChain()
	if a.currentPackageSources(p, d) || s.panels.installer.sources != nil || s.panels.pending.Op != "" || s.client != nil {
		t.Fatal("a stale lockfile inspection survived a change of trust")
	}
}

func TestSciencePackageSourcesRenvSnapshot(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("set OPENIDE_TEST_R=1 to exercise renv")
	}
	h, _ := scienceConsoleHarness(t)
	d := openPackageSourceFixture(t, h)
	if d.problem != nil || !d.snapshot.Missing {
		t.Fatal("expected an empty project before the first snapshot")
	}
	scienceImportFixture(t, h.app.project.root, `
Sys.unsetenv(grep("^RENV_PATHS_|^RENV_CONFIG_REPOS_OVERRIDE$", names(Sys.getenv()), value=TRUE))
Sys.setenv(RENV_PROFILE="study", RENV_PATHS_ROOT=tempfile(), RENV_CONFIG_SANDBOX_ENABLED="FALSE")
if (!requireNamespace("renv", quietly=TRUE)) quit(status=42L)
project <- getwd()
lib <- tempfile()
dir.create(lib)
lock <- file.path(project, "renv", "profiles", "study", "renv.lock")
stopifnot(identical(renv::paths$lockfile(project=project), lock))
dir.create(dirname(lock), recursive=TRUE)
writeLines("study", "renv/profile")
options(repos=c(CRAN="https://cloud.r-project.org", Lab="https://lab.example.org/stable"))
renv::snapshot(project=project, lockfile=lock, library=lib, packages=character(), prompt=FALSE, force=TRUE)
`)
	// Refresh after an external renv process creates the project's first
	// snapshot. Neither opening nor re-reading the panel starts the console.
	h.settleChain()
	h.click(center(h.popupHit(h.shared("ui.refresh"))))
	h.settleChain()
	if d.problem != nil || d.snapshot.Lockfile != "renv/profiles/study/renv.lock" || len(d.snapshot.Sources) != 2 ||
		d.snapshot.Sources[0].Configured != 1 || d.snapshot.Sources[1].Configured != 2 || h.app.project.science.client != nil {
		t.Fatalf("failed to read the active renv profile snapshot: %+v %v", d.snapshot, d.problem)
	}
}
