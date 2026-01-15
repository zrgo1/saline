package latex

import (
	"strings"
	"testing"
)

func TestExpand(t *testing.T) {
	for _, tc := range []struct{ name, defs, in, want string }{
		{"no parameters", `\newcommand{\RR}{\mathbb{R}}`, `$x\in\RR^n$`, `$x\in\mathbb{R}^n$`},
		{"parameters", `\newcommand{\pair}[2]{(#1,#2)}`, `\pair{a}b`, `(a,b)`},
		{"nested use", `\newcommand\a[1]{<#1>}\newcommand\b{\a{x}}`, `\a{\b}`, `<<x>>`},
		{"arguments after expansion", `\newcommand\a[1]{<#1>}\newcommand\b{\a}`, `\b{x}`, `<x>`},
		{"default", `\newcommand{\n}[2][2]{|#2|_{#1}}`, `\n{x}\n[p]{y}`, `|x|_{2}|y|_{p}`},
		{"empty default", `\newcommand{\n}[1][]{f(#1)}`, `\n\n[a]`, `f()f(a)`},
		{"renew", `\newcommand\a{1}\renewcommand\a{2}`, `\a`, `2`},
		{"provide", `\newcommand\a{1}\providecommand\a{2}\providecommand\b{3}`, `\a\b`, `13`},
		{"starred", `\newcommand*{\a}{1}`, `\a`, `1`},
		{"redefined builtin", `\renewcommand{\hat}{\widehat}`, `\hat{x}`, `\widehat{x}`},
		{"control symbol", `\renewcommand{\,}{ }`, `a\,b`, `a b`},
		{"operator", `\DeclareMathOperator{\OPT}{OPT}\DeclareMathOperator*{\amin}{arg\,min}`,
			`\OPT(x)\amin_y`, `\operatorname{OPT}(x)\operatorname*{arg\,min}_y`},
		{"def", `\def\a{1}\def\b#1#2{#2#1}`, `\a\b xy`, `1yx`},
		{"delimited def", `\newcommand\a{no}\def\a#1.{#1}`, `\a x.`, `\a x.`},
		{"let macro", `\newcommand\a{1}\let\b=\a\renewcommand\a{2}`, `\b\a`, `12`},
		{"let builtin does not loop", `\let\old\vec\renewcommand{\vec}[1]{\old{\mathbf{#1}}}`, `\vec{x}`, `\vec{\mathbf{x}}`},
		{"let character", `\let\a=|`, `\a`, `\a`},
		{"document command", `\newcommand\a{no}\RenewDocumentCommand{\a}{s m}{#2}`, `\a{x}`, `\a{x}`},
		{"document command fallback stays opaque", `\ProvideDocumentCommand{\a}{m}{#1}\providecommand{\a}{no}`, `\a{x}`, `\a{x}`},
		{"document command fallback keeps existing definition", `\newcommand\a{yes}\ProvideDocumentCommand{\a}{m}{#1}`, `\a`, `yes`},

		{"space between word and argument", `\newcommand{\bb}[1]{\mathbb#1}`, `\bb R`, `\mathbb R`},
		{"space between word and text", `\newcommand{\s}[1]{#1\cdot}`, `\s{a}b`, `a\cdot b`},
		{"letters after a control symbol", `\newcommand\s[1]{\\foo}`, `\s{}bar`, `\\foobar`},
		{"empty replacement before text", `\newcommand\s[1]{}`, `\s{}bar`, `bar`},
		{"no space after line break", `\newcommand{\s}[1]{#1\\}`, `\s{a}b`, `a\\b`},
		{"space after macro is kept", `\newcommand{\MPC}{\textsf{MPC}\xspace}`, `\MPC model`, `\textsf{MPC} model`},
		{"hash", `\newcommand{\a}[1]{\##1 ##2 #9}`, `\a x`, `\#x #2 #9`},

		{"hash after line break", `\newcommand{\a}[1]{x\\#1#}`, `\a y`, `x\\y#`},

		{"comments", ``, "a % c\n  b%\n\n\\foo% c\nc", "a b\n\n\\foo c"},
		{"comment at end", ``, "a% c", "a"},
		{"commented macro", `\newcommand\a{1}`, "% \\a\n\\a", "1"},
		{"verbatim", `\newcommand\a{1}`, `\verb|\a %|\a`, `\verb|\a %|1`},
		{"local definition", `\newcommand\a{1}`, `\newcommand\a{2}`, `\newcommand\a{2}`},
		{"missing argument", `\newcommand\a[1]{<#1>}`, `{\a}`, `{\a}`},
		{"unterminated argument", `\newcommand\a[2][]{<#1>}`, `\a[x`, `\a[x`},
		{"unknown", ``, `\foo{x}`, `\foo{x}`},

		{"malformed definitions", `\newcommand{ab}{1}\newcommand{\a}[x]{1}\newcommand{\b}[10]{1}\let\c{\d}\def}`,
			`\a\b\c`, `\a\b\c`},
		{"unterminated count", `\newcommand\a[1`, `\a`, `\a`},
		{"unterminated default", `\newcommand\a[1][x`, `\a`, `\a`},
		{"unterminated def", `\def\a{`, `\a`, `\a`},
		{"nameless", `\newcommand{}{x}\def{}{x}\let{}{x}\DeclareMathOperator{}{x}`, `x`, `x`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := CollectMacros(tc.defs).Expand(tc.in, len(tc.defs))
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

func TestMacroScope(t *testing.T) {
	src := `0\newcommand\a{A}1{\renewcommand\a{B}2}3` +
		`\begin{x}\renewcommand\a{C}4\end{x}5` +
		`\begingroup\def\a{D}6\endgroup 7` +
		`{\gdef\a{E}}8` +
		`\begin{document}\def\a{F}\end{document}9`
	m := CollectMacros(src)
	for at, want := range map[string]string{
		"0": `\a`, "1": "A", "2": "B", "3": "A", "4": "C", "5": "A", "6": "D", "7": "A", "8": "E", "9": "F",
	} {
		if got, _ := m.Expand(`\a`, strings.Index(src, at)); got != want {
			t.Errorf("at %s got %q, want %q", at, got, want)
		}
	}
	// Mismatched ends are ignored.
	src = `}\end{x}\begin{x}{\end{x}\newcommand\a{A}\begin`
	if got, _ := CollectMacros(src).Expand(`\a`, len(src)); got != "A" {
		t.Errorf("unbalanced: got %q", got)
	}
}

func TestMacroStyles(t *testing.T) {
	m := CollectMacros(`\newcommand\b{paper}\def\c@x{no}`,
		`\newcommand\a{style}\newcommand\b{style}\newcommand\STATE{\ALC@it}{\newcommand\d{no}}\newcommand\c{ok}\providecommand\e{}\renewcommand\e{\x@y}`)
	got, err := m.Expand(`\a \b \STATE \d \c \e`, 40)
	if want := `style paper \STATE \d ok \e`; err != nil || got != want {
		t.Fatalf("got %q, %v; want %q", got, err, want)
	}
}

func TestExpandLimits(t *testing.T) {
	m := CollectMacros(`\newcommand\a{\a}\newcommand\b{\b\b}\newcommand\c{` + strings.Repeat("x", 1<<19) + `}`)
	if _, err := m.Expand(`\a`, 1<<30); err == nil || !strings.Contains(err.Error(), "does not end") {
		t.Errorf("loop: %v", err)
	}
	if _, err := m.Expand(`\b`, 1<<30); err == nil {
		t.Error("growing loop accepted")
	}
	if _, err := m.Expand(`\c\c\c`, 1<<30); err == nil || !strings.Contains(err.Error(), "too long") {
		t.Errorf("size: %v", err)
	}
}

func FuzzExpand(f *testing.F) {
	f.Add(`\newcommand\a[2][x]{#1\b#2}\let\b\a{\def\c#1{##}}`, `\a{\c}[y]% z`)
	f.Fuzz(func(t *testing.T, defs, text string) {
		m := CollectMacros(defs)
		if _, err := m.Expand(text, len(defs)); err != nil {
			return
		}
		// Without definitions or comments, nothing should change.
		if !strings.ContainsAny(text, "%") && !strings.Contains(text, `\xspace`) {
			if got, _ := CollectMacros("").Expand(text, 0); got != text {
				t.Fatalf("changed %q to %q", text, got)
			}
		}
	})
}
