package workbench

import (
	"context"
	"encoding/csv"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/1lck/Lithe-IDEA/desktop/internal/datasession"
	"github.com/1lck/Lithe-IDEA/desktop/internal/i18n"
)

func TestScienceGridDetailSpansUTF8WithoutLosingText(t *testing.T) {
	text := strings.Repeat("分组\n☃️", 5000) + "\n"
	var detail gridDetail
	var rebuilt strings.Builder
	for part := 0; detail.end < len(text); part++ {
		if part > len(text)/gridDetailBytes {
			t.Fatal("detail did not advance")
		}
		detail.load(text, part)
		fragment := strings.Join(detail.lines, "\n")
		if !utf8.ValidString(fragment) || len(fragment) > gridDetailBytes+utf8.UTFMax {
			t.Fatal("invalid UTF-8 page")
		}
		rebuilt.WriteString(fragment)
	}
	if rebuilt.String() != text {
		t.Fatal("a multibyte character or newline was lost between parts")
	}
	g := scienceGrid{}
	g.accept(&datasession.Table{
		Name: "notes", Columns: []datasession.Column{{Name: "value"}},
		Rows: [][]*string{{&text}, {nil}},
	}, datasession.Request{}, i18n.English)
	g.showDetail()
	if value, ok := g.currentCell(); !ok || value != text {
		t.Fatal("full cell was replaced by a preview")
	}
	g.state.Select(1)
	if value, ok := g.currentCell(); !ok || value != g.missing {
		t.Fatal("missing cell was not identified")
	}
}

func TestScienceGridSelectionFiles(t *testing.T) {
	formula, num, comment := "=1+1", "-0.001", "O'Brien,\t中文\nsecond line"
	g := scienceGrid{}
	g.accept(&datasession.Table{
		Name: "source", Columns: []datasession.Column{{Name: "column"}, {Name: "@header"}},
		Rows: [][]*string{{&formula, nil}, {nil, nil}, {&num, &comment}},
	}, datasession.Request{}, i18n.English)
	g.selected.Add(2)
	g.selected.Add(0)
	snapshot := g.selection()
	g.selected.Clear()
	g.accept(nil, datasession.Request{}, i18n.English)
	path := filepath.Join(t.TempDir(), "saved.csv")
	if err := snapshot.save(t.Context(), path, ',', true, true); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(string(data))).ReadAll()
	if err != nil || len(rows) != 3 || !slices.Equal(rows[0], []string{"column", "'@header"}) || !slices.Equal(rows[1], []string{"'=1+1", ""}) || !slices.Equal(rows[2], []string{num, comment}) {
		t.Fatalf("saved CSV=%q err=%v", rows, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := snapshot.save(ctx, path, '\t', false, false); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled save: %v", err)
	}
	if after, err := os.ReadFile(path); err != nil || string(after) != string(data) {
		t.Fatalf("canceled save changed destination: %v", err)
	}
	if err := snapshot.save(t.Context(), path, '\t', false, false); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(path)
	if err != nil || string(data) != "=1+1\t\n-0.001\t\""+comment+"\"\n" {
		t.Fatalf("raw TSV = %q err=%v", data, err)
	}
}
