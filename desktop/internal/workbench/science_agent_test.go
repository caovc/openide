package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
	"github.com/caovc/openide/integrations/bridge"
)

// Exercise the same local transport used by ACP, including discovery, consent,
// and delivery of the result to the requesting connection.
func scienceAgentWindow(t *testing.T) (*harness, string) {
	t.Helper()
	cache := t.TempDir()
	switch runtime.GOOS {
	case "windows":
		t.Setenv("LocalAppData", cache)
	case "darwin":
		t.Setenv("HOME", cache)
	default:
		t.Setenv("XDG_CACHE_HOME", cache)
	}
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	a, p := h.app, h.app.project
	a.prepareScienceAgent(p)(t.Context())
	host := p.scienceAgent.host
	if host == nil || host.server == nil {
		t.Fatal("missing listener in trusted workspace")
	}
	server := host.server
	t.Cleanup(func() {
		a.closeScienceAgent(p)
		a.closeScience(p)
		awaitValueWithin(t, h, 8*time.Second, server.Done(), "tool listener shutdown")
	})
	a.prepareScienceAgent(p)(t.Context())
	if p.scienceAgent.host != host || host.server != server {
		t.Fatal("a second conversation replaced this project's listener")
	}
	target, err := bridge.Discover(t.Context(), p.root)
	if err != nil {
		t.Fatal(err)
	}
	return h, target
}

func invokeScienceTool(ctx context.Context, target, tool, arguments string) <-chan scienceAgentAnswer {
	result := make(chan scienceAgentAnswer, 1)
	go func() {
		v, err := bridge.Invoke(ctx, target, bridge.Call{Name: tool, Arguments: json.RawMessage(arguments)})
		result <- scienceAgentAnswer{value: v, err: err}
	}()
	return result
}

func scienceToolPrompt(h *harness) *pluginPrompt {
	h.t.Helper()
	h.await("tool approval", func() bool { return len(h.app.prompts.queue) > 0 })
	h.settle()
	return h.app.prompts.queue[0]
}

func allowScienceTool(t *testing.T, h *harness, target, tool, args string) json.RawMessage {
	t.Helper()
	result := invokeScienceTool(t.Context(), target, tool, args)
	prompt := scienceToolPrompt(h)
	if !strings.Contains(prompt.text, tool) {
		t.Fatalf("unexpected prompt for %s: %q", tool, prompt.text)
	}
	h.clickNamed("Allow once")
	answer := awaitValueWithin(t, h, 25*time.Second, result, tool)
	if answer.err != nil {
		t.Fatalf("%s: %v, console=%q", tool, answer.err, h.app.project.science.console)
	}
	return answer.value.(json.RawMessage)
}

func TestScienceAgentConsentAndRevocation(t *testing.T) {
	h, target := scienceAgentWindow(t)
	a, p := h.app, h.app.project
	code := strings.Repeat("# review\n", 500) + "stop('last line')"
	args, _ := json.Marshal(map[string]string{"code": code})
	pending := invokeScienceTool(t.Context(), target, "r_execute", string(args))
	prompt := scienceToolPrompt(h)
	if !prompt.mono || !strings.HasSuffix(prompt.text, code) || h.focusedName() != "Deny" || p.science.client != nil {
		t.Fatalf("expected whole program, no interpreter, and Deny focused, got %q", h.focusedName())
	}
	h.clickNamed("Deny")
	if answer := awaitValueWithin(t, h, 8*time.Second, pending, "denial"); !errors.Is(answer.err, bridge.ErrDenied) || p.science.client != nil {
		t.Fatalf("request ran or disclosed data after denial: %+v", answer)
	}

	status := allowScienceTool(t, h, target, "session_status", "{}")
	if !strings.Contains(string(status), `"running":false`) || p.science.client != nil {
		t.Fatalf("inspecting status started the interpreter: %s", status)
	}

	pending = invokeScienceTool(t.Context(), target, "r_objects", "{}")
	prompt = scienceToolPrompt(h)
	server := p.scienceAgent.host.server
	a.applyProjectTrust(p, false)
	awaitValueWithin(t, h, 8*time.Second, server.Done(), "revoking listener")
	if answer := awaitValueWithin(t, h, 8*time.Second, pending, "revoked tool"); answer.err == nil {
		t.Fatal("request survived trust revocation")
	}
	allow := 0
	prompt.onAnswer(&allow)
	a.prepareScienceAgent(p)(t.Context())
	if p.scienceAgent.host != nil || p.scienceAgent.pending != nil || p.science.client != nil || len(a.prompts.queue) != 0 {
		t.Fatal("revocation retained the listener, approval or interpreter")
	}
}

