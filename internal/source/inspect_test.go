package source

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestLoadGzipText(t *testing.T) {
	text := []byte("% café\n\\documentclass{article}\n\\begin{document}\n")
	got, err := Load(bytes.NewReader(gzipBytes(t, text)))
	want := Result{Format: "gzip", Files: []File{{Path: "main.tex", Size: int64(len(text))}}, DeclaredRoots: []string{}, RootCandidates: []string{"main.tex"}}
	if err != nil || !reflect.DeepEqual(got.Result, want) {
		t.Fatalf("Load result = %+v, %v; want %+v", got.Result, err, want)
	}
}

func TestLoadTarListsSortedRegularTexFiles(t *testing.T) {
	payload := tarBytes(t,
		tarEntry{tar.Header{Name: "z.tex"}, "abc"},
		tarEntry{tar.Header{Name: "fig.pdf"}, "\x00"},
		tarEntry{tar.Header{Name: "symlink.tex", Typeflag: tar.TypeSymlink, Linkname: "z.tex"}, ""},
		tarEntry{tar.Header{Name: "hardlink.tex", Typeflag: tar.TypeLink, Linkname: "z.tex"}, ""},
		tarEntry{tar.Header{Name: "folder.tex", Typeflag: tar.TypeDir}, ""},
		tarEntry{tar.Header{Name: "upper.TEX"}, ""},
		tarEntry{tar.Header{Name: "parts/a.tex"}, ""},
	)
	payload = append(payload, make([]byte, 8192)...)
	got, err := Load(bytes.NewReader(gzipBytes(t, payload)))
	want := Result{Format: "tar.gz", Files: []File{{Path: "parts/a.tex", Size: 0}, {Path: "z.tex", Size: 3}}, DeclaredRoots: []string{}, RootCandidates: []string{}}
	if err != nil || !reflect.DeepEqual(got.Result, want) {
		t.Fatalf("Load result = %+v, %v; want %+v", got.Result, err, want)
	}
}

func TestLoadTarWithoutCandidates(t *testing.T) {
	got, err := Load(bytes.NewReader(gzipBytes(t, tarBytes(t))))
	want := Result{Format: "tar.gz", Files: []File{}, DeclaredRoots: []string{}, RootCandidates: []string{}}
	if err != nil || !reflect.DeepEqual(got.Result, want) {
		t.Fatalf("Load result = %+v, %v; want %+v", got.Result, err, want)
	}
}

func TestLoadRootCandidates(t *testing.T) {
	const root = `\documentclass{article}\begin{document}`
	entries := []tarEntry{
		{tar.Header{Name: "main.tex"}, `% ` + root},
		{tar.Header{Name: "template.txt"}, root},
		{tar.Header{Name: "src/paper.tex"}, root},
		{tar.Header{Name: "appendix.tex"}, root},
	}
	for _, tc := range []struct {
		name  string
		count int
		want  []string
	}{
		{"none", 2, []string{}},
		{"one", 3, []string{"src/paper.tex"}},
		{"ambiguous", 4, []string{"appendix.tex", "src/paper.tex"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload := tarBytes(t, entries[:tc.count]...)
			got, err := Load(bytes.NewReader(gzipBytes(t, payload)))
			if err != nil || !reflect.DeepEqual(got.RootCandidates, tc.want) {
				t.Fatalf("roots = %v, %v; want %v", got.RootCandidates, err, tc.want)
			}
		})
	}
}

func TestLoadDeclaredRoots(t *testing.T) {
	const readme = `{"sources": [
		{"filename": "z.tex", "usage": "toplevel"},
		{"filename": "refs.bib", "usage": "ignore"},
		{"filename": "a.tex", "usage": "toplevel"},
		{"filename": "fig.eps", "orientation": "landscape"}
	]}`
	for _, tc := range []struct {
		name  string
		entry tarEntry
		want  []string
	}{
		{"declared order", tarEntry{tar.Header{Name: "00README.json"}, readme}, []string{"z.tex", "a.tex"}},
		{"dot prefix", tarEntry{tar.Header{Name: "./00README.json"}, readme}, []string{"z.tex", "a.tex"}},
		{"subdirectory", tarEntry{tar.Header{Name: "old/00README.json"}, readme}, []string{}},
		{"malformed", tarEntry{tar.Header{Name: "00README.json"}, readme[:40]}, []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Load(bytes.NewReader(gzipBytes(t, tarBytes(t, tc.entry))))
			if err != nil || !reflect.DeepEqual(got.DeclaredRoots, tc.want) {
				t.Fatalf("declared = %v, %v; want %v", got.DeclaredRoots, err, tc.want)
			}
		})
	}
}

