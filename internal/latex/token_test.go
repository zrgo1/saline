package latex

import (
	"slices"
	"testing"
)

func TestTokenizePositions(t *testing.T) {
	src := "α \\Foo{a\\%}% ok\r\n\\\\%x\r\\λ\n\\"
	want := []Token{
		{Text, "α ", 0, 1, 1},
		{ControlWord, `\Foo`, 3, 1, 4},
		{OpenBrace, "{", 7, 1, 8},
		{Text, "a", 8, 1, 9},
		{ControlSymbol, `\%`, 9, 1, 10},
		{CloseBrace, "}", 11, 1, 12},
		{Comment, "% ok", 12, 1, 13},
		{Newline, "\r\n", 16, 1, 17},
		{ControlSymbol, `\\`, 18, 2, 1},
		{Comment, "%x", 20, 2, 3},
		{Newline, "\r", 22, 2, 5},
		{ControlSymbol, `\λ`, 23, 3, 1},
		{Newline, "\n", 26, 3, 4},
		{IncompleteControl, `\`, 27, 4, 1},
	}
	if got := slices.Collect(Tokenize(src)); !slices.Equal(got, want) {
		t.Fatalf("got %#v; want %#v", got, want)
	}
}

func TestTokenizeBoundaries(t *testing.T) {
	src := "\\section*{\\{\\}}\\\r\n% {\\ignored}"
	want := []Token{
		{ControlWord, `\section`, 0, 1, 1},
		{Text, "*", 8, 1, 9},
		{OpenBrace, "{", 9, 1, 10},
		{ControlSymbol, `\{`, 10, 1, 11},
		{ControlSymbol, `\}`, 12, 1, 13},
		{CloseBrace, "}", 14, 1, 15},
		{ControlSymbol, "\\\r\n", 15, 1, 16},
		{Comment, `% {\ignored}`, 18, 2, 1},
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
