package latex

import (
	"fmt"
	"strings"
	"testing"
)

func problems(d *Document) string {
	var out []string
	for _, p := range d.Problems {
		out = append(out, p.String())
	}
	return strings.Join(out, "\n")
}

func TestFlatten(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"nested, from bundle root", map[string]string{
			"main.tex": `a \input{s/one} d`, "s/one.tex": `b \input{s/two.tex}`, "s/two.tex": "c",
		}, "a b c\n d"},
		{"primitive form", map[string]string{"main.tex": "\\input one.tex b", "one.tex": "a"}, "a\n b"},
		{"quotes and spaces", map[string]string{"main.tex": `\input{ "./my file" }`, "my file.tex": "a"}, "a"},
		{"other extension", map[string]string{"main.tex": `\input{plot.tikz}`, "plot.tikz": "a"}, "a"},
		{"prefers added .tex", map[string]string{"main.tex": `\input{x}`, "x": "no", "x.tex": "yes"}, "yes"},
		{"same file twice", map[string]string{"main.tex": `\input{x}\input{x}`, "x.tex": "a"}, "a\na"},

		{"no added blank line", map[string]string{"main.tex": "\\input{x}\nb", "x.tex": "a\n"}, "a\nb"},
		{"no added blank line, CRLF", map[string]string{"main.tex": "\\input{x} \r\nb", "x.tex": "a\r\n"}, "a \r\nb"},
		{"no added blank line, nested", map[string]string{"main.tex": "\\input{x}\nb", "x.tex": `\input{y}`, "y.tex": "a\n"}, "a\nb"},
		{"keeps real blank line", map[string]string{"main.tex": "\\input{x}\nb", "x.tex": "a\n\n"}, "a\n\nb"},
		{"final comment", map[string]string{"main.tex": `\input{x}b`, "x.tex": "a% c"}, "a% c\nb"},
		{"empty file", map[string]string{"main.tex": "a\n\\input{x}\nb", "x.tex": ""}, "a\n\\input{x}\nb"},
		{"include breaks paragraph", map[string]string{"main.tex": `a\include{x}b`, "x.tex": "x"}, "a\n\nx\n\nb"},

		{"subfile without a preamble", map[string]string{"main.tex": "a\n\\subfile{x}\nc", "x.tex": "b\n"}, "a\nb\nc"},
		{"subfile with its own preamble", map[string]string{
			"main.tex": `a \subfile{s/x} d\end{document} no`, "y.tex": "c", "p.tex": "no",
			"s/x.tex": `\documentclass[../main]{subfiles}\input{p}\begin{document}b \input{y}\end{document} no`,
		}, "a b c\n d\\end{document}"},
		{"subfileinclude", map[string]string{"main.tex": `a\subfileinclude{x}b`, "x.tex": "x"}, "a\n\nx\n\nb"},
		{"end of document", map[string]string{"main.tex": `\input{x} no`, "x.tex": `a\end{document} no`}, `a\end{document}`},
		{"endinput", map[string]string{"main.tex": `\input{x}`, "x.tex": "a\\endinput b\nno"}, `a\endinput b`},
		{"endinput without line break", map[string]string{"main.tex": `a\endinput b`}, `a\endinput b`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := Flatten(tc.files, "./main.tex")
			if err != nil {
				t.Fatal(err)
			}
			if doc.Text != tc.want || len(doc.Problems) != 0 {
				t.Fatalf("got %q, problems %q; want %q", doc.Text, problems(doc), tc.want)
			}
		})
	}
}

func TestFlattenLeavesUnusedIncludes(t *testing.T) {
	for _, src := range []string{
		"% \\input{x}\n",
		`\\input{x}`,
		`\verb|\input{x}|`,
		`\verb*+\input{x}+`,
		"\\begin{comment}\n% \\input{x}\n\\end{comment}",
		`\begin{lstlisting}\input{x}\end{lstlisting}`,
		`\newcommand*{\sec}[2][a]{\input{x}}`,
		`\renewcommand\input[1]{#1}`,
		`\newenvironment{e}[1]{\input{x}}{\input{x}}`,
		`\NewDocumentCommand{\sec}{m}{\input{x}}`,
		`\def\sec#1.{\input{x}}`,
		`\let\oldinput\input`,
		`\let\oldinput=\input`,
		`\def\input@path{{figs/}}`,
		`\input@path`,
	} {
		doc, err := Flatten(map[string]string{"main.tex": src, "x.tex": "WRONG"}, "main.tex")
		if err != nil || doc.Text != src || len(doc.Problems) != 0 {
			t.Errorf("%q: got %q, %v, problems %q", src, doc.Text, err, problems(doc))
		}
	}
}

