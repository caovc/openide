package cranindex

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (fn roundTrip) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func response(status int, body []byte) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header),
		ContentLength: int64(len(body)), Body: io.NopCloser(bytes.NewReader(body))}
}

func compress(t *testing.T, text string) []byte {
	t.Helper()
	var result bytes.Buffer
	writer := gzip.NewWriter(&result)
	if _, err := io.WriteString(writer, text); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return result.Bytes()
}

const (
	mirror        = "https://mirror.example.org/CRAN/"
	compressedURL = mirror + "src/contrib/PACKAGES.gz"
	valid         = "Package: samplePkg\nVersion: 1.0-2\n"
)

func TestFetchCompressedPackagesAndContinuations(t *testing.T) {
	data := compress(t, "Package: first\r\nVersion: 2.3-1\r\nSuggests: other,\r\n  Version: ignored\r\n\r\n"+
		"Package:\n\tsecond.Pkg\nVersion:\n   0.9.2\n\n"+
		"Package: first\nVersion: 1.0\n\n"+
		"Package: 9bad\nVersion: 1.0\n\nPackage: bad.\nVersion: 1.0\n\n"+
		"Package: noVersion\n\nVersion: 1.0\n\n"+
		"Package: double\nPackage: ambiguous\nVersion: 1.0\n\n"+
		"Package: unsafe\nVersion: 1.0; run()\n\n"+
		"Package: one\nVersion: 1.2\nVersion: 1.3\n\n"+
		"Package: symbol_bad\nVersion: 1.2\n\n"+
		"Version: 4.5.6\nPackage: last")
	calls := 0
	index, err := fetch(t.Context(), mirror, roundTrip(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.String() != compressedURL || req.Method != http.MethodGet || req.Body != nil || req.URL.User != nil {
			t.Fatalf("unexpected request: %+v", req)
		}
		if req.Header.Get("Accept-Encoding") != "identity" || len(req.Header) != 1 {
			t.Fatalf("unexpected headers: %v", req.Header)
		}
		if _, ok := req.Context().Deadline(); !ok {
			t.Fatal("missing request deadline")
		}
		return response(200, data), nil
	}))
	want := []Package{{"first", "2.3-1"}, {"second.Pkg", "0.9.2"}, {"last", "4.5.6"}}
	if err != nil || calls != 1 || !slices.Equal(index, want) {
		t.Fatalf("got %v, calls=%d, err=%v; want %v", index, calls, err, want)
	}
}

func TestFetchFallbackOnlyForUnavailableGzip(t *testing.T) {
	for _, status := range []int{404, 406, 415, 501} {
		var urls []string
		index, err := fetch(t.Context(), strings.TrimSuffix(mirror, "/"), roundTrip(func(req *http.Request) (*http.Response, error) {
			urls = append(urls, req.URL.String())
			if len(urls) == 1 {
				return response(status, nil), nil
			}
			return response(200, []byte(valid)), nil
		}))
		if err != nil || !slices.Equal(urls, []string{compressedURL, strings.TrimSuffix(compressedURL, ".gz")}) ||
			!slices.Equal(index, []Package{{"samplePkg", "1.0-2"}}) {
			t.Fatalf("HTTP %d: urls=%v, index=%v, err=%v", status, urls, index, err)
		}
	}
	corrupt := compress(t, valid)
	corrupt[len(corrupt)-1] ^= 1
	oversized := response(200, compress(t, valid))
	oversized.ContentLength = maxCompressed + 1
	for _, resp := range []*http.Response{
		response(401, nil), response(403, nil), response(429, nil), response(503, nil),
		response(200, corrupt), response(200, []byte("wrong content")),
		response(200, compress(t, "<html>OK</html>")), oversized,
	} {
		calls := 0
		index, err := fetch(t.Context(), mirror, roundTrip(func(*http.Request) (*http.Response, error) {
			calls++
			return resp, nil
		}))
		if calls != 1 || err == nil || index != nil {
			t.Fatalf("status=%d, content length=%d: calls=%d index=%v err=%v", resp.StatusCode, resp.ContentLength, calls, index, err)
		}
	}
}

