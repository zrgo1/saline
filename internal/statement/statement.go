// Package statement finds theorem-like statements and algorithms in a paper.
package statement

import (
	"cmp"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"saline/internal/latex"
)

// Statement is a theorem, lemma, definition or similar. Body is what the
// author wrote. Text and Title have the paper's macros expanded and comments
// removed.
//
// An algorithm box is also a statement. Its title is its caption.
type Statement struct {
	Environment string   `json:"environment"`
	Name        string   `json:"name"`
	Title       string   `json:"title,omitempty"`
	Labels      []string `json:"labels"`
	Body        string   `json:"body"`
	Text        string   `json:"text"`
	Path        string   `json:"path"`
	Line        int      `json:"line"`
	Column      int      `json:"column"`

	// Before and After are the nearest paragraphs in the same section, with
	// macros expanded. They often define the symbols that a statement uses.
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`

	// Algorithm is true for an algorithm box. It is false for a theorem-like
	// environment that the paper happens to call an algorithm.
	Algorithm bool `json:"-"`
}

// Equation is a displayed formula with a label. Text is the formula together
// with the text around it, which often explains its symbols.
type Equation struct {
	Labels []string `json:"labels"`
	Text   string   `json:"text"`
	Path   string   `json:"path"`
	Line   int      `json:"line"`

	at span
}

// Extracted is what Saline reads from a paper, in reading order.
type Extracted struct {
	Statements []Statement
	Paragraphs []Statement // Ordinary text. The name is "Paragraph".
	Equations  []Equation
	Problems   []latex.Problem
}

// open is an environment whose \end has not been reached.
type open struct {
	env       string
	offset    int
	bodyStart int
	index     int      // Position in the results, or -1 if not a statement.
	labels    []string // Of an equation.
}

type candidate struct {
	Statement
	lead string // Expanded text that a wrapper adds before the content.
	at   span   // Zero until a matching end is found.
}

type openEnvironments []open

// pop removes the nearest matching environment and anything left open inside it.
func (stack *openEnvironments) pop(env string) (open, bool) {
	for i, entry := range slices.Backward(*stack) {
		if entry.env == env {
			*stack = (*stack)[:i]
			return entry, true
		}
	}
	return open{}, false
}

// Extract reads the statements and the equations that have a label. Files are
// the bundle's contents, used to find theorem declarations and macros in local
// styles. Statements that never end are left out and reported as problems.
func Extract(doc *latex.Document, files map[string]string) Extracted {
	src := doc.Text
	macros := latex.CollectMacros(src, contents(files, ".sty")...)
	names := declarations(src, contents(files, ".sty", ".cls"))
	var found []candidate
	var equations []Equation
	var problems []latex.Problem
	var stack openEnvironments
	page := layout{src: src, macros: macros, expanded: map[span]string{}}

	for cmd := range latex.Commands(src) {
		name, r := cmd.Name, latex.NewArgReader(src, cmd.End)
		var env string
		if isHeading(name) {
			page.headings = append(page.headings, newHeading(src, cmd))
			continue
		}
		if name == `\begin` || name == `\end` {
			arg, err := r.Required()
			if err != nil {
				continue
			}
			env = arg.Body
		} else if body, ok := macros.Resolve(name, cmd.Offset); ok {
			// A shorthand such as \newcommand{\bthm}{\begin{theorem}}.
			if name, env, ok = shorthand(body); !ok {
				continue
			}
		}

		switch name {
		case `\begin`:
			if env == "document" {
				page.headings = append(page.headings, heading{at: r.Offset()})
			}
			next := open{env: env, offset: cmd.Offset, index: -1}
			var theorem, title, printed string
			var declared bool
			var wrapper opening
			var ok bool
			if !isAlgorithm(env) {
				wrapper, ok = unwrap(r, macros, names, env, cmd.Offset)
			}
			if ok {
				theorem, title, printed, declared = wrapper.theorem, wrapper.title, wrapper.name, true
			} else {
				theorem, title, ok = header(src, r, env)
				printed, declared = names[theorem]
			}
			box := !declared && isAlgorithm(env)
			if box {
				printed, title = "Algorithm", "" // What header read is a placement such as [ht].
			}
			if ok && (declared || box) {
				pos := doc.Position(cmd.Offset)
				next.index, next.bodyStart = len(found), r.Offset()
				found = append(found, candidate{lead: wrapper.lead, Statement: Statement{
					Environment: theorem, Name: printed, Title: title, Labels: labels(wrapper.lead),
					Path: pos.Path, Line: pos.Line, Column: pos.Column, Algorithm: box,
				}})
			}
			stack = append(stack, next)
		case `\end`:
			if env == "document" {
				page.headings = append(page.headings, heading{at: cmd.Offset})
			}
			entry, ok := stack.pop(env)
			if !ok {
				continue
			}
			whole := span{entry.offset, r.Offset()}
			if isDropped(env) || isAlgorithm(env) {
				page.dropped = append(page.dropped, whole)
			}
			if len(entry.labels) > 0 {
				pos := doc.Position(whole.start)
				equations = append(equations, Equation{Labels: entry.labels, Path: pos.Path, Line: pos.Line, at: whole})
			}
			if entry.index >= 0 {
				s := &found[entry.index]
				s.Body = strings.TrimSpace(src[entry.bodyStart:cmd.Offset])
				var err error
				if s.Text, err = macros.Expand(s.Body, entry.offset); err != nil {
					s.Text = s.Body
					problems = append(problems, problem(s.Statement, err.Error()))
				}
				if title, err := macros.Expand(s.Title, entry.offset); err == nil {
					s.Title = title
				}
				s.Text = strings.TrimSpace(s.lead + "\n" + s.Text)
				s.at = whole
				page.whole = append(page.whole, whole)
			}
		case `\caption`, `\captionof`, `\TitleOfAlgo`:
			// A caption may be inside a minipage or similar.
			for i := len(stack) - 1; i >= 0; i-- {
				if n := stack[i].index; n >= 0 {
					if found[n].Algorithm && found[n].Title == "" {
						found[n].Title = caption(src, cmd)
					}
					break
				}
			}
		case `\label`:
			label, ok := readLabel(r)
			if !ok {
				continue
			}
			// A label inside a nested equation or list belongs to that instead.
			// In an algorithm it often marks a line, and a reference to a line
			// is best answered with the whole algorithm.
			inEquation := false
			for i := len(stack) - 1; i >= 0; i-- {
				if !inEquation && isEquation(stack[i].env) {
					inEquation = true
					stack[i].labels = append(stack[i].labels, strings.TrimSpace(label))
				}
				n := stack[i].index
				if n < 0 {
					continue
				}
				if i == len(stack)-1 || found[n].Algorithm {
					found[n].Labels = append(found[n].Labels, label)
				}
				break
			}
		}
	}

	slices.SortFunc(page.whole, func(a, b span) int { return cmp.Compare(a.start, b.start) })
	statements := []Statement{}
	for _, s := range found {
		if s.at == (span{}) {
			problems = append(problems, problem(s.Statement, "has no matching end"))
			continue
		}
		s.Before, s.After = page.around(s.at, maxBefore, maxAfter)
		statements = append(statements, s.Statement)
	}
	slices.SortFunc(equations, func(a, b Equation) int { return cmp.Compare(a.at.start, b.at.start) })
	for i := range equations {
		equations[i].Text = page.equation(equations[i].at)
	}
	return Extracted{Statements: statements, Paragraphs: page.ordinary(doc, statements), Equations: equations, Problems: problems}
}

// readLabel reads the argument of \label. The cleveref package adds an optional
// one with the kind of thing it names: \label[lemma]{lem:a}.
func readLabel(r *latex.ArgReader) (string, bool) {
	r.Optional()
	arg, err := r.Required()
	return arg.Body, err == nil
}

// labels returns the labels in a text.
func labels(text string) []string {
	out := []string{}
	for cmd := range latex.Commands(text) {
		if cmd.Name == `\label` {
			if label, ok := readLabel(latex.NewArgReader(text, cmd.End)); ok {
				out = append(out, label)
			}
		}
	}
	return out
}

func problem(s Statement, msg string) latex.Problem {
	return latex.Problem{
		Position: latex.Position{Path: s.Path, Line: s.Line, Column: s.Column},
		Msg:      s.Environment + " " + msg,
	}
}

// shorthand reports whether a macro body is just \begin{env} or \end{env}.
func shorthand(body string) (command, env string, ok bool) {
	body = strings.TrimSpace(body)
	for _, command := range []string{`\begin`, `\end`} {
		if !strings.HasPrefix(body, command+"{") {
			continue
		}
		r := latex.NewArgReader(body, len(command))
		arg, err := r.Required()
		return command, arg.Body, err == nil && r.Offset() == len(body)
	}
	return "", "", false
}

// contents returns the files with the given extensions, in path order.
func contents(files map[string]string, extensions ...string) []string {
	var out []string
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if slices.Contains(extensions, path.Ext(name)) {
			out = append(out, files[name])
		}
	}
	return out
}

var restateMark = regexp.MustCompile(`^\s*\\restateref[a-z]*\s*\{[^{}]*\}`)

// header reads what follows \begin{env}, up to the statement itself. It
// returns the theorem environment, which for thm-restate is an argument:
// \begin{restatable}[title]{theorem}{macro}.
func header(src string, r *latex.ArgReader, env string) (theorem, title string, ok bool) {
	note, _, err := r.Optional()
	title = strings.TrimSpace(note.Body)
	if env != "restatable" && env != "restatable*" {
		// A bad title is left in the body.
		return env, title, true
	}
	if err != nil {
		return "", "", false
	}
	// Some templates first add a mark that leads to the proof, as in
	// \begin{restatable}\restateref{label}{theorem}{macro}.
	if mark := restateMark.FindString(src[r.Offset():]); mark != "" {
		*r = *latex.NewArgReader(src, r.Offset()+len(mark))
	}
	inner, err := r.Required()
	if err != nil {
		return "", "", false
	}
	if _, err := r.Required(); err != nil {
		return "", "", false
	}
	return inner.Body, title, true
}

// isAlgorithm reports whether an environment is an algorithm box. The names
// come from the algorithm, algorithm2e and algo packages, and from common
// wrappers.
func isAlgorithm(env string) bool {
	switch strings.ToLower(strings.TrimSuffix(env, "*")) {
	case "algorithm", "algorithm2e", "algo", "algocf", "breakablealgorithm", "lyxalgorithm":
		return true
	}
	return false
}

// caption returns the text of a caption command without any label in it, or
// an empty string if it cannot be read.
func caption(src string, cmd latex.Command) string {
	start := cmd.End
	if strings.HasPrefix(src[start:], "*") {
		start++
	}
	r := latex.NewArgReader(src, start)
	if cmd.Name == `\captionof` {
		if kind, err := r.Required(); err != nil || !isAlgorithm(kind.Body) {
			return ""
		}
	}
	return readTitle(r)
}

// readTitle reads the argument of a caption or a heading, without any label in
// it.
func readTitle(r *latex.ArgReader) string {
	if _, _, err := r.Optional(); err != nil { // A short form for the table of contents.
		return ""
	}
	arg, err := r.Required()
	if err != nil || !strings.HasPrefix(arg.Raw, "{") {
		return ""
	}
	text := arg.Body
	for label := range latex.Commands(arg.Body) {
		if label.Name != `\label` {
			continue
		}
		r := latex.NewArgReader(arg.Body, label.End)
		if _, ok := readLabel(r); ok {
			text = strings.Replace(text, arg.Body[label.Offset:r.Offset()], "", 1)
		}
	}
	return strings.TrimSpace(text)
}
