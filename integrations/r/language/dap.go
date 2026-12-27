package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/go-zeromq/zmq4"
)

const maxDAPFrame = 8 << 20

type dapMessage = map[string]any

// The debugger owns stdin and stdout. No kernel output, including text
// printed by an R script, can reach stdout without a DAP envelope.
func readDAP(in *bufio.Reader) (dapMessage, error) {
	size := -1
	for n := 0; ; {
		line, err := in.ReadSlice('\n')
		if err != nil {
			return nil, err
		}
		n += len(line)
		if n > 8192 {
			return nil, errors.New("DAP headers too large")
		}
		if string(line) == "\r\n" {
			break
		}
		key, value, ok := strings.Cut(string(line), ":")
		if !ok {
			return nil, errors.New("malformed DAP header")
		}
		if strings.EqualFold(key, "Content-Length") {
			length, err := strconv.Atoi(strings.TrimSpace(value))
			if err != nil || size != -1 || length <= 0 || length > maxDAPFrame {
				return nil, errors.New("invalid DAP length")
			}
			size = length
		}
	}
	if size < 0 {
		return nil, errors.New("missing DAP length")
	}
	buf := make([]byte, size)
	if _, err := io.ReadFull(in, buf); err != nil {
		return nil, err
	}
	var msg dapMessage
	if err := json.Unmarshal(buf, &msg); err != nil || msg["type"] != "request" {
		return nil, errors.New("invalid DAP request")
	}
	seq, ok := msg["seq"].(float64)
	command, _ := msg["command"].(string)
	if !ok || seq < 0 || seq != float64(int32(seq)) || command == "" {
		return nil, errors.New("invalid DAP sequence or command")
	}
	return msg, nil
}

type debugger struct {
	session
	root                          string
	control, shell                zmq4.Socket
	out                           io.Writer
	seq                           int
	code                          string
	attached, configured, running bool
	idle, complete                bool
	exitCode                      int
	drain                         <-chan time.Time
	program, original             string
	// Match execution controls by the integral DAP sequence read by
	// readDAP. The last reply can arrive after the script has returned.
	executionReplies map[float64]string
	execution        string
	inputDenied      bool
	process          *os.Process
	evaluating       map[float64]bool
	// Older hosts offer exceptionInfo at every breakpoint, regardless of
	// the stop reason. Only advertise it to a host that opts in.
	conditionInfo bool
	condition     *dapCondition
	shared        *consoleDebug
}

// Ark's only console thread is exposed as DAP thread 1. A new stop
// replaces the entire record, including any pending resume requests.
type dapCondition struct {
	class, description string
	resuming           map[float64]bool
}

// Ark puts the condition class in the first line of stopped.text. The
// description itself can start with a different class-like string. Only
// use a bounded class and require the entire remaining message to match.
func conditionAtStop(body dapMessage) *dapCondition {
	description, ok := body["description"].(string)
	text, _ := body["text"].(string)
	header, message, line := strings.Cut(text, "\n")
	if body["reason"] != "exception" || body["threadId"] != 1 || !ok || !line || message != description ||
		len(header) < 3 || len(header) > 130 || header[0] != '<' || header[len(header)-1] != '>' {
		return nil
	}
	class := header[1 : len(header)-1]
	for _, r := range class {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("._-", r) {
			return nil
		}
	}
	return &dapCondition{class: class, description: description, resuming: make(map[float64]bool)}
}

func (d *debugger) emit(msg dapMessage) error {
	d.seq++
	msg["seq"] = d.seq
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(d.out, "Content-Length: %d\r\n\r\n", len(data)); err != nil {
		return err
	}
	_, err = d.out.Write(data)
	return err
}

func (d *debugger) event(name string, body dapMessage) error {
	return d.emit(dapMessage{"type": "event", "event": name, "body": body})
}