func TestFetchRejectsUnsafeRepositories(t *testing.T) {
	for _, address := range []string{
		"", "cran", "https://", "https://:443", "http://example.org", "file:///tmp/cran", "https://example.org:99999",
		"https://user:secret@example.org", "https://user@example.org", "https://@example.org", mirror + "?query", mirror + "?", mirror + "#",
		mirror + "#fragment", mirror + "%0d%0aHeader", mirror + "%00", mirror + "../path", mirror + "%2e%2e", mirror + " leading",
	} {
		_, err := fetch(t.Context(), address, roundTrip(func(*http.Request) (*http.Response, error) {
			t.Fatalf("issued request for invalid address %q", address)
			return nil, nil
		}))
		if !errors.Is(err, errInvalidURL) || strings.Contains(err.Error(), "secret") {
			t.Errorf("expected a sanitized invalid URL error for %q, got %v", address, err)
		}
	}
}

func TestFetchRestrictsRedirects(t *testing.T) {
	for _, target := range []string{
		"http://mirror.example.org/PACKAGES.gz", "https://elsewhere.example.org/PACKAGES.gz",
		"https://user:secret@mirror.example.org/PACKAGES.gz", "https://mirror.example.org:8443/PACKAGES.gz",
		"/PACKAGES.gz?token=secret", "/PACKAGES.gz#fragment", "/other",
	} {
		calls := 0
		_, err := fetch(t.Context(), mirror, roundTrip(func(req *http.Request) (*http.Response, error) {
			calls++
			r := response(302, nil)
			r.Header.Set("Location", target)
			return r, nil
		}))
		if calls != 1 || err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("target %q calls=%d err=%v", target, calls, err)
		}
	}
	for _, loop := range []bool{false, true} {
		calls := 0
		_, err := fetch(t.Context(), mirror, roundTrip(func(req *http.Request) (*http.Response, error) {
			calls++
			if calls > 1 {
				if req.Header.Get("Referer") != "" || req.Header.Get("Cookie") != "" || req.Header.Get("Authorization") != "" {
					t.Fatalf("redirect leaked headers %v", req.Header)
				}
				if !loop {
					return response(200, compress(t, valid)), nil
				}
			}
			r := response(302, nil)
			r.Header.Set("Location", "/updated/src/contrib/PACKAGES.gz")
			r.Header.Set("Set-Cookie", "secret=123")
			return r, nil
		}))
		if loop && (calls != 4 || err == nil) || !loop && (calls != 2 || err != nil) {
			t.Fatalf("loop=%v calls=%d err=%v", loop, calls, err)
		}
	}
}

func TestFetchCancellationStopsFallback(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := 0
	do := roundTrip(func(req *http.Request) (*http.Response, error) {
		calls++
		cancel()
		return response(404, nil), nil
	})
	for i := 0; i < 2; i++ {
		if _, err := fetch(ctx, mirror, do); !errors.Is(err, context.Canceled) || calls != 1 {
			t.Fatalf("canceled request issued %d calls, err=%v", calls, err)
		}
	}
}

func TestParseBoundsFieldsAndExpandedBytes(t *testing.T) {
	for _, text := range []string{
		"Package: " + strings.Repeat("x", maxField+1),
		"Depends: first,\n" + strings.Repeat("  dependency,\n", maxField/10),
	} {
		if packages, err := parse(t.Context(), strings.NewReader(valid+"\n"+text)); err == nil || packages != nil {
			t.Fatalf("returned partial index after oversized field: %v err=%v", packages, err)
		}
	}
	// Repeating a small compressed member exercises streaming expansion
	// limits without allocating a full expanded index in the test process.
	chunk := compress(t, strings.Repeat("Key: "+strings.Repeat("x", 4090)+"\n", 256))
	body := bytes.Repeat(chunk, maxExpanded/(1<<20)+1)
	packages, err := fetch(t.Context(), mirror, roundTrip(func(*http.Request) (*http.Response, error) {
		r := response(200, body)
		r.ContentLength = -1
		return r, nil
	}))
	if !errors.Is(err, errTooLarge) || packages != nil {
		t.Fatalf("oversized gzip result: %v err=%v", packages, err)
	}
}
