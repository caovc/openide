package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"
)

func signatureReply(t *testing.T, names []string, active int) []byte {
	t.Helper()
	label := "score("
	var params []any
	for i, name := range names {
		if i != 0 {
			label += ", "
		}
		start := len(label)
		label += name
		params = append(params, map[string]any{"label": []int{start, len(label)}, "documentation": fmt.Sprintf("argument %d", i)})
	}
	sig := map[string]any{"label": label + ")", "parameters": params}
	data, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 3, "result": map[string]any{"signatures": []any{sig}, "activeParameter": active, "data": int64(9007199254740993)},
	})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestArkSignatureBytePairs(t *testing.T) {
	long := make([]string, 140)
	for i := range long {
		long[i] = fmt.Sprintf("argument_%d = 0", i)
	}
	if fixed := fixSignatureHelp(signatureReply(t, long, 0)); fixed != nil {
		t.Fatal("a visible ASCII argument did not need a shortened label")
	}
	long[138] = "净额 = FALSE"
	for _, tc := range []struct {
		name   string
		params []string
		active int
	}{
		{"multibyte", []string{"数据", "status = '🧭'", "净额 = FALSE"}, 2},
		{"early", long, 0}, {"middle", long, 47}, {"late", long, 138},
		{"long default", []string{"x", "净额 = " + strings.Repeat("列", 700), "y"}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := signatureReply(t, tc.params, tc.active)
			fixed := fixSignatureHelp(body)
			var msg struct {
				Result struct {
					ActiveParameter int
					Data            int64
					Signatures      []struct {
						Label      string
						Parameters []struct {
							Label         [2]int
							Documentation string
						}
						ActiveParameter *int
					}
				}
			}
			if json.Unmarshal(fixed, &msg) != nil || len(msg.Result.Signatures) != 1 || msg.Result.Data != 9007199254740993 {
				t.Fatalf("bad reply: %s", fixed)
			}
			sig, index := msg.Result.Signatures[0], msg.Result.ActiveParameter
			if index < 0 || index >= len(sig.Parameters) || sig.ActiveParameter != nil && *sig.ActiveParameter != index ||
				tc.name != "early" && (len(sig.Parameters) > signatureParameterLimit || utf8.RuneCountInString(sig.Label) > signatureLabelLimit) ||
				!strings.HasPrefix(sig.Label, "score(") || !strings.HasSuffix(sig.Label, ")") {
				t.Fatalf("invalid preview or position %d: %s", index, sig.Label)
			}
			if tc.name == "early" && len(sig.Parameters) != len(tc.params) {
				t.Fatal("an early argument lost the full parameter list")
			}
			units := utf16.Encode([]rune(sig.Label))
			for i, p := range sig.Parameters {
				start, end := p.Label[0], p.Label[1]
				original := tc.active + i - index
				if start < 0 || start >= end || end > len(units) || original < 0 || original >= len(tc.params) ||
					p.Documentation != fmt.Sprintf("argument %d", original) {
					t.Fatalf("invalid parameter %d: %+v", i, p)
				}
				got := string(utf16.Decode(units[start:end]))
				if got != tc.params[original] && !(tc.name == "long default" && strings.HasPrefix(got, "净额 = 列") && strings.HasSuffix(got, "…")) {
					t.Fatalf("wrong parameter %d: %s", i, got)
				}
			}
		})
	}
	for _, span := range []string{"[6,8]", "[6,7]", "[7,10]", "[6,15]", "[6,6]", "\"数据\""} {
		body := fmt.Appendf(nil, `{"jsonrpc":"2.0","id":3,"result":{"signatures":[{"label":"score(数据)","parameters":[{"label":%s}]}]}}`, span)
		if fixSignatureHelp(body) != nil {
			t.Fatalf("rewrote a compliant or malformed label: %s", span)
		}
	}
}

func TestSignatureTransportScopesAndReleasesIDs(t *testing.T) {
	const request = `{"jsonrpc":"2.0","id":3,"method":"textDocument/signatureHelp","params":{}}`
	reply := signatureReply(t, []string{"数据", "净额"}, 1)
	frame := func(body []byte) []byte {
		return fmt.Appendf(nil, "Content-Type: application/vscode-jsonrpc; charset=utf-8\r\ncontent-length: %d\r\n\r\n%s", len(body), body)
	}
	var s signatureTransport
	send := func(client bool, body []byte, want []byte) {
		t.Helper()
		var out bytes.Buffer
		if err := s.copyFrames(&out, bytes.NewReader(frame(body)), client); err != nil || !bytes.Equal(out.Bytes(), frame(want)) {
			t.Fatalf("err=%v, wrong frame: %s", err, out.String())
		}
	}
	pass := func(client bool, body string) { t.Helper(); send(client, []byte(body), []byte(body)) }
	send(false, reply, reply)
	pass(true, request)
	pass(false, `{"jsonrpc":"2.0","id":3,"method":"workspace/configuration","params":{}}`)
	pass(true, `{"jsonrpc":"2.0","id":3,"result":null}`)
	pass(false, `{"jsonrpc":"2.0","method":"textDocument/publishDiagnostics","params":{}}`)
	pass(false, `{"jsonrpc":"2.0","id":"3","result":null}`)
	send(false, reply, fixSignatureHelp(reply))
	send(false, reply, reply)
	if s.waiting() {
		t.Fatal("finished request was retained")
	}
	stringID := func(b []byte) []byte {
		return bytes.Replace(b, []byte(`"id":3`), []byte(`"id":"3"`), 1)
	}
	send(true, stringID([]byte(request)), stringID([]byte(request)))
	send(false, reply, reply)
	send(false, stringID(reply), fixSignatureHelp(stringID(reply)))
	if s.waiting() {
		t.Fatal("finished string request was retained")
	}
	for _, tc := range []struct {
		client bool
		body   string
	}{
		{true, `{"jsonrpc":"2.0","method":"$/cancelRequest","params":{"id":3}}`},
		{true, `{"jsonrpc":"2.0","id":3,"method":"textDocument/completion"}`},
		{true, `{"jsonrpc":"2.0","id":"bye","method":"shutdown"}`},
		{false, `{"jsonrpc":"2.0","id":3,"error":{"code":-32800,"message":"cancelled"}}`},
		{false, `{"jsonrpc":"2.0","id":3,"result":null}`},
	} {
		pass(true, request)
		pass(tc.client, tc.body)
		if s.waiting() {
			t.Fatalf("did not release ID on %s", tc.body)
		}
		send(false, reply, reply)
	}
}
