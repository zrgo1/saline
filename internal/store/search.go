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

// How often a word occurs in a statement, and what that adds to the BM25 score.
const (
	frequencySQL = `@title::float8 * title + @body::float8 * body + @paper_title::float8 * paper_title + @name::float8 * name`
	wordScoreSQL = `highest * frequency / (frequency + @k1::float8 * (1 - @b::float8 + @b::float8 * length / average_length))`
	lossSQL      = `CASE WHEN id > 0 THEN 0 ELSE @paragraph_loss::float8 END`
)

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
	WITH totals AS (
		SELECT coalesce(sum(statements + CASE WHEN @paragraphs THEN paragraphs ELSE 0 END), 0)::numeric AS size,
			sum(statements_length + CASE WHEN @paragraphs THEN paragraphs_length ELSE 0 END) AS length
		FROM papers
	), corpus AS MATERIALIZED (
		SELECT size::float8 AS size, greatest(length / nullif(size, 0), 1)::float8 AS average_length FROM totals
	), words AS MATERIALIZED (
		SELECT term, containing, ln(1 + (size - containing + 0.5) / (containing + 0.5)) * (@k1::float8 + 1) AS highest
		FROM (
			SELECT term, statements + CASE WHEN @paragraphs THEN paragraphs ELSE 0 END AS containing
			FROM unnest(to_tsvector('english', @text)) JOIN terms ON term = lexeme
		) AS counts CROSS JOIN corpus
		WHERE containing > 0
	), total AS MATERIALIZED (
		SELECT sum(highest ORDER BY term COLLATE "C") AS highest FROM words
	), ` + strings.ReplaceAll(ranking, "@filter", filter) + `
	SELECT ` + resultColumns + `, r.score
	FROM ranked r
	JOIN statements s ON s.id = r.id
	JOIN papers p ON p.id = s.paper_id
	ORDER BY r.score DESC, r.id`
}

const keywordRanking = `ranked AS (
		SELECT id, CASE WHEN id > 0 THEN score ELSE @paragraph_share::float8 * score END AS score
		FROM (
			SELECT id, sum(` + wordScoreSQL + ` ORDER BY term COLLATE "C") AS score
			FROM words CROSS JOIN corpus CROSS JOIN LATERAL (
				SELECT statement_id AS id, length, ` + frequencySQL + ` AS frequency
				FROM occurrences WHERE occurrences.term = words.term
			) AS o
			WHERE frequency > 0 AND (@paragraphs OR id > 0) AND @filter
			GROUP BY id
		) AS scores
		ORDER BY score DESC, id LIMIT @limit
	)`

// hybridRanking ranks as if it scored everything, but skips what cannot matter:
//
//  1. The codes give the 1,000 vectors nearest to the query, roughly, and the
//     vectors themselves the nearest 200 of those. All 200 are scored. The last
//     place among the best of them is the bar that anything else has to clear.
//  2. The others are less similar than those 200, so they need a large share of
//     the keywords. Common words add too little to that, so only statements with
//     one of the rare words are looked at.
//  3. Few of these can clear the bar even if they had every common word too. Only
//     they are scored in full.
//
// The first step is the only one that can lose a result. corpus/README.md has
// the comparison. A statement without a vector has a similarity of 0.
const hybridRanking = `question AS MATERIALIZED (
		SELECT vector, binary_quantize(vector)::bit(1024) AS code FROM (SELECT @vector::text::halfvec AS vector) AS q
	), near AS MATERIALIZED (
		SELECT id, 1 - (vector <=> (SELECT vector FROM question)) AS similarity
		FROM (
			SELECT id FROM (SELECT statement_id AS id, code FROM codes) AS codes
			WHERE (@paragraphs OR id > 0) AND @filter
			ORDER BY code <~> (SELECT code FROM question) LIMIT 1000
		) AS c JOIN vectors ON statement_id = id
		ORDER BY similarity DESC, id LIMIT 200
	), first AS MATERIALIZED (
		SELECT id, similarity + @match::float8 * coalesce(share, 0) - ` + lossSQL + ` AS score
		FROM near LEFT JOIN ` + sharesNear + ` USING (id)
	), bar AS MATERIALIZED (
		-- A little lower, since sums in another order round differently.
		SELECT (SELECT score FROM first ORDER BY score DESC OFFSET @limit - 1 LIMIT 1) - 1e-9 AS score,
			CASE WHEN count(*) < 200 THEN 0 ELSE greatest(min(similarity), 0) END AS similarity
		FROM near
	), split AS MATERIALIZED (
		SELECT term, w.highest, up_to_here,
			bar.similarity + @match::float8 * up_to_here / total.highest < bar.score IS TRUE AS common
		FROM (SELECT *, sum(highest) OVER (ORDER BY containing DESC, term ROWS UNBOUNDED PRECEDING) AS up_to_here FROM words) AS w, total, bar
	), rare AS MATERIALIZED (
		SELECT id, (score + (SELECT coalesce(max(up_to_here), 0) FROM split WHERE common)) / total.highest AS highest_share
		FROM (
			SELECT id, sum(` + wordScoreSQL + `) AS score
			FROM split CROSS JOIN corpus CROSS JOIN LATERAL (
				SELECT statement_id AS id, length, ` + frequencySQL + ` AS frequency
				FROM occurrences WHERE occurrences.term = split.term
			) AS o
			WHERE NOT common AND frequency > 0 AND (@paragraphs OR id > 0)
			GROUP BY id
		) AS scores, total
	), possible AS MATERIALIZED (
		SELECT id, highest_share, coalesce(1 - (vector <=> (SELECT vector FROM question)), 0) AS similarity
		FROM (
			SELECT id, highest_share FROM rare, bar
			WHERE (bar.similarity + @match::float8 * highest_share - ` + lossSQL + ` < bar.score) IS NOT TRUE
				AND id NOT IN (SELECT id FROM near) AND @filter
		) AS p LEFT JOIN vectors ON statement_id = id
	), others AS MATERIALIZED (
		SELECT id, possible.similarity FROM possible, bar
		WHERE (possible.similarity + @match::float8 * highest_share - ` + lossSQL + ` < bar.score) IS NOT TRUE
	), ranked AS (
		SELECT id, score FROM first
		UNION ALL
		SELECT id, similarity + @match::float8 * share - ` + lossSQL + ` FROM others JOIN ` + sharesOthers + ` USING (id)
		ORDER BY score DESC, id LIMIT @limit
	)`

// The share of the query that the keywords of some statements match.
const (
	sharesNear   = sharesStart + `near` + sharesEnd
	sharesOthers = sharesStart + `others` + sharesEnd
	sharesStart  = `(
			SELECT id, sum(` + wordScoreSQL + ` ORDER BY term COLLATE "C") / (SELECT highest FROM total) AS share
			FROM words CROSS JOIN corpus CROSS JOIN LATERAL (
				SELECT statement_id AS id, length, ` + frequencySQL + ` AS frequency
				FROM occurrences WHERE occurrences.term = words.term AND statement_id = ANY ((SELECT array_agg(id) FROM `
	sharesEnd = `)::integer[])
			) AS o
			WHERE frequency > 0
			GROUP BY id
		) AS shares`
)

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
			WITH new AS (
				INSERT INTO vectors (statement_id, vector)
				SELECT s.id, $3::text::halfvec
				FROM statements s JOIN papers p ON p.id = s.paper_id
				WHERE s.paper_id = $1 AND s.ordinal = $2
					AND p.title = $4 AND s.name = $5 AND s.title = $6 AND s.expanded = $7
				ON CONFLICT (statement_id) DO UPDATE SET vector = excluded.vector
				RETURNING statement_id, vector
			)
			INSERT INTO codes SELECT statement_id, binary_quantize(vector) FROM new
			ON CONFLICT (statement_id) DO UPDATE SET code = excluded.code`,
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
