package workbench

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
)

func prepareSciencePackageUpdates(t *testing.T, h *harness) *sciencePackageUpdates {
	t.Helper()
	a, p := h.app, h.app.project
	s := &p.science
	s.packages = []datasession.Package{{Name: "cli", Version: "3.6.3", Loaded: true}, {Name: "dplyr", Version: "1.1.3"}, {Name: "ggplot2", Version: "3.4.4"}, {Name: "readr", Version: "2.1.4"}}
	u := &s.panels.updates
	u.trust = p.trust.revision
	u.sources, _ = a.settings.Science.Repositories()
	u.mirror, u.other = a.settings.Science.CRANMirror, a.settings.Science.RRepositories
	u.checked = time.Date(2026, 1, 8, 10, 30, 0, 0, time.UTC)
	for i, pkg := range s.packages {
		u.index = append(u.index, datasession.PackageUpdate{Name: pkg.Name, Version: pkg.Version, Available: []string{"3.6.5", "1.1.4", "4.0.1", "2.1.6"}[i]})
	}
	u.reconcile(s.packages)
	a.openToolWindow(itemSciencePackages)
	h.redraw()
	h.settleChain()
	return u
}

func TestSciencePackageNamespaceSnapshot(t *testing.T) {
	u := sciencePackageUpdates{scope: packageNamespaceOnly, index: []datasession.PackageUpdate{{Name: "splines", Version: "1", Available: "2"}}}
	before := []datasession.Package{{Name: "splines", Version: "1"}}
	installed := before
	dependency := &datasession.Response{Environments: []string{"package:base"}, Namespaces: []string{"base", "splines"}}
	u.receivePackages(&installed, dependency)
	if !u.matches(installed[0]) || installed[0].Loaded || before[0].NamespaceOnly || !u.byName["splines"].NamespaceOnly {
		t.Fatal("namespace import was lost, attached, or mutated the previous snapshot")
	}
	first := &installed[0]
	u.receivePackages(&installed, dependency)
	if first != &installed[0] {
		t.Fatal("an unchanged namespace snapshot replaced the catalog")
	}
	u.receivePackages(&installed, &datasession.Response{Environments: []string{"package:splines"}, Namespaces: dependency.Namespaces})
	if u.matches(installed[0]) || !installed[0].Loaded || installed[0].NamespaceOnly {
		t.Fatal("attachment should remove the dependency-only indicator")
	}
	u.receivePackages(&installed, dependency)
	if !u.matches(installed[0]) {
		t.Fatal("detached namespace did not reappear")
	}
	u.receivePackages(&installed, &datasession.Response{Environments: dependency.Environments, Namespaces: []string{"base"}})
	if u.matches(installed[0]) || u.byName["splines"].NamespaceOnly || u.byName["splines"].Loaded {
		t.Fatal("namespace removal retained outdated status")
	}
}

func TestSciencePackageNamespaceRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("requires a local R session")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	wait := func() {
		t.Helper()
		h.awaitWithin(35*time.Second, "R package namespace response", func() bool { return !s.busy })
		h.settleChain()
	}
	run := func(code string) {
		t.Helper()
		a.sendScience(p, datasession.Request{Op: "execute", Code: code, Silent: true})
		wait()
	}
	run("invisible(splines::ns)")
	a.sendScience(p, datasession.Request{Op: "packages"})
	wait()
	a.selectScienceTool(p, itemSciencePackages)
	v := &s.panels.packages
	v.query = "splines"
	u := &s.panels.updates
	u.scope = packageNamespaceOnly
	h.redraw()
	h.settleChain()
	check := func(namespace, attached bool) {
		t.Helper()
		i := slices.IndexFunc(s.packages, func(pkg datasession.Package) bool { return pkg.Name == "splines" })
		if i < 0 || s.packages[i].NamespaceOnly != namespace || s.packages[i].Loaded != attached || slices.Contains(v.indices, i) != namespace {
			t.Fatalf("wrong namespace state %t/%t, index=%d matches=%v", namespace, attached, i, v.indices)
		}
	}
	check(true, false)
	h.clickLabeled(h.shared("desktop.science.packages.attachNamespace"))
	wait()
	check(false, true)
	run("detach('package:splines')")
	check(true, false)
	run("unloadNamespace('splines')")
	check(false, false)
}

