package source

import "regexp"

// Restrict detection to the preamble region, even for very large source files.
const rootScanLimit = 1 << 20

var (
	// Match paired backslashes and escaped percent signs before comments.
	// This keeps \\% a comment start while \% is a literal percent sign.
	ignoredTeX    = regexp.MustCompile(`\\\\|\\%|%[^\r\n]*`)
	documentClass = regexp.MustCompile(`\\documentclass\s*(\[[^]]*\]\s*)?\{[^{}\s]+\}`)
	beginDocument = regexp.MustCompile(`\\begin\s*\{document\}`)
)

// isRootCandidate checks for a literal class declaration followed by the
// document environment. It does not evaluate macros or conditionals.
func isRootCandidate(prefix []byte) bool {
	text := ignoredTeX.ReplaceAll(prefix, []byte(" "))
	class := documentClass.FindIndex(text)
	return class != nil && beginDocument.Match(text[class[1]:])
}
