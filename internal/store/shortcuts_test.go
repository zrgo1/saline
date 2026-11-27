package store

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"saline/internal/corpus"
	"saline/internal/statement"
)

// A search with a vector skips most of the work, which must not change what it finds.
func TestShortcuts(t *testing.T) {
	ctx, s, random := context.Background(), open(t), rand.New(rand.NewPCG(1, 2))
	query := make([]float32, 1024)
	for i := range query {
		query[i] = float32(2*random.IntN(2) - 1)
	}
	type text struct {
		words      map[string]int
		length     int
		similarity float64
	}
	texts := map[int]text{} // By ordinal.
	var extracted statement.Extracted
	for i := range 800 {
		x, all := text{words: map[string]int{}, length: 5 + random.IntN(30)}, []string{}
		for range x.length {
			// Low numbers are much more common than high ones.
			word := fmt.Sprintf("word%d", int(40*math.Pow(random.Float64(), 4)))
			x.words[word]++
			all = append(all, word)
		}
		st, ordinal := statement.Statement{Name: "Lemma", Text: strings.Join(all, " ")}, i/2+1
		if i%2 == 0 {
			extracted.Statements = append(extracted.Statements, st)
		} else {
			extracted.Paragraphs = append(extracted.Paragraphs, st)
			ordinal = -ordinal
		}
		texts[ordinal] = x
	}
	if err := s.PutPaper(ctx, corpus.Paper{ID: "1", Title: "T"}, extracted); err != nil {
		t.Fatal(err)
	}
	// The longest have no vector.
	found, err := s.Unembedded(ctx, 700)
	if err != nil {
		t.Fatal(err)
	}
	vectors := make([][]float32, len(found))
	for i, r := range found {
		vectors[i] = slices.Clone(query)
		flip := random.IntN(60) // Close together, so that keywords decide.
		for j := range flip {
			vectors[i][j] *= -1
		}
		x := texts[r.Ordinal]
		x.similarity = 1 - float64(flip)/512
		texts[r.Ordinal] = x
	}
	if err := s.PutEmbeddings(ctx, found, vectors); err != nil {
		t.Fatal(err)
	}

	words := []string{"word0", "word1", "word3", "word9", "word20", "word33", "word38"}
	for _, kind := range []string{"", "statement", "paragraph"} {
		// With a high Match, keywords alone can bring a statement to the top.
		for _, match := range []float64{0, 0.3, 1, 5} {
			s.Ranking.Match = match
			size, length, containing := 0.0, 0.0, map[string]float64{}
			for ordinal, x := range texts {
				if kind == "statement" && ordinal < 0 {
					continue
				}
				size++
				length += float64(x.length)
				for word := range x.words {
					containing[word]++
				}
			}
			var want []float64
			for ordinal, x := range texts {
				if kind == "statement" && ordinal < 0 || kind == "paragraph" && ordinal > 0 {
					continue
				}
				score, total := 0.0, 0.0
				for _, word := range words {
					rarity, n := math.Log(1+(size-containing[word]+0.5)/(containing[word]+0.5)), float64(x.words[word])
					total += rarity
					score += rarity * n / (n + 1.2*(0.25+0.75*float64(x.length)/(length/size)))
				}
				score = x.similarity + match*score/total
				if ordinal < 0 {
					score -= s.Ranking.ParagraphLoss
				}
				want = append(want, score)
			}
			slices.Sort(want)
			slices.Reverse(want)
			got, err := s.Search(ctx, Query{Text: strings.Join(words, " "), Vector: query, Kind: kind, Limit: 20})
			if err != nil || len(got) != 20 {
				t.Fatalf("%d results, %v", len(got), err)
			}
			for i, r := range got {
				if math.Abs(r.Score-want[i]) > 1e-9 {
					t.Errorf("kind %q, match %v: score %d is %v, want %v", kind, match, i, r.Score, want[i])
				}
			}
		}
	}
}

func TestTermsStayCounted(t *testing.T) {
	ctx, s := context.Background(), open(t)
	put := func(id string, texts ...string) {
		t.Helper()
		var x statement.Extracted
		for _, text := range texts {
			x.Statements = append(x.Statements, statement.Statement{Name: "Lemma", Text: text})
			x.Paragraphs = append(x.Paragraphs, statement.Statement{Name: "Paragraph", Text: text + " plain"})
		}
		if err := s.PutPaper(ctx, corpus.Paper{ID: id, Title: "Graphs"}, x); err != nil {
			t.Fatal(err)
		}
	}
	put("1", "red green", "red blue")
	put("2", "red")
	put("1", "green green", "yellow")
	put("2")
	var wrong, used int
	err := s.pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE coalesce(t.statements, 0) <> coalesce(n.statements, 0) OR coalesce(t.paragraphs, 0) <> coalesce(n.paragraphs, 0)),
			count(n.term)
		FROM terms t FULL JOIN (
			SELECT term, count(*) FILTER (WHERE statement_id > 0) AS statements, count(*) FILTER (WHERE statement_id < 0) AS paragraphs
			FROM occurrences GROUP BY term
		) AS n USING (term)`).Scan(&wrong, &used)
	if err != nil || wrong != 0 || used < 4 {
		t.Errorf("%d of %d words are miscounted, %v", wrong, used, err)
	}
}
