package api

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"html/template"
	"io"
	"io/fs"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"saline/internal/latex"
	"saline/internal/store"
)

var (
	//go:embed web/*.html
	templates embed.FS

	//go:embed web/*.css web/*.js web/*.svg web/fonts web/katex
	assets embed.FS

	// assetPath changes with the files, so that browsers can keep them.
	assetPath = "/static/" + assetVersion()
)

func assetVersion() string {
	hash := sha256.New()
	err := fs.WalkDir(assets, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := assets.ReadFile(path)
		io.WriteString(hash, path)
		hash.Write(data)
		return err
	})
	if err != nil {
		panic(err) // The files are part of the program.
	}
	return hex.EncodeToString(hash.Sum(nil))[:12]
}

// webPage is a page of the site. The sidebar lists its sections.
type webPage struct {
	Path, Title, file string
	Formulas          bool // Needs KaTeX.
	Sections          []webSection
	template          *template.Template
}

type webSection struct{ ID, Title string }

var webPages = []webPage{
	{Path: "/", Title: "Search", file: "search.html", Formulas: true, Sections: []webSection{
		{"try", "Try a search"}, {"example", "What your agent gets"},
	}},
	{Path: "/connect", Title: "Connect", file: "connect.html", Sections: []webSection{
		{"claude-code", "Claude Code"}, {"codex", "Codex"}, {"others", "Cursor and others"}, {"ask", "What to ask"}, {"tools", "The two tools"}, {"http", "Without an agent"},
	}},
	{Path: "/benchmarks", Title: "Benchmarks", file: "benchmarks.html", Sections: []webSection{
		{"finding", "Finding the method"}, {"speed", "Speed"}, {"search", "Search quality"}, {"reading", "Reading papers"}, {"limits", "What they don’t show"},
	}},
	{Path: "/how-it-works", Title: "How it works", file: "method.html", Formulas: true, Sections: []webSection{
		{"read", "Read the source"}, {"extract", "Pick out statements"}, {"match", "Match"}, {"answer", "Give context"}, {"limits", "Limits"},
	}},
}

func init() {
	functions := template.FuncMap{
		"authors": authors,
		"month": func(s string) string { // "2024-12" becomes "December 2024".
			t, err := time.Parse("2006-01", s)
			if err != nil {
				return ""
			}
			return t.Format("January 2006")
		},
		"trim":    strings.TrimSpace,
		"typeset": func(s string) template.HTML { return template.HTML(latex.HTML(s)) },
		"inline":  func(s string) template.HTML { return template.HTML(latex.InlineHTML(s)) },
		// Titles come from arXiv, where % is a percent sign and not a comment.
		"paperTitle": func(s string) template.HTML {
			return template.HTML(latex.InlineHTML(strings.ReplaceAll(strings.ReplaceAll(s, `\%`, "%"), "%", `\%`)))
		},
		"license": func(url string) string {
			if strings.Contains(url, "creativecommons.org/licenses/by/4.0") {
				return "CC BY 4.0"
			}
			return "License"
		},
		"count": func(end string, runs []string) int {
			n := 0
			for _, run := range runs {
				if run == end {
					n++
				}
			}
			return n
		},
	}
	for i := range webPages {
		p := &webPages[i]
		p.template = template.Must(template.New("layout.html").Funcs(functions).ParseFS(templates, "web/layout.html", "web/"+p.file))
	}
}

// pageData is what the templates show.
type pageData struct {
	webPage
	Pages  []webPage
	Static string
	Origin string // Such as https://example.org, as the visitor sees it.

	// For the search page. Error is set instead of the results.
	Query    string
	Kind     string
	Kinds    []kindOption
	Examples []example
	Sample   Statement
	Error    string
	Results

	// For the page on how it works.
	Before string
	After  Statement

	benchmarks
}

func (d pageData) Endpoint() string { return d.Origin + "/mcp" }
func (d pageData) ClaudeCode() string {
	return "claude mcp add --transport http saline " + d.Endpoint()
}
func (d pageData) Curl() string {
	return `curl "` + d.Origin + `/v1/search?q=temporal+spanner&limit=3"`
}
func (d pageData) Codex() string { return "codex mcp add saline --url " + d.Endpoint() }

type kindOption struct{ Value, Label string }

type example struct{ Query, Kind string }

// site adds the pages for people to mux.
func (s *Server) site(mux *http.ServeMux) {
	for _, page := range webPages {
		pattern := "GET " + page.Path
		if page.Path == "/" {
			pattern = "GET /{$}"
		}
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) { s.page(w, r, page) })
	}
	mux.HandleFunc("GET /static/{version}/{file...}", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, assetPath+"/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		serveAsset(w, r, "web/"+r.PathValue("file"))
	})
	// Crawlers may read the pages, but not run searches through their links.
	mux.HandleFunc("GET /robots.txt", func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, "User-agent: *\nDisallow: /?\nDisallow: /v1/\n")
	})
}

// compressed holds the text files in assets, made smaller once.
var compressed = sync.OnceValue(func() map[string][]byte {
	files := map[string][]byte{}
	for _, pattern := range []string{"web/*.*", "web/katex/*.*"} {
		names, _ := fs.Glob(assets, pattern)
		for _, name := range names {
			data, _ := assets.ReadFile(name)
			var out bytes.Buffer
			gz := gzip.NewWriter(&out)
			gz.Write(data) // Writing to memory does not fail.
			gz.Close()
			files[name] = out.Bytes()
		}
	}
	return files
})

func serveAsset(w http.ResponseWriter, r *http.Request, name string) {
	data, err := assets.ReadFile(name)
	if err != nil { // Missing, or a directory.
		w.Header().Del("Cache-Control")
		http.NotFound(w, r)
		return
	}
	if small, ok := compressed()[name]; ok {
		w.Header().Set("Vary", "Accept-Encoding")
		if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			w.Header().Set("Content-Encoding", "gzip")
			data = small
		}
	}
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
}

func (s *Server) page(w http.ResponseWriter, r *http.Request, page webPage) {
	data := pageData{
		webPage: page, Pages: webPages, Static: assetPath, Origin: origin(r),
		Kinds:    []kindOption{{"", "Everything"}, {"statement", "Statements"}, {"algorithm", "Algorithms"}, {"paragraph", "Paragraphs"}},
		Examples: examples, Sample: sample, Before: pushSource, After: push, benchmarks: recorded,
	}
	status := http.StatusOK
	if page.Path == "/" {
		params := r.URL.Query()
		data.Query = strings.TrimSpace(strings.ToValidUTF8(params.Get("q"), "\uFFFD"))
		if slices.ContainsFunc(data.Kinds, func(k kindOption) bool { return k.Value == params.Get("kind") }) {
			data.Kind = params.Get("kind")
		}
	}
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
		data.Query = strings.ToValidUTF8(data.Query[:min(len(data.Query), maxQuery)], "") // Shown again.
	}
	var out bytes.Buffer
	if err := page.template.Execute(&out, data); err != nil {
		s.Log.Error("cannot write the page", "page", page.Path, "error", err)
		http.Error(w, errInternal.Error(), http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-cache")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'self' 'unsafe-inline'; script-src 'self'; font-src 'self'; img-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(status)
	out.WriteTo(w)
}

var hostName = regexp.MustCompile(`^[A-Za-z0-9._:\[\]-]+$`)

// origin is the address of this server as the visitor reached it. In
// production, HTTPS ends at a proxy in front. The page shows it in commands to
// paste into a shell, so a host name with other characters is not used.
func origin(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	if !hostName.MatchString(r.Host) {
		return scheme + "://localhost"
	}
	return scheme + "://" + r.Host
}
