package main

import (
	"encoding/json"
	"fmt"
	"os"

	"saline/internal/latex"
	"saline/internal/source"
	"saline/internal/statement"
)

const usage = `usage:
  saline inspect <file>
  saline flatten <file> [root]
  saline extract <file> [root]`

func main() {
	args := os.Args[1:]
	var root string
	if len(args) == 3 && args[0] != "inspect" {
		root = args[2]
	} else if len(args) != 2 {
		args = []string{"", ""}
	}
	var err error
	switch args[0] {
	case "inspect":
		err = inspect(args[1])
	case "flatten":
		err = flatten(args[1], root)
	case "extract":
		err = extract(args[1], root)
	default:
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "saline:", err)
		os.Exit(1)
	}
}

func inspect(path string) error {
	bundle, err := load(path)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(bundle.Result)
}

// flatten prints the paper as one LaTeX text.
func flatten(path, root string) error {
	_, doc, err := read(path, root)
	if err != nil {
		return err
	}
	_, err = os.Stdout.WriteString(doc.Text)
	return err
}

// extract prints the paper's theorem-like statements.
func extract(path, root string) error {
	bundle, doc, err := read(path, root)
	if err != nil {
		return err
	}
	statements, problems := statement.Extract(doc, bundle.Contents)
	report(problems)
	out := json.NewEncoder(os.Stdout)
	out.SetEscapeHTML(false)
	out.SetIndent("", "  ")
	return out.Encode(statements)
}

// read loads and flattens a paper. An empty root means the bundle's only one.
func read(path, root string) (source.Bundle, *latex.Document, error) {
	bundle, err := load(path)
	if err != nil {
		return bundle, nil, err
	}
	if root == "" {
		if root, err = bundle.Root(); err != nil {
			return bundle, nil, err
		}
	}
	doc, err := latex.Flatten(bundle.Contents, root)
	if err != nil {
		return bundle, nil, err
	}
	report(doc.Problems)
	return bundle, doc, nil
}

func report(problems []latex.Problem) {
	for _, problem := range problems {
		fmt.Fprintln(os.Stderr, problem)
	}
}

func load(path string) (source.Bundle, error) {
	file, err := os.Open(path)
	if err != nil {
		return source.Bundle{}, err
	}
	defer file.Close()
	return source.Load(file)
}
