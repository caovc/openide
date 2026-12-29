package workbench

import (
	"cmp"
	"context"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/caovc/openide/desktop/internal/cranindex"
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/scienceprefs"
	"github.com/vivaui/viva/ui"
)

const (
	installBatchLimit = 100
	installInputLimit = 32 << 10
)

type sciencePackageEntry struct {
	cranindex.Package
	folded, source string
}

type sciencePackageIndex struct {
	entries     []sciencePackageEntry
	unavailable int
}

type sciencePackageInstaller struct {
	// Only immutable, public repository metadata crosses the worker boundary.
	// Keystrokes, installed packages, project paths and the active R session
	// are never sent to the repository.
	repositories []string
	index        *sciencePackageIndex
	updated      time.Time
	ticket       *bool
	cancel       context.CancelFunc
	fetch        func(context.Context, string) ([]cranindex.Package, error)
	input        ui.Field
	list         ui.ListState
	filtered     *sciencePackageIndex
	rowBase      uint32
	confirm      scienceInstallChoice
	applied      string
	matches      []int
	installed    map[string]string
	snapshot     []datasession.Package
	selection    scienceInstallSelection
	sources      *sciencePackageSourceDialog
}

// A confirmation belongs to the exact batch, destination and session
// presented to the user, including a change while a mouse button is down.
type scienceInstallChoice struct {
	id                uint32
	client            *datasession.Client
	generation, trust uint64
	input             string
	repositories      []string
	enabled           bool
}

func (b *scienceInstallChoice) matches(p *project, input string, repos []string, enabled bool) bool {
	return b.id != 0 && b.client == p.science.client && b.generation == p.science.rGeneration && b.trust == p.trust.revision && b.enabled == enabled && b.input == input && slices.Equal(b.repositories, repos)
}

func (v *sciencePackageInstaller) choice(p *project, repos []string, enabled bool) scienceInstallChoice {
	input := v.input.Text()
	if !v.confirm.matches(p, input, repos, enabled) {
		v.confirm = scienceInstallChoice{id: scienceRowKeys(1), client: p.science.client, generation: p.science.rGeneration, trust: p.trust.revision, input: input, repositories: slices.Clone(repos), enabled: enabled}
	}
	return v.confirm
}

func packageSeparators(r rune) bool {
	return unicode.IsSpace(r) || strings.ContainsRune(",;，、；", r)
}

// Validate the entire input before creating a single install request. A
// missing index is not an error: projects can have their own private repos.
func scienceInstallNames(input string) (names []string, bad string, over bool) {
	if len(input) > installInputLimit {
		return nil, "", true
	}
	seen := make(map[string]bool)
	for _, name := range strings.FieldsFunc(input, packageSeparators) {
		if !validSciencePackageEnvironment("package:" + name) {
			return nil, name, false
		}
		if !seen[name] {
			if len(names) == installBatchLimit {
				return nil, "", true
			}
			seen[name] = true
			names = append(names, name)
		}
	}
	return names, "", false
}

func scienceInstallRequest(input string, repositories []string) (datasession.Request, bool) {
	names, _, _ := scienceInstallNames(input)
	if len(names) == 0 {
		return datasession.Request{}, false
	}
	req := datasession.Request{Op: "install", Repositories: repositories}
	if len(names) == 1 {
		req.Name = names[0]
	} else {
		req.Names = names
	}
	return req, true
}

func scienceIndexSources(repos []string) []string {
	if len(repos) == 0 {
		return []string{scienceprefs.DefaultCRAN}
	}
	return repos
}

func (v *sciencePackageInstaller) stop() {
	v.confirm = scienceInstallChoice{}
	v.installed, v.snapshot = nil, nil
	v.selection = scienceInstallSelection{}
	v.ticket = nil
	if v.cancel != nil {
		v.cancel()
		v.cancel = nil
	}
}

// Keep the first copy of each case-sensitive name in repository order. This
// is a source index for discovery. R resolves platform versions on install.
func fetchSciencePackageIndex(ctx context.Context, repos []string, fetch func(context.Context, string) ([]cranindex.Package, error)) *sciencePackageIndex {
	results := make([][]cranindex.Package, len(repos))
	var wg sync.WaitGroup
	semaphore := make(chan struct{}, 3)
	for i, repo := range repos {
		wg.Go(func() {
			select {
			case semaphore <- struct{}{}:
				defer func() { <-semaphore }()
			case <-ctx.Done():
				return
			}
			if pkgs, err := fetch(ctx, repo); err == nil {
				results[i] = pkgs
			}
		})
	}
	wg.Wait()
	out := &sciencePackageIndex{}
	seen := make(map[string]bool)
	for i, items := range results {
		if len(items) == 0 {
			out.unavailable++
			continue
		}
		source, _ := url.Parse(repos[i])
		for _, item := range items {
			if seen[item.Name] {
				continue
			}
			seen[item.Name] = true
			out.entries = append(out.entries, sciencePackageEntry{Package: item, folded: strings.ToLower(item.Name), source: source.Host})
		}
	}
	slices.SortFunc(out.entries, func(a, b sciencePackageEntry) int {
		if c := cmp.Compare(a.folded, b.folded); c != 0 {
			return c
		}
		return cmp.Compare(a.Name, b.Name)
	})
	return out
}

