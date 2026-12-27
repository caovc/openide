package workbench

import (
	"github.com/caovc/openide/desktop/internal/i18n"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/vivaui/viva/ui"
)

func (a *App) scienceObjectFilterButton(c ui.C, p *project) {
	lang, panels := a.language(), &p.science.panels
	v, tables := &panels.objects, &panels.tablesOnly
	label := i18n.Shared(lang, "desktop.science.objects.filter.button")
	anchor, clicked := a.toolIconButton(c.Part("object-filters"), label, icons.Filter, v.filterOpen || v.filtering(), false)
	if clicked {
		v.filterOpen = !v.filterOpen
	}
	if !v.filterOpen {
		return
	}
	ui.Menu(c.Part("object-filter-menu"), anchor, &v.filterOpen, func(menu *ui.MenuItems) {
		width := min(float32(312), max(128, c.Bounds().Width-16))
		menu.WidthRange(min(width, 214), width)
		menu.Label(i18n.Shared(lang, "desktop.science.objects.filter.types"))
		f := v.objectFilter(*tables)
		if menu.Item(i18n.Shared(lang, "desktop.science.objects.filter.all")).Chosen(f.groups == 0 && f.class == "").Toggled() {
			v.setTablesOnly(tables, false)
		}
		for _, choice := range [...]struct {
			group scienceObjectGroup
			name  string
		}{
			{objectTables, i18n.Shared(lang, "desktop.science.objects.filter.tables")},
			{objectVectors, i18n.Shared(lang, "desktop.science.objects.filter.vectors")},
			{objectLists, i18n.Shared(lang, "desktop.science.objects.filter.lists")},
			{objectFunctions, i18n.Shared(lang, "desktop.science.objects.filter.functions")},
			{objectEnvironments, i18n.Shared(lang, "desktop.science.objects.filter.environments")},
			{objectModels, i18n.Shared(lang, "desktop.science.objects.filter.models")},
			{objectPlots, i18n.Shared(lang, "desktop.science.objects.filter.plots")},
			{objectDeferred, i18n.Shared(lang, "desktop.science.objects.deferred")},
			{objectOther, i18n.Shared(lang, "desktop.science.objects.filter.other")},
		} {
			if menu.Item(choice.name).Checked(f.groups&choice.group != 0).Toggled() {
				v.toggleGroup(tables, choice.group)
			}
		}
		class := i18n.Shared(lang, "desktop.science.objects.filter.classes")
		if f.class != "" {
			class = i18n.SharedFormat(lang, "desktop.science.objects.filter.selectedClass", map[string]string{"type": gridText(f.class)})
		}
		menu.Sub(class, func(sub *ui.MenuItems) {
			sub.WidthRange(144, 264)
			if sub.Item(i18n.Shared(lang, "desktop.science.objects.filter.all")).Chosen(f.class == "").Clicked() {
				v.setTablesOnly(tables, false)
			}
			for _, name := range v.objectClasses() {
				if sub.Item(gridText(name)).Chosen(f.class == name).Clicked() {
					v.setTablesOnly(tables, false)
					v.filter.class = name
				}
			}
		}).Icon(icons.Tag)
		menu.Separator()
		menu.Label(i18n.Shared(lang, "desktop.science.objects.filter.visibility"))
		a.scienceObjectVisibilityMenu(menu, v)
		menu.Separator()
		if menu.Item(i18n.Shared(lang, "desktop.science.objects.filter.reset")).Icon(icons.RotateCcw).Disabled(!v.filtering()).Clicked() {
			v.resetEnvironmentFilter()
			v.query.SetText("")
			*tables = false
		}
		a.scienceRemoveMatchesMenu(c, p, menu)
	})
}

func (a *App) scienceObjectVisibilityMenu(menu *ui.MenuItems, v *scienceObjectCatalog) {
	lang := a.language()
	names := [...]string{
		objectShow: i18n.Shared(lang, "desktop.science.objects.filter.show"),
		objectOnly: i18n.Shared(lang, "desktop.science.objects.filter.only"),
		objectHide: i18n.Shared(lang, "desktop.science.objects.filter.hide"),
	}
	choices := func(value *objectVisibility, fallback objectVisibility) func(*ui.MenuItems) {
		return func(sub *ui.MenuItems) {
			for _, mode := range [...]objectVisibility{objectShow, objectOnly, objectHide} {
				if sub.Item(names[mode]).Chosen(value.or(fallback) == mode).Clicked() {
					*value = mode
					if mode == fallback {
						*value = objectDefault
					}
				}
			}
		}
	}
	hidden := i18n.SharedFormat(lang, "desktop.science.objects.filter.hidden", map[string]string{"mode": names[v.filter.hidden.or(objectShow)]})
	builtin := i18n.SharedFormat(lang, "desktop.science.objects.filter.builtin", map[string]string{"mode": names[v.filter.builtin.or(v.builtinDefault())]})
	menu.Sub(hidden, choices(&v.filter.hidden, objectShow)).Icon(icons.Eye)
	menu.Sub(builtin, choices(&v.filter.builtin, v.builtinDefault())).Icon(icons.Package)
}
