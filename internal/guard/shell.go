package guard

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

type Part struct {
	Text      string
	Words     []string
	Env       []string
	Redirects []string
	Glob      bool
}

type Parsed struct {
	Parts   []Part
	Dynamic bool
}

const (
	toWords = iota
	toOutput
	toInput
)

func Split(cmd string) Parsed {
	var p Parsed
	var cur strings.Builder
	var risky, glob bool
	var word strings.Builder
	var words, redirects []string
	inWord := false
	pending := toWords
	flushWord := func() {
		if !inWord {
			return
		}
		w := word.String()
		if risky && pending == toWords {
			glob = true
		}
		risky = false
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
			p.Parts = append(p.Parts, Part{Text: t, Words: rest, Env: env, Redirects: redirects, Glob: glob})
		}
		glob = false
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
				} else if r[j] == '`' || (r[j] == '$' && j+1 < len(r) && expands(r[j+1])) {
					p.Dynamic = true
				}
				j++
			}
			cur.WriteString(string(r[i:min(j+1, len(r))]))
			word.WriteString(unquoteDouble(r[i+1 : min(j, len(r))]))
			inWord = true
			i = j
		case c == '`':
			p.Dynamic = true
			cur.WriteRune(c)
		case c == '$' && i+1 < len(r) && (expands(r[i+1]) || r[i+1] == '\''):
			p.Dynamic = true
			cur.WriteRune(c)
			word.WriteRune(c)
			inWord = true
		case (c == '<' || c == '>') && i+1 < len(r) && r[i+1] == '(':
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
			if strings.HasPrefix(op, "<<") && op != "<<<" {
				p.Dynamic = true
			}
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
			if (c == '*' || c == '?' || c == '[' && i+1 < len(r) && r[i+1] != ' ') && (word.Len() == 0 || strings.HasPrefix(word.String(), "-")) {
				risky = true
			}
			if c == '{' && braceExpands(r[i+1:]) {
				p.Dynamic = true
			}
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

func expands(c rune) bool {
	return c == '(' || c == '{' || c == '[' || c == '_' || unicode.IsLetter(c) || unicode.IsDigit(c) || strings.ContainsRune("@*#?!$-", c)
}

func braceExpands(rest []rune) bool {
	for i, c := range rest {
		switch {
		case c == '}' || c == ' ' || c == '\t' || c == '\n':
			return false
		case c == ',' || c == '.' && i+1 < len(rest) && rest[i+1] == '.':
			return true
		}
	}
	return false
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
	"which": true, "type": true, "stat": true, "du": true, "df": true,
	"grep": true, "egrep": true, "fgrep": true, "date": true, "uname": true, "whoami": true,
	"basename": true, "dirname": true, "realpath": true, "readlink": true, "diff": true, "cmp": true,
	"cut": true, "tr": true, "nl": true, "true": true, "false": true,
	"jq": true, "printf": true, "test": true, "[": true, "hostname": true, "sw_vers": true, "id": true,
	"md5": true, "shasum": true, "sha256sum": true, "md5sum": true, "column": true, "comm": true, "cd": true,
	"sleep": true, "seq": true, "expr": true, "uptime": true, "ps": true, "lsof": false,
}

var readOnlySub = map[string]map[string]bool{
	"git": {"status": true, "log": true, "diff": true, "show": true, "rev-parse": true, "ls-files": true,
		"blame": true, "describe": true, "shortlog": true, "reflog": true, "grep": true, "ls-tree": true,
		"cat-file": true, "merge-base": true, "rev-list": true, "whatchanged": true, "worktree": false},
	"go":   {"version": true, "env": true, "list": true, "doc": true, "vet": true},
	"npm":  {"ls": true, "list": true},
	"gh":   {"status": true},
	"brew": {"list": true},
}

func IsReadOnly(p Part) bool {
	if len(p.Words) == 0 || len(p.Env) > 0 || WritesFiles(p) {
		return false
	}
	name := p.Words[0]
	args := p.Words[1:]
	if readOnly[name] {
		return true
	}
	if p.Glob {
		return false
	}
	switch name {
	case "find":
		return !anyArg(args, "-exec", "-execdir", "-delete", "-ok", "-okdir", "-fprint", "-fprintf", "-fls", "-fprint0")
	case "sort":
		return !anyArg(args, "-o*", "--output*", "--compress-program*") && !shortFlag(args, 'o')
	case "uniq":
		return len(operands(args)) <= 1
	case "tree":
		return !anyArg(args, "-o*")
	case "file":
		return !anyArg(args, "-C", "--compile")
	case "rg":
		return !anyArg(args, "--pre*")
	case "sed":
		return sedPrints(args)
	case "git":
		return gitReadOnly(args)
	case "go":
		if goRisky(args) {
			return false
		}
		if firstNonFlag(args) == "list" && slices.ContainsFunc(args, func(a string) bool { return strings.Contains(a, "@") }) {
			return false
		}
	case "less":
		return !anyArg(singleDash(args), "-o*", "-O*", "-log-file*", "-LOG-FILE*", "-k*", "-lesskey*") && !shortFlag(args, 'o') && !shortFlag(args, 'O') && !shortFlag(args, 'k')
	case "npm", "brew", "cargo", "gh":
		if slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, "-") }) {
			return false
		}
	}
	if subs, ok := readOnlySub[name]; ok {
		return subs[firstNonFlag(args)]
	}
	if len(args) == 1 && !strings.ContainsRune(name, '/') && (args[0] == "--version" || args[0] == "--help") {
		return true
	}
	return false
}

