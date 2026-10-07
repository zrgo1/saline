package latex

import (
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
)

const (
	maxExpansions   = 10_000
	maxExpandedSize = 1 << 20
)

// Macros holds a paper's own macro definitions and where each one applies.
type Macros struct {
	defs map[string][]*macro

	// The settings of switches such as \ifdraft at the end of the document.
	switches map[string]outcome
}

type macro struct {
	start, end int // Offsets in the document between which it applies.
	params     []parameter
	body       string
	builtin    bool // A \let copy of a command the paper does not define.
	opaque     bool // Defined in a way that is not supported.
}

// internalName matches commands that only package code can use.
var internalName = regexp.MustCompile(`\\[A-Za-z]*@`)

// latex3Name matches LaTeX3 functions such as \tl_set:Nn, which only compute.
var latex3Name = regexp.MustCompile(`\\[A-Za-z_]+:[A-Za-z]+\s*[{\\#]`)

// CollectMacros reads the definitions in a document and in its local style
// files. A definition applies from where it appears to the end of its group or
// environment. Style definitions apply everywhere.
//
// Definitions with delimited parameters are not supported, nor are those that
// use themselves, the rarer
// argument types of \NewDocumentCommand. Those in styles that use package
// internals are left out, since they are about layout and not notation. Uses of
// all these macros stay as written.
func CollectMacros(text string, styles ...string) *Macros {
	m := &Macros{defs: map[string][]*macro{}}
	for _, style := range styles {
		m.collect(style, true)
	}
	m.collect(text, false)
	c := conditions{switches: map[string]outcome{}}
	for kind, cmd := range walk(text) {
		c.read(text, kind, cmd)
	}
	m.switches = c.switches
	return m
}

func (m *Macros) collect(src string, style bool) {
	type group struct {
		kind   string
		macros []*macro // Defined directly inside this group.
	}
	var groups []group
	leave := func(kind string, at int) {
		for i := len(groups) - 1; i >= 0; i-- {
			if groups[i].kind != kind {
				continue
			}
			for _, g := range groups[i:] {
				for _, def := range g.macros {
					def.end = at
				}
			}
			groups = groups[:i]
			return
		}
	}

	for kind, cmd := range walk(src) {
		at := cmd.Offset
		if style {
			at = -1
		}
		switch kind {
		case OpenBrace:
			groups = append(groups, group{kind: "{"})
			continue
		case CloseBrace:
			leave("{", at)
			continue
		case ControlWord:
		default:
			continue
		}

		switch cmd.Name {
		case `\begingroup`, `\bgroup`:
			groups = append(groups, group{kind: `\begingroup`})
		case `\endgroup`, `\egroup`:
			leave(`\begingroup`, at)
		case `\begin`, `\end`:
			arg, err := NewArgReader(src, cmd.End).Required()
			if err != nil || arg.Body == "document" {
				continue
			}
			if cmd.Name == `\begin` {
				groups = append(groups, group{kind: "env " + arg.Body})
			} else {
				leave("env "+arg.Body, at)
			}
		default:
			name, def, ok := m.definition(src, cmd, at)
			if !ok {
				continue
			}
			// It still replaces an earlier definition. Conference styles first
			// define \section as empty, and then as their own layout.
			def.opaque = def.opaque || style && internalName.MatchString(def.body)
			def.body = withoutComments(def.body)
			// \renewcommand{\small}{\@setfontsize\small...} would never end.
			def.opaque = def.opaque || uses(def.body, name)
			switch cmd.Name {
			case `\providecommand`, `\ProvideDocumentCommand`, `\ProvideExpandableDocumentCommand`:
				if m.lookup(name, at) != nil {
					continue
				}
			}
			def.start, def.end = at, math.MaxInt
			m.defs[name] = append(m.defs[name], &def)
			if len(groups) > 0 && cmd.Name != `\gdef` && cmd.Name != `\xdef` {
				last := &groups[len(groups)-1]
				last.macros = append(last.macros, &def)
			}
		}
	}
}

// uses reports whether a text contains a command.
func uses(text, command string) bool {
	for text != "" {
		_, n := scan(text)
		if text[:n] == command {
			return true
		}
		text = text[n:]
	}
	return false
}

// lookup returns the latest definition that applies at an offset, or nil.
func (m *Macros) lookup(name string, at int) *macro {
	defs := m.defs[name]
	for i := len(defs) - 1; i >= 0; i-- {
		if defs[i].start <= at && at < defs[i].end {
			return defs[i]
		}
	}
	return nil
}

