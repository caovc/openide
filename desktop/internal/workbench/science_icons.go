package workbench

import (
	"strings"

	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/caovc/openide/desktop/internal/icons"
	"github.com/caovc/openide/integrations"
	"github.com/vivaui/viva/gfx"
)

// SAS reuses five dock slots. Match the titles in toolTitle without mutating
// the shared catalog when a second project has a different layout.
var sasStripeIcons = map[string]*gfx.Icon{
	itemScience:          stripeLucide(icons.SquareTerminal),
	itemScienceVariables: stripeLucide(icons.Database),
	itemSciencePackages:  stripeLucide(icons.ListChecks),
	itemScienceViewer:    stripeLucide(icons.FileChartColumn),
	itemScienceHelp:      stripeLucide(icons.Workflow),
}

func (a *App) scienceToolIcon(id string) *gfx.Icon {
	if icon := sasStripeIcons[id]; icon != nil && a.project != nil && a.project.scienceProfile() == &integrations.SAS {
		return icon
	}
	return nil
}

// The leading glyph describes an object. Viewing it, filtering the tree and
// reopening a previous table are separate actions with their own glyphs.
func (a *App) scienceObjectIcon(item *datasession.Object) (gfx.Icon, gfx.Color) {
	switch {
	case item.Binding == "private":
		return icons.Lock, a.colors.Subtle
	case item.Binding == "active":
		return icons.Zap, a.colors.Subtle
	case item.Binding != "":
		return icons.Clock, a.colors.Subtle
	case item.Table:
		if item.Kind == "matrix" || item.Type == "matrix" {
			return icons.Grid3x3, a.colors.Accent
		}
		return icons.Sheet, a.colors.Accent
	case item.Widget:
		return icons.AppWindow, a.colors.Accent
	}
	kind := item.Kind
	if kind == "" {
		kind = item.Type
	}
	return a.scienceColumnIcon(datasession.Column{Type: kind})
}

// SAS VIEW members are opened through the same read-only table action.
// Only trust the explicit catalog member type, never a suffix in the name.
func sasMemberIcon(member *datasession.Object) gfx.Icon {
	if strings.EqualFold(member.Type, "VIEW") {
		return icons.TableProperties
	}
	return icons.Sheet
}