func TestLoadBoundsRootScan(t *testing.T) {
	late := strings.Repeat(" ", rootScanLimit) + `\documentclass{article}\begin{document}`
	for _, payload := range [][]byte{[]byte(late), tarBytes(t, tarEntry{tar.Header{Name: "late.tex"}, late})} {
		got, err := Load(bytes.NewReader(gzipBytes(t, payload)))
		if err != nil || len(got.RootCandidates) != 0 || len(got.Files) != 1 || got.Files[0].Size != int64(len(late)) {
			t.Fatalf("expected full size but no candidate, got %+v, %v", got, err)
		}
	}
}

func TestLoadContents(t *testing.T) {
	payload := tarBytes(t,
		tarEntry{tar.Header{Name: "./main.tex"}, "old"},
		tarEntry{tar.Header{Name: "figs/plot.tikz"}, "plot"},
		tarEntry{tar.Header{Name: "link.tex", Typeflag: tar.TypeSymlink, Linkname: "main.tex"}, ""},
		tarEntry{tar.Header{Name: "main.tex"}, "new"},
	)
	got, err := Load(bytes.NewReader(gzipBytes(t, payload)))
	want := map[string]string{"main.tex": "new", "figs/plot.tikz": "plot"}
	if err != nil || !reflect.DeepEqual(got.Contents, want) {
		t.Fatalf("contents = %v, %v; want %v", got.Contents, err, want)
	}

	// The others are a zero-width space and Latin-1.
	for _, text := range []string{"café", "a\u200bb", "caf\xe9"} {
		got, err = Load(bytes.NewReader(gzipBytes(t, []byte(text))))
		want = map[string]string{"main.tex": text}
		if err != nil || !reflect.DeepEqual(got.Contents, want) {
			t.Errorf("contents = %q, %v; want %q", got.Contents, err, want)
		}
	}
}

func TestLoadRejectsInvalidSources(t *testing.T) {
	archive := tarBytes(t, tarEntry{tar.Header{Name: "paper.tex"}, "body"})
	invalidHeader := bytes.Clone(archive)
	invalidHeader[0] ^= 1
	lateBinary := append(bytes.Repeat([]byte("a"), 512), 0)
	for _, tc := range []struct {
		name    string
		payload []byte
	}{
		{"empty gzip", nil},
		{"unknown binary", []byte{0xff, 0, 0x1f}},
		{"late binary", lateBinary},
		{"control character", []byte("a\x01")},
		{"invalid tar header", invalidHeader},
		{"truncated tar entry", archive[:513]},
		{"missing tar end", archive[:len(archive)-1024]},
		{"incomplete tar end", archive[:len(archive)-512]},
		{"data after tar end", append(bytes.Clone(archive), 'x')},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := Load(bytes.NewReader(gzipBytes(t, tc.payload))); err == nil {
				t.Fatalf("Load = %+v, want error", got)
			}
		})
	}
	if _, err := Load(strings.NewReader("plain text, not gzip")); err == nil {
		t.Fatal("Load accepted a non-gzip source")
	}
}

func TestLoadVerifiesGzipChecksum(t *testing.T) {
	for name, payload := range map[string][]byte{
		"text": bytes.Repeat([]byte("a"), 8192),
		"tar":  append(tarBytes(t), make([]byte, 8192)...),
	} {
		t.Run(name, func(t *testing.T) {
			input := gzipBytes(t, payload)
			input[len(input)-8] ^= 1
			if got, err := Load(bytes.NewReader(input)); !errors.Is(err, gzip.ErrChecksum) {
				t.Fatalf("Load = %+v, %v; want gzip checksum error", got, err)
			}
		})
	}
}

func TestLoadCapsDecompressedSizeIncludingTarPadding(t *testing.T) {
	for _, extra := range []int{0, 1} {
		var buf bytes.Buffer
		gz := gzip.NewWriter(&buf)
		var zeros [32 << 10]byte
		for left := maxDecompressedSize + extra; left > 0; left -= len(zeros) {
			if _, err := gz.Write(zeros[:min(left, len(zeros))]); err != nil {
				t.Fatal(err)
			}
		}
		if err := gz.Close(); err != nil {
			t.Fatal(err)
		}
		got, err := Load(&buf)
		if extra == 0 && (err != nil || got.Format != "tar.gz") {
			t.Fatalf("Load at limit = %+v, %v; want tar.gz", got, err)
		}
		if extra == 1 && (err == nil || !strings.Contains(err.Error(), "exceeds")) {
			t.Fatalf("Load over limit = %+v, %v; want size limit error", got, err)
		}
	}
}

type tarEntry struct {
	header tar.Header
	body   string
}

func tarBytes(t *testing.T, entries ...tarEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, entry := range entries {
		entry.header.Size = int64(len(entry.body))
		if err := tw.WriteHeader(&entry.header); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(entry.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func gzipBytes(t *testing.T, payload []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write(payload); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
