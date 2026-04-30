package statement

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"saline/internal/latex"
)

// The most text to keep around a statement, in characters. In a sample of
// algorithms, symbols were mostly explained in the last few paragraphs before
// the box, and sometimes in the one after it.
const (
	maxBefore = 2000
	maxAfter  = 1000

	// On each side of an equation.
	maxBeside = 500
)

// span is a range of offsets in the source.
type span struct{ start, end int }

// layout records what surrounding text must leave out or keep together.
type layout struct {
	dropped  []span // Proofs, figures, algorithm boxes and similar.
	whole    []span // Statements in start order, which may contain blank lines.
	headings []heading

	src      string
	macros   *latex.Macros
	expanded map[span]string // Each paragraph is near several others.
}

// expand returns a range with macros expanded, or as written if that fails.
func (l *layout) expand(s span) string {
	text, ok := l.expanded[s]
	if !ok {
		var err error
		if text, err = l.macros.Expand(l.src[s.start:s.end], s.start); err != nil {
			text = l.src[s.start:s.end]
		}
		text = strings.TrimSpace(text)
		l.expanded[s] = text
	}
	return text
}

var blankLine = regexp.MustCompile(`\n[ \t\r]*\n\s*`)

// isDropped reports whether an environment's content is left out of the text
// around a statement.
func isDropped(env string) bool {
	switch strings.TrimSuffix(env, "*") {
	case "proof", "figure", "wrapfigure", "table", "wraptable", "tikzpicture", "thebibliography", "comment", "abstract",
		"verbatim", "Verbatim", "lstlisting", "minted":
		return true
	}
	return false
}

func isHeading(command string) bool {
	switch command {
	case `\part`, `\chapter`, `\section`, `\subsection`, `\appendix`:
		return true
	}
	return false
}

func isEquation(env string) bool {
	switch strings.TrimSuffix(env, "*") {
	case "equation", "align", "gather", "multline", "eqnarray", "flalign", "alignat", "subequations", "IEEEeqnarray", "dmath", "displaymath":
		return true
	}
	return false
}

// equation returns an equation and the text around it, with macros expanded.
func (l *layout) equation(s span) string {
	before, after := l.around(s, maxBeside, maxBeside)
	return strings.TrimSpace(before + "\n" + l.expand(s) + "\n" + after)
}

// around returns the paragraphs before and after a range, in the same section,
// with macros expanded.
func (l *layout) around(s span, limitBefore, limitAfter int) (before, after string) {
	start, end := 0, len(l.src)
	for _, h := range l.headings {
		if h.at < s.start {
			start = max(start, h.at)
		} else if h.at >= s.end {
			end = min(end, h.at)
		}
	}
	// Something that contains the range itself is neither dropped nor kept
	// whole. An algorithm is often inside a figure, for example.
	encloses := func(o span) bool { return o.start <= s.start && s.end <= o.end }
	inside := *l
	inside.dropped = slices.DeleteFunc(slices.Clone(l.dropped), encloses)
	inside.whole = slices.DeleteFunc(slices.Clone(l.whole), encloses)
	l = &inside
	paragraphs := l.paragraphs(span{start, s.start})
	slices.Reverse(paragraphs)
	kept := l.collect(paragraphs, limitBefore, func(text string, limit int) string {
		runes := []rune(text)
		text = string(runes[len(runes)-limit:])
		if _, suffix, ok := strings.Cut(text, " "); ok && suffix != "" {
			text = suffix
		}
		return "[...] " + text
	})
	slices.Reverse(kept)
	before = strings.Join(kept, "\n\n")

	kept = l.collect(l.paragraphs(span{s.end, end}), limitAfter, func(text string, limit int) string {
		text = string([]rune(text)[:limit])
		if i := strings.LastIndex(text, " "); i > 0 {
			text = text[:i]
		}
		return text + " [...]"
	})
	return before, strings.Join(kept, "\n\n")
}

// paragraphs splits a range at blank lines, except inside a statement, and
// leaves out what is dropped.
func (l *layout) paragraphs(within span) []span {
	gaps := slices.Clone(l.dropped)
	// Both ranges are in start order. The furthest statement end tells us
	// whether the gap is inside any statement, even when statements nest.
	var whole, wholeEnd int
	for _, m := range blankLine.FindAllStringIndex(l.src[within.start:within.end], -1) {
		gap := span{within.start + m[0], within.start + m[1]}
		for whole < len(l.whole) && l.whole[whole].start < gap.start {
			wholeEnd = max(wholeEnd, l.whole[whole].end)
			whole++
		}
		if gap.end >= wholeEnd {
			gaps = append(gaps, gap)
		}
	}
	slices.SortFunc(gaps, func(a, b span) int { return a.start - b.start })
	var out []span
	at := within.start
	for _, gap := range append(gaps, span{within.end, within.end}) {
		if gap.start < at || gap.start > within.end {
			continue // Outside the range, or inside something dropped.
		}
		out = append(out, span{at, gap.start})
		at = gap.end
	}
	return out
}

// collect expands paragraphs in the given order while they fit in limit
// characters. It cuts the first one if that alone is too long.
func (l *layout) collect(paragraphs []span, limit int, cut func(string, int) string) []string {
	var kept []string
	for _, p := range paragraphs {
		text := l.expand(p)
		if text == "" {
			continue // Only comments.
		}
		n := utf8.RuneCountInString(text)
		if n > limit {
			if len(kept) == 0 {
				kept = append(kept, cut(text, limit))
			}
			break
		}
		kept = append(kept, text)
		limit -= n
	}
	return kept
}
