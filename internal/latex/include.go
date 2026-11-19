package latex

import (
	"errors"
	"fmt"
	"path"
	"regexp"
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

// Flatten follows \input, \include, \subfile and \import from root. Keys in files are slash
// paths from the top of the bundle, where arXiv compiles. Reading stops at
// \end{document}, and \endinput ends a file after its current line.
//
// Text that the paper turns off, as with \iffalse, is left out. Commands inside
// macro definitions and verbatim text are not followed. Other conditionals,
// \includeonly and local packages are not interpreted.
func Flatten(files map[string]string, root string) (*Document, error) {
	root = path.Clean(root)
	if _, ok := files[root]; !ok {
		return nil, fmt.Errorf("root %q is not in the bundle", root)
	}
	flatten := func(ignore bool) (*flattener, error) {
		f := &flattener{doc: &Document{root: root, files: files}, active: map[string]bool{}}
		f.conditions = conditions{switches: map[string]outcome{}, ignore: ignore}
		return f, f.file(root, false)
	}
	f, err := flatten(false)
	if err == nil && f.conditions.skipping() {
		// A paper that compiles has every \fi, so something was misread. Too much
		// text is better than too little.
		f, err = flatten(true)
	}
	if err != nil {
		return nil, err
	}
	f.doc.Text = string(f.text)
	return f.doc, nil
}

type flattener struct {
	doc      *Document
	text     []byte
	active   map[string]bool // Files being read, to detect cycles.
	dir      string          // Set by \import. Files are looked for here first.
	includes int
	done     bool // Set at \end{document}.

	conditions conditions
}

// file adds a file to the document. If a document includes another one, only the body
// of that is used, as the subfiles and standalone packages do.
func (f *flattener) file(name string, bodyOnly bool) error {
	src := f.doc.files[name]
	f.active[name] = true
	defer delete(f.active, name)

	start, limit := 0, len(src)
	if bodyOnly {
		start, limit = documentBody(src)
	}
	for kind, cmd := range walk(src) {
		if cmd.Offset >= limit {
			break
		}
		if cmd.Offset < start {
			continue
		}
		off := f.conditions.skipping()
		if end, remove := f.conditions.read(src, kind, cmd); remove {
			if !off {
				if err := f.copy(name, start, cmd.Offset); err != nil {
					return err
				}
			}
			start = f.resume(src, end)
			continue
		}
		if off || kind != ControlWord {
			continue
		}
		switch cmd.Name {
		case `\end`:
			r := NewArgReader(src, cmd.End)
			if arg, err := r.Required(); err == nil && arg.Body == "document" {
				f.done = true
				limit = r.Offset()
			}
		case `\endinput`:
			if end := strings.IndexAny(src[cmd.End:limit], "\r\n"); end >= 0 {
				limit = cmd.End + end
			}
		case `\InputIfFileExists`:
			f.problem(name, cmd.Offset, cmd.Name+" is not supported")
		case `\input`, `\include`, `\subfile`, `\subfileinclude`, `\import`, `\subimport`:
			if strings.HasPrefix(src[cmd.End:], "@") {
				continue // An internal name such as \input@path.
			}
			outer, nameAt, err := f.dir, cmd.End, error(nil)
			if strings.HasSuffix(cmd.Name, `import`) {
				nameAt, err = f.enter(src, cmd, start)
			}
			var target string
			var end int
			if err == nil {
				target, end, err = f.target(src, nameAt, start)
			}
			if err != nil {
				f.dir = outer
				f.problem(name, cmd.Offset, cmd.Name+": "+err.Error())
				continue
			}
			if f.doc.files[target] == "" {
				f.dir = outer
				continue // Removing the command could leave a blank line.
			}
			if f.includes++; f.includes > maxIncludes {
				return fmt.Errorf("more than %d includes", maxIncludes)
			}
			if err := f.copy(name, start, cmd.Offset); err != nil {
				return err
			}
			newPage := cmd.Name == `\include` || cmd.Name == `\subfileinclude`
			if newPage {
				f.text = append(f.text, "\n\n"...)
			}
			own := strings.HasPrefix(cmd.Name, `\subfile`) || isDocument(f.doc.files[target]) && isDocument(f.doc.files[f.doc.root])
			if err := f.file(target, own); err != nil || f.done {
				return err
			}
			f.dir = outer
			if newPage {
				f.text = append(f.text, "\n\n"...)
			} else {
				f.join(src[end:limit])
			}
			start = end
		}
	}
	if f.conditions.skipping() {
		return nil
	}
	return f.copy(name, start, max(start, limit))
}

// resume returns where to go on after a part of a conditional that ends at end.
// Leaving that out must not create a blank line or join two words.
func (f *flattener) resume(src string, end int) int {
	next := end + len(src[end:]) - len(strings.TrimLeft(src[end:], " \t"))
	line := strings.TrimRight(string(f.text[max(0, len(f.text)-200):]), " \t")
	if line == "" || line[len(line)-1] == '\n' {
		if strings.HasPrefix(src[next:], "\r") {
			next++
		}
		if strings.HasPrefix(src[next:], "\n") {
			next++
		}
	} else if !f.conditions.skipping() && next < len(src) && needsSpace(f.text, src[next:]) {
		f.text = append(f.text, ' ')
	}
	return next
}

func isDocument(src string) bool {
	for cmd := range Commands(src) {
		if cmd.Name == `\documentclass` || cmd.Name == `\documentstyle` {
			return true
		}
	}
	return false
}

// documentBody returns the range between \begin{document} and \end{document}, or
// the whole text if it has neither.
func documentBody(src string) (start, end int) {
	end = len(src)
	for cmd := range Commands(src) {
		if cmd.Name != `\begin` && cmd.Name != `\end` {
			continue
		}
		r := NewArgReader(src, cmd.End)
		if arg, err := r.Required(); err != nil || arg.Body != "document" {
			continue
		}
		if cmd.Name == `\end` {
			return start, cmd.Offset
		}
		start = r.Offset()
	}
	return start, end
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

// enter reads the directory after \import or \subimport and looks for files there.
// It returns the offset of the file name.
func (f *flattener) enter(src string, cmd Command, start int) (int, error) {
	r := NewArgReader(src, cmd.End)
	arg, err := r.Required()
	if err != nil {
		return 0, errors.New("missing directory")
	}
	dir := f.literal(strings.TrimSpace(arg.Body), src[start:cmd.Offset])
	if strings.ContainsAny(dir, `\#`) {
		return 0, fmt.Errorf("directory %q is not literal", dir)
	}
	if cmd.Name == `\subimport` {
		dir = path.Join(f.dir, dir)
	}
	f.dir = path.Clean(dir)
	return r.Offset(), nil
}

var plainMacro = regexp.MustCompile(`\\(?:(?:re)?newcommand\*?|def)\s*\{?\s*(\\[a-zA-Z]+)\s*\}?\s*\{([^{}\\#%]*)\}`)

// literal replaces macros in a file name that stand for plain text. It uses the last
// definition before the name, in what was read so far or in unread. A definition just
// after a brace is left out, since it may depend on a condition.
func (f *flattener) literal(name, unread string) string {
	if !strings.Contains(name, `\`) {
		return name
	}
	plain := map[string]string{}
	for _, text := range []string{string(f.text), unread} {
		for _, m := range plainMacro.FindAllStringSubmatchIndex(text, -1) {
			if m[0] == 0 || text[m[0]-1] != '{' {
				plain[text[m[2]:m[3]]] = text[m[4]:m[5]]
			}
		}
	}
	return controlWord.ReplaceAllStringFunc(name, func(s string) string {
		if text, ok := plain[strings.TrimSpace(s)]; ok {
			return text
		}
		return s
	})
}

var controlWord = regexp.MustCompile(`\\[a-zA-Z]+\s*`)

// target reads the file name after an include command at offset i and finds
// the file. It also returns the offset just after the name. The text from
// copied on is not in the document yet.
func (f *flattener) target(src string, i, copied int) (string, int, error) {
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
		name = f.literal(arg.Body, src[copied:i])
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
	candidates := []string{clean + ".tex", clean}
	if f.dir != "" {
		candidates = append([]string{path.Join(f.dir, clean+".tex"), path.Join(f.dir, clean)}, candidates...)
	}
	for _, candidate := range candidates {
		if _, ok := f.doc.files[candidate]; ok {
			if f.active[candidate] {
				return "", 0, fmt.Errorf("%q includes itself", candidate)
			}
			return candidate, r.Offset(), nil
		}
	}
	return "", 0, fmt.Errorf("%q is not in the bundle", name)
}
