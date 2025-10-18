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
