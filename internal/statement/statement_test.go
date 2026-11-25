package statement

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"saline/internal/latex"
)

func extract(t *testing.T, files map[string]string) ([]Statement, []latex.Problem) {
	t.Helper()
	doc, err := latex.Flatten(files, "main.tex")
	if err != nil {
		t.Fatal(err)
	}
	got := Extract(doc, files)
	return got.Statements, got.Problems
}

func TestExtract(t *testing.T) {
	got, problems := extract(t, map[string]string{
		"main.tex": `\newtheorem{thm}{Main Theorem}[section]
\input{body}`,
		"body.tex": `% \begin{thm}no\end{thm}
  \begin{thm}[Bound for $[0,1{]}$]
  \label{thm:a}
  Let \begin{equation}\label{eq:1} x \end{equation} hold. % \end{thm}
  \end{thm}
\begin{proof}\label{no}\end{proof}`,
	})
	for i := range got {
		got[i].Before, got[i].After = "", "" // See TestSurroundingText.
	}
	want := []Statement{{
		Environment: "thm", Name: "Main Theorem", Labels: []string{"thm:a"},
		Title: "Bound for $[0,1{]}$", // Braces protect a bracket in the title.
		Body:  "\\label{thm:a}\n  Let \\begin{equation}\\label{eq:1} x \\end{equation} hold. % \\end{thm}",
		Text:  "\\label{thm:a}\n  Let \\begin{equation}\\label{eq:1} x \\end{equation} hold.",
		Path:  "body.tex", Line: 2, Column: 3,
	}}
	if len(problems) != 0 || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, %v; want %+v", got, problems, want)
	}
}

func TestExtractDeclarations(t *testing.T) {
	for _, tc := range []struct{ name, declaration, env, want string }{
		{"shared counter", `\newtheorem{x}[theorem]{Fact A}`, "x", "Fact A"},
		{"starred", `\newtheorem*{x}{Fact B}`, "x", "Fact B"},
		{"thmtools", `\declaretheorem[style=s, name={A, B}, sibling=y]{x}`, "x", "A, B"},
		{"thmtools title key", `\declaretheorem[title=T]{x}`, "x", "T"},
		{"thmtools default", `\declaretheorem{axiomatic}`, "axiomatic", "Axiomatic"},
		{"thmtools list", `\declaretheorem[numbered=no]{w, x}`, "x", "X"},
		{"overrides common name", `\newtheorem{claim}{Assertion}`, "claim", "Assertion"},
		{"common name", ``, "lemma", "Lemma"},
		{"undeclared", ``, "x", ""},
		{"malformed", `\newtheorem{x}[ `, "x", ""},
		{"malformed thmtools", `\declaretheorem[ `, "x", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			use := `\begin{` + tc.env + `}a\end{` + tc.env + `}`
			got, _ := extract(t, map[string]string{"main.tex": use + tc.declaration})
			name := ""
			if len(got) == 1 {
				name = got[0].Name
			}
			if name != tc.want {
				t.Fatalf("got %+v, want name %q", got, tc.want)
			}
		})
	}
}

func TestExtractLocalStyles(t *testing.T) {
	got, _ := extract(t, map[string]string{
		"main.tex": `\newtheorem{x}{Paper}\begin{x}a\end{x}\begin{y}b\end{y}`,
		"my.sty":   `\newtheorem{x}{Style}\newtheorem{y}{Style}`,
		"note.txt": `\newtheorem{z}{Text}`,
	})
	if len(got) != 2 || got[0].Name != "Paper" || got[1].Name != "Style" {
		t.Fatalf("got %+v", got)
	}
}

func TestExtractRestatable(t *testing.T) {
	got, problems := extract(t, map[string]string{"main.tex": `
\begin{restatable}[T]{lemma}{mylemma}\label{l}a\end{restatable}
\begin{restatable*}{lemma}{other}b\end{restatable*}
\begin{restatable}\restateref{l}{lemma}{third}c\end{restatable}
\begin{restatable}{lemma}`})
	if len(got) != 3 || got[0].Name != "Lemma" || got[0].Title != "T" || got[0].Labels[0] != "l" ||
		got[0].Environment != "lemma" || got[1].Body != "b" || got[2].Body != "c" || len(problems) != 0 {
		t.Fatalf("got %+v, %v", got, problems)
	}
}

