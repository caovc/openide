package workbench

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestScienceQueryPasteFields(t *testing.T) {
	col := datasession.Column{Type: "character"}
	selected := []string{"先前", "A"}
	input := "\uFEFF001\r\nA\r\n\"a,b\"\r\n\"上海 \"\r\n\"他说\"\"好\"\"\"\r\nNA\r\n\"\"\r\n \r\n001\r\n=1+2\r\n"
	got := parseQueryPaste(i18n.English, col, false, false, selected, input)
	want := []string{"001", "a,b", "上海 ", "他说\"好\"", "NA", "", " ", "=1+2"}
	if got.issue != queryPasteOK || got.duplicates != 2 || !slices.Equal(got.additions, want) || !slices.Equal(selected, []string{"先前", "A"}) {
		t.Fatalf("quoted values or duplicates: %+v", got)
	}
	raw := parseQueryPaste(i18n.Chinese, col, false, true, nil, "a,b\n\"\"\nO'Brien\n\"unclosed")
	if !slices.Equal(raw.additions, []string{"a,b", "\"\"", "O'Brien", "\"unclosed"}) {
		t.Fatalf("lost literal punctuation: %+v", raw)
	}
	if got := parseQueryPaste(i18n.English, col, false, false, nil, strings.Repeat("\"\"\n", 1000)); got.duplicates != 999 || !slices.Equal(got.additions, []string{""}) {
		t.Fatal(got)
	}
	if got := parseQueryPaste(i18n.Chinese, col, false, false, nil, strings.Repeat("😀", 256)); got.issue != queryPasteOK {
		t.Fatal(got)
	}
	for _, tc := range []struct {
		text  string
		sas   bool
		issue queryPasteIssue
		line  int
	}{
		{"ok\n\npart", false, queryPasteBlank, 2},
		{"ok\n\n", false, queryPasteBlank, 2},
		{"ok\r\n\"\"", true, queryPasteBlank, 2},
		{"ok\r\n ", true, queryPasteBlank, 2},
		{"A\nB\nx\ty", false, queryPasteColumns, 3},
		{"A\n\"a,b\",c", false, queryPasteColumns, 2},
		{"A\n\"unfinished", false, queryPasteColumns, 2},
		{"ok\nx\ry", false, queryPasteInvalid, 2},
		{"ok\n\"x\ny\"", false, queryPasteInvalid, 2},
		{"ok\n" + strings.Repeat("😀", 257), false, queryPasteInvalid, 2},
		{"A\nB\x00", false, queryPasteInvalid, 2},
		{strings.Repeat("x", queryPasteBytes+1), false, queryPasteLarge, 0},
	} {
		got := parseQueryPaste(i18n.Chinese, col, tc.sas, false, selected, tc.text)
		if got.issue != tc.issue || got.line != tc.line || len(got.additions) > 0 {
			t.Fatalf("%.48q: %+v", tc.text, got)
		}
	}
	f := queryValuesAtLimit(t, i18n.English, false)
	full := f.tab.grid.values.selected
	if got := parseQueryPaste(i18n.English, col, false, false, full[:99], "A1\nx\nx\ny"); got.issue != queryPasteLimit || got.line != 4 || len(got.additions) != 0 {
		t.Fatal(got)
	}
	if got := parseQueryPaste(i18n.English, col, false, false, full[:99], "A1\nx\nx"); got.issue != queryPasteOK || got.duplicates != 2 || !slices.Equal(got.additions, []string{"x"}) {
		t.Fatal(got)
	}
}

