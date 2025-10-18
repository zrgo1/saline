package main

import (
	"encoding/json"
	"fmt"
	"os"

	"saline/internal/latex"
	"saline/internal/source"
)

const usage = `usage:
  saline inspect <file>
  saline flatten <file> [root]`

func main() {
	args := os.Args[1:]
	var err error
	switch {
	case len(args) == 2 && args[0] == "inspect":
		err = inspect(args[1])
	case len(args) == 2 && args[0] == "flatten":
		err = flatten(args[1], "")
	case len(args) == 3 && args[0] == "flatten":
		err = flatten(args[1], args[2])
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

// flatten prints the paper as one LaTeX text, and includes it could not
// follow to standard error.
func flatten(path, root string) error {
	bundle, err := load(path)
	if err != nil {
		return err
	}
	if root == "" {
		if root, err = bundle.Root(); err != nil {
			return err
		}
	}
	doc, err := latex.Flatten(bundle.Contents, root)
	if err != nil {
		return err
	}
	for _, problem := range doc.Problems {
		fmt.Fprintln(os.Stderr, problem)
	}
	_, err = os.Stdout.WriteString(doc.Text)
	return err
}

func load(path string) (source.Bundle, error) {
	file, err := os.Open(path)
	if err != nil {
		return source.Bundle{}, err
	}
	defer file.Close()
	return source.Load(file)
}
