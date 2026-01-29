// Package corpus describes pinned sets of papers and reads their local copies.
package corpus

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"saline/internal/latex"
	"saline/internal/source"
	"saline/internal/statement"
)

// DataDir holds downloaded papers. It is not tracked by git.
const DataDir = "data"

// Paper is one version of an arXiv paper, as listed in a manifest.
type Paper struct {
	ID          string   `json:"id"`
	Version     int      `json:"version"`
	Title       string   `json:"title"`
	Authors     []string `json:"authors"`
	License     string   `json:"license"`
	AbstractURL string   `json:"abstract_url"`
	SourceURL   string   `json:"source_url"`
	SHA256      string   `json:"sha256"`
	HTMLURL     string   `json:"html_url"`
	HTMLSHA256  string   `json:"html_sha256"`
}

// Name returns the versioned arXiv identifier.
func (p Paper) Name() string { return fmt.Sprintf("%sv%d", p.ID, p.Version) }

// SourceFile returns the local path of the source bundle.
func (p Paper) SourceFile() string { return p.file(".src") }

// HTMLFile returns the local path of arXiv's HTML version.
func (p Paper) HTMLFile() string { return p.file(".html") }

func (p Paper) file(ext string) string {
	return filepath.Join(DataDir, strings.ReplaceAll(p.Name(), "/", "_")+ext)
}

// ReadManifest reads a JSON list of papers. Each paper may appear once.
func ReadManifest(name string) ([]Paper, error) {
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	var papers []Paper
	if err := json.Unmarshal(data, &papers); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	seen := map[string]bool{}
	for _, p := range papers {
		if seen[p.ID] {
			return nil, fmt.Errorf("%s: %s is listed twice", name, p.ID)
		}
		seen[p.ID] = true
	}
	return papers, nil
}

// Extract reads the paper's local source.
func (p Paper) Extract() (statement.Extracted, error) {
	var none statement.Extracted
	f, err := os.Open(p.SourceFile())
	if err != nil {
		return none, err
	}
	defer f.Close()
	bundle, err := source.Load(f)
	if err != nil {
		return none, err
	}
	root, err := bundle.Root()
	if err != nil {
		return none, err
	}
	doc, err := latex.Flatten(bundle.Contents, root)
	if err != nil {
		return none, err
	}
	out := statement.Extract(doc, bundle.Contents)
	out.Problems = append(doc.Problems, out.Problems...)
	return out, nil
}
