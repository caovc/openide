package workbench

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

// Keep transcript, submitted source and output together even when a later
// step does not produce a report. Never replay a submission to reopen it.
type sasSubmission struct {
	title, source, listing, log, html string
	flowStep                          string
}

func (r sasSubmission) size() int { return len(r.source) + len(r.listing) + len(r.log) }

const (
	sasReport = iota
	sasListing
	sasSource
	sasLog
)

type sasResults struct {
	items                 []sasSubmission
	serial, selected, tab int
	htmlEnabled           bool
	text                  scienceTranscript
	diagnostics           sasDiagnostics
}

func (v *sasResults) clearHTML() {
	for i := range v.items {
		v.items[i].html = ""
	}
	if v.tab == sasReport {
		v.tab = sasListing
	}
}

func (v *sasResults) record(req datasession.Request, reply datasession.Response) {
	v.serial++
	line, _, _ := strings.Cut(strings.TrimSpace(req.Code), "\n")
	if len(line) > 96 {
		line = string([]rune(line[:96]))
		line = strings.TrimSuffix(line, "\uFFFD") + "…"
	}
	line = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, line)
	title := "#" + strconv.Itoa(v.serial) + "  " + strings.TrimSpace(line)
	log := reply.Log
	if reply.Error != "" && !strings.Contains(log, reply.Error) {
		log = strings.TrimSpace(log + "\n! " + reply.Error)
	}
	r := sasSubmission{title: title, source: req.Code, listing: reply.Output, log: log, html: reply.Widget, flowStep: req.FlowStep}
	// The one newest entry always remains accessible, even for large output.
	remaining := (8 << 20) - r.size()
	keep := 0
	for keep < len(v.items) && keep < 29 {
		remaining -= v.items[keep].size()
		if remaining < 0 {
			break
		}
		keep++
	}
	entries := make([]sasSubmission, keep+1)
	entries[0] = r
	copy(entries[1:], v.items[:keep])
	v.items = entries
	v.selected = 0
	v.tab = r.defaultTab()
}

func (r sasSubmission) defaultTab() int {
	switch {
	case r.html != "":
		return sasReport
	case r.listing != "":
		return sasListing
	default:
		return sasLog
	}
}

func (a *App) toolTitle(it item) string {
	if p := a.project; p != nil && p.scienceProfile() == &integrations.SAS {
		lang := a.language()
		switch it.id {
		case itemScience:
			return i18n.Shared(lang, "desktop.science.sasConsole")
		case itemScienceVariables:
			return i18n.Shared(lang, "desktop.sasResults.libraries")
		case itemSciencePackages:
			return i18n.Shared(lang, "desktop.sasResults.tasks")
		case itemScienceViewer:
			return i18n.Shared(lang, "desktop.sasResults.results")
		case itemScienceHelp:
			return i18n.Shared(lang, "desktop.sasResults.flow")
		}
	}
	return it.label(a.text)
}

func (a *App) drawSASResults(c ui.C, p *project) {
	s, lang := &p.science, a.language()
	v := &s.sasResults
	ui.Column(c.Part("sas-results")).Fill().Clip().Background(a.colors.Editor).Children(func() {
		ui.Row(c.Part("history")).FillWidth().Height(logToolbarHeight).Shrink(0).Items(ui.Center).PadX(6).Gap(3).Children(func() {
			if len(v.items) > 0 {
				if ui.Select(c.Part("result"), &v.selected, indexRange(len(v.items)), func(i int) string { return v.items[i].title }).
					Label(i18n.Shared(lang, "desktop.sasResults.history")).Grow(1).Basis(0).MinWidth(36).
					EllipsisTooltip(true).Changed() {
					result := v.items[v.selected]
					v.tab = result.defaultTab()
					a.setScienceWidget(p, result.html)
				}
				if _, ok := a.toolIconButton(c.Part("step"), i18n.Shared(lang, "desktop.sasResults.add"), icons.ListPlus, false, s.sasFlowView.locked()); ok {
					entry := v.items[v.selected]
					c.After(func() { a.addSASFlowStep(p, entry.title, entry.source) })
				}
			} else {
				ui.Spacer(c)
			}
			if _, ok := a.toolIconButton(c.Part("html"), i18n.Shared(lang, "desktop.sasResults.ods"), icons.FileCode, v.htmlEnabled, s.busy); ok {
				v.htmlEnabled = !v.htmlEnabled
			}
		})
		ui.Divider(c)
		if len(v.items) == 0 {
			a.panelMessage(c, i18n.Shared(lang, "desktop.sasResults.empty"), a.colors.Subtle)
			return
		}
		r := v.items[v.selected]
		labels := []string{"HTML", i18n.Shared(lang, "desktop.sasResults.listing"), i18n.Shared(lang, "desktop.sasResults.source"), i18n.Shared(lang, "desktop.science.log")}
		first := 0
		if r.html == "" {
			first = sasListing
		}
		ui.Row(c.Part("views")).FillWidth().Height(panelHeaderHeight).Shrink(0).Items(ui.Center).PadX(6).Gap(2).Children(func() {
			a.toolTabsWith(c.Part("modes"), v.tab-first, labels[first:], func(i int) {
				v.tab = first + i
				if v.tab == sasReport {
					a.setScienceWidget(p, r.html)
				}
			})
			ui.Spacer(c)
			if v.tab != sasReport {
				value := r.value(v.tab)
				if _, ok := a.toolIconButton(c.Part("copy"), a.text.Console.CopyAll, icons.Copy, false, value == ""); ok {
					c.After(func() { a.copyConsoleText(value) })
				}
			}
		})
		ui.Divider(c)
		if v.tab == sasReport {
			a.drawScienceWidget(c, p)
			return
		}
		a.sasDocument(c, p, &v.text, r.value(v.tab), labels[v.tab], i18n.Shared(lang, "desktop.sasResults.noOutput"))
	})
}

