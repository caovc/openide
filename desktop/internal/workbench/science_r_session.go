package workbench

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

// Two same-version consoles plus one other installation, with room for one
// more before the project has to close one. Each parked console keeps its
// own process, draft, history, objects and completion index.
const rSessionLimit = 4

// rSessionRecord is one R console in the project. The shown record has no
// away value; its process and transcript live on scienceState.
type rSessionRecord struct {
	id, name, launcher, version, failure string
	// arkDirectory is the Ark transport this console published. The editor
	// language service attaches to the active console and leaves every other
	// console its own completion index.
	arkDirectory string
	away         *rSessionAway
}

// rSessionAway is a console that is still running but not shown.
type rSessionAway struct {
	client             *datasession.Client
	rStarted           bool
	busy               bool
	interrupt          *datasession.Interrupt
	interrupting       bool
	live               *scienceRExecution
	inputSequence      int
	console, log, help string
	objects            []datasession.Object
	consoleIndex       integrations.ConsoleIndex
	packages           []datasession.Package
	history            []string
	depth              int
	draft              string
	draftCaret         int
	prompt             string
	selStart, selEnd   int
	topic              string
	historyQuery       string
	// recall is the failed command offered on this console. It is not the
	// session-start failure string on the record.
	recall *scienceConsoleFailure
}

func cloneConsoleFailure(failure *scienceConsoleFailure) *scienceConsoleFailure {
	if failure == nil {
		return nil
	}
	copy := *failure
	return &copy
}

func rSessionVersion(console string) string {
	line, _, _ := strings.Cut(console, "\n")
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "R version ") {
		return ""
	}
	return truncateDisplayText(line, 80)
}

func rSessionLastLine(console string) string {
	lines := strings.Split(console, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line != "" {
			return truncateDisplayText(line, 80)
		}
	}
	return ""
}

func (s *scienceState) rSessionView(i int) (name, version, launcher, failure, last string, busy bool, client *datasession.Client) {
	rec := s.rSessions[i]
	if i == s.rActive && rec.away == nil {
		version = rec.version
		if version == "" {
			version = rSessionVersion(s.displayConsole())
		}
		return rec.name, version, rec.launcher, rec.failure, rSessionLastLine(s.displayConsole()), s.busy, s.client
	}
	away := rec.away
	if away == nil {
		return rec.name, rec.version, rec.launcher, rec.failure, "", false, nil
	}
	text := away.console
	if away.live != nil && away.live.preview != "" {
		text = away.live.preview
	}
	version = rec.version
	if version == "" {
		version = rSessionVersion(text)
	}
	return rec.name, version, rec.launcher, rec.failure, rSessionLastLine(text), away.busy, away.client
}

func (a *App) rSessionStateLabel(lang i18n.Language, busy bool, client *datasession.Client, failure string) string {
	switch {
	case busy:
		return i18n.Shared(lang, "desktop.science.busy")
	case failure != "" && client == nil:
		return i18n.Shared(lang, "desktop.science.session.failed")
	case client != nil:
		return i18n.Shared(lang, "desktop.science.running")
	default:
		return i18n.Shared(lang, "desktop.science.notStarted")
	}
}

func (a *App) rSessionHeader(lang i18n.Language, s *scienceState, state string) string {
	if s == nil || s.active() != &integrations.R || len(s.rSessions) < 2 || s.rActive < 0 || s.rActive >= len(s.rSessions) {
		return ""
	}
	name, version, _, _, _, _, _ := s.rSessionView(s.rActive)
	if name == "" {
		return ""
	}
	if version == "" {
		return i18n.SharedFormat(lang, "desktop.science.session.statusPlain", map[string]string{"name": name, "state": state})
	}
	return i18n.SharedFormat(lang, "desktop.science.session.status", map[string]string{
		"name": name, "version": version, "state": state,
	})
}

