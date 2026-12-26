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
	ok: "#1cc38a", warn: "#fda431", fail: "#f65b66",
	add: "#32d29c", del: "#fb718c", addBg: "#024331", delBg: "#591d2e",
	accent:  "#7f94f5",
	shimmer: "#999999", glint: "#d6d6d6",
	syntax: syntax{
		text: "#e4e4ea", punct: "#a3a5b8", comment: "#7c80a0",
		keyword: "#7f94f5", operator: "#75a9ec",
		kind: "#02c2df", escape: "#1ccae2",
		function: "#f9b136", attr: "#f69d33", builtin: "#ef8539",
		str: "#d85731", doc: "#d7733e", variable: "#ff6258",
		decorator: "#f96185", number: "#f96185",
	},
}

var lightPalette = palette{
	value: "#55565a", dim: "#6b6c70", soft: "#7c7d81", faint: "#95969a",
	codeBlock: "#58585c", box: "#f0f0f2",
	ok: "#04754b", warn: "#b26401", fail: "#9f0237",
	add: "#047554", del: "#ad2751", addBg: "#cdf2e0", delBg: "#ffd9e0",
	accent:  "#2f45b8",
	shimmer: "#6b6b6b", glint: "#2e2e2e",
	syntax: syntax{
		text: "#2a2b36", punct: "#5a5c70", comment: "#8a8ea8",
		keyword: "#2f45b8", operator: "#2c5da7",
		kind: "#066777", escape: "#07757c",
		function: "#aa6a01", attr: "#9e5801", builtin: "#9b480b",
		str: "#a42e0c", doc: "#a1420c", variable: "#be212e",
		decorator: "#ba1f50", number: "#ba1f50",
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
