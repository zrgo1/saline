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

// Token points into the original source. Offset is zero-based; line and byte
// column are one-based. The exclusive end offset is Offset + len(Raw).
type Token struct {
	Kind   Kind
	Raw    string
	Offset int
	Line   int
	Column int
}

// Tokenize yields a lossless stream, including comments and whitespace.
// Control words use ASCII letters. Category code changes and verbatim
// environments are not interpreted at this layer.
func Tokenize(src string) iter.Seq[Token] {
	return func(yield func(Token) bool) {
		line, lineStart := 1, 0
		for offset := 0; offset < len(src); {
			kind, n := scan(src[offset:])
			raw := src[offset : offset+n]
			if !yield(Token{Kind: kind, Raw: raw, Offset: offset, Line: line, Column: offset - lineStart + 1}) {
				return
			}
			offset += n
			// A newline can also be the symbol after a backslash.
			if raw[n-1] == '\r' || raw[n-1] == '\n' {
				line++
				lineStart = offset
			}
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
	line, lineStart := 1, 0
	for i := 0; i < offset; i++ {
		if c := src[i]; c == '\n' || c == '\r' && !strings.HasPrefix(src[i:], "\r\n") {
			line++
			lineStart = i + 1
		}
	}
	return line, offset - lineStart + 1
}
