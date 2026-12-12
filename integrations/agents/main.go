// The desktop owns the trusted workspace, tool discovery, subprocess, credentials
// and native chat. This backend translates each session's ordered lines to ACP v1.
package main

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/Lithe-IDEA/Lithe-core-rust/shared/plugins/sdk/go/lithe"
	acp "github.com/coder/acp-go-sdk"
)

const pluginID = "io.github.caovc.openide-acp"

func main() {
	if len(os.Args) > 1 && os.Args[1] == mcpMode {
		if len(os.Args) != 3 || runMCP(os.Args[2]) != nil {
			os.Exit(1)
		}
		return
	}
	backend := lithe.NewBackend("openide-acp").Version("0.1.0")
	if err := backend.Function("acp.launch", launch); err != nil {
		os.Exit(1)
	}
	backend.OnAgentSessions(func(start lithe.AgentSessionStart, host *lithe.AgentSessionHandle) (lithe.AgentSession, error) {
		locale, _ := backend.Handle().Locale()
		return startSession(start, host, strings.HasPrefix(locale, "zh"))
	})
	os.Exit(backend.Listen())
}

func launch(params json.RawMessage, _ *lithe.Context) (any, error) {
	var request struct{ AgentID string }
	if json.Unmarshal(params, &request) != nil || (request.AgentID != "codex-acp" && request.AgentID != "claude-agent-acp") {
		return nil, errors.New("acp.invalidAgent")
	}
	return object{
		"executable": object{"kind": "tool", "tool": pluginID + ":" + request.AgentID},
		"arguments":  []string{},
	}, nil
}

type object = map[string]any

type hostSession interface {
	Write([]string) error
	Report([]any) error
}

type session struct {
	// Lithe serializes all callbacks except the connection and cancellation deadlines.
	mu          sync.Mutex
	host        hostSession
	start       lithe.AgentSessionStart
	chinese     bool
	deadline    *time.Timer
	nextID      int
	requests    map[int]string
	sessionID   acp.SessionId
	failed      bool
	stopping    bool
	turn        uint64
	queued      []acp.ContentBlock
	permissions map[string]pendingPermission
	sequence    int
	lastRole    string
	config      []object
}

func startSession(start lithe.AgentSessionStart, host hostSession, chinese bool) (*session, error) {
	s := &session{
		start: start, host: host, chinese: chinese,
		requests: make(map[int]string), permissions: make(map[string]pendingPermission),
	}
	// Do not advertise terminal or filesystem operations. Running code and
	// accessing files stays under the selected agent's own permissions.
	if err := s.request(acp.AgentMethodInitialize, acp.InitializeRequest{
		ProtocolVersion: acp.ProtocolVersionNumber,
		ClientInfo:      &acp.Implementation{Name: "openide", Version: "0.1.0"},
	}); err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.setDeadline(60 * time.Second)
	s.mu.Unlock()
	return s, nil
}

func (s *session) local(en, zh string) string {
	if s.chinese {
		return zh
	}
	return en
}

// Hold mu while installing a new timer. A callback already waiting on mu
// when Stop runs must not expire a later request.
func (s *session) setDeadline(duration time.Duration) {
	s.clearDeadline()
	var timer *time.Timer
	timer = time.AfterFunc(duration, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.deadline == timer {
			_ = s.fail(s.local("ACP timed out. Close this chat and start a new session.", "ACP 响应超时。请关闭当前对话并开启新会话。"))
		}
	})
	s.deadline = timer
}

func (s *session) clearDeadline() {
	if s.deadline != nil {
		s.deadline.Stop()
		s.deadline = nil
	}
}

func (s *session) Exited(_ *int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clearDeadline()
	s.failed = true
}

func (s *session) write(frame object) error {
	frame["jsonrpc"] = "2.0"
	line, err := json.Marshal(frame)
	if err != nil {
		return err
	}
	return s.host.Write([]string{string(line)})
}