// The host starts the adapter at the workspace root. Resolve both paths
// before comparing them, including a symlinked root, and refuse special files.
func (d *debugger) resolve(raw any, dir bool) (string, bool) {
	name, ok := raw.(string)
	if !ok || !filepath.IsAbs(name) {
		return "", false
	}
	path, err := filepath.EvalSymlinks(name)
	if err != nil {
		return "", false
	}
	rel, err := filepath.Rel(d.root, path)
	if err != nil || !filepath.IsLocal(rel) {
		return "", false
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", false
	}
	if dir {
		return path, info.IsDir()
	}
	isScript := func(name string) bool {
		ext := strings.ToLower(filepath.Ext(name))
		return ext == ".r" || ext == ".rscript"
	}
	return path, info.Mode().IsRegular() && isScript(name) && isScript(path)
}

func (d *debugger) request(msg dapMessage) error {
	command, _ := msg["command"].(string)
	args, _ := msg["arguments"].(dapMessage)
	reply := func(success bool, reason string) error {
		return d.emit(dapMessage{"type": "response", "request_seq": msg["seq"], "command": command, "success": success, "message": reason})
	}
	if d.shared != nil && len(d.evaluating) != 0 && command != "terminate" && command != "disconnect" {
		if !d.shared.enqueue(msg) {
			return reply(false, "Too many pending R debug requests")
		}
		return nil
	}
	switch command {
	case "launch":
		program, ok := d.resolve(args["program"], false)
		if d.code != "" || !ok {
			return reply(false, "Expected an R script inside the workspace")
		}
		cwd := d.root
		if args["cwd"] != nil {
			cwd, ok = d.resolve(args["cwd"], true)
			if !ok {
				return reply(false, "Expected a working directory inside the workspace")
			}
		}
		// Quote file paths as R strings, never as executable input. Ark
		// instruments source() to resolve file breakpoints and source refs.
		d.program, d.original = program, args["program"].(string)
		script := strconv.Quote(filepath.ToSlash(program))
		if d.shared != nil {
			// Honor getwd() and never call a user binding named source.
			d.code = "base::source(" + script + ")"
		} else {
			d.code = "setwd(" + strconv.Quote(filepath.ToSlash(cwd)) + ")\nsource(" + script + ")"
		}
		msg["command"], msg["arguments"] = "attach", dapMessage{}
	case "setBreakpoints":
		source, _ := args["source"].(dapMessage)
		path, ok := d.resolve(source["path"], false)
		if !ok {
			return reply(false, "Expected an R source inside the workspace")
		}
		source["path"] = path
		if d.shared != nil {
			d.shared.paths[path] = struct{}{}
		}
	case "stackTrace", "continue", "next", "stepIn", "stepOut", "pause":
		// Ark's single console thread is -1. DAP clients require positive IDs.
		if args == nil {
			args = dapMessage{}
			msg["arguments"] = args
		}
		args["threadId"] = -1
		if command != "stackTrace" {
			if d.executionReplies == nil {
				d.executionReplies = make(map[float64]string)
			}
			seq := msg["seq"].(float64)
			d.executionReplies[seq] = command
			if command != "pause" && d.condition != nil {
				d.condition.resuming[seq] = true
			}
		}
	case "exceptionInfo":
		// Answer from this stop only. No R evaluation or round trip to
		// the paused kernel is needed to identify a condition.
		info := d.condition
		if !d.conditionInfo || info == nil || len(info.resuming) != 0 || d.complete || args["threadId"] != float64(1) {
			return reply(false, "No R condition for this thread")
		}
		return d.emit(dapMessage{
			"type": "response", "request_seq": msg["seq"], "command": command, "success": true,
			"body": dapMessage{"exceptionId": info.class, "description": info.description, "breakMode": "always"},
		})
	case "threads":
		// This no-argument command is a unit variant in Ark's DAP codec.
		delete(msg, "arguments")
	case "evaluate":
		if d.inputDenied {
			return reply(false, "Interactive input was denied. Stop this script before further evaluation.")
		}
		if !d.running || d.complete {
			return reply(false, "No active R script")
		}
		if d.shared != nil {
			if expr, ok := args["expression"].(string); ok {
				args["expression"] = consoleEvaluation(expr)
			}
		}
		if d.evaluating == nil {
			d.evaluating = make(map[float64]bool)
		}
		d.evaluating[msg["seq"].(float64)] = true
	case "initialize", "configurationDone", "setExceptionBreakpoints", "scopes", "variables":
	case "terminate", "disconnect":
		if d.shared != nil {
			// Acknowledge Stop only after the console can be used again.
			d.shared.stopRequest = msg
			return errDAPDone
		}
		if err := reply(true, ""); err != nil {
			return err
		}
		return d.finish(0)
	default:
		return reply(false, "Unsupported R debug command")
	}
	return d.send(d.control, "debug_request", nil, msg)
}

