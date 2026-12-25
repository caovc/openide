//go:build darwin || linux

package workbench

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"golang.org/x/sys/unix"
)

// Exercise actual short writes without exhausting disk space or changing
// resource limits in the workbench test process. The child writes only to
// private temporary directories and restores its soft limit after each save.
func TestScienceGridExportFileLimit(t *testing.T) {
	const helper = "OPENIDE_TEST_GRID_FILE_LIMIT_CHILD"
	if os.Getenv(helper) != "1" {
		ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestScienceGridExportFileLimit$", "-test.count=1", "-test.timeout=20s")
		cmd.Env = append(os.Environ(), helper+"=1")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("file limit check failed: %v (%v): %s", err, ctx.Err(), output)
		}
		return
	}
	signal.Ignore(unix.SIGXFSZ)
	defer signal.Reset(unix.SIGXFSZ)
	var normal unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_FSIZE, &normal); err != nil {
		t.Fatal(err)
	}
	small := normal
	small.Cur = 1024
	request := datasession.Request{Op: "table", Name: "demo", Limit: 30, ColumnLimit: 4, StableOnly: true}
	source := gridExportFixture(request, 30)
	fetch := func(q datasession.Request) (*datasession.Table, error) { return gridExportFixture(q, 30), nil }
	for _, stage := range []string{"selection", "result-spool", "result-install"} {
		for _, existing := range []bool{false, true} {
			name := stage + "/new"
			if existing {
				name = stage + "/replace"
			}
			t.Run(name, func(t *testing.T) {
				dir := t.TempDir()
				t.Setenv("TMPDIR", dir)
				path := filepath.Join(dir, "visits.tsv")
				var before *string
				if existing {
					before = new("preserve")
					if err := os.WriteFile(path, []byte(*before), 0600); err != nil {
						t.Fatal(err)
					}
				}
				restrict := func() {
					t.Helper()
					if err := unix.Setrlimit(unix.RLIMIT_FSIZE, &small); err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() {
						if err := unix.Setrlimit(unix.RLIMIT_FSIZE, &normal); err != nil {
							t.Fatal(err)
						}
					})
				}
				var err error
				if stage == "selection" {
					s := gridSelection{page: &datasession.Table{
						Columns: []datasession.Column{{Name: "note", Type: "character"}},
						Rows:    [][]*string{{new(strings.Repeat("value", 1000))}},
					}, rows: []int{0}}
					restrict()
					err = s.save(t.Context(), path, '\t', true, true)
				} else {
					if stage == "result-spool" {
						restrict()
					}
					err = exportScienceResult(t.Context(), path, source, request, '\t', true, true, false, fetch, func(done, total int) {
						if stage == "result-install" && done == total {
							restrict()
						}
					})
				}
				if !errors.Is(err, unix.EFBIG) && !errors.Is(err, io.ErrShortWrite) {
					t.Fatalf("expected an actual file size error, got %v", err)
				}
				checkGridSaveUnchanged(t, path, before)
			})
		}
	}
}
