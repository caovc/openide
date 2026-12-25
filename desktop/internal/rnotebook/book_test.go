package rnotebook

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/png"
	"reflect"
	"strings"
	"testing"
)

const testNotebook = `{
 "metadata":{"kernelspec":{"language":"R","name":"lab","display_name":"Research R"},"keep":9007199254740993},
 "cells":[
   {"cell_type":"markdown","id":"m","metadata":{"x":1},"source":"中文\n"},
   {"outputs":[{"output_type":"stream","name":"stdout","text":["a","b\n"]}],"source":["x <- 1\n","x"],"id":"r","cell_type":"code","metadata":{"x":1.00},"execution_count":4},
   {"execution_count":null,"cell_type":"code","metadata":{},"source":"x+1","outputs":[]}
 ],"nbformat_minor":4,"nbformat":4
}`

func apply(t *testing.T, src string, edits ...Edit) string {
	t.Helper()
	for i := len(edits) - 1; i >= 0; i-- {
		e := edits[i]
		if e.Start < 0 || e.Start > e.End || e.End > len(src) || i+1 < len(edits) && e.End > edits[i+1].Start {
			t.Fatalf("invalid edit %#v", e)
		}
		src = src[:e.Start] + e.Text + src[e.End:]
	}
	return src
}

func must(t *testing.T, src string) *Book {
	t.Helper()
	book, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	return book
}

func TestRoundTrip(t *testing.T) {
	src := testNotebook
	book := must(t, src)
	if len(book.Cells) != 3 || book.Cells[1].Source != "x <- 1\nx" || book.Cells[1].Outputs[0].Text != "ab\n" || !book.Cells[1].Executed || book.Cells[2].Executed {
		t.Fatal("cell sources, line breaks or counts lost")
	}
	for _, change := range []struct {
		i    int
		text string
	}{{1, "\u4f60\U0001f984 <- \"数据\"\nprint(42)\n"}, {0, "# Results"}, {2, "x\n"}, {1, ""}, {1, "x<-41L\nx+1L"}} {
		edit, after, err := book.Source(change.i, change.text)
		if err != nil {
			t.Fatal(err)
		}
		src = apply(t, src, edit)
		if !reflect.DeepEqual(after, must(t, src)) || after.Cells[change.i].Source != change.text || book.Cells[change.i].Source == change.text {
			t.Fatal("incremental update differs from saved notebook")
		}
		book = after
	}
	var imageData bytes.Buffer
	if err := png.Encode(&imageData, image.NewRGBA(image.Rect(0, 0, 5, 3))); err != nil {
		t.Fatal(err)
	}
	for _, entry := range []struct {
		i      int
		result Result
	}{
		{2, Result{Count: 1, Error: "object 'x' not found"}},
		{1, Result{Count: 2, Text: "[1] 42\n", Images: [][]byte{imageData.Bytes()}}},
	} {
		edits, err := book.Results(entry.i, &entry.result)
		if err != nil {
			t.Fatal(err)
		}
		src = apply(t, src, edits...)
		book = must(t, src)
	}
	if !strings.Contains(src, `"keep":9007199254740993`) || !strings.Contains(src, `"x":1.00`) || book.Cells[1].Count != 2 || book.Cells[2].Count != 1 || !book.Cells[2].Outputs[0].Error {
		t.Fatal("unknown properties, counts or error output lost")
	}
	data, err := book.Cells[1].Outputs[1].Image()
	if err != nil || data.Bounds() != image.Rect(0, 0, 5, 3) || book.Cells[1].Outputs[1].PNG != base64.StdEncoding.EncodeToString(imageData.Bytes()) {
		t.Fatal("PNG changed on save", err)
	}
	edits, err := book.Results(1, nil)
	if err != nil {
		t.Fatal(err)
	}
	book = must(t, apply(t, src, edits...))
	if book.Cells[1].Executed || len(book.Cells[1].Outputs) != 0 || !book.Cells[2].Executed {
		t.Fatal("clear affected the wrong outputs")
	}
}

