package store

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"saline/internal/corpus"
	"saline/internal/statement"
)

// open returns a store in a new schema that is dropped after the test.
func open(t *testing.T) *Store {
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
	values.Set("search_path", name)
	u.RawQuery = values.Encode()
	s, err := Open(ctx, u.String())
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
		if err := s.PutPaper(ctx, paper, statements); err != nil {
			t.Fatal(err)
		}
	}
	search := func(query string) string {
		t.Helper()
		results, err := s.Search(ctx, query, 10)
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

	results, err := s.Search(ctx, "bound", 1)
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
	if results, _ := s.Search(ctx, "forest", 5); len(results) != 1 || results[0].Version != 3 {
		t.Errorf("after replacing: %+v", results)
	}
	put(statement.Statement{Text: strings.Repeat("αβγ longword ", 100_000)})
}
