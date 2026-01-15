package statement

import (
	"strconv"
	"strings"
	"testing"

	"saline/internal/latex"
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
		{"drops comment environments",
			"before\n\\begin{comment}\nignored\\section{Hidden}\n\\end{comment}\nafter\n\nS", "before\n\nafter", ""},
		{"drops other algorithms",
			"near\n\n\\begin{algorithm}a\\end{algorithm}\n\nS", "near", ""},
		{"stops at a heading that the paper redefines",
			"\\renewcommand{\\section}{x}far\n\n\\section{A}\n\nS", "x{A}", ""},
		{"keeps other statements whole",
			"\\begin{lemma}a\n\nb\\end{lemma}\n\nS", "\\begin{lemma}a\n\nb\\end{lemma}", ""},
		{"keeps nested statements whole",
			"S\n\n\\begin{lemma}outer\n\n\\begin{fact}inner\n\nmore\\end{fact}\n\ntail\\end{lemma}",
			"", "\\begin{lemma}outer\n\n\\begin{fact}inner\n\nmore\\end{fact}\n\ntail\\end{lemma}"},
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

func BenchmarkExtractSurroundingText(b *testing.B) {
	for _, n := range []int{50, 200, 800} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			files := map[string]string{"main.tex": strings.Repeat("Some introductory text.\n\n\\begin{lemma}One paragraph.\n\nAnother paragraph.\\end{lemma}\n\n", n)}
			doc, err := latex.Flatten(files, "main.tex")
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				if got := len(Extract(doc, files).Statements); got != n {
					b.Fatalf("got %d statements, want %d", got, n)
				}
			}
		})
	}
}

func TestSurroundingTextKeepsUnbrokenSuffix(t *testing.T) {
	long := strings.Repeat("é", maxBefore+100)
	all, _ := extract(t, map[string]string{"main.tex": long + "\n\n\\begin{theorem}T\\end{theorem}"})
	want := "[...] " + strings.Repeat("é", maxBefore)
	if got := all[0].Before; got != want {
		t.Errorf("before has %d characters, want %d", len([]rune(got)), len([]rune(want)))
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
