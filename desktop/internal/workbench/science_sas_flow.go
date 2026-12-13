package workbench

import (
	"errors"
	"slices"
	"strings"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/caovc/openide/integrations/sasflow"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

// The file contains only steps. A run is scoped to one trusted project and
// one live client, even when the user restarts SAS in the same project.
type sasFlowView struct {
	steps []sasflow.Step
	// links are explicit predecessors. An empty list keeps file order.
	links                   []sasflow.Link
	list                    ui.ListState
	listView, wide, compact bool
	preview                 scienceTranscript
	selected                int
	name, revision, pending string
	dirty                   bool
	editor                  *sasStepEditor
	chooseSavePath          func(app.SaveFileOptions) (string, error)

	// run walks file order when links is empty, and the sasflow schedule otherwise.
	run           sasFlowRun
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
	v.run = sasFlowRun{}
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
	v.retargetLinks(index, to)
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
			v.removeStepLinks(index)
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
		if !a.startSASFlow(p, first, end) {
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

// No links keep Sequence: a failure skips every later file step. Explicit
// links use the sasflow schedule, one step at a time. A cycle or dangling
// edge is refused before any step is submitted.
func (a *App) startSASFlow(p *project, first, end int) bool {
	v := &p.science.sasFlowView
	if err := v.beginRun(first, end, core.NewOperation()); err != nil {
		a.operationRejected("sas_flow_run", sasFlowScheduleReason(err))
		a.notifyError(err.Error())
		return false
	}
	return v.run.Token != ""
}

func sasFlowScheduleReason(err error) string {
	switch {
	case errors.Is(err, sasflow.ErrCycle):
		return "cycle"
	case errors.Is(err, sasflow.ErrDangling):
		return "dangling"
	case errors.Is(err, sasflow.ErrLimit):
		return "limit"
	default:
		return "invalid"
	}
}

func (v *sasFlowView) beginRun(first, end int, token string) error {
	count := len(v.steps)
	if v.run.Token != "" || token == "" || count > sasflow.MaxSteps || first < 0 || first >= end || end > count {
		return nil
	}
	if len(v.links) == 0 {
		v.run.Begin(count, first, end, token)
		return nil
	}
	schedule, err := sasflow.NewSchedule(count, v.links)
	if err != nil {
		return err
	}
	if first == 0 && end == count {
		if run, ok := schedule.BeginAll(token); ok {
			v.run.beginSchedule(run)
		}
		return nil
	}
	selected := sasFlowScheduleRange(schedule, first, end)
	if len(selected) == 0 {
		return nil
	}
	// The package can start this exact set: the whole affected closure of
	// the first selected step. Any other file range still runs in schedule
	// order, and a failure blocks only queued downstream steps.
	if affected, affectedErr := schedule.Affected(first); affectedErr == nil && slices.Equal(selected, affected) {
		if run, ok := schedule.Begin(first, token); ok {
			v.run.beginSchedule(run)
		}
		return nil
	}
	v.run.beginOrder(count, selected, v.links, token)
	return nil
}

func sasFlowScheduleRange(schedule sasflow.Schedule, first, end int) []int {
	order := schedule.Order()
	selected := make([]int, 0, end-first)
	for _, step := range order {
		if step >= first && step < end {
			selected = append(selected, step)
		}
	}
	return selected
}

// retargetLinks follows a step moved from index to to.
func (v *sasFlowView) retargetLinks(from, to int) {
	if len(v.links) == 0 || from == to {
		return
	}
	for i := range v.links {
		v.links[i].From = retargetLink(v.links[i].From, from, to)
		v.links[i].To = retargetLink(v.links[i].To, from, to)
	}
}

func retargetLink(endpoint, from, to int) int {
	if endpoint == from {
		return to
	}
	if from < to && endpoint > from && endpoint <= to {
		return endpoint - 1
	}
	if to < from && endpoint >= to && endpoint < from {
		return endpoint + 1
	}
	return endpoint
}

// predecessorOf is the single step that must finish before step, or -1 when
// step has no incoming link. A step keeps at most the predecessor the user
// last chose; other incoming links are replaced when that choice changes.
func (v *sasFlowView) predecessorOf(step int) int {
	for _, link := range v.links {
		if link.To == step {
			return link.From
		}
	}
	return -1
}

// linkWhen is the outcome that opens step's incoming link. No link uses the
// success outcome, which version-1 JSON omits.
func (v *sasFlowView) linkWhen(step int) sasflow.When {
	for _, link := range v.links {
		if link.To == step {
			return link.When
		}
	}
	return sasflow.WhenCompleted
}

// setSASFlowLinkWhen records when the predecessor opens step. WhenFailed
// writes when=failed. WhenCompleted clears that choice so the file omits
// when and the step still runs only after success. Without an incoming link
// there is nothing to write.
func (a *App) setSASFlowLinkWhen(p *project, step int, when sasflow.When) bool {
	if !a.sasFlowProject(p) {
		return false
	}
	v := &p.science.sasFlowView
	if v.locked() || step < 0 || step >= len(v.steps) {
		return false
	}
	if when != sasflow.WhenCompleted && when != sasflow.WhenFailed {
		return false
	}
	index := -1
	for i, link := range v.links {
		if link.To == step {
			index = i
			break
		}
	}
	if index < 0 || v.links[index].When == when {
		return index >= 0
	}
	next := slices.Clone(v.links)
	next[index].When = when
	a.performed("sas.flow.linkWhen", surfaceButton)
	v.links = next
	v.changed(step)
	return true
}

// setSASFlowPredecessor makes from finish before step. from -1 clears that
// predecessor. A cycle or a dangling index is refused with the schedule's
// own error text, and the saved links stay as they were. Replacing the
// predecessor keeps the incoming link's when, so a failure choice is not
// dropped and a success choice does not gain one. Run all already walks
// NewSchedule when any link remains.
func (a *App) setSASFlowPredecessor(p *project, step, from int) bool {
	if !a.sasFlowProject(p) {
		return false
	}
	v := &p.science.sasFlowView
	if v.locked() || step < 0 || step >= len(v.steps) {
		return false
	}
	if from < -1 || from >= len(v.steps) {
		a.performed("sas.flow.predecessor", surfaceButton)
		a.rejectSASFlowPredecessor(sasflow.ErrDangling)
		return false
	}
	when := v.linkWhen(step)
	next := make([]sasflow.Link, 0, len(v.links)+1)
	for _, link := range v.links {
		if link.To != step {
			next = append(next, link)
		}
	}
	if from >= 0 {
		next = append(next, sasflow.Link{From: from, To: step, When: when})
	}
	if slices.Equal(next, v.links) {
		return true
	}
	a.performed("sas.flow.predecessor", surfaceButton)
	if len(next) > 0 {
		if _, err := sasflow.NewSchedule(len(v.steps), next); err != nil {
			a.rejectSASFlowPredecessor(err)
			return false
		}
	}
	v.links = next
	v.changed(step)
	return true
}

func (a *App) rejectSASFlowPredecessor(err error) {
	a.operationRejected("sas_flow_predecessor", sasFlowScheduleReason(err))
	a.notifyError(err.Error())
}

// removeStepLinks drops edges that named the deleted step and closes the gap.
func (v *sasFlowView) removeStepLinks(index int) {
	if len(v.links) == 0 {
		return
	}
	kept := v.links[:0]
	for _, link := range v.links {
		if link.From == index || link.To == index {
			continue
		}
		if link.From > index {
			link.From--
		}
		if link.To > index {
			link.To--
		}
		kept = append(kept, link)
	}
	v.links = kept
}

// sasFlowRun presents one outstanding step. Tests and the unlinked path
// still call Begin, which is file order. A linked run stores the package Run
// or, for a file range the package does not start, that range in schedule order.
type sasFlowRun struct {
	Index    int
	Token    string
	Stopping bool

	mode      sasFlowRunMode
	sequence  sasflow.Sequence
	scheduled sasflow.Run
	order     []int
	pos       int
	status    []sasflow.Status
	post      [][]int
}

type sasFlowRunMode uint8

const (
	sasFlowSequence sasFlowRunMode = iota
	sasFlowSchedule
	sasFlowOrder
)

func (r *sasFlowRun) Begin(count, first, end int, token string) bool {
	if r.Token != "" {
		return false
	}
	if !r.sequence.Begin(count, first, end, token) {
		return false
	}
	r.mode = sasFlowSequence
	r.scheduled = sasflow.Run{}
	r.order, r.status, r.post = nil, nil, nil
	r.pos = 0
	r.pullSequence()
	return true
}

func (r *sasFlowRun) beginSchedule(run sasflow.Run) {
	r.mode = sasFlowSchedule
	r.sequence = sasflow.Sequence{}
	r.scheduled = run
	r.order, r.status, r.post = nil, nil, nil
	r.pos = 0
	r.pullSchedule()
}

func (r *sasFlowRun) beginOrder(count int, order []int, links []sasflow.Link, token string) bool {
	if r.Token != "" || token == "" || len(order) == 0 || count > sasflow.MaxSteps {
		return false
	}
	status := make([]sasflow.Status, count)
	status[order[0]] = sasflow.Executing
	for _, step := range order[1:] {
		status[step] = sasflow.Queued
	}
	// Same edges NewSchedule accepted. A failure walks them and skips only
	// dependents this run had already queued.
	post := make([][]int, count)
	for _, link := range links {
		post[link.From] = append(post[link.From], link.To)
	}
	r.mode = sasFlowOrder
	r.sequence = sasflow.Sequence{}
	r.scheduled = sasflow.Run{}
	r.order = order
	r.pos = 0
	r.status = status
	r.post = post
	r.Index = order[0]
	r.Token = token
	r.Stopping = false
	return true
}

func (r *sasFlowRun) Status(index int) sasflow.Status {
	switch r.mode {
	case sasFlowSchedule:
		return r.scheduled.Status(index)
	case sasFlowOrder:
		if index >= 0 && index < len(r.status) {
			return r.status[index]
		}
		return sasflow.Ready
	default:
		return r.sequence.Status(index)
	}
}

func (r *sasFlowRun) Stop() {
	switch r.mode {
	case sasFlowSchedule:
		r.scheduled.Stop()
		r.pullSchedule()
	case sasFlowOrder:
		if r.Token == "" {
			return
		}
		r.skipQueuedOrder()
	default:
		r.sequence.Stop()
		r.pullSequence()
	}
}

func (r *sasFlowRun) Finish(token string, ok bool, next string) bool {
	switch r.mode {
	case sasFlowSchedule:
		cont := r.scheduled.Finish(token, ok, next)
		r.pullSchedule()
		return cont
	case sasFlowOrder:
		return r.finishOrder(token, ok, next)
	default:
		cont := r.sequence.Finish(token, ok, next)
		r.pullSequence()
		return cont
	}
}

func (r *sasFlowRun) finishOrder(token string, ok bool, next string) bool {
	if token == "" || token != r.Token || r.pos < 0 || r.pos >= len(r.order) {
		return false
	}
	current := r.order[r.pos]
	if !ok {
		r.status[current] = sasflow.Failed
		r.blockQueuedDependents(current)
	} else {
		r.status[current] = sasflow.Completed
	}
	if next == "" {
		r.skipQueuedOrder()
	}
	for !r.Stopping && r.pos+1 < len(r.order) {
		r.pos++
		step := r.order[r.pos]
		if r.status[step] == sasflow.Skipped {
			continue
		}
		r.Index = step
		r.Token = next
		r.status[step] = sasflow.Executing
		return true
	}
	r.Token = ""
	r.Stopping = false
	return false
}

// blockQueuedDependents skips queued transitive successors of failed.
// Steps this run did not queue stay Ready, including independent later steps.
func (r *sasFlowRun) blockQueuedDependents(failed int) {
	if failed < 0 || failed >= len(r.post) {
		return
	}
	seen := make([]bool, len(r.post))
	stack := []int{failed}
	seen[failed] = true
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, dependent := range r.post[n] {
			if dependent < 0 || dependent >= len(seen) || seen[dependent] {
				continue
			}
			seen[dependent] = true
			if dependent < len(r.status) && r.status[dependent] == sasflow.Queued {
				r.status[dependent] = sasflow.Skipped
			}
			stack = append(stack, dependent)
		}
	}
}

func (r *sasFlowRun) skipQueuedOrder() {
	r.Stopping = true
	for _, step := range r.order {
		if r.status[step] == sasflow.Queued {
			r.status[step] = sasflow.Skipped
		}
	}
}

func (r *sasFlowRun) pullSequence() {
	r.Index = r.sequence.Index
	r.Token = r.sequence.Token
	r.Stopping = r.sequence.Stopping
}

func (r *sasFlowRun) pullSchedule() {
	r.Index = r.scheduled.Index
	r.Token = r.scheduled.Token
	r.Stopping = r.scheduled.Stopping
}
