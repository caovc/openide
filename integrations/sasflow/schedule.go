package sasflow

import (
	"bytes"
	"encoding/json"
	"errors"
	"unicode/utf8"
)

const maxLinks = MaxSteps * (MaxSteps - 1)

var (
	ErrCycle    = errors.New("SAS flow dependency cycle")
	ErrDangling = errors.New("SAS flow dangling dependency")
)

// When selects the predecessor outcome that opens a link.
// WhenCompleted is the zero value: the successor runs after success and is
// blocked after failure. Version-1 JSON omits that value.
// WhenFailed runs the successor only after the predecessor fails.
type When uint8

const (
	WhenCompleted When = iota
	WhenFailed
)

const whenFailedToken = "failed"

// Link is one prerequisite. To starts only after From finishes with When.
// Link order does not change the serial schedule. One pair of steps has
// at most one link, so the two outcomes name different successors.
type Link struct {
	From int
	To   int
	When When
}

// BlockReason is why a queued step was not started.
// BlockNone means the step was not blocked by a failed prerequisite or an
// untaken branch. Stop leaves this reason in place.
type BlockReason uint8

const (
	BlockNone BlockReason = iota
	BlockPrerequisiteFailed
	BlockBranchNotTaken
)

// successor is one outgoing edge. step is the dependent index.
type successor struct {
	step int
	when When
}

// Schedule is a checked serial order. It does not run code.
// No links keep version-1 index order, and a failure then blocks nobody:
// there is no prerequisite. Explicit links are the only edges.
// Each link admits one predecessor outcome. The other outcome skips that
// branch. Parallel lanes are not represented; Run still has one outstanding
// request. A node reached only through the skipped outcome is skipped too.
// A node with another incoming link from the taken outcome stays queued:
// the exclusive branches meet at that join, which then runs serially.
type Schedule struct {
	count int
	order []int
	pre   [][]int
	post  [][]successor
}

// NewSchedule rejects cycles, dangling endpoints, and duplicate edges.
// The smallest ready step index is taken each time, so two tasks that
// depend on one input keep their index order.
func NewSchedule(count int, links []Link) (Schedule, error) {
	if count > MaxSteps || len(links) > maxLinks {
		return Schedule{}, ErrLimit
	}
	if count < 0 {
		return Schedule{}, ErrInvalid
	}
	pre := make([][]int, count)
	post := make([][]successor, count)
	indegree := make([]int, count)
	for _, link := range links {
		if link.From < 0 || link.To < 0 || link.From >= count || link.To >= count {
			return Schedule{}, ErrDangling
		}
		if link.From == link.To {
			return Schedule{}, ErrCycle
		}
		if link.When != WhenCompleted && link.When != WhenFailed {
			return Schedule{}, ErrInvalid
		}
		for _, existing := range post[link.From] {
			if existing.step == link.To {
				return Schedule{}, ErrInvalid
			}
		}
		post[link.From] = append(post[link.From], successor{step: link.To, when: link.When})
		pre[link.To] = append(pre[link.To], link.From)
		indegree[link.To]++
	}
	ready := make([]bool, count)
	for i := range indegree {
		if indegree[i] == 0 {
			ready[i] = true
		}
	}
	order := make([]int, 0, count)
	for len(order) < count {
		next := -1
		for i := range ready {
			if ready[i] {
				next = i
				break
			}
		}
		if next < 0 {
			return Schedule{}, ErrCycle
		}
		ready[next] = false
		order = append(order, next)
		for _, dependent := range post[next] {
			indegree[dependent.step]--
			if indegree[dependent.step] == 0 {
				ready[dependent.step] = true
			}
		}
	}
	return Schedule{count: count, order: order, pre: pre, post: post}, nil
}

// Order is the serial schedule. The result is a copy.
func (s Schedule) Order() []int {
	return append([]int(nil), s.order...)
}

// Affected is the list to show before running start. It contains start,
// every transitive dependent, and every prerequisite those nodes need.
// Both outcomes of a branch are included: the result is not known yet.
// Another task that only shares an upstream input is left out.
func (s Schedule) Affected(start int) ([]int, error) {
	if start < 0 || start >= s.count {
		return nil, ErrDangling
	}
	in := make([]bool, s.count)
	in[start] = true
	stack := []int{start}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, dependent := range s.post[n] {
			if !in[dependent.step] {
				in[dependent.step] = true
				stack = append(stack, dependent.step)
			}
		}
	}
	for {
		added := false
		for step := range in {
			if !in[step] {
				continue
			}
			for _, prerequisite := range s.pre[step] {
				if !in[prerequisite] {
					in[prerequisite] = true
					added = true
				}
			}
		}
		if !added {
			break
		}
	}
	out := make([]int, 0)
	for _, step := range s.order {
		if in[step] {
			out = append(out, step)
		}
	}
	return out, nil
}

