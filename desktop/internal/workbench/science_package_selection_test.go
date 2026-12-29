package workbench

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
)

func TestScienceInstallSelected(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	v := prepareSciencePackageInstall(t, h)
	draft := "dplyr,  ggplot2、dplyr  localOnly；Dplyr"
	v.input.SetText(draft)
	h.redraw()
	click := func(label string) { t.Helper(); h.click(center(h.popupHit(label))); h.settleChain() }
	count := func(n int) string {
		return h.format("desktop.science.install.selected", map[string]string{"count": strconv.Itoa(n)})
	}
	omit := func(name string) string {
		return h.format("desktop.science.install.omit", map[string]string{"name": name})
	}
	click(count(4))
	q := &v.selection
	if !q.shown || len(q.rows) != 4 || q.present != 1 || q.rows[0].installed != "1.1.4" || q.rows[1].version != "4.0.0" || q.rows[1].source == "" || q.rows[2].version != "" || q.rows[3].present || q.rows[3].source != "" || v.input.Text() != draft {
		t.Fatalf("unexpected source selection %+v", q.rows)
	}
	h.clickLabeled(h.shared("desktop.science.panels.packageName"))
	h.key(gfx.KeyEnter)
	if v.input.Text() != draft {
		t.Fatal("Enter accepted a hidden suggestion")
	}
	click(omit("ggplot2"))
	if !q.shown || !slices.Equal([]string{"dplyr", "localOnly", "Dplyr"}, selectedInstallDraft(t, v)) {
		t.Fatalf("remove: %s", v.input.Text())
	}
	click(h.format("desktop.science.install.excludeInstalled", map[string]string{"count": "1"}))
	if !q.shown || !slices.Equal([]string{"localOnly", "Dplyr"}, selectedInstallDraft(t, v)) || len(s.packages) != 1 || s.packages[0].Name != "dplyr" {
		t.Fatalf("exclude: %s %#v", v.input.Text(), s.packages)
	}
	click(h.shared("desktop.science.install.back"))
	if q.shown || len(v.matches) != 8 {
		t.Fatal("suggestions not restored")
	}
	click(count(2))
	click(omit("localOnly"))
	click(omit("Dplyr"))
	if q.shown || v.input.Text() != "" || s.panels.pending.Op != "install" || s.client != nil || s.busy {
		t.Fatal("selection action reached the session or closed the installer")
	}
	click(h.shared("ui.cancel"))
}

func selectedInstallDraft(t *testing.T, v *sciencePackageInstaller) []string {
	t.Helper()
	names, bad, over := scienceInstallNames(v.input.Text())
	if bad != "" || over {
		t.Fatal("corrupt draft")
	}
	return names
}

func TestScienceInstallSelectionPress(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	v := prepareSciencePackageInstall(t, h)
	v.input.SetText("tidyr, dplyr")
	h.redraw()
	h.click(center(h.popupHit(h.format("desktop.science.install.selected", map[string]string{"count": "2"}))))
	h.settleChain()
	label := h.format("desktop.science.install.omit", map[string]string{"name": "tidyr"})
	at := center(h.popupHit(label))
	if err := h.driver.Press(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	for _, newName := range []string{"csv", "readr"} {
		v.input.SetText(newName + ", dplyr")
		h.redraw()
	}
	if err := h.driver.Release(at.X, at.Y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	h.settleChain()
	if v.input.Text() != "readr, dplyr" {
		t.Fatal("an old press modified a new selection")
	}
	s.packages = []datasession.Package{{Name: "readr", Version: "2.1.1"}}
	v.index = nil
	h.redraw()
	if q := &v.selection; len(q.rows) != 2 || q.present != 1 || !q.rows[0].present || q.rows[0].source != "" || q.rows[1].present {
		t.Fatal("stale catalog or installed state")
	}
	v.input.SetText("bad_name")
	h.redraw()
	if v.selection.shown || s.busy || s.client != nil {
		t.Fatal("selection escaped validation")
	}
	h.key(gfx.KeyEscape)
}

func TestScienceInstallSelectionBounds(t *testing.T) {
	var v sciencePackageInstaller
	v.selection.shown = true
	names := make([]string, installBatchLimit)
	for i := range names {
		names[i] = "myPkg" + strconv.Itoa(i)
	}
	v.input.SetText(strings.Join(names, ", "))
	v.selectedRows(names)
	if len(v.selection.rows) != installBatchLimit {
		t.Fatal("last installed name was dropped")
	}
	v.input.SetText("AnotherPackage")
	v.omit(names[0])
	if v.input.Text() != "AnotherPackage" {
		t.Fatal("stale selection replaced draft")
	}
	names[0] = "A"
	for i := 1; i < len(names); i++ {
		names[i] = "P" + strings.Repeat("x", 325) + strconv.Itoa(100+i)
	}
	v.input.SetText(strings.Join(names, ","))
	v.selectedRows(names)
	v.omit("A")
	if got := selectedInstallDraft(t, &v); !slices.Equal(got, names[1:]) {
		t.Fatal("omitting a name made the pasted batch invalid")
	}
}

func TestScienceInstallComposition(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	v := prepareSciencePackageInstall(t, h)
	if err := h.driver.Compose("shi"); err != nil {
		t.Fatal(err)
	}
	h.frames()
	label := h.format("desktop.science.install.installMany", map[string]string{"count": "2"})
	var disabled bool
	for _, hit := range h.driver.Snapshot().Hits {
		if hit.Label == label && !hit.IsLabel {
			disabled = hit.Disabled
		}
	}
	if !v.input.GetEditor().CompositionActive() || v.confirm.enabled || !disabled {
		t.Fatal("a provisional package name enabled installation")
	}
	h.click(center(h.popupHit(label)))
	h.settleChain()
	if s.panels.pending.Op != "install" || s.busy || s.client != nil {
		t.Fatal("an unfinished package name reached R")
	}
	v.input.GetEditor().CancelComposition()
	h.redraw()
	if !v.confirm.enabled {
		t.Fatal("installer did not recover after composition")
	}
	h.click(center(h.popupHit(h.shared("ui.cancel"))))
}
