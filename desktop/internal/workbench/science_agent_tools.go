package workbench

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/caovc/openide/integrations/bridge"
)

type scienceAgentTool struct {
	tool         string
	provider     *integrations.Provider
	request      datasession.Request
	details      string
	index, lines int
	plot         string // Selected from the current viewer. Never exposed to the agent.
}

// Validate against the same closed schema advertised to MCP. Only session
// identifiers and documented table rules are accepted, never file paths.
func parseScienceAgentTool(call bridge.Call) (scienceAgentTool, error) {
	var t scienceAgentTool
	if err := bridge.Validate(call); err != nil {
		return t, err
	}
	var args struct {
		datasession.Request
		Index, Lines int
		Show         bool
	}
	if err := json.Unmarshal(call.Arguments, &args); err != nil {
		return t, bridge.ErrInvalid
	}
	t.tool, t.request = call.Name, args.Request
	r := &t.request
	// Do not let hidden controls reorder what the user reviews. The code
	// preview is the exact string submitted to the interpreter.
	if strings.ContainsAny(r.Name, "/\\:") || r.Name == ".." || r.Name == "." ||
		strings.IndexFunc(r.Name, unicode.IsControl) >= 0 {
		return t, bridge.ErrInvalid
	}
	for _, text := range []string{r.Code, r.Name, r.Query} {
		if strings.IndexFunc(text, func(v rune) bool {
			return unicode.Is(unicode.Bidi_Control, v) ||
				(unicode.IsControl(v) && v != '\n' && v != '\t' && v != '\r')
		}) >= 0 || strings.Contains(strings.ReplaceAll(text, "\r\n", ""), "\r") {
			return t, bridge.ErrInvalid
		}
	}
	switch {
	case strings.HasPrefix(t.tool, "r_"):
		t.provider = &integrations.R
	case strings.HasPrefix(t.tool, "sas_"):
		t.provider = &integrations.SAS
	}
	switch t.tool {
	case "session_status":
	case "session_log":
		t.lines = args.Lines
		if t.lines == 0 {
			t.lines = 100
		}
	case "r_plot":
		t.index = args.Index
	case "r_objects", "sas_libraries":
		r.Op = "objects"
	case "r_packages":
		r.Op = "packages"
	case "r_execute", "sas_execute":
		r.Op = "execute"
		t.details = r.Code
	case "r_table", "sas_table":
		details, err := prepareScienceAgentTable(r, args.Show)
		if err != nil {
			return t, err
		}
		t.details = details
	case "r_help":
		if strings.ContainsAny(strings.ReplaceAll(r.Query, "::", ""), "/\\:") || strings.IndexFunc(r.Query, unicode.IsControl) >= 0 {
			return t, bridge.ErrInvalid
		}
		r.Op = "help"
		t.details = r.Query
	case "r_widget":
		r.Op = "widget"
		t.details = r.Name
	case "sas_columns":
		r.Op = "schema"
		t.details = r.Name
	default:
		return t, bridge.ErrInvalid
	}
	return t, nil
}

func (t *scienceAgentTool) prepare(s *scienceState) error {
	if t.provider != nil && !slices.Contains(integrations.Providers(), t.provider) {
		return bridge.ErrUnavailable
	}
	switch t.tool {
	case "r_table":
		// Browsing a same-named package value never authorizes forcing
		// an active or lazy binding in the global environment.
		if slices.ContainsFunc(s.objects, func(o datasession.Object) bool {
			return o.Name == t.request.Name && o.Binding != ""
		}) {
			return bridge.ErrInvalid
		}
	case "r_plot":
		if t.index == 0 {
			t.index = s.plotIndex + 1
		}
		if s.client == nil || t.index < 1 || t.index > len(s.plotPaths) {
			return bridge.ErrInvalid
		}
		t.plot = s.plotPaths[t.index-1]
	case "r_widget":
		if s.client == nil || !slices.ContainsFunc(s.objects, func(o datasession.Object) bool {
			return o.Name == t.request.Name && o.Widget
		}) {
			return bridge.ErrInvalid
		}
	}
	return nil
}

func (t *scienceAgentTool) action(lang i18n.Language) string {
	switch t.tool {
	case "session_status":
		return i18n.Shared(lang, "desktop.scienceAgent.status")
	case "session_log":
		return i18n.SharedFormat(lang, "desktop.scienceAgent.log", map[string]string{"lines": strconv.Itoa(t.lines)})
	case "r_plot":
		return i18n.SharedFormat(lang, "desktop.scienceAgent.plot", map[string]string{"index": strconv.Itoa(t.index)})
	case "r_widget":
		return i18n.Shared(lang, "desktop.scienceAgent.widget")
	case "r_objects":
		return i18n.Shared(lang, "desktop.scienceAgent.objects")
	case "sas_libraries":
		return i18n.Shared(lang, "desktop.scienceAgent.libraries")
	case "sas_columns":
		return i18n.Shared(lang, "desktop.scienceAgent.columns")
	case "r_packages":
		return i18n.Shared(lang, "desktop.scienceAgent.packages")
	case "r_help":
		return i18n.Shared(lang, "desktop.scienceAgent.help")
	case "r_execute", "sas_execute":
		return i18n.SharedFormat(lang, "desktop.scienceAgent.execute", map[string]string{"language": t.provider.Name})
	case "r_table", "sas_table":
		if t.request.Silent {
			return i18n.SharedFormat(lang, "desktop.scienceAgent.table", map[string]string{"language": t.provider.Name})
		}
		return i18n.SharedFormat(lang, "desktop.scienceAgent.showTable", map[string]string{"language": t.provider.Name})
	}
	return ""
}

