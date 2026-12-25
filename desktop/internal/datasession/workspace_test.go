package datasession

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWorkspaceProtocol(t *testing.T) {
	file := filepath.Join(t.TempDir(), "analysis's.RData")
	id := strings.Repeat("x", 26)
	req := Request{Op: "workspacePreview", WorkspacePath: file, WorkspaceID: id}
	wire, err := json.Marshal(req)
	if err != nil || strings.Contains(string(wire), "analysis") || !strings.Contains(string(wire), id) {
		t.Fatalf("wrong wire request: %s %v", wire, err)
	}
	if !WorkspaceImage(file) || !WorkspaceImage(file+".RdA") || WorkspaceImage("analysis.RData") || WorkspaceImage(file+".R") {
		t.Fatal("workspace picker extension guard")
	}
	valid := WorkspaceSummary{ID: id, Count: 2, Conflicts: 1, Protected: 1, Examples: []string{"new"}, Duplicates: []string{"old"}}
	if !valid.valid(req) {
		t.Fatal("rejected preview")
	}
	for _, change := range []func(*WorkspaceSummary){
		func(v *WorkspaceSummary) { v.ID = "other" },
		func(v *WorkspaceSummary) { v.Count = 10001 },
		func(v *WorkspaceSummary) { v.Duplicates = nil },
		func(v *WorkspaceSummary) { v.Protected = 2 },
		func(v *WorkspaceSummary) { v.Conflicts = 3 },
		func(v *WorkspaceSummary) { v.Examples = []string{""} },
		func(v *WorkspaceSummary) { v.Duplicates = []string{"new"} },
		func(v *WorkspaceSummary) { v.Examples = []string{strings.Repeat("名", 342)} },
	} {
		bad := valid
		change(&bad)
		if bad.valid(req) {
			t.Fatal("accepted malformed summary")
		}
	}
	c := NewWithArk(t.Context(), t.TempDir(), "", func(context.Context) (string, error) { t.Fatal("unexpected startup"); return "", nil })
	defer c.Close()
	if response, err := c.DoWorkspace(t.Context(), req); err != nil || response.OK {
		t.Fatal("workspace must never start a new client")
	}
}

