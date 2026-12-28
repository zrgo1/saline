// Package store keeps statements in Postgres and searches them.
package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"saline/internal/corpus"
	"saline/internal/statement"
)

// maxSearchText keeps a statement's search vector under Postgres's 1 MB limit.
const maxSearchText = 200_000

type Store struct {
	pool *pgxpool.Pool

	// Ranking may be changed between searches. It needs no new indexing.
	Ranking Ranking
}

// Open connects to a database that Migrate has prepared. It changes nothing.
func Open(ctx context.Context, url string) (*Store, error) {
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	// The best plan for a search depends on how common its words are, so
	// Postgres should not reuse one plan for all.
	config.ConnConfig.RuntimeParams["plan_cache_mode"] = "force_custom_plan"
	// Compiling a search takes longer than it saves.
	config.ConnConfig.RuntimeParams["jit"] = "off"
	// Enough to join all vectors with the matches without writing to disk.
	config.ConnConfig.RuntimeParams["work_mem"] = "32MB"
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, err
	}
	if err := checkVersion(ctx, pool); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{pool: pool, Ranking: DefaultRanking}, nil
}

func (s *Store) Close() { s.pool.Close() }

// Ping reports whether the database can be reached.
func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

// PutPaper stores a paper and what was read from it, replacing any earlier
// version. Statements whose text did not change keep their vectors, which are
// slow to make.
func (s *Store) PutPaper(ctx context.Context, p corpus.Paper, extracted statement.Extracted) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			CREATE TEMP TABLE IF NOT EXISTS kept (name text, title text, expanded text, vector halfvec(1024)) ON COMMIT DELETE ROWS`)
		if err != nil {
			return err
		}
		// These fields are what embed.Document reads.
		_, err = tx.Exec(ctx, `
			INSERT INTO kept
			SELECT DISTINCT ON (s.name, s.title, s.expanded) s.name, s.title, s.expanded, v.vector
			FROM vectors v JOIN statements s ON s.id = v.statement_id JOIN papers p ON p.id = s.paper_id
			WHERE p.id = $1 AND p.title = $2`, p.ID, clean(p.Title))
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO papers (id, version, title, authors, license, abstract_url)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (id) DO UPDATE SET version = excluded.version, title = excluded.title,
				authors = excluded.authors, license = excluded.license, abstract_url = excluded.abstract_url`,
			p.ID, p.Version, clean(p.Title), cleanAll(p.Authors), p.License, p.AbstractURL)
		if err != nil {
			return err
		}
		// How the number of statements with each word changes.
		_, err = tx.Exec(ctx, `
			CREATE TEMP TABLE IF NOT EXISTS changes (term text, statements integer, paragraphs integer) ON COMMIT DELETE ROWS`)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO changes `+countTerms("-1"), p.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM statements WHERE paper_id = $1`, p.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM equations WHERE paper_id = $1`, p.ID); err != nil {
			return err
		}
		batch := &pgx.Batch{}
		for i, eq := range extracted.Equations {
			batch.Queue(`INSERT INTO equations (paper_id, ordinal, labels, text, path, line) VALUES ($1, $2, $3, $4, $5, $6)`,
				p.ID, i+1, cleanAll(eq.Labels), clean(eq.Text), clean(eq.Path), eq.Line)
		}
		put := func(ordinal int, st statement.Statement) {
			// The letters only record which field a word came from.
			batch.Queue(`
				INSERT INTO statements (id, paper_id, ordinal, name, title, labels, expanded, path, line, before, after, search)
				VALUES (sign($2::integer) * nextval('statement_ids'), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10,
					setweight(to_tsvector('english', $11), 'A') || setweight(to_tsvector('english', $12), 'B') ||
					setweight(to_tsvector('english', $13), 'C') || setweight(to_tsvector('english', $14), 'D'))`,
				p.ID, ordinal, clean(st.Name), clean(st.Title), cleanAll(st.Labels),
				clean(st.Text), clean(st.Path), st.Line, clean(st.Before), clean(st.After),
				searchText(st.Title), searchText(st.Text), searchText(p.Title), searchText(st.Name))
		}
		for i, st := range extracted.Statements {
			put(i+1, st)
		}
		for i, st := range extracted.Paragraphs {
			put(-i-1, st)
		}
		batch.Queue(`
			UPDATE statements
			SET length = (SELECT coalesce(sum(cardinality(array_positions(weights, 'A')) + cardinality(array_positions(weights, 'B'))), 0)
				FROM unnest(search))
			WHERE paper_id = $1`, p.ID)
		batch.Queue(`
			INSERT INTO occurrences (term, statement_id, length, title, body, paper_title, name)
			SELECT word.lexeme, s.id, s.length,
				cardinality(array_positions(word.weights, 'A')), cardinality(array_positions(word.weights, 'B')),
				cardinality(array_positions(word.weights, 'C')), cardinality(array_positions(word.weights, 'D'))
			FROM statements s, unnest(s.search) AS word
			WHERE s.paper_id = $1`, p.ID)
		batch.Queue(`
			UPDATE papers SET (statements, statements_length, paragraphs, paragraphs_length) = (
				SELECT count(*) FILTER (WHERE ordinal > 0), coalesce(sum(length) FILTER (WHERE ordinal > 0), 0),
					count(*) FILTER (WHERE ordinal < 0), coalesce(sum(length) FILTER (WHERE ordinal < 0), 0)
				FROM statements WHERE paper_id = $1)
			WHERE id = $1`, p.ID)
		batch.Queue(`
			INSERT INTO vectors (statement_id, vector)
			SELECT s.id, k.vector FROM statements s JOIN kept k USING (name, title, expanded)
			WHERE s.paper_id = $1`, p.ID)
		batch.Queue(`
			INSERT INTO codes
			SELECT v.statement_id, binary_quantize(v.vector) FROM vectors v JOIN statements s ON s.id = v.statement_id
			WHERE s.paper_id = $1`, p.ID)
		batch.Queue(`INSERT INTO changes `+countTerms("1"), p.ID)
		// In a fixed order, so that two papers stored at once cannot block each other
		// for good.
		batch.Queue(`
			INSERT INTO terms
			SELECT term, sum(statements), sum(paragraphs) FROM changes
			GROUP BY term HAVING sum(statements) <> 0 OR sum(paragraphs) <> 0 ORDER BY term
			ON CONFLICT (term) DO UPDATE SET statements = terms.statements + excluded.statements,
				paragraphs = terms.paragraphs + excluded.paragraphs`)
		return tx.SendBatch(ctx, batch).Close()
	})
}

// countTerms selects how many of a paper's statements and paragraphs contain each
// word, times the sign.
func countTerms(sign string) string {
	return `SELECT term, ` + sign + ` * count(*) FILTER (WHERE s.id > 0), ` + sign + ` * count(*) FILTER (WHERE s.id < 0)
		FROM occurrences o JOIN statements s ON s.id = o.statement_id
		WHERE s.paper_id = $1 GROUP BY term`
}

// Result is a stored statement or paragraph with its paper's attribution. Score is zero
// unless it came from a search.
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

// Vacuum tidies the tables after many changes. Until then, searches cannot read
// occurrences from the index alone.
func (s *Store) Vacuum(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `VACUUM (ANALYZE) papers, statements, occurrences, terms, equations, vectors, codes`)
	return err
}

// Warm reads what every search uses into memory. After new papers are loaded or the
// server starts, searches would otherwise wait for the disk again and again.
func (s *Store) Warm(ctx context.Context) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL statement_timeout = '5min'"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			SELECT pg_prewarm('codes', 'buffer'), pg_prewarm('terms_pkey', 'buffer'), pg_prewarm('terms', 'buffer'),
				pg_prewarm('vectors_pkey', 'buffer'), pg_prewarm('vectors', 'read'), pg_prewarm('occurrences_pkey', 'read')`)
		return err
	})
}