func TestExtractUnbalanced(t *testing.T) {
	got, problems := extract(t, map[string]string{"main.tex": `\end{lemma}
\begin{center}
\begin{theorem}lost
\end{center}
\begin{claim}[bad \end{claim}
\begin{lemma}\begin{theorem}inner\end{theorem} outer\end{lemma}
\begin{fact}`})
	var names []string
	for _, s := range got {
		names = append(names, s.Name+":"+s.Body)
	}
	want := []string{
		`Claim:[bad`,
		`Lemma:\begin{theorem}inner\end{theorem} outer`,
		`Theorem:inner`,
	}
	if !reflect.DeepEqual(names, want) {
		t.Errorf("got %q, want %q", names, want)
	}
	if len(problems) != 2 || problems[0].String() != "main.tex:3:1: theorem has no matching end" ||
		problems[1].String() != "main.tex:7:1: fact has no matching end" {
		t.Errorf("problems %v", problems)
	}
}

func TestExtractMatchesNearestEnd(t *testing.T) {
	got, problems := extract(t, map[string]string{"main.tex": `\begin{lemma}\label{outer}
\begin{lemma}\label{inner}
\begin{theorem}unfinished
\end{lemma}\label{back-to-outer}
\end{lemma}`})
	if len(got) != 2 || got[0].Line != 1 || got[1].Line != 2 {
		t.Fatalf("expected outer then inner lemma, got %+v", got)
	}
	if !reflect.DeepEqual(got[0].Labels, []string{"outer", "back-to-outer"}) ||
		!reflect.DeepEqual(got[1].Labels, []string{"inner"}) {
		t.Errorf("outer labels %q, inner labels %q", got[0].Labels, got[1].Labels)
	}
	if len(problems) != 1 || problems[0].String() != "main.tex:3:1: theorem has no matching end" {
		t.Errorf("problems %v", problems)
	}
}

func TestExtractExpandsMacros(t *testing.T) {
	got, problems := extract(t, map[string]string{
		"main.tex": `\newcommand{\blem}{\begin{lemma}}\newcommand\elem{\end{lemma}}\newcommand\R{\mathbb R}
\blem[On $\R$]\label{a}$\R$ is \nice.\elem
\renewcommand\R{r}\begin{fact}\R\end{fact}
\newcommand\loop{\pool}\newcommand\pool{\loop}\begin{claim}\loop\end{claim}`,
		"my.sty": `\newcommand\nice{complete}`,
	})
	if len(got) != 3 || got[0].Title != `On $\mathbb R$` || got[0].Labels[0] != "a" ||
		got[0].Body != `\label{a}$\R$ is \nice.` || got[0].Text != `\label{a}$\mathbb R$ is complete.` ||
		got[1].Text != "r" || got[2].Text != `\loop` {
		t.Fatalf("got %+v", got)
	}
	if len(problems) != 1 || problems[0].String() != "main.tex:4:47: claim macro expansion does not end" {
		t.Errorf("problems %v", problems)
	}
}

func TestExtractAlgorithms(t *testing.T) {
	for _, tc := range []struct{ name, src, env, title, label string }{
		{"placement is not a title", `\begin{algorithm}[H]\caption{Greedy}\label{a}x\end{algorithm}`, "algorithm", "Greedy", "a"},
		{"label in caption", `\begin{algorithm*}\caption[Short]{Long \label{a}one}x\end{algorithm*}`, "algorithm*", "Long one", "a"},
		{"caption in minipage", `\begin{algorithm2e}\begin{minipage}{1cm}\caption*{Inner}\end{minipage}\end{algorithm2e}`, "algorithm2e", "Inner", ""},
		{"first caption wins", `\begin{algo}\caption{A}\caption{B}\end{algo}`, "algo", "A", ""},
		{"captionof", `\begin{algorithm}\captionof{figure}{No}\captionof{algorithm}{Yes}\end{algorithm}`, "algorithm", "Yes", ""},
		{"macro in caption", `\newcommand{\n}{Name}\begin{algorithm}\caption{\n}\end{algorithm}`, "algorithm", "Name", ""},
		{"line label", `\begin{algorithm}\begin{algorithmic}\State\label{line}\end{algorithmic}\end{algorithm}`, "algorithm", "", "line"},
		{"no caption", `\begin{algorithm}x\end{algorithm}\caption{Outside}`, "algorithm", "", ""},
		{"malformed caption", `\begin{algorithm}\caption\end{algorithm}`, "algorithm", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := extract(t, map[string]string{"main.tex": tc.src})
			if len(got) != 1 {
				t.Fatalf("got %+v", got)
			}
			label := ""
			if len(got[0].Labels) > 0 {
				label = got[0].Labels[0]
			}
			if s := got[0]; !s.Algorithm || s.Name != "Algorithm" || s.Environment != tc.env || s.Title != tc.title || label != tc.label {
				t.Errorf("got %+v", s)
			}
		})
	}

	// A theorem declaration takes priority, and its option is a title.
	got, _ := extract(t, map[string]string{"main.tex": `\newtheorem{algorithm}{Procedure}\begin{algorithm}[Greedy]\caption{x}\end{algorithm}`})
	if len(got) != 1 || got[0].Algorithm || got[0].Name != "Procedure" || got[0].Title != "Greedy" {
		t.Errorf("declared: got %+v", got)
	}

	// Comments go, but a percent sign in a listing stays.
	got, _ = extract(t, map[string]string{"main.tex": "\\begin{algorithm}% no\n\\begin{lstlisting}\na % b\n\\end{lstlisting}\\end{algorithm}"})
	if len(got) != 1 || got[0].Text != "\\begin{lstlisting}\na % b\n\\end{lstlisting}" {
		t.Errorf("listing: got %+v", got)
	}
}

