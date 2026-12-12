package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Lithe-IDEA/Lithe-core-rust/shared/plugins/sdk/go/lithe"
	acp "github.com/coder/acp-go-sdk"
)

// API-45 rejects the entire report for an overlong field. Never trim identifiers.
func validLabel(s string) bool {
	return len(s) > 0 && len(s) <= 1024
}

func bounded(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	for !utf8.RuneStart(s[limit]) {
		limit--
	}
	return s[:limit]
}

func (s *session) update(u acp.SessionUpdate) error {
	switch {
	case u.ConfigOptionUpdate != nil:
		return s.settings(u.ConfigOptionUpdate.ConfigOptions)
	case u.AvailableCommandsUpdate != nil && s.start.ComposerItems:
		items := []lithe.AgentComposerItem{}
		for _, command := range u.AvailableCommandsUpdate.AvailableCommands {
			name := strings.TrimPrefix(command.Name, "/")
			if name == "" || len(name) > 128 || strings.HasPrefix(name, "$") || strings.HasPrefix(name, "/") || strings.IndexFunc(name, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
				continue
			}
			item := lithe.AgentComposerItem{ID: name, Kind: "command", Name: name, Description: bounded(command.Description, 1024)}
			if command.Input != nil && command.Input.Unstructured != nil {
				item.ArgumentHint = bounded(command.Input.Unstructured.Hint, 256)
			}
			items = append(items, item)
			if len(items) == 512 {
				break
			}
		}
		return s.host.Report([]any{object{"kind": "composerItems", "items": items}})
	case s.turn == 0 || s.stopping:
		return nil
	case u.AgentMessageChunk != nil:
		chunk := u.AgentMessageChunk
		return s.chunk("assistant", chunk.MessageId, chunk.Content)
	case u.AgentThoughtChunk != nil:
		chunk := u.AgentThoughtChunk
		return s.chunk("thought", chunk.MessageId, chunk.Content)
	case u.ToolCall != nil:
		c := u.ToolCall
		return s.tool(c.ToolCallId, c.Title, c.Status, c.Kind, c.Content, c.Locations, c.RawInput)
	case u.ToolCallUpdate != nil:
		c := u.ToolCallUpdate
		title, _ := c.Title.Value()
		status, _ := c.Status.Value()
		kind, _ := c.Kind.Value()
		content, _ := c.Content.Value()
		locations, _ := c.Locations.Value()
		input, _ := c.RawInput.Value()
		return s.tool(c.ToolCallId, title, status, kind, content, locations, input)
	case u.Plan != nil:
		entries := []object{}
		for _, e := range u.Plan.Entries {
			status := map[acp.PlanEntryStatus]string{acp.PlanEntryStatusPending: "pending", acp.PlanEntryStatusInProgress: "inProgress", acp.PlanEntryStatusCompleted: "completed"}[e.Status]
			if status != "" {
				entries = append(entries, object{"content": bounded(e.Content, 4096), "status": status})
			}
			if len(entries) == 256 {
				break
			}
		}
		return s.host.Report([]any{object{"kind": "plan", "turn": s.turn, "entries": entries}})
	case u.UsageUpdate != nil && u.UsageUpdate.Used >= 0 && u.UsageUpdate.Size > 0:
		return s.host.Report([]any{object{"kind": "usage", "turn": s.turn, "contextUsed": u.UsageUpdate.Used, "contextWindow": u.UsageUpdate.Size}})
	}
	return nil
}

func (s *session) chunk(role string, id *acp.MessageId, content acp.ContentBlock) error {
	if content.Text == nil || content.Text.Text == "" {
		return nil
	}
	if s.lastRole != role {
		s.sequence++
		s.lastRole = role
	}
	messageID := fmt.Sprintf("%d-%s-%d", s.turn, role, s.sequence)
	if id != nil && len(*id) > 0 && len(*id) < 960 {
		messageID = fmt.Sprintf("%d-%s-id-%s", s.turn, role, *id)
	}
	for remaining := content.Text.Text; len(remaining) > 0; {
		text := bounded(remaining, 1<<20)
		if err := s.host.Report([]any{object{"kind": "message", "turn": s.turn, "role": role, "messageID": messageID, "text": text, "delta": true}}); err != nil {
			return err
		}
		remaining = remaining[len(text):]
	}
	return nil
}

