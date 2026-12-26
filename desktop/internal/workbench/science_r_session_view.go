package workbench

import (
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

func (rec rSessionRecord) program(lang i18n.Language, client *datasession.Client) string {
	if rec.launcher != "" {
		return rec.launcher
	}
	if client != nil {
		if path, _ := client.ArkInstallation(); path != "" {
			return i18n.SharedFormat(lang, "desktop.science.preferences.auto", map[string]string{"path": path})
		}
	}
	return i18n.Shared(lang, "desktop.science.session.fromArk")
}

func (rec rSessionRecord) label(lang i18n.Language, state string) string {
	name := rec.name
	if name == "" {
		name = i18n.SharedFormat(lang, "desktop.science.session.name", map[string]string{"index": "1"})
	}
	if rec.document != nil {
		name += " · " + truncateDisplayText(rec.document.path, 64)
	}
	if rec.version == "" {
		return i18n.SharedFormat(lang, "desktop.science.session.statusPlain", map[string]string{"name": name, "state": state})
	}
	return i18n.SharedFormat(lang, "desktop.science.session.status", map[string]string{
		"name": name, "version": rec.version, "state": state,
	})
}

func (a *App) rSessionHeader(lang i18n.Language, s *scienceState, state string) string {
	if s == nil || s.active() != &integrations.R {
		return ""
	}
	rec := s.activeRRecord()
	if rec.failure != "" && s.client == nil && s.setup == nil {
		state = i18n.Shared(lang, "desktop.science.session.failed")
	} else if rec.name == "" && rec.version == "" {
		return ""
	}
	return rec.label(lang, state)
}

func (rec rSessionRecord) menuText(lang i18n.Language, s *scienceState) (title, path, output string) {
	client, busy, interrupting, live, console := s.client, s.busy, s.interrupting, s.live, s.console
	if away := rec.away; away != nil {
		client, busy, interrupting, live, console = away.client, away.busy, away.interrupting, away.live, away.console
	}
	if live != nil && live.preview != "" {
		console = live.preview
	}
	state := i18n.Shared(lang, "desktop.science.notStarted")
	switch {
	case interrupting:
		state = i18n.Shared(lang, "desktop.science.interrupting")
	case live != nil && live.input != nil && !live.input.sending:
		state = i18n.Shared(lang, "desktop.science.input.waiting")
	case busy:
		state = i18n.Shared(lang, "desktop.science.busy")
	case rec.failure != "" && client == nil:
		state = i18n.Shared(lang, "desktop.science.session.failed")
	case client != nil:
		state = i18n.Shared(lang, "desktop.science.running")
	}
	rec.noteVersion(client)
	output = rSessionLastLine(console)
	if rec.failure != "" && client == nil {
		output = truncateDisplayText(rec.failure, 120)
	} else if output == "" {
		output = i18n.Shared(lang, "desktop.science.session.noOutput")
	}
	return rec.label(lang, state), rec.program(lang, client), output
}

func (a *App) scienceRSessionMenu(c ui.C, menu *ui.MenuItems, p *project) {
	if p == nil || p.scienceProfile() != &integrations.R || p.science.active() != &integrations.R {
		return
	}
	s, lang := &p.science, a.language()
	blocked := s.tableSwitchBlocked() || s.rSessionDialogOpen() || p.trust.asking
	generation := s.rGeneration
	records := s.rSessions
	if len(records) == 0 && (s.client != nil || s.rSingle.id != "" || s.rSingle.failure != "") {
		records = []rSessionRecord{s.rSingle}
	}
	for i, rec := range records {
		title, path, output := rec.menuText(lang, s)
		current := i == s.rActive
		row := menu.Item(title).Description(path).Checked(current).Disabled(!current && blocked)
		if row.Clicked() {
			c.After(func() {
				// Closing a parked document can compact the console list
				// without changing the active console's generation.
				if a.project != p || s.rGeneration != generation ||
					!current && (i >= len(s.rSessions) || s.rSessions[i].id != rec.id) {
					return
				}
				// Selecting the checked item returns focus to this console
				// without recreating its editor or clearing its undo history.
				if current || a.switchScienceRSession(p, i) {
					s.panels.focusConsole = true
				}
			})
		}
		if current {
			menu.Label(i18n.SharedFormat(lang, "desktop.science.session.lastOutput", map[string]string{"output": output}))
		}
	}
	if len(records) > 0 {
		menu.Separator()
	}
	// A failed or idle console has no process, so the ordinary Stop action
	// isn't shown. It must still be possible to free its slot.
	if s.client == nil && s.activeRRecord().id != "" {
		closeText := i18n.SharedFormat(lang, "desktop.science.session.close", map[string]string{"name": s.activeRRecord().name})
		if menu.Item(closeText).Disabled(blocked).Clicked() {
			c.After(func() {
				if a.project == p && s.rGeneration == generation && s.client == nil {
					a.performed("science.session.close", surfaceMenu)
					a.changeScience(p, &integrations.R, nil)
				}
			})
		}
	}
	if s.tableSwitchBlocked() {
		menu.Label(i18n.Shared(lang, "desktop.science.session.tables"))
	}
	disabled := blocked || len(s.rSessions) >= rSessionLimit
	menu.Sub(i18n.Shared(lang, "desktop.science.session.new"), func(sub *ui.MenuItems) {
		if disabled {
			return
		}
		a.scienceRInstallationsMenu(c, sub, p)
	}).Disabled(disabled)
}

func (a *App) scienceRInstallationsMenu(c ui.C, menu *ui.MenuItems, p *project) {
	s, lang := &p.science, a.language()
	generation := s.rGeneration
	start := func(path string) {
		c.After(func() {
			if a.project == p && generation == s.rGeneration {
				a.performed("science.session.new", surfaceMenu)
				a.startScienceRSession(p, path)
			}
		})
	}
	preferred := a.scienceLauncher(&integrations.R)
	label := i18n.Shared(lang, "desktop.science.session.fromSettings")
	if preferred == "" {
		label = i18n.Shared(lang, "desktop.science.session.fromArk")
	}
	if menu.Item(label).Description(preferred).Clicked() {
		start(preferred)
	}
	if menu.Item(i18n.Shared(lang, "desktop.science.session.browse")).Clicked() {
		c.After(func() {
			if a.project == p && generation == s.rGeneration {
				a.browseScienceRSession(p)
			}
		})
	}
	menu.Separator()
	menu.Label(i18n.Shared(lang, "desktop.science.session.installations"))
	scan := s.rDiscovery
	if scan == nil || scan.cancel != nil {
		menu.Item(i18n.Shared(lang, "desktop.science.preferences.pending")).Disabled(true)
		if scan == nil {
			c.After(func() { a.discoverScienceR(p) })
		}
		return
	}
	for _, choice := range scan.choices {
		version := i18n.Shared(lang, "desktop.science.session.unknownVersion")
		if choice.version != "" {
			version = i18n.SharedFormat(lang, "desktop.science.session.installVersion", map[string]string{"version": choice.version})
		}
		if menu.Item(version).Description(choice.launcher).Clicked() {
			start(choice.launcher)
		}
	}
	if scan.failed {
		menu.Item(i18n.Shared(lang, "desktop.science.session.searchFailed")).Disabled(true)
	} else if len(scan.choices) == 0 {
		menu.Item(i18n.Shared(lang, "desktop.science.session.noneFound")).Disabled(true)
	}
}
