package scienceprefs

import (
	"errors"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	DefaultCRAN        = "https://cloud.r-project.org"
	maxRepositories    = 12
	maxRepositoryBytes = 2048
)

var (
	ErrRepositoryURL   = errors.New("invalid R repository URL")
	ErrRepositoryLimit = errors.New("too many R repositories")
)

// Repositories returns a CRAN mirror followed by the additional sources in
// user order. A nil list leaves the R session's repos option unchanged.
// Only return fixed errors: a malformed URL may contain private credentials.
func (p Preferences) Repositories() ([]string, error) {
	if len(p.RRepositories) > maxRepositories*(maxRepositoryBytes+2) {
		return nil, ErrRepositoryLimit
	}
	if len(p.CRANMirror) > maxRepositoryBytes {
		return nil, ErrRepositoryURL
	}
	mirror := strings.Trim(p.CRANMirror, " ")
	explicit := mirror != ""
	if !explicit && p.RRepositories == "" {
		return nil, nil
	}
	if mirror == "" {
		mirror = DefaultCRAN
	}
	cran, ok := repositoryURL(mirror)
	if !ok {
		return nil, ErrRepositoryURL
	}
	var repos []string
	if explicit {
		repos = []string{cran}
	}
	for line := range strings.Lines(p.RRepositories) {
		entry := strings.Trim(strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r"), " ")
		if entry == "" {
			continue
		}
		addr, ok := repositoryURL(entry)
		if !ok {
			return nil, ErrRepositoryURL
		}
		if repos == nil {
			repos = []string{cran}
		}
		if !slices.Contains(repos, addr) {
			if len(repos) == maxRepositories {
				return nil, ErrRepositoryLimit
			}
			repos = append(repos, addr)
		}
	}
	return repos, nil
}

func repositoryURL(raw string) (string, bool) {
	if len(raw) > maxRepositoryBytes || !utf8.ValidString(raw) ||
		strings.ContainsAny(raw, "?#<>\"{}|^`\\") || strings.IndexFunc(raw, unicode.IsSpace) >= 0 {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Host == "" ||
		strings.HasSuffix(u.Host, ":") || strings.Contains(u.Host, "%") ||
		!utf8.ValidString(u.Path) || strings.Contains(u.Path, "\\") || strings.IndexFunc(u.Path, unicode.IsControl) >= 0 {
		return "", false
	}
	for part := range strings.SplitSeq(u.Path, "/") {
		if part == "." || part == ".." || strings.ContainsAny(part, "?#") {
			return "", false
		}
	}
	host := strings.ToLower(u.Hostname())
	if strings.HasPrefix(u.Host, "[") {
		ip, err := netip.ParseAddr(host)
		if err != nil || !ip.Is6() {
			return "", false
		}
		host = "[" + ip.String() + "]"
	} else if !validRepositoryHost(host) {
		return "", false
	}
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 || len(port) > 5 {
			return "", false
		}
		host += ":" + strconv.Itoa(int(n))
	}
	// Preserve escaped path separators and UTF-8 without decoding them and
	// accidentally changing what the repository server sees.
	path := strings.TrimRight(raw[len("https://")+len(u.Host):], "/")
	canonical := "https://" + host + path
	return canonical, len(canonical) <= maxRepositoryBytes
}

func validRepositoryHost(host string) bool {
	if strings.Trim(host, "0123456789.") == "" {
		ip, err := netip.ParseAddr(host)
		return err == nil && ip.Is4()
	}
	host = strings.TrimSuffix(host, ".")
	if len(host) == 0 || len(host) > 253 {
		return false
	}
	for label := range strings.SplitSeq(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if r != '-' && !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9') {
				return false
			}
		}
	}
	return true
}
