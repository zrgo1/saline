package statement

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"saline/internal/latex"
)

// skipped lists commands whose names, and whose given number of required
// arguments, say nothing about the content.
var skipped = map[string]int{
	`\label`: 1, `\ref`: 1, `\eqref`: 1, `\cref`: 1, `\Cref`: 1, `\autoref`: 1,
	`\cite`: 1, `\citet`: 1, `\citep`: 1, `\begin`: 1, `\end`: 1,
	`\color`: 1, `\textcolor`: 1, `\hspace`: 1, `\vspace`: 1,
	`\left`: 0, `\right`: 0, `\big`: 0, `\Big`: 0, `\bigg`: 0, `\Bigg`: 0,
	`\bigl`: 0, `\bigr`: 0, `\Bigl`: 0, `\Bigr`: 0,
	`\text`: 0, `\textbf`: 0, `\textit`: 0, `\textsc`: 0, `\textsf`: 0, `\texttt`: 0, `\textrm`: 0, `\textnormal`: 0,
	`\emph`: 0, `\mathrm`: 0, `\mathbf`: 0, `\mathbb`: 0, `\mathcal`: 0, `\mathsf`: 0, `\mathit`: 0, `\mathfrak`: 0,
	`\boldsymbol`: 0, `\bm`: 0, `\operatorname`: 0, `\ensuremath`: 0, `\mbox`: 0,
	// Pseudocode. Words such as "if" and "return" carry little meaning, and
	// "state" is misleading.
	`\State`: 0, `\Statex`: 0, `\STATE`: 0, `\STATEx`: 0, `\If`: 0, `\IF`: 0, `\ElsIf`: 0, `\ELSIF`: 0, `\Else`: 0, `\ELSE`: 0,
	`\EndIf`: 0, `\ENDIF`: 0, `\For`: 0, `\FOR`: 0, `\ForAll`: 0, `\FORALL`: 0, `\EndFor`: 0, `\ENDFOR`: 0,
	`\While`: 0, `\WHILE`: 0, `\EndWhile`: 0, `\ENDWHILE`: 0, `\Return`: 0, `\RETURN`: 0, `\Comment`: 0, `\COMMENT`: 0,
	`\Require`: 0, `\REQUIRE`: 0, `\Ensure`: 0, `\ENSURE`: 0, `\Procedure`: 0, `\EndProcedure`: 0, `\Function`: 0, `\EndFunction`: 0,
	`\Call`: 0, `\uIf`: 0, `\eIf`: 0, `\ForEach`: 0, `\KwIn`: 0, `\KwOut`: 0, `\KwData`: 0, `\KwResult`: 0, `\KwTo`: 0,
	`\tcp`: 0, `\tcc`: 0, `\DontPrintSemicolon`: 0, `\LinesNumbered`: 0, `\SetAlgoLined`: 0,
	`\SetKwInOut`: 2, `\SetKwInput`: 2, `\SetKwFunction`: 2, `\SetKw`: 2, `\algrenewcommand`: 2,
	`\caption`: 0, `\centering`: 0, `\small`: 0, `\footnotesize`: 0,

	`\displaystyle`: 0, `\quad`: 0, `\qquad`: 0, `\item`: 0, `\nonumber`: 0, `\noindent`: 0,
}

// PlainText turns LaTeX into words for a search index. Symbols keep their
// command names, so $\lambda$ becomes lambda. Accents are removed. Queries
// must go through the same function.
func PlainText(text string) string {
	var out strings.Builder
	var tight []bool // For each open brace, whether it holds an accented letter.
	accent := false  // The previous token was an accent.
	skip := 0
	for tok := range latex.Tokenize(text) {
		if n := min(max(skip-tok.Offset, 0), len(tok.Raw)); n > 0 {
			tok.Raw = tok.Raw[n:]
			tok.Offset += n
		}
		if tok.Raw == "" {
			continue
		}
		wasAccent := accent
		accent = false
		switch tok.Kind {
		case latex.Text:
			out.WriteString(strings.Map(func(r rune) rune {
				switch r {
				case '$':
					return -1 // Joins $k$-means.
				case '_', '^', '&', '~':
					return ' '
				}
				return r
			}, tok.Raw))
		case latex.Newline:
			out.WriteByte(' ')
		case latex.OpenBrace:
			tight = append(tight, wasAccent)
		case latex.CloseBrace:
			if n := len(tight); n > 0 {
				if !tight[n-1] {
					out.WriteByte(' ')
				}
				tight = tight[:n-1]
			}
		case latex.ControlSymbol:
			if strings.Contains("\"'`^~=.", tok.Raw[1:]) {
				accent = true
				if n := len(tight); n > 0 {
					tight[n-1] = true // As in {\"o}.
				}
			} else if tok.Raw != `\-` {
				out.WriteByte(' ')
			}
		case latex.ControlWord:
			switch tok.Raw {
			case `\H`, `\c`, `\v`, `\u`, `\k`, `\r`:
				accent = true
				continue
			}
			out.WriteByte(' ')
			required, ok := skipped[tok.Raw]
			if !ok {
				out.WriteString(tok.Raw[1:])
				out.WriteByte(' ')
				continue
			}
			end := tok.Offset + len(tok.Raw)
			r := latex.NewArgReader(text, end)
			if required > 0 || tok.Raw == `\item` {
				if strings.HasPrefix(text[end:], "*") {
					r = latex.NewArgReader(text, end+1)
				}
				r.Optional()
				r.Optional()
			}
			for range required {
				r.Required()
			}
			if tok.Raw == `\begin` {
				r.Optional()
			}
			skip = r.Offset()
		}
	}

	// Split accented letters into letter and mark, and drop the marks.
	plain := strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return r
	}, norm.NFD.String(out.String()))
	return strings.Join(strings.Fields(plain), " ")
}
