package workbench

import (
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

// Documentation comes from installed packages. Its Examples section is plain
// text, never a command. Only an explicit button press may edit a draft.
type scienceHelpExample struct {
	page       *scienceHelpPage
	doc        *datasession.HelpDocument
	client     *datasession.Client
	generation uint64
	index      int
	code       string
}

func (a *App) helpExampleTarget(p *project, index int) (scienceHelpExample, bool) {
	if p == nil || p != a.project || p.standalone || p.remote != nil || a.closingProject || p.scienceProfile() != &integrations.R {
		return scienceHelpExample{}, false
	}
	s := &p.science
	v := &s.panels
	page := v.docs.scienceHelpPage
	if s.active() != &integrations.R || page == nil || page.document == nil || page.document != page.topicState.document || index < 0 || index >= len(page.document.Sections) {
		return scienceHelpExample{}, false
	}
	section := page.document.Sections[index]
	if section.Kind != "examples" || strings.TrimSpace(section.Text) == "" {
		return scienceHelpExample{}, false
	}
	example := scienceHelpExample{page: page, doc: page.document, client: s.client, generation: s.rGeneration, index: index, code: strings.TrimRight(section.Text, "\r\n")}
	editor := v.prompt.GetEditor()
	return example, !s.busy && s.debugging == nil && s.debugRerun == nil && s.workspaceFile == nil && (s.live == nil || s.live.input == nil) && (editor == nil || !editor.CompositionActive() && editor.SelectionCount() == 1)
}

func (a *App) helpExampleButton(c ui.C, p *project, index int) {
	example, enabled := a.helpExampleTarget(p, index)
	// Back/forward and a new topic can put a different example under a held
	// pointer. Use an opaque widget key rather than the document or draft.
	last := ui.State[struct {
		target   scienceHelpExample
		enabled  bool
		revision int
	}](c, "revision")
	if last.target != example || last.enabled != enabled {
		last.target, last.enabled = example, enabled
		last.revision++
	}
	label := i18n.Shared(a.language(), "desktop.science.helpTopic.appendExample")
	if _, clicked := a.toolIconButton(c.KeyInt(last.revision), label, icons.TextCursorInput, false, !enabled); clicked {
		c.After(func() { a.appendHelpExample(p, example) })
	}
}

// Rd2txt marks \dontrun blocks with comments, but the code between
// the markers is still live R. Protect only the draft copy. A single-line
// "## Not run: ..." is already a comment and must not hide the next line.
func helpDraftExample(code string) string {
	if !strings.Contains(code, "## Not run:") {
		return code
	}
	lines := strings.Split(code, "\n")
	depth := 0
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch trimmed {
		case "## Not run:":
			depth++
		case "## End(Not run)":
			if depth > 0 {
				depth--
			}
		default:
			if depth > 0 && trimmed != "" && !strings.HasPrefix(trimmed, "#") {
				lines[i] = "# " + line
			}
		}
	}
	return strings.Join(lines, "\n")
}

func (a *App) appendHelpExample(p *project, example scienceHelpExample) {
	if current, ok := a.helpExampleTarget(p, example.index); !ok || current != example {
		return
	}
	v := &p.science.panels
	draft := v.prompt.Text()
	if v.depth != 0 {
		// Up/Down temporarily shows history in place of the user's draft.
		draft = v.draft
	}
	prefix := ""
	if draft != "" {
		if !strings.HasSuffix(draft, "\n") {
			prefix = "\n\n"
		} else if !strings.HasSuffix(draft, "\n\n") {
			prefix = "\n"
		}
	}
	code := helpDraftExample(example.code)
	if len(draft)+len(prefix)+len(code) > scienceCodeLimit {
		a.notify(i18n.Shared(a.language(), "desktop.science.tooLarge"))
		return
	}
	if v.prompt.GetEditor() == nil {
		v.prompt.SetText("")
	}
	if v.depth != 0 {
		v.recall(0)
	}
	editor := v.prompt.GetEditor()
	end := editor.RuneCount()
	// Append as one undoable edit, even with a multi-line selection in the draft.
	editor.ReplaceRange(text.Range{Start: end, End: end}, prefix+code)
	v.suggestions.close()
	v.search.open = false
	a.performed("science.help.appendExample", surfaceButton)
	a.selectScienceTool(p, itemScience)
}
