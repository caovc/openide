package workbench

import (
	"context"
	"strings"
	"time"

	"github.com/caovc/openide/desktop/internal/editor/rope"
	"github.com/caovc/openide/integrations/rcode"
)

type scienceRunMode uint8

const (
	scienceRunExpression scienceRunMode = iota
	scienceRunFile
	scienceRunCell
	scienceRunAbove
	scienceRunNext
	scienceRunPreviousCell
	scienceRunFollowingCell
	scienceRunBelow
)

type scienceRPreview struct {
	snapshot      rope.Rope
	anchor, caret int
	cancel        context.CancelFunc
	targets       rcode.Execution
	text          scienceRLabels
}

func (v *scienceRPreview) matches(text rope.Rope, anchor, caret int) bool {
	if v == nil || !v.snapshot.Same(text) {
		return false
	}
	if v.anchor == anchor && v.caret == caret {
		return true
	}
	return v.anchor == v.caret && anchor == caret && caret >= v.targets.CaretStart && caret < v.targets.CaretEnd
}

func (v *scienceRPreview) target(mode scienceRunMode) rcode.Range {
	switch mode {
	case scienceRunFile:
		return v.targets.File
	case scienceRunCell:
		r := v.targets.Cell
		r.Next = -1
		return r
	case scienceRunNext:
		return v.targets.Cell
	case scienceRunAbove:
		return v.targets.Above
	case scienceRunPreviousCell:
		return v.targets.Previous
	case scienceRunFollowingCell:
		return v.targets.Following
	case scienceRunBelow:
		return v.targets.Below
	}
	return v.targets.Expression
}

func (v *scienceRPreview) available(mode scienceRunMode) bool {
	r := v.target(mode)
	return v.cancel == nil && r.Ready() && r.End-r.Start <= scienceCodeLimit
}

// Cache by immutable rope identity and selection, never by filename. A key
// press can resolve a range immediately even while a passive preview is
// pending. A finished worker cannot publish into a different document.
func (a *App) scienceRPreview(p *project, d *document, immediate bool) *scienceRPreview {
	text := d.view.TextSnapshot()
	anchor, caret := d.view.SelectionOffsets()
	old := d.rRun
	if old.matches(text, anchor, caret) && (!immediate || old.cancel == nil) {
		return old
	}
	if old != nil && old.cancel != nil {
		old.cancel()
	}
	v := &scienceRPreview{snapshot: text, anchor: anchor, caret: caret}
	d.rRun = v
	if d.large {
		return v
	}
	if immediate || text.Len() <= 32<<10 || p.ctx == nil {
		v.targets = scienceRTargets(context.Background(), text, anchor, caret)
		return v
	}
	v.cancel = a.background(p, 10*time.Second, func(ctx context.Context) func(*App) {
		targets := scienceRTargets(ctx, text, anchor, caret)
		if ctx.Err() != nil {
			return nil
		}
		return func(a *App) {
			if d.rRun == v && p.docs.find(d.id) == d {
				v.targets, v.cancel = targets, nil
				v.text = scienceRLabels{}
				a.invalidator.Invalidate()
			}
		}
	})
	return v
}

func scienceRTargets(ctx context.Context, text rope.Rope, anchor, caret int) rcode.Execution {
	result := scanRText(ctx, text, 0, text.Len(), caret)
	if anchor == caret || ctx.Err() != nil {
		return result
	}
	// A selection is always explicit. Validate the exact bytes independently
	// of an unfinished expression elsewhere in the document.
	from, to := min(anchor, caret), max(anchor, caret)
	r := rcode.Range{Start: from, End: to, Next: -1}
	if to-from <= scienceCodeLimit {
		part := scanRText(ctx, text, from, to, 0).File
		r.Incomplete = part.Incomplete
		if part.Start == part.End {
			r.End = r.Start
		}
	}
	result.Expression = r
	return result
}

func scanRText(ctx context.Context, text rope.Rope, from, to, caret int) rcode.Execution {
	scan := rcode.NewAnalyzer(caret)
	if !walkRLines(ctx, text, from, to, scan.Line) {
		if ctx.Err() != nil {
			return rcode.Execution{}
		}
		limit := rcode.Range{End: to - from, Next: -1}
		return rcode.Execution{Expression: limit, File: limit}
	}
	return scan.Finish()
}

// Iterate leaves once. Join only the physical lines split across leaves and
// bound even a single pathological line by the session payload limit.
func walkRLines(ctx context.Context, text rope.Rope, from, to int, visit func(string)) bool {
	var partial strings.Builder
	large := false
	text.Chunks(from, to, func(chunk string) bool {
		if ctx.Err() != nil {
			return false
		}
		for {
			line, rest, newline := strings.Cut(chunk, "\n")
			if partial.Len()+len(line) > scienceCodeLimit {
				large = true
				return false
			}
			if !newline {
				partial.WriteString(line)
				return true
			}
			if partial.Len() > 0 {
				partial.WriteString(line)
				line = partial.String()
				partial.Reset()
			}
			visit(line)
			chunk = rest
		}
	})
	if ctx.Err() != nil || large {
		return false
	}
	visit(partial.String())
	return true
}
