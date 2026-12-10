package source

import (
	"fmt"
	"regexp"
	"strings"

	"saline/internal/latex"
)

// Restrict detection to the preamble region, even for very large source files.
const rootScanLimit = 1 << 20

var (
	documentClass = regexp.MustCompile(`\\documentclass\s*(\[[^]]*\]\s*)?\{([^{}\s]+)\}`)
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
	class := documentClass.FindSubmatchIndex(text)
	if class == nil || string(text[class[4]:class[5]]) == "subfiles" {
		return false // A subfile is part of another document.
	}
	return beginDocument.Match(text[class[1]:])
}

// Root returns the root document. Without declared roots, a single candidate at the
// top level wins, since folders tend to hold old versions and templates. It returns an
// error if that leaves none or more than one.
func (r Result) Root() (string, error) {
	roots := r.DeclaredRoots
	if len(roots) == 0 {
		roots = r.RootCandidates
		var top []string
		for _, root := range roots {
			if !strings.Contains(root, "/") {
				top = append(top, root)
			}
		}
		if len(top) == 1 {
			roots = top
		}
	}
	switch len(roots) {
	case 0:
		return "", fmt.Errorf("no root document found")
	case 1:
		return roots[0], nil
	}
	return "", fmt.Errorf("more than one root document: %q", roots)
}
