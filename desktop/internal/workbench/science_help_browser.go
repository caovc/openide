package workbench

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/editor/rope"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// The session supplies read-only pages, not executable HTML. Keep the list
// state with each page so returning to a long index retains the exact topic,
// filter and scroll offset, even when a newer request failed.
type scienceHelpPage struct {
	indexState  scienceHelpIndex
	document    *datasession.HelpDocument
	query, text string
	topicState  scienceHelpTopicState
}

type scienceHelpBrowser struct {
	*scienceHelpPage
	back, forward []*scienceHelpPage
}

func (a *App) requestScienceHelp(p *project, req datasession.Request) {
	if p == nil || p != a.project || p.science.busy || (req.Op != "help" && req.Op != "search") {
		return
	}
	a.sendScience(p, req)
}

func (s *scienceState) showHelpPage(page *scienceHelpPage) {
	v := &s.panels
	v.docs.scienceHelpPage = page
	v.topic, s.help = page.query, page.text
	v.help.view.Selection.Clear()
	v.help.view.ScrollTo(0)
}

func (s *scienceState) receiveHelp(req datasession.Request, r datasession.Response) {
	docs := &s.panels.docs
	q := req.Query
	if doc := r.Document; doc != nil {
		q = doc.Topic
		if doc.Kind == "topic" && doc.Package != "" && q != "" {
			q = doc.Package + "::" + q
		}
	}
	// The plain-text and structured payloads are limited to 1 and 2 MiB
	// respectively in the R session. Keep a bounded number of intact pages.
	if prev := docs.scienceHelpPage; prev != nil && (prev.query != q || prev.text != r.Help || !sameHelpSource(prev.document, r.Document)) {
		if len(docs.back) >= 16 {
			docs.back = slices.Delete(docs.back, 0, 1)
		}
		docs.back = append(docs.back, prev)
	}
	docs.forward = nil
	s.showHelpPage(&scienceHelpPage{document: r.Document, query: q, text: r.Help})
}

func sameHelpSource(a, b *datasession.HelpDocument) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Kind == b.Kind && a.Package == b.Package && a.Topic == b.Topic
}

func (s *scienceState) navigateHelp(forward bool) {
	docs := &s.panels.docs
	from, to := &docs.back, &docs.forward
	if forward {
		from, to = to, from
	}
	if s.busy || docs.scienceHelpPage == nil || len(*from) == 0 {
		return
	}
	n := len(*from) - 1
	page := (*from)[n]
	*from = slices.Delete(*from, n, n+1)
	*to = append(*to, docs.scienceHelpPage)
	s.showHelpPage(page)
}

func (a *App) scienceHelp(c ui.C, p *project) {
	box := ui.Container(c.Part("browser")).Fill().MinWidth(0).MinHeight(0).Children(func() {
		a.scienceHelpContent(c, p)
	})
	// The same chord opens editor find when the caret is in a file. Here it
	// only starts the topic's own find, and only while this pane has focus.
	if a.elementShortcut(box, "editor.find") {
		c.After(func() { a.scienceHelpEditorFind(p) })
	}
}

func (a *App) scienceHelpEditorFind(p *project) {
	if a.project != p {
		return
	}
	page := p.science.panels.docs.scienceHelpPage
	if page == nil || page.document == nil || page.document.Kind != "topic" {
		return
	}
	page.topicState.scienceHelpEditorOpenFind()
}

