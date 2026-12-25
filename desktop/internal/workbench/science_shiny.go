package workbench

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

// A managed app occupies one interactive submission. The execution travels
// with its owning console, unlike a saved htmlwidget or a browser history item.
type scienceShiny struct {
	path, address string
	trust         uint64
	ctx           context.Context
	end           context.CancelFunc
	page          *scienceShinyPage
	failed        bool
}

func scienceShinyScript(p *project, d *document) string {
	if scienceSource(p, d) != &integrations.R || p.scienceProfile() != &integrations.R || p.science.active() != &integrations.R || d.large {
		return ""
	}
	switch strings.ToLower(filepath.Base(d.path)) {
	case "app.r", "server.r", "ui.r":
		relative, ok := projectRelative(p.root, d.path)
		if ok && scienceJobRelativePath(relative) && !strings.Contains(relative, "\\") {
			return relative
		}
	}
	return ""
}

// Shiny matches server.R and ui.R case-insensitively even on Linux. Inspect
// the real names in bounded batches, declining ambiguous or linked entries.
func scienceShinyPair(root, folder string) bool {
	dir, err := os.Open(filepath.Join(root, folder))
	if err != nil {
		return false
	}
	defer dir.Close()
	var ui, server bool
	for {
		entries, err := dir.ReadDir(128)
		for _, entry := range entries {
			name := entry.Name()
			var found *bool
			switch strings.ToLower(name) {
			case "app.r":
				return false
			case "ui.r":
				found = &ui
			case "server.r":
				found = &server
			default:
				continue
			}
			if _, ok := scienceBuildProjectFile(root, filepath.ToSlash(filepath.Join(folder, name))); !ok || *found {
				return false
			}
			*found = true
		}
		if err != nil {
			return err == io.EOF && ui && server
		}
	}
}

// Use an absolute, quoted path so setwd() and file names containing R syntax
// cannot change which script runs. Resolve the files off the render thread.
func scienceShinyCommand(root, relative string) (string, bool) {
	if !filepath.IsAbs(root) || relative == "" || !scienceJobRelativePath(relative) {
		return "", false
	}
	switch strings.ToLower(filepath.Base(relative)) {
	case "app.r", "server.r", "ui.r":
	default:
		return "", false
	}
	if _, ok := scienceBuildProjectFile(root, relative); !ok {
		return "", false
	}
	target := filepath.Join(root, filepath.FromSlash(relative))
	pair := !strings.EqualFold(filepath.Base(relative), "app.r")
	if pair {
		if !scienceShinyPair(root, filepath.Dir(filepath.FromSlash(relative))) {
			return "", false
		}
		target = filepath.Dir(target)
	}
	if !utf8.ValidString(target) || strings.IndexFunc(target, unicode.IsControl) >= 0 {
		return "", false
	}
	return datasession.ShinyCommand(target, pair), true
}

func (a *App) startScienceShiny(p *project, d *document) {
	if p == nil || a.project != p || a.closingProject || p.trust.asking || p.science.busy || d != a.selectedEditorDocument() {
		return
	}
	relative := scienceShinyScript(p, d)
	if relative == "" {
		return
	}
	ready := func() bool {
		pair := !strings.EqualFold(filepath.Base(d.path), "app.r")
		for _, open := range p.docs.list {
			base := strings.ToLower(filepath.Base(open.path))
			if open != d && (!pair || (base != "ui.r" && base != "server.r") || !strings.EqualFold(filepath.Dir(open.path), filepath.Dir(d.path))) {
				continue
			}
			if open.view == nil || open.dirty() || open.saving || open.conflicted || open.view.IsComposing() {
				return false
			}
		}
		return true
	}
	if !ready() {
		a.notify(i18n.Shared(a.language(), "desktop.science.shiny.save"))
		return
	}
	root, revision, generation, client := p.root, d.view.Revision(), p.science.rGeneration, p.science.client
	current := func() bool {
		return a.project == p && !a.closingProject && p.root == root && p.trust.allowed() && p.science.client == client &&
			!p.science.busy && p.science.rGeneration == generation && d == a.selectedEditorDocument() && scienceShinyScript(p, d) == relative &&
			d.view.Revision() == revision && ready()
	}
	a.requireProjectTrust(p, func() {
		if !current() {
			return
		}
		trust := p.trust.revision
		a.background(p, 0, func(ctx context.Context) func(*App) {
			code, ok := scienceShinyCommand(root, relative)
			return func(a *App) {
				if !current() || trust != p.trust.revision {
					return
				}
				if !ok {
					a.notifyError(i18n.Shared(a.language(), "desktop.science.shiny.invalid"))
					return
				}
				run := &scienceShiny{path: relative, trust: trust}
				run.ctx, run.end = context.WithCancel(p.ctx)
				a.sendScienceSubmission(p, datasession.Request{Op: "execute", Code: code}, nil, run)
				if live := p.science.live; live == nil || live.shiny != run {
					run.end()
					return
				}
				a.openToolWindow(itemScienceViewer)
			}
		})
	})
}

