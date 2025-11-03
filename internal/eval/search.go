package eval

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
)

// Query is a search with the statements that answer it.
type Query struct {
	ID       string   `json:"id"`
	Split    string   `json:"split"` // dev or test
	Query    string   `json:"query"`
	Relevant []string `json:"relevant"` // Statement keys.
}

// ReadQueries reads a JSON list of queries.
func ReadQueries(name string) ([]Query, error) {
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	var queries []Query
	if err := json.Unmarshal(data, &queries); err != nil {
		return nil, err
	}
	for _, q := range queries {
		if q.Query == "" || len(q.Relevant) == 0 || q.Split != "dev" && q.Split != "test" {
			return nil, fmt.Errorf("query %q is incomplete", q.ID)
		}
	}
	return queries, nil
}

// Rank returns the one-based position of the first relevant result, or 0.
func (q Query) Rank(results []string) int {
	return 1 + slices.IndexFunc(results, func(key string) bool { return slices.Contains(q.Relevant, key) })
}

// SearchScore summarizes the ranks of the first relevant results.
type SearchScore struct {
	Queries            int
	Hit1, Hit3, Hit10  int
	reciprocalRankSums float64
}

// Add records a rank from Rank. Ranks beyond 10 count as misses.
func (s *SearchScore) Add(rank int) {
	s.Queries++
	if rank < 1 || rank > 10 {
		return
	}
	s.Hit10++
	if rank <= 3 {
		s.Hit3++
	}
	if rank == 1 {
		s.Hit1++
	}
	s.reciprocalRankSums += 1 / float64(rank)
}

// MRR is the mean of 1/rank, counting misses as zero.
func (s SearchScore) MRR() float64 {
	if s.Queries == 0 {
		return 0
	}
	return s.reciprocalRankSums / float64(s.Queries)
}
