package scienceprefs

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	maxLockfileBytes = 4 << 20
	maxLockSources   = 64
)

var (
	ErrProjectProfile = errors.New("unsafe or invalid renv profile")
	ErrProjectLock    = errors.New("cannot read the project renv lockfile")
	ErrProjectSources = errors.New("invalid renv repository records")
	ErrProjectLimits  = errors.New("renv lockfile or repository count exceeds the inspection limit")
	renvProfileName   = regexp.MustCompile(`^[A-Za-z0-9._-]{1,32}$`)
)

// ProjectRepositories describes the selected on-disk snapshot only. R can
// change its options independently. Never use these records for a download.
type ProjectRepositories struct {
	Lockfile string
	Missing  bool
	Sources  []ProjectSource
}

type ProjectSource struct {
	// Blank for a private or invalid URL. Hosts are display-only. Paths,
	// credentials and arbitrary labels from a lockfile never leave the reader.
	Host string
	// One-based position of the exact URL in explicit OpenIDE preferences.
	Configured int
}

// ReadProjectRepositories runs off the UI thread after checking project trust.
// Follow the same profile selector as session.R, without evaluating R scripts,
// loading renv, interpreting environment overrides or opening package records.
func ReadProjectRepositories(project string, configured []string) (ProjectRepositories, error) {
	var result ProjectRepositories
	root, err := os.OpenRoot(project)
	if err != nil {
		return result, ErrProjectLock
	}
	defer root.Close()
	raw, err := readProjectMetadata(root, "renv/profile", 128)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return result, ErrProjectProfile
	}
	result.Lockfile = "renv.lock"
	if name := strings.TrimRight(string(raw), "\r\n"); name != "" && name != "default" {
		if !renvProfileName.MatchString(name) || name == "." || name == ".." || !filepath.IsLocal(name) {
			return ProjectRepositories{}, ErrProjectProfile
		}
		result.Lockfile = "renv/profiles/" + name + "/renv.lock"
	}
	raw, err = readProjectMetadata(root, result.Lockfile, maxLockfileBytes)
	switch {
	case errors.Is(err, os.ErrNotExist):
		result.Missing = true
	case errors.Is(err, ErrProjectLimits):
		return result, ErrProjectLimits
	case err != nil:
		return result, ErrProjectLock
	default:
		result.Sources, err = projectSources(raw, configured)
		if err != nil {
			return result, err
		}
	}
	return result, nil
}

// Refuse links in any path component, including links within the project.
// OpenRoot keeps the final read confined even if an ancestor is replaced.
func readProjectMetadata(root *os.Root, name string, limit int64) ([]byte, error) {
	var before os.FileInfo
	var err error
	path := ""
	for part := range strings.SplitSeq(name, "/") {
		path = filepath.Join(path, part)
		before, err = root.Lstat(path)
		if err != nil {
			return nil, err
		}
		if path != filepath.FromSlash(name) && !before.IsDir() {
			return nil, ErrProjectLock
		}
	}
	if !before.Mode().IsRegular() {
		return nil, ErrProjectLock
	}
	if before.Size() > limit {
		return nil, ErrProjectLimits
	}
	file, err := root.Open(path)
	if err != nil {
		return nil, ErrProjectLock
	}
	defer file.Close()
	if opened, err := file.Stat(); err != nil || !opened.Mode().IsRegular() || !os.SameFile(before, opened) {
		return nil, ErrProjectLock
	}
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || int64(len(data)) != before.Size() {
		return nil, ErrProjectLock
	}
	return data, nil
}

// renv and jsonlite treat member names as case-sensitive. A struct would
// accept "url" for "URL", and both maps and structs silently overwrite
// duplicate members. Reject ambiguous source records, including escaped
// spellings of the same key, without interpreting unrelated package data.
func projectSourceMember(decoder *json.Decoder, name string, target any) error {
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return ErrProjectSources
	}
	found := false
	var skipped json.RawMessage
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return ErrProjectSources
		}
		if key != name {
			if decoder.Decode(&skipped) != nil {
				return ErrProjectSources
			}
			continue
		}
		if found || decoder.Decode(target) != nil {
			return ErrProjectSources
		}
		found = true
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim('}') {
		return ErrProjectSources
	}
	return nil
}

func projectSources(data []byte, configured []string) ([]ProjectSource, error) {
	if !utf8.Valid(data) || !json.Valid(data) {
		return nil, ErrProjectSources
	}
	var r, repositories json.RawMessage
	if projectSourceMember(json.NewDecoder(bytes.NewReader(data)), "R", &r) != nil ||
		projectSourceMember(json.NewDecoder(bytes.NewReader(r)), "Repositories", &repositories) != nil {
		return nil, ErrProjectSources
	}
	if len(repositories) == 0 {
		return nil, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(repositories))
	if token, err := decoder.Token(); err != nil || token != json.Delim('[') {
		return nil, ErrProjectSources
	}
	var rows []ProjectSource
	for decoder.More() {
		if len(rows) >= maxLockSources {
			return nil, ErrProjectLimits
		}
		var address string
		if projectSourceMember(decoder, "URL", &address) != nil {
			return nil, ErrProjectSources
		}
		row := ProjectSource{}
		if canonical, ok := repositoryURL(address); ok {
			source, _ := url.Parse(canonical)
			row.Host = source.Host
			row.Configured = slices.Index(configured, canonical) + 1
		}
		rows = append(rows, row)
	}
	return rows, nil
}
