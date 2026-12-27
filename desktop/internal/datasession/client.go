package datasession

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
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/caovc/openide/desktop/internal/buildprocess"
	"github.com/caovc/openide/desktop/internal/loginenv"
	"github.com/caovc/openide/desktop/internal/scienceprefs"
	"github.com/caovc/openide/desktop/internal/toolchain"
	"github.com/caovc/openide/integrations"
	"github.com/caovc/openide/integrations/r/rhome"
)

const maxFrame = 16 << 20
const maxLog = 256 << 10

var ErrUnavailable = errors.New("session executable unavailable")

// Client starts lazily on its first request. A client never silently respawns:
// a new process would have lost the workspace objects shown in the UI.
type Client struct {
	ctx         context.Context
	cancel      context.CancelFunc
	provider    *integrations.Provider
	ark         *arkSession
	executable  string
	root        string
	mu          sync.Mutex
	next        int
	prefix      string
	dir         string
	in          *os.File
	process     *buildprocess.Process
	reader      *io.PipeReader
	out         *bufio.Scanner
	done        chan struct{}
	cleanupErr  error
	diagnostics struct {
		sync.Mutex
		text strings.Builder
	}
	// Guarded by mu. Even rejected lookups and vector exports can run an
	// R task callback, so wait for a response that confirms there are none.
	allowPlotRequests bool
}

func New(parent context.Context, provider *integrations.Provider, root string) *Client {
	return NewWithExecutable(parent, provider, root, "")
}

// NewWithExecutable snapshots the selected launcher for this session only.
// Keep the provider identity for protocol handling and R interrupt support.
// An empty launcher uses the same discovery as New.
func NewWithExecutable(parent context.Context, provider *integrations.Provider, root, executable string) *Client {
	ctx, cancel := context.WithCancel(parent)
	c := &Client{ctx: ctx, cancel: cancel, provider: provider, root: root, executable: executable, done: make(chan struct{})}
	// A successful start transfers ownership of done to the process waiter.
	// Cover cancellation before or during a failed start as well.
	context.AfterFunc(ctx, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.in == nil {
			close(c.done)
		} else {
			// A natural exit can leave an unsolicited stdout write waiting
			// for another Do. Let the current Do finish its last frame first.
			c.reader.Close()
		}
	})
	return c
}

// Close is non-blocking, including during startup or a blocked evaluation.
func (c *Client) Close() { c.cancel() }

// ArtifactContext ends with the interpreter, even if it exits while idle
// and the desktop has no pending request to observe the failure.
func (c *Client) ArtifactContext() context.Context { return c.ctx }

// Wait closes the session and joins its process tree and artifact cleanup.
// It is only called from background tasks with a bounded shutdown context.
func (c *Client) Wait(ctx context.Context) error {
	c.Close()
	select {
	case <-c.done:
		return c.cleanupErr
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *Client) log(s string) {
	c.diagnostics.Lock()
	defer c.diagnostics.Unlock()
	c.diagnostics.text.WriteString(s[:min(len(s), maxLog-c.diagnostics.text.Len())])
}

func (c *Client) takeLog() string {
	c.diagnostics.Lock()
	defer c.diagnostics.Unlock()
	text := c.diagnostics.text.String()
	c.diagnostics.text.Reset()
	return strings.ToValidUTF8(text, "�")
}

// DiscoverExecutable reports the default launcher without opening a session.
// Run off the UI thread. macOS discovery may query a version manager for RHOME.
func DiscoverExecutable(ctx context.Context, provider *integrations.Provider) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if provider == nil {
		return "", ErrUnavailable
	}
	spec, err := sessionCommand(ctx, provider, runtime.GOOS, rhome.MacDefaults())
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return spec.Executable, err
}