func (s *session) tool(id acp.ToolCallId, title string, status acp.ToolCallStatus, kind acp.ToolKind, content []acp.ToolCallContent, locations []acp.ToolCallLocation, rawInput json.RawMessage) error {
	if !validLabel(string(id)) {
		return errors.New("acp.invalidToolCall")
	}
	s.lastRole = ""
	state := map[acp.ToolCallStatus]string{acp.ToolCallStatusPending: "pending", acp.ToolCallStatusCompleted: "completed", acp.ToolCallStatusFailed: "failed"}[status]
	if state == "" {
		state = "inProgress"
	}
	event := object{"kind": "toolCall", "turn": s.turn, "toolCallID": id, "status": state}
	if title != "" {
		event["title"] = bounded(title, 1024)
	}
	switch kind {
	case acp.ToolKindRead, acp.ToolKindEdit, acp.ToolKindDelete, acp.ToolKindMove, acp.ToolKindSearch, acp.ToolKindExecute, acp.ToolKindThink, acp.ToolKindFetch, acp.ToolKindOther:
		event["toolKind"] = kind
	case acp.ToolKindSwitchMode:
		event["toolKind"] = "other"
	}
	// A partial update can carry the command without repeating the tool kind.
	if (kind == acp.ToolKindExecute || kind == "") && s.start.ToolCommands {
		var input struct{ Command string }
		if json.Unmarshal(rawInput, &input) == nil && input.Command != "" && len(input.Command) <= 1<<20 {
			event["toolKind"] = acp.ToolKindExecute
			event["command"] = input.Command
		}
	}
	paths := []object{}
	for _, loc := range locations {
		if len(loc.Path) > 4096 {
			continue
		}
		path := object{"path": loc.Path}
		if loc.Line != nil && *loc.Line >= 0 {
			path["line"] = *loc.Line
		}
		paths = append(paths, path)
		if len(paths) == 64 {
			break
		}
	}
	if len(paths) > 0 {
		event["locations"] = paths
	}
	var output strings.Builder
	for _, part := range content {
		if diff := part.Diff; diff != nil && len(diff.Path) <= 4096 && len(diff.NewText) <= 1<<20 && (diff.OldText == nil || len(*diff.OldText) <= 1<<20) {
			event["diff"] = object{"path": diff.Path, "newText": diff.NewText, "oldText": diff.OldText}
		}
		if part.Content != nil && part.Content.Content.Text != nil {
			output.WriteString(bounded(part.Content.Content.Text.Text, (1<<20)-output.Len()))
		}
	}
	if output.Len() > 0 {
		event["output"] = output.String()
	}
	return s.host.Report([]any{event})
}

func (s *session) settings(options []acp.SessionConfigOption) error {
	// API-45 displays a flat menu. ACP permits grouped selections as well.
	config := []object{}
	used := map[acp.SessionConfigId]bool{}
	for _, option := range options {
		o := option.Select
		if o == nil || used[o.Id] || !validLabel(string(o.Id)) || !validLabel(o.Name) {
			continue
		}
		var values []acp.SessionConfigSelectOption
		if list := o.Options.Ungrouped; list != nil {
			values = *list
		}
		if groups := o.Options.Grouped; groups != nil {
			for _, g := range *groups {
				values = append(values, g.Options...)
			}
		}
		var choices []object
		seen := map[acp.SessionConfigValueId]bool{}
		for _, v := range values {
			if seen[v.Value] || !validLabel(string(v.Value)) || !validLabel(v.Name) {
				continue
			}
			seen[v.Value] = true
			choices = append(choices, object{"value": v.Value, "name": v.Name})
			if len(choices) == 128 {
				break
			}
		}
		if !seen[o.CurrentValue] {
			continue
		}
		entry := object{"id": o.Id, "name": o.Name, "currentValue": o.CurrentValue, "options": choices}
		if o.Category != nil {
			switch *o.Category {
			case acp.SessionConfigOptionCategoryModel, acp.SessionConfigOptionCategoryMode:
				entry["category"] = *o.Category
			case acp.SessionConfigOptionCategoryThoughtLevel:
				entry["category"] = "thoughtLevel"
			}
		}
		config = append(config, entry)
		used[o.Id] = true
		if len(config) == 16 {
			break
		}
	}
	s.config = config
	return s.host.Report([]any{object{"kind": "configOptions", "configOptions": config}})
}

func (s *session) SetConfigOption(option, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failed || s.sessionID == "" || len(s.requests) >= 16 {
		return errors.New("acp.sessionUnavailable")
	}
	return s.request(acp.AgentMethodSessionSetConfigOption, acp.SetSessionConfigOptionValueId{SessionId: s.sessionID, ConfigId: acp.SessionConfigId(option), Value: acp.SessionConfigValueId(value)})
}
