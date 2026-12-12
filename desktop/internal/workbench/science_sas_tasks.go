package workbench

import (
	"slices"
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/caovc/openide/integrations/sascode"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// A task operates on a snapshot of its source fields. Loading the schema of
// a join partner cannot change which left-hand fields are selected.
type sasTaskView struct {
	selected string
	objects  []datasession.Object
	tables   []string
	task     *sasTaskDraft
}

type sasTaskDraft struct {
	open, browsing, confirmed bool
	destination, reviewedCode string
	spec                      sascode.Task
	partner                   string
	labels                    []string
	columns, numeric, right   []int
	preview                   scienceTranscript
	validation                *sasQueryValidation
}

type sasTaskChoice struct {
	mode, proc string
	icon       gfx.Icon
}

func (v *sasTaskView) sources(objects []datasession.Object) {
	if len(objects) != len(v.objects) || len(objects) > 0 && &objects[0] != &v.objects[0] {
		v.objects = objects
		v.tables = nil
		for _, o := range objects {
			if o.Table {
				v.tables = append(v.tables, o.Name)
			}
		}
		if len(v.tables) > 0 && !slices.Contains(v.tables, v.selected) {
			v.selected = v.tables[0]
		}
	}
}

func (a *App) openSASTask(p *project, name, mode string) {
	if p == nil || p != a.project || p.science.active() != &integrations.SAS || p.science.busy {
		return
	}
	v := &p.science.sasTaskView
	v.sources(p.science.objects)
	if name != "" {
		v.selected = name
		if !slices.Contains(v.tables, name) {
			v.tables = append(v.tables, name)
		}
	}
	if mode != "import" && v.selected == "" {
		return
	}
	d := &sasTaskDraft{open: true}
	d.preview.wrap = true
	d.spec.Mode = mode
	if mode != "import" {
		d.spec.Source.Name = v.selected
	}
	switch mode {
	case "sort":
		d.spec.Target = "WORK.SORTED"
	case "import":
		d.spec.Target = "WORK.IMPORTED"
	case "chart":
		d.spec.Chart = "histogram"
	}
	v.task = d
	if p.scienceLayout.expanded != "" {
		p.scienceLayout.expanded = itemSciencePackages
	}
	a.openToolWindow(itemSciencePackages)
	// This is an explicit task activation. Repainting the dialog never
	// submits a metadata request or starts the local COM workspace.
	d.acceptSchema(&p.science)
	if !d.ready() {
		a.sendScience(p, datasession.Request{Op: "schema", Name: v.selected})
	}
}

func (d *sasTaskDraft) ready() bool {
	switch d.spec.Mode {
	case "contents", "export", "import":
		return true
	}
	return len(d.spec.Source.Columns) > 0
}

func (d *sasTaskDraft) acceptSchema(s *scienceState) {
	if len(s.schema) == 0 || s.schemaName == "" {
		return
	}
	t := &d.spec
	source := !d.ready() && strings.EqualFold(t.Source.Name, s.schemaName)
	partner := d.ready() && t.Join.Kind != "" && len(t.Join.Table.Columns) == 0 && strings.EqualFold(d.partner, s.schemaName)
	if !source && !partner {
		return
	}
	columns := make([]sascode.Column, len(s.schema))
	for i, c := range s.schema {
		columns[i] = sascode.Column{Name: c.Name, Numeric: strings.EqualFold(c.Type, "numeric")}
		n := len(d.labels) + 1
		label := gridText(c.Name)
		if c.Label != "" && c.Label != c.Name {
			label += "  ·  " + gridText(c.Label)
		}
		if partner {
			label = "b." + label
			d.right = append(d.right, i+1)
		}
		d.labels = append(d.labels, label)
		d.columns = append(d.columns, n)
		if columns[i].Numeric {
			d.numeric = append(d.numeric, n)
		}
	}
	if partner {
		t.Join.Table = sascode.Table{Name: d.partner, Columns: columns}
		if k, ok := d.nextJoinKey(); ok {
			t.Join.Left, t.Join.Right = k.Left, k.Right
		} else {
			t.Join.Left, t.Join.Right = 1, 1
		}
		return
	}
	t.Source.Columns = columns
	switch t.Mode {
	case "sort":
		t.Sort = []sascode.SortKey{{Column: 1}}
	case "frequency":
		t.X = 1
	case "correlation":
		t.Columns = slices.Clone(d.numeric[:min(2, len(d.numeric))])
	case "regression":
		if len(d.numeric) > 0 {
			t.Y = d.numeric[0]
		}
		if len(d.numeric) > 1 {
			t.Columns = []int{d.numeric[1]}
		}
	case "chart":
		if len(d.numeric) > 0 {
			t.X = d.numeric[0]
		} else {
			t.Chart, t.X = "bar", 1
		}
		if len(d.numeric) > 1 {
			t.Y = d.numeric[1]
		}
	}
}

func (d *sasTaskDraft) discardPartner() {
	t := &d.spec
	count := len(t.Source.Columns)
	d.right = nil
	d.columns, d.labels = d.columns[:count], d.labels[:count]
	joined := func(n int) bool { return n > count }
	d.numeric = slices.DeleteFunc(d.numeric, joined)
	for i := len(t.Columns) - 1; i >= 0; i-- {
		if joined(t.Columns[i]) {
			d.removeColumn(i)
		}
	}
	t.Filters = slices.DeleteFunc(t.Filters, func(f sascode.Filter) bool { return joined(f.Column) })
	t.Sort = slices.DeleteFunc(t.Sort, func(k sascode.SortKey) bool { return joined(k.Column) })
	if joined(t.Measure) {
		t.Measure = 0
	}
	if joined(t.Group) {
		t.Group, t.GroupAlias = 0, ""
	}
	t.Join = sascode.Join{Kind: t.Join.Kind}
}

func (a *App) drawSASTasks(c ui.C, p *project) {
	s, lang := &p.science, a.language()
	v := &s.sasTaskView
	v.sources(s.objects)
	ui.Column(c.Key("sas-tasks")).Fill().Clip().Background(a.colors.Editor).Children(func() {
		ui.Row(c.Part("source")).FillWidth().Height(logToolbarHeight).Shrink(0).Items(ui.Center).Gap(4).PadX(8).Children(func() {
			label := i18n.Shared(lang, "desktop.sasTasks.source")
			if len(v.tables) == 0 {
				ui.TextField(c, &v.selected, label, i18n.Shared(lang, "desktop.sasTasks.choose")).Grow(1).MinWidth(0)
			} else {
				ui.Combobox(c, &v.selected, v.tables, func(value string) string { return value }, label).
					Grow(1).Basis(0).MinWidth(0).Tooltip(v.selected)
			}
			if _, clicked := a.toolIconButton(c.Part("refresh"), i18n.Shared(lang, "ui.refresh"), icons.RefreshCw, false, s.busy); clicked {
				c.After(func() { a.sendScience(p, datasession.Request{Op: "objects"}) })
			}
		})
		ui.Divider(c)
		ui.Scroll(c.Part("catalog")).FillWidth().Grow(1).MinHeight(0).Scrollbars().Pad(6).Gap(2).Children(func() {
			section := func(title string, items ...sasTaskChoice) {
				ui.Text(c, title).FillWidth().Ellipsis().EllipsisTooltip(true).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS).PadSides(8, 6, 4, 6)
				for _, item := range items {
					k, label := c.Key(item.mode), sasTaskLabel(lang, item.mode)
					off := s.busy || item.mode != "import" && strings.TrimSpace(v.selected) == ""
					row := ui.Row(k).FillWidth().Height(29).Shrink(0).Items(ui.Center).Gap(8).PadX(6).
						HitWith(ui.ID(k), label, gfx.HitOptions{Role: gfx.RoleButton, Cursor: gfx.PointerCursorHand}).
						Radius(a.theme.Metrics.RadiusItem()).Hover(ui.Look{}.Background(a.colors.Hover)).Pressed(ui.Look{}.Background(a.colors.Active)).Disabled(off)
					row.Children(func() {
						ui.Icon(k, item.icon).Size(15, 15).Shrink(0).Color(a.colors.Subtle)
						ui.Text(k, label).Grow(1).Basis(0).MinWidth(0).Ellipsis().EllipsisTooltip(true)
						ui.Text(k, item.proc).Mono().Shrink(0).Color(a.colors.Subtle).FontSize(a.theme.Metrics.FontSizeS)
					})
					if row.Clicked() && !off {
						c.After(func() { a.openSASTask(p, strings.TrimSpace(v.selected), item.mode) })
					}
				}
			}
			section(i18n.Shared(lang, "desktop.sasTasks.prepare"), sasTaskChoice{"query", "SQL", icons.ListFilter}, sasTaskChoice{"sort", "SORT", icons.ArrowDownAZ}, sasTaskChoice{"contents", "CONTENTS", icons.Info})
			section(i18n.Shared(lang, "desktop.sasTasks.analyze"), sasTaskChoice{"summary", "MEANS", icons.Sigma}, sasTaskChoice{"frequency", "FREQ", icons.ChartColumn}, sasTaskChoice{"chart", "SGPLOT", icons.ChartNoAxesColumn}, sasTaskChoice{"correlation", "CORR", icons.ChartScatter}, sasTaskChoice{"regression", "REG", icons.TrendingUp})
			section(i18n.Shared(lang, "desktop.sasTasks.transfer"), sasTaskChoice{"import", "IMPORT", icons.FileInput}, sasTaskChoice{"export", "EXPORT", icons.FileOutput})
		})
	})
	if d := v.task; d != nil {
		d.acceptSchema(s)
		a.sasTaskDialog(c.Part("task-dialog"), p, d)
		if !d.open {
			v.task = nil
		}
	}
}
