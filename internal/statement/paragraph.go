package statement

import (
	"slices"
	"strings"
	"unicode/utf8"

	"saline/internal/latex"
)

const (
	// A paragraph shorter than this is joined with the next one, in characters.
	minParagraph = 400

	// Anything with fewer words is left out. It is mostly layout commands.
	minWords = 12
)

// heading is where a new topic starts. The start and end of the document have
// no title.
type heading struct {
	at    int
	after int // Where the text under it starts.
	title string
}

func newHeading(src string, cmd latex.Command) heading {
	start := cmd.End
	if strings.HasPrefix(src[start:], "*") {
		start++
	}
	r := latex.NewArgReader(src, start)
	title := readTitle(r)
	return heading{cmd.Offset, r.Offset(), title}
}

// ordinary returns the paper's text outside statements, proofs, figures and
// similar, starting at its first section. What comes before is the title page
// and the abstract. A paragraph's title is that of its section.
func (l *layout) ordinary(doc *latex.Document, statements []Statement) []Statement {
	text := *l
	text.dropped, text.whole = slices.Concat(l.dropped, l.whole), nil
	var out []Statement
	// Search results are identified by file and line, so each line can have one
	// entry. Clashes are rare, and mostly from a file that is included twice.
	seen := map[latex.Position]bool{}
	for _, s := range statements {
		seen[latex.Position{Path: s.Path, Line: s.Line}] = true
	}
	for i, h := range l.headings {
		if h.title == "" || strings.EqualFold(h.title, "abstract") {
			continue
		}
		end := len(l.src)
		if i+1 < len(l.headings) {
			end = l.headings[i+1].at
		}
		title, err := l.macros.Expand(h.title, h.at)
		if err != nil {
			title = h.title
		}
		for _, s := range text.joined(span{h.after, end}) {
			body := l.expand(s)
			if len(strings.Fields(PlainText(body))) < minWords {
				continue
			}
			pos := doc.Position(s.start)
			line := latex.Position{Path: pos.Path, Line: pos.Line}
			if seen[line] {
				continue
			}
			seen[line] = true
			p := Statement{Name: "Paragraph", Title: title, Labels: []string{}, Text: body, Path: pos.Path, Line: pos.Line, Column: pos.Column}
			p.Before, p.After = l.around(s, maxBefore, maxAfter)
			out = append(out, p)
		}
	}
	return out
}

// joined splits a range into paragraphs and joins short ones with what follows,
// unless something that was left out stands between them.
func (l *layout) joined(within span) []span {
	var out []span
	for _, p := range l.paragraphs(within) {
		raw := l.src[p.start:p.end]
		trimmed := strings.TrimLeft(raw, " \t\r\n")
		p.start += len(raw) - len(trimmed)
		p.end = p.start + len(strings.TrimRight(trimmed, " \t\r\n"))
		if p.start == p.end {
			continue
		}
		if n := len(out); n > 0 {
			last := &out[n-1]
			if utf8.RuneCountInString(l.src[last.start:last.end]) < minParagraph && strings.TrimSpace(l.src[last.end:p.start]) == "" {
				last.end = p.end
				continue
			}
		}
		out = append(out, p)
	}
	return out
}
