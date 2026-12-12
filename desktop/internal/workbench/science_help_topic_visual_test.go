//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
)

func TestVisualScienceHelpTopic(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		lang  i18n.Language
		dark  bool
		width int
	}{
		{"light-en", i18n.English, false, 490},
		{"dark-zh", i18n.Chinese, true, 378},
		{"narrow-en", i18n.English, true, 205},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := scienceHelpTopicSample()
			a, page := scienceHelpTopicPage(doc, tc.lang, tc.dark)
			window, err := headless.Open(ui.Configure(page, app.Config{Width: tc.width, Height: 478}), nil, headless.Options{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(window.Close)
			driver := window.Driver()
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			must(driver.Pump())
			shot := func(suffix string) {
				t.Helper()
				must(driver.Advance(160 * time.Millisecond))
				must(window.Screenshot(filepath.Join(dir, "science-help-topic-"+tc.name+suffix+".png")))
			}
			shot("")
			scienceHelpTopicClick(t, driver, i18n.Shared(tc.lang, "desktop.science.helpTopic.sections"))
			if !page.Overlay() {
				t.Fatal("expected section menu")
			}
			shot("-menu")
			scienceHelpTopicClick(t, driver, i18n.Shared(tc.lang, "desktop.science.helpTopic.examples"))
			shot("-examples")
			v := &a.project.science.panels.docs.topicState
			first, last := v.list.Visible()
			if first > v.sections[4] || last < v.sections[4] || a.project.science.client != nil {
				t.Fatalf("section jump missed the example row, visible %d..%d", first, last)
			}
			scienceHelpTopicClick(t, driver, i18n.Shared(tc.lang, "desktop.science.helpTopic.find"))
			must(driver.Type("speed"))
			must(driver.Pump())
			scienceHelpTopicClick(t, driver, i18n.Shared(tc.lang, "desktop.science.helpTopic.next"))
			shot("-find")
			if v.find.total != 4 || v.find.current != 1 || v.find.active != v.sections[4] {
				t.Fatal("find bar missed the example")
			}
		})
	}
}