// Run walks a serial schedule one request at a time.
// A failed step blocks only the success-outcome dependents this run had
// queued. A successor linked for that failure stays queued.
type Run struct {
	Index    int
	Token    string
	Stopping bool

	count  int
	steps  []int
	pos    int
	status []Status
	reason []BlockReason
	cause  []int
	post   [][]successor
	// pre lists incoming links. successor.step is the predecessor.
	pre [][]successor
}

// BeginAll queues the whole serial order.
func (s Schedule) BeginAll(token string) (Run, bool) {
	if token == "" || len(s.order) == 0 {
		return Run{}, false
	}
	return s.start(append([]int(nil), s.order...), token), true
}

// Begin queues Affected(start). It returns false when token is empty,
// nothing would run, or start is outside the schedule.
func (s Schedule) Begin(start int, token string) (Run, bool) {
	nodes, err := s.Affected(start)
	if err != nil || token == "" || len(nodes) == 0 {
		return Run{}, false
	}
	return s.start(nodes, token), true
}

func (s Schedule) start(nodes []int, token string) Run {
	status := make([]Status, s.count)
	status[nodes[0]] = Executing
	for _, step := range nodes[1:] {
		status[step] = Queued
	}
	cause := make([]int, s.count)
	for i := range cause {
		cause[i] = -1
	}
	pre := make([][]successor, s.count)
	for from, edges := range s.post {
		for _, edge := range edges {
			pre[edge.step] = append(pre[edge.step], successor{step: from, when: edge.when})
		}
	}
	return Run{
		Index:  nodes[0],
		Token:  token,
		count:  s.count,
		steps:  nodes,
		status: status,
		reason: make([]BlockReason, s.count),
		cause:  cause,
		post:   s.post,
		pre:    pre,
	}
}

func (r *Run) Status(index int) Status {
	if index >= 0 && index < len(r.status) {
		return r.status[index]
	}
	return Ready
}

// Reason reports a prerequisite block. The int is the failed step, or -1.
func (r *Run) Reason(index int) (BlockReason, int) {
	if index < 0 || index >= len(r.reason) {
		return BlockNone, -1
	}
	return r.reason[index], r.cause[index]
}

// Stop skips steps that have not started. It does not change the step
// already in flight, and it does not relabel a prerequisite failure.
func (r *Run) Stop() {
	if r.Token == "" {
		return
	}
	r.Stopping = true
	for _, step := range r.steps {
		if r.status[step] == Queued {
			r.status[step] = Skipped
		}
	}
}

// Finish accepts only the outstanding token. A failure blocks queued
// successors that continue after success, and still dispatches a successor
// linked for that failure. A success skips successors linked only for
// failure. An empty next stops the rest of the run, including either branch.
func (r *Run) Finish(token string, ok bool, next string) bool {
	if token == "" || token != r.Token || r.pos < 0 || r.pos >= len(r.steps) {
		return false
	}
	current := r.steps[r.pos]
	if !ok {
		r.status[current] = Failed
		r.closeBranch(current, BlockPrerequisiteFailed, WhenCompleted)
	} else {
		r.status[current] = Completed
		r.closeBranch(current, BlockBranchNotTaken, WhenFailed)
	}
	if next == "" {
		r.Stop()
	}
	for !r.Stopping && r.pos+1 < len(r.steps) {
		r.pos++
		step := r.steps[r.pos]
		if r.status[step] == Skipped {
			continue
		}
		r.Index = step
		r.Token = next
		r.status[step] = Executing
		return true
	}
	r.Token = ""
	r.Stopping = false
	return false
}