func TestFlattenFollowsAfterMalformedSyntax(t *testing.T) {
	for _, prefix := range []string{
		`\begin{verbatim}`, "\\verb|\n", `\verb `, `\begin`, `\begin}`, `\newcommand}`, `\newcommand{\a}[`,
		`\def}`, `\def\a{`, `\let}`, `\begin{center}`,
	} {
		doc, err := Flatten(map[string]string{"main.tex": prefix + "\n\\input{x}", "x.tex": "ok"}, "main.tex")
		if err != nil || !strings.HasSuffix(doc.Text, "ok") {
			t.Errorf("%q: got %q, %v", prefix, doc.Text, err)
		}
	}
	for _, src := range []string{`\verb`, `\def\a`, `\input`} {
		if doc, err := Flatten(map[string]string{"main.tex": src}, "main.tex"); err != nil || doc.Text != src {
			t.Errorf("%q: got %q, %v", src, doc.Text, err)
		}
	}
}

func TestFlattenImport(t *testing.T) {
	files := map[string]string{
		"a/one.tex":     "one \\input{two} \\subimport{b/}{three}",
		"a/two.tex":     "two",
		"a/b/three.tex": "three \\input{two}",
		"a/b/two.tex":   "inner",
		"two.tex":       "top",
		"drawing.tex":   "\\documentclass{standalone}\\begin{document}drawing\\end{document}",
	}
	for src, want := range map[string]string{
		`\import{a/}{one} \input{two}`:                                    "one two three inner top",
		`\import{./a}{one.tex}`:                                           "one two three inner",
		`\import{a/}{gone} \input{two}`:                                   `\import{a/}{gone} top`,
		`\newcommand{\dir}{a/}\input{\dir two}`:                           `\newcommand{\dir}{a/}two`,
		`\def\dir{b}\renewcommand\dir{a}\input{\dir/two}`:                 `\def\dir{b}\renewcommand\dir{a}two`,
		`\newcommand{\dir}{}\If{\renewcommand{\dir}{x/}}\input{\dir two}`: `\newcommand{\dir}{}\If{\renewcommand{\dir}{x/}}top`,
		`\documentclass{a}\input{drawing} \input{two}`:                    `\documentclass{a}drawing top`,
		`\newcommand{\dir}{a}\import{\dir}{two}`:                          `\newcommand{\dir}{a}two`,
	} {
		files["main.tex"] = src
		doc, err := Flatten(files, "main.tex")
		if err != nil || strings.Join(strings.Fields(doc.Text), " ") != want {
			t.Errorf("%q: got %q, %v", src, doc.Text, err)
		}
	}
}

// A main file may only include the real one, whose preamble is needed.
func TestFlattenWrapper(t *testing.T) {
	real := "\\documentclass{article}\\newtheorem{t}{T}\\begin{document}a\\end{document}"
	doc, err := Flatten(map[string]string{"main.tex": `\input{real}`, "real.tex": real}, "main.tex")
	if err != nil || doc.Text != real {
		t.Errorf("got %q, %v", doc.Text, err)
	}
}

