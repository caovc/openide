package documentio

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

type cancelAfterWriting struct {
	Bytes
	cancel context.CancelFunc
}

func (s cancelAfterWriting) WriteTo(w io.Writer) (int64, error) {
	n, err := s.Bytes.WriteTo(w)
	s.cancel()
	return n, err
}

func TestAtomicTextCancellationBeforeInstall(t *testing.T) {
	for _, existing := range []bool{false, true} {
		dir := t.TempDir()
		path := filepath.Join(dir, "result.csv")
		var expected Baseline
		if existing {
			if err := os.WriteFile(path, []byte("preserve"), 0600); err != nil {
				t.Fatal(err)
			}
			expected = Bytes("preserve")
		}
		ctx, cancel := context.WithCancel(t.Context())
		data := cancelAfterWriting{Bytes("replacement"), cancel}
		err := WriteAtomicText(ctx, path, data, expected, 1024)
		cancel()
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled after staging, got %v", err)
		}
		names, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if existing {
			b, err := os.ReadFile(path)
			if len(names) != 1 || string(b) != "preserve" || err != nil {
				t.Fatalf("existing target changed: %q %v", b, err)
			}
		} else if len(names) != 0 {
			t.Fatalf("cancelled write left files: %v", names)
		}
	}
}
