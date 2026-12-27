package workbench

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// The variables pane and its evaluate field belong to the selected debug
// frame. Make the owning R workspace visible at every evaluation entry.
func (a *App) debugFrameLabel(session *debugSession, index int, name string) string {
	number := strconv.Itoa(index + 1)
	if session.adapterID == integrations.R.DebugAdapterID {
		if session.console != nil {
			return i18n.SharedFormat(a.language(), "desktop.science.debug.session.frame", map[string]string{"number": number, "name": name})
		}
		return i18n.SharedFormat(a.language(), "desktop.science.debug.activeFrame", map[string]string{"number": number, "name": name})
	}
	return i18n.SharedFormat(a.language(), "desktop.debug.activeFrame", map[string]string{"number": number, "name": name})
}

// An explicit editor selection can be evaluated in the paused process.
// Capture offsets only while painting. Read the text once, on activation.
type scienceDebugSelection struct {
	session                  *debugSession
	doc                      *document
	path                     string
	revision, start, end     int
	frame                    int
	frameID                  int64
	selection, serial, trust uint64
}

func (a *App) selectedDebugCode(p *project) (scienceDebugSelection, bool) {
	d := &p.debug
	if a.project != p || a.closingProject || !p.trust.allowed() || p.trust.asking || !d.pausedRFrame() {
		return scienceDebugSelection{}, false
	}
	doc := a.selectedEditorDocument()
	if scienceSource(p, doc) != &integrations.R || doc.large || doc.view.HasExtraCarets() || doc.view.IsComposing() {
		return scienceDebugSelection{}, false
	}
	start, end := doc.view.Selection()
	if start == end {
		return scienceDebugSelection{}, false
	}
	return scienceDebugSelection{
		session: d.activeSession(), doc: doc, path: doc.path, revision: doc.view.Revision(), start: start, end: end,
		frame: d.vars.frame, frameID: d.frames[d.vars.frame].ID, selection: d.vars.selection, serial: d.vars.sourceSerial, trust: p.trust.revision,
	}, true
}

func (s scienceDebugSelection) label(lang i18n.Language) string {
	return i18n.SharedFormat(lang, "desktop.science.debug.evaluateSelection", map[string]string{
		"number": strconv.Itoa(s.frame + 1),
	})
}

func (s scienceDebugSelection) printLabel(lang i18n.Language) string {
	return i18n.SharedFormat(lang, "desktop.science.debug.printSelection", map[string]string{
		"number": strconv.Itoa(s.frame + 1),
	})
}

func (s scienceDebugSelection) controlKey() string {
	return fmt.Sprintf("r-selection/%s/%d/%d/%d/%d/%d/%d/%d/%d", s.session.id, s.frameID, s.selection, s.serial, s.doc.id, s.revision, s.start, s.end, s.trust)
}

func (a *App) debugScienceSelectionButton(c ui.C, p *project) {
	s, ok := a.selectedDebugCode(p)
	if !ok {
		return
	}
	// A different file, selection or stop between press and release
	// must not turn that press into a request to run different code.
	label := s.label(a.language())
	hit := actionTargetID(c, "debug-evaluate-source", s.controlKey())
	disabled := p.debug.busyRLocals()
	if a.runToolIconWithHint(c.Part("debug-evaluate-source"), hit, label, label, icons.SquareDashedMousePointer, a.colors.Accent, false, disabled,
		gfx.HitOptions{Role: gfx.RoleButton, Disabled: disabled}) {
		c.After(func() { a.evaluateScienceSelection(p, s, false) })
	}
}

func (a *App) canEvaluateScienceSelection(p *project, shown scienceDebugSelection) bool {
	current, ok := a.selectedDebugCode(p)
	return ok && current == shown && !p.debug.busyRLocals()
}

func (a *App) evaluateScienceSelection(p *project, shown scienceDebugSelection, printResult bool) {
	if !a.canEvaluateScienceSelection(p, shown) {
		return
	}
	if shown.end-shown.start > scienceCodeLimit {
		a.notify(i18n.Shared(a.language(), "desktop.science.tooLarge"))
		return
	}
	if expression := strings.TrimSpace(shown.doc.view.SelectedText()); expression != "" {
		p.scienceLayout.expanded = ""
		p.debug.section = debugSectionThreads
		a.openToolWindow(itemDebug)
		a.evaluateDebugOnce(p, expression, printResult)
	}
}

// Only an explicit click on the current draft or selection may invoke an R print
// method. Reopening the output must never rerun the code.
type debugRPrint struct {
	open    bool
	content ui.Field
}

func (entry *debugWatchEntry) printedText() string {
	if entry.failure != "" {
		return entry.failure
	}
	return entry.value
}

func (a *App) canPrintScienceDebugInput(p *project) bool {
	d := &p.debug
	if a.project != p || a.closingProject || p.trust.asking || !p.trust.allowed() || !d.currentRFrame() ||
		d.section != debugSectionThreads || d.busyRLocals() || strings.TrimSpace(d.watch.input) == "" {
		return false
	}
	if d.watch.fieldID.IsZero() {
		return true
	}
	editor := a.debugLocalEditor(d.watch.fieldID)
	return editor == nil || !editor.CompositionActive()
}

