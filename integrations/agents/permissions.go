package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	acp "github.com/coder/acp-go-sdk"
)

// Keep the JSON-RPC ID separate from the host ID. Two different turns may use
// the same tool or RPC ID, and a late UI decision must never authorize the next.
type pendingPermission struct {
	id      json.RawMessage
	options map[string]acp.PermissionOptionId
}

// Compare decoded string IDs so an escaped spelling can't bypass cancellation.
// A numeric request ID must remain distinct from a string containing digits.
func permissionID(id json.RawMessage) any {
	if len(id) == 0 || len(id) > 1024 {
		return nil
	}
	if id[0] == '"' {
		var value string
		if json.Unmarshal(id, &value) == nil {
			return value
		}
	} else if id[0] != 'n' {
		var value int64
		if json.Unmarshal(id, &value) == nil {
			return value
		}
	}
	return nil
}

func (s *session) pending(id any) string {
	for key, request := range s.permissions {
		if permissionID(request.id) == id {
			return key
		}
	}
	return ""
}

func (s *session) cancelPermission(id json.RawMessage) error {
	if key := s.pending(permissionID(id)); key != "" {
		delete(s.permissions, key)
		return s.permissionResponse(id, "")
	}
	return nil
}

func (s *session) cancelPermissions() error {
	var err error
	for key, request := range s.permissions {
		err = errors.Join(err, s.permissionResponse(request.id, ""))
		delete(s.permissions, key)
	}
	return err
}

func (s *session) askPermission(f frame) error {
	id := permissionID(f.ID)
	if id == nil {
		return s.write(object{"id": nil, "error": object{"code": -32600, "message": "Invalid request"}})
	}
	if key := s.pending(id); key != "" {
		delete(s.permissions, key)
		return s.permissionResponse(f.ID, "")
	}
	var p acp.RequestPermissionRequest
	if s.stopping || s.turn == 0 || s.sessionID == "" || len(s.permissions) >= 16 ||
		json.Unmarshal(f.Params, &p) != nil || p.SessionId != s.sessionID || !validLabel(string(p.ToolCall.ToolCallId)) ||
		len(p.Options) == 0 || len(p.Options) > 8 {
		return s.permissionResponse(f.ID, "")
	}
	title, _ := p.ToolCall.Title.Value()
	if strings.TrimSpace(title) == "" {
		title = string(p.ToolCall.ToolCallId)
	}
	if len(title) > 1<<20 {
		return s.permissionResponse(f.ID, "")
	}
	var choices []object
	offered := make(map[string]acp.PermissionOptionId)
	hasReject := false
	for _, choice := range p.Options {
		kind := map[acp.PermissionOptionKind]string{
			acp.PermissionOptionKindAllowOnce: "allowOnce", acp.PermissionOptionKindAllowAlways: "allowAlways",
			acp.PermissionOptionKindRejectOnce: "rejectOnce", acp.PermissionOptionKindRejectAlways: "rejectAlways",
		}[choice.Kind]
		key := string(choice.OptionId)
		if kind == "" || !validLabel(key) || !validLabel(choice.Name) || offered[key] != "" {
			return s.permissionResponse(f.ID, "")
		}
		hasReject = hasReject || kind == "rejectOnce" || kind == "rejectAlways"
		offered[key] = choice.OptionId
		choices = append(choices, object{"id": key, "label": choice.Name, "optionKind": kind})
	}
	// A server offering only approvals cannot force an approval through the UI.
	if !hasReject {
		if len(choices) == 8 || offered["acp-cancel"] != "" {
			return s.permissionResponse(f.ID, "")
		}
		choices = append(choices, object{"id": "acp-cancel", "label": s.local("Cancel", "取消"), "optionKind": "rejectOnce"})
	}
	// The native card looks up the tool by turn and ID. Some agents provide
	// commands, locations or a diff only here. Core merges this patch with
	// any earlier tool_call before presenting the permission.
	if err := s.permissionTool(p.ToolCall); err != nil {
		return errors.Join(err, s.permissionResponse(f.ID, ""))
	}
	s.sequence++
	key := fmt.Sprintf("permission-%d", s.sequence)
	event := object{"kind": "permissionRequested", "turn": s.turn, "permission": key, "title": title, "toolCallID": p.ToolCall.ToolCallId, "options": choices}
	if err := s.host.Report([]any{event}); err != nil {
		return errors.Join(err, s.permissionResponse(f.ID, ""))
	}
	s.permissions[key] = pendingPermission{id: f.ID, options: offered}
	return nil
}

func (s *session) permissionTool(c acp.ToolCallUpdate) error {
	content, _ := c.Content.Value()
	locations, _ := c.Locations.Value()
	input, _ := c.RawInput.Value()
	if len(content) == 0 && len(locations) == 0 && len(input) == 0 {
		return nil
	}
	kind, _ := c.Kind.Value()
	status, ok := c.Status.Value()
	if !ok {
		status = acp.ToolCallStatusPending
	}
	// The title belongs on the card. Keep any earlier tool title intact.
	return s.tool(c.ToolCallId, "", status, kind, content, locations, input)
}

func (s *session) DecidePermission(turn uint64, permission, option string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.permissions[permission]
	if !ok || s.turn != turn || s.stopping || s.failed {
		return nil
	}
	delete(s.permissions, permission)
	return s.permissionResponse(p.id, p.options[option])
}

func (s *session) permissionResponse(id json.RawMessage, option acp.PermissionOptionId) error {
	var result acp.RequestPermissionResponse
	if option == "" {
		result.Outcome.Cancelled = &acp.RequestPermissionOutcomeCancelled{}
	} else {
		result.Outcome.Selected = &acp.RequestPermissionOutcomeSelected{OptionId: option}
	}
	return s.write(object{"id": id, "result": result})
}
