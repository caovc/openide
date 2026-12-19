package scienceprefs

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func writeProjectSources(t *testing.T, root, relative, data string) {
	t.Helper()
	file := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestProjectRepositoriesSelectedProfile(t *testing.T) {
	root := t.TempDir()
	const alt = "renv/profiles/work.v2/renv.lock"
	const lock = `{"R":{"Repositories":[
		{"Name":"private-label","URL":"https://MIRROR.org/private-path/"},
		{"Name":"other","URL":"https://mirror.org/another"},
		{"URL":"https://user:private-password@internal.org"},
		{"URL":"https://query.org?key=private-query"},
		{"URL":"file:/private-directory"},
		{"URL":"http://insecure.org"}]},
		"Packages":{"unused":{"Repository":"https://private.example.org"}}}`
	t.Setenv("RENV_PROFILE", "ignored")
	t.Setenv("RENV_PATHS_LOCKFILE", filepath.Join(t.TempDir(), "renv.lock"))
	writeProjectSources(t, root, "renv.lock", `{"R":{"Repositories":[]}}`)
	writeProjectSources(t, root, "renv/profile", "work.v2\r\n")
	got, err := ReadProjectRepositories(root, nil)
	if err != nil || !got.Missing || got.Lockfile != alt {
		t.Fatalf("a missing profile lock fell back to the root: %+v %v", got, err)
	}
	writeProjectSources(t, root, alt, lock)
	got, err = ReadProjectRepositories(root, []string{DefaultCRAN, "https://mirror.org/private-path"})
	want := []ProjectSource{{Host: "mirror.org", Configured: 2}, {Host: "mirror.org"}, {}, {}, {}, {}}
	if err != nil || got.Missing || got.Lockfile != alt || !slices.Equal(got.Sources, want) ||
		strings.Contains(fmt.Sprint(got), "private") {
		t.Fatalf("unexpected source list: %+v %v", got, err)
	}
	if data, err := os.ReadFile(filepath.Join(root, alt)); err != nil || string(data) != lock {
		t.Fatal("inspecting a lockfile changed it")
	}
	writeProjectSources(t, root, "renv/profile", "default\n")
	got, err = ReadProjectRepositories(root, nil)
	if err != nil || got.Missing || got.Lockfile != "renv.lock" || len(got.Sources) != 0 {
		t.Fatalf("unexpected default profile: %+v %v", got, err)
	}
}

const mixedCaseLock = `{
	"R":{"Version":"4.5.0",
		"Repositories":[{"Name":"CRAN","URL":"https://first.example.org/path","url":"https://second.example.org/path"}],
		"repositories":[{"Name":"CRAN","URL":"https://second.example.org/path"}]},
	"r":{"Repositories":[{"Name":"CRAN","URL":"https://second.example.org/path"}]},
	"Packages":{}
}`

func TestProjectRepositoriesExactKeys(t *testing.T) {
	root := t.TempDir()
	configured := []string{"https://second.example.org/path", "https://first.example.org/path"}
	for _, tc := range []struct {
		lock string
		want []ProjectSource
	}{
		{mixedCaseLock, []ProjectSource{{Host: "first.example.org", Configured: 2}}},
		{`{"R":{"repositories":[{"URL":"https://second.example.org/path"}]}}`, nil},
		{`{"R":{"Repositories":[{"url":"https://second.example.org/path"}]}}`, []ProjectSource{{}}},
		{`{"R":{"Repositories":[{"url":false,"URL":"https://first.example.org/path"}]}}`, []ProjectSource{{Host: "first.example.org", Configured: 2}}},
	} {
		writeProjectSources(t, root, "renv.lock", tc.lock)
		got, err := ReadProjectRepositories(root, configured)
		if err != nil || !slices.Equal(got.Sources, tc.want) {
			t.Fatalf("source member names must match exactly: %+v %v", got, err)
		}
	}
}

func TestProjectRepositoriesRejectAmbiguousKeys(t *testing.T) {
	root := t.TempDir()
	for _, lock := range []string{
		`{"r":{"Repositories":[]}}`,
		`{"R":{},"R":{"Repositories":[{"URL":"https://other.org"}]}}`,
		`{"R":{"Repositories":[],"Repositories":[{"URL":"https://other.org"}]}}`,
		`{"R":{"Repositories":[{"URL":"https://valid.org"},{"URL":"https://first.org","URL":"https://other.org"}]}}`,
		`{"R":{"Repositories":[{"URL":"https://other.org","U\u0052L":"https://other.org"}]}}`,
		`{"R":{"Repositories":[{"URL":null,"URL":"https://other.org"}]}}`,
		`{"R":{"Repositories":[null]}}`,
	} {
		writeProjectSources(t, root, "renv.lock", lock)
		got, err := ReadProjectRepositories(root, []string{"https://other.org"})
		if !errors.Is(err, ErrProjectSources) || len(got.Sources) != 0 {
			t.Fatalf("ambiguous or invalid lockfile produced repository matches: %+v %v", got, err)
		}
	}
}

func TestProjectRepositoriesRenvCaseSensitivity(t *testing.T) {
	if os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("OPENIDE_TEST_R=1 compares the snapshot with renv and jsonlite")
	}
	root := t.TempDir()
	writeProjectSources(t, root, "renv.lock", mixedCaseLock)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "Rscript", "--vanilla", "-e", `
if (!requireNamespace("renv", quietly=TRUE) || !requireNamespace("jsonlite", quietly=TRUE))
  quit(status=42L)
url <- renv::lockfile_read("renv.lock")[["R"]][["Repositories"]][["CRAN"]]
raw <- jsonlite::read_json("renv.lock")[["R"]][["Repositories"]][[1L]][["URL"]]
stopifnot(identical(url, raw))
cat(url)`)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 42 {
			t.Skip("optional renv or jsonlite unavailable")
		}
		t.Fatalf("read test snapshot with renv and jsonlite: %v", err)
	}
	got, err := ReadProjectRepositories(root, []string{"https://second.example.org/path", string(out)})
	want := []ProjectSource{{Host: "first.example.org", Configured: 2}}
	if err != nil || !slices.Equal(got.Sources, want) {
		t.Fatalf("snapshot differs from renv and jsonlite: %+v %v", got, err)
	}
}

