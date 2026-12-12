package icons

import "github.com/vivaui/viva/gfx"

// RConsole is OpenIDE's monochrome R monogram. Its open oval and letter
// remain separate at the small sizes used in menus and tool window stripes.
var RConsole = gfx.Icon{
	ViewBox: 24.0,
	Stroke:  2.0,
	Cap:     gfx.CapRound,
	Join:    gfx.JoinRound,
	Commands: []gfx.PathCommand{
		gfx.MoveTo(5.5, 16.25),
		gfx.CubicTo(3.35, 15, 2, 13, 2, 10.5),
		gfx.CubicTo(2, 6.5, 6.5, 3.25, 12, 3.25),
		gfx.CubicTo(17.5, 3.25, 22, 6.5, 22, 10.5),
		gfx.CubicTo(22, 12, 21.4, 13.45, 20.5, 14.5),
		gfx.MoveTo(9, 21),
		gfx.LineTo(9, 8),
		gfx.LineTo(14, 8),
		gfx.CubicTo(19.25, 8, 19.25, 15, 14, 15),
		gfx.LineTo(9, 15),
		gfx.MoveTo(13.5, 15),
		gfx.LineTo(18.5, 21),
	},
}
