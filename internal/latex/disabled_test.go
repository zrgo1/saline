package latex

import "testing"

func TestFlattenLeavesOutDisabledText(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"iffalse", "a \\iffalse b \\iffalse c \\fi d \\else e \\fi f", "a e f"},
		{"own lines", "a\n\\iffalse\nb\n\nc\n\\fi\nd", "a\nd"},
		{"blank line after", "a\n\\iffalse\nb\n\\fi\n\nd", "a\n\nd"},
		{"iftrue", "a\n\\iftrue\nb\n\\else\nc\n\\fi\nd", "a\nb\nd"},
		{"switch", "\\newif\\ifdraft\\ifdraft a\\else b\\fi\n\\drafttrue\\ifdraft c\\else d\\fi", "\\newif\\ifdraft b\n\\drafttrue c"},
		{"let", `\let\ifdraft\iftrue\ifdraft a\else b\fi`, `\let\ifdraft\iftrue a`},
		{"if0", "\\if0\na\n\\fi b \\if 1 1c\\fi \\if0\\x d\\fi", "b \\if0\\x d\\fi"},
		{"if1", `a \if11b\else c\fi`, "a b"},
		{"other conditionals", `\iffalse \ifx\a\b c\else d\fi e\fi\ifx\a\b f\else g\fi`, `\ifx\a\b f\else g\fi`},
		{"not conditionals", `\iffalse $a \iff b$ \ifbool{x}{y}{z}\ifthenelse{x}{y}{z}\fi e`, "e"},
		{"in a comment", "\\iffalse a % \\fi\nb\\fi c", "c"},
		{"unclear setting", `\newif\ifx{\newif\ifa\atrue}\ifa b\else c\fi`, `\newif\ifx{\newif\ifa\atrue}\ifa b\else c\fi`},
		{"no end", `a \iffalse b \input{x} c`, "a \\iffalse b X\n c"},
		{"end of the document", `a \iffalse \end{document} \fi b\end{document} c`, `a b\end{document}`},
		{"across files", `a \input{y} \input{x} c\fi d`, "a b \nd"},
		{"joined words", `\alpha\iffalse x\fi b`, `\alpha b`},
	} {
		files := map[string]string{"m.tex": tc.in, "x.tex": "X", "y.tex": `b \iffalse c`}
		doc, err := Flatten(files, "m.tex")
		if err != nil || doc.Text != tc.want {
			t.Errorf("%s: got %q, %v, want %q", tc.name, doc.Text, err, tc.want)
			continue
		}
		for _, seg := range doc.Segments {
			if got := files[seg.Path][seg.Offset : seg.Offset+seg.Size]; got != doc.Text[seg.Start:seg.Start+seg.Size] {
				t.Errorf("%s: a segment maps to %q", tc.name, got)
			}
		}
	}
}

func TestExpandSwitches(t *testing.T) {
	const src = "\\newif\\ifcolored\n\\newif\\ifunset\n\\ifmmode\\unsettrue\\fi\n\\newcommand{\\new}[1]{\\ifcolored{\\color{red}#1}\\else#1\\fi}\n\\newcommand{\\odd}{\\ifunset a\\fi}"
	got, err := CollectMacros(src).Expand(`\new{x} \odd`, len(src))
	if want := `x \ifunset a\fi`; err != nil || got != want {
		t.Errorf("got %q, %v, want %q", got, err, want)
	}
}
