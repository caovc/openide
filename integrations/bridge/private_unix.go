//go:build !windows

package bridge

import (
	"os"
	"syscall"
)

func makeDir(path string) error { return os.Mkdir(path, 0700) }

func private(_ string, info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Geteuid() && info.Mode().Perm()&0077 == 0
}
