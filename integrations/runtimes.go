// Package integrations describes the session providers shipped with OpenIDE.
// Language servers and code agents are separately reviewed Lithe plugins.
package integrations

import (
	_ "embed"
	"path/filepath"
	"runtime"
	"strings"
)

//go:embed r/session/session.R
var rService string

// Provider is a process that implements the session protocol. Script is copied
// into private, writable storage only when the user starts the session.
type Provider struct {
	Name, Executable, Script, ScriptName string
	DebugAdapterID                       string
	Arguments                            []string
	Extensions                           []string
	Framed, Packages, Help, Widgets      bool
}

var R = Provider{
	Name: "R", DebugAdapterID: "r", Executable: "Rscript", Arguments: []string{"--vanilla"},
	Extensions: []string{".r", ".rscript"},
	Framed:     true, Script: rService, ScriptName: "session.R", Packages: true, Help: true, Widgets: true,
}

var SAS = Provider{
	Name: "SAS", Executable: "OpenIDE.Sas.exe", Arguments: []string{"--session"}, Extensions: []string{".sas"},
}

func Providers() []*Provider {
	if runtime.GOOS == "windows" {
		return []*Provider{&R, &SAS}
	}
	return []*Provider{&R}
}

func ForSource(path string) *Provider {
	ext := strings.ToLower(filepath.Ext(path))
	for _, provider := range Providers() {
		for _, suffix := range provider.Extensions {
			if ext == suffix {
				return provider
			}
		}
	}
	return nil
}
