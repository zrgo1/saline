// Package latex reads LaTeX source without expanding or executing it.
package latex

import (
	"iter"
	"strings"
	"unicode/utf8"
)

type Kind string

const (
	Text              Kind = "text"
	ControlWord       Kind = "control_word"
	ControlSymbol     Kind = "control_symbol"
	OpenBrace         Kind = "open_brace"
	CloseBrace        Kind = "close_brace"
	Comment           Kind = "comment"
	Newline           Kind = "newline"
	IncompleteControl Kind = "incomplete_control" // A trailing backslash at EOF.
)

// Token points into the original source. Offset is zero-based.
// The exclusive end offset is Offset + len(Raw).
type Token struct {
	Kind   Kind
	Raw    string
	Offset int
}

// Tokenize yields a lossless stream, including comments and whitespace.
// Control words use ASCII letters. Category code changes and verbatim
// environments are not interpreted at this layer.
func Tokenize(src string) iter.Seq[Token] {
	return func(yield func(Token) bool) {
		for offset := 0; offset < len(src); {
			kind, n := scan(src[offset:])
			if !yield(Token{Kind: kind, Raw: src[offset : offset+n], Offset: offset}) {
				return
			}
			offset += n
		}
	}
}

// scan consumes one token from a nonempty suffix of the source.
func scan(s string) (Kind, int) {
	switch s[0] {
	case '{':
		return OpenBrace, 1
	case '}':
		return CloseBrace, 1
	case '\r', '\n':
		if strings.HasPrefix(s, "\r\n") {
			return Newline, 2
		}
		return Newline, 1
	case '%':
		if end := strings.IndexAny(s, "\r\n"); end >= 0 {
			return Comment, end
		}
		return Comment, len(s)
	case '\\':
		if len(s) == 1 {
			return IncompleteControl, 1
		}
		if letter(s[1]) {
			end := 2
			for end < len(s) && letter(s[end]) {
				end++
			}
			return ControlWord, end
		}
		if strings.HasPrefix(s[1:], "\r\n") {
			return ControlSymbol, 3
		}
		_, size := utf8.DecodeRuneInString(s[1:])
		return ControlSymbol, 1 + size
	default:
		if end := strings.IndexAny(s, "\\{}%\r\n"); end >= 0 {
			return Text, end
		}
		return Text, len(s)
	}
}

func letter(b byte) bool {
	return 'a' <= b && b <= 'z' || 'A' <= b && b <= 'Z'
}

// lineColumn returns the one-based line and byte column of offset, using the
// same line breaks as Tokenize.
func lineColumn(src string, offset int) (line, column int) {
	prefix := src[:offset]
	if strings.IndexByte(prefix, '\r') < 0 {
		return 1 + strings.Count(prefix, "\n"), offset - strings.LastIndexByte(prefix, '\n')
	}
	line, lineStart := 1, 0
	for i := 0; i < offset; i++ {
		if c := src[i]; c == '\n' || c == '\r' && !strings.HasPrefix(src[i:], "\r\n") {
			line++
			lineStart = i + 1
		}
	}
	return line, offset - lineStart + 1
}
