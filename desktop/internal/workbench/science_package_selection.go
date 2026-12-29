package workbench

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// This list is only a view of the install draft. Its source versions are
// catalog hints. The platform package and dependencies are resolved by R.
type scienceInstallSelection struct {
	shown   bool
	list    ui.ListState
	rows    []scienceInstallRow
	draft   string
	index   *sciencePackageIndex
	rowBase uint32
	present int
}
type scienceInstallRow struct {
	name, installed, version, source string
	present                          bool
}

func (v *sciencePackageInstaller) observeInstalled(pkgs []datasession.Package) {
	if v.installed != nil && len(pkgs) == len(v.snapshot) && (len(pkgs) == 0 || &pkgs[0] == &v.snapshot[0]) {
		return
	}
	v.snapshot = pkgs
	v.installed = make(map[string]string, len(pkgs))
	for _, pkg := range pkgs {
		if _, seen := v.installed[pkg.Name]; !seen {
			v.installed[pkg.Name] = pkg.Version
		}
	}
	v.selection.rows = nil
}

func (v *sciencePackageInstaller) selectedRows(names []string) {
	q := &v.selection
	if len(names) == 0 {
		q.rows = nil
		q.shown = false
		return
	}
	if !q.shown || q.rows != nil && q.draft == v.input.Text() && q.index == v.index {
		return
	}
	q.index, q.draft, q.present = v.index, v.input.Text(), 0
	q.rowBase = scienceRowKeys(len(names))
	q.rows = make([]scienceInstallRow, 0, len(names))
	for _, name := range names {
		version, ok := v.installed[name]
		item := scienceInstallRow{name: name, installed: version, present: ok}
		if ok {
			q.present++
		}
		if v.index != nil {
			folded := strings.ToLower(name)
			// Match the case-sensitive name, using the sort order of the
			// index. A draft of up to 100 names never rescans all of CRAN.
			i, found := slices.BinarySearchFunc(v.index.entries, name, func(e sciencePackageEntry, target string) int {
				if order := cmp.Compare(e.folded, folded); order != 0 {
					return order
				}
				return cmp.Compare(e.Name, target)
			})
			if found {
				e := v.index.entries[i]
				item.version, item.source = e.Version, e.source
			}
		}
		q.rows = append(q.rows, item)
	}
	q.list.Select(-1)
	q.list.Key = func(i int) int { return scienceRowKey(q.rowBase, i) }
	q.list.Label = func(i int) string {
		if i < 0 || i >= len(q.rows) {
			return ""
		}
		return q.rows[i].name
	}
}

// Drop one row or only names found in the current library snapshot.
// Rebuild from validated unique names so repeated tokens cannot silently
// add the removed item back to the eventual install request.
func (v *sciencePackageInstaller) omit(name string) {
	q := &v.selection
	if !q.shown || v.input.GetEditor().CompositionActive() || q.draft != v.input.Text() || q.index != v.index {
		return
	}
	names := make([]string, 0, len(q.rows))
	for _, row := range q.rows {
		if row.name != name && (name != "" || !row.present) {
			names = append(names, row.name)
		}
	}
	if len(names) == len(q.rows) {
		return
	}
	value := strings.Join(names, ", ")
	if value != "" {
		value += ", "
		// Adding spaces after separators must not turn a valid long
		// paste into an over-limit draft when names are removed.
		if len(value) > installInputLimit {
			value = strings.Join(names, ",") + ","
		}
	}
	v.input.SetText(value)
	q.shown = value != ""
}

func (a *App) installSelected(c ui.C, v *sciencePackageInstaller) {
	q, lang := &v.selection, a.language()
	wide := c.AtLeast(ui.Width(400))
	showSource := c.AtLeast(ui.Width(300))
	composing := v.input.GetEditor().CompositionActive()
	skip, remove := false, ""
	text := func(c ui.C, value string, width float32) ui.Box {
		b := scienceCatalogText(c, value).FontSize(a.theme.Metrics.FontSizeS).Color(a.colors.Subtle)
		if width == 0 {
			return b.Grow(1).Basis(0).MinWidth(0)
		}
		return b.Width(width).Shrink(0)
	}
	header := func(c ui.C) {
		ui.Row(c).FillWidth().Height(24).PadX(10).Items(ui.Center).Gap(6).Children(func() {
			text(c, i18n.Shared(lang, "desktop.science.panels.packageName"), 0)
			text(c, i18n.Shared(lang, "desktop.science.install.installed"), 72)
			if showSource {
				text(c, i18n.Shared(lang, "desktop.science.install.sourceVersion"), 72)
			}
			if wide {
				text(c, i18n.Shared(lang, "desktop.science.install.sourceHost"), 120)
			}
			ui.Container(c).Width(shellHideSize)
		})
	}
	ui.Column(c).Fill().MinWidth(0).Children(func() {
		header(c.Part("header"))
		ui.Divider(c)
		ui.List(c.Part("rows"), &q.list, len(q.rows), func(row ui.ListRow) {
			r, k := q.rows[row.Index], row.C
			hint := i18n.Shared(lang, "desktop.science.install.candidate")
			if !wide && r.source != "" {
				hint = r.source + "\n" + hint
			}
			if !showSource && r.version != "" {
				hint = i18n.Shared(lang, "desktop.science.install.sourceVersion") + " " + r.version + "\n" + hint
			}
			a.scienceListRow(row).Gap(6).Tooltip(hint).Children(func() {
				text(k, r.name, 0).Mono().Weight(gfx.WeightMedium).Color(a.colors.Text)
				installed, version, source := r.installed, r.version, r.source
				if installed == "" {
					installed = "—"
				}
				if version == "" {
					version = i18n.Shared(lang, "desktop.science.install.absent")
				}
				if source == "" {
					source = "—"
				}
				text(k, installed, 72)
				if showSource {
					text(k, version, 72)
				}
				if wide {
					text(k, source, 120)
				}
				label := i18n.SharedFormat(lang, "desktop.science.install.omit", map[string]string{"name": r.name})
				id := k.Canvas().Tree().Feature("science-install-omit").At(q.list.Key(row.Index))
				if ui.Button(k.Part("omit"), label).Hit(id, label).Icon(icons.X).IconOnly().Ghost().Disabled(composing).Size(shellHideSize, shellHideSize).Tooltip(label).Clicked() {
					remove = r.name
				}
			})
		}).Label(i18n.Shared(lang, "desktop.science.install.preview")).FillWidth().Grow(1).MinHeight(0).Scrollbars()
		if q.present > 0 {
			ui.Divider(c)
			label := i18n.SharedFormat(lang, "desktop.science.install.excludeInstalled", map[string]string{"count": strconv.Itoa(q.present)})
			id := c.Canvas().Tree().Feature("science-install-skip").At(scienceRowKey(q.rowBase, 0))
			skip = ui.Button(c.Part("skip"), label).Hit(id, label).Icon(icons.ListFilter).Small().Ghost().Disabled(composing).Tooltip(i18n.Shared(lang, "desktop.science.install.excludeHint")).Clicked()
		}
	})
	if skip || remove != "" {
		v.omit(remove)
	}
}
