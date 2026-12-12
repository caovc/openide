package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Lithe-IDEA/Lithe-core-rust/shared/plugins/sdk/go/lithe"
	"github.com/caovc/openide/integrations/bridge"
)

// The command in ACP is os.Executable. Route the test binary through the
// production entry point in the real child, without invoking a compiler or CLI.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == mcpMode {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func serversFor(t *testing.T, root string, resume *string) []any {
	t.Helper()
	host := &hostRecorder{}
	s, err := startSession(lithe.AgentSessionStart{Cwd: root, Resume: resume}, host, false)
	check(t, err)
	defer s.Exited(nil)
	check(t, s.Output([]string{initialized}))
	method := "session/new"
	if resume != nil {
		method = "session/load"
	}
	if len(host.frames) != 2 || host.frames[1]["method"] != method {
		t.Fatalf("missing %s", method)
	}
	return host.frames[1]["params"].(object)["mcpServers"].([]any)
}

func TestACPToMCPChildAndDesktopBridge(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	root, cache := t.TempDir(), t.TempDir()
	switch runtime.GOOS {
	case "windows":
		t.Setenv("LocalAppData", cache)
	case "darwin":
		t.Setenv("HOME", cache)
	default:
		t.Setenv("XDG_CACHE_HOME", cache)
	}
	resume := "saved-chat"
	if len(serversFor(t, root, nil))+len(serversFor(t, root, &resume)) != 0 {
		t.Fatal("standalone ACP unexpectedly registered tools")
	}
	waiting, cancelled := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	handle := func(ctx context.Context, c bridge.Call) (any, error) {
		calls.Add(1)
		switch c.Name {
		case "r_execute":
			var args struct{ Code string }
			if json.Unmarshal(c.Arguments, &args) == nil && args.Code == "x <- '猫'\nprint(x)" {
				return object{"output": "猫"}, nil
			}
		case "sas_execute":
			return nil, bridge.ErrDenied
		case "session_status":
			return nil, errors.New("private runtime details")
		case "r_help":
			return object{"ok": false, "error": "topic missing"}, nil
		case "r_table", "sas_table":
			return c.Arguments, nil
		case "session_log":
			close(waiting)
			<-ctx.Done()
			close(cancelled)
			return nil, ctx.Err()
		}
		return nil, bridge.ErrInvalid
	}
	s, err := bridge.Listen(ctx, root, handle)
	check(t, err)
	defer s.Close()
	second, err := bridge.Listen(ctx, root, handle)
	check(t, err)
	defer second.Close()
	if len(serversFor(t, root, nil)) != 0 {
		t.Fatal("ambiguous project registered")
	}
	check(t, second.Close())
	target, err := bridge.Discover(ctx, root)
	check(t, err)
	executable, err := os.Executable()
	check(t, err)
	var command string
	var args []string
	for _, saved := range []*string{nil, &resume} {
		servers := serversFor(t, root, saved)
		if len(servers) != 1 {
			t.Fatal("missing embedded MCP server")
		}
		entry := servers[0].(object)
		raw := entry["args"].([]any)
		if len(entry) != 4 || entry["name"] != "openide" || entry["command"] != executable || len(entry["env"].([]any)) != 0 ||
			len(raw) != 2 || raw[0] != mcpMode || raw[1] != target {
			t.Fatal("ACP exposed unexpected command, arguments or environment")
		}
		command = entry["command"].(string)
		args = []string{raw[0].(string), raw[1].(string)}
	}

	cmd := exec.CommandContext(ctx, command, args...)
	cmd.Dir = root
	cmd.WaitDelay = time.Second
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	in, err := cmd.StdinPipe()
	check(t, err)
	out, err := cmd.StdoutPipe()
	check(t, err)
	check(t, cmd.Start())
	defer func() {
		cancel()
		if cmd.ProcessState == nil {
			_ = cmd.Wait()
		}
	}()
	write := json.NewEncoder(in)
	read := bufio.NewScanner(out)
	send := func(id, method string, params object) {
		t.Helper()
		msg := object{"jsonrpc": "2.0", "method": method, "params": params}
		if id != "" {
			msg["id"] = id
		}
		check(t, write.Encode(msg))
	}
	response := func(id string) object {
		t.Helper()
		for read.Scan() {
			var reply object
			check(t, json.Unmarshal(read.Bytes(), &reply))
			if reply["id"] == "cancel-me" && reply["result"] == nil {
				continue
			}
			if reply["jsonrpc"] != "2.0" || reply["id"] != id || reply["error"] != nil {
				t.Fatalf("unexpected response to %s", id)
			}
			return reply["result"].(object)
		}
		t.Fatalf("MCP stopped before response %s, %v %v", id, read.Err(), ctx.Err())
		return nil
	}
	send("init", "initialize", object{"protocolVersion": "2025-06-18", "clientInfo": object{"name": "test", "version": "1"}, "capabilities": object{}})
	if init := response("init"); init["protocolVersion"] != "2025-06-18" || init["capabilities"].(object)["tools"] == nil {
		t.Fatal("missing tool capability")
	}
	send("", "notifications/initialized", object{})
	send("list", "tools/list", object{})
	tools := response("list")["tools"].([]any)
	if len(tools) != len(bridge.Tools()) {
		t.Fatalf("missing tools, received %d", len(tools))
	}
	for _, item := range tools {
		if item.(object)["inputSchema"].(object)["additionalProperties"] != false {
			t.Fatal("open tool schema")
		}
	}
	call := func(name string, params object, want string, fails bool) {
		t.Helper()
		send(name, "tools/call", object{"name": name, "arguments": params})
		result := response(name)
		text := result["content"].([]any)[0].(object)["text"].(string)
		if (result["isError"] == true) != fails || !strings.Contains(text, want) {
			t.Fatalf("unexpected %s result", name)
		}
	}
	call("r_execute", object{"code": "x <- '猫'\nprint(x)"}, `"output":"猫"`, false)
	call("sas_execute", object{"code": "proc print; run;"}, bridge.ErrDenied.Error(), true)
	call("session_status", object{}, bridge.ErrFailed.Error(), true)
	call("r_help", object{"query": "unlisted"}, "topic missing", true)
	for _, name := range []string{"r_table", "sas_table"} {
		// Both tool projections must carry the complete nested payload over stdio.
		query := object{"name": "WORK.PETS", "query": "pet", "sortColumn": 3, "sortKeys": []object{{"column": 1, "descending": true}},
			"filters": []object{{"column": 2, "op": "in", "values": []string{"", "猫"}}, {"column": 3, "op": "between", "value": "2", "upper": "9"}}}
		encoded, err := json.Marshal(query)
		check(t, err)
		call(name, query, string(encoded), false)
		query["filters"] = []object{{"column": 1, "op": "present", "code": "hidden"}}
		call(name, query, bridge.ErrInvalid.Error(), true)
	}
	call("r_table", object{"name": "df", "show": "true"}, bridge.ErrInvalid.Error(), true)
	call("sas_table", object{"name": "WORK.PETS", "query": strings.Repeat("🐈", 256) + "x"}, bridge.ErrInvalid.Error(), true)
	send("cancel-me", "tools/call", object{"name": "session_log", "arguments": object{}})
	select {
	case <-waiting:
	case <-ctx.Done():
		t.Fatal("approval never appeared")
	}
	send("", "notifications/cancelled", object{"requestId": "cancel-me"})
	select {
	case <-cancelled:
	case <-ctx.Done():
		t.Fatal("MCP cancellation did not reach the IDE")
	}
	check(t, s.Close())
	call("r_objects", object{}, bridge.ErrUnavailable.Error(), true)
	if calls.Load() != 7 {
		t.Fatalf("unexpected desktop call count %d", calls.Load())
	}
	check(t, in.Close())
	check(t, cmd.Wait())
	if stderr.Len() != 0 {
		t.Fatal("MCP emitted diagnostics on stderr")
	}
}
