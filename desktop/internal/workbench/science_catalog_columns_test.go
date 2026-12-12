package workbench

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/1lck/Lithe-IDEA/desktop/internal/uistyle"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// A wide window can host a very narrow tool panel. Keep both widths
// independent so these tests also catch breakpoints based on the window.
func scienceCatalogPage(lang i18n.Language, dark bool, width int, panel string) (*App, *ui.Page) {
	a := &App{project: &project{}, systemLanguage: lang}
	if dark {
		a.theme, a.colors = darkLook()
	} else {
		a.theme, a.colors = lightLook()
	}
	s := &a.project.science
	s.packages = []datasession.Package{
		{Name: "MASS", Version: "7.3-65", Description: "Modern Applied Statistics", Loaded: true},
		{Name: "ggplot2", Version: "4.0.1", Description: "Graphics " + strings.Repeat("and data visualisations using the grammar of graphics, ", 8) + "end"},
		{Name: "htmlwidgets", Version: "1.6.4", Description: "HTML Widgets for R", Loaded: true},
		{Name: "VeryLongPackageNameForTesting", Version: "2026.11.10-0301", Description: "示例包测试简介"},
		{Name: "renv", Version: "1.1.5", Description: "Projects"},
	}
	s.objects = []datasession.Object{
		{Name: "report", Type: "list", ChildCount: 53},
		{Name: "region", Type: "character", Summary: "North"},
		{Name: "trend", Type: "plotly", Widget: true, Summary: "Widget"},
		{Name: "lazy", Binding: "lazy"},
	}
	v := &s.panels.objects
	v.sync(s.objects, false)
	v.pending = v.rows[0].key
	v.receive(v.rows[0].request("children"), datasession.Response{OK: true, Children: []datasession.Object{
		{Name: "sample", Type: "data.frame", Summary: "150 × 5", Table: true},
		{Name: "points", Type: "numeric", Summary: "Values " + strings.Repeat("3.1415926 ", 40)},
	}}, nil)
	page := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
		ui.Row(c).Fill().Children(func() {
			ui.Column(c).Width(float32(width)).Shrink(0).FillHeight().Children(func() {
				a.drawSciencePanels(c, a.project, panel)
			})
		})
	}})
	return a, page
}

type scienceCatalogFrame struct {
	t      *testing.T
	page   *ui.Page
	driver *app.Driver
	snap   app.Snapshot
	lang   i18n.Language
}

