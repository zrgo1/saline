package statement

import (
	"regexp"
	"strings"

	"saline/internal/latex"
)

// opening is what a paper's own environment does before its content, if it
// wraps a theorem:
//
//	\newenvironment{boxed}[2]{\begin{theorem}[#1]\label{#2}}{\end{theorem}}
type opening struct {
	theorem string
	name    string // As printed.
	title   string
	lead    string // What it adds before the content.
}

// unwrap reads the arguments of an environment at r. It returns false, and
// leaves r where it was, unless the environment starts exactly one theorem.
func unwrap(r *latex.ArgReader, macros *latex.Macros, names map[string]string, env string, at int) (opening, bool) {
	start := *r
	code, ok := macros.Environment(r, env, at)
	if !ok {
		return opening{}, false
	}
	var out opening
	begin, end := 0, 0
	for cmd := range latex.Commands(code) {
		// Some use the commands behind \begin{theorem}, which is just \theorem.
		theorem, inner := strings.TrimPrefix(cmd.Name, `\`), latex.NewArgReader(code, cmd.End)
		if cmd.Name == `\begin` {
			arg, err := inner.Required()
			if err != nil {
				continue
			}
			theorem = arg.Body
		}
		if _, ok := names[theorem]; !ok {
			continue
		}
		if out.theorem != "" {
			*r = start
			return opening{}, false // It depends on a condition that is not known.
		}
		out.theorem, begin, end = theorem, cmd.Offset, inner.Offset()
	}
	if out.theorem == "" {
		*r = start
		return opening{}, false
	}

	out.name = printedName(names[out.theorem], code[:begin])
	rest := latex.NewArgReader(code, end)
	if strings.TrimSpace(code[end:]) == "" {
		rest = r // The title, if any, comes from the author.
	}
	title, _, _ := rest.Optional()
	out.title = strings.TrimSpace(title.Body)
	if strings.HasPrefix(out.title, "{") && strings.HasSuffix(out.title, "}") {
		out.title = out.title[1 : len(out.title)-1]
	}
	if rest != r {
		out.lead = strings.TrimSpace(code[rest.Offset():])
	}
	return out, true
}

var (
	oneCommand   = regexp.MustCompile(`^\\[A-Za-z@]+$`)
	leadingWords = regexp.MustCompile(`^\pL+( \pL+)*`)
)

// printedName returns the name of a theorem. Environments for repeating an
// earlier theorem often set it just before, as in \def\name{Lemma~\ref{#1}}.
func printedName(name, code string) string {
	if !oneCommand.MatchString(name) {
		return name
	}
	i := strings.LastIndex(code, name)
	if i < 0 {
		return name
	}
	i += len(name)
	if strings.HasPrefix(code[i:], "}") {
		i++
	}
	value, err := latex.NewArgReader(code, i).Required()
	if err != nil {
		return name
	}
	if words := leadingWords.FindString(strings.TrimSpace(value.Body)); words != "" {
		return words
	}
	return "Restatement" // Only a reference, such as \Cref{#1}.
}
