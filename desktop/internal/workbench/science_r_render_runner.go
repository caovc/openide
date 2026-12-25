package workbench

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/caovc/openide/desktop/internal/buildprocess"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/documentio"
	"github.com/caovc/openide/desktop/internal/editor/rope"
	"github.com/caovc/openide/desktop/internal/processledger"
	"github.com/caovc/openide/desktop/internal/toolchain"
)

// Render a saved source copy. The original directory supplies data and
// images to the document, never a destination for the IDE's generated files.
type scienceRRenderRequest struct {
	root, relative, engine, launcher, artifacts string
	snapshot                                    rope.Rope
	allowed                                     func() bool
}

type scienceRRenderResult struct {
	path   string
	digest [sha256.Size]byte
	log    string
}

var (
	errRRenderChanged = errors.New("R document changed")
	errRRenderTool    = errors.New("R document tool unavailable")
	errRRenderOutput  = errors.New("missing or invalid HTML preview")
)

const rRenderScript = `src <- commandArgs(trailingOnly = TRUE)[[1L]]
resources <- paste(".", src, sep = .Platform$path.sep)
rmarkdown::render("source.Rmd", output_format = "html_document",
  output_options = list(self_contained = TRUE, pandoc_args = c("--resource-path", resources)),
  output_file = "preview.html", knit_root_dir = src, quiet = TRUE,
  envir = new.env(parent = globalenv()))`

func (r scienceRRenderRequest) command(ctx context.Context, dir, input string) (buildprocess.Spec, error) {
	var spec buildprocess.Spec
	launcher := r.launcher
	if launcher == "" {
		var err error
		launcher, err = datasession.DiscoverRProcessLauncher(ctx)
		if err != nil {
			return spec, errRRenderTool
		}
	}
	if launcher == "" {
		return spec, errRRenderTool
	}
	// Use Ark's selected installation and the build tools' validated project
	// library. An absolute Rscript alone can still honor an inherited RHOME.
	env, err := (scienceBuildRequest{root: r.root, launcher: launcher, allowed: r.allowed}).environment(ctx)
	if err != nil {
		return spec, err
	}
	if env["R_HOME"] == "" {
		return spec, errRRenderTool
	}
	env["R_PROFILE_USER"], env["R_ENVIRON_USER"] = os.DevNull, os.DevNull
	src := filepath.Dir(filepath.Join(r.root, filepath.FromSlash(r.relative)))
	spec = buildprocess.Spec{Kind: processledger.KindBuild, WorkingDirectory: dir, Environment: env}
	switch r.engine {
	case "rmarkdown":
		spec.Executable = launcher
		spec.Arguments = []string{"--vanilla", "-e", rRenderScript, src}
	case "quarto":
		exe, err := toolchain.LookupCommand("quarto")
		if err != nil || !filepath.IsAbs(exe) {
			return spec, errRRenderTool
		}
		// Quarto runs a second Pandoc pass to embed resources. It takes
		// its search path from metadata, not the first pass's arguments.
		resources, err := json.Marshal([]string{".", src})
		if err != nil {
			return spec, err
		}
		// Quarto finds Rscript and R in the same directory. A version
		// manager's launcher can live outside that installation.
		env["QUARTO_R"] = filepath.Join(env["R_HOME"], "bin")
		spec.Executable = exe
		spec.Arguments = []string{"render", input, "--to", "html", "--output", "preview.html",
			"--execute-dir", src, "--embed-resources", "--no-cache", "--execute-daemon", "0",
			"-M", "resource-path:" + string(resources)}
	default:
		return spec, errRRenderTool
	}
	return spec, nil
}

func readScienceRRenderFile(root, path string, limit int64) ([]byte, error) {
	data, err := readScienceProjectFile(root, path, limit)
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return nil, os.ErrInvalid
	}
	return data, nil
}