// Ark reports file URIs even for a client negotiating native paths.
// Keep the spelling of the launched file (including a symlinked project)
// so the editor can reveal its existing document.
func (d *debugger) frameSource(frame dapMessage) {
	source, _ := frame["source"].(dapMessage)
	raw, _ := source["path"].(string)
	path := localSourcePath(raw)
	if path == "" {
		// Keep the frame name and ID for selection. Ark does not expose
		// the source text for its generated ark: debug frames.
		delete(frame, "source")
		return
	}
	if path == d.program || (runtime.GOOS == "windows" && strings.EqualFold(path, d.program)) {
		path = d.original
	}
	source["name"], source["path"] = filepath.Base(path), path
}

func localSourcePath(raw string) string {
	// A native Windows drive letter looks like a URL scheme.
	if !filepath.IsAbs(raw) {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "file" || (u.Host != "" && !strings.EqualFold(u.Host, "localhost")) ||
			u.User != nil || u.Fragment != "" || u.RawQuery != "" {
			return ""
		}
		raw = u.Path
		if runtime.GOOS == "windows" && len(raw) >= 3 && raw[0] == '/' && raw[2] == ':' {
			raw = raw[1:]
		}
	}
	if !filepath.IsAbs(raw) || strings.HasPrefix(filepath.ToSlash(raw), "//") || strings.ContainsRune(raw, '\x00') {
		return ""
	}
	return filepath.FromSlash(raw)
}

