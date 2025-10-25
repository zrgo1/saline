# Pilot corpus

`pilot.json` pins five CC BY 4.0 papers from arXiv, three from cs.DS and two
from cs.LG. Only metadata is stored here. Fetch the sources from arXiv.

## First look

An exploratory run applied the argument reader to common commands in every
`.tex`, `.sty` and `.cls` file. The probe is not in the repository, so treat
these counts as notes, not benchmark results.

- 2,668 command uses were read without an error. The arguments were not checked
  by hand.
- 5 uses failed. In each, the command was a name being defined or a loop
  variable, as in `\renewcommand{\section}{...}`. Code that scans for commands
  must skip these.
- All five bundles include `00README.json`, and its declared root matches the
  one found from the source text.

## What the papers use

- **Theorems:** `\newtheorem` in four papers, including the starred form in two.
  The fifth uses `\declaretheorem` from thmtools, and also `restatable`.
- **Macros:** mostly `\newcommand` with zero to two arguments. Some omit the
  braces around the name (`\newcommand\fb[1]{...}`). One paper uses
  `\DeclareMathOperator`. `\def` is mostly confined to class and style files.
- **Algorithms:** `algorithmic`, `algpseudocode` (two papers), `algorithm2e`, and
  one environment defined by the authors.
- **Includes:** two papers split their text with `\input`, one of them with
  nested includes and paths relative to the root file.

## Statement extraction

`saline extract` was compared with arXiv's HTML version of each paper, which
LaTeXML makes independently. The comparison script is not in the repository
yet, so this is also a note, not a benchmark result.

- LaTeXML shows 97 theorem-like blocks and Saline finds 95. The other two repeat
  an earlier theorem through a wrapper environment defined by the authors.
- For all 95, the environment, printed name, presence of a title and prose words
  agree.
- Formulas were compared after macro expansion, as unordered tokens with styling
  and grouping braces removed. 92 of 95 statements match exactly. The other
  three differ in how LaTeXML writes operators, `\substack` and text in math.
