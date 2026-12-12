package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/caovc/openide/integrations/r/rhome"
)

var macRHomes = rhome.MacDefaults()

func hasMacRLibrary(home string) bool {
	lib, err := os.Stat(filepath.Join(home, "lib", "libR.dylib"))
	return err == nil && lib.Mode().IsRegular()
}

func findMacRHome(ctx context.Context, defaults []string) (string, error) {
	configured := os.Getenv("R_HOME")
	for home := range rhome.MacHomes(ctx, configured, defaults) {
		if hasMacRLibrary(home) {
			return home, nil
		}
	}
	if configured != "" {
		return "", errors.New("R_HOME must point to an absolute R installation containing lib/libR.dylib. Check the output of R RHOME")
	}
	return "", errors.New("R shared library not found. Install R 4.2 or newer for this Mac or set R_HOME to the directory reported by R RHOME")
}

func macREnvironment(home string) []string {
	path := rhome.BinPath(home, os.Getenv("PATH"))
	return append(os.Environ(), "R_HOME="+home, "PATH="+path)
}