func TestSciencePackageAttachmentSnapshot(t *testing.T) {
	before := []datasession.Package{{Name: "stats", Version: "4.5", Loaded: true}, {Name: "splines", Version: "4.5"}}
	u := sciencePackageUpdates{scope: packageAttached, index: []datasession.PackageUpdate{{Name: "splines", Version: "4.5", Available: "4.6"}}}
	var installed []datasession.Package
	changed := &datasession.Response{Environments: []string{"package:splines", "stats", "package:base"}}
	u.receivePackages(&installed, changed)
	if installed != nil {
		t.Fatal("an environment list replaced an unopened Packages pane")
	}
	u.receivePackages(&installed, &datasession.Response{Packages: before})
	u.receivePackages(&installed, &datasession.Response{})
	u.receivePackages(&installed, &datasession.Response{Environments: []string{"package:stats", "package:base"}})
	if &installed[0] != &before[0] || u.byName["splines"].Loaded {
		t.Fatal("an unrelated command reset the package filter or its snapshot")
	}
	u.receivePackages(&installed, changed)
	if installed[0].Loaded || !installed[1].Loaded || !u.byName["splines"].Loaded || !before[0].Loaded || before[1].Loaded {
		t.Fatal("attach and detach did not update the list and its upgrade plan independently of the old snapshot")
	}
	attached := installed
	u.receivePackages(&installed, &datasession.Response{Environments: []string{}})
	if installed[1].Loaded || !attached[1].Loaded || u.byName["splines"].Loaded {
		t.Fatal("an empty environment list left a stale attachment")
	}
}

func TestSciencePackageUpdatesFilterAndSelect(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	u := prepareSciencePackageUpdates(t, h)
	key := func(name string) string { return h.shared("desktop.science.updates." + name) }
	h.clickLabeled(key("filter"))
	h.click(center(h.popupHit(key("attached"))))
	if !slices.Equal(s.panels.packages.indices, []int{0}) || s.client != nil {
		t.Fatal("attached filter started an index lookup or included detached packages")
	}
	h.clickLabeled(key("filter"))
	h.click(center(h.popupHit(key("outdated"))))
	if len(s.panels.packages.indices) != 4 {
		t.Fatal("upgradable filter retained the old result")
	}
	h.clickLabeled(key("review"))
	d := u.dialog
	if d == nil || len(d.shown) != 4 || s.client != nil {
		t.Fatal("opening the cached list started R")
	}
	h.clickLabeled(key("search"))
	h.typeText("P")
	h.clickLabeled(key("selectVisible"))
	if !slices.Equal(d.selection(u.index), []string{"dplyr", "ggplot2"}) {
		t.Fatalf("selection ignored the active filter: %+v", d.checked)
	}
	include := i18n.SharedFormat(h.app.language(), "desktop.science.updates.select", map[string]string{"name": "dplyr"})
	h.clickLabeled(include)
	if !slices.Equal(d.selection(u.index), []string{"ggplot2"}) {
		t.Fatalf("checkbox did not remove the selected package: %+v", d.checked)
	}
	h.click(center(h.popupHit(h.shared("ui.cancel"))))
	if u.dialog != nil || s.panels.pending.Op != "" || s.client != nil {
		t.Fatal("cancel changed the R library or left a stale dialog")
	}
}

