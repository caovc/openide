package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestArkOrdersCompletionBeforeAnyTruncation(t *testing.T) {
	const field = `{"label":"gross\\tUSD","sortText":"2-gross","insertText":"\"gross\\tUSD\"","data":{"i":9007199254740993}}`
	const fn = `{"label":"grouping","sortText":"4-1-grouping","kind":3,"insertText":"grouping($0)"}`
	const a = `{"label":"净额A","sortText":"2-total","textEdit":{"newText":"<净额>"}}`
	const b = `{"label":"净额B","sortText":"2-total"}`
	const z = `{"label":"z"}`
	const full = `{"jsonrpc":"2.0","id":27,"result":%s}`
	for _, envelope := range []string{"%s", `{"isIncomplete":true, "items": %s, "itemDefaults":{"data":"[1]"}}`} {
		want := fmt.Sprintf(envelope, "["+strings.Join([]string{field, a, b, fn, z}, ",")+"]")
		for _, order := range [][]string{{fn, z, b, a, field}, {field, z, b, a, fn}, {field, a, b, fn, z}} {
			raw := fmt.Sprintf(envelope, "[ "+strings.Join(order, ",\n  ")+" ]")
			body := []byte(fmt.Sprintf(full, raw))
			got := orderArkCompletions(body, []byte(raw))
			if order[1] == a {
				if got != nil {
					t.Fatalf("sorted result was rewritten: %s", got)
				}
			} else if string(got) != fmt.Sprintf(full, want) || !json.Valid(got) {
				t.Fatalf("wrong completion order or metadata: %s", got)
			}
		}
	}
	raw := "[" + strings.Repeat(fn+",", 8200) + field + "]"
	got := orderArkCompletions([]byte(fmt.Sprintf(full, raw)), []byte(raw))
	if !bytes.Contains(got, []byte(`"result":[`+field+",")) || bytes.Count(got, []byte(fn)) != 8200 {
		t.Fatal("field at the end of a large list was lost")
	}
	for _, raw := range []string{`null`, `[]`, `[{"label":"z"},{"label":"a"}]`, `[{"label":"z","sortText":"2"},null]`, `{"items":[]}`, `[{"label":"z","sortText":123}]`} {
		if updated := orderArkCompletions([]byte(fmt.Sprintf(full, raw)), []byte(raw)); updated != nil {
			t.Fatalf("changed opaque response %s", raw)
		}
	}
}

func TestArkCompletionTransportScopesAndReleasesIDs(t *testing.T) {
	var s signatureTransport
	send := func(client bool, body, want string) {
		t.Helper()
		frame := func(data string) string {
			return fmt.Sprintf("X-Test: 你好\r\nContent-Length: %d\r\n\r\n%s", len(data), data)
		}
		var out bytes.Buffer
		if err := s.copyFrames(&out, strings.NewReader(frame(body)), client); err != nil || out.String() != frame(want) {
			t.Fatalf("err=%v, wrong frame: %s", err, out.String())
		}
	}
	pass := func(client bool, body string) { t.Helper(); send(client, body, body) }
	const request = `{"jsonrpc":"2.0","id":3,"method":"textDocument/completion","params":{}}`
	const sign = `{"jsonrpc":"2.0","id":3,"method":"textDocument/signatureHelp","params":{}}`
	const reply = `{"jsonrpc":"2.0","id":3,"result":[{"label":"fn","sortText":"4"}, {"label":"col","sortText":"2"}]}`
	const sorted = `{"jsonrpc":"2.0","id":3,"result":[{"label":"col","sortText":"2"},{"label":"fn","sortText":"4"}]}`
	pass(false, reply)
	pass(true, sign)
	pass(true, request)
	pass(false, `{"jsonrpc":"2.0","id":3,"method":"workspace/configuration","params":{}}`)
	pass(true, reply)
	pass(false, strings.Replace(reply, `"id":3`, `"id":"3"`, 1))
	send(false, reply, sorted)
	pass(false, reply)
	pass(true, request)
	pass(true, sign)
	pass(false, reply)
	for _, tc := range []struct {
		client bool
		body   string
	}{
		{true, `{"jsonrpc":"2.0","method":"$/cancelRequest","params":{"id":3}}`},
		{true, `{"jsonrpc":"2.0","id":"bye","method":"shutdown"}`},
		{false, `{"jsonrpc":"2.0","id":3,"error":{"code":-32800,"message":"cancelled"}}`},
		{false, `{"jsonrpc":"2.0","id":3,"result":null}`},
	} {
		pass(true, request)
		pass(tc.client, tc.body)
		if s.waiting() {
			t.Fatal("did not release completion ID")
		}
		pass(false, reply)
	}
}
func TestArkOrdersCompletionsWithUnnamedMembers(t *testing.T) {
	const anon = `{"label":"","sortText":"2-","insertText":"\"\"","kind":6}`
	const field = `{"label":"grossAmount","sortText":"2-grossAmount","insertText":"\"grossAmount\"","kind":6}`
	const fn = `{"label":"grouping","sortText":"4-1-grouping","kind":3}`
	join := func(a, b, c string) string { return "[" + strings.Join([]string{a, b, c}, ",") + "]" }
	want := join(anon, field, fn)
	raw := join(fn, anon, field)
	if got := orderArkCompletions([]byte(raw), []byte(raw)); string(got) != want {
		t.Fatalf("unnamed member suppressed ordering: %s", got)
	}
	for _, bad := range []string{`{"sortText":"2-"}`, `{"label":null,"sortText":"2-"}`, `{"label":42}`} {
		raw = join(fn, bad, field)
		if got := orderArkCompletions([]byte(raw), []byte(raw)); got != nil {
			t.Fatalf("rewrote malformed member: %s", got)
		}
	}
}