func (s *scienceState) noteActiveArkDirectory() {
	if s.client == nil || s.rActive < 0 || s.rActive >= len(s.rSessions) {
		return
	}
	if dir := s.client.ArkDirectory(); dir != "" {
		s.rSessions[s.rActive].arkDirectory = dir
	}
}

func (s *scienceState) noteRSessionVersion() {
	if len(s.rSessions) == 0 || s.rActive < 0 || s.rActive >= len(s.rSessions) {
		return
	}
	if version := rSessionVersion(s.displayConsole()); version != "" {
		s.rSessions[s.rActive].version = version
	}
}

func (s *scienceState) parkedByClient(client *datasession.Client) *rSessionRecord {
	if client == nil {
		return nil
	}
	for i := range s.rSessions {
		away := s.rSessions[i].away
		if away != nil && away.client == client {
			return &s.rSessions[i]
		}
	}
	return nil
}

func (s *scienceState) parkedExecution(live *scienceRExecution) *rSessionAway {
	if live == nil {
		return nil
	}
	for i := range s.rSessions {
		away := s.rSessions[i].away
		if away != nil && away.live == live && away.busy {
			return away
		}
	}
	return nil
}

func (s *scienceState) appendParkedBanner(client *datasession.Client, banner, omitted string) {
	rec := s.parkedByClient(client)
	if rec == nil || rec.away == nil || banner == "" {
		return
	}
	scienceAppend(&rec.away.console, banner, omitted)
	if version := rSessionVersion(rec.away.console); version != "" {
		rec.version = version
	}
}

func rSessionPrompt(v *sciencePanels) (prompt string, selStart, selEnd int) {
	editor := v.prompt.GetEditor()
	if editor == nil {
		return v.prompt.Text(), 0, 0
	}
	sel := editor.Selection()
	return editor.String(), sel.Start, sel.End
}

func (a *App) parkActiveRSession(p *project) {
	s := &p.science
	if len(s.rSessions) == 0 || s.rActive < 0 || s.rActive >= len(s.rSessions) {
		return
	}
	rec := &s.rSessions[s.rActive]
	if rec.away != nil {
		return
	}
	s.noteActiveArkDirectory()
	v := &s.panels
	prompt, selStart, selEnd := rSessionPrompt(v)
	rec.away = &rSessionAway{
		client: s.client, rStarted: s.rStarted, busy: s.busy,
		interrupt: s.interrupt, interrupting: s.interrupting, live: s.live,
		inputSequence: s.inputSequence, console: s.console, log: s.log, help: s.help,
		objects: slices.Clone(s.objects), consoleIndex: s.consoleIndex, packages: slices.Clone(s.packages),
		history: slices.Clone(v.history), depth: v.depth, draft: v.draft, draftCaret: v.draftCaret,
		prompt: prompt, selStart: selStart, selEnd: selEnd, topic: v.topic, historyQuery: v.historyPane.query,
		recall: cloneConsoleFailure(v.console.failure),
	}
	rec.launcher = s.launcher
	if version := rSessionVersion(s.displayConsole()); version != "" {
		rec.version = version
	}
}

func (s *scienceState) clearShownRSession() {
	s.client = nil
	s.rStarted = false
	s.busy = false
	s.interrupt = nil
	s.interrupting = false
	s.live = nil
	s.inputSequence = 0
	s.console, s.log, s.help = "", "", ""
	s.objects = nil
	s.consoleIndex = integrations.ConsoleIndex{}
	s.packages = nil
	v := &s.panels
	v.history = nil
	v.depth = 0
	v.draft = ""
	v.draftCaret = 0
	v.topic = ""
	v.historyPane.query = ""
	v.historyPane.applied = ""
	v.historyPane.snapshot = nil
	v.console.failure = nil
}