func TestStructure(t *testing.T) {
	src := New()
	b := must(t, src)
	if len(b.Cells) != 1 || b.Cells[0].Kind != "code" || b.Cells[0].ID == "" {
		t.Fatal("new notebook lacks R code")
	}
	for _, item := range []struct {
		i    int
		kind string
	}{{0, "markdown"}, {2, "code"}, {1, "code"}} {
		edit, err := b.Insert(item.i, item.kind)
		if err != nil {
			t.Fatal(err)
		}
		src = apply(t, src, edit)
		b = must(t, src)
		if b.Cells[item.i].Kind != item.kind {
			t.Fatal("wrong insertion point")
		}
	}
	id := b.Cells[0].ID
	edits, err := b.Swap(0, src)
	if err != nil {
		t.Fatal(err)
	}
	src = apply(t, src, edits...)
	b = must(t, src)
	if b.Cells[1].ID != id || b.Cells[1].Kind != "markdown" {
		t.Fatal("cell identity lost")
	}
	for _, at := range []int{1, 2, 0, 0} {
		edit, err := b.Delete(at)
		if err != nil {
			t.Fatal(err)
		}
		src = apply(t, src, edit)
		b = must(t, src)
	}
	if len(b.Cells) != 0 {
		t.Fatal("empty notebook expected")
	}
	edit, err := b.Insert(0, "code")
	if err != nil || len(must(t, apply(t, src, edit)).Cells) != 1 {
		t.Fatal("unable to refill empty notebook")
	}
}

func TestRefuseAmbiguousInput(t *testing.T) {
	for _, tc := range []struct {
		from, to string
		err      error
	}{
		{`"language":"R"`, `"language":"python","name2":"ir"`, ErrKernel},
		{`"language":"R"`, `"language":"R","language":"R"`, ErrFormat},
		{`"keep":`, `"language_info":{"name":"python"},"keep":`, ErrKernel},
		{`"nbformat":4`, `"nbformat":3`, ErrFormat},
		{`"id":"r"`, `"id":"m"`, ErrFormat},
		{`"source":"x+1"`, `"source":"x","source":"x+1"`, ErrFormat},
		{`"source":"x+1"`, `"source":[null]`, ErrFormat},
		{`"source":"x+1"`, `"source":"x\u0000"`, ErrFormat},
		{`"x+1"`, `"` + strings.Repeat("a", MaxSource+1) + `"`, ErrLimit},
	} {
		if _, err := Parse(strings.Replace(testNotebook, tc.from, tc.to, 1)); !errors.Is(err, tc.err) {
			t.Errorf("%s: %v", tc.from, err)
		}
	}
	if _, err := Parse(testNotebook + "{}"); !errors.Is(err, ErrFormat) {
		t.Fatal("accepted trailing data")
	}
}

func TestPassiveDisplayOnly(t *testing.T) {
	raw := `"outputs":[{"output_type":"display_data","data":{"text/html":"<script>run()</script>","application/javascript":"run()"}},
	{"output_type":"display_data","data":{"image/svg+xml":"<svg/>","text/plain":"note"}},
	{"output_type":"display_data","data":{"image/png":"` + base64.StdEncoding.EncodeToString([]byte("not png")) + `"}}]`
	book := must(t, strings.Replace(testNotebook, `"outputs":[]`, raw, 1))
	items := book.Cells[2].Outputs
	if !items[0].Unsupported || items[0].Text != "" || items[0].PNG != "" || items[1].Text != "note" {
		t.Fatal("active content escaped")
	}
	if _, err := items[2].Image(); !errors.Is(err, ErrFormat) {
		t.Fatal("invalid PNG accepted")
	}
	if _, err := book.Results(0, &Result{Count: 1}); !errors.Is(err, ErrFormat) {
		t.Fatal("ran a Markdown cell")
	}
	if _, err := book.Results(1, &Result{Count: 1, Images: [][]byte{[]byte("bogus")}}); !errors.Is(err, ErrFormat) {
		t.Fatal("saved invalid image")
	}
}

