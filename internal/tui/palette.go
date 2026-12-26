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
	ok: "#0ed89a", warn: "#ffb13d", fail: "#ff5d78",
	add: "#0be5a6", del: "#ff76a0", addBg: "#034a37", delBg: "#5e1c3a",
	accent:  "#8b93ff",
	shimmer: "#999999", glint: "#d6d6d6",
	syntax: syntax{
		text: "#e4e4ea", punct: "#a3a5b8", comment: "#7c80a0",
		keyword: "#8b93ff", operator: "#71b3ff",
		kind: "#0fd0ea", escape: "#10daea",
		function: "#ffbe3d", attr: "#ffa641", builtin: "#ff8c45",
		str: "#f0623c", doc: "#f5772f", variable: "#ff6670",
		decorator: "#ff6aa2", number: "#ff6aa2",
	},
}

var lightPalette = palette{
	value: "#55565a", dim: "#6b6c70", soft: "#7c7d81", faint: "#95969a",
	codeBlock: "#58585c", box: "#f0f0f2",
	ok: "#037a52", warn: "#b26401", fail: "#b1043f",
	add: "#027a58", del: "#b9215c", addBg: "#c0f8e0", delBg: "#ffd5e4",
	accent:  "#3a3fc6",
	shimmer: "#6b6b6b", glint: "#2e2e2e",
	syntax: syntax{
		text: "#2a2b36", punct: "#5a5c70", comment: "#8a8ea8",
		keyword: "#3a3fc6", operator: "#275ec0",
		kind: "#036c82", escape: "#037a86",
		function: "#aa6a01", attr: "#a75a00", builtin: "#aa4803",
		str: "#b62f10", doc: "#b14103", variable: "#c91f3c",
		decorator: "#c51d63", number: "#c51d63",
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
