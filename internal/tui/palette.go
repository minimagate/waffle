package tui

type palette struct {
	dim, faint, soft, value string
	ok, warn, fail          string
	add, del, addBg, delBg  string
	accent, box, codeBlock  string
	shimmer, glint          string
	syntax                  syntax
}

type syntax struct {
	text, punct, comment                string
	keyword, decorator                  string
	function, kind                      string
	str, doc, escape                    string
	number, operator, variable, builtin string
	attr                                string
}

var darkPalette = palette{
	dim: "#99999d", faint: "#66666a", soft: "#808084", value: "#b3b3b7",
	ok: "#1cc38a", warn: "#fda431", fail: "#f65b66",
	add: "#32d29c", del: "#fb718c", addBg: "#024331", delBg: "#591d2e",
	accent: "#7f94f5", box: "#2b2b2e", codeBlock: "#8a8a8e",
	shimmer: "#999999", glint: "#d6d6d6",
	syntax: syntax{
		text: "#e4e4ea", punct: "#a3a5b8", comment: "#7c80a0",
		keyword: "#7f94f5", decorator: "#f96185",
		function: "#f9b136", kind: "#02c2df",
		str: "#d85731", doc: "#d7733e", escape: "#1ccae2",
		number: "#f96185", operator: "#75a9ec", variable: "#ff6258", builtin: "#ef8539",
		attr: "#f69d33",
	},
}

var lightPalette = palette{
	dim: "#6b6c70", faint: "#95969a", soft: "#7c7d81", value: "#55565a",
	ok: "#04754b", warn: "#b26401", fail: "#9f0237",
	add: "#047554", del: "#ad2751", addBg: "#cdf2e0", delBg: "#ffd9e0",
	accent: "#2f45b8", box: "#f0f0f2", codeBlock: "#58585c",
	shimmer: "#6b6b6b", glint: "#2e2e2e",
	syntax: syntax{
		text: "#2a2b36", punct: "#5a5c70", comment: "#8a8ea8",
		keyword: "#2f45b8", decorator: "#ba1f50",
		function: "#aa6a01", kind: "#066777",
		str: "#a42e0c", doc: "#a1420c", escape: "#07757c",
		number: "#ba1f50", operator: "#2c5da7", variable: "#be212e", builtin: "#9b480b",
		attr: "#9e5801",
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
	return []string{s.function, s.builtin, s.str, s.keyword, s.kind, s.number}
}
