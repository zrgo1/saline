package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"saline/internal/statement"
	"saline/internal/store"
)

type fakeStore struct {
	query store.Query
	fail  bool
}

var lemma = store.Result{
	PaperID: "math/01", Version: 2, PaperTitle: "Trees", Authors: []string{"A", "B"}, License: "cc", AbstractURL: "url",
	Name: "Lemma", Title: "Key", Labels: []string{"lem:k"}, Expanded: `If $a<b$ by \cref{def:t,eq:b,eq:gone}, $\lambda$. Rate: 50\%. \ref{lem:k}`,
	Path: "s/a.tex", Line: 7,
}
var definition = store.Result{PaperID: "math/01", Version: 2, Name: "Definition", Labels: []string{"def:t"}, Expanded: "A tree.", Path: "s/a.tex", Line: 1}

func fakeEmbed(_ context.Context, query string) ([]float32, error) {
	if query == "offline" {
		return nil, errors.New("connection refused")
	}
	return []float32{1}, nil
}

func (f *fakeStore) Ping(context.Context) error {
	if f.fail {
		return errors.New("password is hunter2")
	}
	return nil
}

func (f *fakeStore) Search(_ context.Context, q store.Query) ([]store.Result, error) {
	f.query = q
	if f.fail {
		return nil, errors.New("password is hunter2")
	}
	if q.Text == "nothing" {
		return nil, nil
	}
	return []store.Result{lemma}, nil
}

func (f *fakeStore) Get(_ context.Context, key string) (store.Detail, error) {
	if key != lemma.Key() {
		return store.Detail{}, store.ErrNotFound
	}
	return store.Detail{Result: lemma, Before: "Let $a$ be the size.", After: "This is tight."}, nil
}

func (f *fakeStore) WithLabels(_ context.Context, paper string, labels []string) ([]store.Result, error) {
	if paper != "math/01" || !slices.Equal(labels, []string{"def:t", "eq:b", "eq:gone"}) {
		return nil, errors.New("unexpected labels")
	}
	return []store.Result{definition}, nil
}

func (f *fakeStore) Equations(_ context.Context, paper string, labels []string) ([]statement.Equation, error) {
	if paper != "math/01" || !slices.Equal(labels, []string{"eq:b", "eq:gone"}) {
		return nil, errors.New("unexpected labels")
	}
	return []statement.Equation{{Labels: []string{"eq:a", "eq:b"}, Text: "where $b=2$"}}, nil
}

func TestHTTP(t *testing.T) {
	db := &fakeStore{}
	h := (&Server{Store: db, Log: slog.New(slog.DiscardHandler), Embed: fakeEmbed}).Handler()
	for _, tc := range []struct {
		url    string
		status int
		want   string // Part of the body.
	}{
		{"/v1/search?q=tree", 200, `"text":"If $a<b$ by`}, // No \u003c.
		{"/v1/search?q=nothing", 200, `{"results":[],"keywords_only":false}`},
		{"/v1/search?q=offline", 200, `"keywords_only":true`},
		{"/v1/search", 400, "query is empty"},
		{"/v1/search?q=" + strings.Repeat("a", maxQuery+1), 400, "longer than"},
		{"/v1/search?q=a&limit=0", 400, "limit must be"},
		{"/v1/search?q=a&limit=51", 400, "limit must be"},
		{"/v1/search?q=a&limit=x", 400, "limit must be"},
		{"/v1/statements/math/01v2/s/a.tex:7", 200, `"unresolved_labels":["eq:gone"]`},
		{"/v1/statements/other", 404, "not found"},
		{"/v2", 404, ""},
		{"/healthz", 200, ""},
		{"/readyz", 200, ""},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", tc.url, nil))
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.want) {
			t.Errorf("%.60s: got %d %s", tc.url, w.Code, w.Body)
		}
	}

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/v1/search?q=a&paper=math/01v2&kind=algorithm&limit=3", nil))
	if db.query.Paper != "math/01" || db.query.Kind != "algorithm" || db.query.Limit != 3 || db.query.Vector == nil {
		t.Errorf("store got paper %q, limit %d", db.query.Paper, db.query.Limit)
	}
	var detail Detail
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/v1/statements/"+lemma.Key(), nil))
	if err := json.Unmarshal(w.Body.Bytes(), &detail); err != nil || len(detail.References) != 1 || detail.References[0].ID != definition.Key() ||
		detail.Before != "Let $a$ be the size." || detail.After != "This is tight." ||
		len(detail.Equations) != 1 || detail.Equations[0].Text != "where $b=2$" {
		t.Errorf("detail: got %s, %v", w.Body, err)
	}

	db.fail = true
	for url, status := range map[string]int{"/v1/search?q=a": 500, "/readyz": 503, "/healthz": 200} {
		w = httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", url, nil))
		if w.Code != status || strings.Contains(w.Body.String(), "hunter2") {
			t.Errorf("%s without a database: got %d %s", url, w.Code, w.Body)
		}
	}
}

