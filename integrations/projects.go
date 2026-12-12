package integrations

import (
	"path/filepath"
	"strings"
)

// ProjectFolder classifies an existing regular file passed to an Open action.
// The caller opens the folder through the normal project trust flow.
func ProjectFolder(path string) (string, bool) {
	if strings.EqualFold(filepath.Ext(path), ".Rproj") {
		return filepath.Dir(path), true
	}
	return "", false
}
