// Package api serves statement search over HTTP and MCP.
package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"

	"saline/internal/statement"
	"saline/internal/store"
)

const (
	defaultLimit = 10
	maxLimit     = 50
	maxQuery     = 2000 // Bytes.
)

// Store is the part of store.Store that the API needs.
type Store interface {
	Ping(ctx context.Context) error
	Search(ctx context.Context, q store.Query) ([]store.Result, error)
	Get(ctx context.Context, key string) (store.Detail, error)
	WithLabels(ctx context.Context, paperID string, labels []string) ([]store.Result, error)
	Equations(ctx context.Context, paperID string, labels []string) ([]statement.Equation, error)
}

// Server answers requests from either protocol.
type Server struct {
	Store Store
	Log   *slog.Logger

	// Embed returns the vector to search with.
	Embed func(ctx context.Context, query string) ([]float32, error)
}

// Statement is a statement as sent to clients.
type Statement struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Title  string   `json:"title"`
	Text   string   `json:"text"`
	Labels []string `json:"labels"`
	Path   string   `json:"path"`
	Line   int      `json:"line"`
	Paper  Paper    `json:"paper"`
	Score  float64  `json:"score,omitempty"`
}

type Paper struct {
	ID      string   `json:"id"`
	Version int      `json:"version"`
	Title   string   `json:"title"`
	Authors []string `json:"authors"`
	License string   `json:"license"`
	URL     string   `json:"url"`

	// The month of the first version, such as "2024-12".
	Submitted string `json:"submitted,omitempty"`
}

// Detail is a statement with what it refers to in the same paper.
type Detail struct {
	Statement

	// The nearest paragraphs in the same section. They often define the symbols
	// that the statement uses.
	Before string `json:"before"`
	After  string `json:"after"`

	References []Statement          `json:"references"`
	Equations  []statement.Equation `json:"equations"`

	// Labels it refers to that are on neither. Most are sections and figures.
	UnresolvedLabels []string `json:"unresolved_labels"`
}

// requestError is a mistake in the request. Its text is safe to show.
type requestError string

func (e requestError) Error() string { return string(e) }

var errInternal = errors.New("internal error")

var versionSuffix = regexp.MustCompile(`v\d+$`)

// Results holds the statements that a search found. KeywordsOnly means that the
// embedding server could not be reached, so differently worded matches are
// missing.
type Results struct {
	Statements   []Statement `json:"results"`
	KeywordsOnly bool        `json:"keywords_only"`
}

// search finds statements. Empty fields mean no filter, and a zero limit means
// the default. It fills in the vector.
func (s *Server) search(ctx context.Context, q store.Query) (Results, error) {
	if q.Limit == 0 {
		q.Limit = defaultLimit
	}
	switch {
	case strings.TrimSpace(q.Text) == "":
		return Results{}, requestError("the query is empty")
	case len(q.Text) > maxQuery:
		return Results{}, requestError(fmt.Sprintf("the query is longer than %d bytes", maxQuery))
	case q.Limit < 1 || q.Limit > maxLimit:
		return Results{}, requestError(fmt.Sprintf("the limit must be from 1 to %d", maxLimit))
	}
	q.Paper = versionSuffix.ReplaceAllString(strings.TrimSpace(q.Paper), "")
	q.Kind = strings.TrimSpace(q.Kind)
	var err error
	q.Vector, err = s.Embed(ctx, q.Text)
	if err != nil && ctx.Err() == nil {
		s.Log.Warn("searching by keywords only", "error", err)
	}
	results, err := s.Store.Search(ctx, q)
	if err != nil {
		return Results{}, s.internal(ctx, "search", err)
	}
	return Results{Statements: convertAll(results), KeywordsOnly: q.Vector == nil}, nil
}

// get returns one statement. It returns store.ErrNotFound for an unknown ID.
func (s *Server) get(ctx context.Context, id string) (Detail, error) {
	result, err := s.Store.Get(ctx, strings.TrimSpace(id))
	if errors.Is(err, store.ErrNotFound) {
		return Detail{}, err
	}
	if err != nil {
		return Detail{}, s.internal(ctx, "get", err)
	}
	detail := Detail{Statement: convert(result.Result), Before: result.Before, After: result.After, References: []Statement{}, Equations: []statement.Equation{}, UnresolvedLabels: []string{}}
	labels := slices.DeleteFunc(statement.References(result.Expanded), func(label string) bool {
		return slices.Contains(result.Labels, label)
	})
	if len(labels) == 0 {
		return detail, nil
	}
	referenced, err := s.Store.WithLabels(ctx, result.PaperID, labels)
	if err != nil {
		return Detail{}, s.internal(ctx, "references", err)
	}
	detail.References = convertAll(referenced)
	labels = slices.DeleteFunc(labels, func(label string) bool {
		return slices.ContainsFunc(referenced, func(r store.Result) bool { return slices.Contains(r.Labels, label) })
	})
	equations, err := s.Store.Equations(ctx, result.PaperID, labels)
	if err != nil {
		return Detail{}, s.internal(ctx, "equations", err)
	}
	detail.Equations = append(detail.Equations, equations...)
	for _, label := range labels {
		if !slices.ContainsFunc(equations, func(e statement.Equation) bool { return slices.Contains(e.Labels, label) }) {
			detail.UnresolvedLabels = append(detail.UnresolvedLabels, label)
		}
	}
	return detail, nil
}

// internal logs an error and returns one that reveals nothing.
func (s *Server) internal(ctx context.Context, operation string, err error) error {
	if ctx.Err() == nil { // Otherwise the client has gone.
		s.Log.Error("request failed", "operation", operation, "error", err)
	}
	return errInternal
}

func convert(r store.Result) Statement {
	return Statement{
		ID: r.Key(), Name: r.Name, Title: r.Title, Text: r.Expanded, Labels: r.Labels, Path: r.Path, Line: r.Line, Score: r.Score,
		Paper: Paper{ID: r.PaperID, Version: r.Version, Title: r.PaperTitle, Authors: r.Authors, License: r.License, URL: r.AbstractURL, Submitted: submitted(r.PaperID)},
	}
}

var newStyleID = regexp.MustCompile(`^(\d{2})(0[1-9]|1[0-2])\.\d{4,5}$`)

// submitted reads the month from an arXiv ID, such as 2412.11303. It returns nothing
// for the IDs used before 2007.
func submitted(id string) string {
	m := newStyleID.FindStringSubmatch(id)
	if m == nil {
		return ""
	}
	return "20" + m[1] + "-" + m[2]
}

func convertAll(results []store.Result) []Statement {
	statements := make([]Statement, len(results))
	for i, r := range results {
		statements[i] = convert(r)
	}
	return statements
}