func TestMCP(t *testing.T) {
	ctx := context.Background()
	db := &fakeStore{}
	s := &Server{Store: db, Log: slog.New(slog.DiscardHandler), Embed: fakeEmbed}
	web := httptest.NewServer(s.Handler())
	defer web.Close()
	local, remote := mcp.NewInMemoryTransports()
	if _, err := s.MCP().Connect(ctx, remote, nil); err != nil {
		t.Fatal(err)
	}

	for name, transport := range map[string]mcp.Transport{
		"direct": local,
		"http":   &mcp.StreamableClientTransport{Endpoint: web.URL + "/mcp"},
	} {
		db.fail = false
		session, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, transport, nil)
		if err != nil {
			t.Fatal(name, err)
		}
		tools, err := session.ListTools(ctx, nil)
		if err != nil || len(tools.Tools) != 2 {
			t.Errorf("%s: tools: %v, %v", name, tools, err)
		}
		call := func(tool string, args map[string]any, isError bool, want ...string) {
			t.Helper()
			res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
			if err != nil {
				t.Errorf("%s: %s %v: %v", name, tool, args, err)
				return
			}
			got := res.Content[0].(*mcp.TextContent).Text
			if res.IsError != isError || res.StructuredContent != nil {
				t.Errorf("%s: %s %v: error %t, structured %v: %s", name, tool, args, res.IsError, res.StructuredContent, got)
			}
			for _, part := range want {
				if !strings.Contains(got, part) {
					t.Errorf("%s: %s %v: no %q in %s", name, tool, args, part, got)
				}
			}
		}
		call("search_statements", map[string]any{"query": "tree"}, false,
			"## Lemma (Key)\nid: math/01v2/s/a.tex:7\npaper: Trees, by A; B\ndate: unknown\nlink: url (license: cc)", `$a<b$`, `$\lambda$`, `50\%`, "\n\n"+nextStep)
		call("search_statements", map[string]any{"query": "nothing", "paper": "1", "kind": "lemma"}, false,
			"No statements match. The paper may not be indexed. Try without kind, since papers name things differently.")
		call("search_statements", map[string]any{"query": "offline"}, false, "only exact words were matched", "## Lemma")
		call("search_statements", map[string]any{"query": " "}, true, "query is empty")
		call("search_statements", map[string]any{}, true, "query")
		call("get_statement", map[string]any{"id": lemma.Key()}, false,
			"\n\n# Text before it in the paper\n\nLet $a$", "\n\n# Text after it in the paper\n\nThis is", "# Statements it refers to\n\n## Definition",
			"with the text around them\n\n## eq:a, eq:b\n\nwhere $b=2$", "not indexed: eq:gone", `50\%`)
		call("get_statement", map[string]any{"id": "x"}, true, "use an id from search_statements")
		db.fail = true
		call("search_statements", map[string]any{"query": "tree"}, true, "internal error")
		session.Close()
	}
}

func TestMCPRejectsOtherSites(t *testing.T) {
	h := (&Server{Store: &fakeStore{}, Log: slog.New(slog.DiscardHandler)}).Handler()
	r := httptest.NewRequest("POST", "/mcp", strings.NewReader("{}"))
	r.Header.Set("Origin", "https://other.example")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Errorf("got %d", w.Code)
	}
}

func TestCut(t *testing.T) {
	if got := cut("éé", 2); got != "éé" {
		t.Errorf("short: got %q", got)
	}
	if got := cut("ééé", 2); !strings.HasPrefix(got, "éé\n[cut") {
		t.Errorf("long: got %q", got)
	}
	if got := cut("ééé", 0); got != "ééé" {
		t.Errorf("no limit: got %q", got)
	}
}
