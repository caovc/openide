package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/caovc/openide/integrations/r/rhome"
)

var macRHomes = rhome.MacDefaults()

func checkMacRHome(home string) error {
	// Ark reads base's DESCRIPTION to detect the R version before loading
	// libR. Homebrew also links the dylib in the outer Cellar prefix.
	for _, rel := range []string{"lib/libR.dylib", "library/base/DESCRIPTION"} {
		path := filepath.Join(home, rel)
		if info, err := os.Stat(path); err != nil {
			return err
		} else if !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a file", path)
		}
	}
	return nil
}

func findMacRHome(ctx context.Context, defaults []string) (string, error) {
	configured := os.Getenv("R_HOME")
	for home := range rhome.MacHomes(ctx, configured, defaults) {
		if err := checkMacRHome(home); err == nil {
			return home, nil
		} else if configured != "" {
			return "", fmt.Errorf("invalid R_HOME (check the output of R RHOME): %w", err)
		}
	}
	if configured != "" {
		return "", errors.New("R_HOME must point to an absolute R installation containing lib/libR.dylib. Check the output of R RHOME")
	}
	return "", errors.New("R installation with lib/libR.dylib and library/base/DESCRIPTION not found. Install R 4.2 or newer for this Mac or set R_HOME to the directory reported by R RHOME")
}

func macREnvironment(home string) []string {
	path := rhome.BinPath(home, os.Getenv("PATH"))
	return append(os.Environ(), "R_HOME="+home, "PATH="+path)
}