// Explicit commands always win. For the default macOS R launcher, honor
// R_HOME like Ark, then the normal toolchain lookup. Finder can start the
// app with no Rscript on PATH even when CRAN's R is installed.
func sessionCommand(ctx context.Context, provider *integrations.Provider, platform string, defaults []string) (buildprocess.Spec, error) {
	spec := buildprocess.Spec{Environment: make(map[string]string)}
	macR := platform == "darwin" && provider == &integrations.R && provider.Executable == "Rscript"
	var configured string
	if macR {
		// Use the same environment as buildprocess, including a login
		// profile's R_HOME if the application did not inherit one.
		for _, entry := range loginenv.Environ() {
			if value, ok := strings.CutPrefix(entry, "R_HOME="); ok {
				configured = value
				break
			}
		}
	}
	if configured == "" {
		if exe, err := toolchain.LookupCommand(provider.Executable); err == nil && filepath.IsAbs(exe) {
			spec.Executable = exe
			return spec, nil
		}
	}
	if macR {
		for home := range rhome.MacHomes(ctx, configured, defaults) {
			path := filepath.Join(home, "bin", provider.Executable)
			if exe, err := toolchain.LookupCommand(path); err == nil && filepath.IsAbs(exe) {
				spec.Executable = exe
				spec.Environment["R_HOME"] = home
				spec.Environment["PATH"] = rhome.BinPath(home, os.Getenv("PATH"))
				return spec, nil
			}
		}
		if configured != "" {
			return spec, fmt.Errorf("%w: R_HOME must be absolute and contain an executable bin/Rscript", ErrUnavailable)
		}
	}
	return spec, fmt.Errorf("%w: %s", ErrUnavailable, provider.Executable)
}

func (c *Client) command() (buildprocess.Spec, error) {
	if c.ark != nil {
		return c.arkCommand()
	}
	if c.executable == "" {
		return sessionCommand(c.ctx, c.provider, runtime.GOOS, rhome.MacDefaults())
	}
	// A saved launcher may have moved or lost its permissions. Do not
	// silently start a different installation from PATH in that case.
	if err := scienceprefs.ValidateExecutable(c.executable); err != nil {
		return buildprocess.Spec{}, launcherFailure(err)
	}
	return buildprocess.Spec{Executable: c.executable, Environment: make(map[string]string)}, nil
}

// The workbench already knows which launcher to show in its local prompt.
// Keep paths from Stat, LookPath and process creation out of diagnostic logs.
func launcherFailure(err error) error {
	for _, reason := range []error{os.ErrNotExist, os.ErrPermission, os.ErrInvalid} {
		if errors.Is(err, reason) {
			return fmt.Errorf("%w: %w", ErrUnavailable, reason)
		}
	}
	return ErrUnavailable
}

func (c *Client) start() error {
	provider := c.provider
	spec, err := c.command()
	if err != nil {
		return err
	}
	if err := c.ctx.Err(); err != nil {
		return err
	}
	dir, err := c.sessionDirectory()
	if err != nil {
		return err
	}
	c.dir = dir
	defer func() {
		if c.in == nil {
			os.RemoveAll(dir)
		}
	}()
	args := append([]string(nil), provider.Arguments...)
	if provider.Script != "" {
		script := filepath.Join(dir, provider.ScriptName)
		if err := os.WriteFile(script, []byte(provider.Script), 0600); err != nil {
			return err
		}
		args = append(args, script)
	}
	if c.ark != nil {
		args = []string{"--session"}
		// Remember the file identity at startup. An updated plugin at the
		// same path must not authorize a new protocol on the old process.
		c.ark.adapter, err = os.Stat(spec.Executable)
		if err != nil {
			return err
		}
	}
	input, in, err := os.Pipe()
	if err != nil {
		return err
	}
	defer input.Close()
	reader, writer := io.Pipe()
	c.out = bufio.NewScanner(reader)

	spec.Arguments, spec.WorkingDirectory, spec.Stdin = append(args, dir), c.root, input
	if c.ark != nil && c.ark.setup != nil {
		if err := c.ark.setup.write(dir); err != nil {
			in.Close()
			reader.Close()
			writer.Close()
			return err
		}
		spec.WorkingDirectory = dir
		// A cancelled compiler may leave Rtmp* behind. Keep installer
		// temporaries inside the private directory joined by Wait.
		for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
			spec.Environment[name] = dir
		}
	}
	// A session may run child commands that also write JSON to stdout.
	if provider.Framed {
		c.prefix = "OPENIDE-" + rand.Text() + ":"
		spec.Environment["OPENIDE_REPLY_PREFIX"] = c.prefix
	}
	c.out.Buffer(make([]byte, 64<<10), maxFrame+len(c.prefix)+2)
	// EOF allows an idle workspace to release COM objects on its owning thread.
	// Force termination of the process tree if an evaluation prevents shutdown.
	process, err := buildprocess.Start(context.WithoutCancel(c.ctx), spec, func(stream buildprocess.Stream, chunk string) {
		if stream == buildprocess.Stdout {
			_, _ = io.WriteString(writer, chunk)
		} else {
			c.log(chunk)
		}
	})
	if err != nil {
		in.Close()
		reader.Close()
		writer.Close()
		if c.executable != "" {
			return launcherFailure(err)
		}
		return err
	}
	c.in, c.process, c.reader = in, process, reader
	stop := context.AfterFunc(c.ctx, func() {
		reader.Close()
		go in.Close()
		timer := time.NewTimer(time.Second)
		defer timer.Stop()
		select {
		case <-c.done:
		case <-timer.C:
			process.Kill()
		}
	})
	go func() {
		// Expire previews as soon as the interpreter exits. Disarm the
		// explicit shutdown path so it cannot cut off a final stop reply.
		<-process.Exited()
		stop()
		c.cancel()
		err := process.Wait()
		in.Close()
		writer.CloseWithError(err)
		// Closing the writer also releases Do when the child sent no reply.
		// Keep artifacts available until any final validation has finished.
		c.mu.Lock()
		defer c.mu.Unlock()
		c.cleanupErr = os.RemoveAll(dir)
		close(c.done)
	}()
	return nil
}

