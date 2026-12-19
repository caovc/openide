package workbench

import (
	"math"

	"github.com/caovc/openide/desktop/internal/editor/syntax"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/markdown"
	"github.com/vivaui/viva/ui"
)

// A prepared, selectable native Markdown fragment. No assets are
// loaded, and links have no hit targets unless the owner opts in.
type markdownFragment struct {
	openLink  func(string)
	doc       markdown.Document
	view      components.MarkdownView
	style     components.MarkdownStyle
	input     ui.Handlers
	draw      func(*ui.DrawContext)
	sizer     markdownFragmentSizer
	canvas    *gfx.Canvas
	width     float32
	height    float32
	laid      bool
	selection ui.TextRange
	pressed   bool
	moved     bool
	press     gfx.Point
	link      int
	id        gfx.ID
	palette   uint64
	tokens    map[hoverCodeKey][]syntax.Token
	highlight func(string, string, []components.MarkdownCodeRun) []components.MarkdownCodeRun
}

type markdownFragmentSizer struct{ text *markdownFragment }

func (s *markdownFragmentSizer) MeasureWidth(*ui.LayoutContext) float32 { return 0 }
func (s *markdownFragmentSizer) PlaceWidth(ctx *ui.LayoutContext, bounds ui.Rect) {
	t := s.text
	if t.width != bounds.Width || !t.laid {
		t.width, t.laid = bounds.Width, true
		t.height = t.view.Layout(t.canvas, t.style, &t.doc, max(bounds.Width, 1))
	}
	ctx.SetX(0, bounds.X)
	ctx.SetWidth(0, bounds.Width)
}
func (s *markdownFragmentSizer) MeasureHeight(*ui.LayoutContext) float32 {
	return s.text.height
}
func (s *markdownFragmentSizer) PlaceHeight(ctx *ui.LayoutContext, bounds ui.Rect) {
	ctx.SetY(0, bounds.Y)
	ctx.SetHeight(0, bounds.Height)
}

func (a *App) drawMarkdownFragment(c ui.C, text *markdownFragment, label string, size float32) {
	if text.draw == nil {
		text.sizer.text = text
		text.input = ui.Handlers{Role: gfx.RoleGroup, Pointer: func(event gfx.PointerEvent) gfx.EventResult {
			return text.pointer(event)
		}}
		text.draw = func(dc *ui.DrawContext) {
			clip := dc.Rect
			for _, parent := range dc.Canvas.Clips() {
				b := parent.Bounds
				x, y := max(clip.X, b.X), max(clip.Y, b.Y)
				clip = gfx.Rect{X: x, Y: y, Width: max(min(clip.X+clip.Width, b.X+b.Width)-x, 0), Height: max(min(clip.Y+clip.Height, b.Y+b.Height)-y, 0)}
			}
			if clip.Width <= 0 || clip.Height <= 0 {
				return
			}
			look := components.MarkdownLookFor(a.theme)
			look.Text, look.Link, look.Selection = a.colors.Text, a.colors.Accent, a.colors.Selection
			look.Code = a.hoverPalette().colors
			var links gfx.Scope
			if text.openLink != nil {
				links = text.input.Parts()
			}
			text.view.Paint(dc.Canvas, components.MarkdownPaint{
				Look: look, X: dc.Rect.X, Y: dc.Rect.Y, Clip: clip,
				Links: links, Selection: text.selection,
			})
		}
		text.highlight = func(info, line string, dst []components.MarkdownCodeRun) []components.MarkdownCodeRun {
			return a.markdownCodeRuns(text.tokens, "", info, line, dst)
		}
	}
	style := components.MarkdownStyle{Size: size, LineHeight: size * 1.5, MonoFace: a.fonts.editor.face}
	style.Highlight = text.highlight
	palette := a.hoverPalette().version
	if text.palette != palette || text.style.Size != style.Size || text.style.LineHeight != style.LineHeight || text.style.MonoFace != style.MonoFace {
		text.style, text.laid = style, false
		text.palette = palette
	}
	text.canvas, text.id = c.Canvas(), ui.ID(c.Part("body"))
	var control ui.Box
	ui.CustomLayout(c, &text.sizer).FillWidth().MinWidth(0).Children(func() {
		control = ui.Control(c.Part("body"), label, &text.input).
			HitWith(text.id, label, gfx.HitOptions{Role: gfx.RoleGroup, Cursor: gfx.PointerCursorText}).Draw(text.draw)
	})
	if control.Shortcut(ui.Primary, "a") {
		text.selection = ui.TextRange{Focus: text.view.TextLen()}
	}
	if control.Shortcut(ui.Primary, "c") {
		if selected := text.view.SelectedText(text.selection); selected != "" {
			c.After(func() { a.copyMenuText(selected) })
		}
	}
}

func (text *markdownFragment) pointer(event gfx.PointerEvent) gfx.EventResult {
	at := gfx.Point{X: event.X, Y: event.Y}
	switch event.Kind {
	case gfx.PointerDown:
		if event.Button != gfx.PointerButtonPrimary {
			return gfx.EventResult{}
		}
		text.pressed, text.moved, text.press, text.link = true, false, at, -1
		if index, ok := event.Target.In(text.input.Parts()); ok {
			text.link = index
		}
		if offset, ok := text.view.OffsetAt(at); ok {
			switch {
			case event.ClickCount >= 3:
				text.selection = lineRangeAt(text.view.PlainText(), offset)
			case event.ClickCount == 2:
				text.selection = wordRangeAt(text.view.PlainText(), offset)
			case event.Modifiers&gfx.ModifierShift != 0:
				text.selection.Focus, text.moved = offset, true
			default:
				text.selection = ui.TextRange{Anchor: offset, Focus: offset}
			}
		}
		return gfx.EventResult{Handled: true, Repaint: true, Focus: text.id}
	case gfx.PointerMove:
		if !text.pressed {
			return gfx.EventResult{}
		}
		if math.Abs(float64(at.X-text.press.X)) >= 3 || math.Abs(float64(at.Y-text.press.Y)) >= 3 {
			text.moved = true
		}
		if text.moved {
			if offset, ok := text.view.OffsetAt(at); ok {
				text.selection.Focus = offset
			}
		}
		return gfx.EventResult{Handled: true, Repaint: text.moved}
	case gfx.PointerUp:
		if !text.pressed {
			return gfx.EventResult{}
		}
		text.pressed = false
		if !text.moved && event.ClickCount <= 1 && text.link >= 0 {
			if index, ok := event.Target.In(text.input.Parts()); ok && index == text.link {
				if text.openLink != nil {
					text.openLink(text.view.Link(index))
				}

			}
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	return gfx.EventResult{}
}
