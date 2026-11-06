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

// searchSQL finds the best matches by keywords, or by vectors as well.
//
// The sums have a fixed order because floating-point rounding depends on it, and
// could otherwise reorder equal results.
//
// @paragraphs is true to include paragraphs. Without them, all counts are over
// statements alone, so paragraphs have no effect on how statements rank. The filter
// is a condition on id, which only leaves results out.
func searchSQL(hybrid bool, filter string) string {
	ranking := keywordRanking
	if hybrid {
		ranking = hybridRanking
	}
	return `
	WITH words AS (
		SELECT lexeme AS term FROM unnest(to_tsvector('english', @text))
	), totals AS (
		SELECT coalesce(sum(statements + CASE WHEN @paragraphs THEN paragraphs ELSE 0 END), 0)::numeric AS size,
			sum(statements_length + CASE WHEN @paragraphs THEN paragraphs_length ELSE 0 END) AS length
		FROM papers
	), corpus AS MATERIALIZED (
		SELECT size::float8 AS size, greatest(length / nullif(size, 0), 1)::float8 AS average_length FROM totals
	), matches AS MATERIALIZED (
		SELECT term, statement_id AS id, length,
			@title::float8 * title + @body::float8 * body + @paper_title::float8 * paper_title + @name::float8 * name AS frequency
		FROM occurrences JOIN words USING (term)
		WHERE @paragraphs OR statement_id > 0
	), rarity AS MATERIALIZED (
		SELECT term, ln(1 + (size - containing + 0.5) / (containing + 0.5)) * (@k1::float8 + 1) AS highest
		FROM (SELECT term, count(*) AS containing FROM matches GROUP BY term) AS counts CROSS JOIN corpus
	), keywords AS MATERIALIZED (
		SELECT id, score, score / (SELECT sum(highest ORDER BY term COLLATE "C") FROM rarity) AS share
		FROM (
			SELECT id, sum(
				highest * frequency /
				(frequency + @k1::float8 * (1 - @b::float8 + @b::float8 * length / average_length))
				ORDER BY term COLLATE "C"
			) AS score
			FROM matches JOIN rarity USING (term) CROSS JOIN corpus
			WHERE frequency > 0 AND ` + filter + `
			GROUP BY id
		) AS scores
	), ` + strings.Replace(ranking, "@filter", filter, 1) + `
	SELECT ` + resultColumns + `, r.score
	FROM ranked r
	JOIN statements s ON s.id = r.id
	JOIN papers p ON p.id = s.paper_id
	ORDER BY r.score DESC, r.id`
}

const keywordRanking = `ranked AS (
		SELECT id, CASE WHEN id > 0 THEN score ELSE @paragraph_share::float8 * score END AS score
		FROM keywords
		ORDER BY score DESC, id LIMIT @limit
	)`

// shortcut: this compares the query with every vector, which is exact. Add an
// HNSW index when that is too slow.
//
// The full join also finds statements that have no vector. Postgres cannot tell how
// many keyword matches there are, and other joins let it look them up one by one.
// The inner SELECT makes it read the query vector once, not once per row.
const hybridRanking = `near AS (
		SELECT id, 1 - (vector <=> (SELECT @vector::text::halfvec)) AS similarity
		FROM (SELECT statement_id AS id, vector FROM vectors) AS vectors
		WHERE (@paragraphs OR id > 0) AND @filter
	), ranked AS (
		SELECT id, coalesce(similarity, 0) + coalesce(@match::float8 * share, 0)
			- CASE WHEN id > 0 THEN 0 ELSE @paragraph_loss::float8 END AS score
		FROM near FULL JOIN keywords USING (id)
		ORDER BY score DESC, id LIMIT @limit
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
	filter := "true"
	switch kind {
	case "", "statement":
	case "paragraph":
		filter = "id < 0"
	default:
		filter = "id IN (SELECT id FROM statements WHERE lower(name) = lower(@kind))"
	}
	if q.Paper != "" {
		filter += " AND id IN (SELECT id FROM statements WHERE paper_id = @paper)"
	}
	rows, err := s.pool.Query(ctx, searchSQL(q.Vector != nil, filter), pgx.NamedArgs{
		"text": searchText(q.Text), "vector": vectorText(q.Vector), "limit": q.Limit,
		"kind": kind, "paper": clean(q.Paper), "paragraphs": kind == "" || kind == "paragraph",
		"title": s.Ranking.Title, "body": s.Ranking.Body, "paper_title": s.Ranking.PaperTitle, "name": s.Ranking.Name,
		"k1": s.Ranking.K1, "b": s.Ranking.B, "match": s.Ranking.Match,
		"paragraph_loss": s.Ranking.ParagraphLoss, "paragraph_share": s.Ranking.ParagraphShare,
	})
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
		WHERE NOT EXISTS (SELECT FROM vectors v WHERE v.statement_id = s.id)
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
			INSERT INTO vectors (statement_id, vector)
			SELECT s.id, $3::text::halfvec
			FROM statements s JOIN papers p ON p.id = s.paper_id
			WHERE s.paper_id = $1 AND s.ordinal = $2
				AND p.title = $4 AND s.name = $5 AND s.title = $6 AND s.expanded = $7
			ON CONFLICT (statement_id) DO UPDATE SET vector = excluded.vector`,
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