func TestScienceAgentCancellationAndBusySession(t *testing.T) {
	h, target := scienceAgentWindow(t)
	a, p := h.app, h.app.project
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	pending := invokeScienceTool(ctx, target, "r_objects", "{}")
	prompt := scienceToolPrompt(h)
	cancel()
	if answer := awaitValueWithin(t, h, 8*time.Second, pending, "cancelled request"); answer.err == nil {
		t.Fatal("cancelled call returned data")
	}
	h.await("dismiss cancelled prompt", func() bool { return len(a.prompts.queue) == 0 && p.scienceAgent.pending == nil })
	allow := 0
	prompt.onAnswer(&allow)
	if p.science.client != nil {
		t.Fatal("stale approval started an interpreter")
	}
	pending = invokeScienceTool(t.Context(), target, "r_objects", "{}")
	scienceToolPrompt(h)
	p.science.busy = true
	a.answerPrompt(&allow)
	answer := awaitValueWithin(t, h, 8*time.Second, pending, "busy session")
	if !errors.Is(answer.err, bridge.ErrBusy) || p.science.client != nil {
		t.Fatalf("busy session did not block approval: %v", answer.err)
	}
	p.science.busy = false
	pending = invokeScienceTool(t.Context(), target, "session_log", "{}")
	scienceToolPrompt(h)
	a.closeScience(p)
	if answer := awaitValueWithin(t, h, 8*time.Second, pending, "interpreter stop"); answer.err == nil || len(a.prompts.queue) != 0 {
		t.Fatal("request survived interpreter stop")
	}
}

func TestScienceAgentRSession(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 runs an actual local R session")
	}
	h, target := scienceAgentWindow(t)
	p := h.app.project
	s := &p.science
	run := func(tool, args string) string {
		t.Helper()
		return string(allowScienceTool(t, h, target, tool, args))
	}
	got := run("r_execute", `{"code":"grid <- data.frame(n=1:4); big <- data.frame(x=rep(strrep('z',3000),100)); print(sum(grid$n)); plot(grid$n); plot(-grid$n)"}`)
	client := s.client
	if client == nil || !strings.Contains(got, "[1] 10") || len(s.plotPaths) == 0 || strings.Contains(got, p.root) {
		t.Fatalf("unexpected execution result %s", got)
	}
	h.app.switchScienceProfile(p, &integrations.SAS)
	if p.scienceProfile() != &integrations.SAS {
		t.Fatal("SAS preview did not open before plot request")
	}
	if got := run("r_plot", "{}"); !strings.Contains(got, `"shown":true`) || strings.Contains(got, ".png") {
		t.Fatalf("unexpected plot result %s", got)
	}
	if p.scienceProfile() != &integrations.R || !h.app.chrome.isOpen(catalogIndex[itemSciencePlots]) || s.client != client {
		t.Fatal("approved plot request did not reveal the R plot in the same session")
	}
	before := s.plotSelection
	if len(s.plotPaths) != 2 || s.plotIndex != 1 {
		t.Fatalf("expected two plots and the latest one selected, got %d plots at %d", len(s.plotPaths), s.plotIndex)
	}
	p.scienceLayout.expanded = itemScience
	if got := run("r_plot", `{"index":1}`); !strings.Contains(got, `"shown":true`) || p.scienceLayout.expanded != itemSciencePlots {
		t.Fatal("an expanded console obscured an approved plot")
	}
	if s.plotIndex != 0 || s.plotSelection == before {
		t.Fatal("switching plots through the agent kept the previous toolbar target")
	}
	before = s.plotSelection
	s.gallery.open = true
	if got := run("r_plot", "{}"); !strings.Contains(got, `"shown":true`) || s.gallery.open || s.plotSelection != before {
		t.Fatal("showing the current plot did not exit the gallery in place")
	}
	p.scienceLayout.expanded = ""
	if got := run("r_objects", "{}"); !strings.Contains(got, `"name":"grid"`) {
		t.Fatalf("missing live object: %s", got)
	}
	if got := run("r_help", `{"query":"base::mean"}`); !strings.Contains(got, "mean") || s.help == "" {
		t.Fatal("help was not returned and displayed")
	}
	if got := run("r_packages", "{}"); !strings.Contains(got, `"packages":[`) || len(s.packages) == 0 {
		t.Fatal("missing package metadata")
	}
	large := invokeScienceTool(t.Context(), target, "r_table", `{"name":"big"}`)
	scienceToolPrompt(h)
	h.clickNamed("Allow once")
	if answer := awaitValueWithin(t, h, 8*time.Second, large, "oversized page"); !errors.Is(answer.err, bridge.ErrTooLarge) {
		t.Fatalf("expected the encoded page limit to reject a 300 KB response: %v", answer.err)
	}
	var page struct {
		Table datasession.Table
		Shown bool
	}
	got = run("r_table", `{"name":"grid","offset":1,"limit":2}`)
	if json.Unmarshal([]byte(got), &page) != nil || page.Shown || page.Table.Total != 4 || len(page.Table.Rows) != 2 ||
		len(page.Table.Rows[0]) != 1 || page.Table.Rows[0][0] == nil || *page.Table.Rows[0][0] != "2" ||
		p.scienceTableOpen() || s.tables.recent != nil {
		t.Fatalf("silent read changed the viewer or returned the wrong data: %s", got)
	}
	got = run("r_table", `{"name":"grid","limit":1,"show":true}`)
	if !strings.Contains(got, `"shown":true`) || !p.scienceTableOpen() || s.tables.recent == nil || len(s.tables.recent.page.Rows) != 1 ||
		s.tables.recent.request.AgentCall != "" {
		t.Fatalf("table was not shown or retained agent state: %s", got)
	}
	pending := invokeScienceTool(t.Context(), target, "sas_libraries", "{}")
	answer := awaitValueWithin(t, h, 8*time.Second, pending, "block provider switch")
	if answer.err == nil || s.client != client || len(h.app.prompts.queue) != 0 {
		t.Fatal("agent switched away from a live R session")
	}
	h.app.applyProjectTrust(p, false)
	if s.client != nil {
		t.Fatal("revocation retained the R interpreter")
	}
}

