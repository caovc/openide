package integrations

import (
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
