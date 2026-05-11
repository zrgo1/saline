// Command eval measures statement extraction on a pinned set of papers.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"time"

	"saline/internal/corpus"
	"saline/internal/embed"
	"saline/internal/eval"
	"saline/internal/latex"
	"saline/internal/statement"
	"saline/internal/store"
)

const (
	usage = `usage:
  eval fetch <manifest>
  eval run [-v] <manifest>
  eval search [-v] [-keywords] [-kind name] <queries>

search needs the papers to be indexed and embedded first. With -keywords it does
without embeddings. With -v it explains only the
development queries, so that the test queries stay unseen.`

	requestDelay = 8 * time.Second // arXiv asks for three, but throttled us at four.
	maxDownload  = 256 << 20
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	flags := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	verbose := flags.Bool("v", false, "list every difference")
	keywords := flags.Bool("keywords", false, "search by keywords only")
	kind := flags.String("kind", "", "return only this kind, such as algorithm or statement")
	flags.Parse(os.Args[2:])

	var err error
	switch os.Args[1] {
	case "fetch", "run":
		var papers []corpus.Paper
		if papers, err = corpus.ReadManifest(flags.Arg(0)); err != nil {
			break
		}
		if os.Args[1] == "fetch" {
			err = fetch(papers)
		} else {
			err = run(papers, *verbose)
		}
	case "search":
		err = search(flags.Arg(0), *kind, *verbose, *keywords)
	default:
		err = errors.New(usage)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "eval:", err)
		os.Exit(1)
	}
}

