package workbench

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/documentio"
)

// Inject a concurrent edit or cancellation at a synchronous save checkpoint.
// This avoids sleeps and scheduling races with a background file writer.
type gridSaveCheckpoint struct {
	context.Context
	check func()
}

func (c gridSaveCheckpoint) Err() error {
	c.check()
	return c.Context.Err()
}

func checkGridSaveUnchanged(t *testing.T, path string, original *string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if original == nil {
		if len(entries) != 0 {
			t.Fatalf("failed save published a file or left staging data: %v", entries)
		}
		return
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != *original || len(entries) != 1 {
		t.Fatalf("failed save changed the target or left staging data: %v %q %v", entries, got, err)
	}
}

func TestScienceGridSelectionCancelBeforeInstall(t *testing.T) {
	testGridSelectionSave(t, func(t *testing.T, s *gridSelection, path string, before *string) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		// Watch the isolated directory for the checkpoint between syncing
		// the nonempty staged file and installing it at the target path.
		staged := gridSaveCheckpoint{ctx, func() {
			entries, err := os.ReadDir(filepath.Dir(path))
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				if e.Name() != filepath.Base(path) {
					info, err := e.Info()
					if err != nil {
						t.Fatal(err)
					}
					if info.Size() > 0 {
						cancel()
					}
				}
			}
		}}
		if err := s.save(staged, path, ',', true, true); !errors.Is(err, context.Canceled) {
			t.Fatalf("late cancellation did not reach the guarded install: %v", err)
		}
		checkGridSaveUnchanged(t, path, before)
	})
}

func TestScienceGridSelectionConflictWhileEncoding(t *testing.T) {
	testGridSelectionSave(t, func(t *testing.T, s *gridSelection, path string, _ *string) {
		const edit = "external" // Same length as "original".
		checks := 0
		editing := gridSaveCheckpoint{t.Context(), func() {
			checks++
			// Save checks cancellation before reading the destination and
			// again while encoding its first row, after observing the baseline.
			if checks == 2 {
				if err := os.WriteFile(path, []byte(edit), 0600); err != nil {
					t.Fatal(err)
				}
			}
		}}
		if err := s.save(editing, path, ',', true, true); !errors.Is(err, documentio.ErrConflict) {
			t.Fatalf("save did not detect the concurrent edit: %v", err)
		}
		checkGridSaveUnchanged(t, path, new(edit))
	})
}

func testGridSelectionSave(t *testing.T, test func(*testing.T, *gridSelection, string, *string)) {
	t.Helper()
	s := gridSelection{page: &datasession.Table{
		Columns: []datasession.Column{{Name: "note", Type: "character"}},
		Rows:    [][]*string{{new("replacement")}},
	}, rows: []int{0}}
	for _, tc := range []struct {
		name   string
		before *string
	}{{"new", nil}, {"empty", new("")}, {"existing", new("original")}} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "visits.csv")
			if tc.before != nil {
				if err := os.WriteFile(path, []byte(*tc.before), 0600); err != nil {
					t.Fatal(err)
				}
			}
			test(t, &s, path, tc.before)
		})
	}
}
