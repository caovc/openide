package workbench

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/cranindex"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/scienceprefs"
	"github.com/vivaui/viva/gfx"
)

func scienceInstallFixture(_ context.Context, source string) ([]cranindex.Package, error) {
	if source == "https://offline.example" {
		return nil, errors.New("unavailable")
	}
	if source == "https://other.example" {
		return []cranindex.Package{{Name: "extra", Version: "1.0"}, {Name: "ggplot2", Version: "9.9"}}, nil
	}
	return []cranindex.Package{{Name: "ggplot2", Version: "4.0.0"}, {Name: "dplyr", Version: "1.1.4"}, {Name: "ggrepel", Version: "0.9.6"}, {Name: "ggthemes", Version: "5.1.0"}, {Name: "ragg", Version: "1.4.0"}, {Name: "data.table", Version: "1.17.0"}, {Name: "tidyr", Version: "1.3.1"}, {Name: "ggforce", Version: "0.5.0"}}, nil
}

func TestSciencePackageInstallNames(t *testing.T) {
	repo := []string{"https://mirror.example"}
	got, ok := scienceInstallRequest("ggplot2, dplyr；tidyr  dplyr、data.table\n", repo)
	if !ok || got.Op != "install" || got.Name != "" || !slices.Equal(got.Names, []string{"ggplot2", "dplyr", "tidyr", "data.table"}) || !slices.Equal(got.Repositories, repo) {
		t.Fatalf("batch: %+v", got)
	}
	if got, ok = scienceInstallRequest("dplyr dplyr", nil); !ok || got.Name != "dplyr" || got.Names != nil {
		t.Fatal("single-name compatibility")
	}
	batch := ""
	for i := range 100 {
		batch += fmt.Sprintf("p%d ", i)
	}
	if got, ok = scienceInstallRequest(batch, nil); !ok || len(got.Names) != 100 {
		t.Fatal("valid batch rejected")
	}
	for _, text := range []string{"", ", ,", "pkg, invalid/pkg", "valid, 1bad", "install.packages('a')", "abc.", "a b-c", batch + "extra"} {
		if _, ok := scienceInstallRequest(text, nil); ok {
			t.Errorf("accepted %q", text)
		}
	}
}

func TestSciencePackageInstallIndex(t *testing.T) {
	sources := []string{scienceprefs.DefaultCRAN, "https://other.example", "https://offline.example"}
	index := fetchSciencePackageIndex(t.Context(), sources, scienceInstallFixture)
	if len(index.entries) != 9 || index.unavailable != 1 {
		t.Fatalf("sources: %+v", index)
	}
	v := &sciencePackageInstaller{index: index}
	v.input.SetText("ggrepel，gg")
	v.filter()
	var names []string
	for _, i := range v.matches {
		name := index.entries[i].Name
		names = append(names, name)
		if name == "ggplot2" && index.entries[i].Version != "4.0.0" {
			t.Fatal("duplicated source overrode first match")
		}
	}
	if !slices.Equal(names, []string{"ggforce", "ggplot2", "ggthemes", "ragg"}) {
		t.Fatal(names)
	}
	if !v.choose(1) || v.input.Text() != "ggrepel，ggplot2, " || v.choose(2) {
		t.Fatal("selection replaced previous names or accepted a stale match")
	}
	v.input.SetText("pkg20007")
	for i := range 25000 {
		name := fmt.Sprintf("pkg%05d", i)
		index.entries = append(index.entries, sciencePackageEntry{Package: cranindex.Package{Name: name}, folded: name})
	}
	v.filter()
	if len(v.matches) != 1 || !v.choose(0) || v.input.Text() != "pkg20007, " {
		t.Fatal("late repository entry unavailable")
	}
}

func prepareSciencePackageInstall(t *testing.T, h *harness) *sciencePackageInstaller {
	t.Helper()
	a, p := h.app, h.app.project
	s := &p.science
	s.packages = []datasession.Package{{Name: "dplyr", Version: "1.1.4"}}
	v := &s.panels.installer
	v.fetch = scienceInstallFixture
	a.openToolWindow(itemSciencePackages)
	h.redraw()
	h.settleChain()
	h.clickLabeled(h.shared("desktop.science.panels.install"))
	h.settleChain()
	if v.index == nil || len(v.matches) != 8 {
		t.Fatalf("missing index, trusted=%t, pending=%s, index=%v", p.trust.allowed(), s.panels.pending.Op, v.index)
	}
	h.clickLabeled(h.shared("desktop.science.panels.packageName"))
	h.typeText("tidyr, gg")
	h.settleChain()
	if len(v.matches) != 5 || v.input.Text() != "tidyr, gg" {
		t.Fatalf("typed %q, matches %d", v.input.Text(), len(v.matches))
	}
	return v
}

