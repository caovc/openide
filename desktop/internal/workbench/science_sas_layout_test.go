package workbench

import (
	"strings"
	"testing"
	"time"

	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/1lck/Lithe-IDEA/desktop/internal/uistyle"
	"github.com/caovc/openide/integrations/sasflow"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestSASPaneLayout(t *testing.T) {
	for _, lang := range []string{"en-US", "zh-Hans"} {
		t.Run(lang, func(t *testing.T) {
			h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{lang})
			h.open(t.TempDir())
			a, p := h.app, h.app.project
			s := &p.science
			seedSASLibrary(s)
			s.sasLibraryView.expandedTable = "WORK.CLASS"
			s.schema[0].Length = 32767
			s.schema[0].Label = strings.Repeat("区域 Customer ", 14)
			s.sasLibraryView.selected = sasLibraryPath{library: "WORK", table: "WORK.CLASS", field: "Name"}
			s.log = "ERROR: missing field\nWARNING: missing values\nNOTE: complete\n"
			code := "proc print data=work.class;\n" + strings.Repeat("/* program body */\n", 60) + "run;"
			a.replaceSASFlow(p, strings.Repeat("地区汇总", 12)+".json", []sasflow.Step{{Title: strings.Repeat("Monthly report ", 6), Code: code}})
			s.sasResults.record(datasession.Request{Code: strings.Repeat("年度报告", 15)}, datasession.Response{Output: code})
			// Keep the outer window fixed. Breakpoints belong to the docked
			// panel, which may be much smaller than the native window.
			panel, width := itemScienceLog, float32(280)
			page := ui.NewPage(ui.PageConfig{Theme: &a.theme, BarStyle: uistyle.Bars, View: func(c ui.C) {
				ui.Row(c).Fill().Children(func() {
					ui.Column(c.Key(panel)).Width(width).FillHeight().Clip().Children(func() {
						switch panel {
						case itemScienceLog:
							a.drawSASLog(c, p)
						case itemScienceHelp:
							a.drawSASFlow(c, p)
						case itemScienceViewer:
							a.drawSASResults(c, p)
						case itemScienceVariables:
							a.drawSASLibraries(c, p)
						}
					})
				})
			}})
			driver, err := app.NewDriver(ui.Configure(page, app.Config{Width: 900, Height: 520}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(driver.Close)
			show := func(id string, w float32) {
				t.Helper()
				panel, width = id, w
				if err := driver.Paint(); err != nil {
					t.Fatal(err)
				}
				if err := driver.Advance(150 * time.Millisecond); err != nil {
					t.Fatal(err)
				}
			}
			control := func(label string) gfx.Rect {
				t.Helper()
				for _, hit := range driver.Snapshot().Hits {
					if hit.Label != label || hit.IsLabel || hit.Backdrop || hit.ID.IsZero() {
						continue
					}
					r := hit.Bounds
					if r.X < 0 || r.Width <= 0 || r.X+r.Width > width+1 {
						t.Fatalf("%s at %.0f: %q outside panel: %+v", panel, width, label, r)
					}
					return r
				}
				var visible []string
				for _, hit := range driver.Snapshot().Hits {
					if !hit.IsLabel && hit.Label != "" {
						visible = append(visible, hit.Label)
					}
				}
				t.Fatalf("%s at %.0f: missing %q, controls %v", panel, width, label, visible)
				return gfx.Rect{}
			}
			for _, w := range []float32{shellPanelMin, 280, 800} {
				show(itemScienceLog, w)
				levels := control(h.shared("desktop.sasResults.all"))
				search := control(h.shared("desktop.science.panels.logSearch"))
				copyAll := control(a.text.Console.CopyAll)
				if search.Width < 110 || w == shellPanelMin && search.Y+search.Height > copyAll.Y ||
					(w != shellPanelMin && search.X+search.Width > copyAll.X) ||
					(w <= 280 && levels.Y+levels.Height > search.Y) ||
					(w == 800 && (levels.Y > center(search).Y || levels.Y+levels.Height < center(search).Y || search.Width < 260)) {
					t.Fatalf("log filters at %.0f: levels=%+v search=%+v copy=%+v", w, levels, search, copyAll)
				}
				if w == shellPanelMin {
					control(a.text.Console.ScrollToEnd)
					continue
				}
				show(itemScienceHelp, w)
				control(h.shared("desktop.sasFlow.all"))
				control(h.shared("desktop.sasFlow.from"))
				if w == 800 {
					header := control(h.shared("desktop.sasTasks.copy"))
					line, ok := s.sasFlowView.preview.view.RowRect(0)
					if !ok || line.Y < header.Y+header.Height || !s.sasFlowView.preview.wrap {
						t.Fatalf("first line of program obscured: row=%+v header=%+v", line, header)
					}
				}
				show(itemScienceViewer, w)
				control(h.shared("desktop.sasResults.history"))
				control(h.shared("desktop.sasResults.add"))
				control(h.shared("desktop.sasResults.ods"))
				if _, ok := s.sasResults.text.view.RowRect(0); !ok {
					t.Fatal("static output opened at the end of the listing")
				}
				show(itemScienceVariables, w)
				control(h.shared("desktop.science.panels.viewTable"))
				control(h.shared("desktop.sasLibrary.query"))
				control(h.shared("desktop.sasLibrary.summary"))
			}
			if s.client != nil || s.busy || s.sasFlowView.dirty {
				t.Fatal("resizing a SAS panel changed the session or flow")
			}
		})
	}
}