func TestScienceAgentToolBoundaries(t *testing.T) {
	for _, c := range []bridge.Call{
		{Name: "r_table", Arguments: json.RawMessage(`{"name":"../private"}`)},
		{Name: "r_widget", Arguments: json.RawMessage(`{"name":"C:\\temp\\widget.html"}`)},
		{Name: "r_help", Arguments: json.RawMessage(`{"query":"file:///etc"}`)},
		{Name: "r_execute", Arguments: json.RawMessage(`{"code":"#\u202ex"}`)},
		{Name: "session_log", Arguments: json.RawMessage(`{"lines":1001}`)},
		{Name: "sas_table", Arguments: json.RawMessage(`{"name":"WORK.GRID","op":"execute"}`)},
	} {
		if _, err := parseScienceAgentTool(c); !errors.Is(err, bridge.ErrInvalid) {
			t.Errorf("accepted %v", c)
		}
	}
	if got := scienceAgentLog("one\ntwo\nthree\n", 2).(map[string]any); got["log"] != "two\nthree" || got["truncated"] != true {
		t.Errorf("bad log tail %v", got)
	}
	tool, err := parseScienceAgentTool(bridge.Call{Name: "sas_libraries", Arguments: json.RawMessage("{}")})
	if err != nil {
		t.Fatal(err)
	}
	libraries := make([]datasession.Library, scienceAgentListLimit+1)
	libraries[0] = datasession.Library{Name: "WORK", Engine: "BASE", Path: "private"}
	libraries[len(libraries)-1].Name = "omitted"
	response := datasession.Response{OK: true, Libraries: libraries, Widget: "private", Output: strings.Repeat("表", 20000)}
	data, err := json.Marshal(tool.result(response))
	if err != nil || strings.Contains(string(data), "private") || strings.Contains(string(data), "omitted") ||
		!strings.Contains(string(data), "WORK") || !strings.Contains(string(data), `"truncated":true`) {
		t.Fatal("unexpected library listing")
	}
	tool.tool = "r_execute"
	out := tool.result(response).(map[string]any)
	output := out["output"].(string)
	if len(output) > 32<<10 || !utf8.ValidString(output) || out["truncated"] != true {
		t.Fatal("execution output was not clipped on a UTF-8 boundary")
	}
	tool.tool = "r_widget"
	response.OK, response.Error = false, "private"
	if got := tool.result(response).(map[string]any); len(got) != 2 || got["ok"] != false || got["shown"] != false {
		t.Fatal("widget failure disclosed more than display status")
	}
}
