package source

import "testing"

func TestRootCandidate(t *testing.T) {
	for _, tc := range []struct {
		name   string
		source string
		want   bool
	}{
		{"article", "\\documentclass{article}\\begin{document}", true},
		{"options and comments", "\\documentclass % class options\r\n [10pt,\n twocolumn] {article}\n\\begin % body\n{document}", true},
		{"escaped percent", "\\documentclass{book}\\% \\begin{document}", true},
		{"comment after line break", "\\documentclass{book}\\\\% \\begin{document}", false},
		{"class commented out", "% \\documentclass{book}\n\\begin{document}", false},
		{"body commented out", "\\documentclass{book}\n% \\begin{document}", false},
		{"escaped command", "\\\\documentclass{book}\\begin{document}", false},
		{"command after line break", `\\\documentclass{article}\begin{document}`, true},
		{"escaped environment", `\documentclass{article}\\begin{document}`, false},
		{"symbol before argument", `\documentclass{article}\begin\%{document}`, false},
		{"wrong order", "\\begin{document}\\documentclass{book}", false},
		{"different command", "\\documentclassName{book}\\begin{document}", false},
		{"different environment", "\\documentclass{book}\\begin{documentary}", false},
		{"empty class", "\\documentclass{}\\begin{document}", false},
		{"subfile", "\\documentclass[../main.tex]{subfiles}\\begin{document}", false},
		{"fragment", "\\section{Introduction}", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := isRootCandidate([]byte(tc.source)); got != tc.want {
				t.Errorf("isRootCandidate(%q) = %v, want %v", tc.source, got, tc.want)
			}
		})
	}
}

func TestResultRoot(t *testing.T) {
	for _, tc := range []struct {
		declared, candidates []string
		want                 string
	}{
		{[]string{"a.tex"}, []string{"b.tex", "c.tex"}, "a.tex"},
		{nil, []string{"b.tex"}, "b.tex"},
		{nil, []string{"b.tex", "c.tex"}, ""},
		{nil, []string{"b.tex", "old/b.tex", "x/y.tex"}, "b.tex"},
		{nil, []string{"b.tex", "c.tex", "old/b.tex"}, ""},
		{nil, []string{"new/b.tex", "old/b.tex"}, ""},
		{[]string{"a.tex", "old/b.tex"}, nil, ""},
		{[]string{"a.tex", "b.tex"}, []string{"a.tex"}, ""},
		{nil, nil, ""},
	} {
		got, err := Result{DeclaredRoots: tc.declared, RootCandidates: tc.candidates}.Root()
		if got != tc.want || (err == nil) != (tc.want != "") {
			t.Errorf("declared %q, candidates %q: got %q, %v", tc.declared, tc.candidates, got, err)
		}
	}
}
