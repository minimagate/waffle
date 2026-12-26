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
	ok: "#52cc94", warn: "#f0c060", fail: "#f5718d",
	add: "#86c9a5", del: "#ec8fa0", addBg: "#1d3b30", delBg: "#4a2530",
	accent: "#a2b0f8", box: "#2b2b2e", codeBlock: "#8a8a8e",
	shimmer: "#99999d", glint: "#d6d6da",
	syntax: syntax{
		text: "#e4e4ea", punct: "#a9aab4", comment: "#7d7f99",
		keyword: "#c792ff", decorator: "#d6a3ff",
		function: "#82aaff", kind: "#5fc8f4",
		str: "#f2a86b", doc: "#c79a72", escape: "#f78cf0",
		number: "#ff7a6b", operator: "#ff6f91", variable: "#ff7a90", builtin: "#ff9454",
		attr: "#ffb07a",
	},
}

var lightPalette = palette{
	dim: "#6b6c70", faint: "#95969a", soft: "#7c7d81", value: "#55565a",
	ok: "#22805a", warn: "#9a6a14", fail: "#b83a58",
	add: "#3a7d5e", del: "#b0445e", addBg: "#d5eee0", delBg: "#f8d9e0",
	accent: "#4c5bc8", box: "#f0f0f2", codeBlock: "#58585c",
	shimmer: "#6b6b6f", glint: "#2e2e32",
	syntax: syntax{
		text: "#2c2c34", punct: "#5b5c66", comment: "#8d8fa3",
		keyword: "#8a3fd6", decorator: "#7a3fc0",
		function: "#2f5fd8", kind: "#0a78b8",
		str: "#b5541c", doc: "#8a5a34", escape: "#b02aa8",
		number: "#c8322f", operator: "#c2185b", variable: "#c2324a", builtin: "#c25a10",
		attr: "#a65a1a",
	},
}

func paletteFor(dark bool) palette {
	if dark {
		return darkPalette
	}
	return lightPalette
}
