package source

import (
	"regexp"

	"saline/internal/latex"
)

// Restrict detection to the preamble region, even for very large source files.
const rootScanLimit = 1 << 20

var (
	documentClass = regexp.MustCompile(`\\documentclass\s*(\[[^]]*\]\s*)?\{[^{}\s]+\}`)
	beginDocument = regexp.MustCompile(`\\begin\s*\{document\}`)
)

// isRootCandidate checks for a literal class declaration followed by the
// document environment. It does not evaluate macros or conditionals.
func isRootCandidate(prefix []byte) bool {
	text := make([]byte, 0, len(prefix))
	for tok := range latex.Tokenize(string(prefix)) {
		switch tok.Kind {
		case latex.Comment:
			// The following newline is a separate token.
			continue
		case latex.ControlSymbol:
			// Mask escaped syntax without turning it into whitespace.
			text = append(text, '!')
		default:
			text = append(text, tok.Raw...)
		}
	}
	class := documentClass.FindIndex(text)
	return class != nil && beginDocument.Match(text[class[1]:])
}
