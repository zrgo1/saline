// Command eval measures statement extraction on a pinned set of papers.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"saline/internal/corpus"
	"saline/internal/eval"
	"saline/internal/latex"
)

const (
	usage = `usage:
  eval fetch <manifest>
  eval run [-v] <manifest>`

	requestDelay = 4 * time.Second // arXiv asks for at least three.
	maxDownload  = 256 << 20
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	flags := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	verbose := flags.Bool("v", false, "list every difference")
	flags.Parse(os.Args[2:])

	papers, err := corpus.ReadManifest(flags.Arg(0))
	if err == nil {
		switch os.Args[1] {
		case "fetch":
			err = fetch(papers)
		case "run":
			err = run(papers, *verbose)
		default:
			err = errors.New(usage)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "eval:", err)
		os.Exit(1)
	}
}

// fetch downloads the files that are not already in the data directory, one
// at a time. A file that no longer matches the manifest is an error.
func fetch(papers []corpus.Paper) error {
	if err := os.MkdirAll(corpus.DataDir, 0o755); err != nil {
		return err
	}
	for _, p := range papers {
		for _, f := range []struct{ url, name, sum string }{
			{p.SourceURL, p.SourceFile(), p.SHA256},
			{p.HTMLURL, p.HTMLFile(), p.HTMLSHA256},
		} {
			if _, err := os.Stat(f.name); err == nil {
				continue
			}
			time.Sleep(requestDelay)
			data, err := download(f.url)
			if err != nil {
				return fmt.Errorf("%s: %w", f.url, err)
			}
			if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != f.sum {
				return fmt.Errorf("%s: checksum does not match the manifest", f.url)
			}
			if err := os.WriteFile(f.name, data, 0o644); err != nil {
				return err
			}
			fmt.Println("fetched", f.name)
		}
	}
	return nil
}

func download(url string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "saline-eval/0.1 (small research evaluation)")
	client := http.Client{Timeout: 2 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New(resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxDownload))
}

type totals struct{ reference, found, matched, prose, math int }

func (t totals) String() string {
	return fmt.Sprintf("| %d | %d | %d | %d | %d |", t.reference, t.found, t.matched, t.prose, t.math)
}

func run(papers []corpus.Paper, verbose bool) error {
	fmt.Println("| Paper | LaTeXML | Saline | Matched | Same prose | Same math |")
	fmt.Println("|---|---:|---:|---:|---:|---:|")
	var all totals
	failed := 0
	for _, p := range papers {
		references, err := reference(p)
		if err != nil {
			return err // Without a reference the result would be misleading.
		}
		statements, problems, err := p.Statements()
		c := eval.Compare(statements, references)
		t := totals{reference: len(references), found: len(statements), matched: len(c.Pairs)}
		for _, pair := range c.Pairs {
			if pair.SameProse {
				t.prose++
			}
			if pair.SameMath {
				t.math++
			}
		}
		fmt.Printf("| %s %s\n", p.Name(), t)
		all = totals{all.reference + t.reference, all.found + t.found, all.matched + t.matched, all.prose + t.prose, all.math + t.math}
		if err != nil {
			failed++
			fmt.Fprintf(os.Stderr, "%s: failed: %v\n", p.Name(), err)
		}
		if verbose {
			explain(p, c, problems)
		}
	}
	fmt.Printf("| **Total** %s\n\n", all)
	fmt.Printf("Papers: %d, failed: %d\n", len(papers), failed)
	return nil
}

func reference(p corpus.Paper) ([]eval.Reference, error) {
	f, err := os.Open(p.HTMLFile())
	if err != nil {
		return nil, fmt.Errorf("%w (run eval fetch first)", err)
	}
	defer f.Close()
	return eval.ParseReference(f)
}

func explain(p corpus.Paper, c eval.Comparison, problems []latex.Problem) {
	for _, problem := range problems {
		fmt.Fprintf(os.Stderr, "%s: problem: %s\n", p.Name(), problem)
	}
	for _, r := range c.Missing {
		fmt.Fprintf(os.Stderr, "%s: missing: %s %q\n", p.Name(), r.Environment, r.Heading)
	}
	for _, s := range c.Extra {
		fmt.Fprintf(os.Stderr, "%s: extra: %s at %s:%d\n", p.Name(), s.Environment, s.Path, s.Line)
	}
	for _, pair := range c.Pairs {
		if !pair.SameProse || !pair.SameMath {
			s := pair.Statement
			fmt.Fprintf(os.Stderr, "%s: differs: %s at %s:%d prose=%v math=%v ours %.12q theirs %.12q\n", p.Name(),
				s.Environment, s.Path, s.Line, pair.SameProse, pair.SameMath, first(pair.OnlyOurs), first(pair.OnlyTheir))
		}
	}
}

func first(items []string) []string { return items[:min(len(items), 12)] }
