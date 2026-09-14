package latex

import (
	"strings"
	"testing"
)

func TestHTML(t *testing.T) {
	line := func(depth int, body string) string {
		return `<div class="line">` + strings.Repeat("<i></i>", depth) + "<div>" + body + "</div></div>\n"
	}
	for _, tc := range []struct{ name, in, want string }{
		{"paragraphs", "One\ntwo.\n\nThree.", "<p>One two.</p>\n<p>Three.</p>\n"},
		{"escaping", `a <b> & $x<y$ \texttt{<script>}`, `<p>a &lt;b&gt; &amp; <span class="math">x&lt;y</span> <code>&lt;script&gt;</code></p>` + "\n"},
		{"styles", `\emph{a \textbf{b}} {\bf c} d`, "<p><em>a <b>b</b></em> <b> c</b> d</p>\n"},
		{"style across paragraphs", "\\emph{a\n\nb} c", "<p><em>a</em></p>\n<p>b c</p>\n"},
		{"typography", "``Erd\\H{o}s--R\\'enyi''~\\S 3, 5\\%", "<p>“Erdős–Rényi”\u00a0§ 3, 5%</p>\n"},
		{"references", `By \cref{lem:a} and~\cite[p.~2]{x,y,z}`, `<p>By <span class="ref">lem:a</span> and` + "\u00a0" + `<span class="ref">[x, y, …]</span></p>` + "\n"},
		{"math with text", `$a \text{ if $b$}$ c`, `<p><span class="math">a \text{ if $b$}</span> c</p>` + "\n"},
		{"unfinished math", `costs $5`, "<p>costs $5</p>\n"},
		{"display math", `\begin{align}\label{eq:1} a &= b\end{align}`, `<p><span class="math display">\begin{align*} a &amp;= b\end{align*}</span></p>` + "\n"},
		{"list", `\begin{enumerate}[label=(\roman*)] \item a \item[B] b \end{enumerate}`, `<ol type="i" class="parens"><li><p> a </p>` + "\n" + `</li><li class="named"><p><b>B</b>  b </p>` + "\n</li></ol>\n"},
		{"unknown commands", `\foo{a} \bar`, `<p>a <code>\bar</code></p>` + "\n"},
		{"source", `\begin{tabular}{c}<\end{tabular}`, `<pre>\begin{tabular}{c}&lt;\end{tabular}</pre>`},
		{"left out", `a \iffalse b $\iff$ \ifx c \fi \else d \fi\kern0.1em e`, "<p>a  d  e</p>\n"},
		{"box", `\begin{tcolorbox}[title={A, \emph{b}}, left=2pt]c\end{tcolorbox}\begin{tcolorbox}[colback=x,title=D]e\end{tcolorbox}`, "<p><b>A, <em>b</em></b></p>\n<p>c</p>\n<p><b>D</b></p>\n<p>e</p>\n"},
		{"unclosed", `\textbf{a {b`, "<p><b></b>a b</p>\n"},
		{"algorithmic",
			"\\begin{algorithmic}[1]\n\\Require $n$\n\\For{$i$}\n\\If{a}\n\\State b \\Comment{c}\n\\Else\n\\State \\Return d\n\\EndIf\n\\EndFor\n\\State e\n\\end{algorithmic}",
			line(0, `<b>Require:</b>  <span class="math">n</span> `) + line(0, `<b>for</b> <span class="math">i</span> <b>do</b> `) + line(1, "<b>if</b> a <b>then</b> ") +
				line(2, ` b  <span class="comment">▷ c</span> `) + line(1, "<b>else</b> ") + line(2, "<b>return</b>  d ") + line(0, " e "),
		},
		{"circular keyword", `\SetKwFunction{A}{\A\B}\SetKwFunction{B}{\A}\A{x}`, line(0, `<span class="sc"><code>\A</code><code>\B</code></span>(x)`)},
		{"algorithm2e",
			"\\SetKwFunction{F}{Find}\\KwIn{x}\n\\While{a}{\n b\\;\n \\lIf{c}{\\F{d}}\n}\n\\Return e\\;",
			line(0, "<b>Input:</b> x") + line(0, "<b>while</b> a <b>do</b> ") + line(1, " b") + line(1, `<b>if</b> c <b>then</b> <span class="sc">Find</span>(d)`) + line(0, "<b>return</b>  e"),
		},
	} {
		if got := HTML(tc.in); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
	if got, want := InlineHTML("Sort \\emph{fast}\n\nin $n$"), `Sort <em>fast</em> in <span class="math">n</span>`; got != want {
		t.Errorf("inline: got %q", got)
	}
}

// FuzzHTML checks that no input can leave elements open, crash it, or get its
// own markup through.
func FuzzHTML(f *testing.F) {
	for _, seed := range []string{`\emph{a \begin{itemize}\item b`, "\\begin{algorithmic}\\If{a}\\EndIf\\EndIf", `\SetKw{a}{b}\a\If{x}{y`, `{\bf a \[x\] $$ \item`, `<img src=x>\verb|<b>|`, `\'{}\"\i\\[`, `\SetKwFunction{A}{\A}\A`, `\begin{list}\item[\begin{list}\item[`} {
		f.Add(seed)
	}
	known := map[string]bool{"p": true, "div": true, "i": true, "b": true, "em": true, "code": true, "sup": true, "sub": true, "span": true, "pre": true, "ul": true, "ol": true, "li": true}
	f.Fuzz(func(t *testing.T, src string) {
		var stack []string
		for _, part := range strings.Split(HTML(src), "<")[1:] {
			tag, _, ok := strings.Cut(part, ">")
			name, _, _ := strings.Cut(strings.TrimPrefix(tag, "/"), " ")
			switch {
			case name == "br":
			case !ok || !known[name]:
				t.Fatalf("%q: unexpected element %q", src, tag)
			case tag[0] != '/':
				stack = append(stack, name)
			case len(stack) == 0 || stack[len(stack)-1] != name:
				t.Fatalf("%q: misplaced %q", src, tag)
			default:
				stack = stack[:len(stack)-1]
			}
		}
		if len(stack) > 0 {
			t.Fatalf("%q: left open: %v", src, stack)
		}
	})
}
