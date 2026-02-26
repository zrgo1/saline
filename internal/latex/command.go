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
		for kind, cmd := range walk(src) {
			if kind == ControlWord && !yield(cmd) {
				return
			}
		}
	}
}

// walk yields every token with the omissions described at Commands.
func walk(src string) iter.Seq2[Kind, Command] {
	return func(yield func(Kind, Command) bool) {
		for i := 0; i < len(src); {
			kind, n := scan(src[i:])
			cmd := Command{Name: src[i : i+n], Offset: i, End: i + n}
			if !yield(kind, cmd) {
				return
			}
			i = cmd.End
			if kind == ControlWord {
				if cmd.Name == `\begin` {
					// Keep the closing command so callers can balance environments.
					i, _ = verbatimEnd(src, i)
				} else {
					i = skipOpaque(src, i, cmd.Name)
				}
			}
		}
	}
}

// skipOpaque returns the offset after any verbatim text or macro definition
// that the command ending at i introduces, or i if there is none.
func skipOpaque(src string, i int, command string) int {
	switch command {
	case `\begin`:
		_, end := verbatimEnd(src, i)
		return end
	case `\verb`:
		return skipVerb(src, i)
	}
	return skipDefinition(src, i, command)
}

// verbatimEnd locates the closing command of a verbatim environment, or
// returns i twice if none was found.
func verbatimEnd(src string, i int) (start, end int) {
	r := NewArgReader(src, i)
	arg, err := r.Required()
	if err != nil {
		return i, i
	}
	switch arg.Body {
	case "verbatim", "verbatim*", "Verbatim", "lstlisting", "minted", "comment", "filecontents", "filecontents*":
		closing := `\end{` + arg.Body + `}`
		if n := strings.Index(src[r.Offset():], closing); n >= 0 {
			start := r.Offset() + n
			return start, start + len(closing)
		}
	}
	return i, i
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
	case `\DeclareMathOperator`:
		spec = "rr"
	case `\newenvironment`, `\renewenvironment`:
		spec = "roorr"
	case `\NewDocumentCommand`, `\RenewDocumentCommand`, `\ProvideDocumentCommand`, `\DeclareDocumentCommand`,
		`\NewExpandableDocumentCommand`, `\RenewExpandableDocumentCommand`,
		`\ProvideExpandableDocumentCommand`, `\DeclareExpandableDocumentCommand`, `\DeclarePairedDelimiter`:
		spec = "rrr"
	case `\DeclarePairedDelimiterX`:
		spec = "rorrr"
	case `\DeclarePairedDelimiterXPP`:
		spec = "rorrrrr"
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
