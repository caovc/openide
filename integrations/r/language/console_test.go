package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-zeromq/zmq4"
)

func TestConsolePrivateConnection(t *testing.T) {
	env := []string{"R_HOME=/local", "OPENIDE_ARK_ATTACH=old", "OPENIDE_ARK_SESSION_DIR=old", "Openide_Reply_Prefix=private", "OPENIDE_ARK_PASSWORD_TOKEN=old", "OpenIDE_Ark_Exception_Info=1"}
	want := []string{"R_HOME=/local", "OPENIDE_ARK_SESSION_DIR=/session", "RUST_LOG=error"}
	if got := kernelEnvironment(env, "/session", true); !slices.Equal(got, want) {
		t.Fatalf("unsafe kernel environment %v", got)
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if checkConsoleDirectory(dir) != nil || checkConsoleDirectory(".") == nil {
		t.Fatal("expected a private absolute directory")
	}
	s := session{rand.Text(), []byte(rand.Text())}
	p := ports{Shell: 12001, IOPub: 12002, Control: 12003}
	if err := s.publishConsole(dir, p); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, consoleConnection)
	data, err := readConsoleFile(path, 4096, true)
	var c consoleAccess
	if err != nil || json.Unmarshal(data, &c) != nil || c.ports != p || c.Key != string(s.key) {
		t.Fatalf("invalid private connection: %v", err)
	}
	if _, err := readConsoleFile(path, int64(len(data)-1), true); err == nil {
		t.Fatal("read beyond configured limit")
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(path, 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := readConsoleFile(path, 4096, true); err == nil {
			t.Fatal("accepted a public connection")
		}
		if err := os.Chmod(dir, 0755); err != nil || checkConsoleDirectory(dir) == nil {
			t.Fatal("accepted a public session directory")
		}
	}
	link := filepath.Join(dir, "response.json")
	if err := os.Symlink(path, link); err == nil {
		if _, err := readConsoleFile(link, 4096, false); err == nil {
			t.Fatal("followed symlink to secret")
		}
	}
}

// Deliver signed request envelopes to a deterministic in-process kernel.
type consoleTestSocket struct {
	zmq4.Socket
	session
	onSend func(message)
}

func (s consoleTestSocket) SendMulti(packet zmq4.Msg) error {
	m, err := s.receive(&envelope{packet: packet})
	if err == nil {
		s.onSend(m)
	}
	return err
}

type consoleTestOutput struct {
	bytes.Buffer
	requests chan consoleRequest
}

func (o *consoleTestOutput) Write(b []byte) (int, error) {
	if bytes.Contains(b, []byte("executingPID")) {
		for _, id := range []int{6, 7, 7} {
			o.requests <- consoleRequest{ID: id, Op: "arkInterrupt"}
		}
	}
	return o.Buffer.Write(b)
}

func TestConsoleInterruptCorrelation(t *testing.T) {
	for _, tc := range []struct {
		op    string
		early bool
	}{
		{"execute", true}, {"execute", false}, {"importPreview", true}, {"connectionPreview", true},
		{"loadAll", true}, {"loadAll", false}, {"table", true}, {"table", false},
		{"refreshTable", true}, {"refreshTable", false}, {"objectFind", true}, {"objectFind", false},
	} {
		early := tc.early
		confirmed := !early && (tc.op == "refreshTable" || tc.op == "objectFind")
		t.Run(fmt.Sprintf("%s/early=%v", tc.op, early), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			out := &consoleTestOutput{requests: make(chan consoleRequest, 3)}
			c := console{session: session{"client", []byte("key")}, dir: t.TempDir(), out: out, prefix: "tag:", requests: out.requests, incoming: make(chan message, 16)}
			req := consoleRequest{ID: 7, Op: tc.op, Interruptible: true, data: []byte(fmt.Sprintf(`{"id":7,"op":%q,"code":"secret()"}`, tc.op))}
			if tc.op == "loadAll" {
				req.Load = true
				req.data = []byte(`{"id":7,"op":"loadAll","load":true}`)
			}
			if tc.op == "objectFind" {
				req.data = []byte(`{"id":7,"op":"objectFind","name":"cache","query":"needle","interruptible":true}`)
			} else if tc.op == "table" || tc.op == "refreshTable" {
				req.data = []byte(fmt.Sprintf(`{"id":7,"op":%q,"name":"scores","stableOnly":true,"interruptible":true}`, tc.op))
			}
			request, response := filepath.Join(c.dir, "request.json"), filepath.Join(c.dir, "response.json")
			if err := os.WriteFile(response, []byte("stale"), 0600); err != nil {
				t.Fatal(err)
			}
			var parent []byte
			var codes []string
			interrupts := 0
			c.shell = consoleTestSocket{session: c.session, onSend: func(m message) {
				var call struct {
					Code   string
					Silent bool
					Store  bool `json:"store_history"`
					Stdin  bool `json:"allow_stdin"`
				}
				if json.Unmarshal(m.content, &call) != nil || m.Kind != "execute_request" || !call.Silent || call.Store || call.Stdin || bytes.Contains(m.content, []byte("secret")) {
					t.Fatalf("unsafe console call %s", m.content)
				}
				codes = append(codes, call.Code)
				switch call.Code {
				case consoleDispatch:
					if _, err := os.Stat(response); !os.IsNotExist(err) {
						t.Fatal("stale response survived")
					}
					if data, err := readConsoleFile(request, maxConsoleFrame, true); err != nil || !bytes.Equal(data, req.data) {
						t.Fatalf("request not private: %v", err)
					}
					if tc.op == "table" || tc.op == "refreshTable" || tc.op == "objectFind" {
						if err := os.WriteFile(filepath.Join(c.dir, "reading-7.ready"), nil, 0600); err != nil {
							t.Fatal(err)
						}
					}
					parent = m.header
					c.incoming <- message{Kind: "status", parent: []byte(`{"msg_id":"other"}`), content: []byte(`{"execution_state":"idle"}`)}
					c.incoming <- message{Kind: "status", parent: parent, content: []byte(`{"execution_state":"busy"}`)}
				case consoleDrain:
					c.incoming <- message{Kind: "status", parent: m.header, content: []byte(`{"execution_state":"idle"}`)}
					c.incoming <- message{Kind: "execute_reply", parent: m.header, content: []byte(`{"status":"ok"}`)}
				default:
					t.Fatalf("unexpected code %q", call.Code)
				}
			}}
			c.control = consoleTestSocket{session: c.session, onSend: func(m message) {
				interrupts++
				if m.Kind != "interrupt_request" || len(c.requests) != 1 {
					t.Fatal("armed stale or duplicate interrupt")
				}
				status := `{"status":"error"}`
				if !early {
					status = `{"status":"ok"}`
					reply := `{"id":7,"ok":true}`
					if confirmed {
						reply = `{"id":7,"ok":false,"interrupted":true}`
					}
					if err := os.WriteFile(response, []byte(reply), 0600); err != nil {
						t.Fatal(err)
					}
				}
				c.incoming <- message{Kind: "interrupt_reply", parent: []byte(`{"msg_id":"old"}`)}
				c.incoming <- message{Kind: "execute_reply", parent: parent, content: []byte(status)}
				c.incoming <- message{Kind: "status", parent: parent, content: []byte(`{"execution_state":"idle"}`)}
				c.incoming <- message{Kind: "interrupt_reply", parent: m.header, content: []byte(`{"status":"ok"}`)}
			}}
			if err := c.exchange(ctx, req); err != nil {
				t.Fatal(err)
			}
			reply := `{"id":7,"ok":true}`
			if early || confirmed {
				reply = `{"id":7,"ok":false,"interrupted":true}`
			}
			want := fmt.Sprintf("\ntag:{\"id\":7,\"executingPID\":%d}\n\ntag:%s\n", os.Getpid(), reply)
			wantCodes := []string{consoleDispatch, consoleDrain}
			if confirmed {
				wantCodes = wantCodes[:1]
			}
			if out.String() != want || interrupts != 1 || !slices.Equal(codes, wantCodes) || len(c.incoming) != 0 {
				t.Fatalf("out=%q interrupts=%d calls=%v", out.String(), interrupts, codes)
			}
			for _, path := range []string{request, response} {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatalf("left %s", path)
				}
			}
			c.requests <- consoleRequest{ID: 8, Op: "objects"}
			if next, err := c.nextRequest(ctx); err != nil || next.ID != 8 {
				t.Fatalf("late interrupt reached next request: %v %v", next, err)
			}
		})
	}
}

