package workbench

import (
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceHelpTopicFindLongExample(t *testing.T) {
	script := strings.Repeat("draw <- mean(x)\n", 130) + "target <- summary(draw)"
	doc := &datasession.HelpDocument{Topic: "demo", Sections: []datasession.HelpSection{{Kind: "examples", Text: script}}}
	var v scienceHelpTopicState
	v.prepare(doc)
	v.find.field.SetText("target")
	v.search(i18n.English)
	if len(v.sections) != 1 || v.find.total != 1 || v.find.active <= v.sections[0] || !strings.Contains(v.rows[v.find.active].body, "target") {
		t.Fatalf("long example did not get a local scroll target, matched row %d", v.find.active)
	}
	var parts []string
	for _, row := range v.rows[1:] {
		parts = append(parts, row.body)
	}
	if strings.Join(parts, "\n") != script {
		t.Fatal("breaking up an example changed its content")
	}
}

func TestScienceHelpTopicFind(t *testing.T) {
	doc := scienceHelpTopicSample()
	doc.Description = "A+B, a+b, and 测试."
	var v scienceHelpTopicState
	v.prepare(doc)
	for _, tc := range []struct {
		query        string
		total, first int
	}{{" a+b ", 2, 0}, {"测试", 1, 0}, {"参数", 1, 2}, {"speeD", 4, 10}, {"stats::predict", 1, 14}, {"absent", 0, -1}, {"", 0, -1}} {
		v.find.field.SetText(tc.query)
		v.search(i18n.Chinese)
		if v.find.total != tc.total || v.find.active != tc.first {
			t.Fatalf("search %q reached %d matches at %d", tc.query, v.find.total, v.find.active)
		}
	}
	v.find.visible = true
	v.find.field.SetText("参数")
	v.search(i18n.Chinese)
	v.search(i18n.English)
	if v.find.total != 0 || v.find.count != "No matches" {
		t.Fatal("changed language left an obsolete match")
	}
	v.prepare(&datasession.HelpDocument{Topic: "mean"})
	if v.find.visible || v.find.count != "" || v.find.field.Text() != "" {
		t.Fatal("new topic kept a stale search")
	}
}

func TestScienceHelpTopicFindNavigation(t *testing.T) {
	for _, width := range []int{160, 294, 492} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			doc := scienceHelpTopicSample()
			a, page := scienceHelpTopicPage(doc, i18n.English, true)
			d, err := app.NewDriver(ui.Configure(page, app.Config{Width: width, Height: 412}), nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			click := func(label string) { t.Helper(); scienceHelpTopicClick(t, d, label) }
			must(d.Pump())
			click("Find on this page")
			must(d.Type("speed"))
			must(d.Pump())
			v := &a.project.science.panels.docs.topicState
			check := func(current, row int) {
				t.Helper()
				first, last := v.list.Visible()
				if !v.find.visible || v.find.current != current || v.find.total != 4 || v.find.active != row || first > row || last < row {
					t.Fatalf("match %d at %d, got %q in row %d, visible %d..%d", current, row, v.find.count, v.find.active, first, last)
				}
			}
			check(0, 10)
			must(d.Key(gfx.KeyEnter, 0))
			must(d.Pump())
			check(1, 12)
			must(d.Key(gfx.KeyEnter, gfx.ModifierShift))
			must(d.Pump())
			check(0, 10)
			click("Previous match")
			check(3, 16)
			click("Next match")
			check(0, 10)
			for _, h := range d.Snapshot().Hits {
				switch h.Label {
				case "Previous match", "Next match", "Close find bar", "Find in this topic":
					if !h.IsLabel && (h.Bounds.X < 0 || h.Bounds.Right() > float32(width) || h.Bounds.Width < 16) {
						t.Fatalf("clipped search control %q: %+v", h.Label, h.Bounds)
					}
				}
			}
			must(d.Key(gfx.KeyEscape, 0))
			must(d.Pump())
			if v.find.visible || v.find.total != 0 || v.find.field.Text() != "" || a.project.science.client != nil || a.project.trust.asking {
				t.Fatal("Escape did not dismiss this local search")
			}
			click("Find on this page")
			click("Close find bar")
			if v.find.visible {
				t.Fatal("close button left the local find bar open")
			}
		})
	}
}

