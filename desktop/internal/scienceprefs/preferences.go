// Package scienceprefs defines host preferences shared by the analysis
// settings and local interpreter launchers.
package scienceprefs

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Preferences leaves discovery and the default console behavior enabled
// when an older settings file contains no analysis preferences.
type Preferences struct {
	Rscript                    string `json:"rscript,omitempty"`
	AirExecutable              string `json:"airExecutable,omitempty"`
	CRANMirror                 string `json:"cranMirror,omitempty"`
	RRepositories              string `json:"rRepositories,omitempty"`
	SASExecutable              string `json:"sasExecutable,omitempty"`
	DisableRAutoStart          bool   `json:"disableRAutoStart,omitempty"`
	DisableRConsoleSuggestions bool   `json:"disableRConsoleSuggestions,omitempty"`
	KeepSASConsole             bool   `json:"keepSASConsole,omitempty"`
}

// ValidateExecutable checks a user-selected file without running it. Empty
// means automatic discovery. Run off the UI thread, including at launch.
func ValidateExecutable(path string) error {
	if path == "" {
		return nil
	}
	if !filepath.IsAbs(path) || runtime.GOOS == "windows" && !strings.EqualFold(filepath.Ext(path), ".exe") {
		return os.ErrInvalid
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return os.ErrInvalid
	}
	// An absolute path makes LookPath check execution permission on that
	// file only, including effective user access and noexec mounts on Unix.
	if runtime.GOOS != "windows" {
		_, err = exec.LookPath(path)
	}
	return err
}
