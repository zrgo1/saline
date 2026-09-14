package latex

import (
	"html"
	"regexp"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// HTML typesets a piece of a paper for people to read. Formulas become elements
// of class "math" that hold their LaTeX, for a script in the page to draw. What
// it does not know stays visible as source. All text from the paper is escaped.
//
// It understands text, lists and pseudocode, not layout: it drops sizes, colors
// and spacing, and shows tables and drawings as source.
func HTML(src string) string {
	if program.MatchString(src) {
		return pre(src)
	}
	r := &typesetter{words: map[string]keyword{}}
	r.semicolons = algorithm2e.MatchString(src) && !strings.Contains(src, `\begin{algorithmic}`)
	r.code = r.semicolons
	r.run(src)
	r.endBlock()
	return r.out.String()
}

// InlineHTML is like HTML for a title, which has no paragraphs.
func InlineHTML(src string) string {
	r := &typesetter{inline: true}
	r.run(src)
	r.endBlock()
	return strings.TrimSpace(r.out.String())
}

var (
	// program matches code from a style file, which has nothing to typeset.
	program     = regexp.MustCompile(`\\(csname|ifcsname|makeatletter|@[a-z]+|tikzset|ProvidesPackage|PackageError|setbox|hangindent|ifnum|everypar)`)
	algorithm2e = regexp.MustCompile(`\\(Kw[A-Z]|SetKw|SetAlgo|DontPrintSemicolon|LinesNumbered|[lue]*(If|For|While|ForEach|ForAll)\{)`)
	mathLabel   = regexp.MustCompile(`\\label\s*\{[^}]*\}`)
	// Accents over a command, as in \vec\mathcal{W}, need braces in KaTeX.
	mathAccent = regexp.MustCompile(`\\(vec|hat|tilde|bar|dot|ddot|widehat|widetilde|overline|underline|sqrt|mathbf|boldsymbol|bm)\s*(\\[a-zA-Z]+\s*\{[^{}]*\})`)
	mathGroups = strings.NewReplacer(`\mathopen{}\mathclose\bgroup`, "", `\aftergroup\egroup`, "", `\/`, "")
	looseness  = regexp.MustCompile(`^\s*=?\s*-?\d+`)
	kern       = regexp.MustCompile(`^\s*-?[\d.]+\s*[a-z]{2}`)
	hidden     = regexp.MustCompile(`\\(if[a-zA-Z]*|else|fi)\b`)
	boxTitle   = regexp.MustCompile(`(?:^|,)\s*(?:frame)?title\s*=\s*(\{|[^,]*)`)
	listLabel  = regexp.MustCompile(`\\(roman|Roman|alph|Alph|arabic)|^\W*([iIaA1])\W*$`)
)

// styles maps commands with one argument to the element that shows it. An empty
// element shows only the argument.
var styles = map[string]string{
	`textbf`: "b", `textit`: "i", `textsl`: "i", `emph`: "em", `EMPH`: "em", `texttt`: "code", `textsc`: "small-caps",
	`textsuperscript`: "sup", `textsubscript`: "sub", `paragraph`: "b", `subparagraph`: "b", `KwSty`: "b", `FuncSty`: "small-caps",
	`textsf`: "", `textnormal`: "", `textrm`: "", `textup`: "", `textmd`: "", `text`: "", `mbox`: "", `hbox`: "", `makebox`: "", `fbox`: "",
	`underline`: "", `smash`: "", `url`: "", `path`: "", `lowercase`: "", `uppercase`: "", `MakeUppercase`: "", `titlecap`: "",
}

// switches are commands that change the style up to the end of the group.
var switches = map[string]string{
	`bf`: "b", `bfseries`: "b", `it`: "i", `itshape`: "i", `sl`: "i", `em`: "em", `sc`: "small-caps", `scshape`: "small-caps", `tt`: "code", `ttfamily`: "code",
}

// dropped maps commands that say nothing to a reader to their number of
// arguments.
var dropped = map[string]int{
	`label`: 1, `caption`: 1, `vspace`: 1, `hspace`: 1, `vskip`: 0, `color`: 1, `setlength`: 2, `addtolength`: 2, `setcounter`: 2, `addtocounter`: 2, `stepcounter`: 1, `refstepcounter`: 1,
	`renewcommand`: 2, `newcommand`: 2, `providecommand`: 2, `algrenewcommand`: 2, `algnewcommand`: 2, `fontsize`: 2, `selectfont`: 0, `setstretch`: 1,
	`noindent`: 0, `indent`: 0, `centering`: 0, `raggedright`: 0, `small`: 0, `footnotesize`: 0, `scriptsize`: 0, `tiny`: 0, `normalsize`: 0, `large`: 0, `Large`: 0,
	`normalfont`: 0, `rm`: 0, `sf`: 0, `sffamily`: 0, `rmfamily`: 0, `upshape`: 0, `mdseries`: 0, `boldmath`: 0, `unboldmath`: 0, `leavevmode`: 0, `protect`: 0, `relax`: 0, `ignorespaces`: 0, `unskip`: 0,
	`hfill`: 0, `hfil`: 0, `vfill`: 0, `clearpage`: 0, `newpage`: 0, `pagebreak`: 0, `linebreak`: 0, `nopagebreak`: 0, `allowbreak`: 0, `sloppy`: 0, `FloatBarrier`: 0, `phantomsection`: 0, `lipicsEnd`: 0,
	`begingroup`: 0, `endgroup`: 0, `bgroup`: 0, `egroup`: 0, `fi`: 0, `else`: 0, `iftrue`: 0, `null`: 0, `strut`: 0, `phantom`: 1, `vphantom`: 1, `hphantom`: 1, `pagestyle`: 1, `thispagestyle`: 1,
	`bibliography`: 1, `bibliographystyle`: 1, `addcontentsline`: 3, `index`: 1, `marginpar`: 1, `thanks`: 1, `Needspace`: 1, `rule`: 2, `includegraphics`: 1, `rowcolor`: 1, `cellcolor`: 1, `hypertarget`: 1, `definecolor`: 3, `todo`: 1, `nocite`: 1, `captionsetup`: 1, `hypersetup`: 1, `footnotemark`: 0, `addlinespace`: 0,
	`DontPrintSemicolon`: 0, `PrintSemicolon`: 0, `LinesNumbered`: 0, `LinesNotNumbered`: 0, `RestyleAlgo`: 1, `nl`: 0, `SetNlSty`: 3, `SetNoFillComment`: 0, `SetKwIF`: 8, `SetKwRepeat`: 3, `IncMargin`: 1, `DecMargin`: 1, `BlankLine`: 0,
	`algstore`: 1, `algrestore`: 1, `algblock`: 2, `algtext`: 1, `BeginBox`: 0, `EndBox`: 0, `algsetup`: 1, `hrule`: 0, `hline`: 0, `aboverulesep`: 0, `belowrulesep`: 0, `par`: 0, `lineskip`: 0,
}

var symbols = map[string]string{
	`S`: "§", `P`: "¶", `ldots`: "…", `dots`: "…", `textellipsis`: "…", `quad`: "\u2003", `qquad`: "\u2003\u2003", `enspace`: "\u2002", `thinspace`: "\u2009", `space`: " ", `slash`: "/",
	`qed`: "□", `qedhere`: "", `xspace`: "", `textbackslash`: `\`, `textasciitilde`: "~", `textasciicircum`: "^", `textendash`: "–", `textemdash`: "—", `textbar`: "|", `textless`: "<", `textgreater`: ">", `textunderscore`: "_", `textquotesingle`: "'",
	`LaTeX`: "LaTeX", `TeX`: "TeX", `ss`: "ß", `o`: "ø", `O`: "Ø", `l`: "ł", `L`: "Ł", `ae`: "æ", `AE`: "Æ", `oe`: "œ", `aa`: "å", `AA`: "Å", `i`: "ı", `j`: "ȷ", `dag`: "†", `ddag`: "‡", `textdagger`: "†", `copyright`: "©", `textdegree`: "°", `euro`: "€", `pounds`: "£",
	`KwTo`: " to ", `algorithmicindent`: "", `linewidth`: "", `textwidth`: "", `itemsep`: "", `parskip`: "", `baselineskip`: "", `cmark`: "✓", `xmark`: "✗", `checkmark`: "✓", `bullet`: "•", `item`: "• ",
}

// accents maps the commands that put a mark on a letter to that mark.
var accents = map[string]string{
	`'`: "\u0301", "`": "\u0300", `^`: "\u0302", `"`: "\u0308", `~`: "\u0303", `=`: "\u0304", `.`: "\u0307",
	`H`: "\u030b", `c`: "\u0327", `v`: "\u030c", `u`: "\u0306", `k`: "\u0328", `r`: "\u030a", `d`: "\u0323", `b`: "\u0331",
}

// mathEnvironments maps display environments to one that KaTeX can draw. An
// empty name leaves only the content. None of them are numbered, because the
// numbers would not be those of the paper.
var mathEnvironments = map[string]string{
	"equation": "", "displaymath": "", "dmath": "", "math": "", "align": "align*", "talign": "align*", "flalign": "align*", "gather": "gather*", "multline": "gather*",
	"alignat": "alignat*", "eqnarray": "array", "aligned": "aligned", "gathered": "gathered", "split": "split", "cases": "cases", "array": "array",
}

// environments that are shown as source.
var sourceEnvironments = map[string]bool{
	"tabular": true, "tabularx": true, "tabulary": true, "longtable": true, "tblr": true, "tikzpicture": true, "verbatim": true, "Verbatim": true, "lstlisting": true, "minted": true, "filecontents": true,
	"figure": true, "table": true, "wrapfigure": true, "wraptable": true, "Highlighting": true, "forest": true,
}

// environmentArguments counts the arguments of environments whose content is
// shown as ordinary text.
var environmentArguments = map[string]int{"minipage": 1, "adjustwidth": 2, "multicols": 1, "spacing": 1, "list": 2, "adjustbox": 1, "restatable": 2, "thmbox": 1, "wrapfig": 2, "CJK": 2}

// control maps pseudocode commands, in lower case, to the words before and
// after their condition.
var control = map[string][2]string{
	"if": {"if", "then"}, "elsif": {"else if", "then"}, "elseif": {"else if", "then"}, "for": {"for", "do"}, "foreach": {"for each", "do"},
	"forall": {"for all", "do"}, "while": {"while", "do"}, "parfor": {"for", "do in parallel"},
}

// headers maps pseudocode commands, in lower case, to the word that they print.
var headers = map[string]string{
	"require": "Require:", "ensure": "Ensure:", "input": "Input:", "output": "Output:", "kwin": "Input:", "kwout": "Output:", "kwinput": "Input:", "kwoutput": "Output:",
	"kwdata": "Data:", "kwresult": "Result:", "data": "Data:", "result": "Result:", "initialize": "Initialize:",
}

// keyword is a pseudocode command that the paper defines.
type keyword struct {
	kind          string // The defining command, such as SetKwInOut.
	before, after string
}

type typesetter struct {
	out  strings.Builder
	tags []string // Elements open in the current block.
	open bool     // A paragraph or line of code is open.

	inline     bool // There are no blocks.
	code       bool // Each block is a line of code.
	semicolons bool // Lines end with \; and blocks are arguments, as in algorithm2e.
	depth      int  // Indentation of the current line.
	words      map[string]keyword
}

func pre(src string) string {
	return "<pre>" + html.EscapeString(strings.Trim(src, "\r\n")) + "</pre>"
}

// block opens a paragraph or a line of code, if none is open.
func (r *typesetter) block() {
	if r.open || r.inline {
		return
	}
	r.open = true
	if !r.code {
		r.out.WriteString("<p>")
		return
	}
	r.out.WriteString(`<div class="line">`)
	for range min(r.depth, 12) {
		r.out.WriteString("<i></i>") // One step of indentation.
	}
	r.out.WriteString("<div>")
}

func (r *typesetter) endBlock() {
	r.closeTags(0)
	if r.open && r.code {
		r.out.WriteString("</div></div>\n")
	} else if r.open {
		r.out.WriteString("</p>\n")
	}
	r.open = false
}

func (r *typesetter) openTag(name string) {
	r.block()
	r.tags = append(r.tags, name)
	if name == "small-caps" {
		r.out.WriteString(`<span class="sc">`)
	} else {
		r.out.WriteString("<" + name + ">")
	}
}

// closeTags closes elements until n are left. There may be fewer already, if a
// block ended in between.
func (r *typesetter) closeTags(n int) {
	for len(r.tags) > n {
		name := r.tags[len(r.tags)-1]
		r.tags = r.tags[:len(r.tags)-1]
		if name == "small-caps" {
			name = "span"
		}
		r.out.WriteString("</" + name + ">")
	}
}

// styled shows LaTeX in an element, or in none if the name is empty.
func (r *typesetter) styled(tag, src string) {
	n := len(r.tags)
	if tag != "" {
		r.openTag(tag)
	}
	r.run(src)
	r.closeTags(n)
}

func (r *typesetter) text(s string) {
	if !r.open && strings.TrimSpace(s) == "" && !r.inline {
		return
	}
	r.block()
	r.out.WriteString(html.EscapeString(s))
}

func (r *typesetter) bold(s string) {
	r.block()
	r.out.WriteString("<b>" + html.EscapeString(s) + "</b> ")
}

func (r *typesetter) math(src string, display bool) {
	src = strings.TrimSpace(mathGroups.Replace(mathLabel.ReplaceAllString(src, "")))
	src = mathAccent.ReplaceAllString(src, `\$1{$2}`)
	if src == "" {
		return
	}
	r.block()
	class := "math"
	if display {
		class = "math display"
	}
	r.out.WriteString(`<span class="` + class + `">` + html.EscapeString(src) + "</span>")
}

// labels shows what a reference points to. The printed numbers are not known.
func (r *typesetter) labels(keys string, brackets bool) {
	parts := strings.Split(keys, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	text := strings.Join(parts, ", ")
	if brackets {
		if len(parts) > 2 {
			text = strings.Join(parts[:2], ", ") + ", …"
		}
		text = "[" + text + "]"
	}
	r.block()
	r.out.WriteString(`<span class="ref">` + html.EscapeString(text) + "</span>")
}

var typography = strings.NewReplacer("``", "“", "''", "”", "`", "‘", "'", "’", "---", "—", "--", "–", "~", "\u00a0")

// run typesets src into the current block. Styles set in it end with it.
func (r *typesetter) run(src string) {
	n := len(r.tags)
	for i := 0; i < len(src); {
		kind, size := scan(src[i:])
		raw := src[i : i+size]
		next := i + size
		switch kind {
		case OpenBrace:
			args := NewArgReader(src, i)
			if arg, err := args.Required(); err == nil {
				r.styled("", arg.Body)
				next = args.Offset()
			}
		case Newline:
			rest := strings.TrimLeft(src[next:], " \t")
			if rest != "" && (rest[0] == '\n' || rest[0] == '\r') && (!r.code || r.semicolons) {
				r.endBlock()
			} else {
				r.text(" ")
			}
		case Text:
			if at := strings.IndexByte(raw, '$'); at >= 0 {
				r.text(typography.Replace(raw[:at]))
				next = r.dollar(src, i+at)
			} else {
				r.text(typography.Replace(raw))
			}
		case ControlSymbol:
			next = r.symbol(src, raw[1:], next)
		case ControlWord:
			next = r.word(src, raw[1:], next)
		}
		i = next
	}
	r.closeTags(n)
}

// dollar shows the formula that starts at the $ at start, and returns where it
// ends.
func (r *typesetter) dollar(src string, start int) int {
	mark := "$"
	if strings.HasPrefix(src[start:], "$$") {
		mark = "$$"
	}
	body := start + len(mark)
	depth := 0
	for i := body; i < len(src); {
		kind, n := scan(src[i:])
		switch kind {
		case OpenBrace:
			depth++
		case CloseBrace:
			depth--
		case Text:
			// A $ in braces belongs to text within the formula.
			if at := strings.Index(src[i:i+n], mark); at >= 0 && depth <= 0 {
				r.math(src[body:i+at], mark == "$$")
				return i + at + len(mark)
			}
		}
		i += n
	}
	r.text(mark) // It never ends.
	return body
}

// symbol handles a backslash and one other character. It returns where to go on.
func (r *typesetter) symbol(src, name string, next int) int {
	switch name {
	case "(", "[":
		closing := map[string]string{"(": `\)`, "[": `\]`}[name]
		if n := strings.Index(src[next:], closing); n >= 0 {
			r.math(src[next:next+n], name == "[")
			return next + n + 2
		}
	case `\`:
		args := NewArgReader(src, next)
		args.skip('*')
		args.Optional()
		if r.code {
			r.endBlock()
		} else if r.open || r.inline {
			r.out.WriteString("<br>")
		}
		return args.Offset()
	case ";":
		if r.semicolons {
			r.endBlock()
		} else {
			r.text(" ")
		}
	case ",", ":", ">":
		r.text("\u2009")
	case " ", "\n", "\t", "\r\n":
		r.text(" ")
	case "%", "_", "&", "#", "$", "{", "}":
		r.text(name)
	default:
		if _, ok := accents[name]; ok {
			return r.accent(src, name, next)
		}
	}
	return next
}

func (r *typesetter) accent(src, name string, next int) int {
	args := NewArgReader(src, next)
	arg, err := args.Required()
	if err != nil {
		return next
	}
	letter := strings.NewReplacer(`\i`, "i", `\j`, "j", "{", "", "}", "").Replace(arg.Body)
	if letter == "" {
		return args.Offset()
	}
	_, size := scan(letter)
	for i := range letter {
		if i > 0 {
			size = i
			break
		}
	}
	r.text(norm.NFC.String(letter[:size] + accents[name] + letter[size:]))
	return args.Offset()
}

// word handles a command, whose arguments start at next. It returns where to go
// on.
func (r *typesetter) word(src, name string, next int) int {
	args := NewArgReader(src, next)
	required := func() string {
		arg, _ := args.Required()
		return arg.Body
	}
	if r.code && r.pseudocode(src, name, args) {
		return args.Offset()
	}
	if tag, ok := styles[name]; ok {
		if name == "paragraph" || name == "subparagraph" {
			r.endBlock()
		}
		args.skip('*')
		args.Optional()
		args.Optional()
		r.styled(tag, required())
		return args.Offset()
	}
	if tag, ok := switches[name]; ok {
		r.openTag(tag)
		return next
	}
	if count, ok := dropped[name]; ok {
		if name == "par" && !r.code {
			r.endBlock()
		}
		if count > 0 {
			args.skip('*')
		}
		for i := range count {
			if i < 2 {
				args.Optional() // As in \newcommand{\x}[1]{...}.
				args.Optional()
			}
			args.Required()
		}
		return args.Offset()
	}
	if s, ok := symbols[name]; ok {
		r.text(s)
		return next
	}
	if _, ok := accents[name]; ok {
		return r.accent(src, name, next)
	}
	lower := strings.ToLower(name)
	switch {
	case name == "begin":
		return r.environment(src, required(), args)
	case name == "end": // Without a beginning.
		required()
	case name == "smallskip" || name == "medskip" || name == "bigskip" || name == "newline":
		r.endBlock()
	case strings.HasSuffix(lower, "section"):
		r.endBlock()
		args.skip('*')
		args.Optional()
		r.styled("b", required())
		r.endBlock()
	case name == "ensuremath":
		r.math(required(), false)
	case strings.HasPrefix(name, "math") || name == "operatorname":
		args.Required()
		r.math(src[next-len(name)-1:args.Offset()], false)
	case strings.Contains(lower, "cite") || name == "gls" || name == "ac" || name == "acp" || name == "acs":
		args.skip('*')
		args.Optional()
		args.Optional()
		if strings.Contains(lower, "cite") {
			r.labels(required(), true)
		} else {
			r.styled("", required())
		}
	case name == "looseness":
		return next + len(looseness.FindString(src[next:]))
	case name == "kern":
		return next + len(kern.FindString(src[next:]))
	case name == "iffalse":
		return next + skipped(src[next:])
	case name == "hyperref":
		args.Optional()
		r.styled("", required())
	case strings.HasSuffix(lower, "ref"):
		args.skip('*')
		args.Optional()
		r.labels(required(), false)
	case name == "href" || name == "textcolor" || name == "colorbox" || name == "hyperlink" || name == "raisebox" || name == "scalebox":
		args.Optional()
		required()
		args.Optional()
		r.styled("", required())
	case name == "resizebox" || name == "parbox":
		args.Optional()
		required()
		if name == "resizebox" {
			required()
		}
		r.styled("", required())
	case name == "texorpdfstring":
		shown := required()
		required()
		r.styled("", shown)
	case name == "footnote":
		args.Optional()
		r.text(" (")
		r.styled("", required())
		r.text(")")
	case name == "verb" && next < len(src):
		if n := strings.IndexByte(src[next+1:], src[next]); n >= 0 {
			r.openTag("code")
			r.text(src[next+1 : next+1+n])
			r.closeTags(len(r.tags) - 1)
			return next + n + 2
		}
	case strings.HasSuffix(name, "name") && len(name) > 4: // As in \lemmaname.
		r.text(strings.ToUpper(name[:1]) + name[1:len(name)-4])
	case args.next() == '{':
		// Unknown. Its argument is most likely text.
	default:
		r.block()
		r.out.WriteString("<code>" + html.EscapeString(`\`+name) + "</code>")
		return next
	}
	return args.Offset()
}

// environment shows the environment whose \begin{name} was just read.
func (r *typesetter) environment(src, name string, args *ArgReader) int {
	start := args.Offset()
	begin, end := `\begin{`+name+`}`, `\end{`+name+`}`
	stop, after := len(src), len(src)
	for i, depth := start, 1; i < len(src); i++ {
		if strings.HasPrefix(src[i:], begin) {
			depth++
		} else if strings.HasPrefix(src[i:], end) {
			if depth--; depth == 0 {
				stop, after = i, i+len(end)
				break
			}
		}
	}
	body := src[start:stop]
	args = NewArgReader(body, 0)
	base := strings.TrimSuffix(name, "*")

	if env, ok := mathEnvironments[base]; ok {
		switch {
		case base == "eqnarray":
			body = `\begin{array}{rcl}` + body + `\end{array}`
		case env != "":
			body = `\begin{` + env + `}` + body + `\end{` + env + `}`
		}
		r.math(body, base != "math")
		return after
	}
	r.endBlock()
	switch {
	case sourceEnvironments[base]:
		r.out.WriteString(pre(begin + body + end))
	case base == "algorithmic" || base == "algorithmicx":
		args.Optional()
		code, depth := r.code, r.depth
		r.code, r.depth = true, 0
		r.run(body[args.Offset():])
		r.endBlock()
		r.code, r.depth = code, depth
	case strings.Contains(body, `\item`) && !strings.Contains(body[:strings.Index(body, `\item`)], `\begin{`):
		options, _, _ := args.Optional()
		r.list(base, options.Body, body[args.Offset():])
	default:
		options, _, _ := args.Optional()
		if m := boxTitle.FindStringSubmatchIndex(options.Body); m != nil { // As in tcolorbox.
			title, _ := NewArgReader(options.Body, m[2]).Required()
			if options.Body[m[2]:m[3]] != "{" {
				title.Body = options.Body[m[2]:m[3]]
			}
			r.styled("b", title.Body)
			r.endBlock()
		}
		for range environmentArguments[base] {
			args.Required()
		}
		r.run(body[args.Offset():])
	}
	r.endBlock()
	return after
}

// skipped returns the length of the text after \iffalse that LaTeX leaves out.
// It is zero if the condition never ends.
func skipped(src string) int {
	depth := 0
	for _, m := range hidden.FindAllStringSubmatchIndex(src, -1) {
		switch word := src[m[2]:m[3]]; {
		case word == "iff": // The symbol.
		case word != "fi" && word != "else":
			depth++
		case depth == 0:
			return m[1]
		case word == "fi":
			depth--
		}
	}
	return 0
}

func (r *typesetter) list(name, options, body string) {
	tag, attributes := "ul", ""
	if strings.Contains(name, "enum") || listLabel.MatchString(options) {
		tag = "ol"
		if m := listLabel.FindStringSubmatch(options); m != nil {
			attributes = ` type="` + map[string]string{"roman": "i", "Roman": "I", "alph": "a", "Alph": "A", "arabic": "1", "": m[2]}[m[1]] + `"`
			if strings.Contains(options, "(") {
				attributes += ` class="parens"`
			}
		}
	}
	// Lists are not lines of code, even in an algorithm.
	code := r.code
	r.code = false
	r.out.WriteString("<" + tag + attributes + ">")
	depth, from, items := 0, -1, 0
	item := func(end int) {
		if from < 0 {
			return
		}
		args := NewArgReader(body[:end], from)
		label, named, _ := args.Optional()
		if named {
			r.out.WriteString(`<li class="named">`)
			r.styled("b", label.Body)
			r.text(" ")
		} else {
			r.out.WriteString("<li>")
		}
		r.run(body[args.Offset():end])
		r.endBlock()
		r.out.WriteString("</li>")
		items++
	}
	for tok := range Tokenize(body) {
		switch tok.Raw {
		case `\begin`:
			depth++
		case `\end`:
			depth--
		case `\item`:
			if depth == 0 {
				item(tok.Offset)
				from = tok.Offset + len(tok.Raw)
			}
		}
	}
	item(len(body))
	r.out.WriteString("</" + tag + ">\n")
	r.code = code
}

// pseudocode handles the commands of the algorithmic and algorithm2e packages.
// It returns false for other commands.
func (r *typesetter) pseudocode(src, name string, args *ArgReader) bool {
	required := func() string {
		arg, _ := args.Required()
		return arg.Body
	}
	lower := strings.ToLower(name)
	line := func(before, condition, after string) {
		r.endBlock()
		r.bold(before)
		r.styled("", condition)
		if after != "" {
			r.text(" ")
			r.bold(after)
		}
	}
	// In algorithm2e the body is an argument. Otherwise it goes on until the
	// matching end command.
	body := func(sameLine bool) {
		switch {
		case !r.semicolons:
			r.endBlock()
			r.depth++
		case sameLine:
			r.run(required())
			r.endBlock()
		default:
			r.endBlock()
			r.depth++
			r.run(required())
			r.endBlock()
			r.depth--
		}
	}

	if kw, ok := r.words[name]; ok {
		switch kw.kind {
		case "SetKwInOut", "SetKwInput":
			line(strings.TrimSuffix(kw.before, ":")+":", required(), "")
			r.endBlock()
		case "SetKwFunction", "SetKwData", "SetKw":
			r.block()
			if kw.kind == "SetKw" {
				r.bold(kw.before)
				break
			}
			// The name may not use other keywords, since they could be circular.
			words := r.words
			r.words = map[string]keyword{}
			r.styled("small-caps", kw.before)
			r.words = words
			if args.pos < len(src) && src[args.pos] == '{' {
				r.text("(")
				r.styled("", required())
				r.text(")")
			}
		case "SetKwComment":
			r.comment(args)
		case "SetKwBlock":
			line(kw.before, "", "")
			body(false)
		default: // SetKwProg and SetKwFor.
			line(kw.before, required(), kw.after)
			body(false)
		}
		return true
	}
	if strings.HasPrefix(name, "SetKw") && dropped[name] == 0 {
		names, before := strings.Split(required(), ","), strings.Split(required(), ",")
		kw := keyword{kind: name}
		switch name {
		case "SetKwProg", "SetKwFor":
			kw.after = required()
			required()
		case "SetKwComment", "SetKwBlock":
			required()
		}
		for i, defined := range names {
			kw.before = before[min(i, len(before)-1)]
			r.words[strings.TrimPrefix(strings.TrimSpace(defined), `\`)] = kw
		}
		return true
	}

	short := strings.TrimPrefix(strings.TrimPrefix(lower, "u"), "l") // As in \uIf and \lIf.
	if words, ok := control[short]; ok {
		if !r.semicolons && strings.HasPrefix(short, "els") {
			r.depth = max(r.depth-1, 0)
		}
		args.Optional()
		line(words[0], required(), words[1])
		body(lower[0] == 'l')
		return true
	}
	switch short {
	case "else":
		if !r.semicolons {
			r.depth = max(r.depth-1, 0)
		}
		line("else", "", "")
		body(lower[0] == 'l')
		return true
	case "eif":
		line("if", required(), "then")
		body(false)
		line("else", "", "")
		body(false)
		return true
	}
	if word, ok := headers[lower]; ok {
		r.endBlock()
		r.bold(word)
		if args.next() == '{' {
			r.styled("", required())
			r.endBlock()
		}
		return true
	}
	switch lower {
	case "state", "statex", "statei":
		r.endBlock()
		if args.pos < len(src) && src[args.pos] == '[' {
			args.Optional()
		}
	case "return", "kwret":
		if name == "RETURN" {
			r.endBlock()
		}
		r.bold("return")
	case "comment", "tcp", "tcc", "lcomment", "tcpy", "commentsty":
		r.comment(args)
	case "repeat":
		if r.semicolons {
			until := required()
			line("repeat", "", "")
			body(false)
			line("until", until, "")
			break
		}
		line("repeat", "", "")
		body(false)
	case "until":
		r.depth = max(r.depth-1, 0)
		line("until", required(), "")
		r.endBlock()
	case "loop", "begin":
		if lower == "begin" && !(name == "Begin" && r.semicolons) {
			return false
		}
		line(lower, "", "")
		body(false)
	case "procedure", "function":
		line(lower, "", "")
		r.call(required(), required())
		body(false)
	case "call":
		r.call(required(), required())
	case "indp":
		r.depth++
	case "indm":
		r.depth = max(r.depth-1, 0)
	case "and", "or", "not", "to", "true", "false", "print", "break", "continue":
		r.bold(lower)
	default:
		if strings.HasPrefix(lower, "end") && len(name) > 3 {
			r.endBlock()
			r.depth = max(r.depth-1, 0)
			break
		}
		// A block that the paper defines, with an end command of its own.
		if !r.semicolons && (strings.Contains(src, `\End`+name) || strings.Contains(src, `\END`+name)) {
			condition := ""
			if args.next() == '{' {
				condition = required()
			}
			line(lower, condition, "")
			body(false)
			break
		}
		return false
	}
	return true
}

func (r *typesetter) call(name, arguments string) {
	r.styled("small-caps", name)
	r.text("(")
	r.styled("", arguments)
	r.text(")")
}

func (r *typesetter) comment(args *ArgReader) {
	args.skip('*')
	args.Optional()
	arg, _ := args.Required()
	r.block()
	r.out.WriteString(` <span class="comment">`)
	n := len(r.tags)
	r.tags = append(r.tags, "span")
	r.text("▷ ")
	r.run(arg.Body)
	r.closeTags(n)
	if r.semicolons {
		r.endBlock()
	}
}