func TestConsoleBootstrapError(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	c := console{session: session{"client", []byte("key")}, incoming: make(chan message, 2)}
	for _, reason := range []string{"secret project error", errConsoleJSONLite.Error()} {
		c.shell = consoleTestSocket{session: c.session, onSend: func(m message) {
			content, _ := json.Marshal(map[string]string{"status": "error", "evalue": "Error:\n! " + reason + " private-path"})
			c.incoming <- message{Kind: "execute_reply", parent: m.header, content: content}
			c.incoming <- message{Kind: "status", parent: m.header, content: []byte(`{"execution_state":"idle"}`)}
		}}
		err := c.execute(ctx, consoleRequest{}, consoleBootstrap)
		if err == nil || strings.Contains(err.Error(), "private-path") || errors.Is(err, errConsoleJSONLite) != (reason == errConsoleJSONLite.Error()) {
			t.Fatalf("unusable or unsafe bootstrap failure %v", err)
		}
	}
}

func TestConsoleTableInterruptRequiresCurrentMarker(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	var out bytes.Buffer
	c := console{session: session{"client", []byte("key")}, dir: t.TempDir(), out: &out, incoming: make(chan message, 4)}
	for file, contents := range map[string]string{"reading-6.ready": "", "reading-7.ready": "other"} {
		if err := os.WriteFile(filepath.Join(c.dir, file), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	c.shell = consoleTestSocket{session: c.session, onSend: func(m message) {
		c.incoming <- message{Kind: "status", parent: m.header, content: []byte(`{"execution_state":"busy"}`)}
		c.incoming <- message{Kind: "execute_reply", parent: m.header, content: []byte(`{"status":"ok"}`)}
		c.incoming <- message{Kind: "status", parent: m.header, content: []byte(`{"execution_state":"idle"}`)}
	}}
	for _, req := range []consoleRequest{
		{ID: 6, Op: "objectFind", Interruptible: true},
		{ID: 7, Op: "refreshTable", Interruptible: true},
		{ID: 8, Op: "table", Interruptible: true},
	} {
		if err := c.execute(ctx, req, consoleDispatch); err != nil || out.Len() != 0 {
			t.Fatalf("old or occupied marker armed %s: %q %v", req.Op, out.String(), err)
		}
	}
	for name, want := range map[string]string{"reading-6.ready": "", "reading-7.ready": "other"} {
		if got, err := os.ReadFile(filepath.Join(c.dir, name)); err != nil || string(got) != want {
			t.Fatalf("read changed %s: %q %v", name, got, err)
		}
	}
}

func TestConsoleTableInterruptConfirmation(t *testing.T) {
	c := console{dir: t.TempDir()}
	for _, tc := range []struct {
		op, data string
		want     bool
	}{
		{"table", `{"id":7,"ok":false,"interrupted":true}`, true},
		{"refreshTable", `{"id":7,"ok":false,"interrupted":true}`, true},
		{"objectFind", `{"id":7,"ok":false,"interrupted":true}`, true},
		{"objectFind", `{"id":8,"ok":false,"interrupted":true}`, false},
		{"execute", `{"id":7,"ok":false,"interrupted":true}`, false},
		{"table", `{"id":8,"ok":false,"interrupted":true}`, false},
		{"table", `{"id":7,"interrupted":true}`, false},
		{"table", `{"id":7,"ok":true,"interrupted":true}`, false},
		{"table", `{"id":7,"ok":false}`, false},
		{"table", `{"id":7,"ok":false,"interrupted":true`, false},
	} {
		if err := os.WriteFile(filepath.Join(c.dir, "response.json"), []byte(tc.data), 0600); err != nil {
			t.Fatal(err)
		}
		if got := c.consumedReadInterrupt(consoleRequest{ID: 7, Op: tc.op}); got != tc.want {
			t.Errorf("%s %s confirmation = %t", tc.op, tc.data, got)
		}
	}
}
