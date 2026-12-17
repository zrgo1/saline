# Saline

Saline searches inside research papers. Ask a question in plain words, and it
returns the theorem, definition, algorithm or paragraph that answers it, with its
exact text, the text around it, and a link to the paper. It reads the LaTeX
source that authors upload to arXiv, and serves people over HTTP and coding
agents over [MCP](https://modelcontextprotocol.io).

For example, among 82,000 statements and 286,000 paragraphs from 3,966 papers:

```
$ saline search "assign jobs to machines without knowing how fast the machines are" algorithm
1. Algorithm (Greedy WSPT)
   Speed-Oblivious Online Scheduling: Knowing (Precise) Speeds is not Necessary, paper.tex:488
   https://arxiv.org/abs/2302.00985v3
   \caption{Greedy WSPT}\label{alg:min-increase} \begin{algorithmic} \REQUIRE speed predictions ...
```

The paper calls this "speed-oblivious scheduling", words that the question never
uses. (Paper by Lindermayr, Megow and Rapp, CC BY 4.0.)

## How well it works

| | Result |
|---|---|
| **Extraction**, against arXiv's own HTML of 50 unseen papers | Found 651 of 691 theorem-like statements. Of those, 628 had the same prose and 577 the same math symbols. 34 of the 40 misses are numbered proofs, which Saline leaves out on purpose. The other six have been fixed since. |
| **Search**, 50 questions written from titles and abstracts | 37 had an answer in the top five, against 23 when only statements are searched. That was with 1,048 papers. With 3,966 it is 36. |
| **Search**, 34 questions written from statements | With 1,048 papers, the right statement came first for 26 and in the top ten for all 34. Searching statements only, it came first for 27. |
| **Search**, 20 questions written without the papers | 9 had an answer in the top five, by the verdict of two AI models. Most of the others are about results that these papers do not cover. |
| **Speed**, on an M5 Max | Among 3,966 papers, a search takes about 60 ms, or 30 ms for statements only. Indexing 1,000 papers takes 40 s, plus about 45 minutes to embed them the first time. |
| **Coding agents, told the paper**, 10 algorithms, 3 runs each | Every run was solved, with Saline or with the web alone. The median time fell from 31 s to 13 s, and input tokens from 182,000 to 52,000. |
| **Coding agents, told only the problem**, 10 algorithms, 3 runs each | 29 of 30 solved with Saline, 17 with the web alone. In 10 of the 13 failures the agent never searched the web. Running those four tasks again with an instruction to search brings the web to 23. |

What these numbers don't show:

- AI models wrote the search questions and the agent tasks, and judged most of the
  answers. The results compare versions of Saline better than they predict real use.
- The 50 questions are each about a paper in the index, which makes them easier than
  a real search.
- The 34 questions were scored several times as search changed. Choices were
  made on 34 other questions.
- All the papers in the agent tests were in the index, which favors Saline. When the
  prompt named the paper, Saline made agents faster, not more accurate. When it did
  not, much of the gain came from agents using Saline without being told to, while
  they often skipped the web. The hidden tests also rejected some good answers from
  the web. The tokens saved are mostly those of a small model that reads web pages.

The method and full results are in [`corpus/README.md`](corpus/README.md) for
extraction and search, and [`benchmark/README.md`](benchmark/README.md) for
agents.

## Quick start

You need Go 1.26, Docker, and [llama.cpp](https://github.com/ggml-org/llama.cpp)
(`brew install llama.cpp`) to match by meaning. Without llama.cpp, skip the
`llama-server` and `embed` lines, and search matches words only.

```sh
docker compose up -d --wait                    # Postgres, open only to this machine
go build -o bin/saline ./cmd/saline
bin/saline migrate                             # create the tables
go run ./cmd/eval fetch corpus/pilot.json      # download five papers from arXiv
bin/saline index corpus/pilot.json
```

In a second terminal, start the embedding model. The first start downloads 0.6 GB,
and it uses about 1.8 GB of memory.

```sh
llama-server -hf Qwen/Qwen3-Embedding-0.6B-GGUF:Q8_0 --embedding --pooling last \
  -c 8192 -np 1 -b 8192 -ub 8192 --host 127.0.0.1 --port 8091
```

Then:

```sh
bin/saline embed                               # add the missing vectors
bin/saline search "compress data with many computers in few rounds"
```

`corpus/eval.json` lists 50 more papers and `corpus/large.json` another 1,000,
which take over two hours to download. [`corpus/README.md`](corpus/README.md) says how
to get the 2,951 in `corpus/more.json` and `corpus/earlier.json`. `embed` can be stopped and started again.
Indexing a paper again replaces its text, and keeps the vectors of what did not
change.

After an upgrade, a command may ask you to run `saline migrate` again. Only that
command changes the tables, and searching needs no more than read access.

Set `SALINE_DATABASE_URL` or `SALINE_EMBED_URL` to use other servers.

## Use from an agent

Saline is also an [MCP](https://modelcontextprotocol.io) server with two
read-only tools:

- `search_statements` finds statements and paragraphs by what they say, in all papers
  or one. It can return one kind only, such as algorithms.
- `get_statement` returns a search result with the paragraphs around it, which often
  define its symbols. It adds the statements and numbered equations that it refers
  to in the same paper, such as the definition behind `\cref{def:x}`.

Build the program, then register it with your agent. For Claude Code:

```sh
go build -o bin/saline ./cmd/saline
claude mcp add saline -- "$PWD/bin/saline" mcp
```

The database must be running, and the embedding server should be. References are
followed one step. Labels of sections, figures and tables are listed but not
followed, because those are not indexed.

## HTTP API

```sh
go run ./cmd/saline serve            # 127.0.0.1:8080, or give an address
curl "localhost:8080/v1/search?q=differential+privacy&limit=3"
curl "localhost:8080/v1/statements/2611.00797v1/prelim.tex:39"
```

| Endpoint | Returns |
|---|---|
| `/` | The site for people: a search that shows results typeset, how to connect an agent, the benchmarks and how it works. |
| `GET /v1/search` | `results`, best first. Takes `q`, and optionally `paper` (an arXiv ID), `kind` (`statement`, `paragraph`, or a printed name such as `algorithm`) and `limit` (1 to 50, default 10). `keywords_only` is true if the embedding server could not be reached. |
| `GET /v1/statements/{id}` | One search result with the text `before` and `after` it, the statements (`references`) and `equations` that it refers to, and its `unresolved_labels`. |
| `/mcp` | The MCP tools over streamable HTTP. |

A result's `id` is its paper, version, file and line. Errors are JSON with an
`error` message. A version in `paper` is ignored, since only one version of each
paper is stored.

A public copy runs at <https://saline.zrgo1.dev>. The server itself has no authentication or rate limit, so keep it on your own
machine, or behind a proxy that limits requests as in [`deploy`](deploy/README.md). For safety, `/mcp` rejects requests from web pages on other sites.

## How it works

1. A LaTeX tokenizer and macro expander, written for this project,
   follow a paper's includes and expand its own macros. Bundles are read in
   memory, and nothing in them is executed.
2. Theorems, definitions, algorithms and similar statements are
   found by the environments that the paper declares. Each keeps its file and
   line, the text around it, and the labels it refers to. Ordinary paragraphs are
   kept too, apart from abstracts, proofs, figures and tables.
3. Postgres stores the text, its vectors, and an inverted
   index of its words. Formulas are indexed by symbol name, so `lambda` finds
   `$\lambda$`.
4. A result's score is the similarity of the vectors plus 0.3 times the share
   of the query that the words match, by BM25. Vectors find statements that are
   worded differently, and words find exact names. Paragraphs are held back a
   little, because text that announces a theorem often matches better than the
   theorem. If the embedding server is
   not running, search says so and uses words only.

[`docs/commands.md`](docs/commands.md) covers the commands that read a single
paper (`inspect`, `flatten` and `extract`) and exactly which LaTeX they support.

## Limits

- Abstracts, proofs, tables and figures are not searched, except for algorithms
  inside figures. Neither is anything before
  a paper's first section heading.
- Statements are found only in LaTeX environments. Headings typed by hand, such
  as `\textbf{Theorem 1.}`, and pseudocode outside an algorithm box are missed.
- Papers with two root documents side by side and no arXiv metadata are skipped, as are
  those that unpack to more than 64 MiB.
- Some macros, such as those with delimited parameters, are not expanded.
- Printed numbers such as "Lemma 3.2" are not known. Use the label or the line.
- The papers indexed so far are about algorithms (cs.DS), machine learning (cs.LG
  and stat.ML), optimization (math.OC), statistics (math.ST), complexity (cs.CC) and
  information theory (cs.IT). Most are from 2024 to 2026.

## Development

```sh
docker compose up -d --wait
SALINE_TEST_DATABASE_URL=postgres://saline:saline@localhost:5433/saline go test ./...
```

Without that variable, the tests that need a database are skipped. They use a
schema of their own and leave your index alone. GitHub Actions runs all of them
on every push.

## License

The code is under the [MIT license](LICENSE). The site includes KaTeX and fonts,
whose licenses are next to them in `internal/api/web`. Papers belong to their authors and
keep their own licenses. Apart from a few short credited excerpts, they are not
part of this repository, and every search result carries its paper's license and a
link to arXiv.

## Acknowledgement

Thank you to arXiv for use of its open access interoperability. Saline is not
affiliated with or endorsed by arXiv.
