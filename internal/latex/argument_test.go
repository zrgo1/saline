package latex

import (
	"errors"
	"testing"
)

func TestArgReaderNewcommand(t *testing.T) {
	src := `\newcommand{\norm}[2][p]{\left\lVert #2 \right\rVert_{#1}} rest`
	r := NewArgReader(src, len(`\newcommand`))

	name, err := r.Required()
	if err != nil || name != (Argument{`{\norm}`, `\norm`, 11, 12}) {
		t.Fatalf("name = %#v, %v", name, err)
	}
	for _, want := range []string{"2", "p"} {
		if arg, ok, err := r.Optional(); err != nil || !ok || arg.Body != want {
			t.Fatalf("optional = %#v, %v, %v; want %q", arg, ok, err, want)
		}
	}
	if arg, ok, err := r.Optional(); ok || err != nil {
		t.Fatalf("absent optional = %#v, %v, %v", arg, ok, err)
	}
	body, err := r.Required()
	if err != nil || body.Body != `\left\lVert #2 \right\rVert_{#1}` {
		t.Fatalf("body = %#v, %v", body, err)
	}
	if got := src[r.Offset():]; got != " rest" {
		t.Fatalf("remaining = %q", got)
	}
}

func TestArgReaderRequired(t *testing.T) {
	for _, tc := range []struct{ name, src, body, rest string }{
		{"empty", `{}x`, "", "x"},
		{"nested", `{a{b{}}c}x`, "a{b{}}c", "x"},
		{"escaped braces", `{\{a\}\\}x`, `\{a\}\\`, "x"},
		{"commented brace", "{a% }\nb}x", "a% }\nb", "x"},
		{"paragraph inside", "{a\n\nb}x", "a\n\nb", "x"},
		{"brackets inside", `{[a}x`, "[a", "x"},
		{"single character", `12`, "1", "2"},
		{"single rune", `αβ`, "α", "β"},
		{"control word", `\foo[1]`, `\foo`, "[1]"},
		{"control symbol", `\,x`, `\,`, "x"},
		{"space and line break", " \t\r\n {a}", "a", ""},
		{"comment lines", "% one\n  % two\n{a}", "a", ""},
		{"line break then comment", "\n% one\n{a}", "a", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := NewArgReader(tc.src, 0)
			arg, err := r.Required()
			if err != nil || arg.Body != tc.body || tc.src[r.Offset():] != tc.rest {
				t.Fatalf("got %#v, %v, rest %q", arg, err, tc.src[r.Offset():])
			}
		})
	}
}

func TestArgReaderOptional(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		ok        bool
		body      string
		rest      string
	}{
		{"braces protect bracket", `[a{]}b]x`, true, "a{]}b", "x"},
		{"brackets do not nest", `[a[b]c]`, true, "a[b", "c]"},
		{"commented bracket", "[a% ]\n]x", true, "a% ]\n", "x"},
		{"control symbol bracket", `[\]]x`, true, `\]`, "x"},
		{"after line break", "\n [a]", true, "a", ""},
		{"absent keeps space", ` {a}`, false, "", ` {a}`},
		{"blank line", "\n\n[a]", false, "", "\n\n[a]"},
		{"blank line after comment", "% c\n\n[a]", false, "", "% c\n\n[a]"},
		{"end of input", "% c", false, "", "% c"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := NewArgReader(tc.src, 0)
			arg, ok, err := r.Optional()
			if err != nil || ok != tc.ok || arg.Body != tc.body || tc.src[r.Offset():] != tc.rest {
				t.Fatalf("got %#v, %v, %v, rest %q", arg, ok, err, tc.src[r.Offset():])
			}
		})
	}
}

func TestArgReaderErrors(t *testing.T) {
	required := func(r *ArgReader) error { _, err := r.Required(); return err }
	optional := func(r *ArgReader) error { _, _, err := r.Optional(); return err }
	for _, tc := range []struct {
		name, src string
		read      func(*ArgReader) error
		want      SyntaxError
	}{
		{"unterminated group", "\r\n {a{b}", required, SyntaxError{3, 2, 2, "unterminated {"}},
		{"unterminated optional", "\r[a{]}", optional, SyntaxError{1, 2, 1, "unterminated ["}},
		{"stray brace in optional", "[a\n}]", optional, SyntaxError{3, 2, 1, "unexpected } in optional argument"}},
		{"missing before brace", " }", required, SyntaxError{1, 1, 2, "missing argument before }"}},
		{"missing before blank line", "\n\n{a}", required, SyntaxError{1, 2, 1, "missing argument before blank line"}},
		{"missing at end", " ", required, SyntaxError{1, 1, 2, "missing argument at end of input"}},
		{"trailing backslash", `\`, required, SyntaxError{0, 1, 1, "incomplete control sequence"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := NewArgReader(tc.src, 0)
			var got *SyntaxError
			if err := tc.read(r); !errors.As(err, &got) || *got != tc.want {
				t.Fatalf("error = %#v; want %#v", err, tc.want)
			}
			if r.Offset() != 0 {
				t.Fatalf("reader moved to %d after an error", r.Offset())
			}
		})
	}
	if got := (&SyntaxError{Line: 3, Column: 7, Msg: "unterminated {"}).Error(); got != "3:7: unterminated {" {
		t.Fatalf("Error() = %q", got)
	}
}

func FuzzArgReader(f *testing.F) {
	for _, src := range []string{"", `[a{]}]{b}\c`, "%\r\n{\\}}", "\n\n{", "[}", "\xff\\"} {
		f.Add(src)
	}
	f.Fuzz(func(t *testing.T, src string) {
		r := NewArgReader(src, 0)
		check := func(before int, arg Argument) {
			if arg.Offset < before || arg.Raw == "" || r.Offset() != arg.Offset+len(arg.Raw) ||
				src[arg.Offset:r.Offset()] != arg.Raw ||
				src[arg.BodyOffset:arg.BodyOffset+len(arg.Body)] != arg.Body {
				t.Fatalf("inconsistent argument %#v from %d to %d", arg, before, r.Offset())
			}
		}
		for {
			before := r.Offset()
			arg, ok, err := r.Optional()
			if ok {
				check(before, arg)
				continue
			}
			if r.Offset() != before {
				t.Fatal("reader moved without an argument")
			}
			if err != nil {
				return
			}
			if arg, err = r.Required(); err != nil {
				if r.Offset() != before {
					t.Fatal("reader moved after an error")
				}
				return
			}
			check(before, arg)
		}
	})
}
