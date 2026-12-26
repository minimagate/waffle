package delight

var waffle3DBody = []string{
	".....HHHHHHHHHH.",
	"....HQPTQPTQPTR.",
	"...HTTTTTTTTTRR.",
	"..HQPTQPTQPTRR..",
	".HTTTTTTTTTRR...",
	".FFFFFFFFFFR....",
	".RRRRRRRRRR.....",
	"................",
}

var waffle3DPool = []string{
	"................",
	".......S..S.....",
	"......SLSSSS....",
	".....SSSSSS.....",
	".....SS.S.......",
	".....S..S.......",
	".....S..........",
	".....S..........",
}

var waffle3DExtraSyrup = []string{
	"................",
	".....LS....LS...",
	"................",
	"...LS...........",
	"..S.......S.....",
	"..S.......S.....",
	"..S.............",
}

var waffle3DButter = []string{
	"................",
	"........bb......",
	"........UU......",
}

var waffle3DHat = []string{
	"...........rw...",
	"..........rrr...",
	".........wwwww..",
}

var waffle3DMoon = []string{
	".mm",
	"m..",
	".mm",
}

var waffle3DSteam = [][]string{
	{"v.v.", ".v.v", ".v.."},
	{".v.v", ".v.v", ".v.."},
}

var waffle3DSmoke = []string{
	"...v",
	"..v.",
}

func Waffle3D(v Variant) Sprite {
	rows := append([]string(nil), waffle3DBody...)
	if v.Burnt {
		rows = recolor(rows, 'H', 'd')
		rows = recolor(rows, 'T', 'x')
		rows = recolor(rows, 'P', 'z')
		rows = recolor(rows, 'Q', 'K')
		rows = recolor(rows, 'F', 'z')
		rows = recolor(rows, 'R', 'K')
		rows = overlay(rows, waffle3DSmoke)
	} else {
		rows = overlay(rows, waffle3DPool)
	}
	if v.Syrup {
		rows = overlay(rows, waffle3DPool)
		rows = overlay(rows, waffle3DExtraSyrup)
	}
	if !v.Burnt {
		rows = overlay(rows, waffle3DButter)
	}
	if v.Steam && !v.Burnt {
		rows = overlay(rows, waffle3DSteam[v.Frame%len(waffle3DSteam)])
	}
	if v.Moon {
		rows = overlay(rows, waffle3DMoon)
	}
	if v.Hat {
		rows = overlay(rows, waffle3DHat)
	}
	return Sprite{Pixels: rows}
}

var cook3DFrames = [][]string{
	{".TQTQT", "FFFFFR"},
	{".TSTQT", "FFFFFR"},
	{".TSTST", "FFFFFR"},
	{".TLTST", "FFFSFR"},
}

func Cooking3D(frame int) Sprite {
	return Sprite{Pixels: cook3DFrames[frame%len(cook3DFrames)]}
}
