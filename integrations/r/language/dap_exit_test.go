package main

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func TestDAPFinalExecutionReplyPrecedesExit(t *testing.T) {
	// A one-line body can return on the shell and IOPub sockets before
	// the control socket has delivered the response that resumed it.
	for _, command := range []string{"continue", "next", "stepIn", "stepOut", "pause"} {
		for _, order := range []string{"cis", "csi", "ics", "isc", "sci", "sic"} {
			t.Run(command+"/"+order, func(t *testing.T) {
				var out bytes.Buffer
				d := debugger{control: new(envelope), out: &out, running: true}
				if err := d.request(dapMessage{"command": command, "seq": float64(7)}); err != nil {
					t.Fatal(err)
				}
				frames := map[rune]message{
					'c': {Kind: "debug_reply", content: []byte(fmt.Sprintf(`{"type":"response","command":%q,"request_seq":7,"success":true}`, command))},
					'i': {Kind: "status", parent: []byte(`{"msg_type":"execute_request"}`), content: []byte(`{"execution_state":"idle"}`)},
					's': {Kind: "execute_reply", content: []byte(`{"status":"ok"}`)},
				}
				for index, socket := range order {
					err := d.fromKernel(frames[socket])
					if index < 2 && err != nil || index == 2 && err != errDAPDone {
						t.Fatalf("after %s: %v, frames %s", frames[socket].Kind, err, out.String())
					}
				}
				wire := out.String()
				response := strings.Index(wire, `"request_seq":7`)
				exit := strings.Index(wire, `"event":"exited"`)
				terminated := strings.Index(wire, `"event":"terminated"`)
				if response < 0 || exit <= response || terminated <= exit || d.seq != 3 {
					t.Fatalf("expected response followed by exited and terminated, got %s", wire)
				}
			})
		}
	}
}

func TestDAPDrainPreservesScriptErrorOnLatePauseRefusal(t *testing.T) {
	var out bytes.Buffer
	d := debugger{control: new(envelope), out: &out, running: true, idle: true}
	for n, command := range []string{"continue", "pause"} {
		if err := d.request(dapMessage{"command": command, "seq": float64(n + 1)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.fromKernel(message{Kind: "execute_reply", content: []byte(`{"status":"error"}`)}); err != nil {
		t.Fatal(err)
	}
	for _, reply := range []string{
		`{"type":"response","command":"continue","request_seq":2,"success":true}`,
		`{"type":"response","command":"continue","request_seq":1,"success":true}`,
	} {
		if err := d.fromKernel(message{Kind: "debug_reply", content: []byte(reply)}); err != nil {
			t.Fatalf("stopped waiting for pause after %s: %v", reply, err)
		}
	}
	err := d.fromKernel(message{Kind: "debug_reply", content: []byte(`{"type":"response","command":"pause","request_seq":2,"success":false}`)})
	if err != errDAPDone || !strings.Contains(out.String(), `"exitCode":1`) {
		t.Fatalf("script error lost after pause refusal: %v, frames %s", err, out.String())
	}
}

func TestDAPDrainDoesNotWaitOnDisconnect(t *testing.T) {
	var out bytes.Buffer
	d := debugger{control: new(envelope), out: &out, running: true, idle: true}
	if err := d.request(dapMessage{"command": "continue", "seq": float64(3)}); err != nil {
		t.Fatal(err)
	}
	if err := d.fromKernel(message{Kind: "execute_reply", content: []byte(`{"status":"error"}`)}); err != nil || d.drain == nil {
		t.Fatalf("missing bounded wait for the last control reply: %v", err)
	}
	deadline := d.drain
	if err := d.fromKernel(message{Kind: "debug_reply", content: []byte(`{"type":"response","command":"continue","request_seq":2,"success":true}`)}); err != nil || d.drain != deadline {
		t.Fatalf("an unrelated reply ended or extended the wait: %v", err)
	}
	if err := d.request(dapMessage{"command": "disconnect", "seq": float64(4)}); err != errDAPDone {
		t.Fatalf("disconnect blocked on the unanswered continue: %v", err)
	}
}
