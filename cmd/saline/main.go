package main

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"os"
	"runtime"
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
  saline migrate           create the tables, or update them after an upgrade
  saline index <manifest>
  saline embed             add vectors to what has none
  saline search <query> [kind]   kind is statement, paragraph, or a name such as algorithm
  saline serve [address]   HTTP API and MCP, by default on 127.0.0.1:8080
  saline mcp               MCP over standard input and output

The last six use the database at SALINE_DATABASE_URL, by default the one in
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
	case command == "migrate" && n == 0:
		err = migrate()
	case command == "index" && n == 1:
		err = index(args[1])
	case command == "embed" && n == 0:
		err = embedAll()
	case command == "search" && (n == 1 || n == 2):
		err = search(args[1], arg(2))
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

// migrate is the only command that changes the tables.
func migrate() error {
	from, to, err := store.MigrateDefault(context.Background())
	if err != nil {
		return err
	}
	if from == to {
		fmt.Printf("the database is up to date, at version %d\n", to)
	} else {
		fmt.Printf("updated the database from version %d to %d\n", from, to)
	}
	return nil
}

// index extracts and stores every paper in a manifest. A paper that cannot be
// read is reported and skipped. After a database error, some papers further down
// the list may already be stored. Running it again is safe.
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

	indexPaper := func(paper corpus.Paper) outcome {
		extracted, err := paper.Extract()
		if err != nil {
			return outcome{paper: paper, skipped: err}
		}
		return outcome{paper: paper, statements: len(extracted.Statements), paragraphs: len(extracted.Paragraphs), err: db.PutPaper(ctx, paper, extracted)}
	}
	indexed, statements, paragraphs := 0, 0, 0
	for done := range inOrder(papers, indexPaper) {
		if done.err != nil {
			return fmt.Errorf("%s: %w", done.paper.Name(), done.err)
		}
		if done.skipped != nil {
			fmt.Fprintf(os.Stderr, "%s: skipped: %v\n", done.paper.Name(), done.skipped)
			continue
		}
		indexed++
		statements += done.statements
		paragraphs += done.paragraphs
	}
	if err := db.Vacuum(ctx); err != nil {
		return err
	}
	fmt.Printf("indexed %d of %d papers, %d statements, %d paragraphs\n", indexed, len(papers), statements, paragraphs)
	return nil
}

// outcome is what indexing a paper came to.
type outcome struct {
	paper      corpus.Paper
	statements int
	paragraphs int
	skipped    error // The paper cannot be read.
	err        error // The database failed.
}

// maxPapers limits how many papers are in memory at once. Each may be 64 MB.
const maxPapers = 8

// inOrder calls f for several items at a time and yields the results in the
// order of the items.
func inOrder[T, R any](items []T, f func(T) R) iter.Seq[R] {
	return func(yield func(R) bool) {
		var running []chan R
		for len(items) > 0 || len(running) > 0 {
			for len(items) > 0 && len(running) < min(maxPapers, runtime.GOMAXPROCS(0)) {
				item, result := items[0], make(chan R, 1)
				go func() { result <- f(item) }()
				items, running = items[1:], append(running, result)
			}
			if !yield(<-running[0]) {
				return
			}
			running = running[1:]
		}
	}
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
			fmt.Printf("embedded %d statements and paragraphs\n", done)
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

func search(query, kind string) error {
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
	results, err := db.Search(ctx, store.Query{Text: query, Vector: vector, Kind: kind, Limit: 10})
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

// preview shortens a text to one line.
func preview(text string) string {
	const limit = 240
	line := []rune(strings.Join(strings.Fields(text), " "))
	if len(line) > limit {
		return string(line[:limit]) + "..."
	}
	return string(line)
}
