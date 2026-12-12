package appicon

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/1lck/Lithe-IDEA/desktop/assets"
	"github.com/vivaui/viva/tools/appbundle"
	"github.com/vivaui/viva/tools/linuxicon"
	"github.com/vivaui/viva/tools/winpkg"
)

// Exercise the actual packagers with the same artwork that native windows
// receive. A valid-looking master can still lose small or Retina renditions.
func TestPackageIcons(t *testing.T) {
	desktop := filepath.Join("..", "..")
	manifest, err := os.ReadFile(filepath.Join(desktop, "viva.toml"))
	if err != nil || !bytes.Contains(manifest, []byte(`icon = "assets/icon.png"`)) {
		t.Fatalf("packager icon in viva.toml: %v", err)
	}
	path := filepath.Join(desktop, "assets", "icon.png")
	mac, pixels, err := appbundle.LoadIcon(path)
	if err != nil || pixels != 1024 || len(mac) < 8 || string(mac[:4]) != "icns" {
		t.Fatalf("macOS icon, pixels=%d: %v", pixels, err)
	}
	var retina bool
	for part := mac[8:]; len(part) >= 8; {
		size := int(binary.BigEndian.Uint32(part[4:8]))
		if size < 8 || size > len(part) {
			t.Fatal("malformed ICNS entry")
		}
		if string(part[:4]) == "ic10" {
			cfg, err := png.DecodeConfig(bytes.NewReader(part[8:size]))
			retina = err == nil && cfg.Width == 1024 && cfg.Height == 1024
		}
		part = part[size:]
	}
	if !retina {
		t.Fatal("missing 512 pt Retina rendition")
	}
	ico, _, err := winpkg.LoadIcon(path)
	if err != nil || len(ico) < 6 {
		t.Fatalf("Windows icon: %v", err)
	}
	sizes := map[int]bool{}
	for i := range int(binary.LittleEndian.Uint16(ico[4:6])) {
		at := 6 + 16*i
		if at+16 > len(ico) || ico[at] != ico[at+1] {
			t.Fatal("malformed ICO entry")
		}
		side := int(ico[at])
		if side == 0 {
			side = 256
		}
		sizes[side] = true
	}
	for _, side := range []int{16, 20, 24, 30, 32, 36, 40, 48, 60, 64, 72, 96, 128, 256} {
		if !sizes[side] {
			t.Errorf("missing Windows icon at %d px", side)
		}
	}
	linux, _, err := linuxicon.Render(assets.Icon)
	if err != nil || len(linux) != 4 {
		t.Fatalf("Linux icons: %d, %v", len(linux), err)
	}
	for i, side := range []int{48, 64, 128, 256} {
		cfg, err := png.DecodeConfig(bytes.NewReader(linux[i].PNG))
		if err != nil || cfg.Width != side || cfg.Height != side {
			t.Errorf("missing hicolor icon at %d px: %v", side, err)
		}
	}
}
