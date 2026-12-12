package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"
)

const (
	// Ark's 4096-byte R console buffer includes a line ending and NUL.
	maxConsoleInput  = 4094
	maxConsolePrompt = 4096
)

var errConsoleInputDenied = errors.New("interactive input is unavailable")

// The token is scoped to one Jupyter input request. It contains no kernel
// credentials and is never re-used for another prompt in the same execution.
type consolePrompt struct {
	token             string
	header            []byte
	password, wrapped bool
}

func (p consolePrompt) value(value *string) (string, bool) {
	if value == nil || len(*value) > maxConsoleInput || (p.password && len(*value) > maxConsoleInput-2) ||
		!utf8.ValidString(*value) || strings.ContainsAny(*value, "\x00\r\n\u0085\u2028\u2029") {
		return "", false
	}
	if p.wrapped {
		// base::readline strips outer whitespace. Only our R askpass
		// wrapper removes these sentinels after receiving the answer.
		return "~" + *value + "~", true
	}
	return *value, true
}

func (c *console) ask(id int, m message) (consolePrompt, error) {
	var request struct {
		Prompt   string `json:"prompt"`
		Password bool   `json:"password"`
		Token    string `json:"token"`
	}
	if !utf8.Valid(m.content) || json.Unmarshal(m.content, &request) != nil {
		return consolePrompt{}, errors.New("invalid Ark input request")
	}
	text, wrapped := strings.CutPrefix(request.Prompt, c.passwordPrefix)
	wrapped = wrapped && c.passwordPrefix != ""
	if wrapped {
		request.Prompt, request.Password = text, true
	}
	if len(request.Prompt) > maxConsolePrompt {
		n := maxConsolePrompt
		for !utf8.RuneStart(request.Prompt[n]) {
			n--
		}
		request.Prompt = request.Prompt[:n]
	}
	request.Token = rand.Text()
	data, err := json.Marshal(map[string]any{"id": id, "inputRequest": request})
	if err != nil {
		return consolePrompt{}, err
	}
	return consolePrompt{token: request.Token, header: m.header, password: request.Password, wrapped: wrapped}, c.reply(data)
}
