package main

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Lithe-IDEA/Lithe-core-rust/shared/plugins/sdk/go/lithe"
)

// Exercise the actual JSON on either side of the SDK callback boundary.
// Core delivers one or several complete ACP lines per callback.
type hostRecorder struct {
	frames        []object
	events        []object
	rejectReports bool
}

func (r *hostRecorder) Write(lines []string) error {
	for _, line := range lines {
		var frame object
		if err := json.Unmarshal([]byte(line), &frame); err != nil {
			return err
		}
		if frame["jsonrpc"] != "2.0" {
			return errors.New("missing protocol version")
		}
		r.frames = append(r.frames, frame)
	}
	return nil
}

func (r *hostRecorder) Report(events []any) error {
	if r.rejectReports {
		return errors.New("host rejected report")
	}
	data, err := json.Marshal(events)
	if err != nil {
		return err
	}
	var batch []object
	if err = json.Unmarshal(data, &batch); err != nil {
		return err
	}
	r.events = append(r.events, batch...)
	return nil
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func startTest(t *testing.T) (*session, *hostRecorder) {
	t.Helper()
	host := &hostRecorder{}
	s, err := startSession(lithe.AgentSessionStart{Cwd: "/data", ComposerItems: true, ToolCommands: true}, host, true)
	check(t, err)
	t.Cleanup(func() { s.Exited(nil) })
	return s, host
}

const initialized = `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{"loadSession":true},"authMethods":[]}}`
const opened = `{"jsonrpc":"2.0","id":2,"result":{"sessionId":"a"}}`
const permission = `{"jsonrpc":"2.0","id":"p","method":"session/request_permission","params":{"sessionId":"a","toolCall":{"toolCallId":"t","title":"Read file"},"options":[{"optionId":"allow","name":"Yes","kind":"allow_once"}]}}`
const completed = `{"jsonrpc":"2.0","id":3,"result":{"stopReason":"end_turn"}}`

func updateFrame(update string) string {
	return `{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"a","update":` + update + `}}`
}

func TestLaunchOnlyRegisteredTools(t *testing.T) {
	for _, agent := range []string{"codex-acp", "claude-agent-acp"} {
		plan, err := launch(json.RawMessage(`{"agentID":"`+agent+`"}`), nil)
		check(t, err)
		executable := plan.(object)["executable"].(object)
		if executable["kind"] != "tool" || executable["tool"] != pluginID+":"+agent {
			t.Fatalf("launch plan %v", plan)
		}
	}
	if _, err := launch(json.RawMessage(`{"agentID":"unknown"}`), nil); err == nil {
		t.Fatal("launched unregistered tool")
	}
}

func TestFirstPromptBeforeHandshakeStreamsInOrder(t *testing.T) {
	s, h := startTest(t)
	check(t, s.PromptAttachments(7, "Analyze", []lithe.AgentAttachment{{Name: "data.r", URI: "file:///data/data.r"}}))
	if len(h.frames) != 1 || h.frames[0]["method"] != "initialize" {
		t.Fatalf("premature prompt %v", h.frames)
	}
	check(t, s.Output([]string{initialized, opened}))
	params := h.frames[1]["params"].(object)
	if h.frames[1]["method"] != "session/new" || params["cwd"] != "/data" || len(params["mcpServers"].([]any)) != 0 {
		t.Fatalf("bad session %v", params)
	}
	prompt := h.frames[2]["params"].(object)["prompt"].([]any)
	if h.frames[2]["method"] != "session/prompt" || prompt[0].(object)["text"] != "Analyze" || prompt[1].(object)["type"] != "resource_link" || prompt[1].(object)["uri"] != "file:///data/data.r" {
		t.Fatalf("bad prompt %v", prompt)
	}
	h.events = nil
	check(t, s.Output([]string{
		updateFrame(`{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"表"}}`),
		updateFrame(`{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"格"}}`),
		updateFrame(`{"sessionUpdate":"tool_call","toolCallId":"t","title":"Summary","kind":"execute","status":"in_progress","rawInput":{"command":"Rscript data.r"}}`),
		updateFrame(`{"sessionUpdate":"tool_call_update","toolCallId":"t","status":"completed","content":[{"type":"content","content":{"type":"text","text":"ok"}}]}`),
		updateFrame(`{"sessionUpdate":"plan","entries":[{"priority":"medium","content":"Analyze","status":"completed"}]}`),
		updateFrame(`{"sessionUpdate":"usage_update","used":5,"size":256}`),
		completed, completed,
	}))
	if len(h.events) != 7 || h.events[0]["messageID"] != h.events[1]["messageID"] || h.events[1]["delta"] != true ||
		h.events[2]["command"] != "Rscript data.r" || h.events[3]["output"] != "ok" || h.events[4]["kind"] != "plan" ||
		h.events[5]["contextUsed"] != float64(5) || h.events[6]["reason"] != "completed" {
		t.Fatalf("unexpected stream %v", h.events)
	}
}

func TestPermissionOnlyToolDetailsReachCardBeforeDecision(t *testing.T) {
	s, h := startTest(t)
	check(t, s.Output([]string{initialized, opened}))
	check(t, s.Prompt(1, "data"))
	h.events = nil
	const details = `"title":"Run script","kind":"execute","rawInput":{"command":"Rscript data.r"},"locations":[{"path":"/data/data.r","line":2}],"content":[{"type":"diff","path":"/data/out.csv","oldText":"1","newText":"2"}]`
	request := strings.Replace(permission, `"title":"Read file"`, details, 1)
	check(t, s.Output([]string{request}))
	if len(h.frames) != 3 || len(h.events) != 2 {
		t.Fatalf("unexpected responses or events: %v %v", h.frames, h.events)
	}
	tool, card := h.events[0], h.events[1]
	if tool["kind"] != "toolCall" || tool["status"] != "pending" || tool["command"] != "Rscript data.r" ||
		tool["locations"].([]any)[0].(object)["path"] != "/data/data.r" || tool["diff"].(object)["newText"] != "2" ||
		card["kind"] != "permissionRequested" || card["toolCallID"] != tool["toolCallID"] || card["turn"] != tool["turn"] {
		t.Fatalf("incomplete permission card: %v", h.events)
	}
}

func TestPermissionPatchesExistingToolByID(t *testing.T) {
	s, h := startTest(t)
	check(t, s.Output([]string{initialized, opened}))
	check(t, s.Prompt(1, "data"))
	h.events = nil
	start := updateFrame(`{"sessionUpdate":"tool_call","toolCallId":"t","title":"Analyze data","kind":"execute","locations":[{"path":"/data/data.r"}]}`)
	request := strings.Replace(permission, `"title":"Read file"`, `"title":"Confirm","rawInput":{"command":"Rscript data.r"}`, 1)
	check(t, s.Output([]string{start, request}))
	if len(h.events) != 3 {
		t.Fatalf("unexpected event count: %v", h.events)
	}
	first, patch := h.events[0], h.events[1]
	if patch["toolCallID"] != first["toolCallID"] || patch["turn"] != first["turn"] || patch["command"] != "Rscript data.r" ||
		patch["title"] != nil || patch["locations"] != nil || h.events[2]["kind"] != "permissionRequested" {
		t.Fatalf("patch must preserve earlier tool fields: %v", h.events)
	}
}

func TestPermissionRequiresCurrentExplicitDecision(t *testing.T) {
	s, h := startTest(t)
	check(t, s.Output([]string{initialized, opened}))
	check(t, s.Prompt(1, "data"))
	check(t, s.Output([]string{permission}))
	p := h.events[len(h.events)-1]
	key := p["permission"].(string)
	check(t, s.DecidePermission(2, key, "allow"))
	if len(h.frames) != 3 || p["options"].([]any)[1].(object)["optionKind"] != "rejectOnce" {
		t.Fatalf("unsafe prompt %v %v", p, h.frames)
	}
	check(t, s.DecidePermission(1, key, "allow"))
	check(t, s.DecidePermission(1, key, "allow"))
	if len(h.frames) != 4 || h.frames[3]["id"] != "p" || outcome(h.frames[3])["optionId"] != "allow" {
		t.Fatalf("incorrect decision %v", h.frames)
	}
	check(t, s.Output([]string{completed}))
	check(t, s.Prompt(2, "more"))
	check(t, s.Output([]string{permission}))
	check(t, s.DecidePermission(2, key, "allow"))
	if len(h.frames) != 5 {
		t.Fatal("stale decision applied to a new turn")
	}
	check(t, s.Cancel(2))
	if h.frames[5]["method"] != "session/cancel" || h.frames[5]["id"] != nil || outcome(h.frames[6])["outcome"] != "cancelled" {
		t.Fatalf("cancel %v", h.frames)
	}
	check(t, s.Output([]string{`{"jsonrpc":"2.0","id":4,"result":{"stopReason":"cancelled"}}`}))
	if h.events[len(h.events)-1]["reason"] != "cancelled" {
		t.Fatalf("turn left busy %v", h.events)
	}
}

func outcome(frame object) object {
	return frame["result"].(object)["outcome"].(object)
}

func TestPermissionFailureClosesRequest(t *testing.T) {
	for _, test := range []string{"duplicate", "withdrawn", "invalidChoice", "rejectedReport", "foreign", "end"} {
		t.Run(test, func(t *testing.T) {
			s, h := startTest(t)
			check(t, s.Output([]string{initialized, opened}))
			check(t, s.Prompt(1, "data"))
			h.events = nil
			switch test {
			case "foreign":
				check(t, s.Output([]string{strings.Replace(permission, `"sessionId":"a"`, `"sessionId":"b"`, 1)}))
			case "rejectedReport":
				h.rejectReports = true
				if s.Output([]string{permission}) == nil {
					t.Fatal("missing host failure")
				}
			default:
				check(t, s.Output([]string{permission}))
				key := h.events[0]["permission"].(string)
				switch test {
				case "duplicate":
					check(t, s.Output([]string{permission}))
				case "withdrawn":
					check(t, s.Output([]string{`{"jsonrpc":"2.0","method":"$/cancel_request","params":{"requestId":"\u0070"}}`}))
				case "invalidChoice":
					check(t, s.DecidePermission(1, key, "unlisted"))
				case "end":
					check(t, s.Output([]string{completed}))
				}
				check(t, s.DecidePermission(1, key, "allow"))
			}
			if len(h.frames) != 4 || outcome(h.frames[3])["outcome"] != "cancelled" {
				t.Fatalf("permission not cancelled %v", h.frames)
			}
		})
	}
}

func TestConfigurationAndUnsupportedMethods(t *testing.T) {
	s, h := startTest(t)
	const choice = `{"id":"model","name":"Model","category":"model","type":"select","currentValue":"m1","options":[{"value":"m1","name":"Small"},{"value":"m2","name":"Large"}]}`
	check(t, s.Output([]string{initialized, `{"jsonrpc":"2.0","id":2,"result":{"sessionId":"a","configOptions":[` + choice + `]}}`}))
	check(t, s.SetConfigOption("model", "m2"))
	if h.frames[2]["method"] != "session/set_config_option" || h.frames[2]["params"].(object)["value"] != "m2" {
		t.Fatalf("setting %v", h.frames)
	}
	check(t, s.Output([]string{
		`{"jsonrpc":"2.0","id":3,"error":{"code":-32602,"message":"private server detail"}}`,
		`{"jsonrpc":"2.0","id":42,"method":"fs/read_text_file","params":{"path":"secret"}}`,
	}))
	if h.events[2]["configOptions"].([]any)[0].(object)["currentValue"] != "m1" || h.events[3]["kind"] != "notice" ||
		strings.Contains(h.events[3]["text"].(string), "private") || h.frames[3]["error"].(object)["code"] != float64(-32601) {
		t.Fatalf("events %v, frames %v", h.events, h.frames)
	}
}

func TestHandshakeFailureAndEarlyCancellation(t *testing.T) {
	s, h := startTest(t)
	check(t, s.Prompt(1, "never sent"))
	check(t, s.Cancel(1))
	check(t, s.Output([]string{initialized, opened}))
	if len(h.frames) != 2 || h.events[0]["reason"] != "cancelled" {
		t.Fatalf("late prompt %v", h.frames)
	}
	s, h = startTest(t)
	check(t, s.Prompt(1, "never sent"))
	check(t, s.Output([]string{initialized, `{"jsonrpc":"2.0","id":2,"error":{"code":-32000,"message":"private detail"}}`}))
	if len(h.frames) != 2 || h.events[0]["reason"] != "failed" || !strings.Contains(h.events[0]["message"].(string), "登录") || s.Prompt(2, "retry") == nil {
		t.Fatalf("auth failure %v", h.events)
	}
}

func TestDeadlines(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, h := startTest(t)
		check(t, s.Prompt(1, "data"))
		time.Sleep(time.Minute)
		synctest.Wait()
		if !s.failed || len(h.events) != 1 || h.events[0]["reason"] != "failed" {
			t.Fatalf("initialization timeout %v", h.events)
		}

		s, h = startTest(t)
		check(t, s.Output([]string{initialized, opened}))
		check(t, s.Prompt(1, "data"))
		time.Sleep(2 * time.Minute)
		synctest.Wait()
		if s.failed {
			t.Fatal("cancelled handshake timer closed a running turn")
		}
		check(t, s.Cancel(1))
		time.Sleep(10 * time.Second)
		synctest.Wait()
		if !s.failed || h.events[len(h.events)-1]["reason"] != "failed" {
			t.Fatalf("ignored cancellation timeout %v", h.events)
		}
	})
}