// A listing or program opens at the beginning. ScrollTo centers a line using
// the previous viewport, which is zero the first time a pane appears. Issue
// the request after layout so the first line clears the header completely.
func (a *App) sasDocument(c ui.C, p *project, out *scienceTranscript, value, label, empty string) {
	body := ui.Column(c.Part("document")).FillWidth().Grow(1).Basis(0).MinHeight(0).Clip()
	if value != "" && value != out.source {
		body = body.Draw(func(dc *ui.DrawContext) {
			out.view.ScrollTo(0)
			dc.Canvas.RequestFrame()
		})
	}
	body.Children(func() { a.scienceOutput(c, p, out, value, "", label, empty) })
}

func (r sasSubmission) value(tab int) string {
	switch tab {
	case sasListing:
		return r.listing
	case sasSource:
		return r.source
	default:
		return r.log
	}
}

type sasDiagnostics struct {
	source   string
	counts   [4]int
	level    int
	matching [4]string
}

func sasMessageLevel(line string) int {
	line = strings.TrimSpace(line)
	word, _, _ := strings.Cut(line, " ")
	word, _, _ = strings.Cut(word, ":")
	word, _, _ = strings.Cut(word, "：")
	switch word {
	case "ERROR", "错误", "!":
		return 1
	case "WARNING", "警告":
		return 2
	case "NOTE", "注", "注意":
		return 3
	}
	return 0
}

func (d *sasDiagnostics) update(log string) {
	if d.source == log {
		return
	}
	d.source = log
	d.counts = [4]int{}
	var lines [4]strings.Builder
	for line := range strings.SplitSeq(log, "\n") {
		if level := sasMessageLevel(line); level != 0 {
			d.counts[level]++
			lines[level].WriteString(line)
			lines[level].WriteByte('\n')
		}
	}
	d.matching[0] = log
	for i := 1; i < 4; i++ {
		d.matching[i] = lines[i].String()
	}
}

func (a *App) drawSASLog(c ui.C, p *project) {
	s, lang := &p.science, a.language()
	d := &s.sasResults.diagnostics
	d.update(s.log)
	levels := []string{i18n.Shared(lang, "desktop.sasResults.all"), i18n.Shared(lang, "desktop.sasResults.errors"), i18n.Shared(lang, "desktop.sasResults.warnings"), i18n.Shared(lang, "desktop.sasResults.notes")}
	var width float32
	for i := range levels {
		if i > 0 {
			levels[i] += " " + strconv.Itoa(d.counts[i])
		}
		width += c.Canvas().TextWidth(levels[i], a.theme.Metrics.FontSizeM) + 2*toolTabPad + 3
	}
	tabs := func() {
		a.toolTabsWith(c.Part("levels"), d.level, levels, func(i int) { d.level = i })
	}
	ui.Container(c.Part("sas-log")).Fill().Clip().Background(a.colors.Editor).Children(func() {
		// Reserve the search box, four action buttons and their gutters.
		compact := !c.AtLeast(ui.Width(width + 168 + 4*shellHideSize + 40))
		stack := !c.AtLeast(ui.Width(216))
		if compact {
			ui.Scroll(c.Part("categories")).Sideways().Scrollbars().FillWidth().Height(panelHeaderHeight).
				MinContentWidth(width + 16).Shrink(0).Children(func() {
				ui.Row(c).FillWidth().Height(panelHeaderHeight).Items(ui.Center).PadX(8).Children(tabs)
			})
		}
		search := func() {
			label := i18n.Shared(lang, "desktop.science.panels.logSearch")
			ui.Row(c.Part("search")).Grow(1).Basis(0).MinWidth(0).Items(ui.Center).Children(func() {
				ui.TextField(c, &s.panels.logFilter, label, label).Icon(icons.Search).FillWidth().MaxWidth(360).Tooltip(label)
			})
		}
		if stack {
			ui.Row(c.Part("query")).FillWidth().Height(panelHeaderHeight).Shrink(0).Items(ui.Center).PadX(8).Children(search)
		}
		ui.Row(c.Part("filters")).FillWidth().Height(logToolbarHeight).Shrink(0).Items(ui.Center).PadX(8).Gap(4).Children(func() {
			if !compact {
				tabs()
			}
			if stack {
				ui.Spacer(c)
			} else {
				search()
			}
			if _, ok := a.toolIconButton(c.Part("copy"), a.text.Console.CopyAll, icons.Copy, false, s.log == ""); ok {
				c.After(func() { a.copyConsoleText(strings.Join(s.panels.log.lines, "\n")) })
			}
			a.scienceOutputActions(c, &s.panels.log, &s.log, func() { s.panels.log.clear(&s.log) })
		})
		ui.Divider(c)
		a.scienceOutput(c, p, &s.panels.log, d.matching[d.level], s.panels.logFilter, a.text.Logs.Logs, i18n.Shared(lang, "desktop.science.panels.emptyLog"))
	})
}
