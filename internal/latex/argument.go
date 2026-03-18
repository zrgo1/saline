package latex

import (
	"fmt"
	"unicode/utf8"
)

// Argument is one macro argument as written in the source. Raw includes any
// delimiters and Body does not. Offsets are byte positions in the source.
type Argument struct {
	Raw        string
	Body       string
	Offset     int
	BodyOffset int
}

// SyntaxError reports where malformed or missing input was found. For an
// unterminated argument, that is its opening delimiter.
type SyntaxError struct {
	Offset int
	Line   int
	Column int
	Msg    string
}

func (e *SyntaxError) Error() string {
	return fmt.Sprintf("%d:%d: %s", e.Line, e.Column, e.Msg)
}

// ArgReader reads the arguments that follow a command. It skips spaces,
// comments and single line breaks before an argument, but not a blank line.
// A failed read leaves the position unchanged.
type ArgReader struct {
	src string
	pos int
}

// NewArgReader starts at offset, normally the end of a control sequence token.
func NewArgReader(src string, offset int) *ArgReader {
	return &ArgReader{src: src, pos: offset}
}

// Offset returns the position just after the last argument read.
func (r *ArgReader) Offset() int { return r.pos }

// Optional reads a bracketed argument. It returns false if there is none.
// As in LaTeX, the first ] outside braces ends it, so brackets do not nest.
func (r *ArgReader) Optional() (Argument, bool, error) {
	start := r.skipSpace()
	if start == len(r.src) || r.src[start] != '[' {
		return Argument{}, false, nil
	}
	arg, err := r.delimited(start, ']', false)
	return arg, err == nil, err
}

// Balanced is like Optional, but brackets do nest, as in the arguments of
// commands made by \NewDocumentCommand.
func (r *ArgReader) Balanced() (Argument, bool, error) {
	start := r.skipSpace()
	if start == len(r.src) || r.src[start] != '[' {
		return Argument{}, false, nil
	}
	arg, err := r.delimited(start, ']', true)
	return arg, err == nil, err
}

// Required reads a braced group, or else a single character or control
// sequence, as in \frac12 and \newcommand\foo.
func (r *ArgReader) Required() (Argument, error) {
	start := r.skipSpace()
	if start == len(r.src) {
		return Argument{}, r.errorAt(start, "missing argument at end of input")
	}
	kind, n := scan(r.src[start:])
	switch kind {
	case OpenBrace:
		return r.delimited(start, '}', false)
	case CloseBrace:
		return Argument{}, r.errorAt(start, "missing argument before }")
	case Newline:
		return Argument{}, r.errorAt(start, "missing argument before blank line")
	case IncompleteControl:
		return Argument{}, r.errorAt(start, "incomplete control sequence")
	case Text:
		_, n = utf8.DecodeRuneInString(r.src[start:])
	}
	r.pos = start + n
	raw := r.src[start:r.pos]
	return Argument{Raw: raw, Body: raw, Offset: start, BodyOffset: start}, nil
}

// delimited reads from the one-byte opening delimiter at start to the first
// closing delimiter outside nested braces and, if nest is set, brackets.
func (r *ArgReader) delimited(start int, closing byte, nest bool) (Argument, error) {
	depth, brackets := 0, 0
	for i := start + 1; i < len(r.src); {
		kind, n := scan(r.src[i:])
		end := -1
		switch kind {
		case OpenBrace:
			depth++
		case CloseBrace:
			if depth > 0 {
				depth--
			} else if closing == '}' {
				end = i
			} else {
				return Argument{}, r.errorAt(i, "unexpected } in optional argument")
			}
		case Text:
			if depth == 0 && closing == ']' {
				for j := i; j < i+n && end < 0; j++ {
					switch {
					case r.src[j] == '[' && nest:
						brackets++
					case r.src[j] == ']' && brackets > 0:
						brackets--
					case r.src[j] == ']':
						end = j
					}
				}
			}
		}
		if end >= 0 {
			r.pos = end + 1
			return Argument{
				Raw:        r.src[start:r.pos],
				Body:       r.src[start+1 : end],
				Offset:     start,
				BodyOffset: start + 1,
			}, nil
		}
		i += n
	}
	return Argument{}, r.errorAt(start, fmt.Sprintf("unterminated %c", r.src[start]))
}

// next returns the first byte of what follows, or 0 at the end.
func (r *ArgReader) next() byte {
	if i := r.skipSpace(); i < len(r.src) {
		return r.src[i]
	}
	return 0
}

// skip moves past a character if it comes next.
func (r *ArgReader) skip(c byte) bool {
	if r.next() != c {
		return false
	}
	r.pos = r.skipSpace() + 1
	return true
}

// skipSpace returns the offset of the next significant byte without moving the
// reader. At a blank line it returns the offset of the line break ending it.
func (r *ArgReader) skipSpace() int {
	i, lineStart := r.pos, false
	for i < len(r.src) {
		switch r.src[i] {
		case ' ', '\t':
			i++
		case '\r', '\n':
			if lineStart {
				return i
			}
			_, n := scan(r.src[i:])
			i += n
			lineStart = true
		case '%':
			// A comment also consumes its line break, so a line holding only
			// a comment is not blank.
			_, n := scan(r.src[i:])
			i += n
			if i < len(r.src) {
				_, n = scan(r.src[i:])
				i += n
			}
			lineStart = true
		default:
			return i
		}
	}
	return i
}

// errorAt computes the line and column only on failure.
func (r *ArgReader) errorAt(offset int, msg string) *SyntaxError {
	line, column := lineColumn(r.src, offset)
	return &SyntaxError{Offset: offset, Line: line, Column: column, Msg: msg}
}