func (a *App) scienceHelpContent(c ui.C, p *project) {
	s, lang := &p.science, a.language()
	v := &s.panels
	docs := &v.docs
	nav := func() {
		if _, clicked := a.toolIconButton(c.Part("back"), i18n.Shared(lang, "desktop.science.panels.back"), icons.ChevronLeft, false, s.busy || len(docs.back) == 0); clicked {
			c.After(func() { s.navigateHelp(false) })
		}
		if _, clicked := a.toolIconButton(c.Part("forward"), i18n.Shared(lang, "desktop.science.docs.forward"), icons.ChevronRight, false, s.busy || len(docs.forward) == 0); clicked {
			c.After(func() { s.navigateHelp(true) })
		}
	}
	narrow := !c.AtLeast(ui.Width(220))
	if narrow {
		ui.Row(c.Part("navigation")).FillWidth().Height(shellHideSize + 2).Gap(3).PadX(6).Items(ui.Center).Shrink(0).Children(nav)
	}
	ui.Row(c.Part("help-search")).FillWidth().Height(logToolbarHeight).Items(ui.Center).Gap(4).PadX(6).Shrink(0).Children(func() {
		if !narrow {
			nav()
		}
		label := i18n.Shared(lang, "desktop.science.panels.topic")
		field := ui.TextField(c.Part("topic"), &v.topic, label, label).Tooltip(label).Grow(1).Basis(0).MinWidth(0)
		query := strings.TrimSpace(v.topic)
		disabled := query == "" || s.busy
		lookup := i18n.Shared(lang, "desktop.science.panels.lookup")
		_, open := a.toolIconButton(c.Part("lookup"), lookup, icons.BookOpen, false, disabled)
		if open || field.Submitted() && !disabled {
			c.After(func() { a.requestScienceHelp(p, datasession.Request{Op: "help", Query: query}) })
		}
		if _, clicked := a.toolIconButton(c.Part("search"), i18n.Shared(lang, "desktop.science.panels.search"), icons.Search, false, disabled); clicked {
			c.After(func() { a.requestScienceHelp(p, datasession.Request{Op: "search", Query: query}) })
		}
	})
	ui.Divider(c)
	if page := docs.scienceHelpPage; page != nil && page.document != nil {
		switch page.document.Kind {
		case "topic":
			a.scienceHelpTopic(c, p, page.document)
			return
		case "search", "package":
			a.scienceHelpIndex(c, p, page.document, page.text, &page.indexState)
			return
		}
	}
	a.scienceOutput(c, p, &v.help, s.help, "", i18n.Shared(lang, "desktop.science.help"), i18n.Shared(lang, "desktop.science.panels.emptyHelp"))
}

// F1 reads the name at the caret and uses the existing help request. The
// package travels in Name so a triple colon is not left as a leading colon
// by the session's "::" split. Rd text still comes back from that request.
func (a *App) scienceHelpEditorKey(p *project, event gfx.KeyEvent) bool {
	s, v := &p.science, &p.science.panels
	if p.scienceProfile() != &integrations.R || s.active() != &integrations.R {
		return false
	}
	if !event.Target.IsZero() && event.Target == v.fieldID {
		// The console editor stores rune offsets. Lookup needs bytes, and
		// must never inspect a password or a readline/history prompt.
		e := v.editor
		if e == nil || e.CompositionActive() || v.search.open || v.console.find.open ||
			(s.live != nil && s.live.input != nil) || !a.chrome.isOpen(catalogIndex[itemScience]) || a.root.Overlay() {
			return false
		}
		req, ok := scienceHelpEditorRequest(rope.FromString(e.String()), e.ByteOffset(e.Caret()))
		if !ok {
			return false
		}
		v.suggestions.close()
		return a.lookupScienceHelpAtCaret(p, req)
	}
	d := a.selectedEditorDocument()
	if scienceSource(p, d) != &integrations.R || !d.view.Owns(event.Target) || d.view.IsComposing() {
		return false
	}
	_, caret := d.view.SelectionOffsets()
	req, ok := scienceHelpEditorRequest(d.view.TextSnapshot(), caret)
	if !ok {
		return false
	}
	return a.lookupScienceHelpAtCaret(p, req)
}

func (a *App) lookupScienceHelpAtCaret(p *project, req datasession.Request) bool {
	if p.science.busy || p.science.workspaceFile != nil {
		a.notify(i18n.Shared(a.language(), "desktop.science.busy"))
		return true
	}
	p.science.panels.topic = scienceHelpEditorLabel(req.Name, req.Query)
	a.selectScienceTool(p, itemScienceHelp)
	a.requestScienceHelp(p, req)
	return true
}

func scienceHelpEditorLabel(pkg, topic string) string {
	if pkg == "" {
		return topic
	}
	return pkg + "::" + topic
}

func scienceHelpEditorRequest(text rope.Rope, caret int) (datasession.Request, bool) {
	// Unqualified names stay a single help request. A name defined by several
	// packages is listed only when the session publishes that index.
	pkg, topic, ok := scienceHelpEditorTarget(text, caret)
	if !ok {
		return datasession.Request{}, false
	}
	return datasession.Request{Op: "help", Name: pkg, Query: topic}, true
}

// Only the bytes around the caret are read. A token cut by that window is
// not a help name.
const scienceHelpEditorWindow = 512

func scienceHelpEditorTarget(text rope.Rope, caret int) (pkg, topic string, ok bool) {
	n := text.Len()
	if caret < 0 || caret > n {
		return "", "", false
	}
	line := text.LineOf(caret)
	start, end := text.LineStart(line), text.LineEnd(line)
	if caret > end {
		caret = end
	}
	lo := max(start, caret-scienceHelpEditorWindow)
	hi := min(end, caret+scienceHelpEditorWindow)
	if lo >= hi {
		return "", "", false
	}
	// Substring's bool says whether the bytes were copied out of one leaf.
	// A short line stays in the leaf and still has to be read.
	chunk, _ := text.Substring(lo, hi)
	pkg, topic, ok = scienceHelpEditorSymbol(chunk, caret-lo, lo == start, hi == end)
	if !ok || len(topic) > 512 || strings.ContainsAny(pkg+topic, "\x00\r\n") {
		return "", "", false
	}
	return pkg, topic, true
}

