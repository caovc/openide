package workbench

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func awaitGridFind(t *testing.T, d *app.Driver, g *scienceGrid) {
	t.Helper()
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	analysisPaint(t, d)
	for g.find.open && g.find.pending {
		select {
		case <-d.Wakes():
			analysisPaint(t, d)
		case <-deadline.C:
			t.Fatal("no table search result")
		}
	}
	if !g.find.open {
		t.Fatal("lost table search bar")
	}
}

func TestScienceGridFindOptions(t *testing.T) {
	for _, width := range []int{260, 520, 840} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			const lang = i18n.English
			g, cfg := gridFindPage(t, lang, true, 8, width)
			d, err := app.NewDriver(cfg, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			analysisPaint(t, d)
			click := func(key string) {
				t.Helper()
				gridFindClick(t, d, i18n.Shared(lang, key))
				awaitGridFind(t, d, g)
			}
			press := func(k gfx.Key, mods gfx.Modifiers) {
				t.Helper()
				if err := d.Key(k, mods); err != nil {
					t.Fatal(err)
				}
				awaitGridFind(t, d, g)
			}
			enter := func(value string) {
				t.Helper()
				if err := d.Type(value); err != nil {
					t.Fatal(err)
				}
				awaitGridFind(t, d, g)
			}
			click("desktop.science.grid.find.toggle")
			enter("eas")
			if g.find.total != 4 {
				t.Fatalf("case-folded prefix: %d", g.find.total)
			}
			label := i18n.Shared(lang, "desktop.editorFind.case")
			for i := 0; i < 3 && d.Snapshot().Focused != gridScrollHit(t, d, label).ID; i++ {
				press(gfx.KeyTab, 0)
			}
			if d.Snapshot().Focused != gridScrollHit(t, d, label).ID {
				t.Fatal("case button not keyboard reachable")
			}
			press(gfx.KeySpace, 0)
			if g.find.total != 0 || !g.find.options.matchCase {
				t.Fatal("Space did not enable case sensitivity")
			}
			click("desktop.editorFind.case")
			click("desktop.science.grid.find.whole")
			if g.find.total != 0 || !g.find.options.whole {
				t.Fatal("entire cell search matched a prefix")
			}
			enter("t")
			if g.find.total != 4 || g.find.compactLocation != "R1 · C3" {
				t.Fatalf("whole-cell result count %d at %q", g.find.total, g.find.compactLocation)
			}
			click("desktop.science.grid.find.clear")
			enter("e.st")
			if g.find.total != 0 {
				t.Fatal("literal dot acted as wildcard")
			}
			click("desktop.editorFind.regex")
			if g.find.total != 4 || g.find.cell != 2 || !g.find.options.regex {
				t.Fatal("regex mode did not rescan")
			}
			press(gfx.KeyF3, 0)
			if g.currentRow() != 1 || g.find.current != 2 {
				t.Fatal("F3 did not move to the next match")
			}
			press(gfx.KeyF3, ui.Shift)
			if g.currentRow() != 0 || g.find.current != 1 {
				t.Fatal("Shift+F3 did not move to the previous match")
			}
			enter("[")
			if !g.find.field.Invalid || g.find.problem.at != 5 || g.find.total != 0 || g.find.count != "" || g.find.location != "" || g.find.cell != -1 {
				t.Fatalf("invalid expression retained results: %+v at %d", g.find.problem, g.find.cell)
			}
			click("desktop.editorFind.regex")
			if g.find.field.Invalid || g.find.count != i18n.Shared(lang, "native.noMatches") || g.find.options.regex {
				t.Fatal("literal mode retained a regex diagnostic")
			}
			if err := d.Key(gfx.KeyEscape, 0); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			if g.find.open || g.find.gridFindSession != nil || g.Len() != 8 || g.request.Query != "" {
				t.Fatal("close retained a search or changed the grid")
			}
		})
	}
}

func TestScienceGridFindCancellation(t *testing.T) {
	const lang = i18n.Chinese
	for _, action := range []string{"replace", "close", "clear", "scope"} {
		t.Run(action, func(t *testing.T) {
			g, cfg := gridFindPage(t, lang, false, 400, 650)
			d, err := app.NewDriver(cfg, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			analysisPaint(t, d)
			g.startCells(3, 2, false)
			gridFindClick(t, d, i18n.Shared(lang, "desktop.science.grid.find.toggle"))
			source := g.find.gridFindSource
			if source.small {
				t.Fatal("large window would run in paint")
			}
			started, stopped := make(chan struct{}), make(chan struct{})
			g.find.effect = ui.NewEffectKeyed(func(ctx context.Context, key gridFindKey) (gridFindResult, error) {
				if key.query == "pending" || key.columnOnly {
					return source.search(ctx, key)
				}
				close(started)
				<-ctx.Done()
				defer close(stopped)
				// Complete with an old hit to verify it cannot be published.
				return gridFindResult{matches: []uint64{1}, total: 1}, nil
			}).Sequential()
			if err := d.Type("east"); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			deadline := time.NewTimer(10 * time.Second)
			defer deadline.Stop()
			select {
			case <-started:
			case <-deadline.C:
				t.Fatal("background search did not start")
			}
			if !g.find.pending || g.find.count != i18n.Shared(lang, "desktop.editorFind.loading") || g.currentRow() != 3 {
				t.Fatal("pending search exposed a partial selection")
			}
			switch action {
			case "scope":
				gridFindClick(t, d, i18n.Shared(lang, "desktop.science.grid.find.startOnly"))
			case "replace":
				g.find.field.SetText("pending")
			case "close":
				if err := d.Key(gfx.KeyEscape, 0); err != nil {
					t.Fatal(err)
				}
			case "clear":
				gridFindClick(t, d, i18n.Shared(lang, "desktop.science.grid.find.clear"))
			}
			analysisPaint(t, d)
			select {
			case <-stopped:
			case <-deadline.C:
				t.Fatal("obsolete search was not canceled")
			}
			analysisPaint(t, d)
			if action == "scope" {
				awaitGridFind(t, d, g)
				if g.find.total != 0 || !g.find.key.columnOnly || g.find.startColumn != 2 || g.currentRow() != 3 || g.active != 2 {
					t.Fatal("previous all-column search replaced a scoped result")
				}
			} else if action == "replace" {
				awaitGridFind(t, d, g)
				if g.find.total != 1 || g.currentRow() != 399 || g.active != 5 || g.find.key.query != "pending" {
					t.Fatal("obsolete result replaced the latest one")
				}
			} else if g.find.open != (action == "clear") || g.currentRow() != 3 || g.active != 2 || g.find.open && (g.find.total != 0 || g.find.pending) {
				t.Fatal("cancel did not restore the original selection")
			}
		})
	}
}
