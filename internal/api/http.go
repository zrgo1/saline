package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"saline/internal/store"
)

// Handler serves the JSON API under /v1 and MCP at /mcp.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/search", func(w http.ResponseWriter, r *http.Request) {
		params := r.URL.Query()
		limit := 0
		if text := params.Get("limit"); text != "" {
			var err error
			if limit, err = strconv.Atoi(text); err != nil || limit == 0 {
				limit = -1 // Rejected by search.
			}
		}
		results, err := s.search(r.Context(), store.Query{
			Text: params.Get("q"), Paper: params.Get("paper"), Kind: params.Get("kind"), Limit: limit,
		})
		s.reply(w, results, err)
	})
	mux.HandleFunc("GET /v1/statements/{id...}", func(w http.ResponseWriter, r *http.Request) {
		detail, err := s.get(r.Context(), r.PathValue("id"))
		s.reply(w, detail, err)
	})

	server := s.MCP()
	mux.Handle("/mcp", mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return server },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, Logger: s.Log},
	))
	// Web pages on other sites may not call the MCP endpoint.
	return http.NewCrossOriginProtection().Handler(mux)
}

func (s *Server) reply(w http.ResponseWriter, value any, err error) {
	status := http.StatusOK
	var bad requestError
	switch {
	case err == nil:
	case errors.As(err, &bad):
		status = http.StatusBadRequest
	case errors.Is(err, store.ErrNotFound):
		status = http.StatusNotFound
	default:
		status = http.StatusInternalServerError
	}
	if err != nil {
		value = map[string]string{"error": err.Error()}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	out := json.NewEncoder(w)
	out.SetEscapeHTML(false)
	out.Encode(value) // An error here means the client has gone.
}