func TestSciencePackageUpdatesRejectChangedApproval(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	u := prepareSciencePackageUpdates(t, h)
	h.clickLabeled(h.shared("desktop.science.updates.review"))
	d := u.dialog
	if d == nil {
		t.Fatal("missing update dialog")
	}
	d.step, d.approval, d.names = upgradeReview, 31, []string{"dplyr"}
	d.plan = []datasession.PackageUpgrade{{Name: "dplyr", Version: "1.1.3", Available: "1.1.4", Status: "planned", Library: "/tmp/library", Repository: "https://example.org/src/contrib"}}
	if !d.validRows(d.plan, true) {
		t.Fatal("valid plan rejected")
	}
	for _, status := range []string{"unsupported-source", "unsupported-renv", "restart", "read-only"} {
		d.plan[0].Status = status
		if !d.validRows(d.plan, true) || d.readyCount() != 0 {
			t.Fatalf("unsafe %q entry accepted for installation", status)
		}
		h.app.applySciencePackageUpdates(h.app.project, d, 31)
		if s.client != nil || d.operation != "" {
			t.Fatalf("unsafe %q entry started R", status)
		}
	}
	d.plan[0].Status = "planned"
	bad := slices.Clone(d.plan)
	bad[0].Available = "3.0"
	bad[0].Status = "upgraded"
	if d.validRows(bad, false) {
		t.Fatal("accepted an unreviewed target")
	}
	h.app.applySciencePackageUpdates(h.app.project, d, 30)
	h.app.settings.Science.CRANMirror = "https://changed.invalid"
	h.app.applySciencePackageUpdates(h.app.project, d, 31)
	if s.client != nil || d.approval != 0 || d.problem == "" {
		t.Fatal("changed repositories retained upgrade approval")
	}
	if got := sciencePackageOrigin("https://user:secret@mirror.invalid/src?token=secret#private"); got != "https://mirror.invalid/src" {
		t.Fatalf("repository credentials leaked: %q", got)
	}
	for i := range 125 {
		d.check(fmt.Sprintf("demo%d", i), true)
	}
	if len(d.checked) != installBatchLimit {
		t.Fatal("batch limit was not enforced")
	}
}

func TestSciencePackageUpdatesSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("set OPENIDE_TEST_R=1 for an isolated, local R package repository")
	}
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	a.settings.Science.CRANMirror, a.settings.Science.RRepositories = "", ""
	t.Cleanup(func() { a.closeScience(p) })
	wait := func() {
		t.Helper()
		h.awaitWithin(50*time.Second, "R package request", func() bool { return !s.busy })
		h.settleChain()
	}
	run := func(code string) {
		t.Helper()
		a.sendScience(p, datasession.Request{Op: "execute", Code: code, Silent: true})
		wait()
	}
	run(`local({
  lib <- file.path(getwd(), "test-library")
  dir.create(lib)
  Sys.setenv(R_LIBS_USER=lib)
  .libPaths(c(lib,.libPaths()))
  dir.create("repo/src/contrib", recursive=TRUE)
  options(pkgType="source", repos=c(CRAN=paste0("file://",normalizePath("repo",winslash="/"))))
  for (name in c("DemoAlpha","MirrorFail")) {
    meta <- file.path(lib,name,"Meta")
    dir.create(meta,recursive=TRUE)
    desc <- c(Package=name, Version="1.0", Title="Test", Description="An offline package.", License="MIT", Built=paste("R",getRversion()))
    saveRDS(list(DESCRIPTION=desc,Built=list(R=getRversion())),file.path(meta,"package.rds"))
  }
  writeLines(c("Package: DemoAlpha","Version: 2.0","","Package: MirrorFail","Version: 2.0",""),"repo/src/contrib/PACKAGES")
})
make_source <- function(pkg){
  old <- setwd("repo/src/contrib")
  on.exit(setwd(old))
  dir.create(file.path(pkg,"R"),recursive=TRUE)
  writeLines(c(paste("Package:",pkg),"Version: 2.0","Title: Offline Test","Description: An offline test.","License: MIT","Author: Test","Maintainer: Test <test@example.org>"),file.path(pkg,"DESCRIPTION"))
  writeLines("export(answer)",file.path(pkg,"NAMESPACE"))
  writeLines("answer <- function() 42",file.path(pkg,"R","answer.R"))
  utils::tar(paste0(pkg,"_2.0.tar.gz"),pkg,compression="gzip")
}
make_source("DemoAlpha")`)
	a.openToolWindow(itemSciencePackages)
	h.redraw()
	wait()
	u := &s.panels.updates
	button := func(key string) {
		t.Helper()
		h.click(center(h.popupHit(h.shared("desktop.science.updates." + key))))
		wait()
	}
	button("check")
	d := u.dialog
	if d == nil || len(u.index) != 2 || u.stale || u.checked.IsZero() {
		t.Fatalf("check did not read local index: %+v %s", u.index, s.console)
	}
	button("selectVisible")
	button("plan")
	if d.step != upgradeReview || d.readyCount() != 2 || d.approval == 0 || !strings.HasSuffix(d.plan[0].Library, "/test-library") || !strings.HasPrefix(d.plan[0].Repository, "file:") {
		t.Fatalf("invalid upgrade plan: %+v %s", d.plan, d.problem)
	}
	h.click(center(h.popupHit(i18n.SharedFormat(a.language(), "desktop.science.updates.apply", map[string]string{"count": "2"}))))
	wait()
	if d.step != upgradeResults || len(u.results) != 2 || u.results[0].Status != "upgraded" || u.results[1].Status != "failed" || len(u.index) != 1 {
		t.Fatalf("partial results lost: %+v %s %s", u.results, d.problem, s.console)
	}
	h.click(center(h.popupHit(h.shared("ui.done"))))
	run(`make_source("MirrorFail")`)
	button("review")
	button("results")
	button("retry")
	if d = u.dialog; d == nil || !d.retry || len(d.plan) != 1 || d.plan[0].Name != "MirrorFail" {
		t.Fatal("retry included a successful package")
	}
	button("applyOne")
	if d.step != upgradeResults || len(u.results) != 2 || u.results[0].Status != "upgraded" || u.results[1].Status != "upgraded" || len(u.index) != 0 {
		t.Fatalf("retry lost a prior success: %+v %s", u.results, d.problem)
	}
	h.click(center(h.popupHit(h.shared("ui.done"))))
	stamp := u.checked
	run(`file.rename("repo/src/contrib/PACKAGES","repo/src/contrib/old-index")`)
	button("check")
	if !u.stale || !u.offline || !stamp.Equal(u.checked) || u.index == nil {
		t.Fatal("offline check claimed current results")
	}
}