func TestProjectRepositoriesLimits(t *testing.T) {
	root := t.TempDir()
	for _, profile := range []string{".", "..", "../outside", "other/branch", "x\r\ny", "x\x00", strings.Repeat("a", 33), strings.Repeat("\n", 129)} {
		writeProjectSources(t, root, "renv/profile", profile)
		if _, err := ReadProjectRepositories(root, nil); !errors.Is(err, ErrProjectProfile) {
			t.Fatalf("unsafe profile accepted: %v", err)
		}
	}
	writeProjectSources(t, root, "renv/profile", "")
	for _, data := range []string{"", "null", "{}",
		`{"R":{"Repositories":"secret"}}`,
		`{"R":{"Repositories":[{"URL":"https://valid.org"},{"URL":123}]}}`,
		`{"R":{"Repositories":[{"URL":"https://valid.org"}]}} trailing`} {
		writeProjectSources(t, root, "renv.lock", data)
		if result, err := ReadProjectRepositories(root, nil); !errors.Is(err, ErrProjectSources) || len(result.Sources) != 0 {
			t.Fatalf("invalid or partial source list: %+v %v", result, err)
		}
	}
	for _, data := range []string{
		strings.Repeat("x", maxLockfileBytes+1),
		`{"R":{"Repositories":[` + strings.Repeat(`{},`, maxLockSources) + `{}]}}`,
	} {
		writeProjectSources(t, root, "renv.lock", data)
		if result, err := ReadProjectRepositories(root, nil); !errors.Is(err, ErrProjectLimits) || len(result.Sources) != 0 {
			t.Fatalf("oversized lockfile returned data: %+v %v", result, err)
		}
	}
}

func TestProjectRepositoriesRejectLinks(t *testing.T) {
	for _, target := range []string{"renv.lock", "renv/profile", "renv/profiles", "renv"} {
		t.Run(target, func(t *testing.T) {
			root, outside := t.TempDir(), t.TempDir()
			link := filepath.Join(root, target)
			if err := os.MkdirAll(filepath.Dir(link), 0700); err != nil {
				t.Fatal(err)
			}
			if target == "renv/profiles" {
				writeProjectSources(t, root, "renv/profile", "other")
			}
			source := outside
			if target == "renv.lock" || target == "renv/profile" {
				writeProjectSources(t, outside, "secret", `{"R":{"Repositories":[{"URL":"https://private.org"}]}}`)
				source = filepath.Join(outside, "secret")
			}
			if err := os.Symlink(source, link); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
			if got, err := ReadProjectRepositories(root, nil); err == nil || len(got.Sources) != 0 || strings.Contains(err.Error(), outside) {
				t.Fatalf("unsafe project metadata: %+v %v", got, err)
			}
		})
	}
}