type scienceHelpEditorAtom struct {
	kind     byte
	from, to int
	text     string
}

const (
	scienceHelpEditorName byte = iota + 1
	scienceHelpEditorQuote
	scienceHelpEditorOperator
	scienceHelpEditorSeparator
)

func scienceHelpEditorSymbol(line string, i int, fullLeft, fullRight bool) (string, string, bool) {
	if i < 0 || i > len(line) {
		return "", "", false
	}
	atoms := scienceHelpEditorAtoms(line)
	idx, ok := scienceHelpEditorPick(atoms, i)
	if !ok {
		return "", "", false
	}
	return scienceHelpEditorResolve(atoms, idx, len(line), fullLeft, fullRight)
}

func scienceHelpEditorPick(atoms []scienceHelpEditorAtom, i int) (int, bool) {
	for idx := range atoms {
		if atoms[idx].from <= i && i < atoms[idx].to {
			return idx, true
		}
	}
	found := -1
	for idx := range atoms {
		if atoms[idx].to == i {
			found = idx
		}
	}
	if found >= 0 {
		return found, true
	}
	return 0, false
}

func scienceHelpEditorResolve(atoms []scienceHelpEditorAtom, idx, n int, fullLeft, fullRight bool) (string, string, bool) {
	atom := atoms[idx]
	if scienceHelpEditorCut(atom, n, fullLeft, fullRight) {
		return "", "", false
	}
	switch atom.kind {
	case scienceHelpEditorSeparator:
		if idx == 0 || idx+1 >= len(atoms) {
			return "", "", false
		}
		left, right := atoms[idx-1], atoms[idx+1]
		if left.kind != scienceHelpEditorName || left.to != atom.from || right.from != atom.to ||
			!scienceHelpEditorPackage(left.text) || scienceHelpEditorCut(left, n, fullLeft, fullRight) ||
			scienceHelpEditorCut(right, n, fullLeft, fullRight) {
			return "", "", false
		}
		return left.text, scienceHelpEditorTopicText(atoms, idx+1), true
	case scienceHelpEditorOperator:
		if (atom.text == "<-" || atom.text == "<<-") && idx > 0 {
			prev := atoms[idx-1]
			if prev.kind == scienceHelpEditorName && prev.to == atom.from && !scienceHelpEditorCut(prev, n, fullLeft, fullRight) {
				if pkg, ok := scienceHelpEditorQualifier(atoms, idx-1, n, fullLeft, fullRight); ok {
					return pkg, prev.text + atom.text, true
				}
				return "", prev.text + atom.text, true
			}
		}
		if pkg, ok := scienceHelpEditorQualifier(atoms, idx, n, fullLeft, fullRight); ok {
			return pkg, atom.text, true
		}
		return "", atom.text, atom.text != ""
	default:
		if pkg, ok := scienceHelpEditorQualifier(atoms, idx, n, fullLeft, fullRight); ok {
			return pkg, atom.text, atom.text != ""
		}
		if idx+2 < len(atoms) && atom.kind == scienceHelpEditorName && scienceHelpEditorPackage(atom.text) {
			sep, right := atoms[idx+1], atoms[idx+2]
			if sep.kind == scienceHelpEditorSeparator && sep.from == atom.to && right.from == sep.to &&
				!scienceHelpEditorCut(right, n, fullLeft, fullRight) {
				return atom.text, scienceHelpEditorTopicText(atoms, idx+2), true
			}
		}
		return "", atom.text, atom.text != ""
	}
}

func scienceHelpEditorCut(atom scienceHelpEditorAtom, n int, fullLeft, fullRight bool) bool {
	return !fullLeft && atom.from == 0 || !fullRight && atom.to == n
}

func scienceHelpEditorQualifier(atoms []scienceHelpEditorAtom, idx, n int, fullLeft, fullRight bool) (string, bool) {
	if idx < 2 {
		return "", false
	}
	sep, pkg := atoms[idx-1], atoms[idx-2]
	cur := atoms[idx]
	if sep.kind != scienceHelpEditorSeparator || pkg.kind != scienceHelpEditorName ||
		sep.to != cur.from || pkg.to != sep.from || !scienceHelpEditorPackage(pkg.text) ||
		scienceHelpEditorCut(pkg, n, fullLeft, fullRight) {
		return "", false
	}
	return pkg.text, true
}

