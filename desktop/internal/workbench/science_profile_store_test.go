package workbench

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/store"
	"github.com/caovc/openide/integrations"
)

func scienceProfileStoreApp(t *testing.T) *App {
	t.Helper()
	return &App{
		project: &project{root: t.TempDir()}, store: store.At(t.TempDir()),
		chrome: newChromeState(), layout: newLayoutState(),
	}
}

func TestScienceProfileStoreRoundTrip(t *testing.T) {
	a := scienceProfileStoreApp(t)
	p := a.project
	ordinary := filepath.Join(a.store.Dir(), layoutFile)
	const original = `{"open":["project"]}`
	if err := os.WriteFile(ordinary, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	missing := core.Placement{ID: pluginItemPrefix + "fixture", Zone: core.ZoneRightTop}
	a.chrome.saved = core.ChromeLayout{
		Placements: []core.Placement{missing}, Open: []string{missing.ID}, Hidden: []string{missing.ID},
	}
	placements := []core.Placement{
		{ID: itemScienceLog, Zone: core.ZoneLeftBottom},
		{ID: itemScience, Zone: core.ZoneBottomLeft},
		{ID: itemReferences, Zone: core.ZoneBottomLeft},
		{ID: itemScienceHelp, Zone: core.ZoneRightBottom},
		{ID: itemSciencePlots, Zone: core.ZoneRightBottom},
	}
	a.chrome.apply(core.ChromeLayout{
		Placements: placements, Open: []string{itemScience, itemScienceHelp},
		Hidden: []string{itemScienceLog}, Shown: []string{itemReferences},
	})
	a.chrome.scienceDefaults = []string{itemScience}
	a.layout.left, a.layout.right, a.layout.bottom = 272, 398, 247
	a.layout.leftLower, a.layout.rightLower, a.layout.bottomShare = 177, 196, 0.375
	wantSizes := scienceSizesFor(&a.layout)
	if !a.saveScienceProfileRecord(p, &integrations.R) || a.preferredScienceProfile(p) != nil {
		t.Fatal("saving R should store its layout without selecting it")
	}
	if !slices.Equal(a.chrome.saved.Open, []string{missing.ID}) || !a.chrome.isScienceDefault(itemScience) {
		t.Fatal("saving a profile changed ordinary chrome state")
	}
	a.chrome, a.layout = newChromeState(), newLayoutState()
	a.chrome.layout.Open = nil
	if !a.saveScienceProfileRecord(p, &integrations.SAS) {
		t.Fatal("saving SAS layout")
	}
	// Another window and project share both profiles, including a deliberate
	// choice to close every pane and the automatic bottom height.
	b := &App{store: store.At(a.store.Dir()), project: &project{root: t.TempDir()}}
	sas, ok := b.loadScienceProfileRecord(b.project, &integrations.SAS)
	if !ok || len(sas.Layout.Open) != 0 || sas.Sizes != scienceSizesFor(&a.layout) {
		t.Fatalf("SAS state %v, ok=%v", sas, ok)
	}
	r, ok := b.loadScienceProfileRecord(b.project, &integrations.R)
	if !ok || !slices.Equal(r.Layout.Placements, append(placements, missing)) ||
		!slices.Equal(r.Layout.Open, []string{itemScience, itemScienceHelp, missing.ID}) ||
		!slices.Equal(r.Layout.Hidden, []string{itemScienceLog, missing.ID}) ||
		!slices.Equal(r.Layout.Shown, []string{itemReferences}) {
		t.Fatalf("R state %v, ok=%v", r, ok)
	}
	b.layout.gitTab, b.layout.insetW = 3, 22
	r.applySizes(&b.layout)
	if scienceSizesFor(&b.layout) != wantSizes || b.layout.gitTab != 3 || b.layout.insetW != 22 {
		t.Fatal("applying R profile must restore only the six chosen sizes")
	}
	if data, err := os.ReadFile(ordinary); err != nil || string(data) != original {
		t.Fatalf("ordinary layout changed %q, err=%v", data, err)
	}
}

func TestScienceProfileStoreProjectPreference(t *testing.T) {
	a := scienceProfileStoreApp(t)
	p := a.project
	base := p.root
	p.root = filepath.Join(base, "private-project-a")
	if _, ok := a.loadScienceProfileRecord(p, &integrations.R); ok || a.preferredScienceProfile(p) != nil {
		t.Fatal("unexpected initial profile")
	}
	if entries, err := os.ReadDir(a.store.Dir()); err != nil || len(entries) != 0 {
		t.Fatalf("read-only detection touched the store %v, err=%v", entries, err)
	}
	if !a.rememberScienceProfile(p, &integrations.SAS) || !a.rememberScienceProfile(p, &integrations.R) {
		t.Fatal("could not change profile")
	}
	q := &project{root: filepath.Join(base, "private-project-b")}
	a.project = q
	if a.preferredScienceProfile(q) != nil || !a.rememberScienceProfile(q, &integrations.SAS) {
		t.Fatal("second project inherited a choice or could not store one")
	}
	a.store = store.At(a.store.Dir())
	if a.preferredScienceProfile(q) != &integrations.SAS {
		t.Fatal("lost second project's choice")
	}
	a.project = &project{root: p.root + string(filepath.Separator) + "."}
	if a.preferredScienceProfile(a.project) != &integrations.R {
		t.Fatal("lost first project's last choice")
	}
	entries, err := os.ReadDir(a.store.Dir())
	if err != nil || len(entries) != 2 {
		t.Fatalf("want two private preferences, got %v, err=%v", entries, err)
	}
	for _, entry := range entries {
		data, err := os.ReadFile(filepath.Join(a.store.Dir(), entry.Name()))
		if err != nil || strings.Contains(entry.Name()+string(data), "private-project") {
			t.Fatalf("invalid or non-private preference %q, err=%v", entry.Name(), err)
		}
	}
}

func TestScienceProfileStoreLocalOnly(t *testing.T) {
	a := scienceProfileStoreApp(t)
	p := a.project
	reject := func(p *project, provider *integrations.Provider) {
		t.Helper()
		if a.saveScienceProfileRecord(p, provider) || a.rememberScienceProfile(p, provider) {
			t.Fatal("non-local, stale or unsupported profile accepted")
		}
	}
	reject(nil, &integrations.R)
	reject(&project{root: p.root}, &integrations.R)
	reject(p, nil)
	reject(p, &integrations.Provider{Name: "../r"})
	p.standalone = true
	reject(p, &integrations.R)
	p.standalone, p.remote = false, &remoteProject{}
	reject(p, &integrations.R)
	p.remote, a.documentOnly = nil, true
	reject(p, &integrations.R)
	a.documentOnly, p.root = false, "relative"
	reject(p, &integrations.R)
	if entries, err := os.ReadDir(a.store.Dir()); err != nil || len(entries) != 0 {
		t.Fatalf("unexpected files %v, err=%v", entries, err)
	}
}

func TestScienceProfileStoreDamagedRecord(t *testing.T) {
	a := scienceProfileStoreApp(t)
	for _, raw := range []string{
		`{`, `{}`, `{"layout":{"placements":[{"id":"project","zone":"leftTop"}]}}`,
		`{"layout":{"placements":[{"id":"project","zone":"invalid"}],"open":[]}}`,
		`{"layout":{"placements":[{"id":"project","zone":"leftTop"}],"open":[]},"sizes":{"left":"bad"}}`,
	} {
		if err := os.WriteFile(filepath.Join(a.store.Dir(), scienceProfileFile("r")), []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if _, ok := a.loadScienceProfileRecord(a.project, &integrations.R); ok {
			t.Fatalf("accepted damaged profile %q", raw)
		}
	}
	if err := a.store.Save(scienceProfilePreferenceFile(a.project.root), scienceProfilePreference{Profile: "other"}); err != nil {
		t.Fatal(err)
	}
	if a.preferredScienceProfile(a.project) != nil {
		t.Fatal("unsupported preference selected a provider")
	}
	record := scienceProfileRecord{Sizes: scienceProfileSizes{
		Left: -1, Right: 999999, Bottom: -1, LeftLower: 1, RightLower: 217, BottomShare: 2,
	}}
	var l layoutState
	record.applySizes(&l)
	want := newLayoutState()
	want.rightLower = 217
	if scienceSizesFor(&l) != scienceSizesFor(&want) {
		t.Fatalf("invalid size fallback %v", scienceSizesFor(&l))
	}
}