// Reject redirects and non-files before opening. Keep the read bounded even
// if a file is replaced between inspection and read. The editor can decode
// additional text encodings while the renderer requires UTF-8.
func readScienceProjectFile(root, path string, limit int64) ([]byte, error) {
	if !filepath.IsAbs(root) || !fs.ValidPath(path) || !filepath.IsLocal(path) || strings.ContainsAny(path, "\\\x00\r\n") {
		return nil, os.ErrInvalid
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	name := filepath.FromSlash(path)
	for parent := filepath.Dir(name); parent != "."; parent = filepath.Dir(parent) {
		if info, err := dir.Lstat(parent); err != nil || !info.IsDir() {
			return nil, os.ErrInvalid
		}
	}
	info, err := dir.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, os.ErrInvalid
	}
	if info.Size() > limit {
		return nil, documentio.ErrTooLarge
	}
	file, err := dir.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if current, err := file.Stat(); err != nil || !os.SameFile(current, info) {
		return nil, os.ErrInvalid
	}
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if int64(len(data)) > limit {
		return nil, documentio.ErrTooLarge
	}
	if err != nil || int64(len(data)) != info.Size() {
		return nil, os.ErrInvalid
	}
	return data, nil
}

func (r scienceRRenderRequest) source() ([]byte, error) {
	data, err := readScienceRRenderFile(r.root, r.relative, scienceRChunkDocumentLimit)
	if err != nil || strings.TrimPrefix(string(data), "\uFEFF") != strings.TrimPrefix(r.snapshot.String(), "\uFEFF") {
		return nil, errRRenderChanged
	}
	return data, nil
}

func (r scienceRRenderRequest) run(ctx context.Context) (result scienceRRenderResult, err error) {
	if ctx.Err() != nil || !r.allowed() {
		return result, context.Canceled
	}
	input := "source.Rmd"
	switch strings.ToLower(filepath.Ext(r.relative)) {
	case ".qmd":
		if r.engine != "quarto" {
			return result, errRRenderTool
		}
		input = "source.qmd"
	case ".rmd":
	default:
		return result, errRRenderChanged
	}
	if _, err := r.source(); err != nil {
		return result, err
	}
	dir, err := os.MkdirTemp("", "lithe-render-")
	if err != nil {
		return result, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	spec, err := r.command(ctx, dir, input)
	if err != nil {
		return result, err
	}
	data, err := r.source()
	if err != nil {
		return result, err
	}
	if err := os.WriteFile(filepath.Join(dir, input), data, 0600); err != nil {
		return result, err
	}
	if ctx.Err() != nil || !r.allowed() {
		return result, context.Canceled
	}
	const maxLog = 256 << 10
	var mu sync.Mutex
	var log []byte
	proc, err := buildprocess.Start(ctx, spec, func(_ buildprocess.Stream, text string) {
		mu.Lock()
		log = append(log, text...)
		if len(log) > maxLog {
			log = log[len(log)-maxLog:]
		}
		mu.Unlock()
	})
	if err != nil {
		return result, err
	}
	err = proc.Wait()
	result.log = strings.ToValidUTF8(string(log), "\uFFFD")
	if ctx.Err() != nil || !r.allowed() {
		return result, context.Canceled
	}
	if err != nil {
		return result, err
	}
	if _, err := r.source(); err != nil {
		return result, err
	}
	html, err := readScienceRRenderFile(dir, "preview.html", htmlPreviewMaxBytes)
	if errors.Is(err, documentio.ErrTooLarge) {
		return result, err
	}
	if err != nil || !bytes.Contains(bytes.ToLower(html[:min(4096, len(html))]), []byte("<html")) {
		return result, errRRenderOutput
	}
	// Never serve from the render directory or the project. The Viewer
	// needs exactly one file in its own private, session-owned site.
	if r.artifacts == "" || ctx.Err() != nil || !r.allowed() {
		return result, context.Canceled
	}
	site, err := os.MkdirTemp(r.artifacts, "render-")
	if err != nil {
		return result, err
	}
	result.path = filepath.Join(site, "preview.html")
	if err := os.WriteFile(result.path, html, 0600); err != nil {
		return result, errors.Join(err, os.RemoveAll(site))
	}
	result.digest = sha256.Sum256(html)
	return result, nil
}
