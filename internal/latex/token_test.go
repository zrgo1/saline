package latex

import (
	"slices"
	"testing"
)

func TestTokenizeByteOffsets(t *testing.T) {
	src := "α \\Foo{a\\%}% ok\r\n\\\\%x\r\\λ\n\\"
	want := []Token{
		{Text, "α ", 0},
		{ControlWord, `\Foo`, 3},
		{OpenBrace, "{", 7},
		{Text, "a", 8},
		{ControlSymbol, `\%`, 9},
		{CloseBrace, "}", 11},
		{Comment, "% ok", 12},
		{Newline, "\r\n", 16},
		{ControlSymbol, `\\`, 18},
		{Comment, "%x", 20},
		{Newline, "\r", 22},
		{ControlSymbol, `\λ`, 23},
		{Newline, "\n", 26},
		{IncompleteControl, `\`, 27},
	}
	if got := slices.Collect(Tokenize(src)); !slices.Equal(got, want) {
		t.Fatalf("got %#v; want %#v", got, want)
	}
}

func TestTokenizeBoundaries(t *testing.T) {
	src := "\\section*{\\{\\}}\\\r\n% {\\ignored}"
	want := []Token{
		{ControlWord, `\section`, 0},
		{Text, "*", 8},
		{OpenBrace, "{", 9},
		{ControlSymbol, `\{`, 10},
		{ControlSymbol, `\}`, 12},
		{CloseBrace, "}", 14},
		{ControlSymbol, "\\\r\n", 15},
		{Comment, `% {\ignored}`, 18},
	}
	if got := slices.Collect(Tokenize(src)); !slices.Equal(got, want) {
		t.Fatalf("got %#v; want %#v", got, want)
	}
}

func TestTokenizeEarlyStop(t *testing.T) {
	tokens := Tokenize(`\begin{document}`)
	for tok := range tokens {
		if tok.Raw != `\begin` {
			t.Fatalf("first token = %#v", tok)
		}
		break
	}
	if got := slices.Collect(tokens); len(got) != 4 {
		t.Fatalf("second iteration = %#v", got)
	}
}

func TestLineColumnLineEndings(t *testing.T) {
	for _, tc := range []struct {
		src  string
		want [][2]int
	}{
		{"α\nx", [][2]int{{1, 1}, {1, 2}, {1, 3}, {2, 1}, {2, 2}}},
		{"a\r\nb\rc", [][2]int{{1, 1}, {1, 2}, {1, 3}, {2, 1}, {2, 2}, {3, 1}, {3, 2}}},
	} {
		for offset, want := range tc.want {
			line, column := lineColumn(tc.src, offset)
			if got := [2]int{line, column}; got != want {
				t.Errorf("lineColumn(%q, %d) = %v; want %v", tc.src, offset, got, want)
			}
		}
	}
}

func FuzzTokenizeLossless(f *testing.F) {
	for _, src := range []string{"", "plain text", `\begin{algorithm}`, "%\r\n\\%\n", "\\\xff\x00α\\"} {
		f.Add(src)
	}
	f.Fuzz(func(t *testing.T, src string) {
		offset := 0
		for tok := range Tokenize(src) {
			end := offset + len(tok.Raw)
			if tok.Offset != offset || end <= offset || end > len(src) || tok.Raw != src[offset:end] {
				t.Fatalf("unexpected token at byte %d: %#v", offset, tok)
			}
			offset = end
		}
		if offset != len(src) {
			t.Fatalf("consumed %d of %d bytes", offset, len(src))
		}
	})
}
