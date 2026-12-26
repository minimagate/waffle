package guard

import (
	"strings"
)

type Part struct {
	Text      string
	Words     []string
	Redirects []string
}

type Parsed struct {
	Parts   []Part
	Dynamic bool
}

func Split(cmd string) Parsed {
	var p Parsed
	var cur strings.Builder
	var word strings.Builder
	var words, redirects []string
	inWord := false
	pendingRedirect := false
	flushWord := func() {
		if !inWord {
			return
		}
		w := word.String()
		if pendingRedirect {
			redirects = append(redirects, w)
			pendingRedirect = false
		} else {
			words = append(words, w)
		}
		word.Reset()
		inWord = false
	}
	flushPart := func() {
		flushWord()
		t := strings.TrimSpace(cur.String())
		if t != "" {
			p.Parts = append(p.Parts, Part{Text: t, Words: words, Redirects: redirects})
		}
		cur.Reset()
		words, redirects = nil, nil
		pendingRedirect = false
	}
	r := []rune(cmd)
	for i := 0; i < len(r); i++ {
		c := r[i]
		switch {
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
				} else if r[j] == '`' || (r[j] == '$' && j+1 < len(r) && r[j+1] == '(') {
					p.Dynamic = true
				}
				j++
			}
			cur.WriteString(string(r[i:min(j+1, len(r))]))
			word.WriteString(string(r[i+1 : min(j, len(r))]))
			inWord = true
			i = j
		case c == '`':
			p.Dynamic = true
			cur.WriteRune(c)
		case c == '$' && i+1 < len(r) && (r[i+1] == '(' || r[i+1] == '{'):
			p.Dynamic = true
			cur.WriteRune(c)
			word.WriteRune(c)
			inWord = true
		case c == '<' && i+1 < len(r) && r[i+1] == '(':
			p.Dynamic = true
			cur.WriteRune(c)
		case c == '>' && i+1 < len(r) && r[i+1] == '(':
			p.Dynamic = true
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
		case c == '&':
			if i+1 < len(r) && r[i+1] == '>' {
				flushWord()
				cur.WriteString("&>")
				i++
				if i+1 < len(r) && r[i+1] == '>' {
					cur.WriteRune('>')
					i++
				}
				pendingRedirect = true
				continue
			}
			if i > 0 && (r[i-1] == '>' || r[i-1] == '<') {
				cur.WriteRune(c)
				continue
			}
			flushPart()
		case c == '>' || c == '<':
			isOut := c == '>'
			cur.WriteRune(c)
			prefix := word.String()
			if inWord && (prefix == "1" || prefix == "2") {
				word.Reset()
				inWord = false
			} else {
				flushWord()
			}
			for i+1 < len(r) && (r[i+1] == '>' || r[i+1] == '<') {
				i++
				cur.WriteRune(r[i])
			}
			if i+1 < len(r) && r[i+1] == '&' {
				i++
				cur.WriteRune('&')
				j := i + 1
				for j < len(r) && (r[j] >= '0' && r[j] <= '9' || r[j] == '-') {
					cur.WriteRune(r[j])
					j++
				}
				i = j - 1
				continue
			}
			if isOut {
				pendingRedirect = true
			} else {
				pendingRedirect = false
				for i+1 < len(r) && r[i+1] == ' ' {
					i++
					cur.WriteRune(' ')
				}
				j := i + 1
				for j < len(r) && r[j] != ' ' && r[j] != ';' && r[j] != '|' && r[j] != '&' {
					cur.WriteRune(r[j])
					j++
				}
				i = j - 1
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
	for i := range p.Parts {
		p.Parts[i].Words = stripEnvAssignments(p.Parts[i].Words)
	}
	return p
}

func stripEnvAssignments(words []string) []string {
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

func (p Part) Normalized() string {
	return strings.Join(p.Words, " ")
}

func WritesFiles(p Part) bool {
	for _, r := range p.Redirects {
		if r != "/dev/null" && r != "/dev/stdout" && r != "/dev/stderr" {
			return true
		}
	}
	return false
}

var readOnly = map[string]bool{
	"ls": true, "cat": true, "head": true, "tail": true, "wc": true, "pwd": true, "echo": true,
	"which": true, "type": true, "file": true, "stat": true, "du": true, "df": true, "tree": true,
	"rg": true, "grep": true, "egrep": true, "fgrep": true, "date": true, "uname": true, "whoami": true,
	"basename": true, "dirname": true, "realpath": true, "readlink": true, "diff": true, "cmp": true,
	"sort": true, "uniq": true, "cut": true, "tr": true, "nl": true, "less": true, "true": true, "false": true,
	"jq": true, "printf": true, "test": true, "[": true, "hostname": true, "sw_vers": true, "id": true,
	"md5": true, "shasum": true, "sha256sum": true, "md5sum": true, "column": true, "comm": true, "cd": true,
	"sleep": true, "seq": true, "expr": true, "uptime": true, "ps": true, "lsof": false,
}

var readOnlySub = map[string]map[string]bool{
	"git": {"status": true, "log": true, "diff": true, "show": true, "rev-parse": true, "ls-files": true,
		"blame": true, "describe": true, "shortlog": true, "reflog": true, "grep": true, "ls-tree": true,
		"cat-file": true, "merge-base": true, "rev-list": true, "whatchanged": true, "worktree": false},
	"go":    {"version": true, "env": true, "list": true, "doc": true, "vet": true},
	"cargo": {"tree": true, "metadata": true},
	"npm":   {"ls": true, "list": true, "view": true, "outdated": true},
	"gh":    {"status": true},
	"brew":  {"list": true, "info": true, "search": true},
}

func IsReadOnly(p Part) bool {
	if len(p.Words) == 0 || WritesFiles(p) {
		return false
	}
	name := p.Words[0]
	args := p.Words[1:]
	if readOnly[name] {
		return true
	}
	switch name {
	case "find":
		for _, a := range args {
			switch a {
			case "-exec", "-execdir", "-delete", "-ok", "-okdir", "-fprint", "-fprintf", "-fls", "-fprint0":
				return false
			}
		}
		return true
	case "sed":
		hasN := false
		for _, a := range args {
			if a == "-i" || strings.HasPrefix(a, "-i") || a == "--in-place" || strings.HasPrefix(a, "--in-place") {
				return false
			}
			if a == "-n" {
				hasN = true
			}
		}
		return hasN
	case "git":
		sub := firstNonFlag(args)
		if sub == "branch" {
			for _, a := range args[1:] {
				if !(a == "-a" || a == "-r" || a == "-v" || a == "-vv" || a == "--list" || a == "--show-current" || a == "--all" || strings.HasPrefix(a, "--contains") || strings.HasPrefix(a, "--merged") || strings.HasPrefix(a, "--format")) {
					return false
				}
			}
			return true
		}
		if sub == "remote" {
			return len(args) == 1 || (len(args) == 2 && args[1] == "-v")
		}
		if sub == "stash" {
			return len(args) >= 2 && (args[1] == "list" || args[1] == "show")
		}
		if sub == "config" {
			for _, a := range args[1:] {
				if a == "--get" || a == "--list" || a == "-l" || strings.HasPrefix(a, "--get") {
					return true
				}
			}
			return false
		}
		return readOnlySub["git"][sub]
	}
	if subs, ok := readOnlySub[name]; ok {
		return subs[firstNonFlag(args)]
	}
	if len(args) == 1 && (args[0] == "--version" || args[0] == "-v" || args[0] == "-V" || args[0] == "--help" || args[0] == "version") {
		return true
	}
	return false
}

func firstNonFlag(args []string) string {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "-C" || a == "-c" || a == "--git-dir" || a == "--work-tree" {
			i++
			continue
		}
		if strings.HasPrefix(a, "-") {
			continue
		}
		return a
	}
	return ""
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