func (a *App) printScienceDebugInput(p *project) func() {
	w := &p.debug.watch
	shown, revision := w.input, p.trust.revision
	ready, current := a.canPrintScienceDebugInput(p), a.debugViewActionGuard(p)
	return func() {
		if !ready || !current() || p.trust.revision != revision || w.input != shown || !a.canPrintScienceDebugInput(p) {
			return
		}
		expression := strings.TrimSpace(shown)
		w.recall = nil
		w.rememberExpression(expression)
		a.evaluateDebugOnce(p, expression, true)
	}
}

func (a *App) debugSciencePrintButton(c ui.C, p *project) {
	d, w := &p.debug, &p.debug.watch
	if !d.pausedRFrame() {
		return
	}
	if w.printDraft != w.input {
		w.printDraft = w.input
		w.printVersion++
	}
	key := fmt.Sprintf("r-print/%s/%d/%d/%d/%d", d.activeSession().id, d.vars.selection, d.vars.sourceSerial, w.printVersion, p.trust.revision)
	label := i18n.SharedFormat(a.language(), "desktop.science.debug.evaluateAndPrint", map[string]string{"number": strconv.Itoa(d.vars.frame + 1)})
	ui.Row(c.Key(key)).Shrink(0).Children(func() {
		if a.runToolButton(c, label, icons.ScrollText, a.colors.Accent, !a.canPrintScienceDebugInput(p)) {
			c.After(a.printScienceDebugInput(p))
		}
	})
}

func (a *App) scienceDebugTimeoutHint() string {
	return i18n.SharedFormat(a.language(), "desktop.science.debug.frameTimeout", map[string]string{"stop": a.text.Debug.Stop})
}

func (a *App) debugSciencePrintDialog(c ui.C, p *project, entry *debugWatchEntry) {
	dialog := entry.printed
	lang := a.language()
	title := i18n.Shared(lang, "desktop.science.debug.printedOutput")
	pending := p.debug.pendingRExpression(entry)
	ui.Modal(c.Key("r-print-output-"+entry.request), &dialog.open, title, ui.ModalSpec{Width: 720}, func() {
		ui.Text(c, debugExpressionPreview(entry.expression)).FillWidth().Mono().Ellipsis().OverflowTooltip(entry.expression)
		if entry.request != "" && p.debug.rTimeoutID == entry.request {
			ui.Paragraph(c, a.scienceDebugTimeoutHint(), 3).Color(a.colors.Warning)
		}
		if pending {
			ui.Text(c, i18n.Shared(lang, "desktop.science.debug.evaluating")).Color(a.colors.Subtle)
		} else {
			ui.TextArea(c.Part("output"), &dialog.content, title, "").FillWidth().AutoGrow(22).MaxHeight(max(84, c.Bounds().Height-186))
		}
	}, func() {
		copyLabel := i18n.Shared(lang, "native.copyValue")
		action := "debug.evaluate.copyValue"
		if entry.failure != "" {
			copyLabel = i18n.Shared(lang, "desktop.science.debug.copyMessage")
			action = "debug.evaluate.copyMessage"
		}
		if ui.Button(c.Part("copy"), copyLabel).Icon(icons.Copy).Outline().Disabled(pending || entry.printedText() == "").Clicked() {
			c.After(a.copyDebugEvaluation(p, entry, action, entry.printedText()))
		}
		if ui.Button(c.Part("done"), i18n.Shared(lang, "ui.done")).Clicked() {
			dialog.open = false
		}
	})
}

// File actions use the provider's DAP identifier. Never send an R program to
// whichever unrelated adapter happened to be selected in the Debug window.
func (a *App) debugScienceFile(p *project, d *document) bool {
	provider := scienceSource(p, d)
	if provider == nil || provider.DebugAdapterID == "" {
		return false
	}
	a.requireProjectTrust(p, func() {
		revision := p.trust.revision
		a.whenDebugAdaptersLoaded(p, func() {
			if p != a.project || p.trust.revision != revision || p.selectedDocument(p.docs.group) != d || !p.trust.allowed() || p.debug.activeSession() != nil || p.debug.preparing {
				return
			}
			a.openToolWindow(itemDebug)
			index := slices.IndexFunc(p.debug.adapters, func(adapter debugAdapter) bool {
				return adapter.Declaration.AdapterID == provider.DebugAdapterID && adapter.Declaration.Serves("launch")
			})
			if index < 0 {
				if p.debug.failure == "" {
					p.debug.failure = i18n.Shared(a.language(), "desktop.science.debugMissing")
				}
				return
			}
			p.debug.selectedAdapter = index
			a.startDebug(p)
		})
	})
	return true
}

func canDebugScienceFile(p *project, d *document) bool {
	provider := scienceSource(p, d)
	return provider == &integrations.R && provider.DebugAdapterID != ""
}

