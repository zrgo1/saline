package eval

import (
	"reflect"
	"strings"
	"testing"

	"saline/internal/statement"
)

func TestParseReference(t *testing.T) {
	got, boxes, err := ParseReference(strings.NewReader(`<p>outside</p>
<div class="ltx_theorem ltx_theorem_lemma"><h6 class="ltx_title ltx_title_theorem">Lemma 1 <math alttext="h">h</math>(T).</h6>
<p>Let <math alttext="x^{\prime}"><mi>x</mi></math> be<br>as in <a class="ltx_ref">Theorem 9</a><cite class="ltx_cite">[Key]</cite><span class="ltx_ERROR">\bad</span>.</p>
<div class="ltx_theorem ltx_theorem_claim"><p>inner</p></div>after</div>
<figure class="ltx_float ltx_float_algorithm"><figcaption class="ltx_caption"><span class="ltx_tag">Algorithm 1</span> Find <math alttext="k">k</math></figcaption><p>body</p></figure>`))
	if err != nil || len(got) != 2 || len(boxes) != 1 {
		t.Fatalf("got %+v, %+v, %v", got, boxes, err)
	}
	if b := boxes[0]; b.Environment != "algorithm" || strings.TrimSpace(b.Prose) != "Find" || !reflect.DeepEqual(b.Formulas, []string{"k"}) {
		t.Errorf("algorithm %+v", b)
	}
	lemma := got[0]
	if lemma.Environment != "lemma" || lemma.Heading != "Lemma 1 (T)." ||
		!reflect.DeepEqual(lemma.Formulas, []string{`x^{\prime}`}) ||
		strings.Join(strings.Fields(lemma.Prose), " ") != "Let beas in . after" {
		t.Errorf("lemma %+v", lemma)
	}
	if got[1].Environment != "claim" || got[1].Prose != "inner" {
		t.Errorf("claim %+v", got[1])
	}
}

func TestSplit(t *testing.T) {
	for _, tc := range []struct {
		in, prose string
		formulas  []string
	}{
		{`a $x$ b \(y\) c`, "a b c", []string{"x", "y"}},
		{`a $$x$$ b \[y\]`, "a b", []string{"x", "y"}},
		{`$x \text{ if $y$ } z$ b`, "b", []string{`x \text{ if y } z`}},
		{`\begin{align*}x\end{align*} a \$5`, "a 5", []string{"x"}},
		{`\label{lem:a}\textbf{Bold} \cite[p. 2]{Key} \Cref{thm:b} end`, "Bold end", nil},
		{`\begin{enumerate}[label=(a)]\item[(i)] one\end{enumerate}`, "one", nil},
		{`Erd\"os`, "Erdos", nil},
		{`a $x`, "a", []string{"x"}},
	} {
		prose, formulas := split(tc.in)
		for _, brace := range []string{"{", "}"} {
			prose = strings.ReplaceAll(prose, brace, "")
		}
		if prose = strings.Join(strings.Fields(prose), " "); prose != tc.prose || !reflect.DeepEqual(formulas, tc.formulas) {
			t.Errorf("%q: got %q, %q", tc.in, prose, formulas)
		}
	}
}

func TestSkipArguments(t *testing.T) {
	for _, tc := range []struct{ command, args, rest string }{
		{`\cite`, `*[see][p. 2]{key} after`, ` after`},
		{`\cite`, `[see]`, `[see]`}, // A missing required argument rolls back the skip.
		{`\item`, `[(i)]{text}`, `{text}`},
		{`\begin`, `{tabular*}[t]{lr} text`, ` text`},
		{`\textbf`, `{text}`, `{text}`},
	} {
		input := tc.command + tc.args
		if got := input[skipArguments(input, len(tc.command), tc.command):]; got != tc.rest {
			t.Errorf("%q: left %q, want %q", input, got, tc.rest)
		}
	}
}

func TestSymbols(t *testing.T) {
	for _, tc := range []struct{ a, b string }{
		{`x'\leq y''`, `x^{\prime}\le y^{\prime\prime}`},
		{`\left\lvert a\right\rvert\,`, `|a|`},
		{`\textcolor{red}{x}\label{eq:1}`, `x`},
		{`\sum_{\substack{a\\b}}`, `\sum_{\begin{subarray}{c}a\\ b\end{subarray}}`},
		{`\mathrm{OPT}`, `\operatorname{OPT}`},
		{"\\ensuremath{x}\\\ny", `x y`},
		{`\boldsymbol{x}`, `\bm{x}`},
	} {
		if a, b := symbols(tc.a), symbols(tc.b); !reflect.DeepEqual(a, b) {
			t.Errorf("%q gives %q, but %q gives %q", tc.a, a, tc.b, b)
		}
	}
	if reflect.DeepEqual(symbols(`x_1`), symbols(`x_2`)) {
		t.Error("different formulas look the same")
	}
}

func TestCompareOperators(t *testing.T) {
	for _, tc := range []struct {
		text, reference string
		same            bool
	}{
		{`$\operatorname{dist}(x)$`, `\dist(x)`, true},
		{`$\operatorname*{dist}(x)$`, `\dist(x)`, true},
		{`$dist(x)$`, `\dist(x)`, false},
		{`$\operatorname{dist}(x)$`, `\disc(x)`, false},
	} {
		c := Compare([]statement.Statement{{Text: tc.text}}, []Reference{{Formulas: []string{tc.reference}}})
		if c.Pairs[0].SameMath != tc.same {
			t.Errorf("%s and %s: got same = %v", tc.text, tc.reference, !tc.same)
		}
	}
}

func TestCompare(t *testing.T) {
	ours := func(env, text string) statement.Statement { return statement.Statement{Environment: env, Text: text} }
	c := Compare(
		[]statement.Statement{ours("thm", "same words $x$"), ours("only", ""), ours("l@em", "wrong words $y$")},
		[]Reference{
			{Environment: "thm", Prose: "same words", Formulas: []string{"x"}},
			{Environment: "lem", Prose: "other words", Formulas: []string{"z"}},
			{Environment: "gone"},
		})
	if len(c.Pairs) != 2 || len(c.Extra) != 1 || c.Extra[0].Environment != "only" ||
		len(c.Missing) != 1 || c.Missing[0].Environment != "gone" {
		t.Fatalf("got %+v", c)
	}
	if p := c.Pairs[0]; !p.SameProse || !p.SameMath {
		t.Errorf("equal pair: %+v", p)
	}
	p := c.Pairs[1]
	if p.SameProse || p.SameMath || !reflect.DeepEqual(p.OnlyOurs, []string{"wrong", "y"}) ||
		!reflect.DeepEqual(p.OnlyTheir, []string{"other", "z"}) {
		t.Errorf("different pair: %+v", p)
	}
}
