package datasession

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/documentio"
	"github.com/caovc/openide/integrations"
)

const WorkspaceLimit = 64 << 20

// WorkspaceSummary is deliberately small. Only the live R process holds
// the previewed bindings, and only until the user confirms or cancels.
type WorkspaceSummary struct {
	ID             string   `json:"id"`
	Count          int      `json:"count"`
	Conflicts      int      `json:"conflicts,omitempty"`
	Protected      int      `json:"protected,omitempty"`
	Examples       []string `json:"examples,omitempty"`
	Duplicates     []string `json:"duplicates,omitempty"`
	CatalogOmitted bool     `json:"catalogOmitted,omitempty"`
}

func WorkspaceImage(path string) bool {
	ext := filepath.Ext(path)
	return filepath.IsAbs(path) && filepath.Clean(path) == path && strings.IndexFunc(path, unicode.IsControl) < 0 && (strings.EqualFold(ext, ".RData") || strings.EqualFold(ext, ".rda"))
}

func (req Request) WorkspaceOperation() bool {
	switch req.Op {
	case "workspacePreview", "workspaceApply", "workspaceCancel", "workspaceSave":
		return true
	default:
		return false
	}
}

func workspaceFailure(fileErr error) (Response, error) {
	code := "workspaceFile"
	if errors.Is(fileErr, documentio.ErrTooLarge) {
		code = "workspaceLimit"
	}
	// A local file error must not tear down the running R process.
	return Response{ErrorCode: code, Error: "R workspace file operation failed"}, nil
}

func (s *WorkspaceSummary) valid(req Request) bool {
	if s == nil || s.CatalogOmitted && req.Op != "workspaceApply" || s.ID != req.WorkspaceID || s.Count < 0 || s.Count > 10000 || s.Conflicts < 0 || s.Conflicts > 10000 ||
		s.Protected < 0 || s.Protected > s.Conflicts || len(s.Examples) > 5 || len(s.Duplicates) > 5 {
		return false
	}
	if req.Op == "workspacePreview" {
		seen := make(map[string]bool)
		for _, names := range [][]string{s.Examples, s.Duplicates} {
			for _, name := range names {
				if name == "" || len(name) > 1024 || !utf8.ValidString(name) || strings.ContainsRune(name, 0) || seen[name] {
					return false
				}
				seen[name] = true
			}
		}
		return s.Conflicts <= s.Count && len(s.Examples) == min(s.Count-s.Conflicts, 5) && len(s.Duplicates) == min(s.Conflicts, 5)
	}
	return len(s.Examples) == 0 && len(s.Duplicates) == 0 && s.Protected == 0 && (req.Op == "workspaceApply" || s.Conflicts == 0) && (req.Op != "workspaceCancel" || s.Count == 0)
}

// DoWorkspace accepts only an existing interactive session. File images
// travel via a private file or stream, never as JSON, R expressions or native
// filenames supplied to the interpreter.
func (c *Client) DoWorkspace(ctx context.Context, req Request) (Response, error) {
	if !req.WorkspaceOperation() || req.WorkspacePeer != "" || req.WorkspacePort != 0 || req.AgentCall != "" || req.Code != "" || req.Environment != "" || c.provider != &integrations.R || c.ark == nil {
		return workspaceFailure(os.ErrInvalid)
	}
	dir := c.ArkDirectory()
	if dir == "" || ctx.Err() != nil {
		return workspaceFailure(os.ErrInvalid)
	}
	// A project trust change can terminate the kernel while the file is
	// still being written. Cancel the pending atomic write in either case.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(c.ctx, cancel)
	defer stop()
	writing := req.Op == "workspaceSave"
	transfer := writing || req.Op == "workspacePreview"
	var expected documentio.Baseline
	var saved []byte
	if transfer {
		if !WorkspaceImage(req.WorkspacePath) || req.WorkspaceID != "" || req.WorkspaceReplace || sameArkDirectory(filepath.Dir(req.WorkspacePath), dir) {
			return workspaceFailure(os.ErrInvalid)
		}
		req.WorkspaceID = rand.Text()[:26]
		data, err := documentio.ReadFileLimit(req.WorkspacePath, WorkspaceLimit)
		if writing {
			switch {
			case err == nil:
				if req.WorkspaceNewFile {
					return workspaceFailure(os.ErrExist)
				}
				expected = documentio.Bytes(data)
			case !errors.Is(err, os.ErrNotExist):
				return workspaceFailure(err)
			}
		} else {
			if err != nil || len(data) == 0 {
				return workspaceFailure(err)
			}
			artifact := filepath.Join(dir, "workspace-"+req.WorkspaceID+".RData")
			if err := documentio.WriteAtomicText(ctx, artifact, documentio.Bytes(data), nil, WorkspaceLimit); err != nil {
				return workspaceFailure(err)
			}
			defer os.Remove(artifact)
		}
	} else if len(req.WorkspaceID) != 26 || req.WorkspacePath != "" || req.WorkspaceReplace && req.Op != "workspaceApply" {
		return workspaceFailure(os.ErrInvalid)
	}
	if ctx.Err() != nil || c.ArkDirectory() != dir {
		return workspaceFailure(os.ErrInvalid)
	}
	var reply Response
	var err error
	if writing {
		reply, saved, err = c.streamWorkspace(ctx, req)
	} else {
		reply, err = c.Do(ctx, req)
	}
	if err != nil || !reply.OK {
		return reply, err
	}
	if !reply.Workspace.valid(req) {
		return workspaceFailure(os.ErrInvalid)
	}
	if writing {
		data := saved
		// OpenIDE writes uncompressed version-3 images. Refuse a wrong or
		// missing artifact without disturbing the file chosen by the user.
		if !bytes.HasPrefix(data, []byte("RDX3\nX\n")) {
			return workspaceFailure(os.ErrInvalid)
		}
		if c.ctx.Err() != nil {
			return workspaceFailure(c.ctx.Err())
		}
		if err := documentio.WriteAtomicText(ctx, req.WorkspacePath, documentio.Bytes(data), expected, WorkspaceLimit); err != nil {
			return workspaceFailure(err)
		}
	}
	return reply, nil
}
