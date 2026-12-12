package workbench

import (
	"slices"
	"strings"

	"github.com/1lck/Lithe-IDEA/desktop/internal/core"
	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/caovc/openide/integrations/sasflow"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

// The file contains only steps. A run is scoped to one trusted project and
// one live client, even when the user restarts SAS in the same project.
type sasFlowView struct {
	steps                   []sasflow.Step
	list                    ui.ListState
	listView, wide, compact bool
	preview                 scienceTranscript
	selected                int
	name, revision, pending string
	dirty                   bool
	editor                  *sasStepEditor
	chooseSavePath          func(app.SaveFileOptions) (string, error)

	run           sasflow.Sequence
	submissions   []string
	client        *datasession.Client
	trustRevision uint64
}

type sasStepEditor struct {
	open    bool
	index   int
	name    string
	code    ui.Field
	problem string
}

func (v sasFlowView) stopped() sasFlowView {
	// Trust revocation and interpreter shutdown invalidate remote work,
	// but a locally edited step is still a user document.
	v.pending, v.revision = "", core.NewOperation()
	v.resetRun()
	return v
}

func (v *sasFlowView) resetRun() {
	v.run = sasflow.Sequence{}
	v.submissions = nil
	v.client = nil
	v.trustRevision = 0
}

func (v *sasFlowView) locked() bool {
	return v.pending != "" || v.run.Token != "" || v.editor != nil
}

func (v *sasFlowView) selectStep(index int) {
	if index < 0 || index >= len(v.steps) {
		v.selected = -1
		v.list.Select(-1)
		return
	}
	v.selected = index
	v.list.Select(index)
	if index == len(v.steps)-1 {
		// Switching from compact rows to nodes changes the content height.
		// Follow the end while Viva measures it, even when the previous
		// viewport would clamp a centered request to a much smaller offset.
		v.list.ScrollToEnd()
		return
	}
	v.list.ScrollTo(index, ui.ListCenter)
}

func (v *sasFlowView) changed(index int) {
	v.resetRun()
	v.preview = scienceTranscript{}
	v.dirty = true
	v.revision = core.NewOperation()
	v.selectStep(index)
}

func (v *sasFlowView) move(index, delta int) {
	to := index + delta
	if v.locked() || index < 0 || index >= len(v.steps) || to < 0 || to >= len(v.steps) || index == to {
		return
	}
	step := v.steps[index]
	v.steps = slices.Insert(slices.Delete(v.steps, index, index+1), to, step)
	v.changed(to)
}

// Viva reports the insertion gap before the original row at "to". Count
// that gap after removing the dragged row, leaving all other steps in order.
func (v *sasFlowView) reorder(rows []int, to int) {
	if len(rows) != 1 {
		return
	}
	if to > rows[0] {
		to--
	}
	v.move(rows[0], to-rows[0])
}

func (v *sasFlowView) switchView(list bool) {
	if v.listView != list {
		v.listView = list
		// Heights and scroll estimates belong to the old representation.
		v.list = ui.ListState{}
		v.selectStep(v.selected)
	}
}

func (v *sasFlowView) put(index int, step sasflow.Step) bool {
	if v.locked() || !step.Valid() || !sasflow.Fits(v.steps, index, step) {
		return false
	}
	if index == len(v.steps) {
		v.steps = append(v.steps, step)
	} else {
		v.steps[index] = step
	}
	v.changed(index)
	return true
}

func (v *sasFlowView) edit(index int) {
	if v.locked() || index < 0 || index > len(v.steps) || index >= sasflow.MaxSteps {
		return
	}
	draft := &sasStepEditor{open: true, index: index}
	if index < len(v.steps) {
		draft.name = v.steps[index].Title
		draft.code.SetText(v.steps[index].Code)
	}
	v.editor = draft
}

func (a *App) sasFlowProject(p *project) bool {
	return p != nil && p == a.project && !p.standalone && p.remote == nil &&
		p.ctx != nil && p.ctx.Err() == nil && p.science.active() == &integrations.SAS
}

func (a *App) addSASFlowStep(p *project, title, code string) {
	if !a.sasFlowProject(p) {
		return
	}
	v := &p.science.sasFlowView
	lang := a.language()
	if v.locked() {
		a.notify(i18n.Shared(lang, "desktop.science.busy"))
		return
	}
	step := sasflow.Step{Title: strings.TrimSpace(title), Code: code}
	if !step.Valid() {
		a.notify(i18n.Shared(lang, "desktop.sasFlow.invalid"))
		return
	}
	if !v.put(len(v.steps), step) {
		a.notify(i18n.Shared(lang, "desktop.sasFlow.limit"))
		return
	}
	if p.scienceLayout.expanded != "" {
		p.scienceLayout.expanded = itemScienceHelp
	}
	a.openToolWindow(itemScienceHelp)
}

func (a *App) removeSASFlowStep(p *project, index int) {
	v := &p.science.sasFlowView
	if v.locked() || index < 0 || index >= len(v.steps) {
		return
	}
	lang, revision := a.language(), v.revision
	label := i18n.Shared(lang, "desktop.sasFlow.remove")
	a.prompts.queue = append(a.prompts.queue, &pluginPrompt{
		title: label, text: i18n.SharedFormat(lang, "desktop.sasFlow.removeText", map[string]string{"name": v.steps[index].Title}),
		actions: []string{i18n.Shared(lang, "ui.cancel"), label},
		onAnswer: func(choice *int) {
			if choice == nil || *choice != 1 || !a.sasFlowProject(p) || v.revision != revision || v.locked() {
				return
			}
			v.steps = slices.Delete(v.steps, index, index+1)
			v.changed(min(index, len(v.steps)-1))
		},
	})
}

func (a *App) runSASFlow(p *project, first, end int) {
	if !a.sasFlowProject(p) || p.science.busy {
		return
	}
	v := &p.science.sasFlowView
	if v.locked() {
		return
	}
	revision, client := v.revision, p.science.client
	a.requireProjectTrust(p, func() {
		if !a.sasFlowProject(p) || !p.trust.allowed() || p.science.busy || v.locked() ||
			v.revision != revision || p.science.client != client {
			return
		}
		if !v.run.Begin(len(v.steps), first, end, core.NewOperation()) {
			return
		}
		v.trustRevision = p.trust.revision
		a.dispatchSASFlow(p)
	})
}

// Only called synchronously after the initial trust decision or a matching
// successful response. No queued background work can resume a stopped flow.
func (a *App) dispatchSASFlow(p *project) {
	v := &p.science.sasFlowView
	v.selectStep(v.run.Index)
	a.sendScience(p, datasession.Request{Op: "execute", Code: v.steps[v.run.Index].Code, Complete: true, FlowStep: v.run.Token})
	v.client = p.science.client
	if !p.science.busy || v.client == nil {
		if v.run.Index < len(v.submissions) {
			v.submissions[v.run.Index] = ""
		}
		v.run.Finish(v.run.Token, false, "")
		v.client = nil
	}
}

func (a *App) sasFlowFinished(p *project, req datasession.Request, reply datasession.Response, err error) {
	if req.Op != "execute" || req.FlowStep == "" || p == nil {
		return
	}
	v := &p.science.sasFlowView
	if req.FlowStep != v.run.Token {
		return
	}
	if !a.sasFlowProject(p) || !p.trust.allowed() || p.trust.revision != v.trustRevision ||
		p.science.busy || v.client == nil || err == nil && p.science.client != v.client {
		v.resetRun()
		return
	}
	ok := err == nil && reply.OK && reply.Error == ""
	if len(v.submissions) != len(v.steps) {
		v.submissions = make([]string, len(v.steps))
	}
	v.submissions[v.run.Index] = req.FlowStep
	if !ok {
		// A user may have browsed away while this request was in flight.
		v.selectStep(v.run.Index)
	}
	if !v.run.Finish(req.FlowStep, ok, core.NewOperation()) {
		v.client = nil
		return
	}
	a.dispatchSASFlow(p)
}

// The bounded history can evict entries and may contain identical programs.
// Only the matching dispatch can supply a step's report or diagnostics.
func (s *scienceState) sasStepResult(index int) int {
	v := &s.sasFlowView
	if index < 0 || index >= len(v.submissions) || v.submissions[index] == "" {
		return -1
	}
	if status := v.run.Status(index); status != sasflow.Completed && status != sasflow.Failed {
		return -1
	}
	return slices.IndexFunc(s.sasResults.items, func(item sasSubmission) bool {
		return item.flowStep == v.submissions[index]
	})
}

func (a *App) openSASStepResult(p *project, index int) {
	if !a.sasFlowProject(p) {
		return
	}
	s := &p.science
	at := s.sasStepResult(index)
	if at < 0 {
		return
	}
	r := &s.sasResults
	r.selected, r.tab = at, r.items[at].defaultTab()
	if s.sasFlowView.run.Status(index) == sasflow.Failed {
		r.tab = sasLog
	} else if r.tab == sasReport {
		a.setScienceWidget(p, r.items[at].html)
	}
	a.selectScienceTool(p, itemScienceViewer)
}
