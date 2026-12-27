package workbench

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type actionTarget[T comparable] struct {
	current   T
	alternate bool
	locked    bool
}

// bindActionTarget binds an open popup to its command's
// current target. Call it in a stable parent with one fixed slot name per
// popup. Targets can include revisions and IDs without becoming UI keys.
//
// While a pointer stays down, leave the first changed command under its
// own identity through release. Subsequent refreshes (A -> X -> B) must
// never bring the original control back under the still-held pointer.
func bindActionTarget[T comparable](c ui.C, slot string, target T) ui.C {
	state := ui.State[actionTarget[T]](c, "action-target/"+slot)
	if state.current != target {
		if !state.locked {
			state.alternate = !state.alternate
			state.locked = true
		}
		state.current = target
	}
	if canvas := c.Canvas(); canvas == nil || canvas.Pressed().IsZero() {
		state.locked = false
	}
	if state.alternate {
		return c.Key("action/1/" + slot)
	}
	return c.Key("action/0/" + slot)
}

// actionTargetID is for buttons, including buttons that can disappear
// and return during a single press. Allocate a fresh numeric identity
// on a change instead of interning file paths or document revisions.
func actionTargetID[T comparable](c ui.C, slot string, target T) gfx.ID {
	state := ui.State[struct {
		current T
		id      gfx.ID
	}](c, "action-hit/"+slot)
	if state.id.IsZero() || state.current != target {
		state.current = target
		state.id = c.Canvas().Tree().Feature("science-action").At(scienceRowKey(scienceRowKeys(1), 0))
	}
	return state.id
}