func anyArg(args []string, patterns ...string) bool {
	for _, a := range args {
		for _, pat := range patterns {
			if a == pat || strings.HasSuffix(pat, "*") && strings.HasPrefix(a, strings.TrimSuffix(pat, "*")) {
				return true
			}
		}
	}
	return false
}

func shortFlag(args []string, flag rune) bool {
	for _, a := range args {
		if len(a) > 1 && a[0] == '-' && a[1] != '-' && strings.ContainsRune(a[1:], flag) {
			return true
		}
	}
	return false
}

func operands(args []string) []string {
	var out []string
	for _, a := range args {
		if !strings.HasPrefix(a, "-") || a == "-" {
			out = append(out, a)
		}
	}
	return out
}

var sedPrint = regexp.MustCompile(`^\s*((\d+|\$|/[^/;]*/)(\s*,\s*(\d+|\$|/[^/;]*/|[+~]\d+))?)?\s*!?\s*p\s*$`)

func sedPrints(args []string) bool {
	quiet := false
	var scripts, rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-n" || a == "--quiet" || a == "--silent":
			quiet = true
		case a == "-e" && i+1 < len(args):
			scripts = append(scripts, args[i+1])
			i++
		case strings.HasPrefix(a, "--expression="):
			scripts = append(scripts, strings.TrimPrefix(a, "--expression="))
		case a == "-E" || a == "-r" || a == "-s" || a == "-u" || a == "-z" || a == "--posix":
		case strings.HasPrefix(a, "-") && a != "-":
			return false
		default:
			rest = append(rest, a)
		}
	}
	if len(scripts) == 0 && len(rest) > 0 {
		scripts, rest = rest[:1], rest[1:]
	}
	if !quiet || len(scripts) == 0 {
		return false
	}
	for _, sc := range scripts {
		for _, cmd := range strings.Split(sc, ";") {
			if !sedPrint.MatchString(cmd) {
				return false
			}
		}
	}
	return true
}

var gitConfigRead = map[string]bool{"--get": true, "--get-all": true, "--get-regexp": true, "--get-urlmatch": true, "--list": true, "-l": true,
	"--global": true, "--local": true, "--system": true, "--show-origin": true, "--show-scope": true, "--name-only": true, "-z": true, "--null": true,
	"--includes": true, "--no-includes": true, "--bool": true, "--int": true, "--path": true}

func singleDash(args []string) []string {
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = a
		if strings.HasPrefix(a, "--") && len(a) > 2 {
			out[i] = a[1:]
		}
	}
	return out
}

func goRisky(args []string) bool {
	return anyArg(singleDash(args), "-toolexec*", "-exec*", "-vettool*", "-overlay*", "-w", "-u", "-modfile*", "-pgo*", "-ldflags*", "-gcflags*", "-asmflags*", "-gccgoflags*", "-C*")
}

func AllowSafe(p Part) bool {
	return !p.Glob && !(len(p.Words) > 0 && p.Words[0] == "go" && goRisky(p.Words[1:]))
}

var gitGlobalSafe = map[string]bool{"--no-pager": true, "-P": true, "--no-optional-locks": true, "--literal-pathspecs": true, "--no-replace-objects": true}

func gitReadOnly(args []string) bool {
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			break
		}
		if !gitGlobalSafe[a] {
			return false
		}
	}
	if anyArg(args, "--output*", "--ext-diff", "-O*", "--open-files-in-pager*") {
		return false
	}
	sub := firstNonFlag(args)
	rest := args
	for i, a := range args {
		if a == sub {
			rest = args[i+1:]
			break
		}
	}
	switch sub {
	case "branch":
		for _, a := range rest {
			if !(a == "-a" || a == "-r" || a == "-v" || a == "-vv" || a == "--list" || a == "--show-current" || a == "--all" || strings.HasPrefix(a, "--contains") || strings.HasPrefix(a, "--merged") || strings.HasPrefix(a, "--format")) {
				return false
			}
		}
		return true
	case "remote":
		return len(rest) == 0 || (len(rest) == 1 && rest[0] == "-v")
	case "stash":
		return len(rest) >= 1 && (rest[0] == "list" || rest[0] == "show")
	case "config":
		reads := false
		for _, a := range rest {
			if strings.HasPrefix(a, "-") {
				if !gitConfigRead[a] && !strings.HasPrefix(a, "--type=") {
					return false
				}
				reads = reads || strings.HasPrefix(a, "--get") || a == "--list" || a == "-l"
			}
		}
		return reads && len(operands(rest)) <= 2
	}
	return readOnlySub["git"][sub]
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
