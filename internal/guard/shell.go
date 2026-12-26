package guard

import (
	"strings"
)

type part struct {
	Text  string
	Words []string
}

func (p part) normalized() string {
	return strings.Join(p.Words, " ")
}

func splitCommand(cmd string) []part {
	var parts []part
	var cur strings.Builder
	var word strings.Builder
	var words []string
	inWord, target := false, false
	flushWord := func() {
		if !inWord {
			return
		}
		if !target {
			words = append(words, word.String())
		}
		target = false
		word.Reset()
		inWord = false
	}
	flushPart := func() {
		flushWord()
		if t := strings.TrimSpace(cur.String()); t != "" {
			parts = append(parts, part{Text: t, Words: withoutEnv(words)})
		}
		cur.Reset()
		words = nil
		target = false
	}
	r := []rune(cmd)
	for i := 0; i < len(r); i++ {
		c := r[i]
		switch {
		case c == '#' && !inWord:
			for i+1 < len(r) && r[i+1] != '\n' {
				i++
			}
		case c == '\\' && i+1 < len(r):
			cur.WriteRune(c)
			cur.WriteRune(r[i+1])
			if r[i+1] != '\n' {
				word.WriteRune(r[i+1])
				inWord = true
			}
			i++
		case c == '\'':
			j := i + 1
			for j < len(r) && r[j] != '\'' {
				j++
			}
			cur.WriteString(string(r[i:min(j+1, len(r))]))
			word.WriteString(string(r[i+1 : min(j, len(r))]))
			inWord = true
			i = j
		case c == '"':
			j := i + 1
			for j < len(r) && r[j] != '"' {
				if r[j] == '\\' {
					j++
				}
				j++
			}
			cur.WriteString(string(r[i:min(j+1, len(r))]))
			word.WriteString(unquoteDouble(r[i+1 : min(j, len(r))]))
			inWord = true
			i = j
		case (c == '<' || c == '>') && i+1 < len(r) && r[i+1] == '(':
			cur.WriteRune(c)
			cur.WriteRune('(')
			i++
		case c == '$' && i+1 < len(r) && r[i+1] == '(':
			flushPart()
			i++
		case c == '(' || c == ')' || c == '`':
			flushPart()
		case c == '{' && !inWord && len(words) == 0:
			flushPart()
		case c == '}' && !inWord:
			flushPart()
		case c == ';' || c == '\n':
			flushPart()
		case c == '&' && i+1 < len(r) && r[i+1] == '&':
			flushPart()
			i++
		case c == '|' && i+1 < len(r) && r[i+1] == '|':
			flushPart()
			i++
		case c == '|':
			flushPart()
			if i+1 < len(r) && r[i+1] == '&' {
				i++
			}
		case c == '&' && i+1 < len(r) && r[i+1] == '>':
			flushWord()
			cur.WriteString("&>")
			i++
			if i+1 < len(r) && r[i+1] == '>' {
				cur.WriteRune('>')
				i++
			}
			target = true
		case c == '&':
			flushPart()
		case c == '>' || c == '<':
			if inWord && isDigits(word.String()) {
				word.Reset()
				inWord = false
			} else {
				flushWord()
			}
			op := string(c)
			for i+1 < len(r) && (r[i+1] == '>' || r[i+1] == '<') {
				i++
				op += string(r[i])
			}
			if op == ">" && i+1 < len(r) && r[i+1] == '|' {
				i++
				op += "|"
			}
			cur.WriteString(op)
			if i+1 < len(r) && r[i+1] == '&' {
				i++
				cur.WriteRune('&')
				j := i + 1
				for j < len(r) && (r[j] >= '0' && r[j] <= '9' || r[j] == '-') {
					j++
				}
				if j > i+1 && (j == len(r) || strings.ContainsRune(" \t\n;|&)<>", r[j])) {
					cur.WriteString(string(r[i+1 : j]))
					i = j - 1
					continue
				}
			}
			target = true
		case c == ' ' || c == '\t' || c == '\r':
			flushWord()
			cur.WriteRune(c)
		default:
			cur.WriteRune(c)
			word.WriteRune(c)
			inWord = true
		}
	}
	flushPart()
	return parts
}

func unquoteDouble(r []rune) string {
	var sb strings.Builder
	for k := 0; k < len(r); k++ {
		if r[k] == '\\' && k+1 < len(r) && strings.ContainsRune("$`\"\\\n", r[k+1]) {
			k++
			if r[k] != '\n' {
				sb.WriteRune(r[k])
			}
			continue
		}
		sb.WriteRune(r[k])
	}
	return sb.String()
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func withoutEnv(words []string) []string {
	for len(words) > 0 {
		w := words[0]
		eq := strings.IndexByte(w, '=')
		if eq <= 0 || strings.ContainsAny(w[:eq], "/.-") {
			break
		}
		words = words[1:]
	}
	return words
}

func wildcard(pattern, s string) bool {
	pattern = strings.TrimSpace(pattern)
	s = strings.TrimSpace(s)
	px, sx := 0, 0
	star, mark := -1, 0
	for sx < len(s) {
		if px < len(pattern) && pattern[px] == '*' {
			star, mark = px, sx
			px++
		} else if px < len(pattern) && pattern[px] == s[sx] {
			px++
			sx++
		} else if star >= 0 {
			px = star + 1
			mark++
			sx = mark
		} else {
			return false
		}
	}
	for px < len(pattern) && pattern[px] == '*' {
		px++
	}
	return px == len(pattern)
}
