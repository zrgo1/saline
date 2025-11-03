package eval

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestSearchScore(t *testing.T) {
	q := Query{Relevant: []string{"b", "c"}}
	var s SearchScore
	for _, tc := range []struct {
		results []string
		rank    int
	}{
		{[]string{"b", "c"}, 1},
		{[]string{"a", "c", "b"}, 2},
		{[]string{"a"}, 0},
		{nil, 0},
	} {
		if got := q.Rank(tc.results); got != tc.rank {
			t.Errorf("Rank(%q) = %d, want %d", tc.results, got, tc.rank)
		}
		s.Add(tc.rank)
	}
	s.Add(10)
	s.Add(11)
	if s.Queries != 6 || s.Hit1 != 1 || s.Hit3 != 2 || s.Hit10 != 3 || math.Abs(s.MRR()-1.6/6) > 1e-9 {
		t.Errorf("got %+v, MRR %f", s, s.MRR())
	}
	if (SearchScore{}).MRR() != 0 {
		t.Error("empty score is not zero")
	}
}

func TestReadQueries(t *testing.T) {
	name := filepath.Join(t.TempDir(), "q.json")
	for content, ok := range map[string]bool{
		`[{"id":"1","split":"dev","query":"q","relevant":["a"]}]`: true,
		`[{"id":"1","split":"dev","query":"q","relevant":[]}]`:    false,
		`[{"id":"1","split":"x","query":"q","relevant":["a"]}]`:   false,
		`{`: false,
	} {
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadQueries(name); (err == nil) != ok {
			t.Errorf("%s: %v", content, err)
		}
	}
	if _, err := ReadQueries(name + "x"); err == nil {
		t.Error("missing file accepted")
	}
}