// Do must run off the window thread. Serialize startup, the optional handshake
// and evaluation so no reply can be applied to a different request.
func (c *Client) Do(ctx context.Context, req Request) (resp Response, err error) {
	return c.DoWithStartup(ctx, req, nil)
}

// DoWithStartup delivers the greeting before an implicit first command.
// The callback runs on the worker thread while the session is locked and
// must only enqueue output. It never sees an explicit start or a later call.
func (c *Client) DoWithStartup(ctx context.Context, req Request, started func(string)) (resp Response, err error) {
	return c.DoInteractive(ctx, req, started, nil, nil)
}

// DoInteractive optionally delivers cumulative console snapshots and stdin
// prompts during a local, interruptible Ark execution. Callbacks must enqueue
// work without waiting for the UI. No callback outlives the current request.
func (c *Client) DoInteractive(ctx context.Context, req Request, started, output func(string), input func(*InputRequest)) (resp Response, err error) {
	return c.doInteractive(ctx, req, started, output, input, nil)
}

func (c *Client) doInteractive(ctx context.Context, req Request, started, output func(string), input func(*InputRequest), publish func(string)) (resp Response, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if t := req.interrupt; t != nil {
		// finish runs before this lock is released. Reusing a request or
		// sending a copy to another client cannot rearm its old handle.
		if t.client != c || t.finished || !req.interruptible() {
			req.interrupt = nil
		} else {
			defer t.finish()
		}
	}
	if err := ctx.Err(); err != nil {
		return Response{}, err
	}
	if err := c.ctx.Err(); err != nil {
		return Response{}, err
	}
	if c.ark != nil && c.ark.debugging {
		return Response{}, ErrArkDebugBusy
	}
	// DAP frames can only be sent through OpenArkDebug.
	if req.Op == "arkDebug" || req.Op == "arkDebugInput" || req.Op == "arkDebugEnd" {
		return Response{}, ErrUnavailable
	}
	if c.ArkDebugFailed() {
		return Response{}, ErrArkDebugFailed
	}
	stop := context.AfterFunc(ctx, c.Close)
	defer func() {
		stop()
		if req.AgentCall != "" {
			resp.Diagnostics = c.takeLog()
		} else {
			resp.Log += c.takeLog()
		}
		if err != nil {
			c.Close()
			if ctx.Err() != nil {
				err = ctx.Err()
			}
		}
	}()
	if c.in == nil {
		if err = c.start(); err != nil {
			return Response{}, err
		}
		intro, e := c.exchange(Request{Op: "start", MergeConsole: req.MergeConsole})
		if e != nil {
			return intro, e
		}
		if !intro.OK {
			if c.ark != nil && c.ark.setup == nil && intro.ErrorCode == "missingJSONLite" && req.AgentCall == "" {
				intro.JSONLiteTarget = readJSONLiteTarget(c.dir, c.root, c.executable)
			}
			return intro, fmt.Errorf("session startup: %s", intro.Error)
		}
		if c.ark != nil {
			if path := intro.RScriptPath; filepath.IsAbs(path) && !strings.ContainsAny(path, "\x00\r\n") {
				c.ark.launcher = path
			}
			// Project warnings can precede the welcome text. Only the
			// handshake's runtime metadata identifies this installation.
			if version := intro.RVersion; len(version) <= 64 && arkRVersion.MatchString(version) {
				c.ark.version = version
			}
			c.ark.ready.Store(true)
		}
		if req.Op == "start" {
			return intro, nil
		}

		if started != nil {
			started(intro.Output)
		}
		resp, err = c.exchangeInteractive(req, output, input, publish)
		// Startup text includes local workspace and library paths.
		if req.AgentCall == "" {
			if started == nil {
				resp.Output = intro.Output + resp.Output
			}
			resp.Log = intro.Log + resp.Log
		}
		if resp.Libraries == nil {
			resp.Libraries = intro.Libraries
		}
		if resp.Objects == nil {
			resp.Objects = intro.Objects
			resp.BuiltinObjects = intro.BuiltinObjects
		}
		if resp.Environments == nil {
			resp.Environments = intro.Environments
		}
		if resp.ConsoleIndex == nil {
			resp.ConsoleIndex = intro.ConsoleIndex
		} else if resp.ConsoleIndex.Packages == nil && intro.ConsoleIndex != nil {
			resp.ConsoleIndex.Packages = intro.ConsoleIndex.Packages
		}
		return resp, err
	}
	return c.exchangeInteractive(req, output, input, publish)
}