func (d *debugger) fromKernel(m message) error {
	if d.shared != nil && !d.acceptConsoleMessage(m) {
		return nil
	}
	if m.Kind == "input_request" {
		if d.execution == "" || m.parentID() != d.execution || d.complete {
			return nil
		}
		if !d.interruptEvaluation() {
			if err := d.send(d.control, "interrupt_request", nil, struct{}{}); err != nil {
				return err
			}
		}
		// A script may catch the interrupt and ask for input again.
		// Interrupt every prompt, but print just one warning.
		if d.inputDenied {
			return nil
		}
		d.inputDenied = true
		return d.event("output", dapMessage{"category": "stderr", "output": "Interactive input is not available while debugging this script. Run it in the R console.\n"})
	}
	var msg dapMessage
	switch m.Kind {
	case "debug_reply", "debug_event", "execute_reply", "stream", "error", "execute_result", "status":
		if err := json.Unmarshal(m.content, &msg); err != nil {
			return errors.New("invalid debugger payload")
		}
	default:
		return nil
	}
	switch m.Kind {
	case "execute_reply":
		d.complete = true
		d.condition = nil
		if msg["status"] != "ok" || d.inputDenied {
			d.exitCode = 1
		}
		return d.finishWhenDrained()
	case "status":
		var parent struct {
			Kind string `json:"msg_type"`
		}
		if json.Unmarshal(m.parent, &parent) == nil && parent.Kind == "execute_request" {
			if d.shared != nil && msg["execution_state"] == "busy" {
				d.shared.started = true
			}
			d.idle = msg["execution_state"] == "idle"
			return d.finishWhenDrained()
		}
		return nil
	case "stream", "error", "execute_result":
		text, _ := msg["text"].(string)
		category := "stdout"
		if msg["name"] == "stderr" || m.Kind == "error" {
			category = "stderr"
		}
		if m.Kind == "error" {
			text, _ = msg["evalue"].(string)
			text += "\n"
		}
		if m.Kind == "execute_result" {
			data, _ := msg["data"].(dapMessage)
			text, _ = data["text/plain"].(string)
			text += "\n"
		}
		if text == "" {
			return nil
		}
		return d.event("output", dapMessage{"category": category, "output": text})
	}
	if m.Kind == "debug_reply" && msg["command"] == "evaluate" {
		seq, _ := msg["request_seq"].(float64)
		delete(d.evaluating, seq)
		if d.inputDenied {
			msg["success"] = false
			msg["message"] = "Interactive input is not available"
			delete(msg, "body")
		}
	}
	body, _ := msg["body"].(dapMessage)
	if body["threadId"] != nil {
		body["threadId"] = 1
	}

	if d.conditionInfo && m.Kind == "debug_event" {
		switch msg["event"] {
		case "stopped":
			d.condition = conditionAtStop(body)
		case "continued", "exited", "terminated":
			d.condition = nil
		}
	}
	if msg["event"] == "initialized" {
		// IOPub and control can arrive in either order. Announce readiness
		// once the kernel acknowledged our launch, before configuration.
		return nil
	}
	if msg["success"] == true {
		switch msg["command"] {
		case "initialize":
			if body == nil {
				return errors.New("missing Ark debug capabilities")
			}
			body["supportsRestartRequest"], body["supportsTerminateRequest"] = false, true
			body["supportsExceptionInfoRequest"] = d.conditionInfo
		case "threads":
			threads, _ := body["threads"].([]any)
			for _, thread := range threads {
				if row, ok := thread.(dapMessage); ok {
					row["id"] = 1
				}
			}
		case "stackTrace":
			frames, _ := body["stackFrames"].([]any)
			for _, value := range frames {
				frame, _ := value.(dapMessage)
				d.frameSource(frame)
			}
		case "configurationDone":
			d.configured = true
		}
	}
	if msg["command"] == "attach" {
		msg["command"] = "launch"
		d.attached = msg["success"] == true
		if !d.attached {
			d.code = ""
		}
	}
	if err := d.emit(msg); err != nil {
		return err
	}
	if m.Kind == "debug_reply" && msg["type"] == "response" {
		if seq, ok := msg["request_seq"].(float64); ok && d.executionReplies[seq] == msg["command"] {
			delete(d.executionReplies, seq)
			// A stopped event can overtake the control reply. A refusal
			// restores the old condition only if it is still the same stop.
			if info := d.condition; info != nil && info.resuming[seq] {
				delete(info.resuming, seq)
				if msg["success"] == true {
					d.condition = nil
				}
			}
			return d.finishWhenDrained()
		}
	}
	if msg["command"] == "launch" && d.attached {
		if err := d.event("initialized", dapMessage{}); err != nil {
			return err
		}
	}
	if d.attached && d.configured && !d.running {
		d.running = true
		d.execution = rand.Text()
		return d.sendID(d.shell, d.execution, "execute_request", nil, dapMessage{
			"code": d.code, "silent": false, "store_history": false,
			"user_expressions": dapMessage{}, "allow_stdin": false, "stop_on_error": true,
		})
	}
	return nil
}

var errDAPDone = errors.New("debug session ended")

// The shell result, IOPub's idle marker after the final console output
// and the control reply that resumed R travel on independent sockets.
// Deliver all three before exiting, with a single bounded wait. The event
// loop can still process terminate and disconnect during that wait.
func (d *debugger) finishWhenDrained() error {
	if !d.complete {
		return nil
	}
	if d.idle && len(d.executionReplies) == 0 {
		return d.finish(d.exitCode)
	}
	if d.drain == nil {
		d.drain = time.After(2 * time.Second)
	}
	return nil
}

func (d *debugger) finish(code int) error {
	d.condition = nil
	if err := d.event("exited", dapMessage{"exitCode": code}); err != nil {
		return err
	}
	if err := d.event("terminated", dapMessage{}); err != nil {
		return err
	}
	return errDAPDone
}

