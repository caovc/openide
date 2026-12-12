package integrations

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const projectExtension = ".rproj"

// TextExtensions lists documents OpenIDE can open without a running session.
// Viva uses one package manifest for all targets. SAS scripts are text files
// even where the Windows-only SAS session is unavailable.
func TextExtensions() []string {
	return slices.Concat(R.Extensions, SAS.Extensions, []string{projectExtension})
}

// ProjectFolder classifies an existing regular file passed to an Open action.
// The caller opens the folder through the normal project trust flow.
func ProjectFolder(path string) (string, bool) {
	if strings.EqualFold(filepath.Ext(path), projectExtension) {
		return filepath.Dir(path), true
	}
	return "", false
}

// AnalysisFolder inspects only the top-level names. No project code or
// startup profiles are evaluated to select the initial tool windows.
func AnalysisFolder(path string) bool {
	dir, err := os.Open(path)
	if err != nil {
		return false
	}
	defer dir.Close()
	for {
		entries, err := dir.ReadDir(128)
		for _, entry := range entries {
			if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
				continue
			}
			name := entry.Name()
			if _, descriptor := ProjectFolder(name); descriptor || ForSource(name) != nil || name == "renv.lock" {
				return true
			}
		}
		if err != nil {
			return false
		}
	}
}
