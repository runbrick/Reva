package icons

import "github.com/vivaui/viva/gfx"

// Reva is the monochrome ribbon mark for small in-app surfaces.
var Reva = gfx.Icon{
	ViewBox: 24.0,
	Stroke:  0,
	Commands: []gfx.PathCommand{
		gfx.MoveTo(3, 3.5),
		gfx.LineTo(14.55, 3.4),
		gfx.CubicTo(17.65, 3.4, 19, 4.85, 19, 7.4),
		gfx.CubicTo(19, 11.25, 17.3, 12.1, 14.7, 13.5),
		gfx.LineTo(22.05, 20.6),
		gfx.LineTo(14.95, 20.6),
		gfx.QuadTo(14.2, 20.6, 13.55, 20.1),
		gfx.LineTo(9.65, 16.6),
		gfx.QuadTo(6.65, 18.35, 3.9, 19.95),
		gfx.LineTo(3.9, 15.25),
		gfx.CubicTo(3.9, 14, 4.6, 13.2, 5.9, 12.45),
		gfx.LineTo(13.65, 8.15),
		gfx.LineTo(1.95, 8.35),
		gfx.LineTo(1.95, 4.65),
		gfx.QuadTo(1.95, 3.5, 3, 3.5),
		gfx.ClosePath(),
	},
}

// Reqable is the filled hummingbird brand mark for the Reqable import source.
var Reqable = gfx.Icon{
	ViewBox: 24.0,
	Stroke:  0,
	Commands: []gfx.PathCommand{
		gfx.MoveTo(2.0, 7.6),
		gfx.LineTo(5.6, 6.7),
		gfx.QuadTo(7.4, 5.2, 9.4, 6.4),
		gfx.LineTo(10.5, 7.4),
		gfx.LineTo(15.5, 2.2),
		gfx.QuadTo(16.0, 3.8, 14.6, 6.8),
		gfx.LineTo(21.6, 3.6),
		gfx.CubicTo(20.6, 7.0, 18.6, 10.4, 15.2, 12.8),
		gfx.CubicTo(15.4, 15.4, 16.2, 18.0, 17.2, 20.6),
		gfx.LineTo(15.0, 21.8),
		gfx.CubicTo(13.2, 18.8, 11.4, 15.8, 9.2, 13.5),
		gfx.CubicTo(7.0, 11.6, 6.0, 9.8, 5.4, 8.5),
		gfx.ClosePath(),
	},
}
