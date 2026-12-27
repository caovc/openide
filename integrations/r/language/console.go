package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-zeromq/zmq4"
)

const (
	maxConsoleFrame  = 16 << 20
	consoleBootstrap = `base::source(base::file.path(base::Sys.getenv("OPENIDE_ARK_SESSION_DIR"),"session.R"),local=base::new.env(parent=base::baseenv()))`
	consoleDispatch  = `base::getOption("openide.ark.dispatch")()`
	consoleDrain     = `base::tryCatch(base::Sys.sleep(0),interrupt=function(e) NULL)`
)

type consoleRequest struct {
	ID               int     `json:"id"`
	Op               string  `json:"op"`
	Interruptible    bool    `json:"interruptible"`
	Load             bool    `json:"load"`
	InteractiveInput bool    `json:"interactiveInput"`
	Token            string  `json:"token"`
	Value            *string `json:"value"`
	data             []byte
}

type console struct {
	session
	dir, prefix           string
	passwordPrefix        string
	out                   io.Writer
	shell, control, stdin zmq4.Socket
	incoming              chan message
	failures              chan error
	requests              chan consoleRequest
	next                  *consoleRequest
}

func (s session) console(ctx, boot context.Context, p ports, dir, passwordTag string, proc *os.Process) error {
	if p.Stdin == 0 {
		return errors.New("missing Ark stdin port")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// Jupyter routes input requests to the DEALER with the same identity
	// as the shell that sent the execute_request.
	identity := zmq4.WithID(zmq4.SocketIdentity(s.id))
	c := console{session: s, dir: dir, prefix: os.Getenv("OPENIDE_REPLY_PREFIX"), out: os.Stdout,
		passwordPrefix: "[openide:password:" + passwordTag + "]",
		shell:          zmq4.NewDealer(ctx, identity), stdin: zmq4.NewDealer(ctx, identity), control: zmq4.NewDealer(ctx),
		incoming: make(chan message), failures: make(chan error, 5), requests: make(chan consoleRequest)}
	defer c.stdin.Close()
	defer c.control.Close()
	defer c.shell.Close()
	if len(c.prefix) > 256 || strings.ContainsAny(c.prefix, "\r\n") {
		return errors.New("invalid console reply marker")
	}
	events := zmq4.NewSub(ctx)
	defer events.Close()
	stop := context.AfterFunc(boot, cancel)
	defer stop()
	if err := s.subscribe(events, p.IOPub); err != nil {
		return err
	}
	if err := c.shell.Dial(endpoint(p.Shell)); err != nil {
		return err
	}
	if err := c.control.Dial(endpoint(p.Control)); err != nil {
		return err
	}
	if err := c.stdin.Dial(endpoint(p.Stdin)); err != nil {
		return err
	}
	go c.readKernel(ctx, events, "status")
	go c.readKernel(ctx, c.shell, "execute_reply")
	go c.readKernel(ctx, c.control, "interrupt_reply")
	go c.readKernel(ctx, c.stdin, "input_request")
	go c.readInput(ctx, os.Stdin)
	if err := c.execute(ctx, consoleRequest{}, consoleBootstrap); err != nil {
		if errors.Is(err, errConsoleJSONLite) {
			// Reply to the actual first desktop request. Never echo a raw
			// kernel traceback, R code or the private directory in the frame.
			req, err := c.nextRequest(ctx)
			if err != nil || req.ID == 0 {
				return err
			}
			return c.reply([]byte(fmt.Sprintf(`{"id":%d,"ok":false,"errorCode":"missingJSONLite","error":%q}`, req.ID, errConsoleJSONLite.Error())))
		}
		return fmt.Errorf("initializing the Ark session: %w", err)
	}
	if !stop() {
		return context.DeadlineExceeded
	}
	if err := s.publishConsole(dir, p); err != nil {
		return err
	}
	defer os.Remove(filepath.Join(dir, consoleConnection))
	for {
		req, err := c.nextRequest(ctx)
		if err != nil || req.ID == 0 {
			return err
		}
		if req.Op == "arkDebug" {
			if err := c.runDebug(ctx, req.ID, p, proc); err != nil {
				return err
			}
			continue
		}
		if err := c.exchange(ctx, req); err != nil {
			return err
		}
		if req.Op == "stop" {
			return nil
		}
	}
}

func (r consoleRequest) debugPart() bool {
	return r.Op == "arkDebugInput" || r.Op == "arkDebugEnd"
}

func (c *console) nextRequest(ctx context.Context) (consoleRequest, error) {
	if c.next != nil {
		req := *c.next
		c.next = nil
		return req, nil
	}
	for {
		select {
		case <-ctx.Done():
			return consoleRequest{}, ctx.Err()
		case err := <-c.failures:
			return consoleRequest{}, err
		case <-c.incoming: // Ignore status from the attached language service.
		case req := <-c.requests:
			if req.Op != "arkInterrupt" && req.Op != "arkInputReply" && !req.debugPart() {
				return req, nil // A closed stdin returns the zero ID.
			}
		}
	}
}

func (c *console) readInput(ctx context.Context, r io.Reader) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64<<10), maxConsoleFrame+2)
	for scanner.Scan() {
		line := scanner.Bytes()
		var req consoleRequest
		if !utf8.Valid(line) || json.Unmarshal(line, &req) != nil || req.ID < 1 || req.Op == "" {
			c.failures <- errors.New("invalid console request")
			return
		}
		if req.Op == "arkInputReply" {
			// stdin values must never be copied into the dispatch file.
			clear(line)
		} else if req.Token != "" || req.Value != nil {
			clear(line)
			c.failures <- errors.New("unexpected console input payload")
			return
		} else {
			req.data = bytes.Clone(line)
		}
		select {
		case c.requests <- req:
		case <-ctx.Done():
			return
		}
	}
	if err := scanner.Err(); err != nil {
		c.failures <- err
		return
	}
	close(c.requests)
}

