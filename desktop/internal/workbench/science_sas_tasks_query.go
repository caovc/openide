package workbench

import (
	"slices"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations/sascode"
	"github.com/vivaui/viva/ui"
)

// Suggest an unused pair with the same name and type, then fall back to
// matching types alone. Scan the schemas only on load and explicit additions.
func (d *sasTaskDraft) nextJoinKey() (sascode.JoinKey, bool) {
	j := &d.spec.Join
	left, right := d.spec.Source.Columns, j.Table.Columns
	usedLeft, usedRight := map[int]bool{j.Left: true}, map[int]bool{j.Right: true}
	for _, k := range j.Additional {
		usedLeft[k.Left], usedRight[k.Right] = true, true
	}
	byName := make(map[sascode.Column]int, len(right))
	first := map[bool]int{}
	for i, col := range right {
		if usedRight[i+1] {
			continue
		}
		if first[col.Numeric] == 0 {
			first[col.Numeric] = i + 1
		}
		col.Name = strings.ToUpper(col.Name)
		byName[col] = i + 1
	}
	var fallback sascode.JoinKey
	for i, col := range left {
		if usedLeft[i+1] {
			continue
		}
		col.Name = strings.ToUpper(col.Name)
		if n := byName[col]; n != 0 {
			return sascode.JoinKey{Left: i + 1, Right: n}, true
		}
		if fallback.Left == 0 && first[col.Numeric] != 0 {
			fallback = sascode.JoinKey{Left: i + 1, Right: first[col.Numeric]}
		}
	}
	return fallback, fallback.Left != 0
}

func (d *sasTaskDraft) removeJoinKey(i int) {
	j := &d.spec.Join
	if len(j.Additional) == 0 || i < 0 || i > len(j.Additional) {
		return
	}
	if i == 0 {
		j.Left, j.Right = j.Additional[0].Left, j.Additional[0].Right
		i = 1
	}
	j.Additional = slices.Delete(j.Additional, i-1, i)
}

func (a *App) sasTaskJoinKeys(c ui.C, d *sasTaskDraft) {
	j, lang := &d.spec.Join, a.language()
	count := len(d.spec.Source.Columns)
	// The sorted numeric indices cover both schemas. No need to fetch or
	// walk either schema on every frame just to enable the add button.
	ln, _ := slices.BinarySearch(d.numeric, count+1)
	rn := len(d.numeric) - ln
	capacity := min(ln, rn) + min(count-ln, len(d.right)-rn)
	full := 1+len(j.Additional) >= min(sascode.MaxJoinKeys, capacity)
	if a.sasTaskSection(c, i18n.Shared(lang, "desktop.sasQueryAdvanced.joinKeys"), i18n.Shared(lang, "desktop.sasQueryAdvanced.addKey"), full) {
		if k, ok := d.nextJoinKey(); ok {
			j.Additional = append(j.Additional, k)
		}
	}
	left, right := i18n.Shared(lang, "desktop.sasTasks.leftKey"), i18n.Shared(lang, "desktop.sasTasks.rightKey")
	rightName := func(n int) string { return d.name(count + n) }
	for i := 0; i <= len(j.Additional); i++ {
		l, r := &j.Left, &j.Right
		if i > 0 {
			l, r = &j.Additional[i-1].Left, &j.Additional[i-1].Right
		}
		row := c.Key("key-" + strconv.Itoa(i))
		ui.Row(row).FillWidth().Shrink(0).Items(ui.Center).Gap(6).Children(func() {
			ui.Combobox(row.Part("left"), l, d.columns[:count], d.name, left).Grow(1).Basis(0).MinWidth(0).Tooltip(d.name(*l))
			ui.Text(row, "=").Shrink(0).Color(a.colors.Subtle)
			ui.Combobox(row.Part("right"), r, d.right, rightName, right).Grow(1).Basis(0).MinWidth(0).Tooltip(rightName(*r))
			if _, clicked := a.toolIconButton(row.Part("remove"), i18n.Shared(lang, "desktop.sasQueryAdvanced.removeKey"), icons.X, false, len(j.Additional) == 0); clicked {
				c.After(func() { d.removeJoinKey(i) })
			}
		})
	}
}

func (d *sasTaskDraft) moveColumnUp(i int) {
	t := &d.spec
	t.Columns[i-1], t.Columns[i] = t.Columns[i], t.Columns[i-1]
	if i < len(t.Aliases) {
		t.Aliases[i-1], t.Aliases[i] = t.Aliases[i], t.Aliases[i-1]
	}
}

func (d *sasTaskDraft) removeColumn(i int) {
	t := &d.spec
	t.Columns = slices.Delete(t.Columns, i, i+1)
	if i < len(t.Aliases) {
		t.Aliases = slices.Delete(t.Aliases, i, i+1)
	}
}

func (a *App) sasTaskAlias(c ui.C, label string, name *string) {
	ui.TextField(c, name, label, i18n.Shared(a.language(), "desktop.sasQueryAdvanced.alias")).
		Grow(1).Basis(0).MinWidth(0).Tooltip(i18n.Shared(a.language(), "desktop.sasQueryAdvanced.aliasHint"))
}

func (a *App) sasTaskLimits(c ui.C, t *sascode.Task) {
	lang := a.language()
	unlimited := i18n.Shared(lang, "desktop.sasQueryAdvanced.unlimited")
	output := unlimited
	if t.Target == "" {
		output = i18n.Shared(lang, "desktop.sasQueryAdvanced.defaultRows")
	}
	field := func(k ui.C, label, placeholder string, value *string) {
		ui.Column(k).Grow(1).Basis(0).MinWidth(0).Gap(4).Children(func() {
			ui.Text(k, label).FillWidth().Ellipsis().EllipsisTooltip(true)
			ui.TextField(k, value, label, placeholder).FillWidth().MinWidth(0).Tooltip(label)
		})
	}
	ui.Row(c).FillWidth().Shrink(0).Gap(10).Children(func() {
		field(c.Part("input"), i18n.Shared(lang, "desktop.sasQueryAdvanced.inputRows"), unlimited, &t.InputRows)
		field(c.Part("output"), i18n.Shared(lang, "desktop.sasQueryAdvanced.outputRows"), output, &t.OutputRows)
	})
}
