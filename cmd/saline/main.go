package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"saline/internal/corpus"
	"saline/internal/embed"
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
  saline embed             add vectors to statements that have none
  saline search <query>
  saline serve [address]   HTTP API and MCP, by default on 127.0.0.1:8080
  saline mcp               MCP over standard input and output

The last five use the database at SALINE_DATABASE_URL, by default the one in
compose.yaml, and an embedding server at SALINE_EMBED_URL, by default
` + embed.DefaultURL + `. Without that server, search uses keywords only.`

func main() {
	args := os.Args[1:]
	arg := func(i int) string {
		if i < len(args) {
			return args[i]
		}
		return ""
	}
	var err error
	switch command, n := arg(0), len(args)-1; {
	case command == "inspect" && n == 1:
		err = inspect(args[1])
	case command == "flatten" && (n == 1 || n == 2):
		err = flatten(args[1], arg(2))
	case command == "extract" && (n == 1 || n == 2):
		err = extract(args[1], arg(2))
	case command == "index" && n == 1:
		err = index(args[1])
	case command == "embed" && n == 0:
		err = embedAll()
	case command == "search" && n == 1:
		err = search(args[1])
	case command == "serve" && n <= 1:
		err = serve(arg(1))
	case command == "mcp" && n == 0:
		err = serveMCP()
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
	extracted := statement.Extract(doc, bundle.Contents)
	report(extracted.Problems)
	out := json.NewEncoder(os.Stdout)
	out.SetEscapeHTML(false)
	out.SetIndent("", "  ")
	return out.Encode(extracted.Statements)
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

// index extracts and stores every paper in a manifest. A paper that cannot be
// read is reported and skipped.
func index(manifest string) error {
	papers, err := corpus.ReadManifest(manifest)
	if err != nil {
		return err
	}
	ctx := context.Background()
	db, err := store.OpenDefault(ctx)
	if err != nil {
		return err
	}
	defer db.Close()

	indexed, total := 0, 0
	for _, paper := range papers {
		extracted, err := paper.Extract()
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: skipped: %v\n", paper.Name(), err)
			continue
		}
		if err := db.PutPaper(ctx, paper, extracted); err != nil {
			return fmt.Errorf("%s: %w", paper.Name(), err)
		}
		indexed++
		total += len(extracted.Statements)
	}
	fmt.Printf("indexed %d of %d papers, %d statements\n", indexed, len(papers), total)
	return nil
}

// embedAll can be stopped and started again. It continues where it was.
func embedAll() error {
	ctx := context.Background()
	db, err := store.OpenDefault(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	client := embed.Default()
	for done := 0; ; {
		statements, err := db.Unembedded(ctx, 64)
		if err != nil {
			return err
		}
		if len(statements) == 0 {
			fmt.Printf("embedded %d statements\n", done)
			return nil
		}
		texts := make([]string, len(statements))
		for i, s := range statements {
			texts[i] = embed.Document(s.PaperTitle, s.Name, s.Title, s.Expanded)
		}
		vectors, err := client.Documents(ctx, texts)
		if err != nil {
			return err
		}
		if err := db.PutEmbeddings(ctx, statements, vectors); err != nil {
			return err
		}
		if done += len(statements); done%1024 == 0 {
			fmt.Fprintln(os.Stderr, "embedded", done)
		}
	}
}

func search(query string) error {
	ctx := context.Background()
	db, err := store.OpenDefault(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	vector, err := embed.Default().Query(ctx, query)
	if err != nil {
		fmt.Fprintln(os.Stderr, "searching by keywords only:", err)
	}
	results, err := db.Search(ctx, store.Query{Text: query, Vector: vector, Limit: 10})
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
