package tui

import (
	"reflect"
	"regexp"
	"strings"

	"charm.land/glamour/v2"
	"charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
	xansi "github.com/charmbracelet/x/ansi"
)

type markdown struct {
	width int
	dark  bool
	r     *glamour.TermRenderer
}

func (md *markdown) render(text string, width int, dark bool) string {
	if md.r == nil || md.width != width || md.dark != dark {
		r, err := glamour.NewTermRenderer(glamour.WithStyles(markdownStyle(dark)), glamour.WithChromaFormatter("terminal16m"), glamour.WithWordWrap(width))
		if err != nil {
			return text
		}
		md.r, md.width, md.dark = r, width, dark
	}
	out, err := md.r.Render(text)
	if err != nil {
		return text
	}
	lines := strings.Split(out, "\n")
	for len(lines) > 0 && blank(lines[0]) {
		lines = lines[1:]
	}
	for len(lines) > 0 && blank(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}
	for i, l := range lines {
		lines[i] = trailing.ReplaceAllString(l, "\x1b[0m")
	}
	return strings.Join(lines, "\n")
}

func blank(line string) bool { return strings.TrimSpace(xansi.Strip(line)) == "" }

func markdownStyle(dark bool) ansi.StyleConfig {
	cfg := styles.DarkStyleConfig
	if !dark {
		cfg = styles.LightStyleConfig
	}
	p := paletteFor(dark)
	code, inline := p.codeBlock, p.accent
	neutral(reflect.ValueOf(&cfg).Elem())
	zero := uint(0)
	cfg.Document.Margin = &zero
	cfg.Document.BlockPrefix = ""
	cfg.Document.BlockSuffix = ""
	cfg.Code.Prefix = ""
	cfg.Code.Suffix = ""
	cfg.Code.Color = &inline
	cfg.CodeBlock.Color = &code
	cfg.CodeBlock.Chroma = nil
	cfg.CodeBlock.Theme = codeThemes[dark]
	off := false
	for _, s := range []*ansi.StylePrimitive{&cfg.Link, &cfg.LinkText} {
		s.Color = &inline
		s.Underline = &off
		s.Bold = &off
	}
	cfg.H1.Prefix = "# "
	cfg.H1.Suffix = ""
	return cfg
}

var trailing = regexp.MustCompile(`( |\x1b\[[0-9;]*m)+$`)

func neutral(v reflect.Value) {
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			neutral(v.Elem())
		}
	case reflect.Struct:
		t := v.Type()
		for i := 0; i < v.NumField(); i++ {
			f := v.Field(i)
			if !f.CanSet() {
				continue
			}
			name := t.Field(i).Name
			if (name == "Color" || name == "BackgroundColor") && f.Kind() == reflect.Pointer {
				f.Set(reflect.Zero(f.Type()))
				continue
			}
			neutral(f)
		}
	}
}
