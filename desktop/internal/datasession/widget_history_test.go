package datasession

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestWidgetHistoryValidation(t *testing.T) {
	root := t.TempDir()
	makeFile := func(path string) string {
		t.Helper()
		if err := os.WriteFile(path, []byte("widget"), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	last := makeFile(filepath.Join(root, "last.html"))
	var previous []string
	for i := 0; i < WidgetHistoryLimit-1; i++ {
		previous = append(previous, makeFile(filepath.Join(root, strconv.Itoa(i)+".html")))
	}
	for _, n := range []int{0, 1, len(previous)} {
		r := Response{PreviousWidgets: append([]string(nil), previous[:n]...), Widget: last}
		if err := validate(root, &r); err != nil || len(r.PreviousWidgets) != n || filepath.Base(r.Widget) != "last.html" {
			t.Fatalf("valid history of %d+1 items: %v", n, err)
		}
	}
	outside := makeFile(filepath.Join(t.TempDir(), "outside.html"))
	dir := filepath.Join(root, "dir.html")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for name, r := range map[string]Response{
		"missing latest":  {PreviousWidgets: previous},
		"too many":        {PreviousWidgets: append(append([]string(nil), previous...), makeFile(filepath.Join(root, "new.html"))), Widget: last},
		"repeated latest": {PreviousWidgets: []string{last}, Widget: last},
		"same twice":      {PreviousWidgets: []string{previous[0], previous[0]}, Widget: last},
		"outside":         {PreviousWidgets: []string{previous[0], outside}, Widget: last},
		"missing":         {PreviousWidgets: []string{filepath.Join(root, "missing.html")}, Widget: last},
		"wrong extension": {PreviousWidgets: []string{makeFile(filepath.Join(root, "widget.txt"))}, Widget: last},
		"directory":       {PreviousWidgets: []string{dir}, Widget: last},
		"empty":           {PreviousWidgets: []string{""}, Widget: last},
	} {
		if err := validate(root, &r); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
	for i, target := range []string{outside, last} {
		link := filepath.Join(root, "alias"+strconv.Itoa(i)+".html")
		if err := os.Symlink(target, link); err == nil && validate(root, &Response{PreviousWidgets: []string{link}, Widget: last}) == nil {
			t.Errorf("accepted alias to %q", target)
		}
	}
}
