package workbench

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"unicode"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/documentio"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

// Keep transcript, submitted source and output together even when a later
// step does not produce a report. Never replay a submission to reopen it.
type sasSubmission struct {
	title, source, listing, log, html string
	flowStep                          string
	// flow, stepID and stepTitle locate one run. stepID is the flow plus the
	// step index; the title is only a label, so two steps may share it.
	flow, stepID, stepTitle string
	run                     int
}

// sasLogPlace is the flow, step and run recorded with one submission.
type sasLogPlace struct {
	Flow, StepID, StepTitle string
	Run                     int
}

// sasLogRef identifies one retained run without copying its text.
type sasLogRef struct {
	Flow, StepID string
	Run          int
}

// sasLogHit is one retained run. Log and Source are the text stored at submission.
type sasLogHit struct {
	Flow, StepID, StepTitle string
	Run                     int
	Log, Source             string
	index                   int
}

type sasJumpKind uint8

const (
	sasJumpNone sasJumpKind = iota
	sasJumpStale
	sasJumpReady
)

type sasClearScope uint8

const (
	sasClearSession sasClearScope = iota + 1
	sasClearSelected
	sasClearRuns
)

// A clear stays armed until the user names a scope or dismisses the prompt.
// Closing the dialog must not itself delete records.
type sasClearPrompt struct {
	open, armed bool
	selected    []sasLogRef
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
	session               *scienceState
	// logOmitted is set when a retained run is dropped by the history cap.
	logOmitted                     bool
	flowQuery, stepQuery, runQuery string
	pick                           int
	// marked is the export and clear selection. Nil means the focused run is
	// selected, so one record still exports. An empty slice means every check
	// was cleared. Identity is flow, step and run, so same-named steps stay apart.
	marked                 []sasLogRef
	clearPrompt            sasClearPrompt
	revealLine             int
	revealFlow, revealStep string
	revealRun              int
	staleJump              bool
	saveLog                func(app.SaveFileOptions) (string, error)
}

func (v *sasResults) clearHTML() {
	for i := range v.items {
		v.items[i].html = ""
	}
	if v.tab == sasReport {
		v.tab = sasListing
	}
}

func (v *sasResults) bind(s *scienceState) {
	if s != nil {
		v.session = s
	}
}

func (v *sasResults) record(req datasession.Request, reply datasession.Response) {
	v.store(v.place(req), req, reply)
}

func (v *sasResults) recordAt(place sasLogPlace, req datasession.Request, reply datasession.Response) {
	v.store(place, req, reply)
}

func (v *sasResults) place(req datasession.Request) sasLogPlace {
	s := v.session
	if s == nil || req.FlowStep == "" || req.FlowStep != s.sasFlowView.run.Token {
		return sasLogPlace{}
	}
	view := &s.sasFlowView
	place := sasLogPlace{Flow: view.name}
	index := view.run.Index
	if index < 0 || index >= len(view.steps) {
		return place
	}
	place.StepID = sasStepKey(view.name, index)
	place.StepTitle = view.steps[index].Title
	return place
}

