package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"saline/internal/corpus"
	"saline/internal/latex"
	"saline/internal/source"
	"saline/internal/statement"
	"saline/internal/store"
)

const usage = `usage:
  saline inspect <file>
  saline flatten <file> [root]
  saline extract <file> [root]
  saline index <manifest>
  saline search <query>

index and search use the database at SALINE_DATABASE_URL, by default the one
in compose.yaml.`

const defaultDatabaseURL = "postgres://saline:saline@localhost:5433/saline"

func main() {
	args := os.Args[1:]
	var root string
	if len(args) == 3 && (args[0] == "flatten" || args[0] == "extract") {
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
	case "index":
		err = index(args[1])
	case "search":
		err = search(args[1])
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

func openStore(ctx context.Context) (*store.Store, error) {
	url := os.Getenv("SALINE_DATABASE_URL")
	if url == "" {
		url = defaultDatabaseURL
	}
	return store.Open(ctx, url)
}

// index extracts and stores every paper in a manifest. A paper that cannot be
// read is reported and skipped.
func index(manifest string) error {
	papers, err := corpus.ReadManifest(manifest)
	if err != nil {
		return err
	}
	ctx := context.Background()
	db, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer db.Close()

	indexed, total := 0, 0
	for _, paper := range papers {
		statements, _, err := paper.Statements()
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: skipped: %v\n", paper.Name(), err)
			continue
		}
		if err := db.PutPaper(ctx, paper, statements); err != nil {
			return fmt.Errorf("%s: %w", paper.Name(), err)
		}
		indexed++
		total += len(statements)
	}
	fmt.Printf("indexed %d of %d papers, %d statements\n", indexed, len(papers), total)
	return nil
}

func search(query string) error {
	ctx := context.Background()
	db, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	results, err := db.Search(ctx, query, 10)
	if err != nil {
		return err
	}
	if len(results) == 0 {
		fmt.Println("no matches")
	}
	for i, r := range results {
		heading := r.Name
		if r.Title != "" {
			heading += " (" + r.Title + ")"
		}
		fmt.Printf("%d. %s\n   %s, %s:%d\n   %s\n   %s\n\n", i+1, heading, r.PaperTitle, r.Path, r.Line, r.AbstractURL, preview(r.Expanded))
	}
	return nil
}

// preview shortens a statement to one line.
func preview(text string) string {
	const limit = 240
	line := []rune(strings.Join(strings.Fields(text), " "))
	if len(line) > limit {
		return string(line[:limit]) + "..."
	}
	return string(line)
}
