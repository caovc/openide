package workbench

import (
	"sort"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// Store cumulative counts per matching row, not a pointer for every hit in
// a large example. The document and its section anchors remain unchanged.
type scienceHelpTopicFind struct {
	visible, focus         bool
	field                  ui.Field
	query, count           string
	language               i18n.Language
	matches                []scienceHelpTopicMatch
	current, active, total int
	origin                 int
	saved                  bool
}

type scienceHelpTopicMatch struct {
	row, through int
}

func (f *scienceHelpTopicFind) close() {
	f.visible, f.focus = false, false
	f.field.SetText("")
	f.query, f.count, f.matches = "", "", nil
	f.current, f.total, f.active = 0, 0, -1
	f.origin, f.saved = 0, false
}

// Remember the row that was on screen before matches moved it. Esc, the close
// button and the find toggle all return there.
func (v *scienceHelpTopicState) scienceHelpEditorOpenFind() {
	if !v.find.visible {
		first, _ := v.list.Visible()
		if first < 0 {
			first = 0
		}
		if !v.find.saved {
			v.find.origin, v.find.saved = first, true
		}
		v.find.visible = true
	}
	v.find.focus = true
}

func (v *scienceHelpTopicState) scienceHelpEditorDismissFind() {
	row, saved := v.find.origin, v.find.saved
	v.find.close()
	if saved {
		// Visible().First includes rows laid out above the viewport. ScrollTo
		// puts its row at the top, so restoring First itself stops short.
		v.list.ScrollTo(scienceHelpTopicScrollRow(row), ui.ListStart)
	}
}

// scienceHelpTopicScrollRow is the row ScrollTo aligns with the top so that
// Visible reports first again. A Viva list lays out two rows above the viewport.
func scienceHelpTopicScrollRow(first int) int {
	const laidOutAbove = 2
	if first <= 0 {
		return 0
	}
	return first + laidOutAbove
}

func (v *scienceHelpTopicState) search(lang i18n.Language) {
	f := &v.find
	query := strings.TrimSpace(f.field.Text())
	if query == f.query && lang == f.language {
		return
	}
	f.query, f.language = query, lang
	f.current, f.total, f.active = 0, 0, -1
	f.count, f.matches = "", f.matches[:0]
	if query == "" {
		return
	}
	needle := strings.ToLower(query)
	for i := range v.rows {
		before := f.total
		for _, s := range v.rowText(i, lang) {
			if s != "" {
				f.total += strings.Count(strings.ToLower(s), needle)
			}
		}
		if f.total > before {
			f.matches = append(f.matches, scienceHelpTopicMatch{row: i, through: f.total})
		}
	}
	if f.total == 0 {
		f.count = i18n.Shared(lang, "desktop.science.helpTopic.noMatch")
		return
	}
	v.moveMatch(0)
}

func (v *scienceHelpTopicState) moveMatch(delta int) {
	f := &v.find
	if f.total == 0 {
		return
	}
	f.current = (f.current + delta + f.total) % f.total
	i := sort.Search(len(f.matches), func(i int) bool { return f.matches[i].through > f.current })
	f.active = f.matches[i].row
	f.count = i18n.SharedFormat(f.language, "desktop.science.helpTopic.matchCount", map[string]string{"current": strconv.Itoa(f.current + 1), "total": strconv.Itoa(f.total)})
	v.list.ScrollTo(f.active, ui.ListStart)
}

func (v *scienceHelpTopicState) findKey(event gfx.KeyEvent) gfx.EventResult {
	if editor := v.find.field.GetEditor(); event.Release || !v.find.visible || editor != nil && editor.CompositionActive() {
		return gfx.EventResult{}
	}
	switch {
	case event.Key == gfx.KeyEscape && event.Modifiers == 0:
		v.scienceHelpEditorDismissFind()
	case event.Key == gfx.KeyEnter && event.Modifiers == ui.Shift, event.Key == gfx.KeyUp && event.Modifiers == 0:
		v.moveMatch(-1)
	case (event.Key == gfx.KeyEnter || event.Key == gfx.KeyDown) && event.Modifiers == 0:
		v.moveMatch(1)
	default:
		return gfx.EventResult{}
	}
	return gfx.EventResult{Handled: true, Repaint: true}
}

func (a *App) scienceHelpTopicFindBar(c ui.C, v *scienceHelpTopicState) {
	f, lang := &v.find, a.language()
	id := ui.ID(c.Part("find-input"))
	input := func() {
		label := i18n.Shared(lang, "desktop.science.helpTopic.findText")
		ui.TextField(c, &f.field, label, label, ui.WithID(id)).Tooltip(label).Grow(1).Basis(0).MinWidth(0).OnKey(v.findKey)
		if f.focus {
			c.Canvas().RequestFocusOnce(id)
			f.focus = false
		}
		v.search(lang)
	}
	buttons := func() {
		if f.count != "" {
			color := a.colors.Subtle
			if f.total == 0 {
				color = a.colors.Warning
			}
			ui.Text(c, f.count).FontSize(a.theme.Metrics.FontSizeS).Color(color).MinWidth(0).MaxWidth(92).Shrink(1).Ellipsis().EllipsisTooltip(true)
		}
		if _, clicked := a.toolIconButton(c.Part("previous"), i18n.Shared(lang, "desktop.science.helpTopic.previous"), icons.ChevronUp, false, f.total == 0); clicked {
			v.moveMatch(-1)
			c.Canvas().RequestFocusOnce(id)
		}
		if _, clicked := a.toolIconButton(c.Part("next"), i18n.Shared(lang, "desktop.science.helpTopic.next"), icons.ChevronDown, false, f.total == 0); clicked {
			v.moveMatch(1)
			c.Canvas().RequestFocusOnce(id)
		}
		if _, clicked := a.toolIconButton(c.Part("close"), i18n.Shared(lang, "desktop.science.helpTopic.closeFind"), icons.X, false, false); clicked {
			v.scienceHelpEditorDismissFind()
		}
	}
	line := func() ui.Box {
		return ui.Row(c).FillWidth().Height(logToolbarHeight).Shrink(0).PadX(6).Gap(3).Items(ui.Center)
	}
	if c.AtLeast(ui.Width(280)) {
		line().Children(func() { input(); buttons() })
	} else {
		line().Children(input)
		line().Height(shellHideSize + 2).Justify(ui.End).Children(buttons)
	}
}

type scienceTopicHighlight struct {
	query string
	tint  gfx.Color
}

func (mark scienceTopicHighlight) wrap(c ui.C, text string) ui.Box {
	return ui.Wrap(c, text).Highlight(mark.query, mark.tint)
}
