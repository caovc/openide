package bridge

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Discover returns a non-secret workspace and instance reference suitable for
// a child command line. No local IDE or more than one match disables tools.
func Discover(ctx context.Context, root string) (string, error) {
	workspace, err := workspaceID(root)
	if err != nil {
		return "", err
	}
	d, err := unique(ctx, workspace)
	if err != nil {
		return "", err
	}
	return workspace + "." + d.Instance, nil
}

// Invoke rechecks liveness and uniqueness for every call. A replacement IDE
// or a second window must never receive the original session's input.
func Invoke(ctx context.Context, target string, call Call) (json.RawMessage, error) {
	if err := Validate(call); err != nil {
		return nil, err
	}
	workspace, instance, ok := strings.Cut(target, ".")
	if !ok || !validHex(instance, 16) {
		return nil, ErrUnavailable
	}
	d, err := unique(ctx, workspace)
	if err != nil || d.Instance != instance {
		return nil, ErrUnavailable
	}
	body, err := json.Marshal(call)
	if err != nil || len(body) > maxRequest {
		return nil, ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	return d.post(ctx, callPath, body)
}

func unique(ctx context.Context, workspace string) (descriptor, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	var live descriptor
	dir, err := directory(workspace, "")
	if err != nil {
		return live, err
	}
	f, err := os.Open(dir)
	if err != nil {
		return live, ErrUnavailable
	}
	files, err := f.Readdirnames(maxInstances + 1)
	f.Close()
	if err != nil || len(files) > maxInstances {
		return live, ErrUnavailable
	}
	for _, name := range files {
		instance, ok := strings.CutSuffix(name, ".json")
		if !ok || !validHex(instance, 16) {
			continue
		}
		d, ok := readDescriptor(dir, workspace, instance)
		if !ok {
			continue
		}
		if !time.Now().Before(d.Expires) {
			_ = os.Remove(filepath.Join(dir, name))
			continue
		}
		if _, err := d.post(ctx, pingPath, nil); err == nil {
			if live.Instance != "" {
				return descriptor{}, ErrUnavailable
			}
			live = d
		}
	}
	if ctx.Err() != nil || live.Instance == "" {
		return descriptor{}, ErrUnavailable
	}
	return live, nil
}

func (d descriptor) post(ctx context.Context, path string, body []byte) (json.RawMessage, error) {
	cert, err := x509.ParseCertificate(d.Certificate)
	if err != nil {
		return nil, ErrUnavailable
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	client := &http.Client{
		Transport: &http.Transport{
			DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: 8192,
			TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS13},
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	url := "https://127.0.0.1:" + strconv.Itoa(d.Port) + path
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, ErrUnavailable
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+d.Token)
	res, err := client.Do(req)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, ErrTimeout
		}
		return nil, ErrUnavailable
	}
	defer res.Body.Close()
	if path == pingPath {
		if res.StatusCode == http.StatusNoContent {
			return nil, nil
		}
		return nil, ErrUnavailable
	}
	switch res.StatusCode {
	case http.StatusOK:
		raw, err := io.ReadAll(io.LimitReader(res.Body, maxResult+1))
		if err != nil || len(raw) > maxResult || !json.Valid(raw) {
			return nil, ErrFailed
		}
		return raw, nil
	case http.StatusBadRequest:
		return nil, ErrInvalid
	case http.StatusForbidden:
		return nil, ErrDenied
	case http.StatusRequestEntityTooLarge:
		return nil, ErrTooLarge
	case http.StatusConflict:
		return nil, ErrBusy
	case http.StatusGatewayTimeout:
		return nil, ErrTimeout
	case http.StatusInternalServerError:
		return nil, ErrFailed
	default:
		return nil, ErrUnavailable
	}
}
