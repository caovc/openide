package cranindex

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"regexp"
	"strings"
)

const (
	maxField    = 64 << 10
	maxPackages = 200_000
)

var (
	namePattern    = regexp.MustCompile("^[A-Za-z][A-Za-z0-9.]*$")
	versionPattern = regexp.MustCompile("^[0-9]+([.-][0-9]+)+$")
)

// PACKAGES uses Debian control format. Only retain the two fields of
// interest. Continuation lines belong to the preceding field, even when
// their text looks like a Package or Version header.
func parse(ctx context.Context, r io.Reader) ([]Package, error) {
	body := &io.LimitedReader{R: r, N: maxExpanded + 1}
	scan := bufio.NewScanner(body)
	scan.Buffer(nil, maxField+2)
	var packages []Package
	seen := make(map[string]bool)
	var name, version strings.Builder
	var target *strings.Builder
	var haveName, haveVersion, invalid bool
	var fieldSize int
	commit := func() error {
		n, v := name.String(), version.String()
		if !invalid && namePattern.MatchString(n) && !strings.HasSuffix(n, ".") && versionPattern.MatchString(v) && !seen[n] {
			if len(packages) == maxPackages {
				return errTooLarge
			}
			seen[n] = true
			packages = append(packages, Package{Name: n, Version: v})
		}
		name.Reset()
		version.Reset()
		target, haveName, haveVersion, invalid, fieldSize = nil, false, false, false, 0
		return nil
	}
	for scan.Scan() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		line := scan.Bytes()
		if len(bytes.Trim(line, " \t")) == 0 {
			if err := commit(); err != nil {
				return nil, err
			}
			continue
		}
		if line[0] != ' ' && line[0] != '\t' {
			target = nil
			fieldSize = 0
			key, value, ok := bytes.Cut(line, []byte(":"))
			if !ok {
				invalid = true
				continue
			}
			switch string(key) {
			case "Package":
				invalid = invalid || haveName
				haveName, target = true, &name
			case "Version":
				invalid = invalid || haveVersion
				haveVersion, target = true, &version
			}
			line = value
		}
		fieldSize += len(line)
		if fieldSize > maxField {
			return nil, errTooLarge
		}
		if target != nil {
			target.Write(bytes.Trim(line, " \t"))
			if target.Len() > 256 {
				invalid = true
				target = nil
			}
		}
	}
	if body.N <= 0 {
		return nil, errTooLarge
	}
	if err := scan.Err(); err != nil {
		return nil, err
	}
	if err := commit(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(packages) == 0 {
		return nil, errors.New("no valid packages in CRAN index")
	}
	return packages, nil
}
