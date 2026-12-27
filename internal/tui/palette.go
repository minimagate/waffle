package tui

type palette struct {
	value, dim, soft, faint string
	codeBlock, box          string
	ok, warn, fail          string
	add, del, addBg, delBg  string
	accent                  string
	shimmer, glint          string
	syntax                  syntax
}

type syntax struct {
	text, punct, comment    string
	keyword, operator       string
	kind, escape            string
	function, attr, builtin string
	str, doc, variable      string
	decorator, number       string
}

var darkPalette = palette{
	value: "#b3b3b7", dim: "#99999d", soft: "#808084", faint: "#66666a",
	codeBlock: "#8a8a8e", box: "#2b2b2e",
	ok: "#2aa97b", warn: "#e5782d", fail: "#d8326f",
	add: "#40ce98", del: "#ff76a0", addBg: "#084632", delBg: "#5e1c3a",
	accent:  "#6589f7",
	shimmer: "#999999", glint: "#d6d6d6",
	syntax: syntax{
		text: "#e4e4ea", punct: "#a3a5b8", comment: "#7c80a0",
		keyword: "#6589f7", operator: "#76a2f2",
		kind: "#5a9ff0", escape: "#ffc95c",
		function: "#ffbe3d", attr: "#ffa641", builtin: "#ff8c45",
		str: "#d06b3d", doc: "#b98258", variable: "#d9875a",
		decorator: "#e5564d", number: "#e5564d",
	},
}

var lightPalette = palette{
	value: "#55565a", dim: "#6b6c70", soft: "#7c7d81", faint: "#95969a",
	codeBlock: "#58585c", box: "#f0f0f2",
	ok: "#037e58", warn: "#b8520f", fail: "#b9215c",
	add: "#007551", del: "#b9215c", addBg: "#c9edda", delBg: "#ffd5e4",
	accent:  "#1f4fc0",
	shimmer: "#6b6b6b", glint: "#2e2e2e",
	syntax: syntax{
		text: "#2a2b36", punct: "#5a5c70", comment: "#8a8ea8",
		keyword: "#1f4fc0", operator: "#2a62b5",
		kind: "#1a5fa8", escape: "#8f6400",
		function: "#a06300", attr: "#a75a00", builtin: "#aa4803",
		str: "#93401a", doc: "#7d5636", variable: "#8a4a22",
		decorator: "#a3221f", number: "#a3221f",
	},
}

func paletteFor(dark bool) palette {
	if dark {
		return darkPalette
	}
	return lightPalette
}

func (p palette) agentHues() []string {
	s := p.syntax
	return []string{s.function, s.builtin, s.str, s.keyword}
}