func (s session) debug(ctx, boot context.Context, p ports, done <-chan int, input io.Reader, output io.Writer, shared bool, proc *os.Process) (retErr error) {
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	events := zmq4.NewSub(ctx)
	defer events.Close()
	d := debugger{session: s, root: root, out: output, control: zmq4.NewDealer(ctx), shell: zmq4.NewDealer(ctx, zmq4.WithID(zmq4.SocketIdentity(s.id)))}
	d.process = proc
	d.conditionInfo = shared || os.Getenv("OPENIDE_ARK_EXCEPTION_INFO") == "1"
	defer d.control.Close()
	defer d.shell.Close()
	stop := context.AfterFunc(boot, cancel)
	defer stop()
	if shared {
		d.shared = &consoleDebug{paths: make(map[string]struct{})}
	} else if err := s.subscribe(events, p.IOPub); err != nil {
		return err
	}
	if err := d.control.Dial(endpoint(p.Control)); err != nil {
		return err
	}
	// Ark can ask for input even with allow_stdin=false. A matching
	// DEALER identity lets us reject the request instead of stranding R.
	stdin := zmq4.NewDealer(ctx, zmq4.WithID(zmq4.SocketIdentity(s.id)))
	defer stdin.Close()
	if p.Stdin == 0 {
		return errors.New("missing Ark input port")
	}
	if err := stdin.Dial(endpoint(p.Stdin)); err != nil {
		return err
	}
	if err := d.shell.Dial(endpoint(p.Shell)); err != nil {
		return err
	}
	if shared {
		if err := s.subscribeConsole(boot, events, d.shell, p.IOPub); err != nil {
			return err
		}
	}
	if !stop() {
		return context.DeadlineExceeded
	}

	// Only the event loop writes DAP frames or acts on lifecycle changes.
	// Independent readers keep terminate available even if R is busy.
	requests := make(chan dapMessage)
	incoming := make(chan message)
	failures := make(chan error, 5)
	go func() {
		in := bufio.NewReader(input)
		for {
			req, err := readDAP(in)
			// For a shared session the private pipe ends on an explicit
			// arkDebugEnd. Cancellation can cut a multi-chunk DAP body short.
			// Drop the partial request and perform the same detach as clean
			// EOF. A truncated standalone DAP stream remains an error.
			if errors.Is(err, io.EOF) || shared && errors.Is(err, io.ErrUnexpectedEOF) {
				close(requests)
				return
			}
			if err != nil {
				failures <- err
				return
			}
			select {
			case requests <- req:
			case <-ctx.Done():
				return
			}
		}
	}()
	sockets := []zmq4.Socket{events, d.control, d.shell, stdin}
	readers := len(sockets)
	for _, sock := range sockets {
		go func() {
			for {
				m, err := s.receive(sock)
				if err != nil {
					failures <- err
					return
				}
				select {
				case incoming <- m:
				case <-ctx.Done():
					return
				}
			}
		}()
	}
	if shared {
		defer func() {
			err := d.detachConsole(ctx, cancel, incoming, failures)
			retErr = errors.Join(retErr, err, d.acknowledgeStop(err))
		}()
	}
	for {
		var err error
		select {
		case req := <-requests:
			if req == nil {
				return nil
			}
			err = d.request(req)
		case m := <-incoming:
			err = d.fromKernel(m)
			if err == nil && d.shared != nil && len(d.shared.pending) != 0 {
				err = d.resumeRequests()
			}
		case err = <-failures:
			if d.running && errors.Is(err, io.EOF) {
				// quit(status = ...) bypasses execute_reply. The sockets and
				// the process can close in any order. Drain any pending output.
				readers--
				err = nil
				if d.drain == nil {
					d.exitCode, d.drain = 1, time.After(time.Second)
				}
			}
		case <-d.drain:
			err = d.finish(d.exitCode)
		case code := <-done:
			if !d.running {
				return errors.New("Ark stopped before R execution")
			}
			done = nil
			d.exitCode, d.drain = code, time.After(time.Second)
		case <-ctx.Done():
			return errors.New("Ark debugger stopped")
		}
		if err == nil && readers == 0 && done == nil {
			err = d.finish(d.exitCode)
		}
		if errors.Is(err, errDAPDone) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}
