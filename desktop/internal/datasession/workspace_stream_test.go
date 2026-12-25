package datasession

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/documentio"
)

func TestWorkspaceStream(t *testing.T) {
	const id = "i1234567890123456789012345"
	const peer = "p1234567890123456789012345"
	for _, phase := range []string{"cancel accept", "cancel key", "wrong key", "cancel data", "binary", "exact limit", "overflow"} {
		t.Run(phase, func(t *testing.T) {
			listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var data []byte
			var readErr error
			done := make(chan struct{})
			go func() {
				defer close(done)
				data, readErr = readWorkspaceStream(ctx, listener, id, peer)
			}()
			wait := func() {
				t.Helper()
				select {
				case <-done:
				case <-time.After(10 * time.Second):
					t.Fatal("workspace receiver still waiting")
				}
			}
			canceled := func() {
				t.Helper()
				cancel()
				wait()
				if readErr == nil || data != nil {
					t.Fatal("cancel returned partial data")
				}
			}
			if phase == "cancel accept" {
				canceled()
				return
			}
			conn, err := net.DialTimeout("tcp4", listener.Addr().String(), 5*time.Second)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if err := conn.SetDeadline(time.Now().Add(90 * time.Second)); err != nil {
				t.Fatal(err)
			}
			if phase == "cancel key" {
				if _, err = io.WriteString(conn, id[:6]); err != nil {
					t.Fatal(err)
				}
				canceled()
				return
			}
			key := id
			if phase == "wrong key" {
				key = strings.Repeat("x", len(id))
			}
			if _, err = io.WriteString(conn, key); err != nil {
				t.Fatal(err)
			}
			answer := make([]byte, len(peer))
			n, err := io.ReadFull(conn, answer)
			if phase == "wrong key" {
				wait()
				if n != 0 || err == nil || data != nil || !errors.Is(readErr, os.ErrPermission) {
					t.Fatalf("refused connection: %d %v %v", n, err, readErr)
				}
				return
			}
			if err != nil || string(answer) != peer {
				t.Fatalf("invalid receiver: %v", err)
			}
			image := []byte("RDX3\nX\n\xff\x00\x80")
			if _, err = conn.Write(image); err != nil {
				t.Fatal(err)
			}
			if phase == "cancel data" {
				canceled()
				return
			}
			if phase == "exact limit" || phase == "overflow" {
				left := WorkspaceLimit - len(image)
				if phase == "overflow" {
					left++
				}
				buf := bytes.Repeat([]byte{0x55}, 64<<10)
				for left > 0 {
					count, err := conn.Write(buf[:min(len(buf), left)])
					if err != nil {
						t.Fatal(err)
					}
					left -= count
				}
			}
			if err = conn.Close(); err != nil {
				t.Fatal(err)
			}
			wait()
			if phase == "overflow" {
				if !errors.Is(readErr, documentio.ErrTooLarge) || data != nil {
					t.Fatalf("overflow: %v (%d bytes)", readErr, len(data))
				}
				return
			}
			if cap(data) > WorkspaceLimit {
				t.Fatalf("bounded image holds %d bytes", cap(data))
			}
			if readErr != nil || !bytes.HasPrefix(data, image) {
				t.Fatalf("transfer: %v (%d bytes)", readErr, len(data))
			}
			if phase == "binary" && len(data) != len(image) || phase == "exact limit" && (len(data) != WorkspaceLimit || data[len(data)-1] != 0x55) {
				t.Fatalf("incorrect image length or tail: %d", len(data))
			}
		})
	}
}
