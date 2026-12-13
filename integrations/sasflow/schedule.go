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

// Link is one prerequisite. To is started only after From has completed.
// Link order does not change the serial schedule.
type Link struct {
	From int
	To   int
}

// BlockReason is why a queued step was not started.
// BlockNone means the step was not blocked by a failed prerequisite.
type BlockReason uint8

const (
	BlockNone BlockReason = iota
	BlockPrerequisiteFailed
)

// Schedule is a checked serial order. It does not run code.
// No links keep version-1 index order, and a failure then blocks nobody:
// there is no prerequisite. Explicit links are the only edges.
// Conditional branches and parallel lanes are not represented; Run still
// has one outstanding request.
type Schedule struct {
	count int
	order []int
	pre   [][]int
	post  [][]int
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
	post := make([][]int, count)
	indegree := make([]int, count)
	for _, link := range links {
		if link.From < 0 || link.To < 0 || link.From >= count || link.To >= count {
			return Schedule{}, ErrDangling
		}
		if link.From == link.To {
			return Schedule{}, ErrCycle
		}
		for _, existing := range post[link.From] {
			if existing == link.To {
				return Schedule{}, ErrInvalid
			}
		}
		post[link.From] = append(post[link.From], link.To)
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
			indegree[dependent]--
			if indegree[dependent] == 0 {
				ready[dependent] = true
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
			if !in[dependent] {
				in[dependent] = true
				stack = append(stack, dependent)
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
// A failed step blocks only the dependents this run had queued.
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
	post   [][]int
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
	return Run{
		Index:  nodes[0],
		Token:  token,
		count:  s.count,
		steps:  nodes,
		status: status,
		reason: make([]BlockReason, s.count),
		cause:  cause,
		post:   s.post,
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
// dependents and still dispatches a later step that does not depend on it.
// An empty next stops the rest of the run.
func (r *Run) Finish(token string, ok bool, next string) bool {
	if token == "" || token != r.Token || r.pos < 0 || r.pos >= len(r.steps) {
		return false
	}
	current := r.steps[r.pos]
	if !ok {
		r.status[current] = Failed
		r.blockDependents(current)
	} else {
		r.status[current] = Completed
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

func (r *Run) blockDependents(failed int) {
	seen := make([]bool, r.count)
	stack := []int{failed}
	seen[failed] = true
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, dependent := range r.post[n] {
			if seen[dependent] {
				continue
			}
			seen[dependent] = true
			// Steps outside this run stay Ready for a later run.
			if r.status[dependent] == Queued {
				r.status[dependent] = Skipped
				r.reason[dependent] = BlockPrerequisiteFailed
				r.cause[dependent] = failed
			}
			stack = append(stack, dependent)
		}
	}
}

type storedLink struct {
	From *int `json:"from"`
	To   *int `json:"to"`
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
	}
	return out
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
		links[i] = Link{From: *link.From, To: *link.To}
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
