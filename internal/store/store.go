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

	// Ranking may be changed between searches. It needs no new indexing.
	Ranking Ranking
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
	return &Store{pool: pool, Ranking: DefaultRanking}, nil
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
			// The letters only record which field a word came from.
			batch.Queue(`
				INSERT INTO statements (paper_id, ordinal, environment, name, title, labels, body, expanded, path, line, col, search)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11,
					setweight(to_tsvector('english', $12), 'A') || setweight(to_tsvector('english', $13), 'B') ||
					setweight(to_tsvector('english', $14), 'C') || setweight(to_tsvector('english', $15), 'D'))`,
				p.ID, i+1, clean(st.Environment), clean(st.Name), clean(st.Title), cleanAll(st.Labels),
				clean(st.Body), clean(st.Text), clean(st.Path), st.Line, st.Column,
				searchText(st.Title), searchText(st.Text), searchText(p.Title), searchText(st.Name))
		}
		batch.Queue(`
			INSERT INTO postings (term, paper_id, ordinal, title, body, paper_title, name)
			SELECT word.lexeme, s.paper_id, s.ordinal,
				cardinality(array_positions(word.weights, 'A')), cardinality(array_positions(word.weights, 'B')),
				cardinality(array_positions(word.weights, 'C')), cardinality(array_positions(word.weights, 'D'))
			FROM statements s, unnest(s.search) AS word
			WHERE s.paper_id = $1`, p.ID)
		batch.Queue(`
			UPDATE statements s
			SET length = (SELECT coalesce(sum(title + body), 0) FROM postings p
				WHERE p.paper_id = s.paper_id AND p.ordinal = s.ordinal)
			WHERE s.paper_id = $1`, p.ID)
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
	Score       float64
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
