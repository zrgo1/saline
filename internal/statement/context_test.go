package statement

import (
	"strings"
	"testing"
)

func TestSurroundingText(t *testing.T) {
	long := strings.Repeat("word ", 500) // 2,500 characters.
	for _, tc := range []struct{ name, source, before, after string }{
		{"expands macros and drops comments",
			"\\newcommand{\\R}{\\mathbb{R}}\\begin{document}Let $x \\in \\R$. % note\n\n% \\R\n\nS\nThen $\\R$.",
			`Let $x \in \mathbb{R}$.`, `Then $\mathbb{R}$.`},
		{"stops at headings",
			"\\section{A}\nold\n\n\\subsection{B}\nnear\n\nS\n\nnext\n\n\\section{C}\nfar",
			"\\subsection{B}\nnear", "next"},
		{"leaves out the preamble",
			"\\usepackage{x}\\begin{document}near\n\nS\\end{document}", "near", ""},
		{"drops proofs and figures",
			"one\n\\begin{proof}a\n\nb\\end{proof}\ntwo\n\nS\n\\begin{figure*}c\\end{figure*}three", "one\n\ntwo", "three"},
		{"drops other algorithms",
			"near\n\n\\begin{algorithm}a\\end{algorithm}\n\nS", "near", ""},
		{"stops at a heading that the paper redefines",
			"\\renewcommand{\\section}{x}far\n\n\\section{A}\n\nS", "x{A}", ""},
		{"keeps other statements whole",
			"\\begin{lemma}a\n\nb\\end{lemma}\n\nS", "\\begin{lemma}a\n\nb\\end{lemma}", ""},
		{"skips a statement that does not fit, and all before it",
			"far\n\n\\begin{lemma}" + long + "\\end{lemma}\n\nnear\n\nS", "near", ""},
		{"reads a figure that contains the statement",
			"far\n\n\\begin{figure}near\n\nS\n\nafter\\end{figure}", "far\n\n\\begin{figure}near", "after\\end{figure}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := strings.Replace(tc.source, "S", `\begin{theorem}T\end{theorem}`, 1)
			all, _ := extract(t, map[string]string{"main.tex": source})
			for _, s := range all {
				if s.Text != "T" {
					continue
				}
				if s.Before != tc.before || s.After != tc.after {
					t.Fatalf("got\n%q\n%q\nwant\n%q\n%q", s.Before, s.After, tc.before, tc.after)
				}
				return
			}
			t.Fatal("statement not found")
		})
	}
}

func TestSurroundingTextIsCut(t *testing.T) {
	long := strings.Repeat("é ", 3000)
	all, _ := extract(t, map[string]string{"main.tex": "first " + long + "last\n\n\\begin{theorem}T\\end{theorem}\nfirst " + long + "last"})
	before, after := all[0].Before, all[0].After
	if n := len([]rune(before)); !strings.HasPrefix(before, "[...] é") || !strings.HasSuffix(before, " last") || n < maxBefore-5 || n > maxBefore+6 {
		t.Errorf("before has %d characters: %.20q ... %q", n, before, before[len(before)-20:])
	}
	if n := len([]rune(after)); !strings.HasPrefix(after, "first é") || !strings.HasSuffix(after, "é [...]") || n < maxAfter-5 || n > maxAfter+6 {
		t.Errorf("after has %d characters: %.20q ... %q", n, after, after[len(after)-20:])
	}
}
