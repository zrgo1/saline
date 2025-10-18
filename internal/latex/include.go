package latex

import (
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
)

const (
	maxDocumentSize = 64 << 20
	maxIncludes     = 10_000
)

// Document is a paper's source in reading order, with includes replaced by the
// files they name. Segments maps its text back to those files.
type Document struct {
	Text     string
	Segments []Segment
	Problems []Problem

	root  string
	files map[string]string
}

// Segment is a run of Document.Text copied from one file. Line breaks added
// between files belong to no segment.
type Segment struct {
	Start  int
	Path   string
	Offset int
	Size   int
}

// Position is a place in a source file. Line and byte column are one-based.
type Position struct {
	Path   string
	Offset int
	Line   int
	Column int
}

// Problem is an include that could not be followed. Its command stays in the
// document text.
type Problem struct {
	Position
	Msg string
}

func (p Problem) String() string {
	return fmt.Sprintf("%s:%d:%d: %s", p.Path, p.Line, p.Column, p.Msg)
}

// Position maps an offset in Text to its source file.
func (d *Document) Position(offset int) Position {
	i := sort.Search(len(d.Segments), func(i int) bool { return d.Segments[i].Start > offset })
	if len(d.Segments) == 0 {
		return positionIn(d.files, d.root, 0)
	}
	seg := d.Segments[max(i-1, 0)]
	// Clamp added line breaks to the nearest copied text.
	return positionIn(d.files, seg.Path, seg.Offset+min(max(offset-seg.Start, 0), seg.Size))
}

func positionIn(files map[string]string, name string, offset int) Position {
	line, column := lineColumn(files[name], offset)
	return Position{Path: name, Offset: offset, Line: line, Column: column}
}

// Flatten follows \input and \include from root. Keys in files are slash
// paths from the top of the bundle, where arXiv compiles. Reading stops at
// \end{document}, and \endinput ends a file after its current line.
//
// Commands inside macro definitions and verbatim text are not followed.
// Conditionals, \includeonly and local packages are not interpreted.
func Flatten(files map[string]string, root string) (*Document, error) {
	root = path.Clean(root)
	if _, ok := files[root]; !ok {
		return nil, fmt.Errorf("root %q is not in the bundle", root)
	}
	f := flattener{doc: &Document{root: root, files: files}, active: map[string]bool{}}
	if err := f.file(root); err != nil {
		return nil, err
	}
	f.doc.Text = string(f.text)
	return f.doc, nil
}

type flattener struct {
	doc      *Document
	text     []byte
	active   map[string]bool // Files being read, to detect cycles.
	includes int
	done     bool // Set at \end{document}.
}

func (f *flattener) file(name string) error {
	src := f.doc.files[name]
	f.active[name] = true
	defer delete(f.active, name)

	start, limit := 0, len(src)
	for i := 0; i < limit; {
		at := i
		kind, n := scan(src[i:])
		i += n
		if kind != ControlWord {
			continue
		}
		switch command := src[at:i]; command {
		case `\begin`:
			i = skipVerbatim(src, i)
		case `\verb`:
			i = skipVerb(src, i)
		case `\end`:
			r := NewArgReader(src, i)
			if arg, err := r.Required(); err == nil && arg.Body == "document" {
				f.done = true
				limit = r.Offset()
			}
		case `\endinput`:
			if end := strings.IndexAny(src[i:limit], "\r\n"); end >= 0 {
				limit = i + end
			}
		case `\subfile`, `\import`, `\subimport`, `\InputIfFileExists`:
			f.problem(name, at, command+" is not supported")
		case `\input`, `\include`:
			if strings.HasPrefix(src[i:], "@") {
				continue // An internal name such as \input@path.
			}
			target, end, err := f.target(src, i)
			if err != nil {
				f.problem(name, at, command+": "+err.Error())
				continue
			}
			if f.doc.files[target] == "" {
				continue // Removing the command could leave a blank line.
			}
			if f.includes++; f.includes > maxIncludes {
				return fmt.Errorf("more than %d includes", maxIncludes)
			}
			if err := f.copy(name, start, at); err != nil {
				return err
			}
			if command == `\include` {
				f.text = append(f.text, "\n\n"...) // It starts a new page.
			}
			if err := f.file(target); err != nil || f.done {
				return err
			}
			if command == `\include` {
				f.text = append(f.text, "\n\n"...)
			} else {
				f.join(src[end:limit])
			}
			start, i = end, end
		default:
			i = skipDefinition(src, i, command)
		}
	}
	return f.copy(name, start, max(start, limit))
}

// copy appends part of a file to the document.
func (f *flattener) copy(name string, start, end int) error {
	if start == end {
		return nil
	}
	if len(f.text)+end-start > maxDocumentSize {
		return fmt.Errorf("document exceeds %d bytes", maxDocumentSize)
	}
	f.doc.Segments = append(f.doc.Segments, Segment{Start: len(f.text), Path: name, Offset: start, Size: end - start})
	f.text = append(f.text, f.doc.files[name][start:end]...)
	return nil
}

