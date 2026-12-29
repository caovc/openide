package datasession

import (
	"context"
	"testing"
	"time"
)

// Use a real nested vector. Duplicate labels, matches in both the label and
// value, and the scan limit must not shift a paged result to a different row.
func TestArkObjectVectorSearch(t *testing.T) {
	c := interruptArkClient(t)
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	code := `reading <- list(values = rep("absent", 100001L))
names(reading$values) <- rep("", 100001L)
names(reading$values)[c(2, 1024, 1025)] <- "北区"
reading$values[c(1024, 99997, 100001)] <- "北区"`
	if out, err := c.Do(ctx, Request{Op: "execute", Code: code}); err != nil || !out.OK {
		t.Fatalf("setup: %v %s", err, out.Error)
	}
	req := Request{Op: "objectFind", Name: "reading", ObjectPath: []int{1}, Query: "北区", Limit: 2, Silent: true}
	for start, positions := range [][]int{{2, 1024}, {1025, 99997}} {
		req.Offset = 2 * start
		out, err := c.Do(ctx, req)
		if err != nil || !out.OK || out.ObjectFind == nil {
			t.Fatalf("find: %v %s", err, out.Error)
		}
		got := out.ObjectFind
		if got.ChildCount != 100001 || !got.Truncated || got.Matched != 4 || got.More != (start == 0) || len(got.Matches) != len(positions) {
			t.Fatalf("page %d: %+v", start, got)
		}
		for i, pos := range positions {
			row := got.Matches[i]
			if row.Position != pos || row.Type != "character" || row.ChildCount != 0 {
				t.Fatalf("expected position %d, got %+v", pos, row)
			}
			page, err := c.Do(ctx, Request{Op: "children", Name: req.Name, ObjectPath: req.ObjectPath, Offset: pos - 1, Limit: 1, Silent: true})
			if err != nil || !page.OK || len(page.Children) != 1 || page.Children[0].Name != row.Name || page.Children[0].Summary != row.Summary {
				t.Fatalf("preview of %+v: %v %s %+v", row, err, page.Error, page.Children)
			}
		}
	}
}
