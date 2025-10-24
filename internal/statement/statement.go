// Package statement finds theorem-like statements in a paper.
package statement

import (
	"maps"
	"path"
	"slices"
	"strings"

	"saline/internal/latex"
)

// Statement is a theorem, lemma, definition or similar. Body is what the
// author wrote. Text and Title have the paper's macros expanded and comments
// removed.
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
}

// open is an environment whose \end has not been reached.
type open struct {
	env       string
	offset    int
	bodyStart int
	index     int // Position in the results, or -1 if not a statement.
}

// Extract returns the statements in reading order. Files are the bundle's
// contents, used to find theorem declarations and macros in local styles.
// Statements that never end are left out and reported as problems.
func Extract(doc *latex.Document, files map[string]string) ([]Statement, []latex.Problem) {
	src := doc.Text
	macros := latex.CollectMacros(src, contents(files, ".sty")...)
	names := declarations(src, contents(files, ".sty", ".cls"))
	var found []Statement
	var problems []latex.Problem
	var stack []open
	closed := map[int]bool{}

	for cmd := range latex.Commands(src) {
		name, r := cmd.Name, latex.NewArgReader(src, cmd.End)
		var env string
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
			next := open{env: env, offset: cmd.Offset, index: -1}
			theorem, title, ok := header(r, env)
			if printed, declared := names[theorem]; ok && declared {
				pos := doc.Position(cmd.Offset)
				next.index, next.bodyStart = len(found), r.Offset()
				found = append(found, Statement{
					Environment: theorem, Name: printed, Title: title, Labels: []string{},
					Path: pos.Path, Line: pos.Line, Column: pos.Column,
				})
			}
			stack = append(stack, next)
		case `\end`:
			// Drop anything left open inside. Ignore an \end without a \begin.
			for i := len(stack) - 1; i >= 0; i-- {
				if stack[i].env != env {
					continue
				}
				if n := stack[i].index; n >= 0 {
					s := &found[n]
					s.Body = strings.TrimSpace(src[stack[i].bodyStart:cmd.Offset])
					var err error
					if s.Text, err = macros.Expand(s.Body, stack[i].offset); err != nil {
						s.Text = s.Body
						problems = append(problems, problem(*s, err.Error()))
					}
					if title, err := macros.Expand(s.Title, stack[i].offset); err == nil {
						s.Title = title
					}
					s.Text = strings.TrimSpace(s.Text)
					closed[n] = true
				}
				stack = stack[:i]
				break
			}
		case `\label`:
			// A label inside a nested equation or list belongs to that instead.
			if len(stack) == 0 || stack[len(stack)-1].index < 0 {
				continue
			}
			if arg, err := r.Required(); err == nil {
				s := &found[stack[len(stack)-1].index]
				s.Labels = append(s.Labels, arg.Body)
			}
		}
	}

	statements := []Statement{}
	for i, s := range found {
		if closed[i] {
			statements = append(statements, s)
			continue
		}
		problems = append(problems, problem(s, "has no matching end"))
	}
	return statements, problems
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

// header reads what follows \begin{env}, up to the statement itself. It
// returns the theorem environment, which for thm-restate is an argument:
// \begin{restatable}[title]{theorem}{macro}.
func header(r *latex.ArgReader, env string) (theorem, title string, ok bool) {
	note, _, err := r.Optional()
	title = strings.TrimSpace(note.Body)
	if env != "restatable" && env != "restatable*" {
		// A bad title is left in the body.
		return env, title, true
	}
	if err != nil {
		return "", "", false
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
