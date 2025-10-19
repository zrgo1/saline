package latex

import (
	"iter"
	"strings"
)

// Command is a control word in a source text. Its arguments start at End.
type Command struct {
	Name   string
	Offset int
	End    int
}

// Commands yields the control words that a paper uses, in order. It leaves out
// comments, verbatim text and the contents of macro definitions. Conditionals
// are not interpreted, so both branches are included.
func Commands(src string) iter.Seq[Command] {
	return func(yield func(Command) bool) {
		for i := 0; i < len(src); {
			at := i
			kind, n := scan(src[i:])
			i += n
			if kind != ControlWord {
				continue
			}
			name := src[at:i]
			if !yield(Command{Name: name, Offset: at, End: i}) {
				return
			}
			switch name {
			case `\begin`:
				i = skipVerbatim(src, i)
			case `\verb`:
				i = skipVerb(src, i)
			default:
				i = skipDefinition(src, i, name)
			}
		}
	}
}

// skipVerbatim returns the offset after a verbatim environment whose \begin
// ends at i, or i for any other environment.
func skipVerbatim(src string, i int) int {
	r := NewArgReader(src, i)
	arg, err := r.Required()
	if err != nil {
		return i
	}
	switch arg.Body {
	case "verbatim", "verbatim*", "Verbatim", "lstlisting", "minted", "comment", "filecontents", "filecontents*":
		end := `\end{` + arg.Body + `}`
		if n := strings.Index(src[r.Offset():], end); n >= 0 {
			return r.Offset() + n + len(end)
		}
	}
	return i
}

// skipVerb returns the offset after inline verbatim text, as in \verb|x|.
func skipVerb(src string, i int) int {
	rest := strings.TrimPrefix(src[i:], "*")
	if rest == "" {
		return i
	}
	line := rest[1:]
	if end := strings.IndexAny(line, "\r\n"); end >= 0 {
		line = line[:end]
	}
	if end := strings.IndexByte(line, rest[0]); end >= 0 {
		return len(src) - len(rest) + 1 + end + 1
	}
	return i
}

// skipDefinition returns the offset after a macro definition, so that commands
// it names or contains are not taken as uses. It returns i for other commands
// and for definitions it cannot read.
func skipDefinition(src string, i int, command string) int {
	var spec string // r is a required argument and o an optional one.
	switch command {
	case `\newcommand`, `\renewcommand`, `\providecommand`, `\DeclareRobustCommand`:
		spec = "roor"
	case `\newenvironment`, `\renewenvironment`:
		spec = "roorr"
	case `\NewDocumentCommand`, `\RenewDocumentCommand`, `\ProvideDocumentCommand`, `\DeclareDocumentCommand`:
		spec = "rrr"
	case `\def`, `\edef`, `\gdef`, `\xdef`:
		// Parameter text can hold anything up to the opening brace.
		for j := i; j < len(src); {
			kind, n := scan(src[j:])
			if kind == OpenBrace {
				r := NewArgReader(src, j)
				if _, err := r.Required(); err != nil {
					return i
				}
				return r.Offset()
			}
			if kind == CloseBrace {
				return i
			}
			j += n
		}
		return i
	case `\let`:
		r := NewArgReader(src, i)
		arg, err := r.Required()
		if err == nil {
			arg, err = r.Required()
		}
		if err == nil && arg.Body == "=" {
			_, err = r.Required()
		}
		if err != nil {
			return i
		}
		return r.Offset()
	default:
		return i
	}

	start := i
	if strings.HasPrefix(src[i:], "*") {
		start++
	}
	r := NewArgReader(src, start)
	for _, kind := range spec {
		var err error
		if kind == 'o' {
			_, _, err = r.Optional()
		} else {
			_, err = r.Required()
		}
		if err != nil {
			return i
		}
	}
	return r.Offset()
}
