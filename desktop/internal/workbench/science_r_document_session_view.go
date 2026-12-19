package workbench

import (
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

func (a *App) scienceRDocumentSessionPicker(c ui.C, p *project, d *document) {
	s, lang := &p.science, a.language()
	current := s.activeRRecord().name
	if current == "" {
		current = i18n.SharedFormat(lang, "desktop.science.session.name", map[string]string{"index": "1"})
	}
	ordinary := i18n.SharedFormat(lang, "desktop.science.document.current", map[string]string{"session": current})
	dedicated := i18n.Shared(lang, "desktop.science.document.new")
	rec := s.rDocumentRecord(d)
	if rec != nil {
		dedicated = i18n.SharedFormat(lang, "desktop.science.document.paired", map[string]string{"session": rec.name})
	}
	mode := d.usesDedicatedR()
	label, glyph := ordinary, icons.SquareTerminal
	if mode {
		label, glyph = dedicated, icons.FileCode
	}
	v := d.rChunks
	disabled := d.rSessionClosing || v.belongs(p, d) && (v.run != nil || v.render != nil) ||
		d.rNotebook != nil && d.rNotebook.run != nil
	anchor := ui.Button(c.Part("target"), label).Small().Ghost().Icon(glyph).Shrink(0).MaxWidth(190).Tooltip(label).Disabled(disabled)
	extraActions := v.current(p, d) && (v.errorLine > 0 || v.run != nil)
	if !c.AtLeast(ui.Width(620)) || extraActions && !c.AtLeast(ui.Width(1140)) {
		anchor = anchor.IconOnly().Size(24, 24)
	}
	if anchor.Clicked() {
		d.rSessionMenu = !d.rSessionMenu
	}
	if disabled {
		d.rSessionMenu = false
	}
	if !d.rSessionMenu {
		return
	}
	ui.Menu(c.Part("choices"), anchor, &d.rSessionMenu, func(menu *ui.MenuItems) {
		// The two targets can currently be the same console. Explain what
		// happens on the next run after the user switches consoles.
		currentHint := i18n.Shared(lang, "desktop.science.document.currentHint")
		pairedHint := i18n.Shared(lang, "desktop.science.document.pairedHint")
		if menu.Item(ordinary).Description(currentHint).Icon(icons.SquareTerminal).Checked(!mode).Clicked() {
			d.rSessionMode = rDocumentUseCurrent
		}
		if menu.Item(dedicated).Description(pairedHint).Icon(icons.FileCode).Checked(mode).Clicked() {
			d.rSessionMode = rDocumentUseDedicated
		}
		if rec != nil {
			if rec != s.activeRRecord() && menu.Item(i18n.Shared(lang, "desktop.science.document.show")).Clicked() {
				pair := rec.document
				c.After(func() {
					if a.project == p && p.docs.find(d.id) == d && p.trust.allowed() {
						for i := range s.rSessions {
							if s.rSessions[i].document == pair && pair.id == d.id {
								a.switchScienceRSession(p, i)
								return
							}
						}
					}
				})
			}
			return
		}
		path := savedRDocumentPath(p, d)
		if path == "" || !p.trust.allowed() {
			return
		}
		records := s.rSessions
		if len(records) == 0 {
			records = []rSessionRecord{s.rSingle}
		}
		for i := range records {
			kept := &records[i]
			if !kept.reconnects(s, path) {
				continue
			}
			restore := i18n.SharedFormat(lang, "desktop.science.document.reconnect", map[string]string{"session": kept.name})
			if menu.Item(restore).Description(path).Clicked() {
				client := kept.document.kept
				c.After(func() { a.reconnectRDocument(p, d, client) })
			}
		}
	})
}

func (a *App) reconnectRDocument(p *project, d *document, client *datasession.Client) bool {
	if a.project != p || a.closingProject || !p.trust.allowed() || client == nil || p.science.rDocumentRecord(d) != nil {
		return false
	}
	path := savedRDocumentPath(p, d)
	s := &p.science
	rec := s.activeRRecord()
	if client != s.client {
		rec = s.parkedByClient(client)
	}
	if path == "" || rec == nil || !rec.reconnects(s, path) {
		return false
	}
	rec.document.id, rec.document.kept = d.id, nil
	d.rSessionMode = rDocumentUseDedicated
	return true
}