func (c *Client) exchange(req Request) (Response, error) {
	return c.exchangeInteractive(req, nil, nil, nil)
}

func (c *Client) exchangeInteractive(req Request, output func(string), input func(*InputRequest), publish func(string)) (Response, error) {
	c.allowPlotRequests = false
	c.next++
	req.ID = c.next
	if c.ark == nil || req.interrupt == nil || req.Op != "execute" || !req.MergeConsole || req.AgentCall != "" {
		output, input = nil, nil
	}
	var preview *consolePreview
	if output != nil {
		preview = prepareConsolePreview(c.dir, req.ID)
	}
	if publish != nil {
		if preview == nil {
			return Response{ID: req.ID, ErrorCode: "shinyPrepareFailed"}, nil
		}
		receipt, err := prepareShinyReceipt(c.dir, req.ID, publish)
		if err != nil {
			return Response{ID: req.ID, ErrorCode: "shinyPrepareFailed"}, nil
		}
		defer receipt.close()
		preview.shiny = receipt
		req.Code = receipt.launch(req.Code)
	}
	frame := struct {
		Request
		Interruptible    bool `json:"interruptible,omitempty"`
		InteractiveInput bool `json:"interactiveInput,omitempty"`
		StreamConsole    bool `json:"streamConsole,omitempty"`
	}{req, req.interrupt != nil, input != nil, preview != nil}
	if err := json.NewEncoder(c.in).Encode(frame); err != nil {
		return Response{}, err
	}
	if preview != nil {
		stop := preview.watch(c, output)
		defer stop()
	}
	for c.out.Scan() {
		line := c.out.Bytes()
		if len(line) == 0 {
			continue
		}
		var result struct {
			Response
			ExecutingPID int         `json:"executingPID"`
			InputRequest *inputFrame `json:"inputRequest"`
		}
		// Programs invoked by a session can write directly to its stdout.
		// Keep incidental diagnostics, but never consume an unrelated reply.
		data, marked := bytes.CutPrefix(line, []byte(c.prefix))
		if !marked {
			c.log(string(line) + "\n")
			continue
		}
		if err := json.Unmarshal(data, &result); err != nil {
			return Response{}, err
		}
		if result.ID != req.ID {
			return Response{}, errors.New("unexpected session response ID")
		}
		if prompt := result.InputRequest; prompt != nil {
			if input == nil || result.ExecutingPID != 0 {
				return Response{}, errInputFrame
			}
			request, err := req.interrupt.prompt(prompt)
			if err != nil {
				return Response{}, err
			}
			if request != nil {
				if preview != nil {
					preview.callbacks.Lock()
				}
				input(request)
				if preview != nil {
					preview.callbacks.Unlock()
				}
			}
			continue
		}
		if result.ExecutingPID != 0 && req.interrupt != nil {
			req.interrupt.arm(result.ExecutingPID)
			continue
		}
		if req.interrupt != nil {
			req.interrupt.finish()
		}
		if err := validate(c.dir, &result.Response); err != nil {
			return Response{}, err
		}
		req.acceptTablePins(result.Table)
		c.allowPlotRequests = result.AllowAutoRefresh
		if c.ark != nil && req.Op == "stop" && result.OK {
			c.ark.ready.Store(false)
		}
		return result.Response, nil
	}
	if err := c.out.Err(); err != nil {
		return Response{}, err
	}
	return Response{}, io.ErrUnexpectedEOF
}

