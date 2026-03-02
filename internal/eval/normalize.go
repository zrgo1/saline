package eval

import (
	"strings"

	"saline/internal/latex"
)

var displayMath = set("equation", "align", "alignat", "flalign", "gather", "multline", "eqnarray", "displaymath", "math")

// split separates LaTeX text into prose and formulas. Commands and the
// arguments that name things, such as labels, are left out of the prose.
func split(text string) (prose string, formulas []string) {
	var out, formula strings.Builder
	closer := "" // What ends the current formula, if any.
	depth, opened := 0, 0
	skip := 0
	flush := func() {
		formulas = append(formulas, formula.String())
		formula.Reset()
		closer = ""
		out.WriteByte(' ')
	}
	for tok := range latex.Tokenize(text) {
		if tok = after(tok, skip); tok.Raw == "" {
			continue
		}
		end := tok.Offset + len(tok.Raw)
		inMath := closer != ""
		switch tok.Kind {
		case latex.OpenBrace:
			depth++
		case latex.CloseBrace:
			depth--
		case latex.ControlSymbol:
			switch {
			case !inMath && tok.Raw == `\(`:
				closer = `\)`
				continue
			case !inMath && tok.Raw == `\[`:
				closer = `\]`
				continue
			case inMath && tok.Raw == closer:
				flush()
				continue
			}
		case latex.ControlWord:
			if tok.Raw == `\begin` || tok.Raw == `\end` {
				r := latex.NewArgReader(text, end)
				arg, err := r.Required()
				if err != nil {
					break
				}
				name := tok.Raw + arg.Body
				if !inMath && tok.Raw == `\begin` && displayMath[strings.TrimSuffix(arg.Body, "*")] {
					closer, skip = `\end`+arg.Body, r.Offset()
					continue
				}
				if inMath && name == closer {
					skip = r.Offset()
					flush()
					continue
				}
			}
		case latex.Text:
			// Dollar signs are ordinary characters to the tokenizer.
			for i := 0; i < len(tok.Raw); i++ {
				c := tok.Raw[i]
				switch {
				case c != '$':
					if closer != "" {
						formula.WriteByte(c)
					} else {
						out.WriteByte(c)
					}
				case closer == "":
					closer, opened = "$", depth
					if i+1 < len(tok.Raw) && tok.Raw[i+1] == '$' {
						closer = "$$"
						i++
					}
				case strings.HasPrefix(tok.Raw[i:], closer) && depth == opened:
					i += len(closer) - 1
					flush()
				}
			}
			continue
		}
		if inMath {
			formula.WriteString(tok.Raw)
			continue
		}
		switch tok.Kind {
		case latex.Newline:
			out.WriteByte(' ')
		case latex.ControlWord:
			out.WriteByte(' ')
			skip = skipArguments(text, end, tok.Raw)
		case latex.ControlSymbol:
			// An accent joins the letters around it. Others separate words.
			if !strings.ContainsAny(tok.Raw[1:], "\"'`^~=.-") {
				out.WriteByte(' ')
			}
		}
	}
	if closer != "" {
		flush()
	}
	return out.String(), formulas
}

// after returns the part of a token from an offset on. An argument in brackets
// can end in the middle of a text token.
func after(tok latex.Token, offset int) latex.Token {
	if n := min(max(offset-tok.Offset, 0), len(tok.Raw)); n > 0 {
		tok.Raw = tok.Raw[n:]
		tok.Offset += n
	}
	return tok
}

