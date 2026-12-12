package integrations

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAnalysisProfile(t *testing.T) {
	root := t.TempDir()
	if AnalysisProfile(root) != nil {
		t.Fatal("ordinary directory activated a layout")
	}
	if err := os.Mkdir(filepath.Join(root, "directory.Rproj"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		want *Provider
	}{
		{"Z.Sas", &SAS}, {"study.rScript", &R}, {"data.Rproj", &R},
	} {
		if err := os.WriteFile(filepath.Join(root, tc.name), []byte("do not evaluate"), 0600); err != nil {
			t.Fatal(err)
		}
		if got := AnalysisProfile(root); got != tc.want {
			t.Fatalf("%s did not select %s", tc.name, tc.want.Name)
		}
	}
}