// closeBranch skips the outcome named by atOrigin, then every queued
// successor that can no longer run. A join stays queued when an incoming
// link from the taken outcome can still open and no other success link has
// failed. A step that is not Queued keeps its status and reason, so Stop is
// not relabeled and a step outside this run stays Ready.
func (r *Run) closeBranch(origin int, reason BlockReason, atOrigin When) {
	closed := r.closedRegion(origin, atOrigin)
	keep := make([]bool, r.count)
	changed := true
	for changed {
		changed = false
		for step := range closed {
			if !closed[step] || keep[step] || r.status[step] != Queued {
				continue
			}
			if r.branchStillOpen(step, origin, reason, atOrigin, closed, keep) {
				keep[step] = true
				changed = true
			}
		}
	}
	for step := range closed {
		if closed[step] && !keep[step] && r.status[step] == Queued {
			r.status[step] = Skipped
			r.reason[step] = reason
			r.cause[step] = origin
		}
	}
}

// closedRegion is every step reached by the outcome atOrigin at origin,
// then by any link. The origin itself is not included.
func (r *Run) closedRegion(origin int, atOrigin When) []bool {
	closed := make([]bool, r.count)
	stack := make([]int, 0)
	for _, edge := range r.post[origin] {
		if edge.when != atOrigin || closed[edge.step] {
			continue
		}
		closed[edge.step] = true
		stack = append(stack, edge.step)
	}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, edge := range r.post[n] {
			if closed[edge.step] {
				continue
			}
			closed[edge.step] = true
			stack = append(stack, edge.step)
		}
	}
	return closed
}

// branchStillOpen reports whether step can still run after this outcome
// closes. One failed success link blocks it, unless that link is the
// exclusive outcome this decision did not take and the taken outcome can
// still reach the step.
func (r *Run) branchStillOpen(step, origin int, reason BlockReason, atOrigin When, closed, keep []bool) bool {
	live := false
	for _, edge := range r.pre[step] {
		if r.edgeHardFail(step, edge, origin, reason, atOrigin, closed, keep) {
			return false
		}
		if r.edgeCanOpen(edge, closed, keep) {
			live = true
		}
	}
	return live
}

func (r *Run) edgeCanOpen(edge successor, closed, keep []bool) bool {
	pred := edge.step
	if closed[pred] && !keep[pred] {
		return false
	}
	if keep[pred] || r.status[pred] == Queued || r.status[pred] == Executing {
		return true
	}
	return (r.status[pred] == Completed && edge.when == WhenCompleted) ||
		(r.status[pred] == Failed && edge.when == WhenFailed)
}

// edgeHardFail is a success link whose predecessor did not succeed.
// The link is waived when the predecessor sits on the outcome this
// decision did not take and another incoming link is on the outcome it did.
func (r *Run) edgeHardFail(step int, edge successor, origin int, reason BlockReason, atOrigin When, closed, keep []bool) bool {
	if edge.when != WhenCompleted || keep[edge.step] {
		return false
	}
	pred := edge.step
	failed := r.status[pred] == Failed ||
		(r.status[pred] == Skipped && r.reason[pred] == BlockPrerequisiteFailed) ||
		(closed[pred] && r.status[pred] == Queued && reason == BlockPrerequisiteFailed)
	if !failed {
		return false
	}
	return !r.exclusiveAlternativeOpen(step, pred, origin, atOrigin, closed, keep)
}

func (r *Run) exclusiveAlternativeOpen(step, pred, origin int, atOrigin When, closed, keep []bool) bool {
	decision, taken, ok := r.decisionOf(pred, origin, atOrigin, closed)
	if !ok {
		return false
	}
	reached := r.reachedByTaken(decision, taken)
	reached[decision] = true
	for _, edge := range r.pre[step] {
		if edge.step == pred || !reached[edge.step] {
			continue
		}
		if edge.step == decision && edge.when != taken {
			continue
		}
		if r.edgeCanOpen(edge, closed, keep) {
			return true
		}
	}
	return false
}

func (r *Run) decisionOf(pred, origin int, atOrigin When, closed []bool) (int, When, bool) {
	if closed[pred] && r.status[pred] != Failed && r.status[pred] != Completed && r.status[pred] != Skipped {
		if r.status[origin] == Failed && atOrigin == WhenCompleted {
			return origin, WhenFailed, true
		}
		if r.status[origin] == Completed && atOrigin == WhenFailed {
			return origin, WhenCompleted, true
		}
		return 0, 0, false
	}
	switch r.status[pred] {
	case Failed:
		return pred, WhenFailed, true
	case Completed:
		return pred, WhenCompleted, true
	case Skipped:
		cause := r.cause[pred]
		if cause < 0 || cause >= r.count {
			return 0, 0, false
		}
		switch r.status[cause] {
		case Failed:
			return cause, WhenFailed, true
		case Completed:
			return cause, WhenCompleted, true
		default:
			return 0, 0, false
		}
	default:
		return 0, 0, false
	}
}

