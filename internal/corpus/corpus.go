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

// ReadManifest reads a JSON list of papers.
func ReadManifest(name string) ([]Paper, error) {
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	var papers []Paper
	return papers, json.Unmarshal(data, &papers)
}

// Statements extracts the statements from the paper's local source.
func (p Paper) Statements() ([]statement.Statement, []latex.Problem, error) {
	f, err := os.Open(p.SourceFile())
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	bundle, err := source.Load(f)
	if err != nil {
		return nil, nil, err
	}
	root, err := bundle.Root()
	if err != nil {
		return nil, nil, err
	}
	doc, err := latex.Flatten(bundle.Contents, root)
	if err != nil {
		return nil, nil, err
	}
	statements, problems := statement.Extract(doc, bundle.Contents)
	return statements, append(doc.Problems, problems...), nil
}