func newScienceCatalogFrame(t *testing.T, panel string, width int, lang i18n.Language) scienceCatalogFrame {
	t.Helper()
	_, page := scienceCatalogPage(lang, lang == i18n.Chinese, width, panel)
	driver, err := app.NewDriver(ui.Configure(page, app.Config{Width: 880, Height: 420}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	return scienceCatalogFrame{t, page, driver, driver.Snapshot(), lang}
}

func (f scienceCatalogFrame) text(prefix string) gfx.Rect {
	f.t.Helper()
	for _, text := range f.snap.Texts {
		if strings.HasPrefix(text.Value, prefix) {
			return text.Bounds
		}
	}
	f.t.Fatalf("missing catalog text %q", prefix)
	return gfx.Rect{}
}

func (f scienceCatalogFrame) heading(id string) gfx.Rect {
	f.t.Helper()
	return f.text(i18n.Shared(f.lang, id))
}

// A centered label's bounds start at its first glyph but keep the cell's
// allocated width. Compare the painted text center with the load button.
func (f scienceCatalogFrame) textCenter(id string) float32 {
	f.t.Helper()
	label := i18n.Shared(f.lang, id)
	for i, text := range f.snap.Texts {
		if text.Value == label && f.snap.TextWidths[i] > 0 {
			return text.Bounds.X + f.snap.TextWidths[i]/2
		}
	}
	f.t.Fatalf("missing text width for %q", label)
	return 0
}

func (f scienceCatalogFrame) buttons(id string, count int) gfx.Rect {
	f.t.Helper()
	label := i18n.Shared(f.lang, id)
	var first gfx.Rect
	n := 0
	for _, hit := range f.snap.Hits {
		if hit.IsLabel || hit.Label != label || (hit.Role != gfx.RoleButton && hit.Role != gfx.RoleTextField) {
			continue
		}
		if n == 0 {
			first = hit.Bounds
		}
		if hit.Bounds.X != first.X || hit.Bounds.Width != first.Width {
			f.t.Fatalf("catalog button %q moved between rows, first %+v, got %+v", label, first, hit.Bounds)
		}
		n++
	}
	if n != count || first.Width <= 0 {
		f.t.Fatalf("want %d visible %q controls, got %d", count, label, n)
	}
	return first
}

func (f scienceCatalogFrame) aligned(heading gfx.Rect, texts ...string) {
	f.t.Helper()
	for _, txt := range texts {
		cell := f.text(txt)
		if cell.X != heading.X || cell.Width != heading.Width {
			f.t.Errorf("cell %q is not aligned, header %+v and cell %+v", txt, heading, cell)
		}
	}
}

func (f scienceCatalogFrame) tip(bounds gfx.Rect, want string) {
	f.t.Helper()
	point := center(bounds)
	if err := f.driver.Move(point.X, point.Y); err != nil {
		f.t.Fatal(err)
	}
	if err := f.driver.Pump(); err != nil {
		f.t.Fatal(err)
	}
	if tip := f.page.HoveredText().Text; !strings.Contains(tip, want) {
		f.t.Errorf("tooltip lost %q, got %q", want, tip)
	}
}

func TestScienceCatalogPackageAlignment(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.Chinese, i18n.English} {
		for _, width := range []int{655, 421, 320, 222, 208, 160} {
			t.Run(lang.Code()+"-"+strconv.Itoa(width), func(t *testing.T) {
				f := newScienceCatalogFrame(t, itemSciencePackages, width, lang)
				if width >= 410 {
					f.aligned(f.heading("desktop.science.packages.description"), "Modern", "Graph", "HTML", "Proj")
					f.tip(f.text("Graph"), "end")
				} else {
					f.tip(f.text("ggplot2"), "end")
				}
				if width >= 302 {
					f.aligned(f.heading("desktop.science.packages.version"), "7.3-65", "4.0.1", "1.6.4", "1.1.5")
				}
				load := f.buttons("desktop.science.panels.load", 3)
				docs := f.buttons("desktop.science.panels.packageDocs", 5)
				update := f.buttons("desktop.science.panels.update", 5)
				remove := f.buttons("desktop.science.panels.remove", 5)
				stacked := width < 216
				if !stacked && load.Right() > docs.X || docs.Right() > update.X || update.Right() > remove.X || remove.Right() > float32(width) {
					t.Fatalf("overlapping or clipped actions %+v %+v %+v %+v", load, docs, update, remove)
				}
				status := f.textCenter("desktop.science.packages.status")
				if math.Abs(float64(center(load).X-status)) > 1 || width >= 244 && math.Abs(float64(f.textCenter("desktop.science.panels.loaded")-status)) > 1 {
					t.Fatalf("load status or button not centered under %f, button %+v", status, load)
				}
				if stacked {
					name := f.text("ggplot2")
					if name.Width < 90 || name.Right() > load.X || docs.Y < f.text("MASS").Bottom() || f.text("7.3-65").Right() > docs.X {
						t.Fatalf("narrow package row clipped a name, status or command %+v %+v %+v", name, load, docs)
					}
				} else if x := f.textCenter("desktop.science.panels.actions"); math.Abs(float64(x-center(update).X)) > 1 {
					t.Fatalf("actions heading %f is not centered over the three buttons", x)
				}
				field := f.buttons("desktop.science.panels.packages", 1)
				install := f.buttons("desktop.science.panels.install", 1)
				env := f.buttons("desktop.science.panels.renv", 1)
				refresh := f.buttons("ui.refresh", 1)
				if field.Width < 72 || !stacked && field.Right() > install.X || install.Right() > env.X || env.Right() > refresh.X || refresh.Right() > float32(width) {
					t.Fatalf("clipped search or toolbar %+v %+v %+v %+v", field, install, env, refresh)
				}
				if stacked {
					if field.Bottom() > install.Y || field.Width < 120 {
						t.Fatalf("search has no dedicated line %+v %+v", field, install)
					}
					point := center(field)
					if err := f.driver.Click(point.X, point.Y); err != nil {
						t.Fatal(err)
					}
					if err := f.driver.Type("ggp"); err != nil {
						t.Fatal(err)
					}
					if err := f.driver.Pump(); err != nil {
						t.Fatal(err)
					}
					f.snap = f.driver.Snapshot()
					if field := f.buttons("desktop.science.panels.packages", 1); field.Width < 100 || field.Right() > f.buttons("ui.clear", 1).X {
						t.Fatalf("clear button obscured the active search %+v", field)
					}
					f.buttons("desktop.science.panels.remove", 1)
					f.text("ggplot2")
				}
			})
		}
	}
}

func TestScienceCatalogObjectAlignment(t *testing.T) {
	for _, width := range []int{655, 421, 304, 222} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			f := newScienceCatalogFrame(t, itemScienceVariables, width, i18n.English)
			if width >= 342 {
				f.aligned(f.heading("desktop.science.objects.value"), "150 × 5", "Values", "North", "Widget")
			} else {
				f.tip(f.text("sample"), "150 × 5")
			}
			if width >= 270 {
				f.aligned(f.heading("desktop.science.objects.type"), "list", "data.frame", "numeric", "character", "plotly")
			}
			if f.text("sample").X-f.text("report").X != objectIndent || f.text("region").X != f.text("report").X {
				t.Fatal("tree depth should indent only the name")
			}
			inspect := f.buttons("desktop.science.panels.inspect", 4)
			view := f.buttons("desktop.science.panels.viewTable", 1)
			widget := f.buttons("desktop.science.panels.viewWidget", 1)
			next := f.buttons("desktop.science.objects.next", 1)
			if view.X != widget.X || inspect.X != next.X || view.Right() > inspect.X || inspect.Right() > float32(width) {
				t.Fatalf("misaligned object actions %+v %+v %+v %+v", view, widget, inspect, next)
			}
		})
	}
}
