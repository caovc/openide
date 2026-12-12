package datasession

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/1lck/Lithe-IDEA/desktop/internal/documentio"
	"github.com/caovc/openide/integrations"
)

const maxVectorPlotBytes = 64 << 20

var errInvalidPlot = errors.New("invalid R plot artifact")

// ExportPlot renders a recorded base-graphics plot in its original R process.
// The renderer receives the source's basename only. The caller owns the save
// dialog and destination. No destination path is ever sent to the interpreter.
func (c *Client) ExportPlot(ctx context.Context, source, format string) ([]byte, error) {
	if c == nil || c.provider != &integrations.R || (format != "svg" && format != "pdf") {
		return nil, errInvalidPlot
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.in == nil || c.ctx.Err() != nil {
		return nil, ErrUnavailable
	}
	dir, err := filepath.EvalSymlinks(c.dir)
	if err != nil {
		return nil, err
	}
	if !plotFile(dir, source, "plot-", ".png") {
		return nil, errInvalidPlot
	}
	// Once sent, drain the response even if the export dialog is cancelled.
	// Cancelling a save must not discard a user's live R workspace.
	reply, err := c.exchange(Request{Op: "exportPlot", Name: filepath.Base(source), Format: format})
	if err != nil {
		c.Close()
		return nil, err
	}
	if !reply.OK {
		return nil, errors.New(reply.Error)
	}
	if !plotFile(dir, reply.PlotExport, "vector-", "."+format) {
		return nil, errInvalidPlot
	}
	defer os.Remove(reply.PlotExport)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	data, err := documentio.ReadFileLimit(reply.PlotExport, maxVectorPlotBytes)
	if err != nil {
		return nil, err
	}
	if format == "pdf" {
		if !bytes.HasPrefix(data, []byte("%PDF-")) || !bytes.HasSuffix(bytes.TrimSpace(data), []byte("%%EOF")) {
			return nil, errInvalidPlot
		}
	} else if !bytes.Contains(data[:min(512, len(data))], []byte("<svg ")) || !bytes.HasSuffix(bytes.TrimSpace(data), []byte("</svg>")) {
		return nil, errInvalidPlot
	}
	return data, ctx.Err()
}

// Both the PNG and the short-lived export must be direct regular files of
// this session. Never follow a session-created symlink, even within the root.
func plotFile(dir, path, prefix, extension string) bool {
	rel, err := filepath.Rel(dir, path)
	if err != nil || !filepath.IsAbs(path) || !filepath.IsLocal(rel) || rel != filepath.Base(path) ||
		filepath.Clean(filepath.FromSlash(path)) != filepath.FromSlash(path) ||
		!strings.HasPrefix(rel, prefix) || filepath.Ext(rel) != extension {
		return false
	}
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular()
}