// Detail is a stored statement with the paper's text around it.
type Detail struct {
	Result
	Before string
	After  string
}

// resultColumns fills every field of Result except the score.
const resultColumns = `p.id AS paper_id, p.version, p.title AS paper_title, p.authors, p.license, p.abstract_url,
	s.ordinal, s.name, s.title, s.labels, s.expanded, s.path, s.line`

// Key identifies a statement by its place in a pinned source, for example
// "2610.41519v1/main.tex:142". It does not depend on how papers are parsed.
func (r Result) Key() string {
	return fmt.Sprintf("%sv%d/%s:%d", r.PaperID, r.Version, r.Path, r.Line)
}

// ErrNotFound means that no stored statement has the key.
var ErrNotFound = errors.New("statement not found")

var keyPattern = regexp.MustCompile(`^(.+?)v(\d{1,4})/(.+):(\d{1,9})$`)

// Get returns the statement with a key.
func (s *Store) Get(ctx context.Context, key string) (Detail, error) {
	m := keyPattern.FindStringSubmatch(clean(key))
	if m == nil {
		return Detail{}, ErrNotFound
	}
	version, _ := strconv.Atoi(m[2])
	line, _ := strconv.Atoi(m[4])
	found, err := read(ctx, s, pgx.RowToStructByName[Detail], `
		SELECT `+resultColumns+`, 0::float8 AS score, s.before, s.after
		FROM statements s JOIN papers p ON p.id = s.paper_id
		WHERE p.id = $1 AND p.version = $2 AND s.path = $3 AND s.line = $4
		ORDER BY s.ordinal LIMIT 1`, m[1], version, m[3], line)
	if err != nil {
		return Detail{}, err
	}
	if len(found) == 0 {
		return Detail{}, ErrNotFound
	}
	return found[0], nil
}

// WithLabels returns a paper's statements that carry any of the labels, in
// reading order.
func (s *Store) WithLabels(ctx context.Context, paperID string, labels []string) ([]Result, error) {
	return read(ctx, s, pgx.RowToStructByName[Result], `
		SELECT `+resultColumns+`, 0::float8 AS score
		FROM statements s JOIN papers p ON p.id = s.paper_id
		WHERE p.id = $1 AND s.labels && $2
		ORDER BY s.ordinal`, paperID, cleanAll(labels))
}

// Equations returns a paper's equations that carry any of the labels, in
// reading order.
func (s *Store) Equations(ctx context.Context, paperID string, labels []string) ([]statement.Equation, error) {
	return read(ctx, s, pgx.RowToStructByName[statement.Equation], `
		SELECT labels, text, path, line FROM equations
		WHERE paper_id = $1 AND labels && $2
		ORDER BY ordinal`, paperID, cleanAll(labels))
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
func OpenDefault(ctx context.Context) (*Store, error) { return Open(ctx, databaseURL()) }

// MigrateDefault is Migrate for the same database as OpenDefault.
func MigrateDefault(ctx context.Context) (from, to int, err error) {
	return Migrate(ctx, databaseURL())
}

func databaseURL() string {
	if url := os.Getenv("SALINE_DATABASE_URL"); url != "" {
		return url
	}
	return DefaultURL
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
