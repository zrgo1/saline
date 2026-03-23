package eval

import (
	"regexp"
	"strings"

	"saline/internal/statement"
)

// proseAgreement is the share of words that must be shared, in each
// direction, for the prose of two statements to count as the same.
const proseAgreement = 0.9

// Pair is a statement matched with its reference.
type Pair struct {
	Statement statement.Statement
	SameProse bool
	SameMath  bool
	// Symbols and words found on only one side, for diagnosis.
	OnlyOurs  []string
	OnlyTheir []string
}

// Comparison is the result for one paper.
type Comparison struct {
	Pairs   []Pair
	Missing []Reference           // Only LaTeXML found these.
	Extra   []statement.Statement // Only Saline found these.
}

// Compare matches statements and references in order by environment name, then
// compares the content of each pair.
func Compare(statements []statement.Statement, references []Reference) Comparison {
	// Longest common subsequence of the environment names.
	n, m := len(statements), len(references)
	best := make([][]int, n+1)
	for i := range best {
		best[i] = make([]int, m+1)
	}
	same := func(i, j int) bool {
		// LaTeXML leaves @ out of the name.
		return strings.ReplaceAll(statements[i].Environment, "@", "") == references[j].Environment
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if same(i, j) {
				best[i][j] = best[i+1][j+1] + 1
			} else {
				best[i][j] = max(best[i+1][j], best[i][j+1])
			}
		}
	}

	var c Comparison
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case same(i, j):
			c.Pairs = append(c.Pairs, compare(statements[i], references[j]))
			i++
			j++
		case best[i+1][j] >= best[i][j+1]:
			c.Extra = append(c.Extra, statements[i])
			i++
		default:
			c.Missing = append(c.Missing, references[j])
			j++
		}
	}
	c.Extra = append(c.Extra, statements[i:]...)
	c.Missing = append(c.Missing, references[j:]...)
	return c
}

func compare(s statement.Statement, ref Reference) Pair {
	p := Pair{Statement: s}
	prose, formulas := split(s.Text)

	ours, theirs := words(prose), words(ref.Prose)
	extra, missing := difference(ours, theirs)
	p.SameProse = len(extra) <= int(float64(len(ours))*(1-proseAgreement)) &&
		len(missing) <= int(float64(len(theirs))*(1-proseAgreement))
	if !p.SameProse {
		p.OnlyOurs, p.OnlyTheir = extra, missing
	}

	extra, missing = difference(allSymbols(formulas), spellOperators(allSymbols(ref.Formulas), s.Text))
	p.SameMath = len(extra) == 0 && len(missing) == 0
	p.OnlyOurs = append(p.OnlyOurs, extra...)
	p.OnlyTheir = append(p.OnlyTheir, missing...)
	return p
}

// spellOperators replaces commands by their letters if the text has an operator
// with that name. LaTeXML writes \dist where Saline has \operatorname{dist}.
func spellOperators(symbols []string, text string) []string {
	var out []string
	for _, symbol := range symbols {
		name := strings.TrimPrefix(symbol, `\`)
		switch {
		case name != symbol && strings.Contains(text, `\operatorname{`+name+`}`):
			out = append(out, strings.Split(name, "")...)
		case name != symbol && strings.Contains(text, `\operatorname*{`+name+`}`):
			out = append(append(out, "*"), strings.Split(name, "")...)
		default:
			out = append(out, symbol)
		}
	}
	return out
}

func allSymbols(formulas []string) []string {
	var out []string
	for _, f := range formulas {
		out = append(out, symbols(f)...)
	}
	return out
}

var word = regexp.MustCompile(`\p{L}{4,}`)

func words(prose string) []string { return word.FindAllString(strings.ToLower(prose), -1) }

// difference returns the items left on each side after removing those in
// common, counting repeats.
func difference(a, b []string) (onlyA, onlyB []string) {
	count := map[string]int{}
	for _, x := range b {
		count[x]++
	}
	for _, x := range a {
		if count[x] > 0 {
			count[x]--
		} else {
			onlyA = append(onlyA, x)
		}
	}
	for _, x := range b {
		if count[x] > 0 {
			count[x]--
			onlyB = append(onlyB, x)
		}
	}
	return onlyA, onlyB
}
