# Reading a single paper

These commands work on one arXiv source bundle. They need no database or model.

## Inspect a bundle

`inspect` lists the TeX files and likely root documents.

```sh
go run ./cmd/saline inspect paper.tar.gz
```

The command prints JSON, for example:

```json
{
  "format": "tar.gz",
  "files": [
    {"path": "paper.tex", "size": 1234},
    {"path": "sections/method.tex", "size": 567}
  ],
  "declared_roots": ["paper.tex"],
  "root_candidates": ["paper.tex"]
}
```

Tar results include only regular files ending in `.tex` (case-sensitive), sorted
by archive path. A single gzip-compressed text file is reported as `main.tex`
with format `gzip`. Sizes are in bytes.

`declared_roots` lists the files marked `toplevel` in the bundle's
[`00README.json`](https://info.arxiv.org/help/00README.html), in declared order.
arXiv generates this file for recent submissions. Prefer it when present. The
list is empty if the file is missing, malformed, or marks nothing. Declared
names are not checked against the archive.

`root_candidates` lists files with a literal `\documentclass` declaration
followed by `\begin{document}` in the first 1 MiB. The check skips `%` line
comments and handles escaped percent signs. It does not expand macros, follow
includes, or interpret conditionals or verbatim text. An empty list means no
match. Multiple matches are listed in path order without choosing a winner.

Only gzip-compressed inputs are supported, with a 64 MiB decompressed limit.
Standalone sources must be nonempty UTF-8 text containing only printable
characters, tabs, line breaks, or form feeds.

## Flatten a paper

`flatten` prints the paper as one LaTeX text in reading order, with each `\input`,
`\include`, `\subfile` and `\subfileinclude` replaced by the file it names.

```sh
go run ./cmd/saline flatten paper.tar.gz > paper.tex
```

If the bundle has more than one root, name one after the file. Paths start at
the top of the bundle, as on arXiv. Includes that cannot be followed stay in the
text and are reported on standard error, for example:

```
main.tex:12:1: \input: "sections/gone" is not in the bundle
```

Text after `\end{document}` is dropped. Commands in macro definitions and
verbatim text are left alone. `\includeonly`, local packages, and `\import` are not
followed.

Text that the paper turns off is left out: with `\iffalse`, with `\if0`, or with a
switch made by `\newif`, such as `\ifdraft` after `\draftfalse`. Other conditionals
stay as written. If a conditional has no matching `\fi`, nothing is left out.

## Extract statements

`extract` lists the paper's theorems, lemmas, definitions, algorithms and
similar statements in reading order, as JSON.

```sh
go run ./cmd/saline extract paper.tar.gz
```

```json
[
  {
    "environment": "lem",
    "name": "Lemma",
    "title": "Selection identity",
    "labels": ["lem:selection"],
    "body": "\\label{lem:selection}\nFor every $A$, $\\OPT(A)$ ...",
    "text": "\\label{lem:selection}\nFor every $A$, $\\operatorname{OPT}(A)$ ...",
    "path": "sections/method.tex",
    "line": 306,
    "column": 1
  }
]
```

Environments come from `\newtheorem` and `\declaretheorem`, in the paper or in
style and class files in the bundle. Common names such as `theorem` and `lemma`
also work without a declaration. `restatable` environments are supported.
`labels` leaves out labels that belong to a nested equation or list.

Algorithms come from the `algorithm`, `algorithm2e` and `algo` environments and
a few common wrappers. The name is `Algorithm` and the title is the caption. The
pseudocode stays as LaTeX, whichever package it uses, and `labels` includes the
labels of its lines. Pseudocode outside such a box is not found.

`before` and `after`, when present, give nearby paragraphs from the same section.
`body` is what the author wrote. `text` and `title` have the paper's own macros
expanded and comments removed. Macros come from `\newcommand` and its variants,
`\DeclareMathOperator`, `\let` and simple `\def`, in the paper or in style files
in the bundle. A definition applies from where it appears to the end of its
group. If expansion does not end, `text` is the same as `body` and the problem
is reported on standard error. Shorthands such as `\bthm` for `\begin{theorem}`
are recognized.

Environments that wrap a theorem, such as
`\newenvironment{boxed}[1]{\begin{theorem}[#1]}{\end{theorem}}`, are recognized
too, with the title and label that they set. A theorem repeated in an appendix
through such an environment is listed again.

`\NewDocumentCommand` works with the argument types `m`, `o`, `O`, `s`, `g` and
`G`, and `\DeclarePairedDelimiter` with its `X` and `XPP` variants. Conditionals
that only test a macro's arguments are evaluated: `\IfValueTF` and its relatives,
`\ifthenelse` with `\isempty` or `\equal`, `\ifblank`, and the usual forms of
`\ifx` and `\if`. So are switches made by `\newif`.

Macros with delimited parameters and conditionals that depend on anything else,
such as `\ifmmode`, are left as written. Printed numbers such as "Lemma 3.2" are not included yet.