func (s *scienceState) restoreRSession(away *rSessionAway) {
	s.client = away.client
	s.rStarted = away.rStarted
	s.busy = away.busy
	s.interrupt = away.interrupt
	s.interrupting = away.interrupting
	s.live = away.live
	s.inputSequence = away.inputSequence
	s.console, s.log, s.help = away.console, away.log, away.help
	s.objects = slices.Clone(away.objects)
	s.consoleIndex = away.consoleIndex
	s.packages = slices.Clone(away.packages)
	v := &s.panels
	v.history = slices.Clone(away.history)
	v.depth = away.depth
	v.draft = away.draft
	v.draftCaret = away.draftCaret
	v.topic = away.topic
	v.historyPane.query = away.historyQuery
	v.historyPane.applied = ""
	v.historyPane.snapshot = nil
	v.console.failure = cloneConsoleFailure(away.recall)
}

func (a *App) presentShownRSession(p *project, prompt string, selStart, selEnd int) {
	s := &p.science
	v := &s.panels
	v.suggestions.close()
	v.search.open = false
	if v.console.find.open {
		a.closeOutputFind(&v.console.find, surfaceButton)
	}
	if editor := v.prompt.GetEditor(); editor != nil && !editor.CompositionActive() {
		// Drop the undo stack so a later undo cannot pull the other session's draft back.
		editor.ReplaceRange(text.Range{End: editor.RuneCount()}, prompt)
		editor.ClearHistory()
		v.prompt.Select(selStart, selEnd)
	} else if v.prompt.GetEditor() == nil {
		v.prompt.SetText(prompt)
		v.prompt.Select(selStart, selEnd)
	}
	// sync drops a recall bar only when the transcript becomes empty. A session
	// that already has output would otherwise keep the previous session's command.
	recall := v.console.failure
	v.console.sync(s.displayConsole(), "")
	v.console.failure = recall
	v.objects.dirty = true
}

func (a *App) activateRSession(p *project, index int) {
	s := &p.science
	if index < 0 || index >= len(s.rSessions) {
		return
	}
	rec := &s.rSessions[index]
	prompt, selStart, selEnd := "", 0, 0
	if rec.away == nil {
		s.clearShownRSession()
		s.launcher = rec.launcher
	} else {
		prompt, selStart, selEnd = rec.away.prompt, rec.away.selStart, rec.away.selEnd
		s.restoreRSession(rec.away)
		rec.away = nil
		s.launcher = rec.launcher
	}
	s.rActive = index
	a.presentShownRSession(p, prompt, selStart, selEnd)
	a.followActiveEditorArk(p)
}

func (a *App) adoptPrimaryRSession(p *project) {
	s := &p.science
	s.rSessionSeq = 1
	if s.rStarted && s.client != nil && s.arkClient == nil {
		s.arkClient = s.client
	}
	dir := ""
	if s.client != nil {
		dir = s.client.ArkDirectory()
	}
	s.rSessions = []rSessionRecord{{
		id:           "1",
		name:         i18n.SharedFormat(a.language(), "desktop.science.session.name", map[string]string{"index": "1"}),
		launcher:     s.launcher,
		version:      rSessionVersion(s.displayConsole()),
		arkDirectory: dir,
	}}
	s.rActive = 0
}

func (a *App) sessionComposeBlocked(p *project) bool {
	editor := p.science.panels.prompt.GetEditor()
	if editor == nil || !editor.CompositionActive() {
		return false
	}
	a.operationRejected("science_session", "composition")
	a.notify(i18n.Shared(a.language(), "desktop.science.session.composing"))
	return true
}