// definition reads the macro that cmd defines. It returns false for any other
// command and for definitions that are malformed.
func (m *Macros) definition(src string, cmd Command, at int) (name string, def macro, ok bool) {
	i := cmd.End
	starred := strings.HasPrefix(src[i:], "*")
	if starred {
		i++
	}
	r := NewArgReader(src, i)
	readName := func() bool {
		arg, err := r.Required()
		name = strings.TrimSpace(arg.Body)
		if err != nil || name == "" {
			return false
		}
		kind, n := scan(name)
		return n == len(name) && (kind == ControlWord || kind == ControlSymbol) &&
			!strings.HasPrefix(src[r.Offset():], "@")
	}

	switch cmd.Name {
	case `\newcommand`, `\renewcommand`, `\providecommand`, `\DeclareRobustCommand`:
		if !readName() {
			return "", def, false
		}
		def.params, ok = commandParameters(r)
		if !ok {
			return "", def, false
		}
		body, err := r.Required()
		def.body = body.Body
		return name, def, err == nil

	case `\newenvironment`, `\renewenvironment`:
		env, err := r.Required()
		if err != nil {
			return "", def, false
		}
		if def.params, ok = commandParameters(r); !ok {
			return "", def, false
		}
		body, err := r.Required()
		def.body = body.Body
		return environmentKey(env.Body), def, err == nil

	case `\DeclareMathOperator`:
		if !readName() {
			return "", def, false
		}
		body, err := r.Required()
		def.body = `\operatorname{` + body.Body + `}`
		if starred {
			def.body = `\operatorname*{` + body.Body + `}`
		}
		return name, def, err == nil

	case `\NewDocumentCommand`, `\RenewDocumentCommand`, `\ProvideDocumentCommand`, `\DeclareDocumentCommand`,
		`\NewExpandableDocumentCommand`, `\RenewExpandableDocumentCommand`,
		`\ProvideExpandableDocumentCommand`, `\DeclareExpandableDocumentCommand`:
		if !readName() {
			return "", def, false
		}
		spec, err := r.Required()
		if err != nil {
			return "", def, false
		}
		body, err := r.Required()
		def.body = body.Body
		def.params, ok = documentParameters(spec.Body)
		def.opaque = !ok || latex3Name.MatchString(def.body)
		return name, def, err == nil

	case `\DeclarePairedDelimiter`, `\DeclarePairedDelimiterX`, `\DeclarePairedDelimiterXPP`:
		if !readName() {
			return "", def, false
		}
		def, ok = pairedDelimiter(r, cmd.Name)
		return name, def, ok

	case `\def`, `\gdef`, `\edef`, `\xdef`:
		if !readName() {
			return "", def, false
		}
		start := r.Offset()
		open := start
		for open < len(src) && src[open] != '{' {
			if src[open] == '}' {
				return "", def, false
			}
			_, n := scan(src[open:])
			open += n
		}
		body, err := NewArgReader(src, open).Required()
		if err != nil {
			return "", def, false
		}
		def.body = body.Body
		// Only plain parameter text such as #1#2 is supported.
		params := strings.TrimSpace(src[start:open])
		def.params = requiredParameters(len(params) / 2)
		for j := 0; j < len(def.params) && !def.opaque; j++ {
			def.opaque = params[2*j:2*j+2] != "#"+strconv.Itoa(j+1)
		}
		def.opaque = def.opaque || len(params)%2 != 0
		return name, def, true

	case `\let`:
		if !readName() {
			return "", def, false
		}
		target, err := r.Required()
		if err == nil && target.Body == "=" {
			target, err = r.Required()
		}
		if err != nil || target.Raw != target.Body {
			return "", def, false
		}
		if known := m.lookup(target.Body, at); known != nil {
			return name, *known, true
		}
		if strings.HasPrefix(target.Body, `\`) {
			def.body, def.builtin = target.Body, true
		} else {
			def.opaque = true
		}
		return name, def, true
	}
	return "", def, false
}

// environmentKey is the name under which the opening code of an environment is
// kept. No command can have it.
func environmentKey(env string) string { return `\begin{` + env + "}" }

// Environment returns the code that one of the paper's own environments runs
// before its content, with macros expanded. It reads the arguments at r, whose
// source must be the document. It returns false for other environments.
func (m *Macros) Environment(r *ArgReader, env string, at int) (string, bool) {
	def := m.lookup(environmentKey(env), at)
	if def == nil || def.opaque {
		return "", false
	}
	body, end, ok := def.apply(r.src, r.pos)
	if !ok {
		return "", false
	}
	code, err := m.Expand(body, at)
	if err != nil {
		return "", false
	}
	r.pos = end
	return code, true
}

// Resolve returns the definition of a macro without parameters at an offset
// in the document. It returns false for other commands.
func (m *Macros) Resolve(name string, at int) (string, bool) {
	def := m.lookup(name, at)
	if def == nil || def.opaque || len(def.params) > 0 {
		return "", false
	}
	return def.body, true
}

// Expand replaces the paper's own macros in text, using the definitions that
// apply at the given offset in the document. It also evaluates conditionals
// that depend only on a macro's arguments or on a switch, and removes comments and \xspace. A
// macro whose arguments are missing stays as written.
//
// Unlike TeX, it keeps the space after a macro name, so \OPT is x reads as
// intended. It returns an error if expansion does not end.
func (m *Macros) Expand(text string, at int) (string, error) {
	var out []byte
	expansions := 0
	for i := 0; i < len(text); {
		kind, n := scan(text[i:])
		token := text[i : i+n]
		next := i + n
		switch kind {
		case Comment:
			var blank bool
			if i, blank = afterComment(text, next); blank {
				out = append(out, '\n')
			}
			continue
		case ControlWord, ControlSymbol:
			if token == `\@` && strings.HasPrefix(text[next:], "ifstar") {
				token, next = `\@ifstar`, next+len("ifstar")
			}
			if token == `\xspace` {
				i = next
				continue
			}
			def := m.lookup(token, at)
			if def != nil && def.builtin && !def.opaque {
				// Written out directly, so \let\old\vec cannot loop
				// when \vec is then redefined using \old.
				out = join(out, def.body)
				i = next
				continue
			}
			var body string
			var end int
			var ok bool
			if def == nil {
				body, end, ok = m.choose(token, text, next, at)
			} else if !def.opaque {
				body, end, ok = def.apply(text, next)
			}
			if ok {
				expansions++
				// The rest may be long, so it is copied only once.
				space := ""
				if needsSpace(body, text[end:]) {
					space = " "
				}
				text, i = body+space+text[end:], 0
				if expansions > maxExpansions {
					return "", errors.New("macro expansion does not end")
				}
				if len(out)+len(text) > maxExpandedSize {
					return "", errors.New("expanded text is too long")
				}
				continue
			}
			if kind == ControlWord {
				next = skipOpaque(text, next, token)
			}
		}
		out = join(out, text[i:next])
		i = next
	}
	return string(out), nil
}

// afterComment returns the offset after the line break and indent that follow a
// comment, which TeX drops with it, and whether a blank line comes next.
func afterComment(text string, i int) (next int, blank bool) {
	if i == len(text) {
		return i, false
	}
	_, n := scan(text[i:])
	i += n
	for i < len(text) && (text[i] == ' ' || text[i] == '\t') {
		i++
	}
	return i, i < len(text) && (text[i] == '\r' || text[i] == '\n')
}

// withoutComments cleans the body of a macro. A comment at its end would
// otherwise take the space after a use of the macro.
func withoutComments(body string) string {
	var out []byte
	for i := 0; i < len(body); {
		kind, n := scan(body[i:])
		if kind != Comment {
			out = join(out, body[i:i+n])
			i += n
			continue
		}
		var blank bool
		if i, blank = afterComment(body, i+n); blank {
			out = append(out, '\n')
		}
	}
	return string(out)
}

// apply reads the macro's arguments at offset i and returns its body with
// them filled in, and the offset after them.
func (d *macro) apply(text string, i int) (string, int, bool) {
	if len(d.params) == 0 {
		return d.body, i, true
	}
	r := NewArgReader(text, i)
	args := make([]string, len(d.params))
	for n, p := range d.params {
		var ok bool
		if args[n], ok = p.read(r); !ok {
			return "", 0, false
		}
	}

	var out []byte
	for i := 0; i < len(d.body); {
		if d.body[i] != '#' || i+1 == len(d.body) {
			// Copy up to the next #, stepping over control symbols such as \#.
			kind, n := scan(d.body[i:])
			if kind == Text || kind == Comment {
				if j := strings.IndexByte(d.body[i+1:i+n], '#'); j >= 0 {
					n = j + 1
				}
			}
			out = join(out, d.body[i:i+n])
			i += n
			continue
		}
		switch c := d.body[i+1]; {
		case '1' <= c && int(c-'0') <= len(d.params):
			out = join(out, args[c-'1'])
		case c == '#':
			out = append(out, '#')
		default:
			out = append(out, '#')
			i++
			continue
		}
		i += 2
	}
	return string(out), r.Offset(), true
}

// join appends next to text, adding a space if a control word would otherwise
// absorb its first letter.
func join(text []byte, next string) []byte {
	if needsSpace(text, next) {
		text = append(text, ' ')
	}
	return append(text, next...)
}

// needsSpace reports whether text ends in a control word that would absorb the
// first letter of next.
func needsSpace[T []byte | string](text T, next string) bool {
	if next == "" || !letter(next[0]) {
		return false
	}
	i := len(text)
	for i > 0 && letter(text[i-1]) {
		i--
	}
	slashes := 0
	for i-slashes > 0 && text[i-slashes-1] == '\\' {
		slashes++
	}
	return i < len(text) && slashes%2 == 1
}