// The Debug tool window's Start button launches the chosen adapter
// directly. Ark needs an R file for this action. Rerun retains its own
// script, and title-bar configurations are resolved separately.
func (p *project) debugNeedsRScript() bool {
	d := &p.debug
	if d.selectedAdapter < 0 || d.selectedAdapter >= len(d.adapters) {
		return false
	}
	adapter := d.adapters[d.selectedAdapter].Declaration
	return adapter.AdapterID == integrations.R.DebugAdapterID && adapter.Serves("launch") &&
		!canDebugScienceFile(p, p.selectedDocument(p.docs.group))
}

// Reject an unavailable R launch before saving unrelated editor buffers.
// Rerun checks the original script again, even after another tab was opened.
// The adapter still resolves and checks the paths at the point of use.
func (a *App) checkScienceDebugTarget(p *project, start debugStart) bool {
	if start.request != "launch" || start.adapter.Declaration.AdapterID != integrations.R.DebugAdapterID {
		return false
	}
	if a.closingProject || p.debug.preparing || p.debug.activeSession() != nil {
		return true
	}
	// Keep the original target even if another tab is selected during a
	// save. A closed or replaced tab no longer owns this request. A rerun
	// may start with no open document at all.
	root, revision, generation := p.root, p.trust.revision, p.debug.generation
	target := p.docs.byPath(start.targetPath)
	var scriptRevision int
	if target != nil {
		scriptRevision = target.view.Revision()
	}
	current := func() bool {
		return a.project == p && !a.closingProject && p.root == root && p.trust.allowed() && p.trust.revision == revision &&
			p.debug.generation == generation && p.debug.activeSession() == nil && p.docs.byPath(start.targetPath) == target
	}
	finish := func(workspace *scienceDebugRoot) {
		p.debug.preparing = false
		if !current() {
			return
		}
		if workspace == nil {
			p.debug.failure = i18n.Shared(a.language(), "desktop.science.debug.scriptRequired")
			return
		}
		// Resolving the paths after a save takes another trip off the UI
		// thread. A new disk check or reload can land during that interval.
		if target != nil && (target.saving || target.dirty() || target.conflicted || target.editorComposing() ||
			target.checkPending || target.checking || target.checkFailed || target.view.Revision() != scriptRevision) {
			p.debug.failure = i18n.Shared(a.language(), "desktop.science.debug.scriptChanged")
			return
		}
		start.scienceRoot = workspace
		a.beginDebug(p, start)
	}
	p.debug.preparing = true
	a.background(p, debugOperationTimeout, func(ctx context.Context) func(*App) {
		workspace := resolveScienceDebugScript(root, start.targetPath)
		valid := workspace != nil && ctx.Err() == nil
		return func(a *App) {
			if !current() {
				p.debug.preparing = false
				return
			}
			if !valid {
				finish(nil)
				return
			}
			// A clean tab can keep its text after an unreadable external
			// change. Let a new launch retry that check through the editor.
			if target != nil && target.checkFailed {
				target.checkPending = true
			}
			if !a.projectHasPendingWrites(p) {
				finish(workspace)
				return
			}
			a.saveDebugDocuments(p, func(ok bool) {
				if !ok || !current() {
					p.debug.preparing = false
					return
				}
				// A save may replace the script atomically. Its resolved name
				// and the containing workspace must still match the request.
				a.background(p, debugOperationTimeout, func(ctx context.Context) func(*App) {
					after := resolveScienceDebugScript(root, start.targetPath)
					if after == nil || after.resolved != workspace.resolved || after.script != workspace.script ||
						!os.SameFile(after.info, workspace.info) || ctx.Err() != nil {
						after = nil
					}
					return func(*App) { finish(after) }
				})
			})
		}
	})
	return true
}

// Ark can report a sourced script under the physical project directory
// while the editor keeps the path chosen by the user. Only the workspace
// verified for this launch can relate those two names.
type scienceDebugRoot struct {
	path, resolved, script string
	info                   os.FileInfo
}

func resolveScienceDebugScript(root, script string) *scienceDebugRoot {
	if !filepath.IsAbs(root) || !filepath.IsAbs(script) || integrations.ForSource(script) != &integrations.R {
		return nil
	}
	base, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil
	}
	dir, err := os.Lstat(base)
	if err != nil || !dir.IsDir() {
		return nil
	}
	target, err := filepath.EvalSymlinks(script)
	if err != nil || integrations.ForSource(target) != &integrations.R {
		return nil
	}
	rel, err := filepath.Rel(base, target)
	if err != nil || !filepath.IsLocal(rel) {
		return nil
	}
	info, err := os.Stat(target)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	return &scienceDebugRoot{path: root, resolved: base, script: target, info: dir}
}

// Stop both independent and console-backed R launches. Keep breakpoints
// for the next invocation, including when a project loses trust.
func (a *App) stopScienceDebug(p *project) {
	for _, session := range slices.Clone(p.debug.sessions) {
		if session.adapterID == integrations.R.DebugAdapterID && p.debug.hasSession(session) {
			a.endDebugSession(p, session)
		}
	}
}
