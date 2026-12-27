// openide-ark-lsp exposes Posit Ark's console, language server and debugger over stdio.
package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"

	"github.com/go-zeromq/zmq4"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil && ctx.Err() == nil {
		fmt.Fprintln(os.Stderr, "R (Posit Ark):", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	ark := filepath.Join(filepath.Dir(executable), "ark")
	if runtime.GOOS == "windows" {
		ark += ".exe"
	}
	debug := len(os.Args) == 3 && os.Args[1] == "--dap"
	console := len(os.Args) == 3 && os.Args[1] == "--session"
	if !debug && !console && len(os.Args) != 2 {
		return errors.New("expected [--dap] workspace-state-directory, --session private-directory or --version")
	}
	if os.Args[1] == "--version" {
		cmd := exec.CommandContext(ctx, ark, "--version")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		return cmd.Run()
	}
	state := os.Args[len(os.Args)-1]
	if !filepath.IsAbs(state) {
		return errors.New("workspace state directory must be absolute")
	}
	if console {
		if err := checkConsoleDirectory(state); err != nil {
			return err
		}
	} else if dir := os.Getenv("OPENIDE_ARK_ATTACH"); !debug && dir != "" {
		return attachConsole(ctx, dir)
	} else if err := os.MkdirAll(state, 0700); err != nil {
		return err
	}
	env := os.Environ()
	if runtime.GOOS == "darwin" {
		home, err := findMacRHome(ctx, macRHomes)
		if err != nil {
			return err
		}
		env = macREnvironment(home)
	}
	lifetime, cancel := context.WithCancel(ctx)
	defer cancel()
	boot, stop := context.WithTimeout(lifetime, 20*time.Second)
	defer stop()
	registration := zmq4.NewRep(boot)
	closeRegistration := sync.OnceFunc(func() { _ = registration.Close() })
	defer closeRegistration()
	if err := registration.Listen("tcp://127.0.0.1:0"); err != nil {
		return err
	}
	s := session{id: rand.Text(), key: []byte(rand.Text())}
	file, err := s.connectionFile(state, registration.Addr().(*net.TCPAddr).Port)
	if err != nil {
		return err
	}
	defer os.Remove(file)
	// Ark exposes signed debug_request messages only in notebook mode.
	// --interactive keeps console input semantics in both modes. An
	// explicitly shared debugger borrows the existing console kernel.
	mode := "console"
	if debug || console {
		mode = "notebook"
	}
	cmd := exec.Command(ark, "--connection_file", file, "--session-mode", mode,
		"--default-repos", "none", "--", "--interactive", "--vanilla")
	cmd.Env = kernelEnvironment(env, state, console)
	var passwordTag string
	if console {
		// Distinguish this session's askpass wrapper from a plain readline
		// prompt. The tag is independent of all protocol credentials.
		passwordTag = rand.Text()
		cmd.Env = append(cmd.Env, "OPENIDE_ARK_PASSWORD_TOKEN="+passwordTag)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("cannot start the bundled Ark executable. Check its permissions and CPU architecture: %w", err)
	}
	done := make(chan int, 1)
	go func() {
		_ = cmd.Wait()
		done <- cmd.ProcessState.ExitCode()
		close(done)
		cancel()
	}()
	var p ports
	defer func() { s.shutdown(p.Control, cmd.Process, done) }()
	p, err = s.register(registration)
	if err != nil {
		if lifetime.Err() != nil {
			return errors.New("Ark stopped during startup. Check that R_HOME contains a shared R library for the same CPU architecture as Ark")
		}
		return fmt.Errorf("registering Ark: %w", err)
	}
	_ = os.Remove(file)
	if debug {
		return s.debug(ctx, boot, p, done, os.Stdin, os.Stdout, false, cmd.Process)
	}
	if console {
		// The registration reply is queued asynchronously. Keep its socket
		// alive through the first successful kernel exchange.
		return s.console(lifetime, boot, p, state, passwordTag, cmd.Process)
	}
	conn, err := s.connect(boot, p, false)
	if err != nil {
		return fmt.Errorf("opening Ark language service: %w", err)
	}
	closeRegistration()
	stop()
	defer conn.Close()
	return forward(lifetime, conn)
}

// JEP 66 lets the kernel bind its own ephemeral ports, avoiding races between
// multiple editor workspaces. The temporary file contains a per-launch key.
func (s session) connectionFile(dir string, port int) (string, error) {
	f, err := os.CreateTemp(dir, "ark-*.json")
	if err != nil {
		return "", err
	}
	err = json.NewEncoder(f).Encode(map[string]any{
		"transport": "tcp", "ip": "127.0.0.1", "registration_port": port,
		"signature_scheme": "hmac-sha256", "key": string(s.key),
	})
	err = errors.Join(err, f.Close())
	if err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

func (s session) shutdown(port uint16, process *os.Process, done <-chan int) {
	select {
	case <-done:
		return
	default:
	}
	if port != 0 {
		shutdown, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		control := zmq4.NewDealer(shutdown, zmq4.WithDialerMaxRetries(0))
		defer control.Close()
		if control.Dial(endpoint(port)) == nil && s.send(control, "shutdown_request", nil, map[string]bool{"restart": false}) == nil {
			select {
			case <-done:
				return
			case <-shutdown.Done():
			}
		}
	}
	_ = process.Kill()
	<-done
}

func forward(ctx context.Context, conn net.Conn) error {
	var signatures signatureTransport
	ended := make(chan error, 2)
	go func() { ended <- signatures.copyFrames(conn, os.Stdin, true) }()
	go func() { ended <- signatures.copyFrames(os.Stdout, conn, false) }()
	select {
	case <-ctx.Done():
		return errors.New("Ark stopped")
	case err := <-ended:
		return err
	}
}
