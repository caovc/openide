package datasession

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

func prepareConsolePreview(dir string, id int) *consolePreview {
	marker := "stream-" + strconv.Itoa(id) + ".txt"
	// R creates this file exclusively. An existing marker cannot be the
	// current request's descriptor, even if it has a valid sink name.
	if _, err := os.Lstat(filepath.Join(dir, marker)); !os.IsNotExist(err) {
		return nil
	}
	return &consolePreview{marker: marker}
}

// A preview is optional. The final protocol frame remains authoritative,
// including when R removes the sink before the first tick.
func (p *consolePreview) watch(c *Client, output func(string)) func() {
	ctx, cancel := context.WithCancel(c.ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		dir, err := os.Lstat(c.dir)
		if err != nil || !dir.IsDir() {
			return
		}
		root, err := os.OpenRoot(c.dir)
		if err != nil {
			return
		}
		defer root.Close()
		if info, err := root.Stat("."); err != nil || !os.SameFile(dir, info) {
			return
		}
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for len(p.raw) < maxLog || p.shiny != nil {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				// Startup messages can exhaust the preview before runApp has
				// bound its listener. The receipt has an independent byte limit.
				if receipt := p.shiny; receipt != nil {
					if address := receipt.address(); address != "" {
						p.shiny = nil
						p.callbacks.Lock()
						if ctx.Err() == nil {
							receipt.publish(address)
						}
						p.callbacks.Unlock()
					}
				}
				if len(p.raw) >= maxLog {
					continue
				}
				if text := p.poll(root); text != "" {
					p.callbacks.Lock()
					if ctx.Err() == nil {
						output(text)
					}
					p.callbacks.Unlock()
				}
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

type consolePreview struct {
	shiny        *shinyReceipt
	callbacks    sync.Mutex
	marker, name string
	sink         os.FileInfo
	raw          []byte
	last         string
}

// Both the descriptor and its target must be regular files in the session
// root. Check identities across open and again on each append. Do not keep
// a file open between ticks: R removes both files on completion.
func consoleFile(root *os.Root, name string, after int) (*os.File, os.FileInfo) {
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= int64(after) {
		return nil, nil
	}
	file, err := root.OpenFile(name, consoleReadFlags, 0)
	if err != nil {
		return nil, nil
	}
	opened, err := file.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) || opened.Size() <= int64(after) {
		file.Close()
		return nil, nil
	}
	return file, opened
}

func (p *consolePreview) poll(root *os.Root) string {
	if p.name == "" {
		file, info := consoleFile(root, p.marker, 0)
		if file == nil {
			return ""
		}
		defer file.Close()
		var name [128]byte
		if info.Size() > int64(len(name)) {
			return ""
		}
		if _, err := file.ReadAt(name[:info.Size()], 0); err != nil {
			return ""
		}
		base := string(name[:info.Size()])
		suffix, ok := strings.CutPrefix(base, "console-")
		if !ok || suffix == "" || strings.Trim(suffix, "0123456789abcdefABCDEF") != "" {
			return ""
		}
		p.name = base
	}
	file, info := consoleFile(root, p.name, len(p.raw))
	if file == nil {
		return ""
	}
	defer file.Close()
	if p.sink != nil && !os.SameFile(p.sink, info) {
		return ""
	}
	p.sink = info
	end := int(min(info.Size(), maxLog))
	raw := slices.Grow(p.raw, end-len(p.raw))[:end]
	if _, err := file.ReadAt(raw[len(p.raw):], int64(len(p.raw))); err != nil {
		return ""
	}
	p.raw = raw
	// A write or the byte cap can end halfway through a UTF-8 character.
	// Keep its bytes for the next snapshot without showing a broken rune.
	for i := len(raw) - 1; i >= 0 && i >= len(raw)-utf8.UTFMax; i-- {
		if utf8.RuneStart(raw[i]) {
			if !utf8.FullRune(raw[i:]) {
				raw = raw[:i]
			}
			break
		}
	}
	text := strings.ToValidUTF8(strings.ReplaceAll(string(raw), "\x00", "?"), "?")
	if text == p.last {
		return ""
	}
	p.last = text
	return text
}
