// Package store keeps statements in Postgres and searches them.
package store

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"saline/internal/corpus"
	"saline/internal/statement"
)

//go:embed schema.sql
var schema string

// maxSearchText keeps a statement's search vector under Postgres's 1 MB limit.
const maxSearchText = 200_000

type Store struct {
	pool *pgxpool.Pool
}

// Open connects to the database and creates any missing tables.
func Open(ctx context.Context, url string) (*Store, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	if _, err := pool.Exec(ctx, schema); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() { s.pool.Close() }

// PutPaper stores a paper and its statements, replacing any earlier version.
func (s *Store) PutPaper(ctx context.Context, p corpus.Paper, statements []statement.Statement) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO papers (id, version, title, authors, license, abstract_url)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (id) DO UPDATE SET version = excluded.version, title = excluded.title,
				authors = excluded.authors, license = excluded.license, abstract_url = excluded.abstract_url`,
			p.ID, p.Version, clean(p.Title), cleanAll(p.Authors), p.License, p.AbstractURL)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM statements WHERE paper_id = $1`, p.ID); err != nil {
			return err
		}
		batch := &pgx.Batch{}
		for i, st := range statements {
			// A match in the statement's own title counts most, then its
			// text, then the paper's title, then words such as "lemma".
			batch.Queue(`
				INSERT INTO statements (paper_id, ordinal, environment, name, title, labels, body, expanded, path, line, col, search)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11,
					setweight(to_tsvector('english', $12), 'A') || setweight(to_tsvector('english', $13), 'B') ||
					setweight(to_tsvector('english', $14), 'C') || setweight(to_tsvector('english', $15), 'D'))`,
				p.ID, i+1, clean(st.Environment), clean(st.Name), clean(st.Title), cleanAll(st.Labels),
				clean(st.Body), clean(st.Text), clean(st.Path), st.Line, st.Column,
				searchText(st.Title), searchText(st.Text), searchText(p.Title), searchText(st.Name))
		}
		return tx.SendBatch(ctx, batch).Close()
	})
}

// Result is a statement that matches a query, with its paper's attribution.
type Result struct {
	PaperID     string
	Version     int
	PaperTitle  string
	Authors     []string
	License     string
	AbstractURL string
	Ordinal     int
	Name        string
	Title       string
	Labels      []string
	Expanded    string
	Path        string
	Line        int
	Score       float32
}

// Key identifies a statement by its place in a pinned source, for example
// "2610.41519v1/main.tex:142". It does not depend on how papers are parsed.
func (r Result) Key() string {
	return fmt.Sprintf("%sv%d/%s:%d", r.PaperID, r.Version, r.Path, r.Line)
}

// Keys returns the keys of all stored statements.
func (s *Store) Keys(ctx context.Context) (map[string]bool, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT p.id || 'v' || p.version || '/' || s.path || ':' || s.line
		FROM statements s JOIN papers p ON p.id = s.paper_id`)
	if err != nil {
		return nil, err
	}
	keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
	set := make(map[string]bool, len(keys))
	for _, key := range keys {
		set[key] = true
	}
	return set, err
}

// DefaultURL is the database in compose.yaml.
const DefaultURL = "postgres://saline:saline@localhost:5433/saline"

// OpenDefault opens the database at SALINE_DATABASE_URL or DefaultURL.
func OpenDefault(ctx context.Context) (*Store, error) {
	url := os.Getenv("SALINE_DATABASE_URL")
	if url == "" {
		url = DefaultURL
	}
	return Open(ctx, url)
}

// Search returns the best keyword matches. A statement matches if it shares
// any word with the query. Ranking is Postgres's own, as a baseline: it counts
// matches by weight, but does not know which words are rare.
func (s *Store) Search(ctx context.Context, query string, limit int) ([]Result, error) {
	// plainto_tsquery requires every word, which fails for questions, so the
	// words are combined with "or" instead.
	rows, err := s.pool.Query(ctx, `
		SELECT p.id AS paper_id, p.version, p.title AS paper_title, p.authors, p.license, p.abstract_url,
			s.ordinal, s.name, s.title, s.labels, s.expanded, s.path, s.line,
			ts_rank(s.search, q, 1) AS score
		FROM statements s
		JOIN papers p ON p.id = s.paper_id,
			CAST(replace(CAST(plainto_tsquery('english', $1) AS text), ' & ', ' | ') AS tsquery) q
		WHERE s.search @@ q
		ORDER BY score DESC, s.paper_id, s.ordinal
		LIMIT $2`, searchText(query), limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[Result])
}

func searchText(s string) string {
	s = clean(statement.PlainText(s))
	if len(s) > maxSearchText {
		s = strings.ToValidUTF8(s[:maxSearchText], "")
	}
	return s
}

// clean removes what Postgres text cannot hold. Old papers may not be UTF-8.
func clean(s string) string {
	return strings.ReplaceAll(strings.ToValidUTF8(s, "\uFFFD"), "\x00", "")
}

func cleanAll(items []string) []string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = clean(item)
	}
	return out
}
