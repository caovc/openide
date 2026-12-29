package workbench

import (
	"strconv"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// While this page is open the outer picker and its selection are frozen.
// The text is edited by an ordinary field. Opening the page never reads
// the system clipboard, calls the session or checks whether IDs exist.
type queryPasteDraft struct {
	open, literal  bool
	input          ui.Field
	checked        string
	checkedLiteral bool
	result         queryPasteResult
}

func (p *queryPasteDraft) check(lang i18n.Language, col datasession.Column, sas bool, selected []string) {
	// Keep the preview on the last committed batch while the IME is
	// composing a candidate. The Add button is disabled for this period.
	if p.input.GetEditor().CompositionActive() {
		return
	}
	text := p.input.Text()
	if p.checked == text && p.checkedLiteral == p.literal {
		return
	}
	p.checked, p.checkedLiteral = text, p.literal
	p.result = parseQueryPaste(lang, col, sas, p.literal, selected, text)
}

func (r queryPasteResult) status(lang i18n.Language, selected int) string {
	line := strconv.Itoa(r.line)
	switch r.issue {
	case queryPasteLarge:
		return i18n.SharedFormat(lang, "desktop.scienceQuery.paste.large", map[string]string{"size": strconv.Itoa(queryPasteBytes >> 10)})
	case queryPasteColumns:
		return i18n.SharedFormat(lang, "desktop.scienceQuery.paste.columns", map[string]string{"line": line})
	case queryPasteBlank:
		return i18n.SharedFormat(lang, "desktop.scienceQuery.paste.blank", map[string]string{"line": line})
	case queryPasteInvalid:
		return i18n.SharedFormat(lang, "desktop.scienceQuery.paste.invalid", map[string]string{"line": line})
	case queryPasteType:
		return i18n.SharedFormat(lang, "desktop.scienceQuery.paste.type", map[string]string{"line": line})
	case queryPasteLimit:
		return i18n.SharedFormat(lang, "desktop.scienceQuery.paste.limit", map[string]string{"line": line, "limit": strconv.Itoa(queryMaxValues)})
	}
	return i18n.SharedFormat(lang, "desktop.scienceQuery.paste.summary", map[string]string{
		"added": strconv.Itoa(len(r.additions)), "duplicates": strconv.Itoa(r.duplicates),
		"total": strconv.Itoa(selected + len(r.additions)), "limit": strconv.Itoa(queryMaxValues)})
}

func (a *App) queryPastePage(c ui.C, v *scienceQueryValues, column string, col datasession.Column, sas bool) {
	p, lang := v.paste, a.language()
	title := i18n.Shared(lang, "desktop.scienceQuery.paste.title")
	add, cancel := false, false
	ui.Modal(c, &p.open, title, scienceQuerySize(), func() {
		ui.Column(c.Part("paste-body")).Fill().Gap(8).Children(func() {
			ui.Text(c, column).Bold().FillWidth().Shrink(0).Ellipsis().EllipsisTooltip(true)
			hint := i18n.Shared(lang, "desktop.scienceQuery.paste.hint")
			if sas {
				hint = i18n.Shared(lang, "desktop.scienceQuery.paste.sas")
			} else if col.Type == "haven_labelled" {
				hint = i18n.Shared(lang, "desktop.scienceQuery.paste.labelled")
			}
			ui.Paragraph(c, hint, 4).FillWidth().Shrink(0).Color(a.colors.Subtle).EllipsisTooltip(true)
			label := i18n.Shared(lang, "desktop.scienceQuery.paste.input")
			ui.TextArea(c.Part("values"), &p.input, label, label).FillWidth().Grow(1).MinHeight(0).AutoFocus()
			ui.Checkbox(c.Part("literal"), &p.literal, i18n.Shared(lang, "desktop.scienceQuery.paste.literal")).Changed()
			p.check(lang, col, sas, v.selected)
			status, color := p.result.status(lang, len(v.selected)), a.colors.Subtle
			if p.result.issue != queryPasteOK {
				color = a.theme.Danger
			}
			ui.Paragraph(c, status, 3).FillWidth().Shrink(0).Color(color).EllipsisTooltip(true).
				HitWith(ui.ID(c.Part("status")), status, gfx.HitOptions{Role: gfx.RoleStatus, SkipFocus: true, Live: gfx.LivePolite})
		})
	}, func() {
		ui.Spacer(c)
		cancel = ui.Button(c.Part("cancel"), i18n.Shared(lang, "ui.cancel")).Outline().Clicked()
		// Focus can return to the input while Add is held. Only accept a
		// release on the same committed preview, including its quoting mode.
		enabled := !p.input.GetEditor().CompositionActive() && p.result.issue == queryPasteOK && len(p.result.additions) > 0
		hit := actionTargetID(c, "paste-add", struct {
			draft            *queryPasteDraft
			text             string
			literal, enabled bool
		}{p, p.checked, p.checkedLiteral, enabled})
		label := i18n.Shared(lang, "desktop.scienceQuery.paste.add")
		add = ui.Button(c.Part("add"), label).Hit(hit, label).Disabled(!enabled).Clicked()
	})
	switch {
	case !p.open || cancel:
		v.paste = nil
	case add:
		for _, value := range p.result.additions {
			v.addPick(value)
		}
		v.paste, v.selectedOnly, v.list = nil, true, ui.ListState{}
	}
}
