package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestConsoleInputBounds(t *testing.T) {
	var plain consolePrompt
	if _, ok := plain.value(nil); ok {
		t.Fatal("missing value accepted")
	}
	for _, text := range []string{"", strings.Repeat("a", 4094), "用户输入"} {
		if got, ok := plain.value(&text); !ok || got != text {
			t.Fatal("valid single line rejected")
		}
	}
	for _, text := range []string{strings.Repeat("a", 4095), strings.Repeat("中", 1365), "\xff", "\x00", "\r", "\n", "\u0085", "\u2028", "\u2029"} {
		if _, ok := plain.value(&text); ok {
			t.Fatal("invalid reply accepted")
		}
	}
}

func TestConsoleInputPasswordAndToken(t *testing.T) {
	var out bytes.Buffer
	c := console{out: &out, passwordPrefix: "[openide:password:" + rand.Text() + "]"}
	var previous string
	for _, native := range []bool{true, false} {
		out.Reset()
		prefix := ""
		if !native {
			prefix = c.passwordPrefix
		}
		content, _ := json.Marshal(map[string]any{"prompt": prefix + strings.Repeat("a", 4095) + "中", "password": native})
		prompt, err := c.ask(12, message{header: []byte("header"), content: content})
		var frame struct {
			ID           int
			InputRequest struct {
				Prompt, Token string
				Password      bool
			}
		}
		if err != nil || json.Unmarshal(out.Bytes(), &frame) != nil || frame.ID != 12 || !frame.InputRequest.Password || frame.InputRequest.Prompt != strings.Repeat("a", 4095) {
			t.Fatal("password prompt misclassified or damaged")
		}
		if prompt.token == "" || prompt.token == previous || frame.InputRequest.Token != prompt.token || string(prompt.header) != "header" {
			t.Fatal("incorrect input correlation")
		}
		previous = prompt.token
		for _, value := range []string{"", " \t~中~ ", strings.Repeat("x", 4092)} {
			want := value
			if !native {
				want = "~" + value + "~"
			}
			if got, ok := prompt.value(&value); !ok || got != want {
				t.Fatal("password wrapping changed whitespace")
			}
		}
		tooLong := strings.Repeat("x", 4093)
		if _, ok := prompt.value(&tooLong); ok {
			t.Fatal("oversize password accepted")
		}
	}
	if p, err := c.ask(13, message{content: []byte(`{"prompt":"[openide:password]not a password"}`)}); err != nil || p.password || p.wrapped {
		t.Fatal("ordinary readline misclassified as password")
	}
}

func TestConsoleInputRepliesStayOffDisk(t *testing.T) {
	c := console{requests: make(chan consoleRequest, 3), failures: make(chan error, 1)}
	c.readInput(t.Context(), strings.NewReader(`{"op":"arkInputReply","id":6,"token":"old","value":"unused"}
{"op":"arkInputReply","id":6,"token":"expired","value":"unused"}
{"op":"execute","id":7,"code":"1+1"}
`))
	if req := <-c.requests; req.Op != "arkInputReply" || req.data != nil {
		t.Fatal("reply became a dispatchable request")
	}
	if req, err := c.nextRequest(t.Context()); err != nil || req.ID != 7 || bytes.Contains(req.data, []byte("unused")) {
		t.Fatal("expired prompt crossed request boundary")
	}
}

// Called on a live kernel in TestConsoleArkReattachIntegration. Password
// answers are generated in memory and never included in failure diagnostics.
func checkConsoleInput(t *testing.T, send func(string), receive func(int, bool) map[string]any, pid any) {
	t.Helper()
	prompt := func(id int, label string, password bool) string {
		t.Helper()
		request, _ := receive(id, false)["inputRequest"].(map[string]any)
		token, _ := request["token"].(string)
		if token == "" || request["prompt"] != label || request["password"] != password {
			t.Fatalf("invalid prompt for request %d", id)
		}
		return token
	}
	reply := func(id int, token, value string) {
		t.Helper()
		data, err := json.Marshal(map[string]any{"op": "arkInputReply", "id": id, "token": token, "value": value})
		if err != nil {
			t.Fatal("encoding input reply")
		}
		send(string(data))
	}
	arm := func(id int, code string) {
		t.Helper()
		send(fmt.Sprintf(`{"id":%d,"op":"execute","interactiveInput":true,"interruptible":true,"code":%q}`, id, code))
		if receive(id, false)["executingPID"] == nil {
			t.Fatal("prompt arrived before the interrupt handshake")
		}
	}
	arm(5, `stopifnot(!nzchar(Sys.getenv('OPENIDE_ARK_PASSWORD_TOKEN')), readline('名称：') == '例子'); getOption('askpass')('密码：')`)
	first := prompt(5, "名称：", false)
	reply(4, first, "wrong request")
	reply(5, first, "例子")
	second := prompt(5, "密码：", true)
	if first == second {
		t.Fatal("two prompts shared a token")
	}
	reply(5, first, "stale")
	value := rand.Text()
	reply(5, second, value)
	response, _ := json.Marshal(receive(5, true))
	if bytes.Contains(response, []byte(value)) {
		t.Fatal("password exposed in session response")
	}

	arm(6, `should_not_exist <- readline('cancel')`)
	cancelled := prompt(6, "cancel", false)
	send(`{"id":6,"op":"arkInterrupt"}`)
	if receive(6, false)["interrupted"] != true {
		t.Fatal("readline not interrupted")
	}
	reply(6, cancelled, "late")
	send(`{"id":7,"op":"execute","interactiveInput":true,"code":"denied <- readline('background')"}`)
	if receive(7, false)["error"] == nil {
		t.Fatal("background operation requested stdin")
	}
	arm(8, `stopifnot(!exists('should_not_exist'), !exists('denied'), readline('empty') == ''); cat(Sys.getpid())`)
	reply(8, prompt(8, "empty", false), "")
	if receive(8, true)["output"] != pid {
		t.Fatal("kernel changed after cancelling stdin")
	}
	arm(9, `stopifnot(nchar(readline('bounded')) == 4094L, nchar(getOption('askpass')('spaces')) == 4092L)`)
	reply(9, prompt(9, "bounded", false), strings.Repeat("x", 4094))
	reply(9, prompt(9, "spaces", true), " "+strings.Repeat("x", 4090)+" ")
	receive(9, true)
}
