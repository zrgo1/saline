// Package embed turns text into vectors with a local model server.
package embed

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// Dimensions is the vector size of Qwen3-Embedding-0.6B. Vectors from
// different models cannot be compared. After changing the model or the text that
// Document makes, empty the vectors table, because indexing a paper again
// keeps the vectors of statements that did not change.
const Dimensions = 1024

// maxDocument keeps a text within the model's context, in bytes.
const maxDocument = 6000

// The model was trained to expect this on queries and nothing on documents.
const instruction = "Instruct: Given a question, retrieve the theorem, definition or similar statement from a research paper that answers it\nQuery: "

// DefaultURL is the server that the README starts.
const DefaultURL = "http://127.0.0.1:8091"

// Client talks to a server with an OpenAI-style embeddings endpoint, such as
// llama-server.
type Client struct {
	URL  string
	HTTP *http.Client

	mu     sync.Mutex
	recent map[string][]float32 // The vectors of recent queries.
}

// maxRecent queries take about 4 MB.
const maxRecent = 1000

// Default uses the server at SALINE_EMBED_URL or DefaultURL.
func Default() *Client {
	url := os.Getenv("SALINE_EMBED_URL")
	if url == "" {
		url = DefaultURL
	}
	return &Client{URL: strings.TrimSuffix(url, "/"), HTTP: &http.Client{Timeout: 5 * time.Minute}}
}

// Query returns the vector to search with. It gives up quickly, because
// someone is waiting. The vector is shared, so callers must not change it.
func (c *Client) Query(ctx context.Context, query string) ([]float32, error) {
	c.mu.Lock()
	vector := c.recent[query]
	c.mu.Unlock()
	if vector != nil {
		return vector, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	vectors, err := c.embed(ctx, []string{instruction + query})
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.recent == nil || len(c.recent) >= maxRecent {
		c.recent = make(map[string][]float32)
	}
	c.recent[query] = vectors[0]
	return vectors[0], nil
}

// Documents returns a vector for each text made by Document.
func (c *Client) Documents(ctx context.Context, texts []string) ([][]float32, error) {
	return c.embed(ctx, texts)
}

// Document is the text to embed for a statement. The paper's title gives
// context that a short statement lacks.
func Document(paperTitle, name, title, text string) string {
	if title != "" {
		name += " (" + title + ")"
	}
	text = strings.TrimSpace(text)
	if len(text) > maxDocument {
		text = strings.ToValidUTF8(text[:maxDocument], "")
	}
	return paperTitle + "\n" + name + "\n" + text
}

func (c *Client) embed(ctx context.Context, texts []string) ([][]float32, error) {
	body, err := json.Marshal(map[string]any{"input": texts})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/v1/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		message, _ := io.ReadAll(io.LimitReader(resp.Body, 500))
		return nil, fmt.Errorf("embedding server: %s: %s", resp.Status, message)
	}
	var reply struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&reply); err != nil {
		return nil, fmt.Errorf("embedding server: %w", err)
	}
	vectors := make([][]float32, len(texts))
	for _, item := range reply.Data {
		if item.Index < 0 || item.Index >= len(texts) {
			return nil, errors.New("embedding server: index out of range")
		}
		if len(item.Embedding) != Dimensions {
			return nil, fmt.Errorf("embedding server: got %d dimensions, want %d (is it running another model?)", len(item.Embedding), Dimensions)
		}
		vectors[item.Index] = item.Embedding
	}
	for _, v := range vectors {
		if v == nil {
			return nil, errors.New("embedding server: a vector is missing")
		}
	}
	return vectors, nil
}