func (a *App) refreshSciencePackageIndex(p *project, force bool) {
	if p == nil || a.project != p || !p.trust.allowed() || p.ctx == nil || p.ctx.Err() != nil ||
		p.science.panels.pending.Op != "install" {
		return
	}
	v := &p.science.panels.installer
	repos, err := a.settings.Science.Repositories()
	if err != nil {
		v.stop()
		v.index = nil
		v.repositories = nil
		return
	}
	repos = scienceIndexSources(repos)
	if !slices.Equal(repos, v.repositories) {
		v.stop()
		v.index = nil
		v.repositories = repos
	} else if v.cancel != nil || !force && v.index != nil && len(v.index.entries) > 0 && time.Since(v.updated) < 30*time.Minute {
		return
	}
	fetch := v.fetch
	if fetch == nil {
		fetch = cranindex.Fetch
	}
	token := new(bool)
	v.ticket = token
	v.cancel = a.background(p, 45*time.Second, func(ctx context.Context) func(*App) {
		index := fetchSciencePackageIndex(ctx, repos, fetch)
		return func(a *App) {
			if v.ticket != token || v.cancel == nil || p.science.panels.pending.Op != "install" || !slices.Equal(repos, v.repositories) {
				return
			}
			v.cancel = nil
			if len(index.entries) == 0 && v.index != nil && len(v.index.entries) > 0 {
				index.entries = v.index.entries
			} else {
				v.updated = time.Now()
			}
			v.index = index
		}
	})
}

func (a *App) startSciencePackageInstall(p *project, draft string) {
	v := &p.science.panels.installer
	v.stop()
	v.input = ui.Field{}
	v.input.SetText(draft)
	v.selection = scienceInstallSelection{}
	v.observeInstalled(p.science.packages)
	v.filtered, v.applied, v.matches = nil, "", nil
	v.list = ui.ListState{}
	v.list.Key = func(i int) int { return scienceRowKey(v.rowBase, v.matches[i]) }
	v.list.Name = func(i int) string {
		if v.index == nil || i < 0 || i >= len(v.matches) {
			return ""
		}
		return v.index.entries[v.matches[i]].Name
	}
	v.list.Label = v.list.Name
	p.science.panels.pending = datasession.Request{Op: "install", Name: draft}
	a.refreshSciencePackageIndex(p, false)
}

func scienceInstallFragment(text string) (string, string) {
	i := strings.LastIndexFunc(text, packageSeparators)
	if i < 0 {
		return "", text
	}
	// Skip the whole separator, including Chinese punctuation.
	tail := strings.TrimLeftFunc(text[i:], packageSeparators)
	return text[:len(text)-len(tail)], tail
}

func (v *sciencePackageInstaller) filter() {
	input := v.input.Text()
	if v.filtered == v.index && v.applied == input && (v.index != nil || len(v.matches) == 0) {
		return
	}
	if v.filtered != v.index && v.index != nil {
		v.rowBase = scienceRowKeys(len(v.index.entries))
	}
	v.filtered, v.applied = v.index, input
	v.matches = v.matches[:0]
	v.list.Select(-1)
	v.list.ScrollTo(0, ui.ListStart)
	if v.index == nil || len(input) > installInputLimit {
		return
	}
	prefix, query := scienceInstallFragment(input)
	selected := make(map[string]bool)
	for _, name := range strings.FieldsFunc(prefix, packageSeparators) {
		selected[name] = true
	}
	needle := strings.ToLower(query)
	var contains []int
	for i, e := range v.index.entries {
		if selected[e.Name] {
			continue
		}
		if strings.HasPrefix(e.folded, needle) {
			v.matches = append(v.matches, i)
		} else if strings.Contains(e.folded, needle) {
			contains = append(contains, i)
		}
	}
	v.matches = append(v.matches, contains...)
}

func (v *sciencePackageInstaller) choose(i int) bool {
	if v.index == nil || v.index != v.filtered || i < 0 || i >= len(v.matches) || v.input.Text() != v.applied {
		return false
	}
	prefix, _ := scienceInstallFragment(v.applied)
	name := v.index.entries[v.matches[i]].Name
	v.input.SetText(prefix + name + ", ")
	return true
}
