// Package sasflow defines a portable, ordered SAS program flow. Files store
// only source text. Selection, execution and session state stay local to the IDE.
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
	if len(d.Steps) > MaxSteps {
		return nil, ErrLimit
	}
	for _, step := range d.Steps {
		if !step.Valid() {
			return nil, ErrInvalid
		}
	}
	return d.Steps, nil
}

// Fits checks a prospective edit or insertion without copying other steps.
func Fits(steps []Step, index int, next Step) bool {
	if index < 0 || index > len(steps) || index == len(steps) && index >= MaxSteps {
		return false
	}
	size := len(next.Title) + len(next.Code)
	for i, step := range steps {
		if i != index {
			size += len(step.Title) + len(step.Code)
		}
	}
	return size <= MaxFileBytes
}

func Encode(steps []Step) ([]byte, error) {
	if len(steps) > MaxSteps {
		return nil, ErrLimit
	}
	total := 0
	for _, step := range steps {
		if !step.Valid() {
			return nil, ErrInvalid
		}
		total += len(step.Title) + len(step.Code)
		if total > MaxFileBytes {
			return nil, ErrLimit
		}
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