func (r *Run) reachedByTaken(origin int, taken When) []bool {
	reached := make([]bool, r.count)
	stack := make([]int, 0)
	for _, edge := range r.post[origin] {
		if edge.when != taken || reached[edge.step] {
			continue
		}
		reached[edge.step] = true
		stack = append(stack, edge.step)
	}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, edge := range r.post[n] {
			if reached[edge.step] {
				continue
			}
			reached[edge.step] = true
			stack = append(stack, edge.step)
		}
	}
	return reached
}

// storedWhen is the on-disk outcome. A missing or empty field stays
// WhenCompleted and is omitted on write. JSON null is rejected; encoding/json
// would otherwise ignore null for a string and keep the success outcome.
type storedWhen string

func (w *storedWhen) UnmarshalJSON(data []byte) error {
	if bytes.Equal(data, []byte("null")) {
		return ErrInvalid
	}
	var token string
	if err := json.Unmarshal(data, &token); err != nil {
		return err
	}
	if _, err := parseWhen(token); err != nil {
		return err
	}
	*w = storedWhen(token)
	return nil
}

type storedLink struct {
	From *int       `json:"from"`
	To   *int       `json:"to"`
	When storedWhen `json:"when,omitempty"`
}

type flowDocument struct {
	Version int          `json:"version"`
	Steps   []Step       `json:"steps"`
	Links   []storedLink `json:"links,omitempty"`
}

// EncodeFlow writes a version-1 flow. With no links the bytes match Encode.
// Cycles, dangling links, and duplicate edges are rejected.
func EncodeFlow(steps []Step, links []Link) ([]byte, error) {
	if len(links) == 0 {
		return Encode(steps)
	}
	if err := validate(steps); err != nil {
		return nil, err
	}
	if _, err := NewSchedule(len(steps), links); err != nil {
		return nil, err
	}
	if steps == nil {
		steps = []Step{}
	}
	data, err := json.MarshalIndent(flowDocument{Version: 1, Steps: steps, Links: storedLinks(links)}, "", "  ")
	if err != nil {
		return nil, err
	}
	if len(data) >= MaxFileBytes {
		return nil, ErrLimit
	}
	return append(data, '\n'), nil
}

func storedLinks(links []Link) []storedLink {
	out := make([]storedLink, len(links))
	nums := make([]int, len(links)*2)
	for i := range links {
		nums[i*2] = links[i].From
		nums[i*2+1] = links[i].To
		out[i].From = &nums[i*2]
		out[i].To = &nums[i*2+1]
		if links[i].When == WhenFailed {
			out[i].When = whenFailedToken
		}
	}
	return out
}

func parseWhen(token string) (When, error) {
	switch token {
	case "":
		return WhenCompleted, nil
	case whenFailedToken:
		return WhenFailed, nil
	default:
		return 0, ErrInvalid
	}
}

// DecodeFlow reads a version-1 flow. A missing or empty link list is nil.
// Decode still rejects files that contain links, so a step-only reader
// cannot drop them when it saves. A compact file that would not fit in the
// indented editor form is rejected, including the link text.
func DecodeFlow(data []byte) ([]Step, []Link, error) {
	if len(data) > MaxFileBytes {
		return nil, nil, ErrLimit
	}
	var document flowDocument
	reader := json.NewDecoder(bytes.NewReader(data))
	reader.DisallowUnknownFields()
	if !utf8.Valid(data) || !json.Valid(data) || reader.Decode(&document) != nil || document.Version != 1 || document.Steps == nil {
		return nil, nil, ErrInvalid
	}
	if err := validate(document.Steps); err != nil {
		return nil, nil, err
	}
	if len(document.Links) == 0 {
		return document.Steps, nil, nil
	}
	links := make([]Link, len(document.Links))
	for i, link := range document.Links {
		if link.From == nil || link.To == nil {
			return nil, nil, ErrInvalid
		}
		when, err := parseWhen(string(link.When))
		if err != nil {
			return nil, nil, err
		}
		links[i] = Link{From: *link.From, To: *link.To, When: when}
	}
	if _, err := NewSchedule(len(document.Steps), links); err != nil {
		return nil, nil, err
	}
	// Saving must still fit after indentation and HTML escaping.
	if _, err := EncodeFlow(document.Steps, links); err != nil {
		return nil, nil, err
	}
	return document.Steps, links, nil
}
