package main

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/caovc/openide/integrations/rcode"
)

// While the desktop has the console reserved, DAP bytes travel on the
// existing private pipes. No published endpoint, kernel key or second
// process is needed. Only the adapter ever receives these control frames.
type consoleDebugOutput struct {
	c  *console
	id int
}

func (out consoleDebugOutput) Write(data []byte) (int, error) {
	n := 0
	for len(data) > 0 {
		part := data[:min(len(data), 64<<10)]
		frame, err := json.Marshal(struct {
			ID    int    `json:"id"`
			Debug []byte `json:"debug"`
		}{out.id, part})
		if err != nil {
			return n, err
		}
		if err := out.c.reply(frame); err != nil {
			return n, err
		}
		n += len(part)
		data = data[len(part):]
	}
	return n, nil
}

func (c *console) runDebug(ctx context.Context, id int, p ports, proc *os.Process) error {
	reader, writer := io.Pipe()
	defer writer.Close()
	boot, stop := context.WithTimeout(ctx, 20*time.Second)
	defer stop()
	result := make(chan error, 1)
	go func() {
		defer reader.Close()
		s := session{id: rand.Text(), key: c.session.key}
		result <- s.debug(ctx, boot, p, nil, reader, consoleDebugOutput{c, id}, true, proc)
	}()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-c.failures:
			return err
		case <-c.incoming: // IOPub statuses are handled by the debugger.
		case err := <-result:
			if err != nil {
				fmt.Fprintln(os.Stderr, "Ark could not complete the R debugging session")
			}
			return c.reply([]byte(fmt.Sprintf(`{"id":%d,"ok":%t}`, id, err == nil)))
		case req, ok := <-c.requests:
			if !ok {
				return io.EOF
			}
			if req.ID < id && req.debugPart() {
				continue
			}
			if req.ID != id {
				return errors.New("unexpected request while debugging R")
			}
			switch req.Op {
			case "arkDebugInput":
				var data struct {
					Debug []byte `json:"debug"`
				}
				if json.Unmarshal(req.data, &data) != nil || len(data.Debug) == 0 || len(data.Debug) > 64<<10 {
					return errors.New("invalid R debug input")
				}
				if _, err := writer.Write(data.Debug); err != nil && !errors.Is(err, io.ErrClosedPipe) {
					return err
				}
			case "arkDebugEnd":
				_ = writer.Close()
			default:
				return errors.New("unexpected command while debugging R")
			}
		}
	}
}

//go:embed console_evaluate.R
var consoleEvaluationHelper string

// Only let the helper evaluate control flow. Even entering the helper
// would look up :: in the selected frame. That can invoke an active
// binding for a comment, string literal or an ordinary function body.
func consoleEvaluation(raw string) string {
	expr, print := strings.CutPrefix(raw, "/print ")
	if plain, ok := rcode.PausedExpression(expr); ok && plain == expr {
		return raw
	}
	wrapped := strings.TrimSpace(consoleEvaluationHelper) + "(" + strconv.Quote(expr) + ")"
	if print {
		return "/print " + wrapped
	}
	return wrapped
}

type consoleDebug struct {
	paths        map[string]struct{}
	started      bool
	stopRequest  dapMessage
	pending      [][]byte
	pendingBytes int
}

// Evaluate occupies Ark's control thread. Keep subsequent watches and
// execution controls here in arrival order so that Stop or EOF discards
// unsent expressions instead of running them after the first interrupt.
// Bound the queue by both request count and serialized bytes.
func (c *consoleDebug) enqueue(req dapMessage) bool {
	if len(c.pending) >= 512 {
		return false
	}
	data, err := json.Marshal(req)
	if err != nil || len(data) > maxDAPFrame-c.pendingBytes {
		return false
	}
	c.pending = append(c.pending, data)
	c.pendingBytes += len(data)
	return true
}

func (d *debugger) resumeRequests() error {
	c := d.shared
	for len(c.pending) != 0 && len(d.evaluating) == 0 {
		var req dapMessage
		if err := json.Unmarshal(c.pending[0], &req); err != nil {
			return err
		}
		c.pendingBytes -= len(c.pending[0])
		c.pending[0] = nil
		c.pending = c.pending[1:]
		if err := d.request(req); err != nil {
			return err
		}
	}
	return nil
}

func (d *debugger) acceptConsoleMessage(m message) bool {
	switch m.Kind {
	case "status", "execute_reply", "stream", "error", "execute_result":
		return d.execution != "" && m.parentID() == d.execution
	}
	return true
}

// Ark services a DAP evaluate synchronously on the control
// thread. Interrupt the child directly when that thread is evaluating R.
// All other cancellation uses the signed kernel control channel.
func (d *debugger) interruptEvaluation() bool {
	// Only this adapter's own active child. Windows does not support
	// os.Interrupt, so let the kernel process the control request there.
	return len(d.evaluating) != 0 && d.process != nil && runtime.GOOS != "windows" && d.process.Signal(os.Interrupt) == nil
}

