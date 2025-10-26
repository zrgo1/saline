// Package eval compares extracted statements with arXiv's HTML version of the
// same paper, which LaTeXML makes independently from the same source.
package eval

import (
	"io"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

// Reference is a theorem-like block in LaTeXML's output.
type Reference struct {
	Environment string
	Heading     string
	Prose       string   // Text outside formulas, references and citations.
	Formulas    []string // TeX source of each formula, with macros expanded.
}

// ParseReference returns the theorem-like blocks in document order.
func ParseReference(r io.Reader) ([]Reference, error) {
	root, err := html.Parse(r)
	if err != nil {
		return nil, err
	}
	var blocks []*Reference
	var visit func(n *html.Node, block *Reference, heading bool)
	visit = func(n *html.Node, block *Reference, heading bool) {
		if n.Type == html.TextNode && block != nil {
			if heading {
				block.Heading += n.Data
			} else {
				block.Prose += n.Data
			}
		}
		if n.Type == html.ElementNode {
			classes := strings.Fields(attr(n, "class"))
			if slices.Contains(classes, "ltx_theorem") {
				block, heading = &Reference{}, false
				for _, class := range classes {
					if env, ok := strings.CutPrefix(class, "ltx_theorem_"); ok {
						block.Environment = env
						break
					}
				}
				blocks = append(blocks, block)
			}
			switch {
			case n.Data == "math":
				if block != nil && !heading {
					block.Formulas = append(block.Formulas, attr(n, "alttext"))
					block.Prose += " "
				}
				return
			case slices.Contains(classes, "ltx_ref"), slices.Contains(classes, "ltx_cite"), slices.Contains(classes, "ltx_ERROR"):
				return
			case slices.Contains(classes, "ltx_title_theorem"):
				heading = true
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child, block, heading)
		}
	}
	visit(root, nil, false)

	out := make([]Reference, len(blocks))
	for i, block := range blocks {
		out[i] = *block
		out[i].Heading = strings.Join(strings.Fields(block.Heading), " ")
	}
	return out, nil
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}
