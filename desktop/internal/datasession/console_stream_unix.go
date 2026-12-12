//go:build unix

package datasession

import "golang.org/x/sys/unix"

// A replacement FIFO must not keep the polling worker alive at shutdown.
const consoleReadFlags = unix.O_RDONLY | unix.O_NONBLOCK | unix.O_NOFOLLOW
