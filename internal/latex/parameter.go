package latex

import (
	"strconv"
	"strings"
)

// parameter says how a macro reads one of its arguments.
type parameter struct {
	kind     parameterKind
	fallback string // Used when an optional argument is missing.
}

type parameterKind int

const (
	required parameterKind = iota
	bracketed
	balanced // In brackets that may contain others.
	starred  // The argument is \BooleanTrue or \BooleanFalse.
	braced   // Optional, but in braces.
)

// noValue stands for a missing argument. \IfNoValueTF tests for it.
const noValue = `\NoValue`

func requiredParameters(n int) []parameter { return make([]parameter, n) }

func (p parameter) read(r *ArgReader) (string, bool) {
	switch p.kind {
	case starred:
		if r.skip('*') {
			return `\BooleanTrue`, true
		}
		return `\BooleanFalse`, true
	case bracketed, balanced:
		read := r.Optional
		if p.kind == balanced {
			read = r.Balanced
		}
		arg, found, err := read()
		if !found {
			return p.fallback, err == nil
		}
		return arg.Body, true
	case braced:
		if r.next() != '{' {
			return p.fallback, true
		}
	}
	arg, err := r.Required()
	return arg.Body, err == nil
}

// commandParameters reads the optional count and default that \newcommand and
// \newenvironment take, such as [2][x].
func commandParameters(r *ArgReader) ([]parameter, bool) {
	count, found, err := r.Optional()
	if err != nil || !found {
		return nil, err == nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(count.Body))
	if err != nil || n < 0 || n > 9 {
		return nil, false
	}
	params := requiredParameters(n)
	fallback, found, err := r.Optional()
	if err != nil {
		return nil, false
	}
	if found && n > 0 {
		params[0] = parameter{bracketed, fallback.Body}
	}
	return params, true
}

// documentParameters reads an argument specification of \NewDocumentCommand,
// such as "s O{} m". It returns false if a part of it is not supported.
func documentParameters(spec string) ([]parameter, bool) {
	var out []parameter
	r := NewArgReader(spec, 0)
	for r.next() != 0 {
		kind, err := r.Required()
		if err != nil {
			return nil, false
		}
		p := parameter{fallback: noValue}
		switch kind.Raw {
		case "+", "!": // Whether paragraphs or spaces are allowed.
			continue
		case ">":
			if processor, err := r.Required(); err != nil || strings.TrimSpace(processor.Body) != `\TrimSpaces` {
				return nil, false
			}
			continue
		case "m":
			p.kind = required
		case "s":
			p.kind = starred
		case "o", "O":
			p.kind = balanced
		case "g", "G":
			p.kind = braced
		default:
			return nil, false
		}
		if kind.Raw == "O" || kind.Raw == "G" {
			fallback, err := r.Required()
			if err != nil || strings.Contains(fallback.Body, "#") {
				return nil, false
			}
			p.fallback = fallback.Body
		}
		out = append(out, p)
	}
	return out, len(out) <= 9
}

// pairedDelimiter reads what follows the name in \DeclarePairedDelimiter and
// its X and XPP variants. The macro takes a star or a size before its
// arguments: \abs*{x} is \left|x\right| and \abs[\big]{x} is \big|x\big|.
func pairedDelimiter(r *ArgReader, command string) (def macro, ok bool) {
	count := 1
	if command != `\DeclarePairedDelimiter` {
		arg, found, err := r.Optional()
		if err != nil || !found {
			return def, false
		}
		if count, err = strconv.Atoi(strings.TrimSpace(arg.Body)); err != nil || count < 1 || count > 7 {
			return def, false
		}
	}
	names := []string{"left", "right"}
	switch command {
	case `\DeclarePairedDelimiterX`:
		names = []string{"left", "right", "body"}
	case `\DeclarePairedDelimiterXPP`:
		names = []string{"before", "left", "right", "after", "body"}
	}
	parts := map[string]string{"body": "#1"}
	for _, name := range names {
		arg, err := r.Required()
		if err != nil {
			return def, false
		}
		parts[name] = arg.Body
	}

	// The star and the size are parameters 1 and 2, so the others move up.
	for name, part := range parts {
		for n := count; n > 0; n-- {
			part = strings.ReplaceAll(part, "#"+strconv.Itoa(n), "#"+strconv.Itoa(n+2))
		}
		parts[name] = strings.ReplaceAll(part, `\delimsize`, `\IfBooleanTF{#1}{\middle}{#2}`)
	}
	def.params = append([]parameter{{kind: starred}, {kind: bracketed}}, requiredParameters(count)...)
	def.body = parts["before"] + `\IfBooleanTF{#1}{\left}{#2}` + parts["left"] + " " + parts["body"] +
		`\IfBooleanTF{#1}{\right}{#2}` + parts["right"] + parts["after"]
	// A body may define commands such as \given for use in its argument.
	def.opaque = strings.Contains(parts["body"], "command")
	return def, true
}