func (a *App) addScienceRSession(p *project, launcher string) bool {
	if p == nil || a.project != p || p.standalone || p.remote != nil || a.closingProject {
		return false
	}
	s := &p.science
	if p.scienceProfile() != &integrations.R || s.active() != &integrations.R {
		return false
	}
	if launcher != "" && !filepath.IsAbs(launcher) {
		a.operationRejected("science_session", "launcher")
		a.notify(i18n.Shared(a.language(), "desktop.science.session.launcher"))
		return false
	}
	if len(s.tables.open) > 0 {
		a.operationRejected("science_session", "tables_open")
		a.notify(i18n.Shared(a.language(), "desktop.science.session.tables"))
		return false
	}
	if a.sessionComposeBlocked(p) {
		return false
	}
	if len(s.rSessions) == 0 {
		a.adoptPrimaryRSession(p)
	}
	if len(s.rSessions) >= rSessionLimit {
		a.operationRejected("science_session", "limit")
		a.notify(i18n.SharedFormat(a.language(), "desktop.science.session.limit", map[string]string{
			"limit": strconv.Itoa(rSessionLimit),
		}))
		return false
	}
	a.performed("science.session.new", surfaceButton)
	a.parkActiveRSession(p)
	s.rSessionSeq++
	s.rSessions = append(s.rSessions, rSessionRecord{
		id: strconv.Itoa(s.rSessionSeq),
		name: i18n.SharedFormat(a.language(), "desktop.science.session.name", map[string]string{
			"index": strconv.Itoa(s.rSessionSeq),
		}),
		launcher: launcher,
	})
	a.activateRSession(p, len(s.rSessions)-1)
	return true
}

func (a *App) switchScienceRSession(p *project, index int) bool {
	if p == nil || a.project != p || p.standalone || p.remote != nil || a.closingProject {
		return false
	}
	s := &p.science
	if p.scienceProfile() != &integrations.R || s.active() != &integrations.R || len(s.rSessions) < 2 {
		return false
	}
	if index < 0 || index >= len(s.rSessions) || index == s.rActive {
		return false
	}
	if len(s.tables.open) > 0 {
		a.operationRejected("science_session", "tables_open")
		a.notify(i18n.Shared(a.language(), "desktop.science.session.tables"))
		return false
	}
	if a.sessionComposeBlocked(p) {
		return false
	}
	a.performed("science.session.switch", surfaceButton)
	a.parkActiveRSession(p)
	a.activateRSession(p, index)
	return true
}

func (a *App) browseScienceRSession(p *project) {
	if p == nil || a.project != p || p.scienceProfile() != &integrations.R || p.science.active() != &integrations.R {
		return
	}
	lang := a.language()
	title := i18n.Shared(lang, "desktop.science.session.browse")
	options := app.OpenFileOptions{Title: title}
	if runtime.GOOS == "windows" {
		options.Filters = []app.FileFilter{{Name: title, Pattern: "*.exe"}}
	}
	a.performed("science.session.browse", surfaceButton)
	a.background(p, 0, func(context.Context) func(*App) {
		paths, err := app.OpenFiles(options)
		return func(a *App) {
			// log-exempt: 用户取消：关闭 Rscript 选择器不新建会话。
			if errors.Is(err, app.ErrCanceled) || a.project != p {
				return
			}
			if err != nil {
				a.operationFailed("science_session_pick", err)
				a.notifyError(i18n.Shared(a.language(), "desktop.science.session.pickFailed"))
				return
			}
			if len(paths) == 0 || paths[0] == "" {
				return
			}
			a.addScienceRSession(p, paths[0])
		}
	})
}

