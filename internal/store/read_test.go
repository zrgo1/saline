package store

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"saline/internal/corpus"
	"saline/internal/statement"
)

// New papers arrive as a new database that takes the place of the old one, which
// must not fail a search.
func TestSearchWhileDatabaseIsReplaced(t *testing.T) {
	base := os.Getenv("SALINE_TEST_DATABASE_URL")
	if base == "" {
		t.Skip("SALINE_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	run := func(sql string) {
		t.Helper()
		if _, err := admin.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	live := fmt.Sprintf("saline_test_%d", time.Now().UnixNano())
	next := live + "_next"
	defer func() {
		admin.Exec(ctx, "DROP DATABASE IF EXISTS "+live+" WITH (FORCE)")
		admin.Exec(ctx, "DROP DATABASE IF EXISTS "+next+" WITH (FORCE)")
	}()
	fill := func(name, title string) *Store {
		t.Helper()
		run("CREATE DATABASE " + name)
		u, err := url.Parse(base)
		if err != nil {
			t.Fatal(err)
		}
		u.Path = "/" + name
		if _, _, err := Migrate(ctx, u.String()); err != nil {
			t.Fatal(err)
		}
		s, err := Open(ctx, u.String())
		if err != nil {
			t.Fatal(err)
		}
		err = s.PutPaper(ctx, corpus.Paper{ID: "1", Title: title}, statement.Extracted{
			Statements: []statement.Statement{{Name: "Lemma", Text: "matching"}}})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := fill(live, "Old")
	defer s.Close()
	fill(next, "New").Close()

	title := func() (string, error) {
		found, err := s.Search(ctx, Query{Text: "matching", Limit: 1})
		if err != nil || len(found) != 1 {
			return "", fmt.Errorf("found %d, %w", len(found), err)
		}
		return found[0].PaperTitle, nil
	}
	if got, err := title(); got != "Old" {
		t.Fatalf("before: %q, %v", got, err)
	}
	run("DROP DATABASE " + live + " WITH (FORCE)")
	got, failed := "", make(chan error, 1)
	go func() {
		var err error
		got, err = title()
		failed <- err
	}()
	time.Sleep(300 * time.Millisecond)
	run("ALTER DATABASE " + next + " RENAME TO " + live)
	if err := <-failed; err != nil || got != "New" {
		t.Errorf("during: %q, %v", got, err)
	}
}

func TestBadQueryFailsAtOnce(t *testing.T) {
	s, start := open(t), time.Now()
	if _, err := read(context.Background(), s, pgx.RowTo[int], "SELECT nothing"); err == nil {
		t.Error("no error")
	}
	if took := time.Since(start); took > time.Second {
		t.Errorf("took %v", took)
	}
}
