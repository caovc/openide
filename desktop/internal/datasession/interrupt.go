package datasession

import (
	"context"
	"encoding/json"
	"runtime"
	"sync"

	"github.com/caovc/openide/desktop/internal/buildprocess"
	"github.com/caovc/openide/integrations"
)

// Interrupt belongs to a single submission. A click during process startup or
// stdin writes waits for R's execution frame. A delayed click cannot migrate
// to a later submission, even in the same process.
type Interrupt struct {
	client                *Client
	ready                 chan struct{}
	mu                    sync.Mutex
	process               *buildprocess.Process
	requestID             int
	pending               *InputRequest
	inputTokens           map[string]struct{}
	armed, sent, finished bool
}

// TakeInterrupt detaches the transport handle from a completed request.
// An accepted table can retain and replay its query long after this read.
func (r *Request) TakeInterrupt() *Interrupt {
	handle := r.interrupt
	r.interrupt = nil
	return handle
}

func (r Request) interruptible() bool {
	if r.Op == "objectFind" {
		// Only a user search in a live variables tree owns this local
		// token. Neither an agent request nor a refresh can claim it.
		return r.FindToken != 0 && r.Silent && r.Name != "" && r.Query != "" && r.Code == "" &&
			r.AgentCall == "" && r.FlowStep == "" && r.PreviewID == ""
	}
	if r.Op == "table" || r.Op == "refreshTable" {
		if r.Name == "" || r.PreviewID != "" || r.Environment != "" || len(r.ObjectPath) != 0 || len(r.ObjectMembers) != 0 ||
			r.AgentCall != "" || r.FlowStep != "" || r.ScrollRows || r.ExportWindow || r.ExportStart {
			return false
		}
		return r.Op == "table" && !r.Silent || r.Op == "refreshTable" && r.StableOnly && r.Refresh
	}
	return r.Op == "execute" || r.Op == "importPreview" || r.Op == "connectionPreview" || r.Op == "loadAll" && r.Load
}

// PrepareInterrupt opts an execution, a read-only preview, a named table
// read, an object search or an in-session package load into the readiness handshake.
// Ark accepts a control frame on every platform. Legacy Rscript requires SIGINT.
func (c *Client) PrepareInterrupt(req *Request) *Interrupt {
	if c.provider != &integrations.R || !req.interruptible() || c.ctx.Err() != nil {
		return nil
	}
	if c.ark == nil && (req.Op == "loadAll" || runtime.GOOS != "linux" && runtime.GOOS != "darwin") {
		return nil
	}
	req.interrupt = &Interrupt{client: c, ready: make(chan struct{})}
	return req.interrupt
}

func (t *Interrupt) arm(pid int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.armed || t.finished {
		return
	}
	// A custom launcher can spawn R as a descendant. Never trust a PID
	// supplied over the wire to select a target, or signal the launcher.
	if p := t.client.process; pid > 0 && p.Pid() == pid {
		t.process = p
		// exchange has validated the response ID and still owns client.mu.
		t.requestID = t.client.next
	}
	t.armed = true
	close(t.ready)
}

func (t *Interrupt) finish() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.armed && !t.finished {
		close(t.ready)
	}
	t.finished, t.process = true, nil
	t.pending, t.inputTokens = nil, nil
}

// Send waits off the UI thread for the matching execution to start. A
// completed or closed request is a no-op. Serialize the signal with finish
// before Do can release the session for the next request.
func (t *Interrupt) Send(ctx context.Context) error {
	select {
	case <-t.ready:
	case <-t.client.ctx.Done():
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.finished || t.sent || t.client.ctx.Err() != nil {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if t.process == nil {
		return ErrUnavailable
	}
	if t.client.ark != nil {
		// The execution frame was fully written before readiness. finish
		// takes this lock before the next exchange can write to stdin.
		control := struct {
			Op string `json:"op"`
			ID int    `json:"id"`
		}{"arkInterrupt", t.requestID}
		if err := json.NewEncoder(t.client.in).Encode(control); err != nil {
			t.client.Close() // Never reuse a pipe after a partial control frame.
			return err
		}
	} else if err := t.process.Interrupt(); err != nil {
		return err
	}
	t.sent = true
	t.pending = nil
	return nil
}