func (c *scienceAgentCall) approval(lang i18n.Language, projectName string) string {
	action := c.action(lang)
	if c.request.Op == "table" {
		action += "\n" + i18n.Shared(lang, "desktop.scienceAgent.tableScope")
	}
	if c.provider != nil && c.client == nil {
		action += "\n" + i18n.SharedFormat(lang, "desktop.scienceAgent.start", map[string]string{"language": c.provider.Name})
	}
	text := i18n.SharedFormat(lang, "desktop.scienceAgent.body", map[string]string{
		"project": projectName, "tool": c.tool, "action": action,
	})
	if c.details != "" {
		text += "\n\n" + c.details
	}
	return text
}

func scienceAgentText(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	for limit > 0 && !utf8.RuneStart(text[limit]) {
		limit--
	}
	return text[:limit]
}

func scienceAgentLog(text string, lines int) any {
	tail := strings.TrimSuffix(text, "\n")
	start := max(0, len(tail)-(32<<10))
	for start < len(tail) && !utf8.RuneStart(tail[start]) {
		start++
	}
	for i := len(tail) - 1; i >= start; i-- {
		if tail[i] == '\n' {
			lines--
			if lines == 0 {
				start = i + 1
				break
			}
		}
	}
	return map[string]any{"log": tail[start:], "truncated": start > 0}
}

const scienceAgentListLimit = 250

func scienceAgentList[T any](items []T) []T {
	return append([]T{}, items[:min(len(items), scienceAgentListLimit)]...)
}

// The requested capability controls the projection. No plot/widget filenames,
// SAS library paths or unrelated object previews leave the workbench.
func (t *scienceAgentTool) result(r datasession.Response) any {
	out := map[string]any{"ok": r.OK}
	if t.tool == "r_widget" {
		// A failed save can include the private HTML directory in r.Error.
		out["shown"] = r.OK && r.Widget != ""
		return out
	}
	if !r.OK {
		// Errors from a table expression or bridge may contain private
		// cell values or paths outside the approved projection.
		if t.tool == "r_table" || t.tool == "sas_table" {
			return out
		}
		out["error"] = scienceAgentText(r.Error, 4096)
		if t.request.Op != "execute" {
			return out
		}
	}
	switch t.tool {
	case "r_objects", "sas_libraries":
		out["objects"] = scienceAgentList(r.Objects)
		out["total"] = len(r.Objects)
		out["truncated"] = len(r.Objects) > scienceAgentListLimit
		if t.tool == "sas_libraries" {
			n := min(len(r.Libraries), scienceAgentListLimit)
			libraries := make([]map[string]string, n)
			for i, lib := range r.Libraries[:n] {
				libraries[i] = map[string]string{"name": lib.Name, "engine": lib.Engine}
			}
			out["libraries"] = libraries
			out["totalLibraries"] = len(r.Libraries)
			out["truncated"] = len(r.Objects) > scienceAgentListLimit || len(libraries) < len(r.Libraries)
		}
	case "r_packages":
		out["packages"] = scienceAgentList(r.Packages)
		out["total"] = len(r.Packages)
		out["truncated"] = len(r.Packages) > scienceAgentListLimit
	case "sas_columns":
		out["columns"] = scienceAgentList(r.Schema)
		out["total"] = len(r.Schema)
		out["truncated"] = len(r.Schema) > scienceAgentListLimit
	case "r_execute", "sas_execute":
		out["output"] = scienceAgentText(r.Output, 32<<10)
		out["log"] = scienceAgentText(r.Log, 32<<10)
		out["truncated"] = len(r.Output) > 32<<10 || len(r.Log) > 32<<10
		out["plots"] = len(r.Plots)
		out["widget"] = r.Widget != ""
	case "r_table", "sas_table":
		if !validScienceAgentPage(t.request, r.Table) {
			out["ok"] = false
			return out
		}
		out["table"] = scienceAgentPageResult(r.Table)
		out["shown"] = !t.request.Silent
	case "r_help":
		out["help"] = scienceAgentText(r.Help, 64<<10)
		out["truncated"] = len(r.Help) > 64<<10
	}
	return out
}