func TestFlattenProblems(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"a\n \\input{gone}", `main.tex:2:2: \input: "gone" is not in the bundle`},
		{`\input{../x}`, `main.tex:1:1: \input: "../x" is outside the bundle`},
		{`\include{/etc/x}`, `main.tex:1:1: \include: "/etc/x" is outside the bundle`},
		{`\input{\dir/x}`, `main.tex:1:1: \input: file name "\\dir/x" is not literal`},
		{`\input\file`, `main.tex:1:1: \input: file name is not literal`},
		{`\input{}`, `main.tex:1:1: \input: missing file name`},
		{`\input{x`, `main.tex:1:1: \input: missing file name`},
		{`\input{main}`, `main.tex:1:1: \input: "main.tex" includes itself`},
		{`\input{loop}`, `loop.tex:1:3: \input: "main.tex" includes itself`},
		{`\import{a/}{b}`, `main.tex:1:1: \import: "b" is not in the bundle`},
		{`\import{\dir}{b}`, `main.tex:1:1: \import: directory "\\dir" is not literal`},
		{`\import`, `main.tex:1:1: \import: missing directory`},
	} {
		doc, err := Flatten(map[string]string{"main.tex": tc.src, "loop.tex": `x \input{main}`}, "main.tex")
		if err != nil || problems(doc) != tc.want {
			t.Errorf("%q: got %q, %v; want %q", tc.src, problems(doc), err, tc.want)
		}
	}
	if _, err := Flatten(map[string]string{}, "main.tex"); err == nil {
		t.Error("missing root accepted")
	}
}

func TestDocumentPosition(t *testing.T) {
	doc, err := Flatten(map[string]string{
		"main.tex": "one\n\\input{sub}% note\nfour",
		"sub.tex":  "two\nthree",
	}, "main.tex")
	if err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]string{
		"one": "main.tex:1:1", "two": "sub.tex:1:1", "three": "sub.tex:2:1",
		"\n% note": "sub.tex:2:6", "% note": "main.tex:2:12", "four": "main.tex:3:1",
	} {
		p := doc.Position(strings.Index(doc.Text, text))
		if got := fmt.Sprintf("%s:%d:%d", p.Path, p.Line, p.Column); got != want {
			t.Errorf("%q at %s, want %s", text, got, want)
		}
	}

	doc, _ = Flatten(map[string]string{"main.tex": ""}, "main.tex")
	if p := doc.Position(0); p != (Position{"main.tex", 0, 1, 1}) {
		t.Errorf("empty document position = %+v", p)
	}
}

func TestFlattenLimits(t *testing.T) {
	// Each level includes the next twice, so the total doubles every time.
	files := map[string]string{"main.tex": `\input{0}`}
	for i := range 20 {
		files[fmt.Sprintf("%d.tex", i)] = strings.Repeat(fmt.Sprintf(`\input{%d}`, i+1), 2)
	}
	files["20.tex"] = "x"
	if _, err := Flatten(files, "main.tex"); err == nil || !strings.Contains(err.Error(), "includes") {
		t.Errorf("include limit: %v", err)
	}

	big := strings.Repeat("x", 1<<20)
	files = map[string]string{"main.tex": strings.Repeat(`\input{big}`, 65), "big.tex": big}
	if _, err := Flatten(files, "main.tex"); err == nil || !strings.Contains(err.Error(), "bytes") {
		t.Errorf("size limit: %v", err)
	}
}

func FuzzFlatten(f *testing.F) {
	f.Add("a\\input{b}\nc", "x\r\n")
	f.Add(`\include{b}\end{document}`, `\input{main}% c`)
	f.Add("\\input b\\verb|", "\\def\\a{\\endinput\n")
	f.Fuzz(func(t *testing.T, a, b string) {
		doc, err := Flatten(map[string]string{"main.tex": a, "b.tex": b}, "main.tex")
		if err != nil {
			return
		}
		end := 0
		for _, seg := range doc.Segments {
			if seg.Start < end || seg.Start+seg.Size > len(doc.Text) {
				t.Fatalf("bad segment %+v after %d in %q", seg, end, doc.Text)
			}
			if strings.Trim(doc.Text[end:seg.Start], "\r\n") != "" {
				t.Fatalf("unmapped text %q", doc.Text[end:seg.Start])
			}
			end = seg.Start + seg.Size
			src := map[string]string{"main.tex": a, "b.tex": b}[seg.Path]
			if doc.Text[seg.Start:end] != src[seg.Offset:seg.Offset+seg.Size] {
				t.Fatalf("segment %+v does not match its file", seg)
			}
		}
		if strings.Trim(doc.Text[end:], "\r\n") != "" {
			t.Fatalf("unmapped tail %q", doc.Text[end:])
		}
	})
}