func TestIncompleteImageAndSurrogateEscapes(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	header := buf.Bytes()[:33]
	if _, err := (Output{PNG: base64.StdEncoding.EncodeToString(header)}).Image(); !errors.Is(err, ErrFormat) {
		t.Fatal("accepted a header without pixel data")
	}
	b := must(t, New())
	if _, err := b.Results(0, &Result{Count: 1, Images: [][]byte{header}}); !errors.Is(err, ErrFormat) {
		t.Fatal("saved incomplete output")
	}
	for _, bad := range []string{`\ud800`, `\udFFF`, `\ud800\u000a`, `\udc00\ud800`} {
		if _, err := Parse(strings.Replace(testNotebook, "x+1", bad, 1)); !errors.Is(err, ErrFormat) {
			t.Fatal("altered a lone surrogate", bad)
		}
	}
	b = must(t, strings.Replace(testNotebook, "x+1", `\ufffd\\ud800\ud83d\ude03`, 1))
	if b.Cells[2].Source != "\uFFFD\\ud800😃" {
		t.Fatal("changed valid escapes")
	}
}

func TestBoundUntrustedOutputFragments(t *testing.T) {
	const start = `[{"output_type":"error","traceback":[`
	if _, err := readOutputs(start + strings.Repeat(`"",`, 65536) + `""]}]`); err != ErrLimit {
		t.Fatalf("too many traceback fragments: %v", err)
	}
	items, err := readOutputs(start + `"","a",""]}]`)
	if err != nil || len(items) != 1 || items[0].Text != "\na\n" {
		t.Fatalf("blank traceback lines: %#v, %v", items, err)
	}
	const rich = `[{"output_type":"display_data","data":{"text/plain":"x","text/plain":"y"}}]`
	if _, err := readOutputs(rich); err != ErrFormat {
		t.Fatalf("ambiguous output: %v", err)
	}
}

func TestInsertedCellKeepsMinorVersion(t *testing.T) {
	for minor := 0; minor <= 5; minor++ {
		src := `{"nbformat":4,"nbformat_minor":` + string(rune('0'+minor)) + `,"metadata":{"language_info":{"name":"R"}},"cells":[]}`
		book := must(t, src)
		for i, kind := range []string{"code", "markdown"} {
			edit, err := book.Insert(i, kind)
			if err != nil {
				t.Fatal(err)
			}
			src = apply(t, src, edit)
			book = must(t, src)
			if (book.Cells[i].ID != "") != (minor >= 5) || book.minor != minor {
				t.Fatalf("cell ID does not match 4.%d schema: %s", minor, src)
			}
		}
	}
}

func TestInteractiveOutputKeepsOnlyPassiveText(t *testing.T) {
	const notice = "R 交互组件"
	book := must(t, testNotebook)
	result := Result{Count: 5, Text: "done\n", DisplayText: notice}
	edits, err := book.Results(1, &result)
	if err != nil {
		t.Fatal(err)
	}
	encoded := apply(t, testNotebook, edits...)
	if !strings.Contains(encoded, "\"text/plain\"") || strings.Contains(encoded, "text/html") {
		t.Fatal("unexpected widget representation")
	}
	got := must(t, encoded).Cells[1]
	if got.Count != 5 || len(got.Outputs) != 2 || got.Outputs[0].Text != "done\n" || got.Outputs[1] != (Output{Text: notice}) {
		t.Fatalf("passive result: %#v", got.Outputs)
	}
	result.Text = strings.Repeat("v", MaxText)
	if _, err = book.Results(1, &result); !errors.Is(err, ErrLimit) {
		t.Fatalf("notice bypassed text budget: %v", err)
	}
}
