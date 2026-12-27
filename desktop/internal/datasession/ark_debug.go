package datasession

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var (
	ErrArkDebugBusy   = errors.New("R session is reserved for debugging")
	ErrArkDebugFailed = errors.New("Ark debugger did not detach cleanly")
)

// ArkDebugFailed reports a failed cleanup receipt. Keep the process alive
// until the user restarts it, but do not submit work to an unknown R state.
func (c *Client) ArkDebugFailed() bool {
	return c != nil && c.ark != nil && c.ark.debugFault.Load()
}

// ArkDebug is the frame stream of one launch. Close only ends the
// debugger. Wait observes its final receipt after Ark clears stop rules.
type ArkDebug struct {
	input     *io.PipeWriter
	closeOnce sync.Once
	closing   chan struct{}
	done      chan struct{}
	err       error
}

func (s *ArkDebug) Write(data []byte) (int, error) { return s.input.Write(data) }
func (s *ArkDebug) Close() error {
	s.closeOnce.Do(func() { close(s.closing) })
	return s.input.Close()
}
func (s *ArkDebug) Wait() error { <-s.done; return s.err }

// OpenArkDebug requires the same verified, packaged executable used to
// start this console. No workspace path or kernel credential is forwarded
// to another process. The caller supplies frames from Core, never R source.
func (c *Client) OpenArkDebug(ctx context.Context, adapter string, output func([]byte)) (*ArkDebug, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c == nil || c.ArkDirectory() == "" || output == nil || !filepath.IsAbs(adapter) {
		return nil, ErrUnavailable
	}
	if !c.mu.TryLock() {
		return nil, ErrArkDebugBusy
	}
	defer c.mu.Unlock()
	if c.ArkDebugFailed() {
		return nil, ErrArkDebugFailed
	}
	if c.ark.debugging {
		return nil, ErrArkDebugBusy
	}
	if c.in == nil || c.ctx.Err() != nil || !sameArkAdapter(c.ark.adapter, adapter) {
		return nil, ErrUnavailable
	}
	c.next++
	cmd := arkDebugFrame{ID: c.next, Op: "arkDebug"}
	if err := json.NewEncoder(c.in).Encode(cmd); err != nil {
		c.Close()
		return nil, err
	}
	c.allowPlotRequests = false
	c.ark.debugging = true
	r, w := io.Pipe()
	stream := &ArkDebug{input: w, closing: make(chan struct{}), done: make(chan struct{})}
	go c.serveArkDebug(ctx, stream, r, cmd.ID, output)
	return stream, nil
}

func sameArkAdapter(original os.FileInfo, path string) bool {
	if original == nil {
		return false
	}
	current, err := os.Stat(path)
	return err == nil && os.SameFile(original, current) && original.Size() == current.Size() && original.ModTime().Equal(current.ModTime())
}

type arkDebugFrame struct {
	ID    int    `json:"id"`
	Op    string `json:"op,omitempty"`
	Debug []byte `json:"debug,omitempty"`
	OK    *bool  `json:"ok,omitempty"`
}

func (c *Client) serveArkDebug(ctx context.Context, stream *ArkDebug, in *io.PipeReader, id int, output func([]byte)) {
	defer close(stream.done)
	stop := context.AfterFunc(ctx, func() { _ = stream.Close() })
	defer stop()
	// Do not apply a deadline to a paused program. After a close request
	// leave time for Ark's startup (20 s) and bounded detach (5 s).
	// A lost pipe can otherwise keep the desktop waiting indefinitely.
	finished := make(chan struct{})
	watchDone := make(chan struct{})
	go func() {
		defer close(watchDone)
		select {
		case <-finished:
			return
		case <-stream.closing:
		}
		timeout := time.NewTimer(30 * time.Second)
		defer timeout.Stop()
		select {
		case <-finished:
		case <-timeout.C:
			c.ark.debugFault.Store(true)
			c.Close()
		}
	}()
	sent := make(chan error, 1)
	go func() {
		err := c.writeArkDebug(in, id)
		if err != nil {
			c.Close()
		}
		sent <- err
	}()
	ok, err := c.readArkDebug(id, output)
	if err != nil {
		c.Close()
	}
	_ = in.Close()
	// End-of-input may follow the receipt. Drain it before allowing the
	// next console command to claim the pipe.
	stream.err = errors.Join(err, <-sent)
	close(finished)
	<-watchDone
	if !ok || stream.err != nil || c.ArkDebugFailed() {
		c.ark.debugFault.Store(true)
		stream.err = errors.Join(ErrArkDebugFailed, stream.err)
	}
	c.mu.Lock()
	c.ark.debugging = false
	c.mu.Unlock()
}

func (c *Client) writeArkDebug(in *io.PipeReader, id int) error {
	encoder := json.NewEncoder(c.in)
	var buf [64 << 10]byte
	for {
		n, err := in.Read(buf[:])
		if n != 0 {
			if e := encoder.Encode(arkDebugFrame{ID: id, Op: "arkDebugInput", Debug: buf[:n]}); e != nil {
				return e
			}
		}
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrClosedPipe) {
			return encoder.Encode(arkDebugFrame{ID: id, Op: "arkDebugEnd"})
		}
		if err != nil {
			return err
		}
	}
}

func (c *Client) readArkDebug(id int, output func([]byte)) (bool, error) {
	for c.out.Scan() {
		line := c.out.Bytes()
		data, marked := bytes.CutPrefix(line, []byte(c.prefix))
		if !marked {
			if len(line) > 0 {
				c.log(string(line) + "\n")
			}
			continue
		}
		var msg arkDebugFrame
		if len(data) > 96<<10 || json.Unmarshal(data, &msg) != nil || msg.ID != id || msg.Op != "" || len(msg.Debug) > 64<<10 {
			return false, errors.New("invalid Ark debugger frame")
		}
		if msg.OK != nil && len(msg.Debug) == 0 {
			return *msg.OK, nil
		}
		if msg.OK != nil || len(msg.Debug) == 0 {
			return false, errors.New("ambiguous Ark debugger frame")
		}
		output(msg.Debug)
	}
	if err := c.out.Err(); err != nil {
		return false, err
	}
	return false, io.ErrUnexpectedEOF
}
