package datasession

import (
	"context"
	"path/filepath"

	"github.com/caovc/openide/integrations"
)

// PlotSource binds a plot to a saved project file, a one-based submission
// line and the exact version the workbench submitted.
type PlotSource struct {
	Path    string `json:"path"`
	Line    int    `json:"line"`
	Version string `json:"version"`
}

type PlotSourceReply struct {
	PlotSource
	Found bool `json:"found"`
	Stale bool `json:"stale"`
}

// MatchPlotSource consults only the existing R plot cache. The reply may
// confirm a local record but must never supply a new navigation target.
func (c *Client) MatchPlotSource(ctx context.Context, png string, expected PlotSource) bool {
	if c == nil || c.provider != &integrations.R || expected.Version == "" {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if ctx.Err() != nil || c.in == nil || c.ctx.Err() != nil || !c.allowPlotRequests {
		return false
	}
	dir, err := filepath.EvalSymlinks(c.dir)
	if err != nil || !plotFile(dir, png, "plot-", ".png") {
		return false
	}
	// As with vector export, drain a started RPC even if the view changes.
	// Cancelling the transport would destroy the user's live workspace.
	reply, err := c.exchange(Request{Op: "plotSource", Name: filepath.Base(png), PlotVersion: expected.Version})
	if err != nil {
		c.Close()
		return false
	}
	source := reply.PlotSource
	return ctx.Err() == nil && reply.OK && source != nil && source.Found && !source.Stale && source.PlotSource == expected
}