func TestScienceHelpTopicFindReturn(t *testing.T) {
	doc := scienceHelpTopicSample()
	for i := 0; i < 30; i++ {
		doc.Sections = append(doc.Sections, datasession.HelpSection{Kind: "note", Title: "Note", Text: "anchor " + strconv.Itoa(i)})
	}
	a, page := scienceHelpTopicPage(doc, i18n.English, false)
	const draft = "结果 <- iris"
	a.project.science.panels.prompt.SetText(draft)
	d, err := app.NewDriver(ui.Configure(page, app.Config{Width: 420, Height: 280}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(d.Pump())
	v := &a.project.science.panels.docs.topicState
	// Pump does not paint a scroll made outside input. Row heights above the
	// viewport stay estimated until those rows are shown, and a later paint
	// then reports a different first row for the same ScrollTo.
	settle := func() int {
		t.Helper()
		first, same := -1, 0
		for range 8 {
			must(d.Paint())
			next, _ := v.list.Visible()
			if next == first {
				same++
				if same == 2 {
					return next
				}
				continue
			}
			first, same = next, 0
		}
		return first
	}
	show := func(row int) int {
		t.Helper()
		v.list.ScrollTo(row, ui.ListStart)
		return settle()
	}
	// Visit the rows above the target so their heights are known. A jump
	// leaves those rows estimated, and Escape then reports a different first row.
	for _, row := range []int{0, 8, 16, 24} {
		show(row)
	}
	origin := show(24)
	if origin < 8 {
		t.Fatalf("the topic did not leave the top, first row %d", origin)
	}
	scienceHelpTopicClick(t, d, "Find on this page")
	must(d.Type("Fitting"))
	must(d.Pump())
	moved, _ := v.list.Visible()
	if !v.find.visible || v.find.active != 0 || moved >= origin {
		t.Fatalf("search stayed at row %d, match %d", moved, v.find.active)
	}
	must(d.Key(gfx.KeyEscape, 0))
	back := settle()
	if v.find.visible || back != origin || a.project.science.panels.prompt.Text() != draft ||
		a.project.science.client != nil || len(a.project.science.panels.history) != 0 || a.project.trust.asking {
		t.Fatalf("Escape returned to row %d, want %d", back, origin)
	}
}

func TestScienceHelpTopicFindShortcut(t *testing.T) {
	h, s := scienceConsoleHarness(t)
	a, p := h.app, h.app.project
	d := openAgentContextFile(t, h, "analysis.R", "median(x)\n")
	a.layout.right, a.layout.rightLower = 448, 420
	s.receiveHelp(datasession.Request{Op: "help", Query: "lm"}, datasession.Response{Help: "lm text", Document: scienceHelpTopicSample()})
	const draft = "结果 <- iris"
	s.panels.prompt.SetText(draft)
	a.selectScienceTool(p, itemScienceHelp)
	h.redraw()
	h.settleChain()
	h.clickLabeled("Fitting Linear Models")
	ok, err := h.driver.ShortcutChord(primaryModifier(), 'f')
	if err != nil {
		t.Fatal(err)
	}
	h.settleChain()
	v := &s.panels.docs.topicState
	if !v.find.visible || d.find.open {
		t.Fatalf("Primary+F handled=%v topicFind=%v editorFind=%v", ok, v.find.visible, d.find.open)
	}
	h.typeText("speed")
	h.settleChain()
	if v.find.total == 0 || s.panels.prompt.Text() != draft || len(s.panels.history) != 0 || s.client != nil || documentText(d) != "median(x)\n" {
		t.Fatal("page find executed an example or changed the console draft")
	}
	h.key(gfx.KeyEscape)
	h.settleChain()
	if v.find.visible || s.panels.prompt.Text() != draft || s.client != nil {
		t.Fatal("Escape left the page find open or changed the draft")
	}
}
