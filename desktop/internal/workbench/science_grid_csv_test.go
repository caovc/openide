package workbench

import (
	"encoding/csv"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/datasession"
)

// Compare both the full output and every byte cut with the standard CSV
// writer. Splitting an escaped quote or the last rune must not change the
// preview's leading field separator or quotation marks.
func TestScienceGridCSVCompatibility(t *testing.T) {
	values := []string{"", "0", "1.2", "plain", "净额", "a,\"b\"", "a\tb", "a\rb", "a\nb", "\\.", "  ", " x",
		"\u00a0text", "\u2003", "🙂", "=sum(B1:B2)", "  @a", "-0.1", " +1e4", "+Inf", "-1+1", "\t=3", "-cmd()", "@\"a\""}
	// Test both sides of the short-field scan with a special last byte.
	for _, n := range []int{31, 32, 33} {
		for _, end := range []byte{',', '\t', '\r', '\n', '"', 'z'} {
			values = append(values, strings.Repeat("a", n-1)+string(end))
		}
	}
	for _, delimiter := range []rune{',', '\t'} {
		for _, value := range values {
			for _, safe := range []bool{false, true} {
				field := value
				if safe {
					text := strings.TrimLeft(value, " ")
					if text != "" && strings.ContainsRune("=+-@\t\r\n", rune(text[0])) {
						if _, err := strconv.ParseFloat(text, 64); err != nil || text[0] != '+' && text[0] != '-' {
							field = "'" + value
						}
					}
				}
				var buf strings.Builder
				reference := csv.NewWriter(&buf)
				reference.Comma = delimiter
				if err := reference.Write([]string{field, "end"}); err != nil {
					t.Fatal(err)
				}
				reference.Flush()
				if err := reference.Error(); err != nil {
					t.Fatal(err)
				}
				want := buf.String()
				for limit := 0; limit <= len(want)+1; limit++ {
					w, err := newGridCSVText(delimiter, limit)
					if err != nil {
						t.Fatal(err)
					}
					w.record([]string{value, "end"}, nil, safe)
					prefix := want
					if limit > 0 && limit < len(want) {
						prefix = want[:limit]
					}
					if got := w.output.String(); got != prefix {
						t.Fatalf("%q delimiter %q safe %v limit %d: %q, want %q", value, delimiter, safe, limit, got, prefix)
					}
				}
			}
		}
	}
}

func gridExportLongCellSelection(value string) *gridSelection {
	empty := ""
	return &gridSelection{
		page: &datasession.Table{
			Columns: []datasession.Column{{Name: "id"}, {Name: "text"}, {Name: "empty"}},
			Rows:    [][]*string{{nil, &value, &empty}},
		},
		rows: []int{0}, distinguishEmpty: true,
	}
}

func gridCSVPreview(t *testing.T, s *gridSelection, delimiter rune, headers, safe bool) (string, bool) {
	t.Helper()
	var plan gridExportPlan
	plan.sample(s, delimiter, headers, safe)
	if plan.block != gridExportReady {
		t.Fatalf("unexpected preview block: %v", plan.block)
	}
	return plan.preview, plan.previewCut
}

func TestScienceGridCSVPreviewLongField(t *testing.T) {
	for _, value := range []string{
		"=" + strings.Repeat("中文", 3000),
		strings.Repeat("a", gridExportPreviewBytes*2) + ",",
		strings.Repeat("e\"", gridExportPreviewBytes),
		"-" + strings.Repeat("x+y", gridExportPreviewBytes) + "()",
		strings.Repeat("a", gridExportPreviewBytes-4),
		strings.Repeat("b", gridExportPreviewBytes-3),
	} {
		for _, delim := range []rune{',', '\t'} {
			s := gridExportLongCellSelection(value)
			all, err := s.encode(t.Context(), delim, true, true)
			if err != nil {
				t.Fatal(err)
			}
			want, cut := trimExportPreview(all)
			got, truncated := gridCSVPreview(t, s, delim, true, true)
			if got != want || truncated != cut || !utf8.ValidString(got) || len(got) > gridExportPreviewBytes {
				t.Fatalf("got %d bytes, cut %v; wanted %d bytes, cut %v", len(got), truncated, len(want), cut)
			}
			if !strings.HasSuffix(all, string(delim)+"\"\"\n") {
				t.Fatal("lost explicit empty string after a long field")
			}
		}
	}
}

func TestScienceGridCSVProtectLongSignedText(t *testing.T) {
	for _, value := range []string{"+abc" + strings.Repeat("x", 1<<20), "-" + strings.Repeat("0", 8192) + "1"} {
		s := gridExportLongCellSelection(value)
		got, cut := gridCSVPreview(t, s, ',', false, true)
		if !strings.HasPrefix(got, ",'"+value[:3]) || !cut {
			t.Fatal("long signed text was not protected")
		}
		raw, _ := gridCSVPreview(t, s, ',', false, false)
		if !strings.HasPrefix(raw, ","+value[:3]) {
			t.Fatal("raw export changed a signed text cell")
		}
	}
}

func BenchmarkScienceGridExportPreviewLongCell(b *testing.B) {
	for _, tc := range []struct{ name, value string }{
		{"formula", "=" + strings.Repeat("a", 4<<20)},
		{"signed", "+abc" + strings.Repeat("a", 4<<20)},
		{"quotes", strings.Repeat("a\"\n", 1<<20)},
		{"multibyte", strings.Repeat("测", 1<<20)},
	} {
		b.Run(tc.name, func(b *testing.B) {
			s := gridExportLongCellSelection(tc.value)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				var plan gridExportPlan
				plan.sample(s, ',', true, true)
				if plan.block != gridExportReady || !plan.previewCut || len(plan.preview) > gridExportPreviewBytes {
					b.Fatal("unbounded preview")
				}
			}
		})
	}
}
