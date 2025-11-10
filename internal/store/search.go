package store

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Ranking holds the BM25 parameters.
//
// A word's frequency in a statement is a weighted sum over fields, as in the
// simple form of BM25F. K1 controls how soon repeats stop helping, and B how
// much long statements are held back, from 0 to 1.
type Ranking struct {
	K1, B float64

	Title      float64 // The statement's own title.
	Body       float64
	PaperTitle float64
	Name       float64 // Words such as "lemma".
}

// DefaultRanking uses the common values of K1 and B.
var DefaultRanking = Ranking{K1: 1.2, B: 0.75, Title: 2, Body: 1, PaperTitle: 0.5, Name: 0.5}

// Search returns the best keyword matches. A statement matches if it shares
// any word with the query. The score adds up over shared words, and a word
// that few statements contain counts for more.
//
// A nonempty paperID keeps only that paper's statements. Their scores are the
// same as in a search over all papers.
func (s *Store) Search(ctx context.Context, query, paperID string, limit int) ([]Result, error) {
	// shortcut: the average length scans every statement. Store it when the
	// table is large enough for that to show in query times.
	//
	// MATERIALIZED makes sure that happens once per query. Without it, a plan
	// that Postgres reuses between queries did it once per match.
	rows, err := s.pool.Query(ctx, `
		WITH words AS (
			SELECT lexeme AS term FROM unnest(to_tsvector('english', $1))
		), corpus AS MATERIALIZED (
			SELECT count(*)::float8 AS size, greatest(avg(length), 1)::float8 AS average_length FROM statements
		), matches AS (
			SELECT paper_id, ordinal,
				$3::float8 * title + $4::float8 * body + $5::float8 * paper_title + $6::float8 * name AS frequency,
				count(*) OVER (PARTITION BY term) AS containing
			FROM postings JOIN words USING (term)
		), ranked AS (
			SELECT paper_id, ordinal, sum(
				ln(1 + (size - containing + 0.5) / (containing + 0.5)) *
				frequency * ($7::float8 + 1) /
				(frequency + $7::float8 * (1 - $8::float8 + $8::float8 * length / average_length))
			) AS score
			FROM matches JOIN statements USING (paper_id, ordinal) CROSS JOIN corpus
			WHERE frequency > 0 AND ($9 = '' OR paper_id = $9)
			GROUP BY paper_id, ordinal
			ORDER BY score DESC, paper_id, ordinal
			LIMIT $2
		)
		SELECT `+resultColumns+`, r.score
		FROM ranked r
		JOIN statements s USING (paper_id, ordinal)
		JOIN papers p ON p.id = r.paper_id
		ORDER BY r.score DESC, r.paper_id, r.ordinal`,
		searchText(query), limit, s.Ranking.Title, s.Ranking.Body, s.Ranking.PaperTitle, s.Ranking.Name,
		s.Ranking.K1, s.Ranking.B, clean(paperID))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[Result])
}
