package knowledge

import (
	"strings"
	"testing"
)

func FuzzFrontmatter(f *testing.F) {
	for _, s := range []string{"---\nname: a\ndescription: >\n  long\n  text\ntools:\n  - read\n  - grep\n---\nbody", "---\r\nname: 'q'\r\n---\r\n", "no front", "---\n---", "---\n- x\n"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, text string) {
		meta, body := Frontmatter(text)
		if !strings.HasSuffix(text, body) {
			t.Fatalf("body %q is not the end of %q", body, text)
		}
		if !strings.HasPrefix(text, "---") && (body != text || len(meta) > 0) {
			t.Fatalf("text without frontmatter was changed: %q", text)
		}
	})
}