func (a *App) scienceShinyToolbar(c ui.C, p *project) bool {
	d := a.selectedEditorDocument()
	s, lang := &p.science, a.language()
	path := scienceShinyScript(p, d)
	live := s.live
	var run *scienceShiny
	if live != nil {
		run = live.shiny
	}
	if run != nil {
		path = run.path
	}
	if path == "" {
		return false
	}
	ui.Row(c.Part("app")).Height(34).Shrink(0).FillWidth().PadX(7).Gap(5).Items(ui.Center).Background(a.colors.Panel).Children(func() {
		label, color := i18n.Shared(lang, "desktop.science.shiny.name"), a.colors.Subtle
		if run != nil {
			switch {
			case s.interrupting:
				label, color = i18n.Shared(lang, "desktop.science.interrupting"), a.colors.Warning
			case run.address != "":
				label, color = i18n.Shared(lang, "desktop.science.shiny.ready"), a.colors.Success
			default:
				label, color = i18n.Shared(lang, "desktop.science.shiny.starting"), a.colors.Accent
			}
		}
		if run != nil {
			ui.Icon(c, icons.CircleDot).Size(13, 13).Shrink(0).Color(color)
		}
		ui.Text(c, label+" · "+path).Grow(1).Basis(0).MinWidth(0).Ellipsis().Color(a.colors.Text).OverflowTooltip(label + " · " + path)
		if run == nil {
			label := i18n.Shared(lang, "desktop.science.shiny.run")
			if a.runToolButton(c.Part("launch"), label, icons.Play, a.colors.Success, s.busy) {
				c.After(func() { a.startScienceShiny(p, d) })
			}
			return
		}
		ready := a.shinyAvailable(p, run)
		if run.page != nil {
			if a.runToolButton(c.Part("hide"), i18n.Shared(lang, "desktop.science.shiny.hide"), icons.X, a.colors.Text, false) {
				c.After(live.closeShinyPage)
			}
		} else if a.shinyPreviewOffered() {
			if a.runToolButton(c.Part("preview"), i18n.Shared(lang, "desktop.science.shiny.preview"), icons.Monitor, a.colors.Accent, !ready) {
				c.After(func() { a.openShinyPage(p, run) })
			}
		}
		open := i18n.Shared(lang, "desktop.science.shiny.open")
		hint := open
		if run.address != "" {
			hint += " · " + run.address
		}
		if a.runToolButtonWithHint(c.Part("open"), open, hint, icons.ExternalLink, a.colors.Accent, !ready) {
			c.After(func() {
				if a.shinyAvailable(p, run) {
					a.launchWidgetBrowser(run.address)
				}
			})
		}
		interrupt := s.interrupt
		if a.runToolButton(c.Part("stop"), i18n.Shared(lang, "desktop.science.shiny.stop"), icons.Square, a.theme.Danger, s.interrupting || interrupt == nil) {
			c.After(func() { a.interruptScience(p, interrupt, surfaceButton) })
		}
	})
	ui.Divider(c)
	return true
}
