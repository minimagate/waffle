package guard

import (
	"strings"
)

type Part struct {
	Text      string
	Words     []string
	Env       []string
	Redirects []string
}

type Parsed struct {
	Parts []Part
}

const (
	toWords = iota
	toOutput
	toInput
)

func Split(cmd string) Parsed {
	var p Parsed
	var cur strings.Builder
	var word strings.Builder
	var words, redirects []string
	inWord := false
	pending := toWords
	flushWord := func() {
		if !inWord {
			return
		}
		w := word.String()
		switch pending {
		case toOutput:
			redirects = append(redirects, w)
		case toWords:
			words = append(words, w)
		}
		pending = toWords
		word.Reset()
		inWord = false
	}
	flushPart := func() {
		flushWord()
		t := strings.TrimSpace(cur.String())
		if t != "" {
			env, rest := splitEnv(words)
			p.Parts = append(p.Parts, Part{Text: t, Words: rest, Env: env, Redirects: redirects})
		}
		cur.Reset()
		words, redirects = nil, nil
		pending = toWords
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
			pending = toOutput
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
			if strings.Contains(op, ">") {
				pending = toOutput
			} else {
				pending = toInput
			}
		case c == ' ' || c == '\t':
			flushWord()
			cur.WriteRune(c)
		default:
			cur.WriteRune(c)
			word.WriteRune(c)
			inWord = true
		}
	}
	flushPart()
	return p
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

func splitEnv(words []string) (env, rest []string) {
	for len(words) > 0 {
		w := words[0]
		eq := strings.IndexByte(w, '=')
		if eq <= 0 || strings.ContainsAny(w[:eq], "/.-") {
			break
		}
		env = append(env, w)
		words = words[1:]
	}
	return env, words
}

func (p Part) Normalized() string {
	return strings.Join(p.Words, " ")
}

func Wildcard(pattern, s string) bool {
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
