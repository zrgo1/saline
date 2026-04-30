package statement

import (
	"strings"
	"testing"

	"saline/internal/latex"
)

func TestParagraphs(t *testing.T) {
	filler := "one two three four five six seven eight nine ten eleven twelve"
	long := strings.TrimSpace(strings.Repeat(filler+" ", 8)) // Not joined with others.
	for _, tc := range []struct {
		name, source string
		want         []string // Title, then text.
	}{
		{"starts at the first section and expands macros",
			"\\newcommand\\R{\\mathbb R}\\begin{document}\nAuthors " + filler + "\n\\begin{abstract}" + filler + "\\end{abstract}\n\\section*{About $\\R$\\label{a}}\n$\\R$ " + filler + " % note",
			[]string{"About $\\mathbb R$: $\\mathbb R$ " + filler}},
		{"leaves out an abstract with a heading",
			"\\section{Abstract}" + filler + "\\section{A}" + filler + " a", []string{"A: " + filler + " a"}},
		{"leaves out statements, proofs, figures and code",
			"\\section{A}" + long + "\n\\begin{lemma}" + filler + "\\end{lemma}\n" + filler + " b\n\\begin{proof}" + filler + "\\end{proof}\\begin{figure}" + filler + "\\end{figure}\\begin{lstlisting}" + filler + "\\end{lstlisting}",
			[]string{"A: " + long, "A: " + filler + " b"}},
		{"joins short paragraphs, but not across a statement or a heading",
			"\\section{A}\nShort.\n\n" + filler + "\n\n\\begin{lemma}x\\end{lemma}\nTiny.\n\n\\section{B}\n" + filler,
			[]string{"A: Short.\n\n" + filler, "B: " + filler}},
		{"splits long ones", "\\section{A}\n" + long + "\n\n" + long + " end", []string{"A: " + long, "A: " + long + " end"}},
		{"keeps one for each line", "\\section{A}" + filler + " a \\section{B}" + filler + "\n\\section{C}" + filler, []string{"A: " + filler + " a", "C: " + filler}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string]string{"main.tex": tc.source}
			doc, err := latex.Flatten(files, "main.tex")
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, p := range Extract(doc, files).Paragraphs {
				got = append(got, p.Title+": "+p.Text)
			}
			if strings.Join(got, "\n---\n") != strings.Join(tc.want, "\n---\n") {
				t.Errorf("got %q\nwant %q", got, tc.want)
			}
		})
	}
}
