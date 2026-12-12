//go:build linux && cgo

package core

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core/testdata/signalprobe"
)

func TestLinuxCoreBrokenPipe(t *testing.T) {
	const marker = "OPENIDE_TEST_NATIVE_PIPE"
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if os.Getenv(marker) != "1" {
		// A failing probe kills its entire process. Run it after exec so the
		// child starts with the default disposition even under a test runner.
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestLinuxCoreBrokenPipe$")
		cmd.Env = append(os.Environ(), marker+"=1")
		cmd.WaitDelay = time.Second
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("native pipe probe: %v\n%s", err, output)
		}
		return
	}

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	// Repeat in this process after the one-slot signal buffer fills.
	for i := range 3 {
		if got := signalprobe.Write(writer.Fd()); got != int(syscall.EPIPE) {
			t.Fatalf("native write %d errno = %d, want EPIPE", i+1, got)
		}
	}

	// Commands launched by the IDE must still receive SIGPIPE. If the guard
	// ignored or blocked it across exec, the shell would reach exit 97.
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", "kill -s PIPE $$; exit 97")
	err = cmd.Run()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.Sys().(syscall.WaitStatus).Signal() != syscall.SIGPIPE {
		t.Fatalf("child signal disposition: %v, want SIGPIPE", err)
	}
}
