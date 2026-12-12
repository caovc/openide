package settingswindow

import (
	"context"
	"errors"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/scienceprefs"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

// Preferences belong to the application. Each path has its own editable
// draft and task so checking one never publishes the other page's draft.
type scienceSettings struct {
	changed atomic.Pointer[scienceprefs.Preferences]
	repos   scienceRepositories
	r, sas  sciencePath
	windows bool
	browse  func(app.OpenFileOptions) ([]string, error)
	find    func(context.Context, *integrations.Provider) (string, error)
}

func newScienceSettings() scienceSettings {
	return scienceSettings{
		windows: runtime.GOOS == "windows",
		browse:  app.OpenFiles,
		find:    datasession.DiscoverExecutable,
	}
}

type sciencePath struct {
	input                              ui.Field
	ready, conflict, applied           bool
	resolved                           string
	probeFailed, invalid, browseFailed bool
	work                               *scienceCheck
	effect                             *ui.EffectState[string, *scienceCheck]
}

type scienceCheck struct {
	path  string
	apply bool
}

func (s *scienceSettings) draft(page pageID) *sciencePath {
	if page == pageR {
		return &s.r
	}
	return &s.sas
}

func scienceExecutable(prefs scienceprefs.Preferences, page pageID) string {
	if page == pageR {
		return prefs.Rscript
	}
	return prefs.SASExecutable
}

// ScienceChanged delivers the newest preferences to the settings thread.
func (c *Controller) ScienceChanged(value scienceprefs.Preferences) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if w := c.current; w != nil {
		w.science.changed.Store(&value)
		w.inv.Invalidate()
	}
}

func (w *window) syncScience() {
	value := w.science.changed.Swap(nil)
	if value == nil {
		return
	}
	before := w.sess.values.Science
	w.sess.values.Science = *value
	w.science.repos.sync(before, *value)
	for _, page := range [...]pageID{pageR, pageSAS} {
		d := w.science.draft(page)
		old, next := scienceExecutable(before, page), scienceExecutable(*value, page)
		if !d.ready || old == next {
			continue
		}
		// An edit made elsewhere supersedes any validation in flight. Keep
		// the typed draft until the user explicitly reapplies or drops it.
		d.conflict = d.input.Text() != old && d.input.Text() != next
		if !d.conflict {
			d.input.SetText(next)
		}
		d.invalid, d.browseFailed, d.applied = false, false, false
		d.work, d.effect = nil, nil
		if page == pageR || w.science.windows {
			w.checkSciencePath(page, next, false)
		}
	}
}

func (w *window) setScience(next scienceprefs.Preferences) {
	before := w.sess.values.Science
	set := w.ctrl.opts.SetScience
	if before == next || set == nil || w.sess.finished.Load() {
		return
	}
	w.sess.values.Science = next
	set(before, next)
}

func (w *window) resetScience() {
	if w.ctrl.opts.SetScience == nil || w.sess.finished.Load() {
		return
	}
	w.science.r, w.science.sas = sciencePath{}, sciencePath{}
	w.science.repos = scienceRepositories{}
	w.setScience(scienceprefs.Preferences{})
}

// The startup resolver can query RHOME. Even an explicitly selected path
// may reside on a slow volume, so both checks run outside the window thread.
func (w *window) checkSciencePath(page pageID, path string, apply bool) {
	d := w.science.draft(page)
	if d.work != nil || w.sess.finished.Load() || page == pageSAS && !w.science.windows {
		return
	}
	if d.effect == nil {
		provider := &integrations.R
		if page == pageSAS {
			provider = &integrations.SAS
		}
		find := w.science.find
		d.effect = ui.NewEffectKeyed[string, *scienceCheck](func(ctx context.Context, work *scienceCheck) (string, error) {
			if work.path != "" {
				return work.path, scienceprefs.ValidateExecutable(work.path)
			}
			ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			return find(ctx, provider)
		})
	}
	d.work = &scienceCheck{path: path, apply: apply}
	w.inv.Invalidate()
}

func (s *scienceSettings) declare(c ui.C) {
	for _, d := range [...]*sciencePath{&s.r, &s.sas} {
		if d.work != nil {
			ui.Effect(c, d.effect, d.work)
		}
	}
}

func (w *window) takeScience() {
	for _, page := range [...]pageID{pageR, pageSAS} {
		d := w.science.draft(page)
		if d.work == nil {
			continue
		}
		resolved, err, done := d.effect.Take()
		if !done {
			continue
		}
		job := d.work
		d.work = nil
		if w.sess.finished.Load() || errors.Is(err, context.Canceled) {
			continue
		}
		if job.apply && d.input.Text() != job.path {
			continue
		}
		// log-exempt: 预期的缺失：尚未安装的可选解释器是正常的自动检测结果。
		if err != nil && !errors.Is(err, datasession.ErrUnavailable) {
			// A filesystem error may contain the user's full path.
			w.reportEssentialsFailure("science_executable", errors.New("executable check failed"))
		}
		if job.path == "" {
			d.resolved = resolved
			d.probeFailed = err != nil && !errors.Is(err, datasession.ErrUnavailable)
		} else if !job.apply {
			d.probeFailed = err != nil
		} else if err != nil {
			d.invalid = true
			continue
		}
		// Clearing a custom path always restores discovery, even when no
		// interpreter is currently installed.
		if job.apply {
			prefs := w.sess.values.Science
			if page == pageR {
				prefs.Rscript = job.path
			} else {
				prefs.SASExecutable = job.path
			}
			w.setScience(prefs)
			d.edit()
			d.applied = true
			if job.path != "" {
				d.probeFailed = false
			}
		}
	}
}

func (d *sciencePath) edit() {
	d.conflict, d.invalid, d.browseFailed, d.applied = false, false, false, false
}
