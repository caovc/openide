package workbench

import (
	"github.com/caovc/openide/desktop/internal/datasession"
	"github.com/vivaui/viva/gfx"
)

// Ark often uses the same placeholder for the type and the value. Keep the
// adapter's value intact for the tree, clipboard and accessibility. Only
// suppress the redundant label in the visible row.
func debugTypeCaption(kind, value string, r bool) string {
	if kind == "" {
		return ""
	}
	if !r {
		return "{" + kind + "}"
	}
	if kind == value || debugRTypeName(kind) == value {
		return ""
	}
	return kind
}

func debugRTypeName(kind string) string {
	if len(kind) > 2 && kind[0] == '<' && kind[len(kind)-1] == '>' {
		return kind[1 : len(kind)-1]
	}
	return kind
}

// Use the same type glyphs and theme colours as the live R variable tree.
// Do not guess dimensions from a vector preview or inspect a binding.
func (a *App) debugRTypeIcon(kind string) (gfx.Icon, gfx.Color) {
	item := datasession.Object{Type: debugRTypeName(kind)}
	switch item.Type {
	case "active binding":
		item.Binding = "active"
	case "promise", "lazy":
		item.Binding = "lazy"
	}
	return a.scienceObjectIcon(&item)
}
