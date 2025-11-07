# Saline

Saline aims to make the contents of research papers searchable. So far it reads
local arXiv source bundles. Nothing is downloaded, extracted to disk, or
executed.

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

`flatten` prints the paper as one LaTeX text in reading order, with each `\input`
and `\include` replaced by the file it names.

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
verbatim text are left alone. Conditionals such as `\iffalse`, `\includeonly`,
local packages, and `\import` or `\subfile` are not followed.

## Extract statements

`extract` lists the paper's theorems, lemmas, definitions and similar
statements in reading order, as JSON.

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

`body` is what the author wrote. `text` and `title` have the paper's own macros
expanded and comments removed. Macros come from `\newcommand` and its variants,
`\DeclareMathOperator`, `\let` and simple `\def`, in the paper or in style files
in the bundle. A definition applies from where it appears to the end of its
group. If expansion does not end, `text` is the same as `body` and the problem
is reported on standard error. Shorthands such as `\bthm` for `\begin{theorem}`
are recognized.

Macros with delimited parameters, `\NewDocumentCommand` and
`\DeclarePairedDelimiter` are left as written. Statements inside custom wrapper
environments are not found, text disabled with `\iffalse` is still listed, and
printed numbers such as "Lemma 3.2" are not included yet.

## Search

Search needs Postgres. `compose.yaml` runs one on port 5433, open only to this
machine.

```sh
docker compose up -d --wait
go run ./cmd/eval fetch corpus/eval.json       # download the papers, once
go run ./cmd/saline index corpus/eval.json
go run ./cmd/saline search "lower bound for online coloring"
```

Indexing a paper again replaces its statements. Set `SALINE_DATABASE_URL` to use
another database.

A statement matches if it shares any word with the query, after stemming.
Formulas are indexed by symbol name, so `lambda` finds `$\lambda$`. Results are
ranked with BM25, which gives rare words more weight. It also counts matches in
the statement's title and the paper's title. Postgres does the stemming, and the
inverted index and scoring are Saline's own. `corpus/README.md` describes how
search quality is measured.

Store tests need a database and are skipped without one:

```sh
SALINE_TEST_DATABASE_URL=postgres://saline:saline@localhost:5433/saline go test ./...
```

## Evaluate

`eval` compares extraction with arXiv's HTML versions on pinned papers. See
[`corpus/README.md`](corpus/README.md) for the method and results.