func TestWrappers(t *testing.T) {
	const defs = `\newtheorem{theorem}{Theorem}\newtheorem{inner}{\innername}\newtheorem*{rep@lemma}{\rep@title}\newcommand{\innername}{}` +
		`\newcommand\R{\mathbb{R}}`
	for _, tc := range []struct{ name, src, env, printed, title, label, text string }{
		{"box", `\newenvironment{boxed}{\begin{mdframed}\begin{theorem}}{\end{theorem}\end{mdframed}}
			\begin{boxed}[On $\R$]\label{a}x\end{boxed}`, "theorem", "Theorem", `On $\mathbb{R}$`, "a", `\label{a}x`},
		{"title and label as arguments", `\renewenvironment{lemma}[2]{\begin{theorem}[{#1}]\label[theorem]{thm:#2}}{\end{theorem}}
			\begin{lemma}{Main}{m}x\end{lemma}`, "theorem", "Theorem", "Main", "thm:m", "\\label[theorem]{thm:m}\nx"},
		{"added text", `\newenvironment{cited}[1]{\begin{theorem}(#1)}{\end{theorem}}
			\begin{cited}{\cite{b}}x\end{cited}`, "theorem", "Theorem", "", "", "(\\cite{b})\nx"},
		{"command form", `\newenvironment{again}[2][]{\if\relax\detokenize{#1}\relax\theorem\else\theorem[#1]\fi}{\endtheorem}
			\begin{again}[T]{a}x\end{again}`, "theorem", "Theorem", "T", "", "x"},
		{"name set before", `\newenvironment{again}[1]{\def\rep@title{Lemma~\ref{#1}}\begin{rep@lemma}}{\end{rep@lemma}}
			\begin{again}{a}x\end{again}`, "rep@lemma", "Lemma", "", "", "x"},
		{"name is a reference", `\newenvironment{again}[1]{\renewcommand{\innername}{\Cref{#1}}\begin{inner}}{\end{inner}}
			\begin{again}{a}x\end{again}`, "inner", "Restatement", "", "", "x"},
		{"algorithm box", `\newenvironment{Algorithm}{\begin{tbox}\begin{theorem}}{\end{theorem}\end{tbox}}
			\begin{Algorithm}\begin{enumerate}\item\label{line}\end{enumerate}\end{Algorithm}`, "Algorithm", "Algorithm", "", "line",
			`\begin{enumerate}\item\label{line}\end{enumerate}`},
		{"unknown condition", `\newenvironment{lemma}[1][]{\ifapp\begin{theorem}[#1]\else\begin{inner}[#1]\fi}{}
			\begin{lemma}[T]x\end{lemma}`, "lemma", "Lemma", "T", "", "x"},
	} {
		got, problems := extract(t, map[string]string{"main.tex": defs + tc.src})
		if len(got) != 1 || len(problems) != 0 {
			t.Errorf("%s: got %+v, %v", tc.name, got, problems)
			continue
		}
		label := strings.Join(got[0].Labels, " ")
		if s := got[0]; s.Environment != tc.env || s.Name != tc.printed || s.Title != tc.title || label != tc.label || s.Text != tc.text {
			t.Errorf("%s: got %+v", tc.name, s)
		}
	}

	// Other environments are left alone.
	got, _ := extract(t, map[string]string{"main.tex": defs + `\newenvironment{note}{\begin{quote}}{\end{quote}}\begin{note}x\end{note}`})
	if len(got) != 0 {
		t.Errorf("not a theorem: got %+v", got)
	}
}

func TestOptionalLabel(t *testing.T) {
	got, _ := extract(t, map[string]string{"main.tex": `\begin{lemma}\label[lemma]{lem:a}x\end{lemma}`})
	if len(got) != 1 || !slices.Equal(got[0].Labels, []string{"lem:a"}) {
		t.Errorf("got %+v", got)
	}
	if refs := References(`\label[lemma]{a}\cref{a,b}`); !slices.Equal(refs, []string{"b"}) {
		t.Errorf("got references %q", refs)
	}
}