func (a *App) scienceRSessionMenu(c ui.C, menu *ui.MenuItems, p *project) {
	if p == nil || p.scienceProfile() != &integrations.R || p.science.active() != &integrations.R {
		return
	}
	s, lang := &p.science, a.language()
	blocked := len(s.tables.open) > 0
	for i := range s.rSessions {
		name, _, launcher, failure, last, busy, client := s.rSessionView(i)
		state := a.rSessionStateLabel(lang, busy, client, failure)
		label := i18n.SharedFormat(lang, "desktop.science.session.item", map[string]string{"name": name, "state": state})
		if label == "" {
			label = name
		}
		current := i == s.rActive
		row := menu.Item(label).Checked(current).Disabled(current || blocked)
		if !current && !blocked && row.Clicked() {
			index := i
			c.After(func() {
				if a.project == p {
					a.switchScienceRSession(p, index)
				}
			})
		}
		if !current {
			continue
		}
		path := launcher
		if path == "" {
			path = i18n.Shared(lang, "desktop.science.session.automatic")
		}
		if line := i18n.SharedFormat(lang, "desktop.science.session.path", map[string]string{"path": path}); line != "" {
			menu.Item(line).Disabled(true)
		}
		output := last
		if output == "" {
			output = i18n.Shared(lang, "desktop.science.session.noOutput")
		}
		if line := i18n.SharedFormat(lang, "desktop.science.session.output", map[string]string{"output": output}); line != "" {
			menu.Item(line).Disabled(true)
		}
	}
	if len(s.rSessions) > 0 {
		menu.Separator()
	}
	fresh := menu.Item(i18n.Shared(lang, "desktop.science.session.new")).Disabled(blocked || len(s.rSessions) >= rSessionLimit)
	if !blocked && len(s.rSessions) < rSessionLimit && fresh.Clicked() {
		c.After(func() {
			if a.project == p {
				a.addScienceRSession(p, a.scienceLauncher(&integrations.R))
			}
		})
	}
	browse := menu.Item(i18n.Shared(lang, "desktop.science.session.browse")).Disabled(blocked || len(s.rSessions) >= rSessionLimit)
	if !blocked && len(s.rSessions) < rSessionLimit && browse.Clicked() {
		c.After(func() {
			if a.project == p {
				a.browseScienceRSession(p)
			}
		})
	}
}

func (a *App) rSessionChangeMessage(lang i18n.Language, s *scienceState, provider *integrations.Provider, restart bool) (string, bool) {
	if s.client == nil || s.active() != &integrations.R || len(s.rSessions) < 2 || s.rActive < 0 || s.rActive >= len(s.rSessions) {
		return "", false
	}
	rec := s.rSessions[s.rActive]
	if provider != &integrations.R {
		msg := i18n.SharedFormat(lang, "desktop.science.session.confirmLeave", map[string]string{
			"name": provider.Name, "count": strconv.Itoa(len(s.rSessions)),
		})
		return msg, msg != ""
	}
	program := rec.launcher
	if program == "" {
		program = i18n.Shared(lang, "desktop.science.session.automatic")
	}
	if restart {
		msg := i18n.SharedFormat(lang, "desktop.science.session.confirmRestart", map[string]string{"name": rec.name, "program": program})
		return msg, msg != ""
	}
	msg := i18n.SharedFormat(lang, "desktop.science.session.confirmStop", map[string]string{"name": rec.name, "program": program})
	return msg, msg != ""
}

func (a *App) stopParkedRSessions(p *project) {
	if p == nil {
		return
	}
	s := &p.science
	for i := range s.rSessions {
		away := s.rSessions[i].away
		if away == nil || away.client == nil || away.client == s.client {
			continue
		}
		client := away.client
		away.client = nil
		s.rSessions[i].arkDirectory = ""
		if s.arkClient == client {
			s.arkClient = nil
		}
		a.stopScienceClient(client)
	}
}

func (a *App) stopActiveRSession(p *project) {
	s := &p.science
	client := s.client
	if client != nil && s.arkClient == client {
		a.releaseScienceArk(p, true)
		s.arkClient = nil
	}
	if client != nil {
		a.stopScienceClient(client)
		s.client = nil
	}
	s.dropRInput()
	idx := s.rActive
	if idx >= 0 && idx < len(s.rSessions) {
		s.rSessions = slices.Delete(s.rSessions, idx, idx+1)
	}
	if len(s.rSessions) == 0 {
		a.closeScience(p)
		return
	}
	if idx >= len(s.rSessions) {
		idx = len(s.rSessions) - 1
	}
	a.activateRSession(p, idx)
	if len(s.rSessions) == 1 {
		s.rSessions = nil
		s.rActive = 0
		s.rSessionSeq = 0
	}
}

