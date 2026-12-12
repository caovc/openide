package settingswindow

import (
	"strings"

	"github.com/caovc/openide/desktop/internal/scienceprefs"
	"github.com/vivaui/viva/ui"
)

const (
	tunaCRAN   = "https://mirrors.tuna.tsinghua.edu.cn/CRAN"
	ustcCRAN   = "https://mirrors.ustc.edu.cn/CRAN"
	customCRAN = "custom"
)

// Keep drafts local until Apply, independently of the interpreter path.
// Fields are checked on change, never by contacting a server while editing.
type scienceRepositories struct {
	mirror, extra                   ui.Field
	ready, hidden, conflict, custom bool
	checkedMirror, checkedExtra     string
	validation                      error
}

func (d *scienceRepositories) load(p scienceprefs.Preferences) {
	d.ready, d.conflict, d.custom = true, false, false
	// Do not render a credential-bearing URL imported from another client.
	_, err := p.Repositories()
	d.hidden = err != nil
	if d.hidden {
		d.mirror.SetText("")
		d.extra.SetText("")
		return
	}
	d.mirror.SetText(p.CRANMirror)
	d.extra.SetText(p.RRepositories)
}

func (d *scienceRepositories) dirty(p scienceprefs.Preferences) bool {
	return d.custom || d.mirror.Text() != p.CRANMirror || d.extra.Text() != p.RRepositories
}

func (d *scienceRepositories) sync(before, next scienceprefs.Preferences) {
	if !d.ready || before.CRANMirror == next.CRANMirror && before.RRepositories == next.RRepositories {
		return
	}
	if !d.dirty(before) || d.hidden && d.mirror.Text() == "" && d.extra.Text() == "" {
		d.load(next)
		return
	}
	if _, err := next.Repositories(); err != nil {
		d.conflict = true
		return
	}
	// Refresh untouched fields, preserving drafts in the other window.
	if !d.custom && d.mirror.Text() == before.CRANMirror {
		d.mirror.SetText(next.CRANMirror)
	}
	if d.extra.Text() == before.RRepositories {
		d.extra.SetText(next.RRepositories)
	}
	d.hidden = false
	d.conflict = d.dirty(next) && (d.conflict ||
		before.CRANMirror != next.CRANMirror && d.mirror.Text() != next.CRANMirror ||
		before.RRepositories != next.RRepositories && d.extra.Text() != next.RRepositories)
}

func (d *scienceRepositories) candidate(p scienceprefs.Preferences) (scienceprefs.Preferences, error) {
	p.CRANMirror, p.RRepositories = d.mirror.Text(), d.extra.Text()
	if d.custom && strings.TrimSpace(p.CRANMirror) == "" {
		return p, scienceprefs.ErrRepositoryURL
	}
	if d.checkedMirror != p.CRANMirror || d.checkedExtra != p.RRepositories {
		d.checkedMirror, d.checkedExtra = p.CRANMirror, p.RRepositories
		// log-exempt: 随输入实时重算的校验提示：不传递用户地址或发起网络请求。
		_, d.validation = p.Repositories()
	}
	return p, d.validation
}

func (w *window) applyRepositories(p scienceprefs.Preferences) {
	d := &w.science.repos
	// Store one root per line without changing unrelated fields or the
	// selected CRAN mirror when only the additional sources are edited.
	if p.CRANMirror != w.sess.values.Science.CRANMirror {
		p.CRANMirror = strings.Trim(p.CRANMirror, " ")
	}
	if p.RRepositories != w.sess.values.Science.RRepositories {
		p.RRepositories = strings.Join(ruleEntries(p.RRepositories), "\n")
	}
	w.setScience(p)
	d.load(w.sess.values.Science)
}