func TestScienceQueryPasteTypes(t *testing.T) {
	for _, tc := range []struct {
		kind, storage, format, good, bad string
		sas                              bool
	}{
		{"integer", "", "", "-2147483647\n7", "7.5", false},
		{"integer", "", "", "2147483647", "-2147483648", false},
		{"integer64", "", "", "9007199254740993\n9223372036854775807", "9223372036854775808", false},
		{"integer64", "", "", "-9223372036854775807", "-9223372036854775808", false},
		{"numeric", "", "", "-0.25\n1e+12\nInf", "NaN", false},
		{"numeric", "", "", "-23.4", " 1", false},
		{"Date", "", "", "2024-02-29", "2023-02-29", false},
		{"POSIXct", "", "", "2024-01-31 23:59:59\nInf\n-Inf", "2024-01-31", false},
		{"POSIXlt", "", "", "Inf\n-Inf", "NaN", false},
		{"Date", "", "", "Inf\n-Inf", "NaN", false},
		{"hms", "", "", "-1489:46:52.645053864", "12:61:12", false},
		{"haven_labelled", "integer", "", "1\n2", "Control", false},
		{"haven_labelled", "double", "", "\"1,5\"\n1.5", "Case", false},
		{"numeric", "", "", "1.1\n9007199254740992", "9007199254740993", true},
		{"numeric", "", "", "1e+4", "9007199254740993.0", true},
		{"numeric", "", "", "0", "1e-999", true},
		{"numeric", "", "", "7e3\n1.000\n1e-20", "9007199254740991.4", true},
		{"numeric", "", "", "123.4", "999999999999999.99", true},
		{"numeric", "", "", "-2.5", "Inf", true},
		{"numeric", "", "DATE9.", "2024-02-29\n234.5", "2024-13-29", true},
		{"numeric", "", "TIME8.", "12:34:56", "24:00:00", true},
	} {
		c := datasession.Column{Type: tc.kind, Storage: tc.storage, Format: tc.format}
		if tc.sas {
			c.Length = 8
		}
		good := parseQueryPaste(i18n.English, c, tc.sas, false, nil, tc.good)
		bad := parseQueryPaste(i18n.English, c, tc.sas, false, nil, tc.good+"\n"+tc.bad)
		if good.issue != queryPasteOK || len(good.additions) == 0 || bad.issue != queryPasteType || len(bad.additions) != 0 {
			t.Fatalf("%+v good=%+v bad=%+v", tc, good, bad)
		}
	}
	for _, c := range []datasession.Column{{}, {Type: "haven_labelled"}, {Type: "list"}, {Type: "character", Nested: true}, {Type: "logical"}, {Type: "custom"}} {
		if queryPasteSupported(c, false) {
			t.Fatalf("unsafe type %+v", c)
		}
	}
	for _, c := range []datasession.Column{{Type: "factor"}, {Type: "ordered"}, {Type: "haven_labelled", Storage: "character"}} {
		got := parseQueryPaste(i18n.English, c, false, false, nil, "01\nNA\n02")
		if !slices.Equal(got.additions, []string{"01", "NA", "02"}) {
			t.Fatal(got)
		}
	}
}

func queryPasteClipboard(t *testing.T, d *app.Driver, text string) {
	t.Helper()
	d.SetClipboard(text)
	if ok, err := d.ShortcutChord(ui.Primary, 'v'); err != nil || !ok {
		t.Fatalf("paste handled=%v err=%v", ok, err)
	}
	analysisPaint(t, d)
}

