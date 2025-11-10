package statement

import (
	"slices"
	"strings"

	"saline/internal/latex"
)

var referenceCommands = map[string]bool{
	`\ref`: true, `\eqref`: true, `\cref`: true, `\Cref`: true, `\autoref`: true, `\nameref`: true, `\vref`: true,
}

// References returns the labels that a statement refers to, in order and
// without repeats. Labels that the statement itself defines are left out.
func References(text string) []string {
	var labels, own []string
	for cmd := range latex.Commands(text) {
		if !referenceCommands[cmd.Name] && cmd.Name != `\label` {
			continue
		}
		start := cmd.End
		if strings.HasPrefix(text[start:], "*") {
			start++
		}
		arg, err := latex.NewArgReader(text, start).Required()
		if err != nil {
			continue
		}
		if cmd.Name == `\label` {
			own = append(own, strings.TrimSpace(arg.Body))
			continue
		}
		for label := range strings.SplitSeq(arg.Body, ",") {
			label = strings.TrimSpace(label)
			if label != "" && !slices.Contains(labels, label) {
				labels = append(labels, label)
			}
		}
	}
	return slices.DeleteFunc(labels, func(label string) bool { return slices.Contains(own, label) })
}
