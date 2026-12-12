//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/core"
	"github.com/caovc/openide/desktop/internal/datasession"
)

func TestVisualScienceHelpBrowser(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" || os.Getenv("OPENIDE_TEST_R") != "1" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR and OPENIDE_TEST_R=1 for real R help screenshots")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	h, window := scienceHarness(t, "light", "zh-Hans")
	a, p := h.app, h.app.project
	t.Cleanup(func() { a.closeScience(p) })
	a.reduceChrome(core.SetChromeOpen(itemProject, false))
	a.layout.right, a.layout.rightLower = 570, 566
	const program = `# 以车重和马力预测燃油经济性
cars <- mtcars[, c("mpg", "wt", "hp")]
model <- lm(mpg ~ wt + hp, data = cars)

# 检查模型系数与拟合效果
round(coef(model), 3)
round(summary(model)$r.squared, 3)

# 预测一辆新车的每加仑行驶里程
vehicle <- data.frame(wt = 2.8, hp = 120)
predict(model, newdata = vehicle, interval = "confidence")
`
	d := openAgentContextFile(t, h, "regression.R", program)
	caret := strings.Index(program, "lm(")
	d.view.SetSelection(caret, caret)
	a.sendScience(p, datasession.Request{Op: "execute", Code: program, Complete: true})
	h.settleChain()
	if p.science.client == nil || len(p.science.objects) == 0 {
		t.Fatalf("failed to run R example: %s", p.science.console)
	}
	shot := func(name string) {
		t.Helper()
		h.redraw()
		h.settleChain()
		if err := h.driver.Advance(160 * time.Millisecond); err != nil {
			t.Fatal(err)
		}
		if err := window.Screenshot(filepath.Join(dir, "science-help-browser-"+name+"-light-zh-Hans.png")); err != nil {
			t.Fatal(err)
		}
	}
	// Load the actual package catalog, then follow its stats row.
	page := scienceHelpBrowserStats(t, h)
	v := &page.indexState
	h.clickLabeled(h.shared("desktop.science.helpIndex.filter"))
	h.typeText("lm")
	h.settleChain()
	lm := slices.IndexFunc(v.matches, func(i int) bool { return v.rows[i].key == "stats::lm" })
	if lm < 0 {
		t.Fatal("stats index does not contain lm")
	}
	v.list.Select(lm)
	v.list.ScrollIntoView(lm)
	shot("package")
	h.click(center(h.hit(v.list.RowID(lm))))
	scienceHelpBrowserPage(t, h, "topic", "stats", "lm")
	shot("topic")
	scienceHelpBrowserConsole(t, h, "??mean")
	results := scienceHelpBrowserPage(t, h, "search", "", "mean")
	if len(results.indexState.matches) == 0 {
		t.Fatal("empty R search index")
	}
	shot("search")
}
