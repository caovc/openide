package datasession

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"os"
	"time"

	"github.com/caovc/openide/desktop/internal/documentio"
)

// R's save() accepts a binary connection but has no byte limit. A private
// loopback connection lets us enforce the limit while serializing without
// first producing an arbitrarily large file. Both peers must demonstrate
// knowledge of independent one-use values from the trusted Ark request.
func (c *Client) streamWorkspace(ctx context.Context, req Request) (Response, []byte, error) {
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		return Response{ErrorCode: "workspaceStream", Error: "Workspace transfer unavailable"}, nil, nil
	}
	defer listener.Close()
	req.WorkspacePort = listener.Addr().(*net.TCPAddr).Port
	req.WorkspacePeer = rand.Text()[:26]
	transfer, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	done := make(chan struct{})
	var data []byte
	var readErr error
	go func() {
		defer close(done)
		data, readErr = readWorkspaceStream(transfer, listener, req.WorkspaceID, req.WorkspacePeer)
	}()
	reply, err := c.Do(ctx, req)
	if err != nil || !reply.OK {
		cancel()
	}
	<-done
	if err != nil {
		return reply, nil, err
	}
	if errors.Is(readErr, documentio.ErrTooLarge) {
		failure, _ := workspaceFailure(readErr)
		return failure, nil, nil
	}
	if !reply.OK {
		return reply, nil, nil
	}
	if readErr != nil {
		return Response{ErrorCode: "workspaceStream", Error: "Workspace transfer failed"}, nil, nil
	}
	return reply, data, nil
}

func readWorkspaceStream(ctx context.Context, listener *net.TCPListener, id, peer string) ([]byte, error) {
	stop := context.AfterFunc(ctx, func() { _ = listener.Close() })
	conn, err := listener.AcceptTCP()
	stop()
	_ = listener.Close()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	cleanup := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer cleanup()
	var key [26]byte
	if _, err := io.ReadFull(conn, key[:]); err != nil || !bytes.Equal(key[:], []byte(id)) {
		return nil, os.ErrPermission
	}
	if _, err := io.WriteString(conn, peer); err != nil {
		return nil, err
	}
	var data bytes.Buffer
	// Buffer.ReadFrom grows before checking for EOF. At exactly 64 MiB it
	// would double the allocation just to discover the end of the image.
	data.Grow(32 << 10)
	n, err := io.Copy(struct{ io.Writer }{&data}, io.LimitReader(conn, WorkspaceLimit))
	if err != nil {
		return nil, err
	}
	if n == WorkspaceLimit {
		if m, err := io.ReadFull(conn, key[:1]); m != 0 {
			return nil, documentio.ErrTooLarge
		} else if !errors.Is(err, io.EOF) {
			return nil, err
		}
	}
	return data.Bytes(), nil
}
