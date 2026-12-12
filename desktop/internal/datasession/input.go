package datasession

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"unicode/utf8"
)

const (
	// R reserves the last two bytes of its console buffer for newline and NUL.
	MaxInputBytes = 4094
	// The adapter wraps passwords in two markers to preserve whitespace.
	MaxPasswordBytes = MaxInputBytes - 2
)

// ValidInput applies the same line and size limits in the UI and on the wire.
func (r *InputRequest) ValidInput(value string) bool {
	if r == nil {
		return false
	}
	limit := MaxInputBytes
	if r.Password {
		limit = MaxPasswordBytes
	}
	return len(value) <= limit && utf8.ValidString(value) && !strings.ContainsAny(value, "\x00\r\n\u0085\u2028\u2029")
}

var errInputFrame = errors.New("unexpected session input request")

type inputFrame struct {
	Token    string `json:"token"`
	Prompt   string `json:"prompt"`
	Password bool   `json:"password"`
}

// InputRequest identifies a single prompt in one running Ark execution.
// Reply on a worker, not on the window thread. Never append a password to
// console output or history.
type InputRequest struct {
	Prompt   string
	Password bool
	owner    *Interrupt
	token    string
}

func (t *Interrupt) prompt(frame *inputFrame) (*InputRequest, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.sent || t.finished || t.client.ctx.Err() != nil {
		return nil, nil
	}
	_, used := t.inputTokens[frame.Token]
	if t.process == nil || t.requestID == 0 || t.pending != nil || used || len(frame.Token) == 0 || len(frame.Token) > 128 {
		return nil, errInputFrame
	}
	if t.inputTokens == nil {
		t.inputTokens = make(map[string]struct{})
	}
	t.inputTokens[frame.Token] = struct{}{}
	t.pending = &InputRequest{Prompt: frame.Prompt, Password: frame.Password, owner: t, token: frame.Token}
	return t.pending, nil
}

// Reply accepts one UTF-8 line, including the empty line. Invalid input
// leaves the prompt pending. An expired or already answered prompt is inert.
func (r *InputRequest) Reply(ctx context.Context, value string) error {
	if r == nil || r.owner == nil {
		return os.ErrClosed
	}
	if !r.ValidInput(value) {
		return os.ErrInvalid
	}
	t := r.owner
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.pending != r || t.finished || t.sent || t.client.ctx.Err() != nil {
		return os.ErrClosed
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Serialize with Send and finish. The session mutex is held by the
	// reader until finish has invalidated this prompt and released this lock.
	t.pending = nil
	reply := struct {
		Op    string `json:"op"`
		ID    int    `json:"id"`
		Token string `json:"token"`
		Value string `json:"value"`
	}{"arkInputReply", t.requestID, r.token, value}
	if err := json.NewEncoder(t.client.in).Encode(reply); err != nil {
		t.client.Close()
		return err
	}
	return nil
}
