//go:build vivahead && lithevisual

package workbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/integrations"
)

func TestVisualScienceJobs(t *testing.T) {
	dir := os.Getenv("LITHE_VISUAL_OUTPUT_DIR")
	if dir == "" {
		t.Skip("set LITHE_VISUAL_OUTPUT_DIR")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []struct{ theme, lang string }{{"light", "en"}, {"dark", "zh-Hans"}} {
		t.Run(mode.theme+"-"+mode.lang, func(t *testing.T) {
			h, window := scienceHarness(t, mode.theme, mode.lang)
			capture := func(state string) {
				t.Helper()
				h.redraw()
				h.settleChain()
				if err := window.Screenshot(filepath.Join(dir, "science-jobs-"+state+"-"+mode.theme+"-"+mode.lang+".png")); err != nil {
					t.Fatal(err)
				}
			}
			s := &h.app.project.science
			s.provider = &integrations.R
			for _, name := range []string{"flowers", "score", "groups", "test", "training", "weights"} {
				s.objects = append(s.objects, datasession.Object{Name: name, Type: "numeric"})
			}
			j := &s.jobs
			j.script.SetText("analysis/fit.R")
			j.directory.SetText("analysis")
			progress, elapsed := 65, 1530
			job := datasession.ScienceJob{
				ID: 1, Name: "fit.R", Path: "analysis/fit.R", Directory: "analysis", State: "running",
				LogReported: true, Log: "Reading data\nTraining set: 120 rows\nFitting model\n",
				Elapsed: &elapsed, Progress: &progress,
			}
			j.adopt(&job)
			j.syncSupply(s.objects)
			j.toggleSupply(j.supply[0].id)
			j.supplyReport = scienceJobOutcomes(j.supply, []datasession.ScienceJobImportObject{{Name: "flowers", Copied: true}})
			h.app.openToolWindow(itemScience)
			h.settleChain()
			h.clickLabeled(h.shared("desktop.science.job.title"))
			if !j.open {
				t.Fatal("console did not open background jobs")
			}
			capture("running")
			progress, elapsed = 100, 2610
			job.State = "finished"
			job.Log += "R-squared: 0.82\n"
			j.adopt(&job)
			j.setPreview([]datasession.ScienceJobImportObject{
				{Name: "score", Kind: "value", Conflict: true},
				{Name: "model", Kind: "value"},
				{Name: "predictions", Kind: "promise"},
				{Name: "coefficients", Kind: "value"},
				{Name: "residuals", Kind: "value"},
			}, false)
			j.toggleName(j.names[0].id)
			j.toggleName(j.names[1].id)
			capture("results")
		})
	}
}
