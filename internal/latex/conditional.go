package latex

import "strings"

// choose evaluates the conditional command whose arguments start at offset i.
// Macros use these mostly to test whether an optional argument was given. It
// returns the text that applies and the offset after the conditional, or false
// if name is not a conditional or its outcome is not known.
func (m *Macros) choose(name, text string, i, at int) (chosen string, end int, ok bool) {
	switch name {
	case `\ifx`, `\if`, `\iftrue`, `\iffalse`:
		return m.primitive(name, text, i, at)
	case `\mathchoice`, `\@ifstar`, `\ifthenelse`, `\ifblank`, `\ifstrempty`, `\notblank`:
	default:
		if m.switches[name] != unknown {
			return m.primitive(name, text, i, at)
		}
		if !strings.HasPrefix(name, `\If`) {
			return "", 0, false
		}
	}
	r := NewArgReader(text, i)
	read := func() string {
		arg, err := r.Required()
		if err != nil {
			ok = false
		}
		return arg.Body
	}
	ok = true
	if name == `\mathchoice` { // One version for each size of formula.
		chosen = read()
		read()
		read()
		read()
		return chosen, r.Offset(), ok
	}

	if name == `\@ifstar` { // Two versions, for a star and for none.
		star, plain := read(), read()
		if r.skip('*') {
			return star, r.Offset(), ok
		}
		return plain, r.Offset(), ok
	}

	test, both := strings.CutSuffix(name, "TF")
	onlyTrue, onlyFalse := false, false
	if !both && strings.HasPrefix(name, `\If`) {
		if test, onlyTrue = strings.CutSuffix(name, "T"); !onlyTrue {
			test, onlyFalse = strings.CutSuffix(name, "F")
		}
	}
	var holds bool
	switch arg := read(); test {
	case `\IfNoValue`:
		holds = arg == noValue
	case `\IfValue`:
		holds = arg != noValue
	case `\IfBoolean`:
		holds = arg == `\BooleanTrue`
		ok = ok && (holds || arg == `\BooleanFalse`)
	case `\IfBlank`, `\ifblank`, `\ifstrempty`:
		holds = strings.TrimSpace(arg) == ""
	case `\notblank`:
		holds = strings.TrimSpace(arg) != ""
	case `\ifthenelse`:
		var known bool
		holds, known = ifThenElse(arg)
		ok = ok && known
	default:
		return "", 0, false
	}
	var yes, no string
	if !onlyFalse {
		yes = read()
	}
	if !onlyTrue {
		no = read()
	}
	if holds {
		return yes, r.Offset(), ok
	}
	return no, r.Offset(), ok
}

// ifThenElse evaluates a test of \ifthenelse. Only \isempty and \equal are
// supported, and two texts that differ must not contain macros.
func ifThenElse(test string) (holds, known bool) {
	r := NewArgReader(test, 0)
	name, _ := r.Required()
	a, err := r.Required()
	if err != nil {
		return false, false
	}
	switch name.Raw {
	case `\isempty`:
		holds, known = strings.TrimSpace(a.Body) == "", true
	case `\equal`:
		b, err := r.Required()
		if err != nil {
			return false, false
		}
		holds = strings.TrimSpace(a.Body) == strings.TrimSpace(b.Body)
		known = holds || !strings.Contains(a.Body+b.Body, `\`)
	}
	return holds, known && r.next() == 0
}

// primitive evaluates a conditional that ends in \fi.
func (m *Macros) primitive(name, text string, i, at int) (chosen string, end int, ok bool) {
	r := NewArgReader(text, i)
	holds := name == `\iftrue` || m.switches[name] == applies
	switch name {
	case `\ifx`:
		a, errA := r.Required()
		b, errB := r.Required()
		meaningA, knownA := m.meaning(a.Raw, at)
		meaningB, knownB := m.meaning(b.Raw, at)
		if errA != nil || errB != nil || !knownA || !knownB {
			return "", 0, false
		}
		holds = meaningA == meaningB
	case `\if`:
		// The usual test for an empty argument: \if\relax\detokenize{#1}\relax.
		var args [3]Argument
		for n := range args {
			var err error
			if args[n], err = r.Required(); err != nil {
				return "", 0, false
			}
		}
		if args[0].Raw != `\relax` || args[1].Raw != `\detokenize` {
			return "", 0, false
		}
		if holds = args[2].Body == ""; holds && !strings.HasPrefix(text[r.Offset():], `\relax`) {
			return "", 0, false
		}
		if holds {
			r.Required()
		}
	}

	// Find the parts, stepping over conditionals inside them.
	yes, start, depth := "", r.Offset(), 0
	alternative := false
	for j := start; j < len(text); {
		kind, n := scan(text[j:])
		word := text[j : j+n]
		switch {
		case kind != ControlWord:
		case word == `\fi` && depth > 0:
			depth--
		case word == `\fi`:
			last := text[start:j]
			if !alternative {
				yes, last = last, ""
			}
			if !holds {
				yes = last
			}
			// As in TeX, a space after \relax or \else does not count.
			return strings.TrimLeft(yes, " \t"), j + n, true
		case word == `\else` && depth == 0 && !alternative:
			yes, start, alternative = text[start:j], j+n, true
		case endsInFi(word):
			depth++
		}
		j += n
	}
	return "", 0, false
}

// endsInFi reports whether a command starts a TeX conditional. Papers make
// more of them with \newif.
func endsInFi(command string) bool {
	switch command {
	case `\iff`, `\ifoot`, `\ifthenelse`, `\ifblank`, `\ifstrempty`:
		return false
	}
	return strings.HasPrefix(command, `\if`)
}

// meaning returns what \ifx compares: the body of a macro, or the token itself.
func (m *Macros) meaning(token string, at int) (string, bool) {
	switch def := m.lookup(token, at); {
	case token == `\empty`:
		return "macro ", true
	case token == `\undefined`:
		return "", false
	case def == nil:
		return token, true
	case def.builtin:
		return def.body, true
	default:
		return "macro " + def.body, !def.opaque
	}
}
