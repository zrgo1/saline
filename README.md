# Saline

Saline takes a first step toward searching inside papers: identifying TeX source
candidates in local arXiv source bundles.

```sh
go run ./cmd/saline inspect paper.tar.gz
```

The command prints JSON, for example:

```json
{"format":"tar.gz","files":[{"path":"paper.tex","size":1234}]}
```

Tar results include only regular files ending in `.tex` (case-sensitive), sorted
by archive path. A single gzip-compressed text file is reported as `main.tex`
with format `gzip`. Sizes are in bytes.

Only gzip-compressed inputs are supported, with a 64 MiB decompressed limit.
Standalone sources must be nonempty UTF-8 text containing only printable
characters, tabs, line breaks, or form feeds. Listing a candidate does not verify
that it is TeX, identify the root document, or parse its contents.
Nothing is downloaded, extracted to disk, or executed.
