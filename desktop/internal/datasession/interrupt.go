package datasession

import (
	"context"
	"runtime"
	"sync"

	"github.com/1lck/Lithe-IDEA/desktop/internal/buildprocess"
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
	armed, sent, finished bool
}

// PrepareInterrupt opts this execute request into the R readiness handshake.
// Windows has no equivalent of SIGINT targeted at one owned Rscript process.
func (c *Client) PrepareInterrupt(req *Request) *Interrupt {
	if (runtime.GOOS != "linux" && runtime.GOOS != "darwin") || c.provider != &integrations.R || req.Op != "execute" || c.ctx.Err() != nil {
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
	if err := t.process.Interrupt(); err != nil {
		return err
	}
	t.sent = true
	return nil
}