func validateTable(t *Table) error {
	if t.SourceTotal != nil && *t.SourceTotal < t.Total {
		return errors.New("invalid unfiltered row count")
	}
	if t.Offset < 0 || t.Total < t.Offset || t.Total-t.Offset < len(t.Rows) || t.ColumnOffset < 0 ||
		t.TotalColumns < t.ColumnOffset || t.TotalColumns-t.ColumnOffset < len(t.Columns) || len(t.Rows) > 1000 || len(t.Columns) > 256 {
		return errors.New("invalid table dimensions")
	}
	for _, r := range t.Rows {
		if len(r) != len(t.Columns) {
			return errors.New("invalid row width")
		}
	}
	// Labels may repeat and older providers omit both arrays. When present,
	// each must describe the same window, including after sorting.
	if len(t.RowNames) != 0 && len(t.RowNames) != len(t.Rows) {
		return errors.New("invalid table row names")
	}
	positions := t.SourceRows
	if (len(positions) != 0 || t.DrillToken != "") && len(positions) != len(t.Rows) {
		return errors.New("invalid table source mapping")
	}
	// Check uniqueness without changing display order. Ordinary ascending
	// pages allocate nothing. The filtered total is not a source bound.
	if !slices.IsSorted(positions) {
		positions = slices.Clone(positions)
		slices.Sort(positions)
	}
	for i, row := range positions {
		if row < 1 || t.SourceTotal != nil && row > *t.SourceTotal || i > 0 && positions[i-1] == row {
			return errors.New("invalid table source row")
		}
	}
	if len(t.CellDetails) == 0 {
		return nil
	}
	// Sparse details use local one-based coordinates, unlike source rows.
	// One bit per cell costs at most 32 KiB under the page limits above.
	cells := len(t.Rows) * len(t.Columns)
	if len(t.CellDetails) > cells {
		return errors.New("too many table cell details")
	}
	seen := make([]uint64, (cells+63)/64)
	for _, d := range t.CellDetails {
		if d.Row < 1 || d.Row > len(t.Rows) || d.Column < 1 || d.Column > len(t.Columns) {
			return errors.New("invalid table cell position")
		}
		index := (d.Row-1)*len(t.Columns) + d.Column - 1
		mask := uint64(1) << (index % 64)
		if seen[index/64]&mask != 0 {
			return errors.New("duplicate table cell detail")
		}
		seen[index/64] |= mask
	}
	return nil
}

func validate(dir string, reply *Response) error {
	if reply.Table != nil {
		if err := validateTable(reply.Table); err != nil {
			return err
		}
	}
	if d := reply.Drill; d != nil && d.Table != nil {
		if err := validateTable(d.Table); err != nil {
			return err
		}
	}
	if n := len(reply.PreviousWidgets); n >= WidgetHistoryLimit || n != 0 && reply.Widget == "" {
		return errors.New("invalid session widget history")
	}
	if len(reply.Plots) == 0 && reply.Widget == "" && reply.PlotExport == "" {
		return nil
	}
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	if path := reply.PlotExport; path != "" {
		ext := filepath.Ext(path)
		if (ext != ".svg" && ext != ".pdf") || !plotFile(root, path, "vector-", ext) {
			return errInvalidPlot
		}
	}
	check := func(path, ext string) (string, error) {
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			return "", err
		}
		rel, err := filepath.Rel(root, resolved)
		if err != nil || !filepath.IsLocal(rel) || filepath.Ext(resolved) != ext {
			return "", errors.New("unexpected session artifact path")
		}
		info, err := os.Stat(resolved)
		if err != nil || !info.Mode().IsRegular() {
			return "", errors.New("invalid session artifact")
		}
		return resolved, nil
	}
	for i, path := range reply.Plots {
		if reply.Plots[i], err = check(path, ".png"); err != nil {
			return err
		}
	}
	if reply.Widget != "" {
		if reply.Widget, err = check(reply.Widget, ".html"); err != nil {
			return err
		}
		if len(reply.PreviousWidgets) > 0 {
			// Each save has its own directory, even when the R value is reused.
			seen := map[string]bool{reply.Widget: true}
			for i, path := range reply.PreviousWidgets {
				resolved, err := check(path, ".html")
				if err != nil {
					return err
				}
				if seen[resolved] {
					return errors.New("repeated session widget path")
				}
				seen[resolved] = true
				reply.PreviousWidgets[i] = resolved
			}
		}
	}
	return nil
}