func TestArkWorkspaceTransfer(t *testing.T) {
	adapter := os.Getenv("OPENIDE_TEST_ARK_ADAPTER")
	if adapter == "" {
		t.Skip("OPENIDE_TEST_ARK_ADAPTER exercises live workspace transfer in Ark")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	c := NewWithArk(ctx, t.TempDir(), "", func(ctx context.Context) (string, error) { return adapter, ctx.Err() })
	defer func() {
		stop, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		if err := c.Wait(stop); err != nil {
			t.Errorf("closing Ark: %v", err)
		}
	}()
	do := func(r Request, ok bool) Response {
		t.Helper()
		r.MergeConsole = true
		var answer Response
		var err error
		if r.WorkspaceOperation() {
			answer, err = c.DoWorkspace(ctx, r)
		} else {
			answer, err = c.Do(ctx, r)
		}
		if err != nil || answer.OK != ok {
			t.Fatalf("%s got %t: %v %s %.250s", r.Op, answer.OK, err, answer.ErrorCode, answer.Error)
		}
		return answer
	}
	run := func(code string) { t.Helper(); do(Request{Op: "execute", Code: code}, true) }
	run("visits <- data.frame(id=1:3); .hidden <- 'kept'; model <- 42L")
	kernel := c.ArkDirectory()
	path := filepath.Join(t.TempDir(), "诊断's data.RData")
	save := Request{Op: "workspaceSave", WorkspacePath: path}
	preview := Request{Op: "workspacePreview", WorkspacePath: path}
	if got := do(save, true).Workspace.Count; got != 3 {
		t.Fatalf("saved %d objects", got)
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) < 7 {
		t.Fatalf("missing image %v", err)
	}
	run("rm(.hidden, visits); model <- -1; user_value <- TRUE")
	pending := do(preview, true).Workspace
	if pending.Conflicts != 1 || pending.Count != 3 || pending.Duplicates[0] != "model" {
		t.Fatalf("wrong preview %+v", pending)
	}
	// Applying must use exactly what we approved, not reread the source path.
	if err := os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := do(Request{Op: "workspaceApply", WorkspaceID: pending.ID}, true).Workspace.Count; got != 2 {
		t.Fatalf("expected 2 new, got %d", got)
	}
	run("stopifnot(model == -1, .hidden == 'kept', nrow(visits)==3, user_value)")
	do(preview, false)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	pending = do(preview, true).Workspace
	do(Request{Op: "workspaceApply", WorkspaceID: pending.ID, WorkspaceReplace: true}, true)
	run("stopifnot(model == 42L, user_value); model <- 45L")
	do(save, true)
	run("rm(model)")
	pending = do(preview, true).Workspace
	do(Request{Op: "workspaceCancel", WorkspaceID: pending.ID}, true)
	do(Request{Op: "workspaceApply", WorkspaceID: pending.ID}, false)
	do(Request{Op: "workspaceSave", WorkspacePath: path + ".txt"}, false)
	do(Request{Op: "workspaceSave", WorkspacePath: path, WorkspaceNewFile: true}, false)
	do(Request{Op: "workspaceSave", WorkspacePath: filepath.Join(kernel, "save.RData")}, false)
	do(Request{Op: "workspacePreview", WorkspacePath: path, AgentCall: "ACP"}, false)
	bad := filepath.Join(t.TempDir(), "bad.RData")
	if err := os.WriteFile(bad, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(bad, WorkspaceLimit+1); err != nil {
		t.Fatal(err)
	}
	if r := do(Request{Op: "workspacePreview", WorkspacePath: bad}, false); r.ErrorCode != "workspaceLimit" {
		t.Fatal(r.ErrorCode)
	}
	if err := os.Symlink(path, bad+".rda"); err == nil {
		do(Request{Op: "workspacePreview", WorkspacePath: bad + ".rda"}, false)
		do(Request{Op: "workspaceSave", WorkspacePath: bad + ".rda"}, false)
	}
	run("stopifnot(!exists('model',inherits=FALSE), user_value)")
	run("delayedAssign('pending_value',{file.create('forced-during-save');42L})")
	do(save, true)
	run("rm(pending_value);stopifnot(!file.exists('forced-during-save'))")
	pending = do(preview, true).Workspace
	do(Request{Op: "workspaceApply", WorkspaceID: pending.ID}, true)
	run("stopifnot(!file.exists('forced-during-save'));rm(pending_value)")
	baseline, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	run("large <- raw(65 * 1024^2)")
	if r := do(save, false); r.ErrorCode != "workspaceLimit" {
		t.Fatalf("large image yielded %s %s", r.ErrorCode, r.Error)
	}
	if after, err := os.ReadFile(path); err != nil || !bytes.Equal(after, baseline) {
		t.Fatal("failed save changed the existing workspace")
	}
	run("stopifnot(length(large)==65*1024^2); rm(large)")
	do(save, true)
	if c.ArkDirectory() != kernel {
		t.Fatal("file errors restarted the session")
	}
	if files, _ := filepath.Glob(filepath.Join(kernel, "workspace-*.RData")); len(files) != 0 {
		t.Fatalf("staged files left behind: %v", files)
	}
}

func TestArkWorkspaceRejectsIndirectSecrets(t *testing.T) {
	adapter := os.Getenv("OPENIDE_TEST_ARK_ADAPTER")
	if adapter == "" {
		t.Skip("requires live Ark")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	c := arkTestClient(t, "", func(context.Context) (string, error) { return adapter, nil })
	req := Request{Op: "execute", MergeConsole: true, Code: `creds <- list(password="")
update_credentials <- function() creds$password <<- getOption("askpass")("Secret?")
update_credentials()`}
	c.PrepareInterrupt(&req)
	var sent bool
	response, err := c.DoInteractive(ctx, req, nil, nil, func(r *InputRequest) {
		sent = r.Password && r.Reply(ctx, "synthetic test value") == nil
	})
	if err != nil || !sent || !response.OK || !response.WorkspaceBlocked {
		t.Fatalf("indirect password should block export: sent=%t ok=%t blocked=%t, %v", sent, response.OK, response.WorkspaceBlocked, err)
	}
	path := filepath.Join(t.TempDir(), "private.RData")
	for i := range 2 {
		save, err := c.DoWorkspace(ctx, Request{Op: "workspaceSave", WorkspacePath: path})
		if err != nil || save.OK || save.ErrorCode != "workspacePrivate" {
			t.Fatalf("attempt %d: %v, %s", i, err, save.ErrorCode)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("private workspace was created")
		}
		if i == 0 {
			r, err := c.Do(ctx, Request{Op: "execute", Code: "stopifnot(nchar(creds$password)==20L); rm(creds,update_credentials); keep <- 1L"})
			if err != nil || !r.OK || !r.WorkspaceBlocked {
				t.Fatal("removing references cleared the session guard")
			}
		}
	}
}