func TestSciencePackageUpdatesOfflineAndSessionIsolation(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	u := prepareSciencePackageUpdates(t, h)
	h.clickLabeled(h.shared("desktop.science.updates.review"))
	d := u.dialog
	if d == nil {
		t.Fatal("missing cached index dialog")
	}
	d.token, d.operation = 81, "check"
	req := datasession.Request{Op: "packages", CheckUpdates: true, PackageToken: 80, Repositories: u.sources}
	offline := datasession.Response{OK: true, PackageIndexError: "Cannot read the package index", Packages: s.packages}
	a.receiveSciencePackageUpdates(p, req, offline)
	if d.operation != "check" || u.offline {
		t.Fatal("an older lookup replaced the active check")
	}
	req.PackageToken = 81
	stamp := u.checked
	a.receiveSciencePackageUpdates(p, req, offline)
	if d.operation != "" || !u.stale || !u.offline || !stamp.Equal(u.checked) || len(u.index) != 4 {
		t.Fatal("an unavailable source erased the previous index")
	}
	s.packages = slices.Clone(s.packages)
	s.packages[1].Version = "1.1.4"
	d.check("dplyr", true)
	u.scope = packageUpgradable
	u.reconcile(s.packages)
	if len(d.shown) != 3 || len(d.checked) != 0 || u.matches(datasession.Package{Name: "dplyr", Version: "1.1.4"}) {
		t.Fatal("a newly installed version inherited the previous selection")
	}
	d.token, d.operation = 82, "plan"
	s.rGeneration++
	a.receiveSciencePackageUpdates(p, datasession.Request{Op: "upgrade", Plan: true, PackageToken: 82}, datasession.Response{OK: true, UpgradePlan: 17})
	if d.approval != 0 || d.operation != "plan" {
		t.Fatal("a replacement session inherited an approval")
	}
}