// fetch downloads the files that are not already in the data directory, one
// at a time. It reports files that fail and goes on to the next.
func fetch(papers []corpus.Paper) error {
	if err := os.MkdirAll(corpus.DataDir, 0o755); err != nil {
		return err
	}
	failed := 0
	for _, p := range papers {
		for _, f := range []struct{ url, name, sum string }{
			{p.SourceURL, p.SourceFile(), p.SHA256},
			{p.HTMLURL, p.HTMLFile(), p.HTMLSHA256},
		} {
			if f.url == "" {
				continue // Only evaluation papers have an HTML version.
			}
			if _, err := os.Stat(f.name); err == nil {
				continue
			}
			if err := fetchFile(f.url, f.name, f.sum); err != nil {
				failed++
				fmt.Fprintf(os.Stderr, "%s: %v\n", f.url, err)
				continue
			}
			fmt.Println("fetched", f.name)
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d files failed; run the command again to retry them", failed)
	}
	return nil
}

// fetchFile leaves no file behind unless it is complete and matches sum.
func fetchFile(url, name, sum string) error {
	time.Sleep(requestDelay)
	data, err := download(url)
	if err != nil {
		return err
	}
	if got := sha256.Sum256(data); hex.EncodeToString(got[:]) != sum {
		return errors.New("checksum does not match the manifest")
	}
	if err := os.WriteFile(name+".part", data, 0o644); err != nil {
		return err
	}
	return os.Rename(name+".part", name)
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

func (t totals) add(u totals) totals {
	return totals{t.reference + u.reference, t.found + u.found, t.matched + u.matched, t.prose + u.prose, t.math + u.math}
}

func count(c eval.Comparison) totals {
	t := totals{reference: len(c.Pairs) + len(c.Missing), found: len(c.Pairs) + len(c.Extra), matched: len(c.Pairs)}
	for _, pair := range c.Pairs {
		if pair.SameProse {
			t.prose++
		}
		if pair.SameMath {
			t.math++
		}
	}
	return t
}

func run(papers []corpus.Paper, verbose bool) error {
	fmt.Println("| Paper | LaTeXML | Saline | Matched | Same prose | Same math |")
	fmt.Println("|---|---:|---:|---:|---:|---:|")
	var all, boxes totals
	failed := 0
	for _, p := range papers {
		references, algorithms, err := reference(p)
		if err != nil {
			return err // Without a reference the result would be misleading.
		}
		extracted, err := p.Extract()
		var theorems, captions []statement.Statement
		for _, s := range extracted.Statements {
			if s.Algorithm {
				s.Environment, s.Text = "algorithm", s.Title
				captions = append(captions, s)
			} else {
				theorems = append(theorems, s)
			}
		}
		c := eval.Compare(theorems, references)
		t := count(c)
		box := eval.Compare(captions, algorithms)
		boxes = boxes.add(count(box))
		fmt.Printf("| %s %s\n", p.Name(), t)
		all = all.add(t)
		if err != nil {
			failed++
			fmt.Fprintf(os.Stderr, "%s: failed: %v\n", p.Name(), err)
		}
		if verbose {
			explain(p, c, extracted.Problems)
			explain(p, box, nil)
		}
	}
	fmt.Printf("| **Total** %s\n\n", all)
	fmt.Printf("Papers: %d, failed: %d\n\n", len(papers), failed)
	fmt.Println("| | LaTeXML | Saline | Matched | Same caption | Same caption math |")
	fmt.Println("|---|---:|---:|---:|---:|---:|")
	fmt.Printf("| Algorithms %s\n", boxes)
	return nil
}

func reference(p corpus.Paper) (theorems, algorithms []eval.Reference, err error) {
	f, err := os.Open(p.HTMLFile())
	if err != nil {
		return nil, nil, fmt.Errorf("%w (run eval fetch first)", err)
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

// search measures how highly the first right answer to each query ranks.
func search(name, kind string, verbose, keywords bool) error {
	queries, err := eval.ReadQueries(name)
	if err != nil {
		return err
	}
	ctx := context.Background()
	db, err := store.OpenDefault(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	keys, err := db.Keys(ctx)
	if err != nil {
		return err
	}

	if !keywords {
		if missing, err := db.Unembedded(ctx, 1); err != nil {
			return err
		} else if len(missing) > 0 {
			return errors.New("some statements have no vector (run saline embed first)")
		}
	}

	client := embed.Default()
	scores := map[string]*eval.SearchScore{"dev": {}, "test": {}}
	var times []time.Duration
	for _, q := range queries {
		for _, key := range q.Relevant {
			if !keys[key] {
				return fmt.Errorf("%s: %s is not indexed", q.ID, key)
			}
		}
		start := time.Now()
		var vector []float32
		if !keywords {
			if vector, err = client.Query(ctx, q.Query); err != nil {
				return err
			}
		}
		results, err := db.Search(ctx, store.Query{Text: q.Query, Vector: vector, Kind: kind, Limit: 10})
		if err != nil {
			return err
		}
		times = append(times, time.Since(start))
		found := make([]string, len(results))
		for i, r := range results {
			found[i] = r.Key()
		}
		rank := q.Rank(found)
		scores[q.Split].Add(rank)
		if verbose && q.Split == "dev" && rank != 1 {
			fmt.Fprintf(os.Stderr, "%s: rank %d: %s\n    want %s\n", q.ID, rank, q.Query, q.Relevant[0])
			for _, r := range results[:min(len(results), 2)] {
				fmt.Fprintf(os.Stderr, "    got  %s %s (%s)\n", r.Key(), r.Name, r.Title)
			}
		}
	}

	fmt.Printf("%d statements and paragraphs indexed\n\n", len(keys))
	fmt.Println("| Split | Queries | Hit@1 | Hit@3 | Hit@10 | MRR@10 |")
	fmt.Println("|---|---:|---:|---:|---:|---:|")
	for _, split := range []string{"dev", "test"} {
		s := scores[split]
		if s.Queries == 0 {
			continue
		}
		fmt.Printf("| %s | %d | %d | %d | %d | %.3f |\n", split, s.Queries, s.Hit1, s.Hit3, s.Hit10, s.MRR())
	}
	slices.Sort(times)
	if n := len(times); n > 0 {
		fmt.Fprintf(os.Stderr, "query time: median %v, 95th percentile %v\n", times[n/2], times[n*95/100])
	}
	return nil
}