func TestScienceQueryPasteFlow(t *testing.T) {
	for _, sas := range []bool{false, true} {
		lang := i18n.English
		if sas {
			lang = i18n.Chinese
		}
		f := queryValuesFlow(lang, sas)
		g := &f.tab.grid
		g.filters[0].Op = "not_in"
		g.openQueryValues(0)
		req, _ := g.queryValuesRequest()
		d := f.driver(t)
		answerQueryValues(t, f, d, req, datasession.Response{OK: true, Values: []string{"A", "B"}})
		v := g.values
		if err := d.Resize(320, 510); err != nil {
			t.Fatal(err)
		}
		analysisPaint(t, d)
		analysisPaint(t, d)
		label := func(k string) string { return i18n.Shared(lang, k) }
		click := func(k string) { t.Helper(); analysisClick(t, d, label(k)) }
		d.SetClipboard("private")
		click("desktop.scienceQuery.paste.title")
		if v.paste == nil || v.paste.input.Text() != "" {
			t.Fatal("opening read the clipboard")
		}
		click("desktop.scienceQuery.paste.input")
		queryPasteClipboard(t, d, "001\nb,c")
		p := v.paste
		if p.result.issue != queryPasteColumns || !gridScrollHit(t, d, label("desktop.scienceQuery.paste.add")).Disabled || !slices.Equal(v.selected, []string{"A"}) {
			t.Fatal("invalid batch changed picks")
		}
		queryValuesStatus(t, d, p.result.status(lang, 1))
		click("desktop.scienceQuery.paste.literal")
		if p.result.issue != queryPasteOK || !slices.Equal(p.result.additions, []string{"001", "b,c"}) {
			t.Fatal("changed input was lost")
		}
		queryValuesKey(t, d, gfx.KeyEscape)
		if v.paste != nil || g.values != v || !slices.Equal(v.selected, []string{"A"}) {
			t.Fatal("escape dismissed the picker")
		}
		click("desktop.scienceQuery.paste.title")
		click("desktop.scienceQuery.paste.input")
		queryPasteClipboard(t, d, "A\n001\n上海\n001\n")
		if v.paste.result.duplicates != 2 || !slices.Equal(v.selected, []string{"A"}) {
			t.Fatal("premature merge")
		}
		click("desktop.scienceQuery.paste.add")
		want := []string{"A", "001", "上海"}
		if !slices.Equal(v.selected, want) || !v.selectedOnly || !v.picked("上海") || v.paste != nil || len(f.sent) != 0 || !slices.Equal(g.filters[0].Values, []string{"A"}) {
			t.Fatal("did not preserve the outer draft")
		}
		click("desktop.scienceQuery.values.use")
		if g.values != nil || g.filters[0].Op != "not_in" || !slices.Equal(g.filters[0].Values, want) || !slices.Equal(g.request.Filters[0].Values, []string{"A"}) || len(f.sent) != 0 {
			t.Fatal("changed the applied query")
		}
	}
}

func TestScienceQueryPasteIME(t *testing.T) {
	lang := i18n.Chinese
	f := queryValuesFlow(lang, false)
	g := &f.tab.grid
	g.openQueryValues(0)
	req, _ := g.queryValuesRequest()
	d := f.driver(t)
	answerQueryValues(t, f, d, req, datasession.Response{OK: true, Values: []string{"A", "B"}})
	v := g.values
	analysisClick(t, d, i18n.Shared(lang, "desktop.scienceQuery.paste.title"))
	analysisClick(t, d, i18n.Shared(lang, "desktop.scienceQuery.paste.input"))
	queryPasteClipboard(t, d, "001\n")
	add := i18n.Shared(lang, "desktop.scienceQuery.paste.add")
	if gridScrollHit(t, d, add).Disabled {
		t.Fatal("valid initial value rejected")
	}
	if err := d.Compose("shang"); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	if !v.paste.input.GetEditor().CompositionActive() || !gridScrollHit(t, d, add).Disabled || !slices.Equal(v.paste.result.additions, []string{"001"}) {
		t.Fatal("uncommitted candidate changed the preview or enabled Add")
	}
	if err := d.Type("上海"); err != nil {
		t.Fatal(err)
	}
	analysisPaint(t, d)
	if !slices.Equal(v.paste.result.additions, []string{"001", "上海"}) {
		t.Fatal("committed candidate missing")
	}
	analysisClick(t, d, add)
	if v.paste != nil || !slices.Equal(v.selected, []string{"A", "001", "上海"}) || len(f.sent) > 0 {
		t.Fatal("unexpected merge or query")
	}
}

