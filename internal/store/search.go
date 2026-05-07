package store

import (
	"context"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Ranking holds the search parameters.
//
// Keywords are scored with BM25. A word's frequency in a statement is a
// weighted sum over fields, as in the simple form of BM25F. K1 controls how
// soon repeats stop helping, and B how much long statements are held back, from
// 0 to 1.
//
// With a query vector, the score is the cosine similarity plus Match times the
// share of the query that the keywords match. That share is the BM25 score
// divided by the highest score the query could get. It is near 1 for a rare
// name found exactly and small for a long question, which is where vectors do
// better.
//
// Paragraphs are held back a little when they compete with statements. Otherwise
// text that only announces a theorem often ranks above it.
type Ranking struct {
	K1, B float64

	Title      float64 // The statement's own title.
	Body       float64
	PaperTitle float64
	Name       float64 // Words such as "lemma".

	Match float64

	ParagraphLoss  float64 // Taken from a paragraph's score with a query vector.
	ParagraphShare float64 // Multiplies it without one.
}

// DefaultRanking uses the common values of K1 and B. corpus/README.md explains
// how the last three were chosen.
var DefaultRanking = Ranking{K1: 1.2, B: 0.75, Title: 2, Body: 1, PaperTitle: 0.5, Name: 0.5, Match: 0.3, ParagraphLoss: 0.05, ParagraphShare: 0.75}

// keywordScores defines the relation keywords (paper_id, ordinal, score,
// share).
//
// MATERIALIZED makes sure the corpus is counted once per query and not once per
// match. Reading all lengths at once is faster than finding one for each match. The
// sums have a fixed order because floating-point rounding depends on
// it, and could otherwise reorder equal results.
//
// $11 is true to include paragraphs. Without them, all counts are over statements
// alone, so paragraphs have no effect on how statements rank.
const keywordScores = `
	WITH words AS (
		SELECT lexeme AS term FROM unnest(to_tsvector('english', $1))
	), lengths AS MATERIALIZED (
		SELECT paper_id, ordinal, length FROM statements WHERE $11 OR ordinal > 0
	), corpus AS MATERIALIZED (
		SELECT count(*)::float8 AS size, greatest(avg(length), 1)::float8 AS average_length FROM lengths
	), matches AS MATERIALIZED (
		SELECT term, paper_id, ordinal,
			$3::float8 * title + $4::float8 * body + $5::float8 * paper_title + $6::float8 * name AS frequency,
			count(*) OVER (PARTITION BY term) AS containing
		FROM postings JOIN words USING (term)
		WHERE $11 OR ordinal > 0
	), rarity AS MATERIALIZED (
		SELECT term, ln(1 + (size - containing + 0.5) / (containing + 0.5)) * ($7::float8 + 1) AS highest
		FROM (SELECT DISTINCT term, containing FROM matches) AS counts CROSS JOIN corpus
	), keywords AS MATERIALIZED (
		SELECT paper_id, ordinal, score, score / (SELECT sum(highest ORDER BY term COLLATE "C") FROM rarity) AS share
		FROM (
			SELECT paper_id, ordinal, sum(
				highest * frequency /
				(frequency + $7::float8 * (1 - $8::float8 + $8::float8 * length / average_length))
				ORDER BY term COLLATE "C"
			) AS score
			FROM matches JOIN rarity USING (term) JOIN lengths USING (paper_id, ordinal) CROSS JOIN corpus
			WHERE frequency > 0 AND ($9 = '' OR paper_id = $9)
			GROUP BY paper_id, ordinal
		) AS scores
	)`

// ofKind keeps statements with a printed name. An empty name keeps them all.
const ofKind = `($10 = '' OR (paper_id, ordinal) IN (SELECT paper_id, ordinal FROM statements WHERE lower(name) = lower($10)))`

const keywordRanking = keywordScores + `, ranked AS (
		SELECT paper_id, ordinal, CASE WHEN ordinal > 0 THEN score ELSE $12::float8 * score END AS score
		FROM keywords WHERE ` + ofKind + `
		ORDER BY score DESC, paper_id, ordinal LIMIT $2
	)`

// shortcut: this compares the query with every vector, which is exact. Add an
// HNSW index when that is too slow.
//
// It adds up a list of partial scores because Postgres cannot tell how many
// keyword matches there are, and joined them to the vectors one by one. The
// inner SELECT makes it read the query vector once, not once per row.
const hybridRanking = keywordScores + `, ranked AS (
		SELECT paper_id, ordinal, sum(part) - CASE WHEN ordinal > 0 THEN 0 ELSE $14::float8 END AS score
		FROM (
			SELECT paper_id, ordinal, 1 - (vector <=> (SELECT $12::text::halfvec)) AS part FROM embeddings
			WHERE ($9 = '' OR paper_id = $9) AND ($11 OR ordinal > 0)
			UNION ALL
			SELECT paper_id, ordinal, $13::float8 * share FROM keywords
		) AS parts
		WHERE ` + ofKind + `
		GROUP BY paper_id, ordinal
		ORDER BY score DESC, paper_id, ordinal LIMIT $2
	)`

// Query is a search request. Only Text and Limit are required.
type Query struct {
	Text   string
	Vector []float32 // Made from Text by the embedding model.
	Paper  string    // An arXiv identifier without the version.

	// A printed name such as "Algorithm", in any case. "Statement" stands for
	// every kind of statement, and "paragraph" for ordinary text. An empty kind
	// means both.
	Kind string

	Limit int
}

// Search returns the best matches.
//
// With a nil vector, a statement matches if it shares any word with the query.
// The score adds up over shared words, and a word that few statements contain
// counts for more. With a vector, every statement that has one is ranked, and the
// others are found by keywords alone.
//
// Paper only leaves results out, and so does Kind among statements. The scores of
// the others stay the same.
func (s *Store) Search(ctx context.Context, q Query) ([]Result, error) {
	kind := strings.ToLower(clean(q.Kind))
	paragraphs := kind == "" || kind == "paragraph"
	if kind == "statement" {
		kind = ""
	}
	ranking := keywordRanking
	args := []any{searchText(q.Text), q.Limit, s.Ranking.Title, s.Ranking.Body, s.Ranking.PaperTitle, s.Ranking.Name,
		s.Ranking.K1, s.Ranking.B, clean(q.Paper), kind, paragraphs}
	if q.Vector != nil {
		ranking = hybridRanking
		args = append(args, vectorText(q.Vector), s.Ranking.Match, s.Ranking.ParagraphLoss)
	} else {
		args = append(args, s.Ranking.ParagraphShare)
	}
	rows, err := s.pool.Query(ctx, ranking+`
		SELECT `+resultColumns+`, r.score
		FROM ranked r
		JOIN statements s USING (paper_id, ordinal)
		JOIN papers p ON p.id = r.paper_id
		ORDER BY r.score DESC, r.paper_id, r.ordinal`, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[Result])
}

// Unembedded returns statements that have no vector yet, shortest first so that
// a batch holds texts of similar length.
func (s *Store) Unembedded(ctx context.Context, limit int) ([]Result, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+resultColumns+`, 0::float8 AS score
		FROM statements s JOIN papers p ON p.id = s.paper_id
		WHERE NOT EXISTS (SELECT FROM embeddings e WHERE e.paper_id = s.paper_id AND e.ordinal = s.ordinal)
		ORDER BY length(s.expanded), s.paper_id, s.ordinal LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[Result])
}

// PutEmbeddings stores one vector for each statement. It leaves out those that
// were replaced since Unembedded returned them.
func (s *Store) PutEmbeddings(ctx context.Context, statements []Result, vectors [][]float32) error {
	batch := &pgx.Batch{}
	for i, st := range statements {
		batch.Queue(`
			INSERT INTO embeddings (paper_id, ordinal, vector)
			SELECT s.paper_id, s.ordinal, $3::text::halfvec
			FROM statements s JOIN papers p ON p.id = s.paper_id
			WHERE s.paper_id = $1 AND s.ordinal = $2
				AND p.title = $4 AND s.name = $5 AND s.title = $6 AND s.expanded = $7
			ON CONFLICT (paper_id, ordinal) DO UPDATE SET vector = excluded.vector`,
			st.PaperID, st.Ordinal, vectorText(vectors[i]), st.PaperTitle, st.Name, st.Title, st.Expanded)
	}
	return s.pool.SendBatch(ctx, batch).Close()
}

// vectorText writes a vector the way pgvector reads it.
func vectorText(vector []float32) string {
	out := []byte{'['}
	for i, x := range vector {
		if i > 0 {
			out = append(out, ',')
		}
		out = strconv.AppendFloat(out, float64(x), 'g', -1, 32)
	}
	return string(append(out, ']'))
}