func (v *sasResults) store(place sasLogPlace, req datasession.Request, reply datasession.Response) {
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
	run := place.Run
	if run <= 0 {
		run = v.serial
	}
	r := sasSubmission{
		title: title, source: req.Code, listing: reply.Output, log: log, html: reply.Widget, flowStep: req.FlowStep,
		flow: place.Flow, stepID: place.StepID, stepTitle: place.StepTitle, run: run,
	}
	// The one newest entry always remains accessible, even for large output.
	// Flow and step labels are not part of the 30-entry or 8 MiB text budget.
	remaining := (8 << 20) - r.size()
	previous := len(v.items)
	keep := 0
	for keep < previous && keep < 29 {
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
	if keep < previous {
		v.logOmitted = true
	}
	next := r.defaultTab()
	if v.selected != 0 || v.tab != next {
		v.clearReveal()
	}
	v.selected = 0
	v.tab = next
	v.pruneMarked()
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
		p.science.sasResults.bind(&p.science)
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
	v.bind(s)
	ui.Column(c.Part("sas-results")).Fill().Clip().Background(a.colors.Editor).Children(func() {
		ui.Row(c.Part("history")).FillWidth().Height(logToolbarHeight).Shrink(0).Items(ui.Center).PadX(6).Gap(3).Children(func() {
			if len(v.items) > 0 {
				if ui.Select(c.Part("result"), &v.selected, indexRange(len(v.items)), func(i int) string { return v.items[i].title }).
					Label(i18n.Shared(lang, "desktop.sasResults.history")).Grow(1).Basis(0).MinWidth(36).
					EllipsisTooltip(true).Changed() {
					result := v.items[v.selected]
					v.tab = result.defaultTab()
					v.staleJump = false
					v.clearReveal()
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
		if v.staleJump {
			ui.Text(c.Part("stale"), i18n.Shared(lang, "desktop.sasResults.staleSource")).FillWidth().PadX(8).PadY(4).Ellipsis().EllipsisTooltip(true).Color(a.colors.Warning)
		}
		if v.tab == sasReport {
			a.drawScienceWidget(c, p)
			return
		}
		a.sasDocument(c, p, &v.text, r.value(v.tab), labels[v.tab], i18n.Shared(lang, "desktop.sasResults.noOutput"))
	})
}

func (v *sasResults) clearReveal() {
	v.revealLine = 0
	v.revealFlow, v.revealStep = "", ""
	v.revealRun = 0
}

// sourceScrollLine is the 1-based line to show, or 0 when the jump belongs to
// a different submission than the one now selected.
func (v *sasResults) sourceScrollLine() int {
	if v.tab != sasSource || v.revealLine <= 0 || v.selected < 0 || v.selected >= len(v.items) {
		return 0
	}
	item := &v.items[v.selected]
	if item.flow != v.revealFlow || item.stepID != v.revealStep || item.run != v.revealRun {
		return 0
	}
	return v.revealLine
}

// A listing or program opens at the beginning. ScrollTo centers a line using
// the previous viewport, which is zero the first time a pane appears. Issue
// the request after layout so the first line clears the header completely.
func (a *App) sasDocument(c ui.C, p *project, out *scienceTranscript, value, label, empty string) {
	// A matching jump scrolls to that source line once. Line 1 is index 0, so
	// the pending flag, not the index, decides whether this open is a jump.
	line := 0
	if p != nil && out == &p.science.sasResults.text {
		line = p.science.sasResults.sourceScrollLine()
	}
	pending := line > 0
	reveal := 0
	if pending {
		reveal = line - 1
	}
	body := ui.Column(c.Part("document")).FillWidth().Grow(1).Basis(0).MinHeight(0).Clip()
	if value != "" && (value != out.source || pending) {
		body = body.Draw(func(dc *ui.DrawContext) {
			out.view.ScrollTo(reveal)
			if pending {
				p.science.sasResults.clearReveal()
			}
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
	v := &s.sasResults
	v.bind(s)
	d := &v.diagnostics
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
			a.scienceOutputActions(c, &s.panels.log, s.log, func() { v.askClear(v.selectedRefs()) })
		})
		ui.Divider(c)
		if notice := v.truncationNotice(lang, s.log); notice != "" {
			ui.Text(c.Part("notice"), notice).FillWidth().PadX(8).PadY(4).Ellipsis().EllipsisTooltip(true).Color(a.colors.Subtle)
		}
		if v.staleJump {
			ui.Text(c.Part("stale"), i18n.Shared(lang, "desktop.sasResults.staleSource")).FillWidth().PadX(8).PadY(4).Ellipsis().EllipsisTooltip(true).Color(a.colors.Warning)
		}
		a.sasRunQuery(c, p)
		a.scienceOutput(c, p, &s.panels.log, d.matching[d.level], s.panels.logFilter, a.text.Logs.Logs, i18n.Shared(lang, "desktop.science.panels.emptyLog"))
		a.sasClearPrompt(c, p)
	})
}

func sasStepKey(flow string, index int) string {
	return flow + "\x00" + strconv.Itoa(index)
}

func splitSASStepKey(key string) (string, int, bool) {
	flow, rest, found := strings.Cut(key, "\x00")
	if !found {
		return "", 0, false
	}
	index, err := strconv.Atoi(rest)
	if err != nil || index < 0 {
		return "", 0, false
	}
	return flow, index, true
}

func (item sasSubmission) hit(index int) sasLogHit {
	return sasLogHit{
		Flow: item.flow, StepID: item.stepID, StepTitle: item.stepTitle,
		Run: item.run, Log: item.log, Source: item.source, index: index,
	}
}

func (item sasSubmission) ref() sasLogRef {
	return sasLogRef{Flow: item.flow, StepID: item.stepID, Run: item.run}
}

func (hit sasLogHit) ref() sasLogRef {
	return sasLogRef{Flow: hit.Flow, StepID: hit.StepID, Run: hit.Run}
}

func (ref sasLogRef) key() string {
	return ref.Flow + "\x1f" + ref.StepID + "\x1f" + strconv.Itoa(ref.Run)
}

func (hit sasLogHit) heading(lang i18n.Language) string {
	if hit.Flow == "" && hit.StepID == "" && hit.StepTitle == "" {
		return i18n.SharedFormat(lang, "desktop.sasResults.runPlain", map[string]string{"run": strconv.Itoa(hit.Run)})
	}
	step := hit.StepTitle
	if step == "" {
		if _, index, ok := splitSASStepKey(hit.StepID); ok {
			step = strconv.Itoa(index + 1)
		}
	}
	return i18n.SharedFormat(lang, "desktop.sasResults.runRecord", map[string]string{
		"run": strconv.Itoa(hit.Run), "step": step, "flow": hit.Flow,
	})
}

func (item sasSubmission) matchesStep(step string) bool {
	if step == "" {
		return true
	}
	if step == item.stepID || step == item.stepTitle {
		return true
	}
	_, index, ok := splitSASStepKey(item.stepID)
	return ok && step == strconv.Itoa(index+1)
}

func (v *sasResults) query(flow, step, runText string) []sasLogHit {
	flow, step, runText = strings.TrimSpace(flow), strings.TrimSpace(step), strings.TrimSpace(runText)
	run := 0
	if runText != "" {
		n, err := strconv.Atoi(runText)
		if err != nil || n <= 0 {
			return nil
		}
		run = n
	}
	hits := make([]sasLogHit, 0, len(v.items))
	for i := range v.items {
		item := &v.items[i]
		if flow != "" && item.flow != flow {
			continue
		}
		if !item.matchesStep(step) || (run != 0 && item.run != run) {
			continue
		}
		hits = append(hits, item.hit(i))
	}
	return hits
}

func (v *sasResults) findRun(flow, stepID string, run int) (sasLogHit, bool) {
	if stepID == "" || run <= 0 {
		return sasLogHit{}, false
	}
	for i := range v.items {
		item := &v.items[i]
		if item.flow == flow && item.stepID == stepID && item.run == run {
			return item.hit(i), true
		}
	}
	return sasLogHit{}, false
}

func refListed(refs []sasLogRef, ref sasLogRef) bool {
	for _, item := range refs {
		if item == ref {
			return true
		}
	}
	return false
}

func (v *sasResults) hasRef(ref sasLogRef) bool {
	for i := range v.items {
		if v.items[i].ref() == ref {
			return true
		}
	}
	return false
}

// pruneMarked drops checks whose runs are no longer retained. When none of
// those runs remain, the focused run is selected again.
func (v *sasResults) pruneMarked() {
	if len(v.marked) == 0 {
		return
	}
	next := make([]sasLogRef, 0, len(v.marked))
	for _, ref := range v.marked {
		if v.hasRef(ref) && !refListed(next, ref) {
			next = append(next, ref)
		}
	}
	if len(next) == 0 {
		v.marked = nil
		return
	}
	v.marked = next
}

func (v *sasResults) focusedRef() (sasLogRef, bool) {
	matches := v.query(v.flowQuery, v.stepQuery, v.runQuery)
	if len(matches) == 0 {
		return sasLogRef{}, false
	}
	if v.pick < 0 || v.pick >= len(matches) {
		v.pick = 0
	}
	return matches[v.pick].ref(), true
}

// toggleRef adds or removes one retained run. The first change keeps the
// focused run as well, so checking a second record exports both.
func (v *sasResults) toggleRef(ref sasLogRef) {
	var base []sasLogRef
	if v.marked == nil {
		if focused, ok := v.focusedRef(); ok {
			base = []sasLogRef{focused}
		}
	} else {
		base = v.marked
	}
	next := make([]sasLogRef, 0, len(base)+1)
	found := false
	for _, item := range base {
		if item == ref {
			found = true
			continue
		}
		if !refListed(next, item) {
			next = append(next, item)
		}
	}
	if !found {
		next = append(next, ref)
	}
	v.marked = next
}

// selectedHits resolves the current checks against logs stored in result
// history. Nil checks mean the focused run. Each flow, step and run is included
// once, in history order, so same-named steps do not share a log.
func (v *sasResults) selectedHits() []sasLogHit {
	matches := v.query(v.flowQuery, v.stepQuery, v.runQuery)
	if len(matches) == 0 {
		return nil
	}
	if v.marked == nil {
		if v.pick < 0 || v.pick >= len(matches) {
			v.pick = 0
		}
		return []sasLogHit{matches[v.pick]}
	}
	hits := make([]sasLogHit, 0, len(v.marked))
	seen := make(map[sasLogRef]struct{}, len(v.marked))
	for _, hit := range matches {
		ref := hit.ref()
		if _, ok := seen[ref]; ok || !refListed(v.marked, ref) {
			continue
		}
		seen[ref] = struct{}{}
		hits = append(hits, hit)
	}
	return hits
}

func (v *sasResults) selectedRefs() []sasLogRef {
	hits := v.selectedHits()
	if len(hits) == 0 {
		return nil
	}
	refs := make([]sasLogRef, len(hits))
	for i, hit := range hits {
		refs[i] = hit.ref()
	}
	return refs
}

func sasTruncationSentences() []string {
	return []string{
		i18n.Shared(i18n.English, "desktop.science.truncated"),
		i18n.Shared(i18n.Chinese, "desktop.science.truncated"),
	}
}

func sasTextTruncated(log string) bool {
	if log == "" {
		return false
	}
	for _, notice := range sasTruncationSentences() {
		if notice != "" && (log == notice || strings.HasPrefix(log, notice+"\n")) {
			return true
		}
	}
	return false
}

func (v *sasResults) truncationNotice(lang i18n.Language, sessionLog string) string {
	truncated := v.logOmitted || sasTextTruncated(sessionLog)
	if !truncated {
		for i := range v.items {
			if sasTextTruncated(v.items[i].log) {
				truncated = true
				break
			}
		}
	}
	if !truncated {
		return ""
	}
	return i18n.Shared(lang, "desktop.science.truncated")
}

func (v *sasResults) exportText(lang i18n.Language, hits []sasLogHit) string {
	var b strings.Builder
	if notice := v.truncationNotice(lang, ""); notice != "" {
		b.WriteString(notice)
		b.WriteByte('\n')
	}
	for i, hit := range hits {
		if i > 0 {
			b.WriteByte('\n')
		}
		if heading := hit.heading(lang); heading != "" {
			b.WriteString(heading)
			b.WriteByte('\n')
		}
		b.WriteString(hit.Log)
		if hit.Log != "" && !strings.HasSuffix(hit.Log, "\n") {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func (v *sasResults) exportHits(lang i18n.Language, hits []sasLogHit, write func(string) error) error {
	if len(hits) == 0 || write == nil {
		return errors.New("sas log export has no records")
	}
	return write(v.exportText(lang, hits))
}

// exportSelected writes the logs already stored for the checked runs.
// The write runs only after that text is built, and a failure leaves the runs in memory.
func (v *sasResults) exportSelected(lang i18n.Language, write func(string) error) error {
	return v.exportHits(lang, v.selectedHits(), write)
}

func sasEchoLine(line string) (int, bool) {
	trimmed := strings.TrimLeft(strings.TrimRight(line, "\r"), " \t")
	if trimmed == "" || trimmed[0] < '0' || trimmed[0] > '9' {
		return 0, false
	}
	i := 0
	for i < len(trimmed) && trimmed[i] >= '0' && trimmed[i] <= '9' {
		i++
	}
	if i == 0 || i == len(trimmed) || (trimmed[i] != ' ' && trimmed[i] != '\t') {
		return 0, false
	}
	if strings.TrimLeft(trimmed[i:], " \t") == "" {
		return 0, false
	}
	n, err := strconv.Atoi(trimmed[:i])
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

func sasLineCount(source string) int {
	if source == "" {
		return 0
	}
	n := strings.Count(source, "\n")
	if strings.HasSuffix(source, "\n") {
		return n
	}
	return n + 1
}

func sasFirstEcho(log string) (string, bool) {
	for line := range strings.SplitSeq(log, "\n") {
		if _, ok := sasEchoLine(line); ok {
			return line, true
		}
	}
	return "", false
}

func sasJumpLine(stored, current, logLine string) (int, sasJumpKind) {
	n, echo := sasEchoLine(logLine)
	if !echo {
		return 0, sasJumpNone
	}
	if stored != current {
		return 0, sasJumpStale
	}
	if n > sasLineCount(stored) {
		return 0, sasJumpNone
	}
	return n, sasJumpReady
}

func (s *scienceState) sasLiveSource(hit sasLogHit) (string, bool) {
	if hit.StepID == "" {
		return hit.Source, true
	}
	flow, index, ok := splitSASStepKey(hit.StepID)
	if !ok || s.sasFlowView.name != flow || index >= len(s.sasFlowView.steps) {
		return "", false
	}
	return s.sasFlowView.steps[index].Code, true
}

func (s *scienceState) openSASLogLine(hit sasLogHit, logLine string) (int, sasJumpKind) {
	current, known := s.sasLiveSource(hit)
	kind := sasJumpStale
	line := 0
	if known {
		line, kind = sasJumpLine(hit.Source, current, logLine)
	}
	v := &s.sasResults
	if kind != sasJumpReady {
		v.clearReveal()
		v.staleJump = kind == sasJumpStale
		return 0, kind
	}
	v.staleJump = false
	v.revealLine = line
	v.revealFlow, v.revealStep, v.revealRun = hit.Flow, hit.StepID, hit.Run
	if hit.index >= 0 && hit.index < len(v.items) {
		v.selected = hit.index
		v.tab = sasSource
	}
	return line, kind
}

func (a *App) openSASLogLine(p *project, hit sasLogHit, logLine string) {
	if p == nil || a.project != p {
		return
	}
	a.performed("sas.log.open", surfaceButton)
	_, kind := p.science.openSASLogLine(hit, logLine)
	if kind == sasJumpStale {
		a.operationRejected("sas_log_open", "stale_source")
		return
	}
	if kind != sasJumpReady {
		return
	}
	a.selectScienceTool(p, itemScienceViewer)
}

func (v *sasResults) askClear(selected []sasLogRef) {
	v.clearPrompt.open = true
	v.clearPrompt.armed = true
	v.clearPrompt.selected = append([]sasLogRef(nil), selected...)
}

func (v *sasResults) dismissClear() {
	v.clearPrompt = sasClearPrompt{}
}

func (v *sasResults) confirmClear(scope sasClearScope) (clearSession bool, ok bool) {
	if !v.clearPrompt.armed {
		return false, false
	}
	switch scope {
	case sasClearSession:
		v.dismissClear()
		return true, true
	case sasClearSelected:
		selected := v.clearPrompt.selected
		v.dismissClear()
		v.removeRefs(selected)
		return false, true
	case sasClearRuns:
		v.dismissClear()
		v.items = nil
		v.selected = 0
		v.pick = 0
		v.marked = nil
		v.logOmitted = false
		v.clearReveal()
		v.staleJump = false
		return false, true
	default:
		return false, false
	}
}

func (v *sasResults) removeRefs(refs []sasLogRef) {
	if len(refs) == 0 || len(v.items) == 0 {
		return
	}
	next := make([]sasSubmission, 0, len(v.items))
	for _, item := range v.items {
		if !sasRefMatches(refs, item) {
			next = append(next, item)
		}
	}
	v.items = next
	selected := v.selected
	if v.selected >= len(v.items) {
		v.selected = 0
	}
	if v.selected != selected {
		v.clearReveal()
	}
	if v.pick >= len(v.items) {
		v.pick = 0
	}
	v.pruneMarked()
}

func sasRefMatches(refs []sasLogRef, item sasSubmission) bool {
	for _, ref := range refs {
		if ref.Run == item.run && ref.StepID == item.stepID && ref.Flow == item.flow {
			return true
		}
	}
	return false
}

func (a *App) sasRunQuery(c ui.C, p *project) {
	s, lang := &p.science, a.language()
	v := &s.sasResults
	if len(v.items) == 0 && s.log == "" && !v.logOmitted {
		return
	}
	matches := v.query(v.flowQuery, v.stepQuery, v.runQuery)
	if len(matches) == 0 {
		v.pick = 0
	} else if v.pick < 0 || v.pick >= len(matches) {
		v.pick = 0
	}
	ui.Scroll(c.Part("runs")).Sideways().Scrollbars().FillWidth().Height(logToolbarHeight).MinContentWidth(560).Shrink(0).Children(func() {
		ui.Row(c).Height(logToolbarHeight).Items(ui.Center).PadX(8).Gap(4).Children(func() {
			flow := i18n.Shared(lang, "desktop.sasResults.runFlow")
			step := i18n.Shared(lang, "desktop.sasResults.runStep")
			run := i18n.Shared(lang, "desktop.sasResults.runNumber")
			ui.TextField(c.Part("flow"), &v.flowQuery, flow, flow).MinWidth(96)
			ui.TextField(c.Part("step"), &v.stepQuery, step, step).MinWidth(96)
			ui.TextField(c.Part("run"), &v.runQuery, run, run).MinWidth(64)
			if len(matches) > 0 {
				ui.Select(c.Part("pick"), &v.pick, indexRange(len(matches)), func(i int) string {
					return matches[i].heading(lang)
				}).MinWidth(140)
			}
			// The history cap is 30 runs, so these checks stay on the existing toolbar scroll.
			// The dropdown still chooses which line to open.
			hits := v.selectedHits()
			if len(matches) > 1 {
				chosen := make(map[sasLogRef]struct{}, len(hits))
				for _, hit := range hits {
					chosen[hit.ref()] = struct{}{}
				}
				for i := range matches {
					hit := matches[i]
					ref := hit.ref()
					_, on := chosen[ref]
					checked := on
					if ui.Checkbox(c.Key(ref.key()+"\x1f"+strconv.Itoa(i)), &checked, hit.heading(lang)).Shrink(0).Changed() {
						picked := ref
						c.After(func() { v.toggleRef(picked) })
					}
				}
			}
			exportLabel := i18n.Shared(lang, "desktop.sasResults.export")
			if _, ok := a.toolIconButton(c.Part("export"), exportLabel, icons.Download, false, len(hits) == 0); ok {
				text := v.exportText(lang, hits)
				c.After(func() { a.exportSASLogs(p, text) })
			}
			echo := ""
			if len(matches) > 0 {
				echo, _ = sasFirstEcho(matches[v.pick].Log)
			}
			openLabel := i18n.Shared(lang, "desktop.sasResults.openLine")
			if _, ok := a.toolIconButton(c.Part("open"), openLabel, icons.Locate, false, echo == ""); ok {
				chosen := matches[v.pick]
				line := echo
				c.After(func() { a.openSASLogLine(p, chosen, line) })
			}
			clearLabel := i18n.Shared(lang, "desktop.sasResults.clearTitle")
			if _, ok := a.toolIconButton(c.Part("scope"), clearLabel, icons.Eraser, false, len(v.items) == 0 && s.log == ""); ok {
				selected := v.selectedRefs()
				c.After(func() { v.askClear(selected) })
			}
		})
	})
}

func (a *App) sasClearPrompt(c ui.C, p *project) {
	v, lang := &p.science.sasResults, a.language()
	if v.clearPrompt.armed && !v.clearPrompt.open {
		v.dismissClear()
	}
	if !v.clearPrompt.open {
		return
	}
	title := i18n.Shared(lang, "desktop.sasResults.clearTitle")
	ui.Modal(c.Part("confirm"), &v.clearPrompt.open, title, ui.ModalSpec{Description: i18n.Shared(lang, "desktop.sasResults.clearWarning"), Width: 440}, func() {
		if ui.Button(c.Part("session"), i18n.Shared(lang, "desktop.sasResults.clearSession")).Clicked() {
			c.After(func() { a.finishSASClear(p, sasClearSession) })
		}
		if ui.Button(c.Part("selected"), i18n.Shared(lang, "desktop.sasResults.clearSelected")).Clicked() {
			c.After(func() { a.finishSASClear(p, sasClearSelected) })
		}
		if ui.Button(c.Part("runs"), i18n.Shared(lang, "desktop.sasResults.clearRuns")).Destructive().Clicked() {
			c.After(func() { a.finishSASClear(p, sasClearRuns) })
		}
	}, func() {
		if ui.Button(c.Part("cancel"), i18n.Shared(lang, "ui.cancel")).Outline().Clicked() {
			v.dismissClear()
		}
	})
}

func (a *App) finishSASClear(p *project, scope sasClearScope) {
	if p == nil || a.project != p {
		return
	}
	session, ok := p.science.sasResults.confirmClear(scope)
	if !ok {
		return
	}
	a.performed("sas.log.clear", surfaceButton)
	if session {
		p.science.panels.log.clear(&p.science.log)
	}
}

func sasLogExportCancelled(err error) bool {
	// log-exempt: 用户取消：关闭保存对话框不修改日志记录。
	return errors.Is(err, app.ErrCanceled) || errors.Is(err, context.Canceled)
}

func writeSASLogFile(path, text string) error {
	data := documentio.Bytes(text)
	limit := int64(len(text))
	if limit < 1 {
		limit = 1
	}
	readLimit := limit
	const readCap int64 = 64<<20 - 1
	if readLimit > readCap {
		readLimit = readCap
	}
	expected, err := documentio.ReadFileLimit(path, readLimit)
	// log-exempt: 预期的缺失：新导出文件还不存在，使用排他创建。
	if errors.Is(err, os.ErrNotExist) {
		return documentio.WriteMissingText(path, data, limit)
	}
	if err != nil {
		return err
	}
	return documentio.WriteGuardedText(path, data, documentio.Bytes(expected), nil, limit)
}

func (a *App) exportSASLogs(p *project, text string) {
	if p == nil || a.project != p || text == "" {
		return
	}
	lang := a.language()
	save := p.science.sasResults.saveLog
	if save == nil {
		save = app.SaveFile
	}
	options := app.SaveFileOptions{
		Title: i18n.Shared(lang, "desktop.sasResults.export"), SuggestedName: i18n.Shared(lang, "desktop.sasResults.logName"), DefaultExtension: "log",
		Filters: []app.FileFilter{{Name: i18n.Shared(lang, "desktop.sasResults.logFile"), Pattern: "*.log"}},
	}
	a.performed("sas.log.export", surfaceButton)
	a.background(p, 0, func(ctx context.Context) func(*App) {
		path, err := save(options)
		if err == nil {
			err = ctx.Err()
		}
		if err == nil && path != "" {
			err = writeSASLogFile(path, text)
		}
		if err != nil && !sasLogExportCancelled(err) {
			a.operationFailedIn(ctx, "sas_log_export", err)
		}
		return func(a *App) {
			if a.project != p {
				return
			}
			// log-exempt: 用户取消：没有选择保存路径时不写文件，日志记录保持原样。
			if sasLogExportCancelled(err) || err == nil && path == "" {
				return
			}
			if err != nil {
				a.notifyError(i18n.SharedFormat(a.language(), "desktop.sasResults.exportFailed", map[string]string{"reason": err.Error()}))
				return
			}
			a.notifySuccess(i18n.Shared(a.language(), "desktop.sasResults.exported"))
		}
	})
}