func (c *console) readKernel(ctx context.Context, socket zmq4.Socket, kind string) {
	for {
		m, err := c.receive(socket)
		if err != nil {
			c.failures <- err
			return
		}
		if m.Kind != kind {
			continue
		}
		select {
		case c.incoming <- m:
		case <-ctx.Done():
			return
		}
	}
}

func (c *console) reply(data []byte) error {
	_, err := fmt.Fprintf(c.out, "\n%s%s\n", c.prefix, data)
	return err
}

func (c *console) exchange(ctx context.Context, req consoleRequest) error {
	request, response := filepath.Join(c.dir, "request.json"), filepath.Join(c.dir, "response.json")
	if err := os.Remove(response); err != nil && !os.IsNotExist(err) {
		return err
	}
	f, err := os.OpenFile(request, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer os.Remove(request)
	defer os.Remove(response)
	_, err = f.Write(req.data)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	runErr := c.execute(ctx, req, consoleDispatch)
	if errors.Is(runErr, errConsoleInputDenied) {
		return c.reply([]byte(fmt.Sprintf(`{"id":%d,"ok":false,"error":"Interactive input is not available for this request"}`, req.ID)))
	}
	if runErr != nil && !errors.Is(runErr, errEarlyInterrupt) {
		return runErr
	}
	data, err := readConsoleFile(response, maxConsoleFrame, false)
	if errors.Is(runErr, errEarlyInterrupt) && os.IsNotExist(err) {
		return c.reply([]byte(fmt.Sprintf(`{"id":%d,"ok":false,"interrupted":true}`, req.ID)))
	}
	if err != nil {
		return err
	}
	data = bytes.TrimSpace(data)
	var frame struct {
		ID           int
		OK           *bool
		ExecutingPID int
		InputRequest json.RawMessage
	}
	if !utf8.Valid(data) || bytes.ContainsAny(data, "\r\n") || json.Unmarshal(data, &frame) != nil || frame.ID != req.ID || frame.OK == nil || frame.ExecutingPID != 0 || frame.InputRequest != nil {
		return errors.New("invalid Ark console response")
	}
	return c.reply(data)
}

// These reads publish a private per-request marker inside the R handler.
// Ark's initial busy status alone is too early to signal the scan.
func (req consoleRequest) guardedRead() bool {
	return req.Op == "table" || req.Op == "refreshTable" || req.Op == "objectFind"
}

// Each read handler catches an interrupt only inside allowInterrupts.
// Once its matching failure frame is published and all three kernel
// replies arrived, another evaluation would fire user task callbacks.
func (c *console) consumedReadInterrupt(req consoleRequest) bool {
	if !req.guardedRead() {
		return false
	}
	data, err := readConsoleFile(filepath.Join(c.dir, "response.json"), maxConsoleFrame, false)
	if err != nil {
		return false
	}
	var frame struct {
		ID          int
		OK          *bool
		Interrupted bool
	}
	return json.Unmarshal(data, &frame) == nil && frame.ID == req.ID && frame.OK != nil && !*frame.OK && frame.Interrupted
}

var errEarlyInterrupt = errors.New("interrupted before entering the R dispatcher")
var errConsoleJSONLite = errors.New("The R session requires the jsonlite package")

// Keep the shell serialized. IOPub status, shell reply and control reply
// can arrive in any order, including after an unrelated LSP comm message.
func (c *console) execute(ctx context.Context, req consoleRequest, code string) error {
	id := rand.Text()
	// Only a marker that appears after dispatch can signal readiness. A
	// pre-existing file (even an empty one) belongs to someone else. Leave
	// it alone and run this single read without an interrupt handle.
	var readMarker string
	if req.guardedRead() && req.Interruptible {
		readMarker = filepath.Join(c.dir, fmt.Sprintf("reading-%d.ready", req.ID))
		if _, err := os.Lstat(readMarker); !os.IsNotExist(err) {
			req.Interruptible = false
		}
	}
	allowInput := code == consoleDispatch && req.Op == "execute" && req.Interruptible && req.InteractiveInput
	if err := c.sendID(c.shell, id, "execute_request", nil, map[string]any{
		"code": code, "silent": true, "store_history": false, "allow_stdin": allowInput,
		"user_expressions": struct{}{}, "stop_on_error": false,
	}); err != nil {
		return err
	}
	input := c.requests
	if req.ID == 0 {
		input = nil
	}
	var armed, idle, replied, ok, interrupted bool
	var failed error
	var controlID string
	var ack, drain, eof, readReady <-chan time.Time
	var prompt consolePrompt
	interrupt := func() error {
		if interrupted {
			return nil
		}
		if prompt.token != "" {
			prompt = consolePrompt{}
			drain = time.After(5 * time.Second)
		}
		interrupted, controlID = true, rand.Text()
		ack = time.After(5 * time.Second)
		return c.sendID(c.control, controlID, "interrupt_request", nil, struct{}{})
	}
	arm := func() error {
		// The desktop opts in for interactive reads. Background exports
		// still own their snapshots to the end.
		allowed := req.Op == "execute" || req.Op == "importPreview" || req.Op == "connectionPreview" ||
			req.guardedRead() || req.Op == "loadAll" && req.Load
		if armed || replied || idle || !req.Interruptible || !allowed {
			return nil
		}
		if req.guardedRead() {
			// Ark's busy message can precede entry into R. An interrupt
			// in that interval may be consumed before the scan starts.
			if info, err := os.Lstat(readMarker); err != nil || !info.Mode().IsRegular() || info.Size() != 0 {
				readReady = time.After(10 * time.Millisecond)
				return nil
			}
		}
		armed = true
		return c.reply([]byte(fmt.Sprintf(`{"id":%d,"executingPID":%d}`, req.ID, os.Getpid())))
	}
	for !idle || !replied || controlID != "" {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-c.failures:
			return err
		case <-eof:
			return io.EOF
		case <-ack:
			return errors.New("Ark did not acknowledge the interrupt")
		case <-drain:
			return errors.New("incomplete Ark execution reply")
		case <-readReady:
			readReady = nil
			if err := arm(); err != nil {
				return err
			}
		case next, open := <-input:
			if !open {
				// Allow the last response to drain, but terminate an abandoned execution.
				input, eof = nil, time.After(2*time.Second)
				continue
			}
			if next.debugPart() {
				continue
			}
			if next.Op == "arkInputReply" {
				if interrupted || replied || idle || next.ID != req.ID || prompt.token == "" || next.Token != prompt.token {
					continue
				}
				value, valid := prompt.value(next.Value)
				if !valid {
					if err := interrupt(); err != nil {
						return err
					}
					continue
				}
				if err := c.send(c.stdin, "input_reply", prompt.header, map[string]string{"value": value}); err != nil {
					return err
				}
				prompt = consolePrompt{}
				continue
			}
			if next.Op != "arkInterrupt" {
				c.next, input = &next, nil
				if prompt.token != "" && !replied && !idle {
					// A queued stop must not strand the kernel at readline().
					if err := interrupt(); err != nil {
						return err
					}
				}
				continue
			}
			if !armed || interrupted || replied || idle || next.ID != req.ID {
				continue
			}
			if err := interrupt(); err != nil {
				return err
			}
		case m := <-c.incoming:
			parent := m.parentID()
			if m.Kind == "interrupt_reply" && controlID != "" && parent == controlID {
				controlID, ack = "", nil
				continue
			}
			if parent != id {
				continue
			}
			if m.Kind == "input_request" {
				if replied || idle {
					continue
				}
				if interrupted {
					// Input may cross an earlier control message on the wire.
					// Never keep waiting indefinitely for a cancelled prompt.
					if drain == nil {
						drain = time.After(5 * time.Second)
					}
					continue
				}
				// Ark may send a request even with allow_stdin=false. Keep the
				// policy at the host boundary, including noninteractive jobs.
				if !allowInput || prompt.token != "" || input == nil {
					failed = errConsoleInputDenied
					drain = time.After(5 * time.Second)
					if err := interrupt(); err != nil {
						return err
					}
					continue
				}
				if err := arm(); err != nil {
					return err
				}
				var err error
				prompt, err = c.ask(req.ID, m)
				if err != nil {
					return err
				}
				continue
			}
			var result struct {
				State  string `json:"execution_state"`
				Status string `json:"status"`
				Error  string `json:"evalue"`
			}
			if json.Unmarshal(m.content, &result) != nil {
				return errors.New("invalid Ark execution status")
			}
			switch m.Kind {
			case "execute_reply":
				replied, ok = true, result.Status == "ok"
				if !ok && code == consoleBootstrap && strings.Contains(result.Error, errConsoleJSONLite.Error()) {
					failed = errConsoleJSONLite
				}
			case "status":
				if result.State == "idle" {
					idle = true
				} else if result.State == "busy" {
					if err := arm(); err != nil {
						return err
					}
				}
			}
			if replied || idle {
				drain = time.After(5 * time.Second)
			}
		}
	}
	if interrupted && code == consoleDispatch {
		if failed == nil && ok && c.consumedReadInterrupt(req) {
			return nil
		}
		// Ark acknowledges sending the interrupt, not its delivery on R's
		// main thread. If the expression had just finished, consume the
		// pending interrupt before accepting another desktop command.
		drainCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		if err := c.execute(drainCtx, consoleRequest{}, consoleDrain); err != nil {
			return err
		}
		if failed != nil {
			return failed
		}
		if !ok {
			return errEarlyInterrupt
		}
	}
	if !ok {
		if failed != nil {
			return failed
		}
		return errors.New("Ark could not run the session dispatcher")
	}
	return nil
}
