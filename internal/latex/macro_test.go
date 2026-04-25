package latex

import (
	"regexp"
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
		{"command that uses itself", `\renewcommand\small{\@setfontsize\small{9}}\newcommand\R{r}`, `\small \R`, `\small r`},
		{"let builtin does not loop", `\let\old\vec\renewcommand{\vec}[1]{\old{\mathbf{#1}}}`, `\vec{x}`, `\vec{\mathbf{x}}`},
		{"let character", `\let\a=|`, `\a`, `\a`},
		{"document command", `\newcommand\a{no}\RenewDocumentCommand{\a}{+m >{\TrimSpaces} m}{#2#1}`, `\a{x}y`, `yx`},
		{"document command star", `\NewDocumentCommand\a{s m}{\IfBooleanTF#1{S}{N}#2}`, `\a*{x}\a{y}`, `SxNy`},
		{"document command options", `\NewDocumentCommand\E{o m}{E\IfValueT{#1}{_{#1}}[#2]}`, `\E{x}\E[p]{y}\E[]{z}`, `E[x]E_{p}[y]E_{}[z]`},
		{"document command defaults", `\DeclareDocumentCommand\a{O{k} g G{z}}{#1\IfNoValueTF{#2}{-}{#2}#3}`, `\a\a[x]{y}\a{b}{c}`, `k-zxyzkbc`},
		{"document command with nested brackets", `\NewDocumentCommand\F{O{k}}{F_{#1}}\NewDocumentCommand\p{o}{p(#1)}`, `\F[\p[1]]\F[[a]+[b]]\F[{]}]`, `F_{p(1)}F_{[a]+[b]}F_{{]}}`},
		{"brackets do not nest in a plain command", `\newcommand\F[1][k]{F_{#1}}`, `\F[a[1]]`, `F_{a[1}]`},
		{"document command with unsupported arguments", `\newcommand\a{no}\NewDocumentCommand\a{d() m}{#2}\NewDocumentCommand\b{>{\Split} m}{#1}\NewDocumentCommand\c{O{#2} m}{#1}`,
			`\a{x}\b{x}\c{x}`, `\a{x}\b{x}\c{x}`},
		{"provided document command", `\ProvideDocumentCommand{\a}{m}{#1}\providecommand{\a}{no}`, `\a{x}`, `x`},
		{"paired delimiter", `\DeclarePairedDelimiter\abs\lvert\rvert`, `\abs{x}\abs*{y}\abs[\big]{z}`,
			`\lvert x\rvert\left\lvert y\right\rvert\big\lvert z\big\rvert`},
		{"paired delimiter with body", `\DeclarePairedDelimiterX{\set}[2]{\{}{\}}{#1\,\delimsize\vert\,#2}`, `\set{x}{y}\set*{x}{y}`,
			`\{ x\,\vert\,y\}\left\{ x\,\middle\vert\,y\right\}`},
		{"paired delimiter with more", `\DeclarePairedDelimiterXPP\Ex[2]{E_{#1}}{[}{]}{^c}{#2}`, `\Ex{p}{x}`, `E_{p}[ x]^c`},
		{"paired delimiter that defines", `\DeclarePairedDelimiterX\Set[1]\{\}{\renewcommand\given{|}#1}`, `\Set{x}`, `\Set{x}`},
		{"document command fallback keeps existing definition", `\newcommand\a{yes}\ProvideDocumentCommand{\a}{m}{#1}`, `\a`, `yes`},

		{"space between word and argument", `\newcommand{\bb}[1]{\mathbb#1}`, `\bb R`, `\mathbb R`},
		{"space between word and text", `\newcommand{\s}[1]{#1\cdot}`, `\s{a}b`, `a\cdot b`},
		{"letters after a control symbol", `\newcommand\s[1]{\\foo}`, `\s{}bar`, `\\foobar`},
		{"empty replacement before text", `\newcommand\s[1]{}`, `\s{}bar`, `bar`},
		{"no space after line break", `\newcommand{\s}[1]{#1\\}`, `\s{a}b`, `a\\b`},
		{"space after macro is kept", `\newcommand{\MPC}{\textsf{MPC}\xspace}`, `\MPC model`, `\textsf{MPC} model`},
		{"hash", `\newcommand{\a}[1]{\##1 ##2 #9}`, `\a x`, `\#x #2 #9`},

		{"hash after line break", `\newcommand{\a}[1]{x\\#1#}`, `\a y`, `x\\y#`},

		{"star with internals", `\DeclarePairedDelimiter\abs||\let\old\abs\def\abs{\@ifstar{\old}{\old*}}`, `\abs{x}\abs*{y}\@if`,
			`\left| x\right|| y|\@if`},
		{"latex3", `\NewDocumentCommand\a{m}{\str_case:nn {#1}{x}}`, `\a{x}`, `\a{x}`},
		{"comments in body", "\\newcommand\\a[1]{% first\n  #1%\n  %\n\n b%\n  }", `\a{x} y`, "x\n\n b y"},

		{"comment after a word in body", "\\newcommand\\a{x\\cdot%\n y}", `\a`, `x\cdot y`},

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

func TestEnvironment(t *testing.T) {
	const defs = `\newenvironment{a}[2][d]{<\x{#1}|#2>}{end}{\renewenvironment{a}{inner}{}}` +
		`\newenvironment{loop}{\l}{}\newcommand\l{\m}\newcommand\m{\l}\newenvironment{bad}[x]{}{}\newcommand\x[1]{(#1)}`
	for _, tc := range []struct{ env, args, want, rest string }{
		{"a", `{y} z`, `<(d)|y>`, ` z`},
		{"a", `[x]{y}z`, `<(x)|y>`, `z`},
		{"a", ``, ``, ``}, // The argument is missing.
		{"loop", `z`, ``, `z`},
		{"bad", `z`, ``, `z`},
		{"unknown", `z`, ``, `z`},
	} {
		src := defs + tc.args
		r := NewArgReader(src, len(defs))
		got, ok := CollectMacros(src).Environment(r, tc.env, len(defs))
		if got != tc.want || ok != (tc.want != "") || src[r.Offset():] != tc.rest {
			t.Errorf("%s%s: got %q, %v, left %q", tc.env, tc.args, got, ok, src[r.Offset():])
		}
	}
}

func TestConditionals(t *testing.T) {
	const defs = `\newcommand\e{}\newcommand\x{X}\let\y\x\def\d#1.{}`
	for _, tc := range []struct{ body, empty, full string }{
		// The usual ways to test whether an optional argument was given.
		{`\ifthenelse{\isempty{#1}}{no}{_{#1}}`, `no`, `_{ab}`},
		{`\ifthenelse{\equal{#1}{}}{no}{_{#1}}`, `no`, `_{ab}`},
		{`\if\relax\detokenize{#1}\relax\else_{#1}\fi.`, `.`, `_{ab}.`},
		{`\ifx\relax#1\relax no\else yes\fi`, `no`, `yes`},
		{`\ifx&#1&no\else yes\fi`, `no`, `yes`},
		{`\ifx\empty#1\empty no\fi`, `no`, ``},
		{`\ifblank{#1}{no}{yes}\notblank{#1}{yes}{no}`, `nono`, `yesyes`},
		{`\IfBlankTF{#1}{no}{yes}\IfBlankF{#1}{yes}`, `no`, `yesyes`},
		// Nested.
		{`\ifx\relax#1\relax\iffalse a\else b\fi\else\iftrue c\else d\fi\fi`, `b`, `c`},
		{`\mathchoice{D#1}{T}{S}{s}`, `D`, `Dab`},
	} {
		m := CollectMacros(defs + `\newcommand\t[1][]{` + tc.body + `}`)
		for in, want := range map[string]string{`\t`: tc.empty, `\t[ab]`: tc.full} {
			if got, err := m.Expand(in, 1<<30); err != nil || got != want {
				t.Errorf("%s with %s: got %q, %v; want %q", tc.body, in, got, err, want)
			}
		}
	}

	m := CollectMacros(defs)
	for in, want := range map[string]string{
		`\ifx\x\y same\fi`:         `same`,
		`\ifx\e\empty same\fi`:     `same`,
		`\ifx\x\empty\else not\fi`: `not`,
	} {
		if got, err := m.Expand(in, 1<<30); err != nil || got != want {
			t.Errorf("%s: got %q, %v; want %q", in, got, err, want)
		}
	}
	// What is not known stays as written.
	for _, in := range []string{
		`\ifmmode a\else b\fi`, `\ifx\d a b\fi`, `\ifx\undefined a\fi`, `\ifx a`, `\iftrue a`,
		`\if ab c\fi`, `\if\relax\detokenize{}a\fi`, `\if a`,
		`\ifthenelse{\equal{\z}{a}}{b}{c}`, `\ifthenelse{\isodd{1}}{b}{c}`, `\ifthenelse{\isempty{} \and x}{b}{c}`,
		`\ifthenelse{\equal{a}}{b}{c}`, `\ifthenelse{}{b}{c}`, `\ifthenelse{\isempty{}}{b}`,
		`\IfBooleanTF{x}{a}{b}`, `\IfPackageLoadedTF{x}{a}{b}`, `\iff a`,
	} {
		if got, err := m.Expand(in, 1<<30); err != nil || got != in {
			t.Errorf("%s: got %q, %v", in, got, err)
		}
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
	m := CollectMacros(`\newcommand\a{\d}\newcommand\d{\a}\newcommand\b{\e\e}\newcommand\e{\b}\newcommand\c{` + strings.Repeat("x", 1<<19) + `}`)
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
	f.Add(`\NewDocumentCommand\a{s o G{x}}{\IfValueT{#2}{\ifx#1#3\fi}}\DeclarePairedDelimiterX\b[2]{(}{)}{#1#2}`, `\a*[\b{x}{y}]`)
	f.Fuzz(func(t *testing.T, defs, text string) {
		m := CollectMacros(defs)
		if _, err := m.Expand(text, len(defs)); err != nil {
			return
		}
		// Without definitions, comments or conditionals, nothing should change.
		if !regexp.MustCompile(`%|\\(xspace|if|If|notblank|mathchoice)`).MatchString(text) {
			if got, _ := CollectMacros("").Expand(text, 0); got != text {
				t.Fatalf("changed %q to %q", text, got)
			}
		}
	})
}
