package workbench

import (
	"slices"
	"strconv"
	"strings"

	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/ui"
)

// A Combobox writes to its binding before the session can answer. Bind a
// separate value and continue to label the displayed objects with their
// actual environment while a change is pending or after a failed request.
type scienceObjectPickerState struct {
	selected *string
	choices  []string
	busy     bool
}

func (v *scienceObjectPickerState) sync(current string, attached []string, busy bool) {
	// Viva identifies options by index. A changed search path needs a fresh
	// binding so a click in an old popup cannot select a different package.
	if v.selected == nil || busy != v.busy || !slices.Equal(v.choices[1:], attached) {
		v.selected = new(string)
		v.choices = append([]string{""}, attached...)
		v.busy = busy
	}
	*v.selected = current
}

func (a *App) scienceObjectPicker(c ui.C, p *project) {
	s, lang := &p.science, a.language()
	v := &s.panels.objects
	current := v.environment
	state := ui.State[scienceObjectPickerState](c, "r-object-environment")
	state.sync(current, v.environments, s.busy)
	global := i18n.Shared(lang, "desktop.science.objectPicker.global")
	short := i18n.Shared(lang, "desktop.science.objectPicker.shortGlobal")
	readOnly := i18n.Shared(lang, "desktop.science.objectPicker.readOnly")
	ui.Container(c.Part("picker")).Row().Grow(1).Basis(0).MinWidth(0).Height(logToolbarHeight).Items(ui.Center).Gap(5).Children(func() {
		compact := !c.AtLeast(ui.Width(182))
		name := func(raw string) string {
			if compact {
				if raw == "" {
					return short
				}
				return strings.TrimPrefix(raw, "package:")
			}
			if raw == "" {
				return global
			}
			return raw
		}
		globalHint := i18n.Shared(lang, "desktop.science.objectPicker.globalHint")
		tip := globalHint
		icon := icons.Layers
		if current != "" {
			tip = current + " · " + readOnly
			icon = icons.Package
		}
		if c.AtLeast(ui.Width(222)) {
			ui.Icon(c, icon).Size(objectIconSize, objectIconSize).Shrink(0).Color(a.colors.Subtle)
		}
		field := ui.Combobox(c.Part("environment"), state.selected, state.choices, name, i18n.Shared(lang, "desktop.science.objectPicker.environment")).
			Empty(i18n.Shared(lang, "desktop.science.objectPicker.noMatches")).Grow(1).Basis(0).MinWidth(0).Disabled(s.busy).Tooltip(tip)
		field.Describe(func(i int) ui.ComboboxOption {
			if i == 0 {
				return ui.ComboboxOption{Search: globalHint}
			}
			return ui.ComboboxOption{Search: state.choices[i] + " " + readOnly}
		})
		if field.Changed() && !s.busy {
			selected := *state.selected
			c.After(func() {
				if a.project == p && !s.busy && s.active() == &integrations.R && p.scienceProfile() == &integrations.R &&
					current == v.environment && (selected == "" || slices.Contains(v.environments, selected)) {
					a.selectScienceEnvironment(p, selected)
				}
			})
		}
		if current != "" {
			ui.Icon(c, icons.Lock).Size(13, 13).Shrink(0).Color(a.colors.Subtle)
			if c.AtLeast(ui.Width(290)) {
				ui.Text(c, readOnly).Color(a.colors.Subtle).Shrink(0).FontSize(a.theme.Metrics.FontSizeS)
			}
		}
		if current == "" && c.AtLeast(ui.Width(310)) || c.AtLeast(ui.Width(410)) {
			count := i18n.SharedFormat(lang, "desktop.science.objectPicker.objects", map[string]string{"count": strconv.Itoa(len(v.items(s)))})
			ui.Text(c, count).Color(a.colors.Subtle).Shrink(0).FontSize(a.theme.Metrics.FontSizeS)
		}
	})
}
