package store

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"saline/internal/corpus"
	"saline/internal/embed"
	"saline/internal/statement"
)

// emptySchema returns the URL of a new schema that is dropped after the test.
func emptySchema(t *testing.T) string {
	t.Helper()
	base := os.Getenv("SALINE_TEST_DATABASE_URL")
	if base == "" {
		t.Skip("SALINE_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("test_%d", time.Now().UnixNano())
	if _, err := conn.Exec(ctx, "CREATE SCHEMA "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		conn.Exec(ctx, "DROP SCHEMA "+name+" CASCADE")
		conn.Close(ctx)
	})

	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	values := u.Query()
	values.Set("search_path", name+",public") // The vector type is in public.
	u.RawQuery = values.Encode()
	return u.String()
}

// open returns a store in a new schema that is dropped after the test.
func open(t *testing.T) *Store {
	t.Helper()
	ctx, url := context.Background(), emptySchema(t)
	if _, _, err := Migrate(ctx, url); err != nil {
		t.Fatal(err)
	}
	s, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func TestStore(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	paper := corpus.Paper{ID: "1", Version: 2, Title: "On Matchings", Authors: []string{"A. Author"}, License: "cc", AbstractURL: "url"}
	put := func(statements ...statement.Statement) {
		t.Helper()
		if err := s.PutPaper(ctx, paper, statement.Extracted{Statements: statements}); err != nil {
			t.Fatal(err)
		}
	}
	search := func(query string) string {
		t.Helper()
		results, err := s.Search(ctx, Query{Text: query, Limit: 10})
		if err != nil {
			t.Fatalf("%q: %v", query, err)
		}
		var ordinals []string
		for _, r := range results {
			ordinals = append(ordinals, fmt.Sprint(r.Ordinal))
		}
		return strings.Join(ordinals, " ")
	}

	put(
		statement.Statement{Name: "Lemma", Text: `Every forest has a leaf.`},
		statement.Statement{Name: "Theorem", Title: "Leaf bound", Text: `$\operatorname{OPT}$ is at most $\lambda$.`,
			Labels: []string{"thm:a"}, Body: `$\OPT$`, Path: "a.tex", Line: 3},
		statement.Statement{Name: "Fact", Text: "bad \xff and \x00 bytes for Poincar\\'e"},
		statement.Statement{Name: "Lemma", Text: "This walk has a cycle."},
		statement.Statement{Name: "Lemma", Text: "This walk has none."},
	)
	for query, want := range map[string]string{
		"does a walk contain cycles?": "4 5", // Any word is enough, but more is better.
		"leaf":                        "2 1", // A title counts more than text.
		`$\lambda$`:                   "2",
		"Poincaré":                    "3",
		"fact":                        "3",
		"matching":                    "any", // From the paper's title.
		"unrelated":                   "",
		"the of":                      "",
		"a & b | ! ( ' :* <->":        "",
		"":                            "",
	} {
		if got := search(query); got != want && want != "any" {
			t.Errorf("%q: got %q, want %q", query, got, want)
		}
	}
	if got := len(strings.Fields(search("matching"))); got != 5 {
		t.Errorf("paper title matched %d statements, want 5", got)
	}

	results, err := s.Search(ctx, Query{Text: "bound", Limit: 1})
	want := []Result{{
		PaperID: "1", Version: 2, PaperTitle: "On Matchings", Authors: []string{"A. Author"}, License: "cc", AbstractURL: "url",
		Ordinal: 2, Name: "Theorem", Title: "Leaf bound", Labels: []string{"thm:a"},
		Expanded: `$\operatorname{OPT}$ is at most $\lambda$.`, Path: "a.tex", Line: 3,
	}}
	if len(results) == 1 {
		want[0].Score = results[0].Score
	}
	if err != nil || !reflect.DeepEqual(results, want) {
		t.Errorf("got %+v, %v", results, err)
	}

	keys, err := s.Keys(ctx)
	if err != nil || len(keys) != 2 || !keys["1v2/a.tex:3"] || results[0].Key() != "1v2/a.tex:3" {
		t.Errorf("keys %v, %v", keys, err)
	}

	// Storing a paper again replaces it.
	paper.Version = 3
	put(statement.Statement{Name: "Claim", Text: "New forest."})
	if got := search("leaf"); got != "" {
		t.Errorf("old statements remain: %q", got)
	}
	if results, _ := s.Search(ctx, Query{Text: "forest", Limit: 5}); len(results) != 1 || results[0].Version != 3 {
		t.Errorf("after replacing: %+v", results)
	}
	var name strings.Builder // Too varied to compress into an index entry.
	for i := range 2000 {
		fmt.Fprintf(&name, "%x", i*i*7919)
	}
	put(statement.Statement{Name: name.String(), Text: strings.Repeat("αβγ longword ", 100_000)})
}

func TestBM25(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	s.Ranking = Ranking{K1: 1.5, B: 0.5, Title: 3, Body: 1, PaperTitle: 0.5, Name: 0}
	err := s.PutPaper(ctx, corpus.Paper{ID: "1", Title: "Forest"}, statement.Extracted{Statements: []statement.Statement{
		{Name: "Lemma", Title: "tree", Text: "tree graph"}, // Length 3.
		{Name: "Lemma", Text: "graph graph graph edge"},    // Length 4.
		{Name: "Lemma", Text: "edge vertex"},               // Length 2.
	}})
	if err != nil {
		t.Fatal(err)
	}

	// The formula written out again, for a word found in n of 3 statements.
	word := func(frequency, n, length float64) float64 {
		idf := math.Log(1 + (3-n+0.5)/(n+0.5))
		return idf * frequency * 2.5 / (frequency + 1.5*(0.5+0.5*length/3))
	}
	for query, want := range map[string]map[int]float64{
		"tree graphs": {1: word(4, 1, 3) + word(1, 2, 3), 2: word(3, 2, 4)},
		"graph graph": {2: word(3, 2, 4), 1: word(1, 2, 3)}, // Repeats in a query do not count.
		"forest":      {1: word(0.5, 3, 3), 2: word(0.5, 3, 4), 3: word(0.5, 3, 2)},
		"lemma":       {}, // Its field has no weight.
	} {
		results, err := s.Search(ctx, Query{Text: query, Limit: 10})
		if err != nil || len(results) != len(want) {
			t.Errorf("%q: got %d results, %v; want %d", query, len(results), err, len(want))
			continue
		}
		for i, r := range results {
			if math.Abs(r.Score-want[r.Ordinal]) > 1e-9 {
				t.Errorf("%q, statement %d: score %f, want %f", query, r.Ordinal, r.Score, want[r.Ordinal])
			}
			if i > 0 && r.Score > results[i-1].Score {
				t.Errorf("%q: results are out of order", query)
			}
		}
	}
}

func TestLookup(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	for _, id := range []string{"math/0309136", "2"} {
		err := s.PutPaper(ctx, corpus.Paper{ID: id, Version: 2, Title: "Trees"}, statement.Extracted{Statements: []statement.Statement{
			{Name: "Definition", Labels: []string{"a", "b"}, Text: "tree", Path: "s/v1/a:b.tex", Line: 7, Before: "Let\x00 it", After: "be."},
			{Name: "Lemma", Labels: []string{"c"}, Text: "tree tree", Path: "main.tex", Line: 7},
		}, Equations: []statement.Equation{
			{Labels: []string{"eq:1"}, Text: "no"},
			{Labels: []string{"eq:2", "eq:3"}, Text: "x\x00 \\label{eq:2}", Path: "main.tex", Line: 9},
		}})
		if err != nil {
			t.Fatal(err)
		}
	}

	results, err := s.Search(ctx, Query{Text: "tree", Paper: "2", Limit: 10})
	if err != nil || len(results) != 2 || results[0].PaperID != "2" || results[1].PaperID != "2" {
		t.Errorf("search in one paper: got %+v, %v", results, err)
	}
	for _, r := range results {
		if got, err := s.Get(ctx, r.Key()); err != nil || got.Key() != r.Key() || got.Name != r.Name {
			t.Errorf("Get(%q) = %+v, %v", r.Key(), got, err)
		}
	}
	key := "math/0309136v2/s/v1/a:b.tex:7"
	if got, err := s.Get(ctx, key); err != nil || got.Key() != key || got.Before != "Let it" || got.After != "be." {
		t.Errorf("Get(%q) = %+v, %v", key, got, err)
	}
	for _, key := range []string{"", "2", "2v1/main.tex:7", "2v2/main.tex:8", "2v2/main.tex", "2v2/main.tex:99999999999999999999"} {
		if _, err := s.Get(ctx, key); err != ErrNotFound {
			t.Errorf("Get(%q): got %v, want ErrNotFound", key, err)
		}
	}

	equations, err := s.Equations(ctx, "2", []string{"eq:2", "gone"})
	if err != nil || len(equations) != 1 || equations[0].Text != "x \\label{eq:2}" || equations[0].Line != 9 {
		t.Errorf("equations: got %+v, %v", equations, err)
	}

	results, err = s.WithLabels(ctx, "2", []string{"c", "b", "gone"})
	if err != nil || len(results) != 2 || results[0].Name != "Definition" || results[1].Name != "Lemma" {
		t.Errorf("labels: got %+v, %v", results, err)
	}
}

func TestHybrid(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	err := s.PutPaper(ctx, corpus.Paper{ID: "1", Title: "Forest"}, statement.Extracted{Statements: []statement.Statement{
		{Name: "Lemma", Text: "zebra"},
		{Name: "Lemma", Text: "tree graph"},
		{Name: "Lemma", Text: "a longer graph"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	axis := func(x, y float32) []float32 {
		v := make([]float32, 1024)
		v[0], v[1] = x, y
		return v
	}

	missing, err := s.Unembedded(ctx, 10)
	if err != nil || len(missing) != 3 || missing[0].PaperTitle != "Forest" || missing[0].Expanded != "zebra" {
		t.Fatalf("unembedded: got %+v, %v", missing, err)
	}
	// The longest, statement 3, stays without a vector.
	if err := s.PutEmbeddings(ctx, missing[:2], [][]float32{axis(1, 0), axis(0, 2)}); err != nil {
		t.Fatal(err)
	}
	if missing, err = s.Unembedded(ctx, 10); err != nil || len(missing) != 1 || missing[0].Ordinal != 3 {
		t.Errorf("unembedded: got %+v, %v", missing, err)
	}

	s.Ranking.Match = 0.5
	for _, tc := range []struct {
		query  string
		vector []float32
		want   []int
		scores []float64
	}{
		{"nothing shared", axis(3, 0), []int{1, 2}, []float64{1, 0}},
		{"nothing shared", axis(0, 1), []int{2, 1}, []float64{1, 0}},
	} {
		results, err := s.Search(ctx, Query{Text: tc.query, Vector: tc.vector, Limit: 10})
		if err != nil || len(results) != len(tc.want) {
			t.Fatalf("%q: got %+v, %v", tc.query, results, err)
		}
		for i, r := range results {
			if r.Ordinal != tc.want[i] || math.Abs(r.Score-tc.scores[i]) > 1e-6 {
				t.Errorf("%q result %d: got statement %d with %f", tc.query, i, r.Ordinal, r.Score)
			}
		}
	}

	// The keyword part is the BM25 score over the highest it could be.
	keyword, err := s.Search(ctx, Query{Text: "zebra graph", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	idf := func(n float64) float64 { return math.Log(1 + (3-n+0.5)/(n+0.5)) }
	highest := (idf(1) + idf(2)) * (s.Ranking.K1 + 1)
	similarity := map[int]float64{1: 0, 2: 1, 3: 0}
	hybrid, err := s.Search(ctx, Query{Text: "zebra graph", Vector: axis(0, 1), Limit: 10})
	if err != nil || len(hybrid) != 3 || len(keyword) != 3 {
		t.Fatalf("got %+v, %v", hybrid, err)
	}
	for _, k := range keyword {
		for _, h := range hybrid {
			want := similarity[k.Ordinal] + 0.5*k.Score/highest
			if h.Ordinal == k.Ordinal && math.Abs(h.Score-want) > 1e-6 {
				t.Errorf("statement %d: score %f, want %f", h.Ordinal, h.Score, want)
			}
		}
	}

	if results, err := s.Search(ctx, Query{Text: "graph", Vector: axis(1, 0), Paper: "2", Limit: 10}); err != nil || len(results) != 0 {
		t.Errorf("other paper: got %+v, %v", results, err)
	}
	for _, vector := range [][]float32{nil, axis(1, 0)} {
		results, err := s.Search(ctx, Query{Text: "zebra graph", Vector: vector, Kind: "lemma", Limit: 10})
		if err != nil || len(results) != 3 {
			t.Errorf("lemmas: got %+v, %v", results, err)
		}
		results, err = s.Search(ctx, Query{Text: "zebra graph", Vector: vector, Kind: "Algorithm", Limit: 10})
		if err != nil || len(results) != 0 {
			t.Errorf("algorithms: got %+v, %v", results, err)
		}
	}

	// Replacing a paper keeps the vectors of statements that did not change,
	// wherever they are now. Here the first two swap places.
	for _, tc := range []struct {
		title   string
		missing int
	}{{"Forest", 1}, {"New title", 4}, {"Forest", 4}} {
		err := s.PutPaper(ctx, corpus.Paper{ID: "1", Title: tc.title}, statement.Extracted{Statements: []statement.Statement{
			{Name: "Lemma", Text: "tree graph"},
			{Name: "Lemma", Text: "zebra"},
			{Name: "Lemma", Text: "zebra"},
			{Name: "Fact", Text: "zebra"},
		}})
		if err != nil {
			t.Fatal(err)
		}
		if missing, err = s.Unembedded(ctx, 10); err != nil || len(missing) != tc.missing {
			t.Fatalf("%s: got %+v, %v", tc.title, missing, err)
		}
		if tc.missing > 1 {
			continue
		}
		results, err := s.Search(ctx, Query{Text: "nothing shared", Vector: axis(0, 1), Limit: 10})
		if err != nil || len(results) != 3 || results[0].Expanded != "tree graph" || results[0].Score != 1 || results[1].Score != 0 {
			t.Errorf("kept vectors: got %+v, %v", results, err)
		}
	}
	if err := s.Vacuum(ctx); err != nil {
		t.Error(err)
	}

	// A statement may change while its vector is being made.
	old := missing[0]
	old.Expanded = "before the change"
	if err := s.PutEmbeddings(ctx, []Result{old}, [][]float32{axis(1, 0)}); err != nil {
		t.Fatal(err)
	}
	if missing, err = s.Unembedded(ctx, 10); err != nil || len(missing) != 4 {
		t.Errorf("a vector for the old text was stored: got %+v, %v", missing, err)
	}
}

func TestParagraphs(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	paper := corpus.Paper{ID: "1", Version: 1, Title: "Trees"}
	statements := []statement.Statement{
		{Name: "Lemma", Text: "Every forest has a leaf."},
		{Name: "Theorem", Text: "A leaf bound for every walk."},
	}
	vector := make([]float32, embed.Dimensions)
	vector[0] = 1
	search := func(kind string, v []float32) (ordinals []int, scores []float64) {
		t.Helper()
		results, err := s.Search(ctx, Query{Text: "forest leaf bound", Kind: kind, Vector: v, Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range results {
			ordinals, scores = append(ordinals, r.Ordinal), append(scores, r.Score)
		}
		return ordinals, scores
	}
	put := func(paragraphs ...statement.Statement) {
		t.Helper()
		if err := s.PutPaper(ctx, paper, statement.Extracted{Statements: statements, Paragraphs: paragraphs}); err != nil {
			t.Fatal(err)
		}
		missing, err := s.Unembedded(ctx, 10)
		if err != nil {
			t.Fatal(err)
		}
		vectors := make([][]float32, len(missing))
		for i := range vectors {
			vectors[i] = vector
		}
		if err := s.PutEmbeddings(ctx, missing, vectors); err != nil {
			t.Fatal(err)
		}
	}

	put()
	_, words := search("statement", nil)
	_, both := search("statement", vector)
	put(statement.Statement{Name: "Paragraph", Title: "Introduction", Text: "The best forest bound for a leaf.", Line: 1},
		statement.Statement{Name: "Paragraph", Text: "Unrelated text about walks.", Line: 2})

	for _, v := range [][]float32{nil, vector} {
		want := words
		if v != nil {
			want = both
		}
		if ordinals, got := search("Statement", v); !reflect.DeepEqual(got, want) {
			t.Errorf("paragraphs changed the scores of statements %v: got %v, want %v", ordinals, got, want)
		}
		for _, tc := range []struct {
			loss, share float64
			first       int
		}{{0, 1, -1}, {1, 0.1, 1}} {
			s.Ranking.ParagraphLoss, s.Ranking.ParagraphShare = tc.loss, tc.share
			if ordinals, _ := search("", v); ordinals[0] != tc.first || !slices.Contains(ordinals, -tc.first) {
				t.Errorf("everything, held back by %v or %v: got %v", tc.loss, tc.share, ordinals)
			}
		}
		s.Ranking = DefaultRanking
		if ordinals, _ := search("Paragraph", v); ordinals[0] != -1 || slices.Max(ordinals) > 0 {
			t.Errorf("paragraphs: got %v", ordinals)
		}
		if ordinals, _ := search("lemma", v); !reflect.DeepEqual(ordinals, []int{1}) {
			t.Errorf("lemmas: got %v", ordinals)
		}
	}
}
