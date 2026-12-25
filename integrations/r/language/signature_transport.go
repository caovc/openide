package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"sync"
)

// A server request may reuse a client request's ID. Only a response to the
// corresponding pending client request can be adjusted on the way back.
type signatureTransport struct {
	mu      sync.Mutex
	pending map[string]string
}

const (
	signatureMethod      = "textDocument/signatureHelp"
	completionMethod     = "textDocument/completion"
	maxSignatureFrame    = 8 << 20
	maxSignatureRequests = 128
)

func (s *signatureTransport) waiting() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.pending) != 0
}

func (s *signatureTransport) reset() {
	s.mu.Lock()
	clear(s.pending)
	s.mu.Unlock()
}

func signatureRequestID(raw json.RawMessage) string {
	if len(raw) == 0 || len(raw) > 256 {
		return ""
	}
	if raw[0] == '"' {
		var id string
		if json.Unmarshal(raw, &id) == nil {
			return "s:" + id
		}
	} else if _, err := strconv.ParseInt(string(raw), 10, 64); err == nil {
		return string(raw)
	}
	return ""
}

func (s *signatureTransport) match(body []byte, fromClient bool) (string, json.RawMessage) {
	// Most frames are unrelated (document changes, progress, diagnostics).
	if !s.waiting() && (!fromClient || !bytes.Contains(body, []byte("signatureHelp")) && !bytes.Contains(body, []byte("completion"))) {
		return "", nil
	}
	var msg struct {
		JSONRPC string
		ID      json.RawMessage
		Method  string
		Params  json.RawMessage
		Result  json.RawMessage
		Error   json.RawMessage
	}
	if json.Unmarshal(body, &msg) != nil || msg.JSONRPC != "2.0" {
		return "", nil
	}
	id := signatureRequestID(msg.ID)
	s.mu.Lock()
	defer s.mu.Unlock()
	if fromClient {
		switch msg.Method {
		case "shutdown", "exit":
			clear(s.pending)
		case "$/cancelRequest":
			var cancel struct{ ID json.RawMessage }
			if json.Unmarshal(msg.Params, &cancel) == nil {
				delete(s.pending, signatureRequestID(cancel.ID))
			}
		case "": // Reply to a server request.
		default:
			delete(s.pending, id)
			if id == "" || (msg.Method != signatureMethod && msg.Method != completionMethod) || len(s.pending) >= maxSignatureRequests {
				return "", nil
			}
			if s.pending == nil {
				s.pending = make(map[string]string)
			}
			s.pending[id] = msg.Method
		}
		return "", nil
	}
	method := s.pending[id]
	if msg.Method != "" || method == "" || msg.Result == nil && msg.Error == nil {
		return "", nil
	}
	delete(s.pending, id)
	if msg.Error != nil {
		return "", nil
	}
	return method, msg.Result
}

// Keep all headers and opaque payloads byte-for-byte, replacing only the
// decimal Content-Length when a matching response has changed. Oversized
// frames bypass inspection and cannot leave an ambiguous ID in the map.
func (s *signatureTransport) copyFrames(dst io.Writer, src io.Reader, fromClient bool) error {
	const maxHeader = 8192
	r := bufio.NewReaderSize(src, maxHeader)
	header := make([]byte, 0, 128)
	scratch := make([]byte, 32<<10)
	for {
		header = header[:0]
		start, end := 0, 0
		var size int64
		for {
			line, err := r.ReadSlice('\n')
			if err == io.EOF && len(header)+len(line) == 0 {
				return nil
			}
			if err != nil {
				return err
			}
			if len(header)+len(line) > maxHeader {
				return errors.New("LSP headers too large")
			}
			header = append(header, line...)
			if bytes.Equal(line, []byte("\r\n")) {
				break
			}
			key, value, ok := bytes.Cut(line, []byte(":"))
			if !ok || !bytes.EqualFold(key, []byte("Content-Length")) {
				continue
			}
			value = bytes.TrimSpace(value)
			size, err = strconv.ParseInt(string(value), 10, 64)
			if err != nil || size <= 0 || start != 0 {
				return errors.New("invalid LSP length")
			}
			start = len(header) - len(line) + bytes.Index(line, value)
			end = start + len(value)
		}
		if start == 0 {
			return errors.New("missing LSP length")
		}
		if size > maxSignatureFrame || !fromClient && size > int64(len(scratch)) && !s.waiting() {
			if size > maxSignatureFrame {
				s.reset()
			}
			if _, err := dst.Write(header); err != nil {
				return err
			}
			if _, err := io.CopyN(dst, r, size); err != nil {
				return err
			}
			continue
		}
		body := scratch
		if size > int64(len(body)) {
			body = make([]byte, size)
		}
		body = body[:size]
		if _, err := io.ReadFull(r, body); err != nil {
			return err
		}
		method, result := s.match(body, fromClient)
		var updated []byte
		switch method {
		case signatureMethod:
			updated = fixSignatureHelp(body)
		case completionMethod:
			updated = orderArkCompletions(body, result)
		}
		if updated != nil {
			header = append(strconv.AppendInt(header[:start:start], int64(len(updated)), 10), header[end:]...)
			body = updated
		}
		if _, err := dst.Write(header); err != nil {
			return err
		}
		if _, err := dst.Write(body); err != nil {
			return err
		}
	}
}
