package workbench

import (
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

type sciencePackageScope uint8

const (
	packageAll sciencePackageScope = iota
	packageAttached
	packageNamespaceOnly
	packageUpgradable
)

// Each R session keeps its own repository snapshot. A plain refresh does
// not contact a repository or turn an absent index into "up to date".
type sciencePackageUpdates struct {
	scope          sciencePackageScope
	client         *datasession.Client
	trust          uint64
	sources        []string
	mirror, other  string
	index          []datasession.PackageUpdate
	byName         map[string]datasession.PackageUpdate
	checked        time.Time
	stale, offline bool
	results        []datasession.PackageUpgrade
	dialog         *scienceUpgradeDialog
}

type scienceUpgradeStep uint8

const (
	upgradeChoose scienceUpgradeStep = iota
	upgradeReview
	upgradeResults
)

type scienceUpgradeDialog struct {
	open       bool
	generation uint64
	token      uint64
	step       scienceUpgradeStep
	operation  string
	retry      bool
	problem    string
	list       ui.ListState
	query      string
	shown      []int
	checked    map[string]bool
	names      []string
	plan       []datasession.PackageUpgrade
	approval   int
}

var sciencePackageToken atomic.Uint64

func (u *sciencePackageUpdates) matches(pkg datasession.Package) bool {
	switch u.scope {
	case packageAttached:
		return pkg.Loaded
	case packageNamespaceOnly:
		return pkg.NamespaceOnly && !pkg.Loaded
	case packageUpgradable:
		update, ok := u.byName[pkg.Name]
		return ok && update.Version == pkg.Version
	}
	return true
}

// An R command (including a script run under the debugger) can attach or
// detach a package without using the Packages pane. Use the same validated
// environments as Variables. Preserve the immutable list and its scroll
// position when nothing changed, and never trigger a repository lookup.
func (u *sciencePackageUpdates) receivePackages(installed *[]datasession.Package, reply *datasession.Response) {
	if reply.Packages != nil {
		*installed = reply.Packages
		u.reconcile(*installed)
		return
	}
	if reply.Environments == nil || len(*installed) == 0 {
		return
	}
	loaded := make(map[string]bool, len(reply.Environments))
	for _, label := range reply.Environments {
		if name, ok := strings.CutPrefix(label, "package:"); ok {
			loaded[name] = true
		}
	}
	namespaces := make(map[string]bool, len(reply.Namespaces))
	for _, name := range reply.Namespaces {
		namespaces[name] = true
	}
	var next []datasession.Package
	for i, pkg := range *installed {
		attached := loaded[pkg.Name]
		namespaceOnly := !attached && namespaces[pkg.Name]
		if reply.Namespaces == nil && !attached && !pkg.Loaded {
			namespaceOnly = pkg.NamespaceOnly
		}
		if attached != pkg.Loaded || namespaceOnly != pkg.NamespaceOnly {
			if next == nil {
				next = slices.Clone(*installed)
			}
			next[i].Loaded, next[i].NamespaceOnly = attached, namespaceOnly
		}
	}
	if next != nil {
		*installed = next
		u.reconcile(next)
	}
}

// Reconcile with the latest installed snapshot after loading, removing or
// updating a package. A new version must never inherit the old check box.
func (u *sciencePackageUpdates) reconcile(installed []datasession.Package) {
	if u.index == nil {
		return
	}
	current := make(map[string]datasession.Package, len(installed))
	for _, pkg := range installed {
		current[pkg.Name] = pkg
	}
	u.byName = make(map[string]datasession.PackageUpdate, len(u.index))
	kept := u.index[:0]
	for _, update := range u.index {
		if pkg, ok := current[update.Name]; ok && pkg.Version == update.Version {
			update.Loaded, update.NamespaceOnly = pkg.Loaded, pkg.NamespaceOnly
			kept = append(kept, update)
			u.byName[update.Name] = update
		}
	}
	changed := len(kept) != len(u.index)
	u.index = kept
	if changed && u.dialog != nil && u.dialog.step == upgradeChoose {
		for name := range u.dialog.checked {
			if _, ok := u.byName[name]; !ok {
				delete(u.dialog.checked, name)
			}
		}
		u.dialog.filter(u.index, u.dialog.query)
	}
}

func (u *sciencePackageUpdates) validFor(p *project) bool {
	return u.client == p.science.client && p.trust.allowed() && u.trust == p.trust.revision
}

func (v *sciencePanels) discardPackageUpdates() {
	v.updates = sciencePackageUpdates{}
	v.packages.snapshot, v.packages.indices = nil, nil
	if v.pending.Op == "upgrade" {
		v.pending = datasession.Request{}
	}
}

func (v *sciencePanels) closePackageUpdates() {
	v.updates.dialog = nil
	if v.pending.Op == "upgrade" {
		v.pending = datasession.Request{}
	}
}

func (d *scienceUpgradeDialog) filter(index []datasession.PackageUpdate, query string) {
	d.query = query
	d.list = ui.ListState{}
	d.shown = d.shown[:0]
	needle := strings.ToLower(strings.TrimSpace(query))
	for i, update := range index {
		if needle == "" || strings.Contains(strings.ToLower(update.Name), needle) {
			d.shown = append(d.shown, i)
		}
	}
}

func (d *scienceUpgradeDialog) check(name string, value bool) {
	if !value {
		delete(d.checked, name)
	} else if len(d.checked) < installBatchLimit {
		d.checked[name] = true
	}
}

func (d *scienceUpgradeDialog) selection(index []datasession.PackageUpdate) []string {
	names := make([]string, 0, len(d.checked))
	for _, update := range index {
		if d.checked[update.Name] {
			names = append(names, update.Name)
		}
	}
	return names
}

func sciencePackageFailures(items []datasession.PackageUpgrade) []string {
	var names []string
	for _, item := range items {
		if item.Status == "failed" || item.Status == "read-only" {
			names = append(names, item.Name)
		}
	}
	return names
}

func (d *scienceUpgradeDialog) readyCount() int {
	n := 0
	for _, item := range d.plan {
		if item.Status == "planned" {
			n++
		}
	}
	return n
}

// Keep repository credentials, query parameters and fragments out of
// controls and tooltips, including repositories configured from R itself.
func sciencePackageOrigin(raw string) string {
	if raw == "" {
		return "—"
	}
	source, err := url.Parse(raw)
	if err != nil || source.Opaque != "" && source.Scheme != "file" {
		return "…"
	}
	source.User, source.RawQuery, source.Fragment, source.ForceQuery = nil, "", "", false
	return source.String()
}

func (a *App) openSciencePackageUpdates(p *project, refresh bool, single string) {
	if a.project != p || p == nil || p.science.active() != &integrations.R || p.scienceProfile() != &integrations.R || p.science.busy || p.science.panels.pending.Op != "" {
		return
	}
	s := &p.science
	generation, client := s.rGeneration, s.client
	a.requireProjectTrust(p, func() {
		if a.project != p || p.ctx == nil || p.ctx.Err() != nil || p.standalone || p.remote != nil || !p.trust.allowed() ||
			generation != s.rGeneration || client != s.client || s.busy || s.panels.pending.Op != "" || s.active() != &integrations.R || p.scienceProfile() != &integrations.R {
			return
		}
		repos, err := a.settings.Science.Repositories()
		if err != nil {
			a.notifyError(i18n.Shared(a.language(), "desktop.science.install.invalidSource"))
			return
		}
		v := &s.panels
		u := &v.updates
		if !u.validFor(p) || !slices.Equal(u.sources, repos) {
			v.discardPackageUpdates()
		}
		u.client, u.trust, u.sources = s.client, p.trust.revision, repos
		u.mirror, u.other = a.settings.Science.CRANMirror, a.settings.Science.RRepositories
		d := &scienceUpgradeDialog{open: true, generation: generation, checked: make(map[string]bool)}
		d.filter(u.index, "")
		u.dialog = d
		v.pending = datasession.Request{Op: "upgrade"}
		switch {
		case single != "":
			if _, ok := u.byName[single]; ok {
				d.check(single, true)
			}
			a.reviewSciencePackageUpdates(p, d, []string{single}, false)
		case refresh:
			a.checkSciencePackageUpdates(p, d)
		case u.index == nil && len(u.results) > 0:
			d.step = upgradeResults
		}
	})
}

func (a *App) currentPackageUpdates(p *project, d *scienceUpgradeDialog) bool {
	if p == nil || a.project != p || d == nil || !d.open || p.ctx == nil || p.ctx.Err() != nil || p.standalone || p.remote != nil {
		return false
	}
	s := &p.science
	return s.active() == &integrations.R && p.scienceProfile() == &integrations.R && s.rGeneration == d.generation &&
		s.panels.pending.Op == "upgrade" && s.panels.updates.dialog == d && s.panels.updates.validFor(p)
}

func (a *App) sendSciencePackageUpdate(p *project, d *scienceUpgradeDialog, operation string, req datasession.Request) {
	if !a.currentPackageUpdates(p, d) || p.science.busy || d.operation != "" {
		return
	}
	u := &p.science.panels.updates
	repos, err := a.settings.Science.Repositories()
	if err != nil || !slices.Equal(repos, u.sources) {
		a.operationRejected("science_packages", "changed_source")
		d.problem = i18n.Shared(a.language(), "desktop.science.install.changed")
		d.approval = 0
		return
	}
	req.PackageToken, req.Repositories, req.Silent = sciencePackageToken.Add(1), repos, true
	d.operation, d.token, d.problem = operation, req.PackageToken, ""
	a.sendScience(p, req)
	u.client = p.science.client
}

func (a *App) checkSciencePackageUpdates(p *project, d *scienceUpgradeDialog) {
	a.sendSciencePackageUpdate(p, d, "check", datasession.Request{Op: "packages", CheckUpdates: true})
}

func (a *App) reviewSciencePackageUpdates(p *project, d *scienceUpgradeDialog, names []string, retry bool) {
	if !a.currentPackageUpdates(p, d) || d.operation != "" || p.science.busy || len(names) == 0 || len(names) > installBatchLimit {
		return
	}
	for _, name := range names {
		if !validSciencePackageEnvironment("package:" + name) {
			return
		}
	}
	d.plan, d.approval, d.names, d.retry = nil, 0, slices.Clone(names), retry
	a.sendSciencePackageUpdate(p, d, "plan", datasession.Request{Op: "upgrade", Names: d.names, Plan: true})
}

func (a *App) applySciencePackageUpdates(p *project, d *scienceUpgradeDialog, id int) {
	if !a.currentPackageUpdates(p, d) || d.operation != "" || d.step != upgradeReview || id == 0 || d.approval != id || d.readyCount() == 0 {
		return
	}
	req := datasession.Request{Op: "upgrade", UpgradePlan: id, RetryFailed: d.retry}
	if d.retry {
		if !slices.Equal(d.names, sciencePackageFailures(p.science.panels.updates.results)) {
			return
		}
	} else {
		req.Names = d.names
	}
	a.sendSciencePackageUpdate(p, d, "apply", req)
}

func (d *scienceUpgradeDialog) validRows(rows []datasession.PackageUpgrade, plan bool) bool {
	if len(rows) == 0 || len(rows) != len(d.names) || !plan && len(d.plan) != len(rows) {
		return false
	}
	for i, row := range rows {
		if row.Name != d.names[i] || row.Library == "" || row.Library != rows[0].Library {
			return false
		}
		switch row.Status {
		case "planned", "upgraded", "failed":
			if plan != (row.Status == "planned") || row.Version == "" || row.Available == "" || row.Repository == "" {
				return false
			}
		case "current", "missing", "unavailable", "read-only", "restart", "unsupported-source", "unsupported-renv":
		default:
			return false
		}
		if !plan {
			before := d.plan[i]
			if before.Repository != row.Repository || before.Version != row.Version || before.Available != row.Available || before.Library != row.Library ||
				before.Status == "planned" && row.Status != "upgraded" && row.Status != "failed" ||
				before.Status != "planned" && row.Status != before.Status {
				return false
			}
		}
	}
	return true
}

func (u *sciencePackageUpdates) finish(rows []datasession.PackageUpgrade, retry bool) {
	if !retry {
		u.results = rows
		return
	}
	// The R retry returns failed packages only. Retain earlier successes.
	for i, old := range u.results {
		for _, row := range rows {
			if old.Name == row.Name {
				u.results[i] = row
				break
			}
		}
	}
}

func (a *App) receiveSciencePackageUpdates(p *project, req datasession.Request, r datasession.Response) {
	v, lang := &p.science.panels, a.language()
	u := &v.updates
	d := u.dialog
	if !a.currentPackageUpdates(p, d) || d.token != req.PackageToken || d.operation == "" {
		return
	}
	operation := d.operation
	d.operation, d.token = "", 0
	if operation == "apply" {
		d.approval = 0
	}
	repos, err := a.settings.Science.Repositories()
	switch {
	case err != nil || !slices.Equal(repos, u.sources) || !slices.Equal(repos, req.Repositories):
		d.problem = i18n.Shared(lang, "desktop.science.install.changed")
	case r.ErrorCode == "upgradePlanChanged":
		d.problem = i18n.Shared(lang, "desktop.science.updates.changed")
	case !r.OK || r.Interrupted:
		d.problem = i18n.Shared(lang, "desktop.science.updates.invalid")
		if r.Error != "" {
			d.problem = truncateDisplayText(r.Error, 320)
		}
	case operation == "check" && req.Op == "packages" && req.CheckUpdates:
		stamp, err := time.Parse(time.RFC3339, r.PackageIndexTime)
		u.offline = r.PackageIndexError != ""
		if err != nil || r.Updates == nil {
			u.stale, u.offline = true, true
		} else {
			u.index, u.checked, u.stale = r.Updates, stamp, r.PackageIndexStale
			u.reconcile(r.Packages)
		}
		for name := range d.checked {
			if _, ok := u.byName[name]; !ok {
				delete(d.checked, name)
			}
		}
		d.step = upgradeChoose
		d.filter(u.index, d.query)
		v.packages.snapshot, v.packages.indices = nil, nil
	case operation == "plan" && req.Plan && r.UpgradePlan > 0 && d.validRows(r.Upgrades, true):
		d.approval, d.plan, d.step, d.list = r.UpgradePlan, r.Upgrades, upgradeReview, ui.ListState{}
	case operation == "apply" && !req.Plan && d.validRows(r.Upgrades, false):
		u.finish(r.Upgrades, d.retry)
		d.step, d.list, d.retry = upgradeResults, ui.ListState{}, false
		clear(d.checked)
		d.query = ""
	default:
		d.problem = i18n.Shared(lang, "desktop.science.updates.invalid")
	}
	if d.problem != "" {
		a.operationRejected("science_packages", "review_failed")
	}
}
