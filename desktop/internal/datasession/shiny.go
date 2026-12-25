package datasession

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const shinyOpts = ", launch.browser = FALSE, quiet = FALSE)"

// ShinyCommand builds the reproducible command kept in the console history.
// Its caller has already checked the saved project entry point.
func ShinyCommand(target string, pair bool) string {
	arg := strconv.Quote(filepath.ToSlash(target))
	if pair {
		// A string alone misidentifies a directory ending in .R.
		arg = "shiny::shinyAppDir(" + arg + ")"
	}
	return "shiny::runApp(" + arg + ", host = \"127.0.0.1\", port = NULL" + shinyOpts
}

// DoShiny is the user-initiated launch in the viewer. A regular execute
// request can never publish an endpoint, regardless of what its code prints.
func (c *Client) DoShiny(ctx context.Context, req Request, started, output func(string), input func(*InputRequest), publish func(string)) (Response, error) {
	if c.ark == nil || req.interrupt == nil || req.interrupt.client != c || req.Op != "execute" || !req.MergeConsole ||
		req.AgentCall != "" || publish == nil || output == nil || !strings.HasPrefix(req.Code, "shiny::runApp(") || !strings.HasSuffix(req.Code, shinyOpts) {
		return Response{ErrorCode: "shinyNeedsArk"}, nil
	}
	return c.doInteractive(ctx, req, started, output, input, publish)
}

type shinyReceipt struct {
	root    *os.Root
	name    string
	publish func(string)
}

// runApp calls launch.browser with the bound listener's URL. Write an
// exclusive one-use receipt inside the private Ark directory, independent
// of locale, console truncation and any text printed by the application.
func prepareShinyReceipt(dir string, id int, publish func(string)) (*shinyReceipt, error) {
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return nil, errors.New("invalid Shiny session directory")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	if opened, err := root.Stat("."); err != nil || !os.SameFile(info, opened) {
		root.Close()
		return nil, errors.New("replaced Shiny session directory")
	}
	name := "shiny-" + strconv.Itoa(id) + "-" + rand.Text()
	if _, err := root.Lstat(name); !os.IsNotExist(err) {
		root.Close()
		return nil, errors.New("Shiny receipt already exists")
	}
	return &shinyReceipt{root: root, name: name, publish: publish}, nil
}

func (s *shinyReceipt) launch(code string) string {
	file := strconv.Quote(filepath.ToSlash(filepath.Join(s.root.Name(), s.name)))
	return strings.TrimSuffix(code, shinyOpts) + ", launch.browser = function(url) {" +
		"f <- base::file(" + file + ", 'wxb'); base::on.exit(base::close(f)); " +
		"base::writeBin(base::charToRaw(base::paste0(url, '\\n')), f)" +
		"}, quiet = FALSE)"
}

func (s *shinyReceipt) close() {
	// The app may have exited or been interrupted before it bound a port.
	if st, err := s.root.Lstat(s.name); err == nil && st.Mode().IsRegular() {
		_ = s.root.Remove(s.name)
	}
	_ = s.root.Close()
}

func (s *shinyReceipt) address() string {
	file, info := consoleFile(s.root, s.name, 0)
	if file == nil {
		return ""
	}
	defer file.Close()
	var b [64]byte
	if info.Size() > int64(len(b)) {
		return ""
	}
	raw := b[:info.Size()]
	if _, err := file.ReadAt(raw, 0); err != nil {
		return ""
	}
	line, ok := strings.CutSuffix(string(raw), "\n")
	if !ok {
		return ""
	}
	const prefix = "http://127.0.0.1:"
	port, ok := strings.CutPrefix(strings.TrimSuffix(line, "/"), prefix)
	if !ok {
		return ""
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n < 1024 || strconv.FormatUint(n, 10) != port {
		return ""
	}
	return prefix + port + "/"
}
