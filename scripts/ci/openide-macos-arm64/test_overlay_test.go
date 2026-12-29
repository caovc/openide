package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOverlayKeepsSelectedFilesAndHelpers(t *testing.T) {
	dir := t.TempDir()
	fixtures := map[string]string{
		"main.go":               "type App struct{}",
		"app_test.go":           "func (*App) Verify(){}",
		"preview_test.go":       "func TestPreview(t *testing.T) { use(sample(), group) }",
		"fixtures_test.go":      "func sample() *fixture {return new(fixture)}",
		"types_test.go":         "type fixture struct{}",
		"impl_test.go":          "func (*fixture) String() string {return text()}",
		"aliases_test.go":       "const group=1; func use(any, int){}",
		"text_darwin_test.go":   `func text() string {return "darwin"}`,
		"text_linux_test.go":    `func text() string {return "linux"}`,
		"side_effect_test.go":   `import _ "net/http/pprof"`,
		"init_test.go":          "func init(){register()}",
		"register_test.go":      "func register(){}",
		"root_test.go":          "func TestMain(m *testing.M){}",
		"cache_test.go":         "var cache=initCache()",
		"cache_init_test.go":    "func initCache()int{return 0}",
		"unused_test.go":        "func TestOther(t *testing.T){other()}",
		"unused_helper_test.go": "func other(){}",
	}
	for name, body := range fixtures {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("package workbench\n"+body+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	overlay, err := testOverlay(dir, []string{"TestPreview", "TestFromAnotherPackage"})
	if err != nil {
		t.Fatal(err)
	}
	if len(overlay) != 2 {
		t.Fatalf("unexpected omissions: %v", overlay)
	}
	for _, name := range []string{"unused_test.go", "unused_helper_test.go"} {
		if replacement, ok := overlay[filepath.Join(dir, name)]; !ok || replacement != "" {
			t.Fatalf("expected omission: %v", overlay)
		}
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestOverlayReportsBrokenSources(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "broken_test.go"), []byte("package workbench\nfunc TestIncomplete("), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := testOverlay(dir, []string{"TestPreview"}); err == nil {
		t.Fatal("cannot infer dependencies of a malformed file")
	}
}
