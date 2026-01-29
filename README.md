# Saline

Saline aims to make the contents of research papers searchable. It reads arXiv source bundles, extracts their theorems, definitions,
algorithms and similar statements, and serves them to people and agents. Bundles are read
in memory, and nothing in them is executed.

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

Macros with delimited parameters, `\NewDocumentCommand` and
`\DeclarePairedDelimiter` are left as written. Statements inside custom wrapper
environments are not found, text disabled with `\iffalse` is still listed, and
printed numbers such as "Lemma 3.2" are not included yet.

## Search

Search needs Postgres and, to match by meaning, a local embedding model.
`compose.yaml` runs Postgres on port 5433, open only to this machine. The model
is Qwen3-Embedding-0.6B (0.6 GB), run by llama.cpp's `llama-server` in a second
terminal. It uses about 1.8 GB of memory.

```sh
docker compose up -d --wait
llama-server -hf Qwen/Qwen3-Embedding-0.6B-GGUF:Q8_0 --embedding --pooling last \
  -c 8192 -np 1 -b 8192 -ub 8192 --host 127.0.0.1 --port 8091
```

```sh
go run ./cmd/eval fetch corpus/eval.json       # download the papers, once
go run ./cmd/saline index corpus/eval.json
go run ./cmd/saline embed                      # add the missing vectors
go run ./cmd/saline search "lower bound for online coloring"
```

`corpus/large.json` lists 1,000 more papers. Downloading those takes over an
hour, and embedding their statements about six minutes on an M5 Max. `embed` can
be stopped and started again. Indexing a paper again replaces its statements, and
keeps the vectors of those that did not change.

Set `SALINE_DATABASE_URL` or `SALINE_EMBED_URL` to use other servers. If the
embedding server is not running, search says so and matches keywords only.

A result's score is the similarity of its vector to the query's, plus 0.3 times
the share of the query that its words match. Vectors find statements that are
worded differently, and words find exact names. The word score is BM25, which
gives rare words more weight. It covers the text, the statement's title and the
paper's title, and formulas are indexed by symbol name, so `lambda` finds
`$\lambda$`. Postgres does the stemming and stores the vectors. The inverted
index and the scoring are Saline's own. `corpus/README.md` describes how search
quality is measured.

## Use from an agent

Saline is also an [MCP](https://modelcontextprotocol.io) server with two
read-only tools:

- `search_statements` finds statements by what they say, in all papers or one. It
  can return one kind only, such as algorithms.
- `get_statement` returns a statement with the paragraphs around it, which often
  define its symbols. It adds the statements and numbered equations that it refers
  to in the same paper, such as the definition behind `\cref{def:x}`.

Build the program, then register it with your agent. For Claude Code:

```sh
go build -o bin/saline ./cmd/saline
claude mcp add saline -- "$PWD/bin/saline" mcp
```

The database must be running, and the embedding server should be. References are followed one step. Labels of
sections, figures and tables are listed but not followed, because those are not
indexed.

## HTTP API

```sh
go run ./cmd/saline serve            # 127.0.0.1:8080, or give an address
curl "localhost:8080/v1/search?q=differential+privacy&limit=3"
curl "localhost:8080/v1/statements/2611.00797v1/prelim.tex:39"
```

| Endpoint | Returns |
|---|---|
| `GET /v1/search` | `results`, best first. Takes `q`, and optionally `paper` (an arXiv ID), `kind` (a printed name such as `algorithm`) and `limit` (1 to 50, default 10). `keywords_only` is true if the embedding server could not be reached. |
| `GET /v1/statements/{id}` | One statement with the text `before` and `after` it, the statements (`references`) and `equations` that it refers to, and its `unresolved_labels`. |
| `/mcp` | The MCP tools over streamable HTTP. |

A statement's `id` is its paper, version, file and line. Errors are JSON with an
`error` message. A version in `paper` is ignored, since only one version of each
paper is stored.

There is no authentication or rate limit, so keep the server on your own
machine. For safety, `/mcp` rejects requests from web pages on other sites.

## Test

Store tests need a database and are skipped without one:

```sh
SALINE_TEST_DATABASE_URL=postgres://saline:saline@localhost:5433/saline go test ./...
```

## Evaluate

`eval` compares extraction with arXiv's HTML versions on pinned papers. See
[`corpus/README.md`](corpus/README.md) for the method and results.

## Acknowledgement

Thank you to arXiv for use of its open access interoperability. Saline is not
affiliated with or endorsed by arXiv. Each paper belongs to its authors, and
every search result carries its license and a link to arXiv.
