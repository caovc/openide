// Package sasflow defines a portable, ordered SAS program flow. Version-1
// files store step source text. Optional prerequisite links sit beside that
// text; a file without links is read and written exactly as before.
// A link may name the predecessor outcome that opens it. Selection,
// execution and session state stay local to the IDE.
package sasflow

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MaxSteps     = 256
	MaxCodeBytes = 4 << 20
	MaxFileBytes = 16 << 20
)

var (
	ErrInvalid = errors.New("invalid SAS flow")
	ErrLimit   = errors.New("SAS flow too large")
)

type Step struct {
	Title string `json:"title"`
	Code  string `json:"code"`
}

func (s Step) Valid() bool {
	return len(s.Code) <= MaxCodeBytes && utf8.ValidString(s.Code) &&
		strings.TrimSpace(s.Code) != "" && !strings.ContainsRune(s.Code, 0) &&
		utf8.ValidString(s.Title) && strings.TrimSpace(s.Title) != "" &&
		utf8.RuneCountInString(s.Title) <= 256 && strings.IndexFunc(s.Title, unicode.IsControl) < 0
}

type document struct {
	Version int    `json:"version"`
	Steps   []Step `json:"steps"`
}

func Decode(data []byte) ([]Step, error) {
	if len(data) > MaxFileBytes {
		return nil, ErrLimit
	}
	var d document
	reader := json.NewDecoder(bytes.NewReader(data))
	reader.DisallowUnknownFields()
	if !utf8.Valid(data) || !json.Valid(data) || reader.Decode(&d) != nil || d.Version != 1 || d.Steps == nil {
		return nil, ErrInvalid
	}
	// A compact input must also fit when it is saved in the editor's format.
	if err := validate(d.Steps); err != nil {
		return nil, err
	}
	return d.Steps, nil
}

// Fits checks an edit or append without changing the current flow or copying
// its source strings.
func Fits(steps []Step, index int, next Step) bool {
	if index < 0 || index > len(steps) || max(len(steps), index+1) > MaxSteps {
		return false
	}
	candidate := make([]Step, max(len(steps), index+1))
	copy(candidate, steps)
	candidate[index] = next
	return validate(candidate) == nil
}

// jsonTextBytes measures the contents of a valid UTF-8 JSON string with
// encoding/json's default HTML escaping, without allocating the escaped code.
func jsonTextBytes(s string) int {
	n := len(s)
	for _, r := range s {
		switch r {
		case '"', '\\', '\b', '\f', '\n', '\r', '\t':
			n++
		case '\u2028', '\u2029':
			n += 3 // three UTF-8 bytes become six ASCII bytes
		default:
			if r < 0x20 || r == '&' || r == '<' || r == '>' {
				n += 5
			}
		}
	}
	return n
}

func validate(steps []Step) error {
	if len(steps) > MaxSteps {
		return ErrLimit
	}
	// Let the encoder count the scaffolding, including indentation and the
	// quotes around each (empty) string. Reserve the final newline as well.
	skeleton, err := json.MarshalIndent(document{Version: 1, Steps: make([]Step, len(steps))}, "", "  ")
	if err != nil {
		return err
	}
	total := len(skeleton) + 1
	for _, step := range steps {
		if !step.Valid() {
			return ErrInvalid
		}
		total += jsonTextBytes(step.Title) + jsonTextBytes(step.Code)
		if total > MaxFileBytes {
			return ErrLimit
		}
	}
	return nil
}

func Encode(steps []Step) ([]byte, error) {
	if err := validate(steps); err != nil {
		return nil, err
	}
	if steps == nil {
		steps = []Step{}
	}
	data, err := json.MarshalIndent(document{Version: 1, Steps: steps}, "", "  ")
	if err != nil {
		return nil, err
	}
	if len(data) >= MaxFileBytes {
		return nil, ErrLimit
	}
	return append(data, '\n'), nil
}

type Status uint8

const (
	Ready Status = iota
	Queued
	Executing
	Completed
	Failed
	Skipped
)

// Sequence has exactly one outstanding request. Only a matching reply may
// advance it. Stopping never kills the shared SAS interpreter.
type Sequence struct {
	Index    int
	Token    string
	Stopping bool
	end      int
	status   []Status
}

func (s *Sequence) Status(index int) Status {
	if index >= 0 && index < len(s.status) {
		return s.status[index]
	}
	return Ready
}

func (s *Sequence) Begin(count, first, end int, token string) bool {
	if s.Token != "" || token == "" || count > MaxSteps || first < 0 || first >= end || end > count {
		return false
	}
	if len(s.status) != count {
		s.status = make([]Status, count)
	}
	s.Index, s.end, s.Token, s.Stopping = first, end, token, false
	s.status[first] = Executing
	for i := first + 1; i < end; i++ {
		s.status[i] = Queued
	}
	return true
}

func (s *Sequence) Stop() {
	if s.Token == "" {
		return
	}
	s.Stopping = true
	for i := s.Index + 1; i < s.end; i++ {
		s.status[i] = Skipped
	}
}

// Finish returns true only for a request that is ready to dispatch.
func (s *Sequence) Finish(token string, ok bool, next string) bool {
	if token == "" || token != s.Token {
		return false
	}
	if !ok {
		s.status[s.Index] = Failed
		s.Stop()
	} else {
		s.status[s.Index] = Completed
	}
	if next == "" {
		s.Stop()
	}
	if s.Stopping || s.Index+1 == s.end {
		s.Token, s.Stopping = "", false
		return false
	}
	s.Index++
	s.Token = next
	s.status[s.Index] = Executing
	return true
}
