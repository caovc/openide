//go:build linux && cgo

package core

import (
	"os"
	"os/signal"
	"syscall"
)

func init() {
	// Core's native workers can write to a language server after it exits.
	// On a foreign thread Go may re-raise SIGPIPE and kill the host before
	// Rust can handle EPIPE. Notify catches it without blocking or ignoring
	// the signal across exec. The process-lifetime subscription needs no
	// reader: os/signal drops further notifications when the buffer is full.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
}