func (s *session) request(method string, params any) error {
	s.nextID++
	if err := s.write(object{"id": s.nextID, "method": method, "params": params}); err != nil {
		return err
	}
	s.requests[s.nextID] = method
	return nil
}

func (s *session) Prompt(turn uint64, text string) error {
	return s.PromptAttachments(turn, text, nil)
}

func (s *session) PromptAttachments(turn uint64, text string, attachments []lithe.AgentAttachment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failed || s.turn != 0 {
		return errors.New("acp.sessionUnavailable")
	}
	s.turn = turn
	if text != "" {
		s.queued = append(s.queued, acp.TextBlock(text))
	}
	for _, a := range attachments {
		s.queued = append(s.queued, acp.ResourceLinkBlock(a.Name, a.URI))
	}
	if s.sessionID == "" {
		return nil // A user may submit the first prompt during negotiation.
	}
	if err := s.dispatch(); err != nil {
		s.turn = 0 // The SDK ends a rejected prompt itself.
		return err
	}
	return nil
}

func (s *session) dispatch() error {
	content := s.queued
	s.queued = nil
	return s.request(acp.AgentMethodSessionPrompt, acp.PromptRequest{SessionId: s.sessionID, Prompt: content})
}

func (s *session) Cancel(turn uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if turn == 0 || s.turn != turn || s.stopping || s.failed {
		return nil
	}
	if s.sessionID == "" {
		return s.end("cancelled", "")
	}
	s.stopping = true
	s.setDeadline(10 * time.Second)
	cancel := s.write(object{"method": acp.AgentMethodSessionCancel, "params": acp.CancelNotification{SessionId: s.sessionID}})
	return errors.Join(cancel, s.cancelPermissions())
}

func (s *session) end(reason, message string) error {
	if s.stopping {
		s.clearDeadline()
	}
	event := object{"kind": "turnEnded", "turn": s.turn, "reason": reason}
	if message != "" {
		event["message"] = message
	}
	cancel := s.cancelPermissions()
	s.turn, s.stopping, s.lastRole, s.queued = 0, false, "", nil
	return errors.Join(cancel, s.host.Report([]any{event}))
}

func (s *session) fail(message string) error {
	s.clearDeadline()
	s.failed = true
	if s.turn != 0 {
		return s.end("failed", message)
	}
	return s.host.Report([]any{object{"kind": "notice", "level": "error", "text": message}})
}

// Lithe owns both stdio streams. The response to a request arrives in a later
// Output callback, so waiting for it inside Prompt would deadlock the session.
type frame struct {
	JSONRPC string
	ID      json.RawMessage
	Method  string
	Params  json.RawMessage
	Result  json.RawMessage
	Error   *struct{ Code int }
}

func (s *session) Output(lines []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var result error
	for _, line := range lines {
		if s.failed {
			break
		}
		var f frame
		if json.Unmarshal([]byte(line), &f) != nil || f.JSONRPC != "2.0" {
			return s.fail(s.local("The selected command did not speak ACP.", "所选程序未返回有效的 ACP 消息。"))
		}
		switch {
		case f.Method == "":
			result = errors.Join(result, s.response(f))
		case len(f.ID) > 0:
			if f.Method == acp.ClientMethodSessionRequestPermission {
				result = errors.Join(result, s.askPermission(f))
			} else {
				result = errors.Join(result, s.write(object{"id": f.ID, "error": object{"code": -32601, "message": "Method not found"}}))
			}
		case f.Method == acp.ProtocolMethodCancelRequest:
			var cancellation struct{ RequestID json.RawMessage }
			if json.Unmarshal(f.Params, &cancellation) == nil {
				result = errors.Join(result, s.cancelPermission(cancellation.RequestID))
			}
		case f.Method == acp.ClientMethodSessionUpdate && s.sessionID != "":
			var n acp.SessionNotification
			if json.Unmarshal(f.Params, &n) == nil && n.SessionId == s.sessionID {
				result = errors.Join(result, s.update(n.Update))
			}
		}
	}
	return result
}