// skipArguments returns the offset after arguments that are not content.
func skipArguments(text string, i int, command string) int {
	switch command {
	case `\label`, `\tag`, `\ref`, `\eqref`, `\cref`, `\Cref`, `\autoref`, `\cite`, `\citet`, `\citep`, `\citealt`,
		`\color`, `\textcolor`, `\hspace`, `\vspace`, `\begin`, `\end`, `\hyperref`, `\setlength`, `\setcounter`, `\item`:
	default:
		return i
	}
	start := i
	if strings.HasPrefix(text[start:], "*") {
		start++
	}
	r := latex.NewArgReader(text, start)
	r.Optional()
	r.Optional()
	if command == `\item` {
		return r.Offset()
	}
	arg, err := r.Required()
	if err != nil {
		return i
	}
	if command == `\begin` {
		r.Optional()
		switch strings.TrimSuffix(arg.Body, "*") {
		case "array", "tabular", "subarray", "alignedat", "alignat", "minipage":
			r.Required()
		}
	}
	return r.Offset()
}

// styling has math commands that change how a formula looks but not what it
// says. LaTeXML and authors use them differently.
var styling = set(`\displaystyle`, `\textstyle`, `\scriptstyle`, `\left`, `\right`, `\middle`,
	`\big`, `\Big`, `\bigg`, `\Bigg`, `\bigl`, `\Bigl`, `\biggl`, `\Biggl`, `\bigr`, `\Bigr`, `\biggr`, `\Biggr`,
	`\bigm`, `\Bigm`, `\biggm`, `\Biggm`,
	`\mathopen`, `\mathclose`, `\mathbin`, `\mathrel`, `\mathord`, `\mathop`, `\operatorname`,
	`\quad`, `\qquad`, `\enspace`, `\limits`, `\nolimits`, `\nonumber`, `\notag`, `\allowbreak`, `\hfill`, `\penalty`,
	`\hbox`, `\mbox`, `\text`, `\textnormal`, `\textrm`, `\mathrm`, `\mathit`, `\textit`, `\textsc`, `\emph`, `\rm`,
	`\substack`, `\begin`, `\end`, `\label`, `\tag`, `\color`, `\textcolor`, `\hspace`,
	`\ensuremath`, `\,`, `\;`, `\:`, `\!`, `\ `, "\\\n", "\\\r", `\>`, `\/`, `\\`)

var aliases = map[string]string{
	`\lbrace`: `\{`, `\rbrace`: `\}`, `\lbrack`: `[`, `\rbrack`: `]`,
	`\leq`: `\le`, `\geq`: `\ge`, `\neq`: `\ne`, `\to`: `\rightarrow`, `\gets`: `\leftarrow`,
	`\dots`: `\ldots`, `\dotsc`: `\ldots`, `\dotsb`: `\cdots`, `\land`: `\wedge`, `\lor`: `\vee`, `\lnot`: `\neg`,
	`\lvert`: `|`, `\rvert`: `|`, `\vert`: `|`, `\mid`: `|`,
	`\lVert`: `\|`, `\rVert`: `\|`, `\Vert`: `\|`,
	`\boldsymbol`: `\bm`, `\colon`: `:`, `\ast`: `*`,
}

// symbols returns the meaningful tokens of a formula.
func symbols(formula string) []string {
	var out []string
	skip := 0
	for tok := range latex.Tokenize(formula) {
		if tok = after(tok, skip); tok.Raw == "" {
			continue
		}
		switch tok.Kind {
		case latex.Text:
			for _, c := range tok.Raw {
				if !strings.ContainsRune(" \t&~$", c) {
					out = append(out, string(c))
				}
			}
		case latex.ControlWord, latex.ControlSymbol:
			skip = skipArguments(formula, tok.Offset+len(tok.Raw), tok.Raw)
			if tok.Raw == `\prime` {
				// Authors write x' and LaTeXML writes x^{\prime}.
				if n := len(out); n > 0 && out[n-1] == "^" {
					out = out[:n-1]
				}
				out = append(out, "'")
			} else if alias, ok := aliases[tok.Raw]; ok {
				out = append(out, alias)
			} else if !styling[tok.Raw] {
				out = append(out, tok.Raw)
			}
		}
	}
	return out
}

func set(items ...string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, item := range items {
		m[item] = true
	}
	return m
}
