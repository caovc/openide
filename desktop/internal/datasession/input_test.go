package datasession

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/buildprocess"
	"github.com/caovc/openide/integrations"
)

// Use anonymous pipes even for the fake adapter, so no input is persisted.
func inputPipe(t *testing.T) (*Client, *os.File) {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(func() {
		cancel()
		writer.Close()
		reader.Close()
	})
	return &Client{provider: &integrations.R, ark: &arkSession{}, ctx: ctx, cancel: cancel,
		in: writer, dir: t.TempDir(), prefix: "reply:", out: bufio.NewScanner(strings.NewReader("reply:{\"id\":1,\"ok\":true}\n"))}, reader
}

func TestArkInteractiveScope(t *testing.T) {
	for _, mode := range []string{"both", "no input", "no output", "no interrupt", "legacy", "agent", "split", "objects", "expired", "existing marker"} {
		t.Run(mode, func(t *testing.T) {
			c, reader := inputPipe(t)
			req := Request{Op: "execute", MergeConsole: true, Code: "invisible(NULL)"}
			token := c.PrepareInterrupt(&req)
			input := func(*InputRequest) { t.Error("unexpected prompt") }
			output := func(string) { t.Error("unexpected preview") }
			switch mode {
			case "no input":
				input = nil
			case "no output":
				output = nil
			case "no interrupt":
				req.interrupt = nil
			case "legacy":
				c.ark = nil
			case "agent":
				req.AgentCall = "approved"
			case "split":
				req.MergeConsole = false
			case "objects":
				req.Op = "objects"
			case "expired":
				token.finish()
			case "existing marker":
				if err := os.WriteFile(c.dir+"/stream-1.txt", []byte("console-123abc"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			reply, err := c.DoInteractive(t.Context(), req, nil, output, input)
			if err != nil || !reply.OK {
				t.Fatalf("request failed: %v", err)
			}
			var frame struct{ InteractiveInput, StreamConsole bool }
			if err := json.NewDecoder(reader).Decode(&frame); err != nil {
				t.Fatal(err)
			}
			wantInput := mode == "both" || mode == "no output" || mode == "existing marker"
			wantStream := mode == "both" || mode == "no input"
			if frame.InteractiveInput != wantInput || frame.StreamConsole != wantStream {
				t.Fatalf("incorrect interactive flags: %+v", frame)
			}
		})
	}
}

func TestArkInputSingleUse(t *testing.T) {
	c, reader := inputPipe(t)
	h := &Interrupt{client: c, process: &buildprocess.Process{}, requestID: 8, armed: true}
	frame := &inputFrame{Prompt: "Password", Password: true, Token: "token-1"}
	in, err := h.prompt(frame)
	if err != nil || in == nil || !in.Password || in.Prompt != frame.Prompt {
		t.Fatal("missing prompt")
	}
	if _, err := h.prompt(&inputFrame{Token: "overlap"}); !errors.Is(err, errInputFrame) {
		t.Fatal("pending input replaced")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if in.Reply(ctx, "canceled") != context.Canceled {
		t.Fatal("canceled send consumed the prompt")
	}
	plain := &InputRequest{}
	if !plain.ValidInput("") || !plain.ValidInput(strings.Repeat("a", 4094)) || !plain.ValidInput(strings.Repeat("é", 2047)) ||
		plain.ValidInput(strings.Repeat("a", 4095)) || !in.ValidInput(strings.Repeat("é", 2046)) {
		t.Fatal("valid boundary input rejected")
	}
	for _, invalid := range []string{"\x00", "bad\nline", "\r", "\xff", "\u0085", "\u2028", "\u2029", strings.Repeat("a", 4093), strings.Repeat("é", 2047)} {
		if in.Reply(t.Context(), invalid) != os.ErrInvalid {
			t.Fatal("accepted invalid input")
		}
	}
	if err := in.Reply(t.Context(), ""); err != nil {
		t.Fatal(err)
	}
	if _, err := h.prompt(frame); !errors.Is(err, errInputFrame) {
		t.Fatal("replayed token accepted")
	}
	second, err := h.prompt(&inputFrame{Token: "token-2"})
	if err != nil || in.Reply(t.Context(), "late") != os.ErrClosed {
		t.Fatal("first reply reached the next prompt")
	}
	h.finish()
	if second.Reply(t.Context(), "late") != os.ErrClosed {
		t.Fatal("accepted input after completion")
	}
	c.in.Close()
	var control map[string]any
	decoder := json.NewDecoder(reader)
	if decoder.Decode(&control) != nil || len(control) != 4 || control["op"] != "arkInputReply" || control["id"] != float64(8) ||
		control["token"] != frame.Token || control["value"] != "" || decoder.Decode(&control) != io.EOF {
		t.Fatal("invalid or extra control frame")
	}
}

func TestArkInputInterruptRace(t *testing.T) {
	c, reader := inputPipe(t)
	h := &Interrupt{client: c, process: &buildprocess.Process{}, requestID: 2, ready: make(chan struct{}), armed: true}
	close(h.ready)
	in, err := h.prompt(&inputFrame{Token: "prompt"})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- in.Reply(t.Context(), "answer") }()
	if err := h.Send(t.Context()); err != nil {
		t.Fatal(err)
	}
	replyErr := <-done
	if replyErr != nil && replyErr != os.ErrClosed {
		t.Fatal(replyErr)
	}
	if prompt, err := h.prompt(&inputFrame{Token: "late"}); prompt != nil || err != nil {
		t.Fatal("prompt surfaced after interrupt")
	}
	c.in.Close()
	decoder := json.NewDecoder(reader)
	var frame struct{ Op string }
	if replyErr == nil && (decoder.Decode(&frame) != nil || frame.Op != "arkInputReply") {
		t.Fatal("response did not precede the interrupt")
	}
	if decoder.Decode(&frame) != nil || frame.Op != "arkInterrupt" || decoder.Decode(&frame) != io.EOF {
		t.Fatal("control frames interleaved or input sent after interrupt")
	}
}
