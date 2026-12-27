package workbench

import (
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/ui"
)

// One independent list per help document. Section anchors point to rows,
// so wrapping changes no target and a large argument list stays virtual.
type scienceHelpTopicState struct {
	readOffset float32
	document   *datasession.HelpDocument
	list       ui.ListState
	rows       []scienceHelpTopicRow
	sections   []int
	menu       bool
	find       scienceHelpTopicFind
}

// Exclude title text suppressed by the renderer. Each line of the navigation
// menu is already represented by its section heading in the document.
func (v *scienceHelpTopicState) rowText(index int, lang i18n.Language) (text [3]string) {
	r, doc := v.rows[index], v.document
	switch r.kind {
	case helpTopicHeading:
		if doc.Topic != doc.Title {
			text[0] = doc.Topic
		}
		text[1] = doc.Title
		if len(doc.Sections) == 0 || doc.Description != doc.Sections[0].Text {
			text[2] = doc.Description
		}
	case helpTopicSection:
		text[0], text[1] = v.heading(lang, index), r.body
	case helpTopicContinuation:
		text[1] = r.body
	case helpTopicItem:
		item := doc.Sections[r.index].Items[r.item]
		text[0], text[1] = item.Name, item.Text
	case helpTopicRelated:
		text[0] = v.heading(lang, index)
	case helpTopicLink:
		link := doc.Links[r.index]
		text[0] = scienceHelpTopicReference(link)
		if link.Title != link.Topic && link.Title != text[0] {
			text[1] = link.Title
		}
	}
	return text
}

type scienceHelpTopicRow struct {
	kind        scienceHelpRowKind
	index, item int
	body        string
}

type scienceHelpRowKind uint8

const (
	helpTopicHeading scienceHelpRowKind = iota
	helpTopicSection
	helpTopicContinuation
	helpTopicItem
	helpTopicRelated
	helpTopicLink
)

func (v *scienceHelpTopicState) prepare(doc *datasession.HelpDocument) {
	if v.document == doc {
		return
	}
	*v = scienceHelpTopicState{document: doc}
	v.rows = append(v.rows, scienceHelpTopicRow{kind: helpTopicHeading})
	for i, s := range doc.Sections {
		if strings.TrimSpace(s.Text) == "" && len(s.Items) == 0 {
			continue
		}
		v.sections = append(v.sections, len(v.rows))
		v.appendSection(i, s.Text)
		for k := range s.Items {
			v.rows = append(v.rows, scienceHelpTopicRow{kind: helpTopicItem, index: i, item: k})
		}
	}
	related := false
	for i, link := range doc.Links {
		if strings.TrimSpace(link.Topic) == "" {
			continue
		}
		if !related {
			v.sections = append(v.sections, len(v.rows))
			v.rows = append(v.rows, scienceHelpTopicRow{kind: helpTopicRelated})
			related = true
		}
		v.rows = append(v.rows, scienceHelpTopicRow{kind: helpTopicLink, index: i})
	}
	v.list.ScrollTo(0, ui.ListStart)
}

// Rd2txt emits logical lines. A single Examples section can be hundreds of
// lines long, so give its later lines their own scroll targets. Slices share
// the source string and Copy still uses the entire original section.
func (v *scienceHelpTopicState) appendSection(index int, body string) {
	body = strings.TrimRight(body, "\r\n")
	kind := helpTopicSection
	split := strings.Count(body, "\n") >= 5
	for {
		end := len(body)
		if split && len(v.rows) < 8192 {
			offset := 0
			for line := 0; line < 3; line++ {
				breakAt := strings.IndexByte(body[offset:], '\n')
				if breakAt < 0 {
					break
				}
				offset += breakAt + 1
				if line == 2 {
					end = offset - 1
				}
			}
		}
		v.rows = append(v.rows, scienceHelpTopicRow{kind: kind, index: index, body: body[:end]})
		if end == len(body) {
			return
		}
		body, kind = body[end+1:], helpTopicContinuation
	}
}

func (v *scienceHelpTopicState) heading(lang i18n.Language, row int) string {
	r := v.rows[row]
	if r.kind == helpTopicRelated {
		return i18n.Shared(lang, "desktop.science.helpTopic.related")
	}
	return scienceHelpSectionName(lang, v.document.Sections[r.index])
}

// Translate the usual Rd headings while preserving package-specific section
// titles and the text of the document in the language supplied by R.
func scienceHelpSectionName(lang i18n.Language, s datasession.HelpSection) string {
	name := strings.TrimSpace(s.Title)
	kind := strings.ToLower(strings.TrimSpace(s.Kind))
	if name != "" && !strings.EqualFold(strings.ReplaceAll(name, " ", ""), kind) {
		return name
	}
	switch kind {
	case "description":
		return i18n.Shared(lang, "desktop.science.helpTopic.description")
	case "usage":
		return i18n.Shared(lang, "desktop.science.helpTopic.usage")
	case "arguments":
		return i18n.Shared(lang, "desktop.science.helpTopic.arguments")
	case "details":
		return i18n.Shared(lang, "desktop.science.helpTopic.details")
	case "value":
		return i18n.Shared(lang, "desktop.science.helpTopic.value")
	case "examples":
		return i18n.Shared(lang, "desktop.science.helpTopic.examples")
	case "seealso":
		return i18n.Shared(lang, "desktop.science.helpTopic.seealso")
	case "references":
		return i18n.Shared(lang, "desktop.science.helpTopic.references")
	case "author":
		return i18n.Shared(lang, "desktop.science.helpTopic.author")
	case "note":
		return i18n.Shared(lang, "desktop.science.helpTopic.note")
	case "format":
		return i18n.Shared(lang, "desktop.science.helpTopic.format")
	case "source":
		return i18n.Shared(lang, "desktop.science.helpTopic.source")
	}
	if name != "" {
		return name
	}
	if kind != "" {
		return s.Kind
	}
	return i18n.Shared(lang, "desktop.science.helpTopic.details")
}

func scienceHelpTopicReference(link datasession.HelpLink) string {
	if link.Package == "" {
		return link.Topic
	}
	return link.Package + "::" + link.Topic
}

// Only structured links request documentation. Untrusted body text, comments,
// examples, and link captions are always inert.
func (a *App) scienceHelpTopicNavigate(p *project, v *scienceHelpTopicState, doc *datasession.HelpDocument, pkg, topic string) {
	if a.project != p || p.science.busy || p.science.panels.docs.scienceHelpPage == nil ||
		&p.science.panels.docs.topicState != v || v.document != doc || (pkg == "" && topic == "") ||
		strings.ContainsAny(pkg+topic, "\x00\r\n") {
		return
	}
	a.requestScienceHelp(p, datasession.Request{Op: "help", Name: pkg, Query: topic})
}
