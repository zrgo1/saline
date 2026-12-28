package store

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"saline/internal/corpus"
	"saline/internal/statement"
)

func TestOpenNeedsMigration(t *testing.T) {
	ctx, url := context.Background(), emptySchema(t)
	// Without public, which may hold a developer's own tables.
	url = strings.Replace(url, "%2Cpublic", "", 1)
	if s, err := Open(ctx, url); err == nil {
		s.Close()
		t.Fatal("opened an empty database")
	} else if !strings.Contains(err.Error(), "saline migrate") {
		t.Fatalf("error %q does not say what to do", err)
	}
}

func TestMigrateTwiceAtOnce(t *testing.T) {
	ctx, url := context.Background(), emptySchema(t)
	starts := make(chan int, 2)
	for range 2 {
		go func() {
			from, _, err := Migrate(ctx, url)
			if err != nil {
				t.Error(err)
			}
			starts <- from
		}()
	}
	if sum := <-starts + <-starts; sum != latest(t) {
		t.Errorf("the versions found add up to %d, so not exactly one call did the work", sum)
	}
}

// Databases from before there were versions have the tables but no record of it.
func TestMigrateKeepsOldDatabase(t *testing.T) {
	ctx, url := context.Background(), emptySchema(t)
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	steps, err := migrations()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, steps[0]); err != nil {
		t.Fatal(err)
	}
	_, err = conn.Exec(ctx, `
		INSERT INTO papers VALUES ('1', 1, 'T', '{}', 'cc', 'url');
		INSERT INTO statements (paper_id, ordinal, name, title, labels, expanded, path, line, search, length)
		VALUES ('1', 1, 'Lemma', '', '{}', 'matching', 'a.tex', 1, '', 2), ('1', -1, 'Paragraph', '', '{}', 'matching', 'a.tex', 2, '', 4);
		INSERT INTO postings VALUES ('match', '1', 1, 0, 2, 0, 0), ('match', '1', -1, 0, 4, 0, 0);
		INSERT INTO embeddings SELECT '1', 1, array_fill(0.5, ARRAY[1024])::halfvec(1024)`)
	if err != nil {
		t.Fatal(err)
	}
	if from, to, err := Migrate(ctx, url); err != nil || from != 0 || to != latest(t) {
		t.Fatalf("Migrate = %d, %d, %v", from, to, err)
	}
	var papers int
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM papers").Scan(&papers); err != nil || papers != 1 {
		t.Fatalf("%d papers left, %v", papers, err)
	}
	s, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	vector := make([]float32, 1024)
	vector[0] = 1
	for _, v := range [][]float32{nil, vector} {
		found, err := s.Search(ctx, Query{Text: "matching", Vector: v, Limit: 5})
		if err != nil || len(found) != 2 || found[0].Ordinal != 1 || found[1].Ordinal != -1 {
			t.Errorf("found %+v, %v", found, err)
		}
	}
	// New numbers must not clash with those that the migration gave out.
	if err := s.PutPaper(ctx, corpus.Paper{ID: "2", Title: "U"}, statement.Extracted{Statements: []statement.Statement{{Name: "Lemma", Text: "matching"}}}); err != nil {
		t.Fatal(err)
	}
	if found, err := s.Search(ctx, Query{Text: "matching", Limit: 5}); err != nil || len(found) != 3 {
		t.Errorf("found %+v, %v", found, err)
	}
}

func TestSearchOnlyReads(t *testing.T) {
	ctx, url := context.Background(), emptySchema(t)
	if _, _, err := Migrate(ctx, url); err != nil {
		t.Fatal(err)
	}
	s, err := Open(ctx, url+"&default_transaction_read_only=on")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.Search(ctx, Query{Text: "matching", Vector: make([]float32, 1024), Limit: 5}); err != nil {
		t.Fatal(err)
	}
	if err := s.Warm(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, "DELETE FROM papers"); err == nil {
		t.Fatal("the connection could write, so this test shows nothing")
	}
}

func latest(t *testing.T) int {
	t.Helper()
	steps, err := migrations()
	if err != nil {
		t.Fatal(err)
	}
	return len(steps)
}
