package workbench

import (
	"slices"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/vivaui/viva/gfx"
)

func TestOutputFindSourceBuffer(t *testing.T) {
	var source outputFindSource = (*outputBuffer)(nil)
	if !source.findEmpty() || source.findRevision() != 0 || len(source.findSnapshot().lines) != 0 {
		t.Fatal("nil buffer has searchable output")
	}
	a, p, f := &App{}, &project{}, &outputFind{open: true, debounce: -1}
	f.query.SetText("row")
	a.refreshOutputFind(p, f, nil, nil)
	a.refreshOutputFind(p, f, source, nil)
	if f.pending || f.timer != nil || !f.open {
		t.Fatal("nil output started a search or closed the bar")
	}

	buffer := newOutputBuffer(2, 1024)
	buffer.apply(outputChunk{
		lines: []styledLine{{text: "discard"}, {text: "row 1"}, {text: "row 2"}},
		open:  styledLine{text: "中文"},
	})
	source = &buffer
	snap := source.findSnapshot()
	if source.findEmpty() || snap.revision != source.findRevision() || snap.start != 1 {
		t.Fatalf("wrong search snapshot %+v", snap)
	}
	buffer.apply(outputChunk{lines: []styledLine{{text: "中文 finished"}}})
	buffer.clear()
	if !slices.Equal(snap.lines, []string{"row 1", "row 2", "中文"}) || !source.findEmpty() || snap.revision == source.findRevision() {
		t.Fatalf("eviction or clear corrupted the outstanding snapshot %+v", snap)
	}
}

type countingFindSource struct {
	outputFindSnapshot
	snapshots int
}

func (s *countingFindSource) findRevision() uint64 { return s.revision }
func (s *countingFindSource) findEmpty() bool      { return len(s.lines) == 0 }
func (s *countingFindSource) findSnapshot() outputFindSnapshot {
	s.snapshots++
	return s.outputFindSnapshot
}

func TestOutputFindSourceRefreshAndStaleResult(t *testing.T) {
	h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{"en-US"})
	h.open(t.TempDir())
	f := &outputFind{debounce: -1}
	defer f.dispose()
	h.app.openOutputFind(f, nil, gfx.Item(42), surfaceButton)
	f.query.SetText("hit")
	s := &countingFindSource{outputFindSnapshot: outputFindSnapshot{
		start: 10, revision: 1, lines: []string{"hit", "hit", "中文 hit"},
	}}
	refresh := func() { h.app.refreshOutputFind(h.app.project, f, s, nil) }
	refresh()
	h.await("initial source search", func() bool { return !f.pending })
	h.app.stepOutputFind(f, nil, 2)
	for range 10 {
		refresh()
	}
	anchor := outputFindMatch{line: 12, from: len("中文 "), to: len("中文 hit")}
	if s.snapshots != 1 || len(f.matches) != 3 || f.current != 2 || f.matches[2] != anchor {
		t.Fatalf("unchanged source took %d snapshots, selected %d in %+v", s.snapshots, f.current, f.matches)
	}

	// Force a newer revision before the window thread consumes the worker result.
	s.revision, s.lines = 2, []string{"obsolete"}
	refresh()
	s.revision, s.start, s.lines = 3, 11, []string{"hit", "中文 hit", "hit", "hit"}
	h.await("obsolete source search", func() bool { return !f.pending })
	if len(f.matches) != 3 || f.current != 2 || f.matches[2] != anchor {
		t.Fatal("stale search displaced the selected match")
	}
	refresh()
	h.await("updated source search", func() bool { return !f.pending })
	if s.snapshots != 3 || len(f.matches) != 4 || f.current != 1 || f.matches[1] != anchor {
		t.Fatalf("after eviction took %d snapshots, selected %d in %+v", s.snapshots, f.current, f.matches)
	}
	s.revision, s.lines = 4, nil
	refresh()
	if s.snapshots != 3 || f.pending || len(f.matches) != 0 || !f.open || !f.focus {
		t.Fatal("cleared source should keep the bar focused without taking a snapshot")
	}
	h.app.closeOutputFind(f, surfaceButton)
	if !f.refocus || f.returnFocus != gfx.Item(42) {
		t.Fatal("find lost the original console focus target")
	}
}
