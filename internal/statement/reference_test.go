package statement

import (
	"slices"
	"testing"
)

func TestReferences(t *testing.T) {
	for text, want := range map[string][]string{
		`By \Cref{lem:a, lem:b} and~\ref*{def:c}, see \cref{lem:a}.`: {"lem:a", "lem:b", "def:c"},
		`\label{t} $x\label{eq:x}$ so \eqref{eq:x} and \eqref{eq:y}`: {"eq:y"},
		"no \\reference{a} % \\ref{b}\n \\ref{}":                     nil,
		`cut off \ref{a`:                                             nil,
	} {
		if got := References(text); !slices.Equal(got, want) {
			t.Errorf("References(%q) = %q, want %q", text, got, want)
		}
	}
}
