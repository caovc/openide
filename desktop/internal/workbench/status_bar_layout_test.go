package workbench

import (
	"strconv"
	"strings"
	"testing"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/i18n"
)

func TestStatusBarFitsWindow(t *testing.T) {
	for _, lang := range []string{"en-US", "zh-Hans"} {
		t.Run(lang, func(t *testing.T) {
			h := newHarnessWithLanguages(t, &testKernel{Client: core.NewClient()}, []string{lang})
			h.open(t.TempDir())
			p, _ := openSyncDocumentText(t, h, h.app.project.root, strings.Repeat("annual-report-", 7)+"analysis.R", "mean(1:10)\n")
			for _, width := range []int{640, 1200, 640} {
				if err := h.driver.Resize(width, 520); err != nil {
					t.Fatal(err)
				}
				for _, busy := range []bool{false, true} {
					p.log.sync.busy = busy
					p.log.sync.label = strings.Repeat("Loading changes ", 8)
					h.app.invalidator.Invalidate()
					h.settleChain()
					checkStatusBarFits(t, h, width)
				}
				p.log.sync.busy = false
			}
		})
	}
}

func checkStatusBarFits(t *testing.T, h *harness, width int) {
	t.Helper()
	c := &h.app.chrome
	zone := c.zoneRects[zoneStatus]
	label := h.shared("desktop.notifications.title")
	if count := h.app.notifications.unread(); count > 0 {
		label = i18n.SharedFormat(h.app.language(), "desktop.notifications.unread", map[string]string{"count": strconv.Itoa(count)})
	}
	bell := false
	for _, hit := range h.driver.Snapshot().Hits {
		if hit.Label == label && hit.Bounds.Y >= zone.Y-1 && !hit.IsLabel {
			bell = true
			if zone.Right() > hit.Bounds.X+1 || hit.Bounds.Right() > float32(width)+1 {
				t.Fatalf("status zone %v overlaps bell %v at %d", zone, hit.Bounds, width)
			}
		}
	}
	if !bell {
		t.Fatalf("missing status notification bell at %d", width)
	}
	edge := zone.X
	for _, index := range c.items[zoneStatus] {
		if !h.app.vimStatusShown(index) {
			continue
		}
		rect := c.rects[index]
		if rect.Width <= 0 || rect.X < edge-1 || rect.Right() > zone.Right()+1 {
			t.Fatalf("%d wide, %s at %v exceeds zone %v or covers preceding edge %v", width, c.catalog[index].id, rect, zone, edge)
		}
		edge = rect.Right()
	}
}