func TestSciencePackageInstallPress(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	v := prepareSciencePackageInstall(t, h)
	hold := func(label string, change func()) {
		t.Helper()
		at := center(h.popupHit(label))
		if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
			t.Fatal(err)
		}
		change()
		h.redraw()
		h.settleChain()
		if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
			t.Fatal(err)
		}
		h.settleChain()
		if s.panels.pending.Op != "install" || s.client != nil || s.busy {
			t.Fatal("an edited or redirected confirmation launched an installation")
		}
	}
	hold("ggplot2", func() {
		index := *v.index
		index.entries = slices.Clone(v.index.entries)
		index.entries[v.matches[1]].Name = "ggOther"
		v.index = &index
	})
	if v.input.Text() != "tidyr, gg" {
		t.Fatalf("held suggestion became %q", v.input.Text())
	}
	accept := h.format("desktop.science.install.installMany", map[string]string{"count": "2"})
	hold(accept, func() { v.input.SetText("tidyr, dplyr") })
	hold(accept, func() {
		v.input.SetText("tidyr, cli")
		h.redraw()
		v.input.SetText("tidyr, readr")
	})
	v.input.SetText("tidyr, dplyr")
	h.redraw()
	hold(accept, func() { h.app.settings.Science.CRANMirror = "https://other.example" })
	hold(accept, func() { s.rGeneration++ })
	if v.input.Text() != "tidyr, dplyr" {
		t.Fatal("batch draft lost")
	}
	h.key(gfx.KeyEscape)
	h.settleChain()
}

func TestSciencePackageCatalogPress(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	prepareSciencePackageUpdates(t, h)
	find := func() gfx.Hit { return h.pageHit(h.shared("desktop.science.panels.remove")) }
	before := find()
	at := center(before.Bounds)
	if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	s.packages = slices.Clone(s.packages)
	for i := range s.packages {
		s.packages[i].Name = "new" + s.packages[i].Name
	}
	h.redraw()
	if find().ID == before.ID {
		t.Fatal("row action has the same ID on a new package snapshot")
	}
	s.packages = slices.Clone(s.packages)
	for i := range s.packages {
		s.packages[i].Name += "Again"
	}
	h.redraw()
	if find().ID == before.ID {
		t.Fatal("two refreshes recycled the pressed row action")
	}
	if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	h.settleChain()
	if s.panels.pending.Op != "" || s.client != nil || s.busy {
		t.Fatal("a different package accepted the old action")
	}
	h.click(center(find().Bounds))
	if s.panels.pending.Op != "remove" || !strings.HasPrefix(s.panels.pending.Name, "new") {
		t.Fatal("fresh click did not target current row")
	}
	h.key(gfx.KeyEscape)
}

func TestSciencePackageInstallDialog(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	v := prepareSciencePackageInstall(t, h)
	h.key(gfx.KeyDown)
	h.key(gfx.KeyEnter)
	h.settleChain()
	if v.input.Text() != "tidyr, ggforce, " || s.panels.pending.Op != "install" || s.client != nil || s.busy {
		t.Fatalf("Enter must only complete, got %q op=%q", v.input.Text(), s.panels.pending.Op)
	}
	h.typeText("dpl")
	h.settleChain()
	h.click(center(h.popupHit("dplyr")))
	h.settleChain()
	if v.input.Text() != "tidyr, ggforce, dplyr, " || s.client != nil {
		t.Fatalf("pointer changed the batch: %q", v.input.Text())
	}
	prefs := h.app.settings.Science
	prefs.CRANMirror = "https://other.example"
	h.app.applySciencePreferences(prefs)
	h.settleChain()
	if v.index == nil || len(v.index.entries) != 2 || len(v.matches) != 2 {
		t.Fatal("source change retained previous candidates")
	}
	h.click(center(h.popupHit(h.shared("ui.cancel"))))
	h.settleChain()
	if s.panels.pending.Op != "" || s.client != nil || v.cancel != nil {
		t.Fatal("cancel started R or retained an active draft")
	}
}

func TestSciencePackageInstallSwitchMirrorClearsMatches(t *testing.T) {
	v := &sciencePackageInstaller{index: fetchSciencePackageIndex(t.Context(), []string{scienceprefs.DefaultCRAN}, scienceInstallFixture)}
	v.filter()
	if len(v.matches) == 0 {
		t.Fatal("empty input should list available packages")
	}
	v.index, v.filtered = nil, nil
	v.filter()
	if len(v.matches) > 0 || v.choose(0) {
		t.Fatal("reopening during a mirror change retained stale suggestions")
	}
}
