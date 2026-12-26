package datasession

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Never point these tests at the developer's real library, even when the
// real adapter is requested.
func setupJSONLiteHome(t *testing.T) (home, project string) {
	t.Helper()
	home = t.TempDir()
	for _, name := range []string{"HOME", "USERPROFILE", "R_USER"} {
		t.Setenv(name, home)
	}
	project = filepath.Join(home, "work")
	if err := os.Mkdir(project, 0700); err != nil {
		t.Fatal(err)
	}
	return
}

func TestJSONLiteTarget(t *testing.T) {
	home, project := setupJSONLiteHome(t)
	dir := t.TempDir()
	r := t.TempDir()
	lib := filepath.Join(home, "R 库", "4.5")
	target := func(lines ...string) *JSONLiteTarget {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "jsonlite.target"), []byte(strings.Join(lines, "\r\n")+"\r\n"), 0600); err != nil {
			t.Fatal(err)
		}
		return readJSONLiteTarget(dir, project, "launcher")
	}
	for _, lines := range [][]string{
		{r, "4.5.0", home}, {r, "4?", lib}, {r, "4.5.0", "local"}, {r, "4.5.0", lib, "more"}, {r, "4.5.0", lib + "\nextra"}, {r, "4.5.0", lib + "\u202e"}, {r, "4.5.0", lib + "\x00"}, {r, "4.5.0", filepath.Join(project, "renv", "library")}, {r, "4.5.0", filepath.Join(dir, "other")}, {r, "4.5.0", lib + strings.Repeat("a", 18000)},
	} {
		if got := target(lines...); got != nil {
			t.Fatalf("unsafe target accepted: %.130q", lines)
		}
	}
	got := target(r, "4.5.0", lib)
	if got == nil || got.Library() != lib || got.Version() != "4.5.0" || got.Launcher() != "launcher" {
		t.Fatalf("target = %#v", got)
	}
	data, err := json.Marshal(Response{JSONLiteTarget: got})
	if err != nil || strings.Contains(string(data), "JSONLite") {
		t.Fatalf("target on session wire %v", err)
	}
	for _, mirror := range []string{"", "http://mirror.example", "file:///src", "https://token@mirror.example", "https://mirror.example\nextra"} {
		if (&jsonLitePlan{*got, mirror}).write(dir) == nil {
			t.Errorf("unsafe mirror accepted: %q", mirror)
		}
	}
	plan := jsonLitePlan{*got, "https://mirror.example/cran"}
	if err := plan.write(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(lib); !os.IsNotExist(err) {
		t.Fatalf("probe created a library: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(lib, "jsonlite"), 0700); err != nil {
		t.Fatal(err)
	}
	if plan.write(dir) == nil || target(r, "4.5.0", lib) != nil {
		t.Fatal("would overwrite an existing package")
	}
	if runtime.GOOS != "windows" {
		link := filepath.Join(home, "elsewhere")
		if err := os.Symlink(dir, link); err != nil {
			t.Fatal(err)
		}
		if target(r, "4.5.0", filepath.Join(link, "subdir")) != nil {
			t.Fatal("followed a redirected library")
		}
	}
}

func TestArkJSONLiteMissing(t *testing.T) {
	adapter := os.Getenv("OPENIDE_TEST_ARK_ADAPTER")
	if adapter == "" {
		t.Skip("set OPENIDE_TEST_ARK_ADAPTER for an isolated Ark session")
	}
	home, project := setupJSONLiteHome(t)
	lib := filepath.Join(home, "personal R", "library")
	site := t.TempDir()
	t.Setenv("R_LIBS_USER", lib)
	t.Setenv("R_LIBS_SITE", site)
	t.Setenv("R_LIBS", site)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Second)
	defer cancel()
	resolve := func(ctx context.Context) (string, error) { return adapter, ctx.Err() }
	run := func(req Request) (Response, error) {
		t.Helper()
		c := NewWithArk(ctx, project, "", resolve)
		reply, err := c.Do(ctx, req)
		shutdown, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		if e := c.Wait(shutdown); e != nil {
			t.Errorf("waiting for Ark: %v", e)
		}
		return reply, err
	}
	// Start with a harmless request. It must not run on the setup kernel.
	res, err := run(Request{Op: "start"})
	if err == nil && res.OK {
		t.Skip("this R already provides jsonlite in a base library")
	}
	target := res.JSONLiteTarget
	if err == nil || res.ErrorCode != "missingJSONLite" || target == nil || filepath.Clean(target.Library()) != lib {
		t.Fatalf("missing package %v target=%#v code=%q %.360s", err, target, res.ErrorCode, res.Log)
	}
	if _, err := os.Stat(lib); !os.IsNotExist(err) {
		t.Fatalf("changed library before approval: %v", err)
	}
	cancelled, stop := context.WithCancel(ctx)
	stop()
	if err := target.Install(cancelled, "https://mirror.example", resolve); err == nil {
		t.Fatal("cancelled setup succeeded")
	}
	t.Setenv("R_LIBS_USER", filepath.Join(home, "changed"))
	if err := target.Install(ctx, "https://mirror.invalid", resolve); err == nil {
		t.Fatal("setup used a different library")
	}
	for _, path := range []string{lib, filepath.Join(home, "changed")} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("created %q before reconfirmation: %v", path, err)
		}
	}
	t.Setenv("R_LIBS_USER", lib)
	// An optional local CRAN-format mirror exercises a genuine installation.
	// Never contact an external repository in tests.
	if repo := os.Getenv("OPENIDE_TEST_JSONLITE_REPO"); repo != "" {
		mirror := httptest.NewTLSServer(http.FileServer(http.Dir(repo)))
		defer mirror.Close()
		cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: mirror.Certificate().Raw})
		path := filepath.Join(home, "mirror.pem")
		if err := os.WriteFile(path, cert, 0600); err != nil {
			t.Fatal(err)
		}
		for _, v := range []string{"CURL_CA_BUNDLE", "SSL_CERT_FILE"} {
			t.Setenv(v, path)
		}
		t.Setenv("NO_PROXY", "127.0.0.1")
		t.Setenv("no_proxy", "127.0.0.1")
		if err := target.Install(ctx, mirror.URL, resolve); err != nil {
			t.Fatal(err)
		}
		reply, err := run(Request{Op: "execute", Code: "isTRUE(interactive()) && requireNamespace('jsonlite', quietly = TRUE)"})
		if err != nil || !reply.OK || !strings.Contains(reply.Output, "TRUE") {
			t.Fatalf("retry: %v, %.240s %.360s", err, reply.Output, reply.Log)
		}
	}
}
