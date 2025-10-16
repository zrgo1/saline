package source

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"path"
	"sort"
	"unicode"
	"unicode/utf8"
)

const maxDecompressedSize = 64 << 20

type File struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

type Result struct {
	Format string `json:"format"`
	Files  []File `json:"files"`
	// DeclaredRoots comes from arXiv's 00README.json, RootCandidates from the
	// source text. The two can disagree.
	DeclaredRoots  []string `json:"declared_roots"`
	RootCandidates []string `json:"root_candidates"`
}

// Bundle is a source held in memory. Contents has every regular file, keyed by
// its cleaned archive path. As in tar, the last of any duplicates wins.
type Bundle struct {
	Result
	Contents map[string]string
}

// Inspect lists TeX files and likely document roots in a gzip-compressed source.
func Inspect(input io.Reader) (Result, error) {
	bundle, err := Load(input)
	return bundle.Result, err
}

// Load reads a gzip-compressed source without writing anything to disk.
func Load(input io.Reader) (Bundle, error) {
	gz, err := gzip.NewReader(input)
	if err != nil {
		return Bundle{}, fmt.Errorf("open gzip: %w", err)
	}
	defer gz.Close()

	limit := &io.LimitedReader{R: gz, N: maxDecompressedSize + 1}
	bundle, err := loadGzip(bufio.NewReader(limit))
	if limit.N == 0 {
		return Bundle{}, fmt.Errorf("source exceeds %d decompressed bytes", maxDecompressedSize)
	}
	return bundle, err
}

func loadGzip(r *bufio.Reader) (Bundle, error) {
	const blockSize = 512
	prefix, err := r.Peek(blockSize)
	if err != nil && err != io.EOF {
		return Bundle{}, fmt.Errorf("read gzip: %w", err)
	}
	// Standard tar headers have NUL bytes in the first block. The tar reader
	// still has to validate the archive before we report it as tar.gz.
	if bytes.IndexByte(prefix, 0) >= 0 {
		return loadTar(r)
	}

	var text []byte
	for {
		ch, n, err := r.ReadRune()
		if err == io.EOF {
			break
		}
		if err != nil {
			return Bundle{}, fmt.Errorf("read gzip: %w", err)
		}
		if ch == utf8.RuneError && n == 1 || !(unicode.IsPrint(ch) || ch == '\t' || ch == '\r' || ch == '\n' || ch == '\f') {
			return Bundle{}, fmt.Errorf("source is not a tar archive or UTF-8 text")
		}
		text = utf8.AppendRune(text, ch)
	}
	if len(text) == 0 {
		return Bundle{}, fmt.Errorf("empty gzip source")
	}
	roots := []string{}
	if isRootCandidate(text[:min(len(text), rootScanLimit)]) {
		roots = append(roots, "main.tex")
	}
	return Bundle{
		Result: Result{
			Format:         "gzip",
			Files:          []File{{Path: "main.tex", Size: int64(len(text))}},
			DeclaredRoots:  []string{},
			RootCandidates: roots,
		},
		Contents: map[string]string{"main.tex": string(text)},
	}, nil
}

// archiveReader makes physical EOF an error during tar parsing, so tar's EOF
// means it found the two end blocks rather than simply running out of input.
type archiveReader struct{ io.Reader }

func (r archiveReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if err == io.EOF {
		err = io.ErrUnexpectedEOF
	}
	return n, err
}

func loadTar(r *bufio.Reader) (Bundle, error) {
	tr := tar.NewReader(archiveReader{r})
	files := []File{}
	roots := []string{}
	declared := []string{}
	contents := map[string]string{}
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		// Names are reported verbatim, never used as filesystem paths.
		if err != nil && err != tar.ErrInsecurePath {
			return Bundle{}, fmt.Errorf("read tar: %w", err)
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			return Bundle{}, fmt.Errorf("read tar entry %q: %w", hdr.Name, err)
		}
		name := path.Clean(hdr.Name)
		contents[name] = string(data)
		if name == readmeName {
			declared = declaredRoots(data)
		}
		if path.Ext(hdr.Name) == ".tex" {
			if isRootCandidate(data[:min(len(data), rootScanLimit)]) {
				roots = append(roots, hdr.Name)
			}
			files = append(files, File{Path: hdr.Name, Size: hdr.Size})
		}
	}

	// Consume any tar padding and finish the gzip checksum before succeeding.
	var padding [4096]byte
	for {
		n, err := r.Read(padding[:])
		if err != nil && err != io.EOF {
			return Bundle{}, fmt.Errorf("read gzip: %w", err)
		}
		if bytes.Count(padding[:n], []byte{0}) != n {
			return Bundle{}, fmt.Errorf("nonzero data after tar end")
		}
		if err == io.EOF {
			break
		}
	}
	sort.SliceStable(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	sort.Strings(roots)
	return Bundle{
		Result:   Result{Format: "tar.gz", Files: files, DeclaredRoots: declared, RootCandidates: roots},
		Contents: contents,
	}, nil
}