func (s *session) response(f frame) error {
	var id int
	if json.Unmarshal(f.ID, &id) != nil {
		return nil
	}
	method := s.requests[id]
	delete(s.requests, id)
	if method == "" {
		return nil
	}
	failure := s.local("ACP request failed. Check the agent CLI and its sign-in.", "ACP 请求失败，请检查 Agent 命令和登录状态。")
	if f.Error != nil {
		if f.Error.Code == -32000 {
			failure = s.local("Sign in through the agent CLI and start a new session.", "请先在 Agent 命令行中登录，再开启新会话。")
		}
		if method == acp.AgentMethodSessionSetConfigOption {
			return s.host.Report([]any{object{"kind": "configOptions", "configOptions": s.config}, object{"kind": "notice", "level": "error", "text": failure}})
		}
		if method == acp.AgentMethodSessionPrompt {
			if s.stopping {
				return s.end("cancelled", "")
			}
			return s.end("failed", failure)
		}
		return s.fail(failure)
	}

	switch method {
	case acp.AgentMethodInitialize:
		var response acp.InitializeResponse
		if json.Unmarshal(f.Result, &response) != nil || response.ProtocolVersion != acp.ProtocolVersionNumber {
			return s.fail(s.local("ACP version 1 is required.", "需要支持 ACP 版本 1 的 Agent。"))
		}
		if s.start.Resume != nil {
			if !response.AgentCapabilities.LoadSession {
				return s.fail(s.local("This agent cannot resume the conversation.", "此 Agent 不支持继续会话。"))
			}
			return s.open(acp.AgentMethodSessionLoad, acp.LoadSessionRequest{
				SessionId: acp.SessionId(*s.start.Resume), Cwd: s.start.Cwd, McpServers: mcpServers(s.start.Cwd),
			})
		}
		return s.open(acp.AgentMethodSessionNew, acp.NewSessionRequest{Cwd: s.start.Cwd, McpServers: mcpServers(s.start.Cwd)})

	case acp.AgentMethodSessionNew, acp.AgentMethodSessionLoad:
		var response acp.NewSessionResponse
		if json.Unmarshal(f.Result, &response) != nil {
			return s.fail(failure)
		}
		if s.start.Resume != nil {
			response.SessionId = acp.SessionId(*s.start.Resume)
		}
		if !validLabel(string(response.SessionId)) {
			return s.fail(failure)
		}
		s.clearDeadline()
		s.sessionID = response.SessionId
		if err := s.host.Report([]any{object{"kind": "session", "agentSessionID": s.sessionID}}); err != nil {
			return errors.Join(err, s.fail(failure))
		}
		err := s.settings(response.ConfigOptions)
		if s.turn != 0 {
			if sendErr := s.dispatch(); sendErr != nil {
				return errors.Join(err, sendErr, s.end("failed", failure))
			}
		}
		return err

	case acp.AgentMethodSessionSetConfigOption:
		var response acp.SetSessionConfigOptionResponse
		if json.Unmarshal(f.Result, &response) != nil {
			return errors.New("acp.invalidConfig")
		}
		return s.settings(response.ConfigOptions)

	case acp.AgentMethodSessionPrompt:
		var response acp.PromptResponse
		if s.stopping {
			return s.end("cancelled", "")
		}
		if json.Unmarshal(f.Result, &response) != nil {
			return s.end("failed", failure)
		}
		switch response.StopReason {
		case acp.StopReasonEndTurn:
			return s.end("completed", "")
		case acp.StopReasonCancelled:
			return s.end("cancelled", "")
		case acp.StopReasonMaxTokens:
			return s.end("maxTokens", "")
		case acp.StopReasonMaxTurnRequests:
			return s.end("maxTurns", "")
		case acp.StopReasonRefusal:
			return s.end("refused", "")
		default:
			return s.end("failed", failure)
		}
	}
	return nil
}

func (s *session) open(method string, request any) error {
	if err := s.request(method, request); err != nil {
		return errors.Join(err, s.fail(s.local("Could not open the ACP session.", "无法开启 ACP 会话。")))
	}
	return nil
}
