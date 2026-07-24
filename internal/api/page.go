package api

import (
	"bytes"
	_ "embed"
	"errors"
	"html/template"
	"net/http"
	"strings"

	"saline/internal/store"
)

//go:embed page.html
var pageHTML string

//go:embed copy.js
var copyJS []byte

var page = template.Must(template.New("page").Funcs(template.FuncMap{
	"authors": authors,
	"oneLine": func(s string) string { return strings.Join(strings.Fields(s), " ") },
	"preview": func(s string) string {
		const limit = 1000
		if runes := []rune(strings.TrimSpace(s)); len(runes) > limit {
			return string(runes[:limit]) + " …"
		}
		return strings.TrimSpace(s)
	},
	"license": func(url string) string {
		if strings.Contains(url, "creativecommons.org/licenses/by/4.0") {
			return "CC BY 4.0"
		}
		return "License"
	},
}).Parse(pageHTML))

// pageData is what page.html shows. Error is set instead of the results.
type pageData struct {
	Endpoint string
	Query    string
	Kind     string
	Kinds    []kindOption
	Examples []example
	Error    string
	Results
}

type kindOption struct{ Value, Label string }

type example struct{ Query, Kind string }

var kindOptions = []kindOption{{"", "Everything"}, {"statement", "Statements"}, {"algorithm", "Algorithms"}, {"paragraph", "Paragraphs"}}

var examples = []example{
	{"temporal spanner with few edges", ""},
	{"when does benign overfitting fail", ""},
	{"peeling for the densest directed subgraph", "algorithm"},
}

// home is the page for people. It shows how to connect an agent, and what that
// agent would find.
func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	params := r.URL.Query()
	data := pageData{
		Endpoint: endpoint(r), Query: strings.TrimSpace(params.Get("q")), Kind: params.Get("kind"), Kinds: kindOptions,
		Examples: examples,
	}
	status := http.StatusOK
	if data.Query != "" {
		results, err := s.search(r.Context(), store.Query{Text: data.Query, Kind: data.Kind, Limit: 5})
		var bad requestError
		switch {
		case errors.As(err, &bad):
			status, data.Error = http.StatusBadRequest, "That did not work: "+err.Error()+"."
		case err != nil:
			status, data.Error = http.StatusInternalServerError, "Search is not working right now. Please try again in a minute."
		}
		data.Results = results
	}
	var out bytes.Buffer
	if err := page.Execute(&out, data); err != nil {
		s.Log.Error("cannot write the page", "error", err)
		http.Error(w, errInternal.Error(), http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(status)
	out.WriteTo(w)
}

// endpoint is the address of /mcp as the visitor reached this server. In
// production, HTTPS ends at a proxy in front.
func endpoint(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + r.Host + "/mcp"
}
