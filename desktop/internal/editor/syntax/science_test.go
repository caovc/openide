package syntax

import "testing"

// Highlighting must work when a project is untrusted or no interpreter
// or language server has been installed. Exercise the same token names the
// editor's theme consumes, including state across physical lines.
func TestScienceBundledHighlighting(t *testing.T) {
	registry := NewRegistry()
	for _, test := range []struct {
		paths            []string
		language, source string
		want             map[string]string
	}{
		{[]string{"sample.R", "sample.r", "script.Rscript", ".Rprofile", "Rprofile.site"}, "r",
			"# grouped means\nx <- function(y) {\n  if (TRUE) mean(12.5) else \"none\"\n}\n",
			map[string]string{"grouped": "comment.line", "function": "keyword", "if (": "keyword", "mean(": "function", "12.5": "number", "none": "string"}},
		{[]string{"example.sas", "STUDY.SAS"}, "sas",
			"/* variables\n age */\nDATA patients; flag = 15; title \"Visit &visit.\"; run;\n%let n=3;\nPROC print data=patients;\n  where height > 120;\nrun;",
			map[string]string{"age": "comment.block", "DATA": "keyword", "15": "number", "Visit": "string", "&visit.": "variable", "PROC print": "function", "where": "keyword", "120": "number"}},
		{[]string{"rows.sas"}, "sas",
			"data rows;\ndatalines;\n10 data run\n;\nrun;\n%* macro comment;",
			map[string]string{"10 data": "string", "run;": "keyword", "macro comment": "comment.line"}},
		{[]string{"names.sas"}, "sas",
			"data lines;\n set sashelp.class;\nrun;\nproc print data=work.cards;\nvar height;\nrun;",
			map[string]string{"set": "keyword", "proc print": "function", "var": "keyword"}},
		{[]string{"inline.sas"}, "sas",
			"data rows; input x; cards4;\n10 ; run\n;;;;\nquit;",
			map[string]string{"10 ;": "string", "quit;": "keyword"}},
		{[]string{"report.Rmd", "report.Rmarkdown", "report.qmd"}, "rmd",
			"# Title\n\n```{r}\nmean(12.3)\n```\n",
			map[string]string{"mean(": "function", "12.3": "number"}},
	} {
		for _, path := range test.paths {
			s := registry.SyntaxForPath(path)
			if s == nil || s.Language().ID != test.language {
				t.Errorf("no bundled %s grammar for %s", test.language, path)
				continue
			}
			for text, got := range tokenNames(t, s, test.source, test.want) {
				if got != test.want[text] {
					t.Errorf("%s token %q: got %q, want %q", path, text, got, test.want[text])
				}
			}
		}
	}
}
