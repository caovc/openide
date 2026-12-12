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

// AnalysisFolder reports whether a folder contains an analysis project.
func AnalysisFolder(path string) bool {
	return AnalysisProfile(path) != nil
}

// AnalysisProfile looks only at local top-level names, even in safe mode.
// Prefer R in mixed projects regardless of directory enumeration order.
// SAS layouts are available for source editing on every host. Providers()
// remains the authority for actually launching a session.
func AnalysisProfile(path string) *Provider {
	dir, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer dir.Close()
	var profile *Provider
	for {
		entries, err := dir.ReadDir(128)
		for _, entry := range entries {
			if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
				continue
			}
			name := entry.Name()
			if _, descriptor := ProjectFolder(name); descriptor || name == "renv.lock" {
				return &R
			}
			ext := strings.ToLower(filepath.Ext(name))
			if slices.Contains(R.Extensions, ext) {
				return &R
			}
			if slices.Contains(SAS.Extensions, ext) {
				profile = &SAS
			}
		}
		if err != nil {
			return profile
		}
	}
}
