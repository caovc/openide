package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Core bounds each label to 512 characters (including its ellipsis) and
// retains the first 128 parameter records. Keep an active parameter outside
// those limits visible, including the documentation that belongs to it.
const (
	signatureLabelLimit     = 512
	signatureParameterLimit = 128
)

type arkParameter struct {
	fields map[string]any
	text   string
	end    int
}

func signatureIndex(v any, fallback int) int {
	if n, ok := v.(json.Number); ok {
		if i, err := n.Int64(); err == nil && i >= 0 && i <= maxSignatureFrame {
			return int(i)
		}
	}
	return fallback
}

// Ark 0.1.252 uses UTF-8 byte pairs for the labels in name(a, b), where
// LSP requires UTF-16 offsets. Accept only a complete partition of that
// exact form, including the closing parenthesis. A compliant UTF-16 pair
// after a non-ASCII character cannot end at that byte boundary.
func arkParameters(label string, raw []any) ([]arkParameter, string, bool) {
	if len(raw) == 0 || len(label) == 0 {
		return nil, "", false
	}
	params := make([]arkParameter, len(raw))
	last := 0
	var prefix string
	for i, p := range raw {
		fields, _ := p.(map[string]any)
		pair, _ := fields["label"].([]any)
		if len(pair) != 2 {
			return nil, "", false
		}
		start, end := signatureIndex(pair[0], -1), signatureIndex(pair[1], -1)
		if start <= last || start >= end || end >= len(label) || !utf8.RuneStart(label[start]) || !utf8.RuneStart(label[end]) {
			return nil, "", false
		}
		if i == 0 {
			prefix = label[:start]
			if !strings.HasSuffix(prefix, "(") {
				return nil, "", false
			}
		} else if label[last:start] != ", " {
			return nil, "", false
		}
		params[i] = arkParameter{fields, label[start:end], end}
		last = end
	}
	return params, prefix, label[last:] == ")"
}

func signatureUnits(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// Clip at a rune boundary. This applies only to a single unusually long
// name or default whose text cannot fit even without any neighbours.
func signaturePreview(s string, limit int) string {
	n := 0
	for offset := range s {
		if n == limit-1 {
			return s[:offset] + "…"
		}
		n++
	}
	return s
}

func fixArkSignature(sig map[string]any, fallback int) (int, bool) {
	label, _ := sig["label"].(string)
	raw, _ := sig["parameters"].([]any)
	count := utf8.RuneCountInString(label)
	if count == len(label) && count <= signatureLabelLimit && len(raw) <= signatureParameterLimit {
		return -1, false
	}
	params, prefix, ok := arkParameters(label, raw)
	if !ok {
		return -1, false
	}
	active := fallback
	if v, exists := sig["activeParameter"]; exists {
		active = signatureIndex(v, -1)
	}
	first, last := 0, len(params)
	if active >= 0 && active < last && (active >= signatureParameterLimit ||
		count > signatureLabelLimit && utf8.RuneCountInString(label[:params[active].end]) >= signatureLabelLimit) {
		// Keep complete arguments around the active one. Omitted spans
		// have no corresponding parameter entry in the shorter label.
		if utf8.RuneCountInString(prefix) > 64 {
			prefix = signaturePreview(prefix, 63) + "("
		}
		// Reserve the closing parenthesis and a comma, space and
		// ellipsis on either side of the parameter window.
		room := signatureLabelLimit - utf8.RuneCountInString(prefix) - 1 - 2*3
		if utf8.RuneCountInString(params[active].text) > room {
			params[active].text = signaturePreview(params[active].text, room)
		}
		room -= utf8.RuneCountInString(params[active].text)
		first, last = active, active+1
		for last-first < signatureParameterLimit {
			next := last
			if last == len(params) || first > 0 && active-first < last-active {
				next = first - 1
			}
			if next < 0 || next >= len(params) {
				break
			}
			room -= 2 + utf8.RuneCountInString(params[next].text)
			if room < 0 {
				break
			}
			first, last = min(first, next), max(last, next+1)
		}
		if first > 0 {
			prefix += "…, "
		}
		active -= first
		sig["activeParameter"] = active
	} else if count == len(label) {
		return -1, false
	}
	var out strings.Builder
	out.WriteString(prefix)
	pos := signatureUnits(prefix)
	for i, p := range params[first:last] {
		if i != 0 {
			out.WriteString(", ")
			pos += 2
		}
		end := pos + signatureUnits(p.text)
		p.fields["label"] = []int{pos, end}
		out.WriteString(p.text)
		pos = end
	}
	if last < len(params) {
		out.WriteString(", …")
	}
	out.WriteByte(')')
	sig["label"] = out.String()
	sig["parameters"] = raw[first:last]
	return active, true
}

func fixSignatureHelp(body []byte) []byte {
	var reply map[string]any
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if !utf8.Valid(body) || decoder.Decode(&reply) != nil {
		return nil
	}
	help, _ := reply["result"].(map[string]any)
	signatures, _ := help["signatures"].([]any)
	selected := signatureIndex(help["activeSignature"], 0)
	changed := false
	for i, raw := range signatures {
		sig, _ := raw.(map[string]any)
		fallback := -1
		if i == selected {
			fallback = signatureIndex(help["activeParameter"], -1)
		}
		if active, ok := fixArkSignature(sig, fallback); ok {
			changed = true
			if fallback >= 0 && active >= 0 {
				help["activeParameter"] = active
			}
		}
	}
	if !changed {
		return nil
	}
	updated, err := json.Marshal(reply)
	if err != nil || len(updated) > maxSignatureFrame {
		return nil
	}
	return updated
}
