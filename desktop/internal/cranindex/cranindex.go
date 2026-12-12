// Package cranindex reads package names and versions from a CRAN-style
// source repository. Searches are local and never part of a request.
package cranindex

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	fetchTimeout  = 30 * time.Second
	maxCompressed = 16 << 20
	maxExpanded   = 64 << 20
)

var (
	errUnavailable = errors.New("CRAN index request failed")
	errInvalidURL  = errors.New("invalid CRAN repository URL")
	errTooLarge    = errors.New("CRAN index exceeds size limit")
	errNoGzip      = errors.New("compressed CRAN index unavailable")
)

// Package identifies a source release advertised by the repository.
type Package struct {
	Name, Version string
}

// Fetch reads the source package index. A mirror may only publish PACKAGES.
// Both attempts share one deadline. No cookies or credentials are supplied.
func Fetch(ctx context.Context, baseURL string) ([]Package, error) {
	return fetch(ctx, baseURL, http.DefaultTransport)
}

func validURL(u *url.URL) bool {
	if u == nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.HasSuffix(u.Host, ":") ||
		strings.ContainsAny(u.Path, "\\?#") || strings.IndexFunc(u.Path, unicode.IsControl) >= 0 ||
		strings.IndexFunc(u.Host, unicode.IsControl) >= 0 || strings.IndexFunc(u.Host, unicode.IsSpace) >= 0 {
		return false
	}
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return false
		}
	}
	for part := range strings.SplitSeq(u.Path, "/") {
		if part == "." || part == ".." {
			return false
		}
	}
	return true
}

func checkRedirect(req *http.Request, via []*http.Request) error {
	first := via[0].URL
	if len(via) > 3 || !validURL(req.URL) || !strings.EqualFold(req.URL.Host, first.Host) ||
		path.Base(req.URL.Path) != path.Base(first.Path) {
		return http.ErrUseLastResponse
	}
	req.Header.Del("Referer")
	return nil
}

func fetch(ctx context.Context, baseURL string, transport http.RoundTripper) ([]Package, error) {
	base, err := url.Parse(baseURL)
	if err != nil || !validURL(base) || strings.Contains(baseURL, "#") || strings.IndexFunc(baseURL, unicode.IsSpace) >= 0 {
		return nil, errInvalidURL
	}
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	client := &http.Client{Transport: transport, CheckRedirect: checkRedirect}
	dir := base.JoinPath("src", "contrib")
	packages, err := download(ctx, client, dir.JoinPath("PACKAGES.gz"), true)
	if errors.Is(err, errNoGzip) {
		return download(ctx, client, dir.JoinPath("PACKAGES"), false)
	}
	return packages, err
}

func download(ctx context.Context, client *http.Client, target *url.URL, compressed bool) ([]Package, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return nil, errInvalidURL
	}
	// Disable automatic decompression to bound both wire and decoded sizes.
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// Transport and redirect errors can include credentials from a bad Location.
		var network *net.OpError
		if errors.As(err, &network) {
			return nil, fmt.Errorf("%w: %s", errUnavailable, network.Op)
		}
		var failure *url.Error
		if errors.As(err, &failure) && failure.Err.Error() == http.StatusText(http.StatusForbidden) {
			return nil, fmt.Errorf("%w: %s", errUnavailable, http.StatusText(http.StatusForbidden))
		}
		return nil, errUnavailable
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusNotAcceptable, http.StatusUnsupportedMediaType, http.StatusNotImplemented:
		if compressed {
			return nil, errNoGzip
		}
		fallthrough
	default:
		return nil, fmt.Errorf("%w: HTTP %d", errUnavailable, resp.StatusCode)
	}
	switch strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Encoding"))) {
	case "gzip":
		compressed = true
	case "", "identity":
	default:
		return nil, errors.New("unsupported CRAN index encoding")
	}
	if !compressed {
		if resp.ContentLength > maxExpanded {
			return nil, errTooLarge
		}
		return parse(ctx, resp.Body)
	}
	if resp.ContentLength > maxCompressed {
		return nil, errTooLarge
	}
	wire := &io.LimitedReader{R: resp.Body, N: maxCompressed + 1}
	reader, err := gzip.NewReader(wire)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	packages, err := parse(ctx, reader)
	if wire.N <= 0 {
		return nil, errTooLarge
	}
	return packages, err
}
