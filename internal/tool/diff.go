package tool

import (
	"fmt"
	"strings"
)

func diff(a, b string) string {
	if a == b {
		return ""
	}
	x := splitLines(a)
	y := splitLines(b)
	pre := 0
	for pre < len(x) && pre < len(y) && x[pre] == y[pre] {
		pre++
	}
	suf := 0
	for suf < len(x)-pre && suf < len(y)-pre && x[len(x)-1-suf] == y[len(y)-1-suf] {
		suf++
	}
	xm := x[pre : len(x)-suf]
	ym := y[pre : len(y)-suf]
	if len(xm)*len(ym) > 4_000_000 {
		var sb strings.Builder
		for i, l := range xm {
			fmt.Fprintf(&sb, "-%d\t%s\n", pre+i+1, l)
		}
		for i, l := range ym {
			fmt.Fprintf(&sb, "+%d\t%s\n", pre+i+1, l)
		}
		return sb.String()
	}
	n, m := len(xm), len(ym)
	lcs := make([][]int32, n+1)
	for i := range lcs {
		lcs[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if xm[i] == ym[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	type op struct {
		kind byte
		text string
		ln   int
	}
	var ops []op
	for k := max(0, pre-2); k < pre; k++ {
		ops = append(ops, op{' ', x[k], k + 1})
	}
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && xm[i] == ym[j]:
			ops = append(ops, op{' ', xm[i], pre + j + 1})
			i++
			j++
		case i < n && (j == m || lcs[i+1][j] >= lcs[i][j+1]):
			ops = append(ops, op{'-', xm[i], pre + i + 1})
			i++
		default:
			ops = append(ops, op{'+', ym[j], pre + j + 1})
			j++
		}
	}
	for k := 0; k < min(2, suf); k++ {
		ln := len(y) - suf + k
		ops = append(ops, op{' ', y[ln], ln + 1})
	}
	var sb strings.Builder
	for _, o := range ops {
		fmt.Fprintf(&sb, "%c%d\t%s\n", o.kind, o.ln, o.text)
	}
	return sb.String()
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}
