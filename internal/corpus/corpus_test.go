package corpus

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadManifest(t *testing.T) {
	for _, tc := range []struct {
		json string
		want int // Papers, or -1 for an error.
	}{
		{`[{"id": "1", "version": 2}, {"id": "2", "version": 1}]`, 2},
		{`[{"id": "1", "version": 1}, {"id": "1", "version": 2}]`, -1},
		{`[{"id": 1}]`, -1},
	} {
		name := filepath.Join(t.TempDir(), "papers.json")
		if err := os.WriteFile(name, []byte(tc.json), 0o644); err != nil {
			t.Fatal(err)
		}
		papers, err := ReadManifest(name)
		if (err != nil) != (tc.want < 0) || err == nil && len(papers) != tc.want {
			t.Errorf("%s: got %d papers, %v", tc.json, len(papers), err)
		}
	}
}
