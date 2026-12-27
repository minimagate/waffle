package tui

import (
	"image/color"

	"charm.land/bubbles/v2/textarea"
	"charm.land/lipgloss/v2"
	"github.com/alecthomas/chroma/v2"
	chromastyles "github.com/alecthomas/chroma/v2/styles"
)

type theme struct {
	dark    bool
	dim     lipgloss.Style
	faint   lipgloss.Style
	soft    lipgloss.Style
	value   lipgloss.Style
	bold    lipgloss.Style
	bad     lipgloss.Style
	ok      lipgloss.Style
	warn    lipgloss.Style
	add     lipgloss.Style
	del     lipgloss.Style
	fail    lipgloss.Style
	addBg   color.Color
	delBg   color.Color
	accent  color.Color
	boxBg   color.Color
	shimmer color.Color
	glint   color.Color
	hues    []color.Color
	code    *chroma.Style
}

var codeThemes = map[bool]string{
	true:  chromastyles.Register(codeStyle("waffle-dark", darkPalette)).Name,
	false: chromastyles.Register(codeStyle("waffle-light", lightPalette)).Name,
}

func newTheme(dark bool) theme {
	p := paletteFor(dark)
	fg := func(hex string) lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(hex)) }
	t := theme{dark: dark}
	t.dim, t.faint, t.soft, t.value = fg(p.dim), fg(p.faint), fg(p.soft), fg(p.value)
	t.bold = lipgloss.NewStyle().Bold(true)
	t.ok, t.warn, t.fail = fg(p.ok), fg(p.warn), fg(p.fail)
	t.bad = t.fail.Bold(true)
	t.add, t.del = fg(p.add), fg(p.del)
	t.addBg, t.delBg = lipgloss.Color(p.addBg), lipgloss.Color(p.delBg)
	t.accent, t.boxBg = lipgloss.Color(p.accent), lipgloss.Color(p.box)
	t.shimmer, t.glint = lipgloss.Color(p.shimmer), lipgloss.Color(p.glint)
	for _, hex := range p.agentHues() {
		t.hues = append(t.hues, lipgloss.Color(hex))
	}
	t.code = chromastyles.Get(codeThemes[dark])
	return t
}

func codeStyle(name string, p palette) *chroma.Style {
	s := p.syntax
	return chroma.MustNewStyle(name, chroma.StyleEntries{
		chroma.Background:            s.text,
		chroma.Punctuation:           s.punct,
		chroma.Comment:               s.comment,
		chroma.CommentPreproc:        s.keyword,
		chroma.Keyword:               s.keyword,
		chroma.KeywordType:           s.kind,
		chroma.KeywordConstant:       s.number,
		chroma.Name:                  s.text,
		chroma.NameFunction:          s.function,
		chroma.NameFunctionMagic:     s.function,
		chroma.NameClass:             s.kind,
		chroma.NameNamespace:         s.kind,
		chroma.NameTag:               s.kind,
		chroma.NameException:         s.number,
		chroma.NameBuiltin:           s.builtin,
		chroma.NameBuiltinPseudo:     s.keyword,
		chroma.NameAttribute:         s.attr,
		chroma.NameProperty:          s.attr,
		chroma.NameLabel:             s.decorator,
		chroma.NameDecorator:         s.decorator,
		chroma.NameEntity:            s.escape,
		chroma.NameVariable:          s.variable,
		chroma.NameVariableClass:     s.variable,
		chroma.NameVariableGlobal:    s.variable,
		chroma.NameVariableInstance:  s.variable,
		chroma.NameVariableMagic:     s.variable,
		chroma.NameConstant:          s.number,
		chroma.LiteralString:         s.str,
		chroma.LiteralStringDoc:      s.doc,
		chroma.LiteralStringEscape:   s.escape,
		chroma.LiteralStringRegex:    s.escape,
		chroma.LiteralStringInterpol: s.escape,
		chroma.LiteralStringSymbol:   s.attr,
		chroma.LiteralNumber:         s.number,
		chroma.LiteralDate:           s.number,
		chroma.Operator:              s.operator,
		chroma.OperatorWord:          s.keyword,
		chroma.GenericHeading:        "bold " + s.function,
		chroma.GenericSubheading:     "bold " + s.keyword,
		chroma.GenericInserted:       p.add,
		chroma.GenericDeleted:        p.del,
		chroma.GenericPrompt:         s.keyword,
		chroma.GenericTraceback:      s.number,
		chroma.GenericError:          s.number,
		chroma.GenericStrong:         "bold",
		chroma.Error:                 s.number,
	})
}

func (t theme) box() lipgloss.Style { return lipgloss.NewStyle().Background(t.boxBg) }

func (t theme) inputStyles() textarea.Styles {
	st := textarea.DefaultStyles(t.dark)
	bg := t.box()
	for _, s := range []*textarea.StyleState{&st.Focused, &st.Blurred} {
		s.Base = bg
		s.Text = bg
		s.CursorLine = bg
		s.EndOfBuffer = bg
		s.Placeholder = s.Placeholder.Background(t.boxBg)
		s.Prompt = bg
	}
	return st
}