func scienceHelpEditorTopicText(atoms []scienceHelpEditorAtom, idx int) string {
	atom := atoms[idx]
	if atom.kind == scienceHelpEditorName && idx+1 < len(atoms) {
		next := atoms[idx+1]
		if (next.text == "<-" || next.text == "<<-") && next.from == atom.to {
			return atom.text + next.text
		}
	}
	return atom.text
}

func scienceHelpEditorPackage(name string) bool {
	if name == "" || len(name) > 256 || strings.HasSuffix(name, ".") {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z':
		case i > 0 && (c >= '0' && c <= '9' || c == '.'):
		default:
			return false
		}
	}
	return true
}

func scienceHelpEditorAtoms(line string) []scienceHelpEditorAtom {
	var out []scienceHelpEditorAtom
	for i := 0; i < len(line); {
		if line[i] == ' ' || line[i] == '\t' || line[i] == '\r' {
			i++
			continue
		}
		if line[i] == '`' {
			text, next, ok := scienceHelpEditorReadQuote(line, i)
			if !ok {
				i++
				continue
			}
			out = append(out, scienceHelpEditorAtom{kind: scienceHelpEditorQuote, from: i, to: next, text: text})
			i = next
			continue
		}
		if r, size := utf8.DecodeRuneInString(line[i:]); scienceHelpEditorNameRune(r) {
			from := i
			i += size
			for i < len(line) {
				r, size = utf8.DecodeRuneInString(line[i:])
				if !scienceHelpEditorNameRune(r) {
					break
				}
				i += size
			}
			text := line[from:i]
			if scienceHelpEditorNameStart(text) {
				out = append(out, scienceHelpEditorAtom{kind: scienceHelpEditorName, from: from, to: i, text: text})
			}
			continue
		}
		if text, next, sep, ok := scienceHelpEditorReadOperator(line, i); ok {
			kind := byte(scienceHelpEditorOperator)
			if sep {
				kind = scienceHelpEditorSeparator
			}
			out = append(out, scienceHelpEditorAtom{kind: kind, from: i, to: next, text: text})
			i = next
			continue
		}
		_, size := utf8.DecodeRuneInString(line[i:])
		if size < 1 {
			size = 1
		}
		i += size
	}
	return out
}

func scienceHelpEditorNameRune(r rune) bool {
	return r == '.' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

func scienceHelpEditorNameStart(text string) bool {
	r, size := utf8.DecodeRuneInString(text)
	if r == '.' {
		if size >= len(text) {
			return true
		}
		next, _ := utf8.DecodeRuneInString(text[size:])
		return !unicode.IsDigit(next)
	}
	return unicode.IsLetter(r)
}

func scienceHelpEditorReadQuote(line string, i int) (text string, next int, ok bool) {
	var b strings.Builder
	for j := i + 1; j < len(line); {
		if line[j] != '`' {
			b.WriteByte(line[j])
			j++
			continue
		}
		if j+1 < len(line) && line[j+1] == '`' {
			b.WriteByte('`')
			j += 2
			continue
		}
		if b.Len() == 0 {
			return "", j + 1, false
		}
		return b.String(), j + 1, true
	}
	return "", 0, false
}

func scienceHelpEditorReadOperator(line string, i int) (text string, next int, separator, ok bool) {
	if line[i] == '%' {
		if end := strings.IndexByte(line[i+1:], '%'); end >= 0 {
			body := line[i+1 : i+1+end]
			if !strings.ContainsAny(body, " \t\r") {
				next = i + end + 2
				return line[i:next], next, false, true
			}
		}
		return "%", i + 1, false, true
	}
	if line[i] == ':' {
		n := 1
		for i+n < len(line) && line[i+n] == ':' {
			n++
		}
		take := 1
		switch {
		case n == 2 || n == 4:
			take, separator = 2, true
		case n >= 3:
			take, separator = 3, true
		}
		return line[i : i+take], i + take, separator, true
	}
	for _, op := range []string{"[[<-", "[<-", "<<-", "<=", ">=", "==", "!=", "&&", "||", "<-", "[[", "[", "$<-", "@<-"} {
		if strings.HasPrefix(line[i:], op) {
			return op, i + len(op), false, true
		}
	}
	if strings.ContainsRune("+-*/^!~=@$<>&|?", rune(line[i])) {
		return line[i : i+1], i + 1, false, true
	}
	return "", 0, false, false
}
