// Package statement finds theorem-like statements in a paper.
package statement

import (
	"strings"

	"saline/internal/latex"
)

// Statement is a theorem, lemma, definition or similar, as the author wrote
// it. Macros are not expanded.
type Statement struct {
	Environment string   `json:"environment"`
	Name        string   `json:"name"`
	Title       string   `json:"title,omitempty"`
	Labels      []string `json:"labels"`
	Body        string   `json:"body"`
	Path        string   `json:"path"`
	Line        int      `json:"line"`
	Column      int      `json:"column"`
}

// open is an environment whose \end has not been reached.
type open struct {
	env       string
	bodyStart int
	index     int // Position in the results, or -1 if not a statement.
}

// Extract returns the statements in reading order. Files are the bundle's
// contents, used to find theorem declarations in local styles. Statements that
// never end are left out and reported as problems.
func Extract(doc *latex.Document, files map[string]string) ([]Statement, []latex.Problem) {
	src := doc.Text
	names := declarations(src, files)
	var found []Statement
	var problems []latex.Problem
	var stack []open
	closed := map[int]bool{}

	for cmd := range latex.Commands(src) {
		switch cmd.Name {
		case `\begin`:
			r := latex.NewArgReader(src, cmd.End)
			arg, err := r.Required()
			if err != nil {
				continue
			}
			env := open{env: arg.Body, index: -1}
			theorem, title, ok := header(r, arg.Body)
			if name, declared := names[theorem]; ok && declared {
				pos := doc.Position(cmd.Offset)
				env.index, env.bodyStart = len(found), r.Offset()
				found = append(found, Statement{
					Environment: theorem, Name: name, Title: title, Labels: []string{},
					Path: pos.Path, Line: pos.Line, Column: pos.Column,
				})
			}
			stack = append(stack, env)
		case `\end`:
			arg, err := latex.NewArgReader(src, cmd.End).Required()
			if err != nil {
				continue
			}
			// Drop anything left open inside. Ignore an \end without a \begin.
			for i := len(stack) - 1; i >= 0; i-- {
				if stack[i].env != arg.Body {
					continue
				}
				if n := stack[i].index; n >= 0 {
					found[n].Body = strings.TrimSpace(src[stack[i].bodyStart:cmd.Offset])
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
			if arg, err := latex.NewArgReader(src, cmd.End).Required(); err == nil {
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
		problems = append(problems, latex.Problem{
			Position: latex.Position{Path: s.Path, Line: s.Line, Column: s.Column},
			Msg:      s.Environment + " has no matching end",
		})
	}
	return statements, problems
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
