package workbench

import (
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func recordCopyMenu(t *testing.T, d *app.Driver, g *scienceGrid, label string, disabled bool) {
	t.Helper()
	analysisClick(t, d, i18n.Shared(g.language, "desktop.scienceGrid.actions"))
	for _, h := range d.Snapshot().Hits {
		if h.IsLabel || h.Role != gfx.RoleMenuItem || h.Label != label {
			continue
		}
		if h.Disabled != disabled {
			t.Fatalf("wrong copy availability for %q: disabled=%v", label, h.Disabled)
		}
		if disabled {
			if err := d.Key(gfx.KeyEscape, 0); err != nil {
				t.Fatal(err)
			}
		} else {
			at := center(h.Bounds)
			if err := d.Click(at.X, at.Y); err != nil {
				t.Fatal(err)
			}
		}
		analysisPaint(t, d)
		return
	}
	t.Fatalf("missing toolbar copy command %q", label)
}

func TestScienceGridRecordCopy(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		lang                 i18n.Language
		width                int
		sas, nested, summary bool
	}{
		{"R", i18n.English, 300, false, false, false},
		{"SAS", i18n.Chinese, 920, true, false, false},
		{"structure", i18n.English, 160, false, true, false},
		{"summary", i18n.Chinese, 300, false, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := recordReadFixture(tc.lang, false, tc.sas)
			if tc.nested {
				f = nestedRecordFixture(tc.lang, true)
			}
			g := &f.tab.grid
			d, err := app.NewDriver(ui.Configure(f.page, app.Config{Width: tc.width, Height: 615}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			analysisPaint(t, d)
			copied := queryPreviewClipboard(t)
			selectRecordField(t, d, g, 65)
			label := gridCopyCellLabel(g.language, false)
			recordCopyMenu(t, d, g, label, true)
			if *copied != "" || len(f.sent) != 0 {
				t.Fatal("reading or copying an unverified field")
			}
			enterRecordSearch(t, d, g, "#65")
			recordSearchKey(t, d, gfx.KeyEnter)
			recordSearchKey(t, d, gfx.KeyEnter)
			if len(f.sent) != 1 {
				t.Fatal("expected one explicit read")
			}
			req := f.sent[0]
			want := "65008"
			var reply datasession.Response
			switch {
			case tc.summary:
				want = "list [3]"
				label = gridCopyCellLabel(g.language, true)
				reply = recordReadReply(g, req, &want)
			case tc.nested:
				want = nestedRecordStructure
				label = i18n.Shared(g.language, "desktop.science.grid.copyStructure")
				reply = nestedRecordReply(g, req)
			default:
				reply = recordReadReply(g, req, &want)
			}
			f.tab.receiveCatalog(req, reply)
			analysisPaint(t, d)
			for _, mods := range []gfx.Modifiers{ui.Primary, ui.Primary | ui.Shift} {
				*copied = ""
				if err := d.Chord(mods, "c"); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
				if *copied != want {
					t.Fatalf("list copied %q instead of %q", *copied, want)
				}
			}
			*copied = ""
			recordCopyMenu(t, d, g, label, false)
			if *copied != want || len(f.sent) != 1 || g.active != 2 || g.currentRow() != 7 {
				t.Fatalf("menu copied %q, changed the source or sent another request", *copied)
			}
			if value, ok := g.currentCell(); !ok || value != "2008" {
				t.Fatal("record copy replaced the original grid cell")
			}
			g.stepRecord(-1)
			analysisPaint(t, d)
			recordCopyMenu(t, d, g, gridCopyCellLabel(g.language, false), true)
			if *copied != want || len(f.sent) != 1 {
				t.Fatal("the next record reused a previous value")
			}
		})
	}
}

func TestScienceGridRecordCopyGuard(t *testing.T) {
	f := recordReadFixture(i18n.English, false, false)
	g := &f.tab.grid
	d := f.driver(t)
	selectRecordField(t, d, g, 65)
	req, ok := g.recordReadRequest(f.app.project.science.client)
	if !ok {
		t.Fatal("missing record read")
	}
	if _, _, ok := f.app.gridFieldCopy(g); ok {
		t.Fatal("the original cell leaked into a pending read")
	}
	f.tab.receiveCatalog(req, recordReadReply(g, req, new("")))
	if value, _, ok := f.app.gridFieldCopy(g); !ok || value != "" {
		t.Fatal("empty text was not copyable")
	}
	r := g.detail.read
	r.value = nil
	if _, _, ok := f.app.gridFieldCopy(g); ok {
		t.Fatal("a missing field borrowed the loaded value")
	}
	r.value = new("65008")
	client := f.app.project.science.client
	f.app.project.science.client = new(datasession.Client)
	if _, _, ok := f.app.gridFieldCopy(g); ok {
		t.Fatal("a previous session was still copyable")
	}
	f.app.project.science.client = client
	g.detail.search.SetText("unmatched")
	if _, _, ok := f.app.gridFieldCopy(g); ok {
		t.Fatal("a different search retained the old value")
	}
	analysisPaint(t, d)
	if _, _, ok := f.app.gridFieldCopy(g); ok {
		t.Fatal("an empty match list fell back to the grid")
	}
}
