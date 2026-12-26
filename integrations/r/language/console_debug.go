package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"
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

func (c *console) runDebug(ctx context.Context, id int, p ports) error {
	reader, writer := io.Pipe()
	defer writer.Close()
	boot, stop := context.WithTimeout(ctx, 20*time.Second)
	defer stop()
	result := make(chan error, 1)
	go func() {
		defer reader.Close()
		s := session{id: rand.Text(), key: c.session.key}
		result <- s.debug(ctx, boot, p, nil, reader, consoleDebugOutput{c, id}, true)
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

type consoleDebug struct {
	paths  map[string]struct{}
	paused bool
}

func (d *debugger) acceptConsoleMessage(m message) bool {
	switch m.Kind {
	case "status", "execute_reply", "stream", "error", "execute_result":
		return d.execution != "" && m.parentID() == d.execution
	}
	return true
}

func (c *consoleDebug) event(msg dapMessage) {
	switch msg["event"] {
	case "stopped":
		c.paused = true
	case "continued", "exited", "terminated":
		c.paused = false
	}
}

// Ark retains breakpoints across DAP connections. Remove the exact files
// touched by this launch and the console-wide condition filters, including
// when Stop or EOF interrupts configuration. Wait for signed replies before
// handing the next execute_request back to the console.
func (d *debugger) detachConsole(parent context.Context, incoming <-chan message, failures <-chan error) error {
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	seq := 0
	wait := func(id, kind string) error {
		for {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case err := <-failures:
				return err
			case m := <-incoming:
				if m.Kind == "execute_reply" && d.acceptConsoleMessage(m) {
					d.complete = true
				}
				if m.Kind == "debug_event" {
					var e dapMessage
					if json.Unmarshal(m.content, &e) == nil {
						d.shared.event(e)
					}
				}
				if m.Kind == kind && m.parentID() == id {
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
		seq++
		id := rand.Text()
		if err := d.sendID(d.control, id, "debug_request", nil, dapMessage{"type": "request", "seq": seq, "command": command, "arguments": args}); err != nil {
			return err
		}
		return wait(id, "debug_reply")
	}
	err := request("setExceptionBreakpoints", dapMessage{"filters": []string{}})
	for path := range d.shared.paths {
		if ctx.Err() != nil {
			break
		}
		err = errors.Join(err, request("setBreakpoints", dapMessage{"source": dapMessage{"path": path}, "breakpoints": []any{}}))
	}
	paused := d.shared.paused
	err = errors.Join(err, request("disconnect", dapMessage{}))
	if d.running && !d.complete && ctx.Err() == nil {
		// Disconnect sends Quit when paused in the browser. Interrupt a
		// running script instead, without killing the interactive process.
		if !paused {
			if stopErr := d.send(d.control, "interrupt_request", nil, struct{}{}); stopErr != nil {
				return errors.Join(err, stopErr)
			}
		}
		err = errors.Join(err, wait(d.execution, "execute_reply"))
	}
	return err
}