func TestScienceQueryPasteHeldAdd(t *testing.T) {
	for _, mode := range []string{"typed", "ime", "literal"} {
		t.Run(mode, func(t *testing.T) {
			const lang = i18n.Chinese
			f := queryValuesFlow(lang, false)
			g := &f.tab.grid
			g.openQueryValues(0)
			req, _ := g.queryValuesRequest()
			d := f.driver(t)
			answerQueryValues(t, f, d, req, datasession.Response{OK: true, Values: []string{"A", "B"}})
			v := g.values
			input := i18n.Shared(lang, "desktop.scienceQuery.paste.input")
			analysisClick(t, d, i18n.Shared(lang, "desktop.scienceQuery.paste.title"))
			analysisClick(t, d, input)
			queryPasteClipboard(t, d, "001")
			add := i18n.Shared(lang, "desktop.scienceQuery.paste.add")
			before := gridScrollHit(t, d, add)
			x, y := before.Bounds.X+before.Bounds.Width/2, before.Bounds.Y+before.Bounds.Height/2
			if err := d.Press(x, y, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			target := input
			if mode == "literal" {
				target = i18n.Shared(lang, "desktop.scienceQuery.paste.literal")
			}
			id := gridScrollHit(t, d, target).ID
			for i := 0; i < 6 && d.Snapshot().Focused != id; i++ {
				if err := d.Key(gfx.KeyTab, 0); err != nil {
					t.Fatal(err)
				}
				analysisPaint(t, d)
			}
			if d.Snapshot().Focused != id {
				t.Fatal("could not return to draft while Add was held")
			}
			want := "001"
			if mode == "literal" {
				if err := d.Key(gfx.KeySpace, 0); err != nil {
					t.Fatal(err)
				}
			} else {
				if mode == "ime" {
					if err := d.Compose("shang"); err != nil {
						t.Fatal(err)
					}
					analysisPaint(t, d)
				}
				if err := d.Type("上海"); err != nil {
					t.Fatal(err)
				}
				want += "上海"
			}
			analysisPaint(t, d)
			if after := gridScrollHit(t, d, add); before.Disabled || after.Disabled || before.ID == after.ID ||
				v.paste.checkedLiteral != (mode == "literal") || !slices.Equal(v.paste.result.additions, []string{want}) {
				t.Fatal("new preview was not bound to its own action")
			}
			if err := d.Release(x, y, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			analysisPaint(t, d)
			if v.paste == nil || !slices.Equal(v.selected, []string{"A"}) || len(f.sent) != 0 {
				t.Fatal("an old press merged a changed preview")
			}
			analysisClick(t, d, add)
			if v.paste != nil || !slices.Equal(v.selected, []string{"A", want}) || len(f.sent) != 0 {
				t.Fatal("a fresh press did not merge just the new preview")
			}
		})
	}
}

func TestScienceQueryPasteRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 exercises the clipboard in an R session")
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"zh-CN"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	send := func(req datasession.Request) { t.Helper(); a.sendScience(p, req); h.settleChain() }
	click := func(k string) { t.Helper(); h.sendNamed(h.shared(k)); h.settleChain() }
	send(datasession.Request{Op: "execute", Code: "ids <- data.frame(id=1:8, code=c('first','NA',NA,'','001','1','上海','a,b'), stringsAsFactors=FALSE)"})
	send(datasession.Request{Op: "table", Name: "ids", Limit: 10, ColumnLimit: 2, Filters: []datasession.Filter{{Column: 2, Op: "in", Values: []string{"first"}}}})
	tab := p.science.tables.recent
	if tab == nil || tab.page == nil || tab.page.Total != 1 {
		t.Fatal("missing table")
	}
	click("desktop.scienceQuery.title")
	h.sendNamed(strconv.Quote("first"))
	h.settleChain()
	page, console := tab.page, p.science.console
	click("desktop.scienceQuery.paste.title")
	click("desktop.scienceQuery.paste.input")
	h.driver.SetClipboard("NA\n\"\"\n001\n上海\n\"a,b\"\n001")
	scienceConsoleChord(t, h, ui.Primary, 'v')
	click("desktop.scienceQuery.paste.add")
	click("desktop.scienceQuery.values.use")
	if tab.page != page || p.science.console != console {
		t.Fatal("paste ran code or queried the table")
	}
	click("desktop.scienceQuery.apply")
	if !slices.Equal(tab.page.SourceRows, []int{1, 2, 4, 5, 7, 8}) || !slices.Equal(tab.grid.request.Filters[0].Values, []string{"first", "NA", "", "001", "上海", "a,b"}) {
		t.Fatalf("typed membership changed: %+v", tab.page)
	}
}