func (a *App) restartActiveRSession(p *project, after func()) {
	s := &p.science
	client := s.client
	if client != nil && s.arkClient == client {
		a.releaseScienceArk(p, true)
		s.arkClient = nil
	}
	if client != nil {
		a.stopScienceClient(client)
	}
	s.dropRInput()
	launcher := s.launcher
	if idx := s.rActive; idx >= 0 && idx < len(s.rSessions) {
		launcher = s.rSessions[idx].launcher
		s.rSessions[idx].failure = ""
		s.rSessions[idx].version = ""
		s.rSessions[idx].arkDirectory = ""
	}
	s.clearShownRSession()
	s.launcher = launcher
	a.presentShownRSession(p, "", 0, 0)
	if after != nil {
		after()
	}
}

func (a *App) deliverScienceResult(p *project, client *datasession.Client, req datasession.Request, reply datasession.Response, err error, tab *scienceTableTab) {
	if a.project != p {
		return
	}
	if p.science.client != client {
		a.finishParkedRSession(p, client, reply, err)
		return
	}
	if err == nil {
		a.scienceRStarted(p)
	}
	a.receiveScienceFor(p, req, reply, err, tab)
	if n := len(p.science.rSessions); n > 0 && p.science.rActive >= 0 && p.science.rActive < n {
		rec := &p.science.rSessions[p.science.rActive]
		if err != nil {
			rec.failure = "failed"
		} else if reply.OK {
			rec.failure = ""
		}
	}
	a.resumeScienceLanguage(p)
}

func (a *App) finishParkedRSession(p *project, client *datasession.Client, reply datasession.Response, err error) bool {
	s := &p.science
	rec := s.parkedByClient(client)
	if rec == nil || rec.away == nil {
		return false
	}
	away := rec.away
	lang := a.language()
	omitted := i18n.Shared(lang, "desktop.science.truncated")
	if away.live != nil {
		reply.Output = away.live.finish(reply.Output, err != nil || reply.Interrupted || !reply.OK)
		away.live = nil
	}
	away.busy = false
	away.interrupt = nil
	away.interrupting = false
	if err == nil && reply.ConsoleIndex != nil {
		away.consoleIndex.Update(reply.ConsoleIndex)
	}
	if err == nil && reply.Objects != nil {
		away.objects = reply.Objects
	}
	if err == nil && reply.Packages != nil {
		away.packages = reply.Packages
	}
	scienceAppend(&away.console, reply.Output, omitted)
	scienceAppend(&away.log, reply.Log, omitted)
	scienceAppend(&away.log, reply.Diagnostics, omitted)
	scienceAppend(&away.console, reply.Log, omitted)
	scienceAppend(&away.console, reply.Diagnostics, omitted)
	if err == nil && reply.Interrupted {
		reply.Error = i18n.Shared(lang, "desktop.science.interrupted")
	}
	if err != nil {
		away.rStarted = false
		away.objects = nil
		away.packages = nil
		away.consoleIndex = integrations.ConsoleIndex{}
		stopped := away.client
		away.client = nil
		rec.arkDirectory = ""
		if stopped != nil && s.arkClient == stopped {
			was := s.rStarted
			s.arkClient = nil
			s.rStarted = true
			a.releaseScienceArk(p, true)
			s.rStarted = was
		}
		if stopped != nil {
			a.stopScienceClient(stopped)
		}
		rec.failure = "failed"
		reply.Error = i18n.SharedFormat(lang, "desktop.science.failed", map[string]string{
			"reason": truncateDisplayText(err.Error(), 200),
		})
	} else {
		rec.failure = ""
		if reply.OK {
			away.rStarted = true
		}
	}
	if reply.Error != "" {
		scienceAppend(&away.console, "! "+reply.Error, omitted)
	}
	if version := rSessionVersion(away.console); version != "" {
		rec.version = version
	}
	return true
}
