package statement

import (
	"reflect"
	"strings"
	"testing"

	"saline/internal/latex"
)

func TestEquations(t *testing.T) {
	files := map[string]string{"main.tex": `\newcommand{\beq}{\begin{equation}}\newcommand{\eeq}{\end{equation}}
\newcommand{\R}{\mathbb{R}}\begin{document}
Let $x \in \R$.
\begin{equation*}\label{ eq:a }
\begin{aligned}\R\label{eq:b}\end{aligned} % \label{no}
\end{equation*}
where $\R$ is real.
\begin{align}1\end{align}
\begin{subequations}\label{eq:all}\beq\label{eq:one}1\eeq\end{subequations}
\begin{lemma}\label{lem}\begin{align}2\label{eq:in}\end{align}\end{lemma}
\begin{figure}\label{fig}\end{figure}`}
	doc, err := latex.Flatten(files, "main.tex")
	if err != nil {
		t.Fatal(err)
	}
	extracted := Extract(doc, files)
	var labels []string
	for _, eq := range extracted.Equations {
		labels = append(labels, strings.Join(eq.Labels, "+"))
	}
	if want := []string{"eq:a+eq:b", "eq:one", "eq:all", "eq:in"}; !reflect.DeepEqual(labels, want) {
		t.Fatalf("got %q, want %q", labels, want)
	}
	first := extracted.Equations[0]
	if !strings.HasPrefix(first.Text, "Let $x \\in \\mathbb{R}$.\n\\begin{equation*}") ||
		!strings.Contains(first.Text, "\\end{equation*}\nwhere $\\mathbb{R}$ is real.") || strings.Contains(first.Text, "{no}") || first.Line != 4 {
		t.Errorf("got line %d, %q", first.Line, first.Text)
	}
	if got := extracted.Statements[0].Labels; !reflect.DeepEqual(got, []string{"lem"}) {
		t.Errorf("statement labels: %q", got)
	}
}