// join prepares the end of an included file for the rest of the including one.
// TeX treats the break between them as a space. Pasting the text together
// could instead create a blank line, or let a final comment hide what follows.
func (f *flattener) join(rest string) {
	next := strings.TrimLeft(rest, " \t")
	if next != "" && (next[0] == '\r' || next[0] == '\n') {
		size := len(f.text)
		if size > 0 && f.text[size-1] == '\n' {
			size--
		}
		if size > 0 && f.text[size-1] == '\r' {
			size--
		}
		f.text = f.text[:size]
		if n := len(f.doc.Segments); n > 0 {
			last := &f.doc.Segments[n-1]
			last.Size = min(last.Size, max(size-last.Start, 0))
		}
	} else if rest != "" && len(f.text) > 0 && !strings.ContainsRune("\r\n", rune(f.text[len(f.text)-1])) {
		f.text = append(f.text, '\n')
	}
}

func (f *flattener) problem(name string, offset int, msg string) {
	f.doc.Problems = append(f.doc.Problems, Problem{Position: positionIn(f.doc.files, name, offset), Msg: msg})
}

// target reads the file name after an include command at offset i and finds
// the file. It also returns the offset just after the name.
func (f *flattener) target(src string, i int) (string, int, error) {
	r := NewArgReader(src, i)
	var name string
	if start := r.skipSpace(); start < len(src) && src[start] != '{' {
		// The primitive form, \input name, ends at a space.
		end := start
		for end < len(src) && !strings.ContainsRune(" \t\r\n\\{}%", rune(src[end])) {
			end++
		}
		name, r.pos = src[start:end], end
		if end < len(src) && src[end] == '\\' && end == start {
			return "", 0, errors.New("file name is not literal")
		}
	} else {
		arg, err := r.Required()
		if err != nil {
			return "", 0, errors.New("missing file name")
		}
		name = arg.Body
	}

	name = strings.TrimSpace(strings.ReplaceAll(name, `"`, ""))
	if name == "" {
		return "", 0, errors.New("missing file name")
	}
	if strings.ContainsAny(name, `\#`) {
		return "", 0, fmt.Errorf("file name %q is not literal", name)
	}
	clean := path.Clean(name)
	if path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", 0, fmt.Errorf("%q is outside the bundle", name)
	}
	// Like TeX, prefer the name with .tex added.
	for _, candidate := range []string{clean + ".tex", clean} {
		if _, ok := f.doc.files[candidate]; ok {
			if f.active[candidate] {
				return "", 0, fmt.Errorf("%q includes itself", candidate)
			}
			return candidate, r.Offset(), nil
		}
	}
	return "", 0, fmt.Errorf("%q is not in the bundle", name)
}

// skipVerbatim returns the offset after a verbatim environment whose \begin
// ends at i, or i for any other environment.
func skipVerbatim(src string, i int) int {
	r := NewArgReader(src, i)
	arg, err := r.Required()
	if err != nil {
		return i
	}
	switch arg.Body {
	case "verbatim", "verbatim*", "Verbatim", "lstlisting", "minted", "comment", "filecontents", "filecontents*":
		end := `\end{` + arg.Body + `}`
		if n := strings.Index(src[r.Offset():], end); n >= 0 {
			return r.Offset() + n + len(end)
		}
	}
	return i
}

// skipVerb returns the offset after inline verbatim text, as in \verb|x|.
func skipVerb(src string, i int) int {
	rest := strings.TrimPrefix(src[i:], "*")
	if rest == "" {
		return i
	}
	line := rest[1:]
	if end := strings.IndexAny(line, "\r\n"); end >= 0 {
		line = line[:end]
	}
	if end := strings.IndexByte(line, rest[0]); end >= 0 {
		return len(src) - len(rest) + 1 + end + 1
	}
	return i
}

// skipDefinition returns the offset after a macro definition, so that commands
// it names or contains are not taken as uses. It returns i for other commands
// and for definitions it cannot read.
func skipDefinition(src string, i int, command string) int {
	var spec string // r is a required argument and o an optional one.
	switch command {
	case `\newcommand`, `\renewcommand`, `\providecommand`, `\DeclareRobustCommand`:
		spec = "roor"
	case `\newenvironment`, `\renewenvironment`:
		spec = "roorr"
	case `\NewDocumentCommand`, `\RenewDocumentCommand`, `\ProvideDocumentCommand`, `\DeclareDocumentCommand`:
		spec = "rrr"
	case `\def`, `\edef`, `\gdef`, `\xdef`:
		// Parameter text can hold anything up to the opening brace.
		for j := i; j < len(src); {
			kind, n := scan(src[j:])
			if kind == OpenBrace {
				r := NewArgReader(src, j)
				if _, err := r.Required(); err != nil {
					return i
				}
				return r.Offset()
			}
			if kind == CloseBrace {
				return i
			}
			j += n
		}
		return i
	case `\let`:
		r := NewArgReader(src, i)
		arg, err := r.Required()
		if err == nil {
			arg, err = r.Required()
		}
		if err == nil && arg.Body == "=" {
			_, err = r.Required()
		}
		if err != nil {
			return i
		}
		return r.Offset()
	default:
		return i
	}

	start := i
	if strings.HasPrefix(src[i:], "*") {
		start++
	}
	r := NewArgReader(src, start)
	for _, kind := range spec {
		var err error
		if kind == 'o' {
			_, _, err = r.Optional()
		} else {
			_, err = r.Required()
		}
		if err != nil {
			return i
		}
	}
	return r.Offset()
}