func (d *debugger) acknowledgeStop(err error) error {
	req := d.shared.stopRequest
	if req == nil {
		return nil
	}
	code, reason := 0, ""
	if err != nil {
		code, reason = 1, "Could not confirm that the R console stopped debugging"
	}
	if e := d.emit(dapMessage{"type": "response", "request_seq": req["seq"], "command": req["command"], "success": err == nil, "message": reason}); e != nil {
		return e
	}
	if e := d.finish(code); !errors.Is(e, errDAPDone) {
		return e
	}
	return nil
}

func (d *debugger) stopScript(ctx context.Context, incoming <-chan message, failures <-chan error) error {
	if !d.running || d.complete {
		return nil
	}
	// An interrupt can race the start of an evaluation or be caught by
	// the evaluated expression. Retry only while that same evaluation
	// still owns the control thread and the cleanup deadline is live.
	var retry <-chan time.Time
	if d.interruptEvaluation() {
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		retry = ticker.C
	}
	// Do not disarm breakpoints before R stops. A just-issued execution can
	// still be travelling on the independent shell channel.
	interrupt := func() error { return d.send(d.control, "interrupt_request", nil, struct{}{}) }
	if d.shared.started {
		if err := interrupt(); err != nil {
			return err
		}
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-failures:
			return err
		case <-retry:
			d.interruptEvaluation()
		case m := <-incoming:
			if !d.acceptConsoleMessage(m) {
				continue
			}
			switch m.Kind {
			case "debug_reply":
				var msg dapMessage
				if retry != nil && json.Unmarshal(m.content, &msg) == nil && msg["command"] == "evaluate" {
					if seq, ok := msg["request_seq"].(float64); ok && d.evaluating[seq] {
						delete(d.evaluating, seq)
						retry = nil
					}
				}
			case "execute_reply":
				d.complete = true
				return nil
			case "status":
				if !d.shared.started {
					var state struct {
						State string `json:"execution_state"`
					}
					if json.Unmarshal(m.content, &state) == nil && state.State == "busy" {
						d.shared.started = true
						if err := interrupt(); err != nil {
							return err
						}
					}
				}
			case "debug_event":
				var e dapMessage
				if json.Unmarshal(m.content, &e) == nil && e["event"] == "stopped" {
					if err := interrupt(); err != nil {
						return err
					}
				}
			case "input_request":
				if m.parentID() == d.execution {
					d.interruptEvaluation()
					if err := interrupt(); err != nil {
						return err
					}
				}
			}
		}
	}
}

// Ark retains breakpoints across DAP connections. Remove the exact files
// touched by this launch and the console-wide condition filters, including
// when Stop or EOF interrupts configuration. Wait for signed replies before
// handing the next execute_request back to the console.
func (d *debugger) detachConsole(parent context.Context, closeSockets context.CancelFunc, incoming <-chan message, failures <-chan error) error {
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	stop := context.AfterFunc(ctx, closeSockets)
	defer stop()
	seq := 0
	wait := func(id, kind string) error {
		for {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case err := <-failures:
				return err
			case m := <-incoming:
				if m.Kind == kind && m.parentID() == id {
					if m.Kind == "execute_reply" {
						var result struct {
							Status string `json:"status"`
						}
						if json.Unmarshal(m.content, &result) != nil || result.Status != "ok" {
							return errors.New("could not clear pending R interrupt")
						}
					}
					if m.Kind == "debug_reply" {
						var data struct {
							Success bool `json:"success"`
						}
						if json.Unmarshal(m.content, &data) != nil || !data.Success {
							return errors.New("cannot reset R debug state")
						}
					}
					return nil
				}
			}
		}
	}
	request := func(command string, args dapMessage) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		seq++
		id := rand.Text()
		if err := d.sendID(d.control, id, "debug_request", nil, dapMessage{"type": "request", "seq": seq, "command": command, "arguments": args}); err != nil {
			return err
		}
		return wait(id, "debug_reply")
	}
	interrupted := d.inputDenied || d.running && !d.complete
	err := d.stopScript(ctx, incoming, failures)
	err = errors.Join(err, request("setExceptionBreakpoints", dapMessage{"filters": []string{}}))
	for path := range d.shared.paths {
		if ctx.Err() != nil {
			break
		}
		err = errors.Join(err, request("setBreakpoints", dapMessage{"source": dapMessage{"path": path}, "breakpoints": []any{}}))
	}
	err = errors.Join(err, request("disconnect", dapMessage{}))
	if err != nil || !interrupted || ctx.Err() != nil {
		return errors.Join(err, ctx.Err())
	}
	// A successful interrupt_reply means delivery has been requested.
	// Consume a late interrupt internally, never by replaying user code.
	id := rand.Text()
	if err := d.sendID(d.shell, id, "execute_request", nil, dapMessage{
		"code": consoleDrain, "silent": true, "store_history": false,
		"user_expressions": dapMessage{}, "allow_stdin": false, "stop_on_error": true,
	}); err != nil {
		return err
	}
	return wait(id, "execute_reply")
}
