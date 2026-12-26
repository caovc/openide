package workbench

import (
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/pluginhost"
	"github.com/caovc/openide/desktop/internal/pluginservice"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

func conditionAdapter() debugAdapter {
	return debugAdapter{PluginID: scienceArkID, Version: "0.2.11", Declaration: pluginservice.DebugAdapterDeclaration{
		ID: "r", AdapterID: integrations.R.DebugAdapterID, Transport: "stdio", LaunchKind: pluginhost.LaunchPackaged,
	}}
}

func TestDebugRConditionNegotiationRequiresTrustedPackagedArk(t *testing.T) {
	start := debugStart{adapter: conditionAdapter(), request: "launch"}
	if start.enableArkConditionInfo(false) || !start.enableArkConditionInfo(true) {
		t.Fatal("wrong trust boundary for Ark metadata")
	}
	for version, want := range map[string]bool{"0.2.9": false, "0.2.10": false, "0.2.11-rc.1": false, "0.2.11+local": true, "1.0.0": true, "?": false} {
		start.adapter.Version = version
		if start.enableArkConditionInfo(true) != want {
			t.Fatalf("unexpected negotiation for %q", version)
		}
	}
	for _, change := range []string{"attach", "other plugin", "unpackaged", "other language", "hosted"} {
		start = debugStart{adapter: conditionAdapter(), request: "launch"}
		switch change {
		case "attach":
			start.request = "attach"
		case "other plugin":
			start.adapter.PluginID = "other"
		case "unpackaged":
			start.adapter.Declaration.LaunchKind = pluginhost.LaunchSystemCommand
		case "other language":
			start.adapter.Declaration.AdapterID = "other"
		case "hosted":
			start.adapter.Declaration.Transport = "tcpLanguageServer"
		}
		if start.enableArkConditionInfo(true) {
			t.Fatalf("opted in %s", change)
		}
	}
	original := map[string]string{"R_HOME": "original"}
	for _, env := range []map[string]string{nil, original} {
		launch := preparedDebugLaunch{Environment: env}
		launch.enableArkConditionInfo()
		if launch.Environment["OPENIDE_ARK_EXCEPTION_INFO"] != "1" || launch.Environment["R_HOME"] != env["R_HOME"] || len(original) != 1 {
			t.Fatal("the capability leaked to other launches or replaced their environment")
		}
	}
}

func TestDebugRConditionClassIsOptionalAndBoundToTheDialog(t *testing.T) {
	h, p, k := deferredDebugInspections(t)
	a, d := h.app, &p.debug
	debugLocalFixture(d)
	d.section = debugSectionThreads
	d.activeSession().adapter = conditionAdapter()
	d.capabilities = &core.DebugCapabilities{SupportsExceptionInfoRequest: true}
	thread := d.selectedThread
	const message = "<simpleError>\n原始消息"
	paint := func() { a.invalidator.Invalidate(); h.settle() }
	paint()
	if _, ok := h.findPageHit(h.shared("desktop.debug.exceptionInfo")); ok {
		t.Fatal("an ordinary R pause offered an exceptionInfo request")
	}
	d.exceptionStop = &core.DebugEvent{Type: "stopped", Reason: "exception", Description: message, ThreadID: &thread}
	open := func() {
		t.Helper()
		paint()
		h.clickShared("desktop.science.debug.condition")
		if d.conditionDialog == nil || d.conditionDialog.message.Text() != d.exceptionStop.Description {
			t.Fatal("missing unmodified condition")
		}
	}
	d.capabilities.SupportsExceptionInfoRequest = false
	open()
	if len(k.inspections) != 0 || d.conditionDialog.class != "" {
		t.Fatal("requested unnegotiated metadata")
	}
	h.key(gfx.KeyEscape)
	d.capabilities.SupportsExceptionInfoRequest = true
	request := func() core.DebugInspectRequest {
		t.Helper()
		open()
		r := k.request(t, h, "exceptionInfo")
		if r.ThreadID == nil || *r.ThreadID != thread {
			t.Fatal("wrong thread")
		}
		return r
	}
	reply := func(r core.DebugInspectRequest, class, description string) {
		deliverInspection(h, p, r, core.DebugOperationResult{Kind: "exceptionInfo", ExceptionInfo: &core.DebugExceptionInfo{
			ExceptionID: class, Description: description, BreakMode: "always",
		}})
		paint()
	}
	late := request()
	h.key(gfx.KeyEscape)
	current := request()
	reply(late, "old", message)
	if d.conditionDialog.class != "" {
		t.Fatal("a previous dialog supplied the class")
	}
	reply(current, "pkg_warn", message)
	heading := i18n.SharedFormat(a.language(), "desktop.science.debug.conditionClass", map[string]string{"name": "pkg_warn"})
	if d.conditionDialog.class != "pkg_warn" || !h.shows(heading) || d.exception != nil {
		t.Fatal("missing or duplicated condition class")
	}
	h.clickShared("desktop.science.debug.copyMessage")
	if h.driver.Clipboard() != message || len(k.inspections) != 0 {
		t.Fatal("Copy included metadata or retried the request")
	}
	h.key(gfx.KeyEscape)
	for _, change := range []string{"mismatch", "control", "unavailable", "trust"} {
		r := request()
		switch change {
		case "mismatch":
			reply(r, "simpleWarning", "another")
		case "control":
			reply(r, "fake\nclass", message)
		case "unavailable":
			h.app.applyDebugUpdate(p, d.activeSession(), core.DebugUpdate{State: "paused", Events: []core.DebugEvent{{Type: "operationFailed", OperationID: r.OperationID, Message: "no class"}}})
		case "trust":
			p.trust.revision++
			reply(r, "pkg_error", message)
		}
		if d.conditionDialog.class != "" || d.vars.failure != "" || d.conditionDialog.message.Text() != message {
			t.Fatalf("metadata affected the message after %s", change)
		}
		h.key(gfx.KeyEscape)
	}
	long := strings.Repeat("W", 128)
	reply(request(), long, message)
	if !h.shows(long) {
		t.Fatal("a long class was cut off")
	}
	for _, label := range h.driver.Snapshot().Labels {
		if strings.Contains(label.Value, long) {
			t.Fatal("the long class occupied one line across the close button")
		}
	}
	h.key(gfx.KeyEscape)
	d.exceptionStop.Description = ""
	reply(request(), "simpleWarning", "")
	if d.conditionDialog.class != "simpleWarning" {
		t.Fatal("a condition with an empty message lost its class")
	}
}
