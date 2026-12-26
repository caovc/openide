package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/go-zeromq/zmq4"
)

const consoleConnection = "ark-console.json"

func kernelEnvironment(env []string, dir string, console bool) []string {
	filtered := make([]string, 0, len(env)+2)
	for _, kv := range env {
		key, _, _ := strings.Cut(kv, "=")
		switch strings.ToUpper(key) {
		case "OPENIDE_REPLY_PREFIX", "OPENIDE_ARK_ATTACH", "OPENIDE_ARK_SESSION_DIR", "OPENIDE_ARK_PASSWORD_TOKEN", "OPENIDE_ARK_EXCEPTION_INFO":
			continue
		}
		filtered = append(filtered, kv)
	}
	if console {
		filtered = append(filtered, "OPENIDE_ARK_SESSION_DIR="+dir)
	}
	return append(filtered, "RUST_LOG=error")
}

func checkConsoleDirectory(dir string) error {
	info, err := os.Lstat(dir)
	if err != nil || !filepath.IsAbs(dir) || !info.IsDir() || runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		return errors.New("Ark requires a private absolute session directory")
	}
	return nil
}

func readConsoleFile(path string, limit int64, private bool) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit || private && runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("invalid Ark session file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if opened, err := f.Stat(); err != nil || !os.SameFile(info, opened) {
		return nil, errors.New("Ark session file changed")
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, errors.New("could not read bounded Ark session file")
	}
	return data, nil
}

// Only the console owns the kernel. An attached language service needs its
// per-launch key and loopback ports, never the desktop's reply marker.
type consoleAccess struct {
	ports
	Key string `json:"key"`
}

func (s session) publishConsole(dir string, p ports) error {
	f, err := os.CreateTemp(dir, ".ark-console-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(consoleAccess{ports: p, Key: string(s.key)})
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, consoleConnection))
}

func attachConsole(ctx context.Context, dir string) error {
	if err := checkConsoleDirectory(dir); err != nil {
		return err
	}
	data, err := readConsoleFile(filepath.Join(dir, consoleConnection), 4096, true)
	if err != nil {
		return err
	}
	var c consoleAccess
	if json.Unmarshal(data, &c) != nil || c.Shell == 0 || c.IOPub == 0 || c.Control == 0 || len(c.Key) < 26 {
		return errors.New("invalid Ark console connection")
	}
	boot, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	s := session{id: rand.Text(), key: []byte(c.Key)}
	conn, err := s.connect(boot, c.ports, true)
	if err != nil {
		return err
	}
	defer conn.Close()
	return forward(ctx, conn)
}

// JEP 65 only welcomes the first subscription to a topic. A second client
// confirms its subscription with a harmless signed comm_info_request. Its
// status may be lost while the subscription propagates, so retry until boot
// expires. No R expression or document is sent here.
func (s session) subscribeConsole(ctx context.Context, events, shell zmq4.Socket, port uint16) error {
	if err := events.Dial(endpoint(port)); err != nil {
		return err
	}
	if err := events.SetOption(zmq4.OptionSubscribe, ""); err != nil {
		return err
	}
	id := rand.Text()
	ready := make(chan error, 1)
	go func() {
		for {
			m, err := s.receive(events)
			if err != nil || (m.Kind == "status" && m.parentID() == id) {
				ready <- err
				return
			}
		}
	}()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		if err := s.sendID(shell, id, "comm_info_request", nil, struct{}{}); err != nil {
			return err
		}
		select {
		case err := <-ready:
			return err
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
