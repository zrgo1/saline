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

// ParseReference returns the theorem-like blocks and the algorithm boxes, each
// in document order. For an algorithm, Prose and Formulas cover the caption
// only, because LaTeXML does not read every pseudocode package.
func ParseReference(r io.Reader) (theorems, algorithms []Reference, err error) {
	root, err := html.Parse(r)
	if err != nil {
		return nil, nil, err
	}
	var blocks, boxes []*Reference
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
			if slices.Contains(classes, "ltx_float_algorithm") || slices.Contains(classes, "ltx_algorithm") {
				boxes = append(boxes, algorithm(n))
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

	return tidy(blocks), tidy(boxes), nil
}

func tidy(blocks []*Reference) []Reference {
	out := make([]Reference, len(blocks))
	for i, block := range blocks {
		out[i] = *block
		out[i].Heading = strings.Join(strings.Fields(block.Heading), " ")
	}
	return out
}

// algorithm reads the caption of an algorithm box.
func algorithm(box *html.Node) *Reference {
	ref := &Reference{Environment: "algorithm"}
	var visit func(n *html.Node, caption bool)
	visit = func(n *html.Node, caption bool) {
		if n.Type == html.TextNode && caption {
			ref.Prose += n.Data
		}
		classes := strings.Fields(attr(n, "class"))
		switch {
		case n.Data == "math" && caption:
			ref.Formulas = append(ref.Formulas, attr(n, "alttext"))
			ref.Prose += " "
			return
		case slices.Contains(classes, "ltx_tag"), slices.Contains(classes, "ltx_ref"), slices.Contains(classes, "ltx_cite"):
			return
		case slices.Contains(classes, "ltx_caption"):
			caption = true
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child, caption)
		}
	}
	visit(box, false)
	return ref
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}
