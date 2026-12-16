# Corpora

Only metadata and results are stored here. `eval fetch` downloads missing
files from arXiv into `data/`, waiting eight seconds before each request. It
checks new downloads against the manifest and skips files already present.

```sh
go run ./cmd/eval fetch corpus/eval.json
go run ./cmd/eval run corpus/eval.json
go run ./cmd/eval run -v corpus/eval.json   # also list differences on stderr
```

## Evaluation set

`eval.json` pins 50 CC BY 4.0 papers, 25 with primary category cs.DS and 25 with
cs.LG. They were drawn from arXiv's listing of papers added or updated on 2 and
3 November 2026, leaving out the pilot papers and withdrawn papers. The eligible
papers (35 and 293) were shuffled with a fixed seed, and the first 25 usable
ones in each category were kept. Three were skipped: one had no HTML version,
one had no source, and one was PDF only.

The reference is arXiv's HTML version, made by LaTeXML from the same source. It
is independent software but not ground truth.

| First run | |
|---|---:|
| Papers processed | 49 of 50 |
| Statements LaTeXML shows | 980 |
| Found by Saline | 976 |
| Also in LaTeXML | 976 |
| Same prose | 971 |
| Same math | 886 |

Algorithms were added later and compared by caption, since LaTeXML does not read
every pseudocode package. The papers below include the five pilot papers.

| Algorithms | |
|---|---:|
| Boxes LaTeXML shows | 64 |
| Found by Saline | 62 |
| Also in LaTeXML | 62 |
| Same caption | 61 |

The two missing boxes are in the paper with two root documents. The caption that
differs has the same words, but LaTeXML puts them outside the formula. The text
of 30 random algorithms from all 1,241 was also read by eye. All were real
algorithms with the right caption, or with none in the paper. About five
contained layout commands such as `\setlength`, which are left in.

Per-paper results are in `results/eval.md`. These papers had not been used for
development before this run. Once their failures guide fixes, later scores on
them are no longer a fair test, and a new sample is needed.

- **Matched** pairs statements in order by environment name.
- **Same prose** means at least 90% of the words of four or more letters agree
  in each direction.
- **Same math** means the formulas contain exactly the same symbols after macro
  expansion, ignoring order, grouping braces and styling. It is strict: one
  different symbol fails the statement.

What went wrong:

- The four missing statements are in one paper with two root documents and no
  `00README.json`, where Saline does not choose.
- Of the 90 math differences, 38 were flaws in the comparison. It counted
  `\ensuremath` and an escaped line break as symbols, and did not see that
  LaTeXML's `\dist` is Saline's `\operatorname{dist}`.
- Most of the others were macros that Saline left unexpanded, such as `\floor`,
  or conditionals such as `\ifthenelse`.

Both have been fixed since. The papers were used to find these problems, so the
new scores are not a fair test:

| Same math, of 976 | Old comparison | New comparison |
|---|---:|---:|
| Old macro expansion | 886 | 924 |
| New macro expansion | 901 | 953 |

The gains overlap, because many statements had both problems. Across all 1,055
papers, 440 statements changed. About 50 of the changes were read, and the faults found
were fixed.

## Second evaluation set, unseen

`eval-2.json` pins 50 more papers, drawn by the same rules with a new seed from
arXiv's listings of 14 to 18 December 2026 (89 eligible for cs.DS, 544 for
cs.LG). None is in another set here. Three draws were replaced, two without
source and one without HTML.

The code and the comparison were finished and committed before the papers were
drawn, and the list was committed before the only scoring run. This is the fair
test of extraction:

| | |
|---|---:|
| Papers processed | 50 of 50 |
| Statements LaTeXML shows | 691 |
| Found by Saline | 666 |
| Also in LaTeXML | 651 |
| Same prose | 628 |
| Same math | 577 |

It also found 44 of 44 algorithms, 43 with the same caption. Per-paper results
are in `results/eval-2.md`. All differences were then read:

- **40 missing.** 34 are proofs in two papers that number their proofs. LaTeXML
  lists those as theorems, and Saline leaves proofs out on purpose. The other six
  are theorems restated in the appendix with a custom environment, a known gap.
- **15 extra, and one extra algorithm.** All are real. LaTeXML's version of one
  paper stops a third of the way through, which explains 13 of them.
- **74 with other math.** 12 have commands that Saline left unexpanded, from
  LaTeX3 code, from `\csname`, or from a package. Two of them are also garbled,
  because brackets inside the optional argument of a `\NewDocumentCommand` macro
  end it too early. Most of the others look like notation, such as `\pmb` against
  `\bm`, or text that only one side counts as math.
- **23 with other prose.** 18 are in one paper that sets link colors inside
  statements, which adds words such as `linkcolor`.

`results/eval-2.md` keeps this first run, made with commit `c4306c9`. Two problems
it showed have been fixed since: the restated theorems and the nested brackets.
Saline now finds 672 statements here, of which 657 match, 634 with the same prose
and 583 with the same math. That is no longer a fair test, because these papers
prompted the fixes. The next one needs a new sample.

## Large set

`large.json` pins 1,000 CC BY 4.0 papers, 500 with primary category cs.DS and
500 with cs.LG. They have no HTML version here, so they do not measure
extraction accuracy. `eval fetch` takes over two hours to download them (1.6 GB).

They were drawn with a fixed seed from arXiv's listings of papers added or
updated from September to November 2026 for cs.DS (671 eligible) and in November
2026 for cs.LG (2,448 eligible), leaving out withdrawn papers and the two sets
above. 19 draws had no LaTeX source, mostly PDF submissions, and were replaced.

| | cs.DS | cs.LG |
|---|---:|---:|
| Papers read | 498 of 500 | 496 of 500 |
| Statements | 14,744 | 3,135 |
| Median per paper | 26 | 0 |
| Papers with no statements | 12 | 268 |

- Four papers were skipped because they have two root documents, usually a
  supplement, and two because they unpack to more than 64 MiB.
- The 280 papers with no statements were searched for theorem-like text. About
  15 have some that Saline misses, nearly always headings typed by hand, such as
  `\paragraph{Proposition 1.}`. The others appear to have none.
- 440 papers have an algorithm environment, including 81 of those 280. These
  counts are from before Saline read algorithms.
- 44 includes were not followed. Most have a file name built by a macro.
- About 80 statements have LaTeX in their printed name, such as `\bf Lemma` or
  `\protect\lemmaname`.

## Neighbouring fields

`more.json` pins 951 more CC BY 4.0 papers, by primary category: 325 in optimization
(math.OC), 270 in statistical learning (stat.ML), 200 in complexity (cs.CC) and 156
in cs.DS. The fields were chosen because the questions from outside, described
below, asked about topics that the first papers did not cover.

They were drawn with a fixed seed from papers of 2026 that arXiv's OAI-PMH interface
listed as added or updated from September to 27 December. The files come from
[arXiv's bulk data on Amazon S3](https://info.arxiv.org/help/bulk_data_s3.html), which
bills whoever reads it. Each paper lists its bundle and offset, so it can be
fetched alone. `eval fetch` does not do this:

```sh
aws s3api get-object --request-payer requester --bucket arxiv \
  --key src/arXiv_src_2611_100.tar --range bytes=OFFSET-LAST data/IDvVERSION.src
```

LAST is the offset plus the size minus one. All 951 cost about $0.16. Papers were left
out if the bundle held an older version than arXiv listed (486 papers), had no LaTeX
source (7) or were withdrawn (3).

To see how well Saline reads these fields, 10 papers from each were drawn at random and
compared with arXiv's HTML, as above:

| | LaTeXML | Saline | Matched | Same prose | Same math |
|---|---:|---:|---:|---:|---:|
| Statements | 1,033 | 1,012 | 1,005 | 977 | 872 |
| Algorithms | 22 | 23 | 22 | 21 | |

28 of the 1,033 were missed, all in two papers. `results/more.md` has the table for each
paper. Before this run, Saline learned to follow `\import` and file names made with a
macro, after a look at the new papers without statements. Afterwards it learned to read
a mark that some templates put into `restatable`, which one of the two papers uses.

## Earlier papers

`earlier.json` pins 2,000 more CC BY 4.0 papers from 2023 to 2025, and adds two fields:
statistics theory (math.ST) and information theory (cs.IT).

| cs.DS | cs.LG | stat.ML | math.OC | math.ST | cs.CC | cs.IT |
|---:|---:|---:|---:|---:|---:|---:|
| 500 | 350 | 350 | 300 | 200 | 150 | 150 |

They were drawn with a fixed seed from papers that arXiv listed as added or updated in
2025, and for cs.DS and cs.CC also in 2024. For cs.LG, only May and October 2025 were
listed, because the field is so large, so those months are overrepresented. The files
come from S3 like those above, and cost $0.48. Left out were 262 papers with an older
version in the bundle, 44 without LaTeX source and 11 that were withdrawn or empty.

- **Papers read:** 1,968. Of the 32 others, 29 have several root documents side by side
  and no note from arXiv saying which one counts, two unpack to more than 64 MiB, and
  one has no root document. At first 60 were skipped. Saline now picks the root document
  at the top level if the others are in folders, and reads text that is not UTF-8.
- **Papers with no statements:** 247, of which 113 are in cs.LG. 12 of them do have some
  that Saline misses: ten type their headings by hand and two use rare LaTeX.

Seven papers from each field were drawn at random and compared with arXiv's HTML, after
those fixes:

| | LaTeXML | Saline | Matched | Same prose | Same math |
|---|---:|---:|---:|---:|---:|
| Statements | 1,053 | 1,025 | 997 | 997 | 846 |
| Algorithms | 63 | 60 | 60 | 60 | 60 |

54 of the 56 missing statements are in one paper that is skipped because it has three
root documents. `results/earlier.md` has the table for each paper.

## Search queries

`queries.json` has 68 questions with the statements that answer them, for the
papers in `pilot.json` and `eval.json`. The papers in `large.json` only make the
search harder. Index all three first, and start the embedding server.

```sh
go run ./cmd/saline index corpus/pilot.json
go run ./cmd/saline index corpus/eval.json
go run ./cmd/saline index corpus/large.json
go run ./cmd/saline embed
go run ./cmd/eval search -kind statement corpus/queries.json
go run ./cmd/eval search -kind statement -keywords corpus/queries.json   # leave out vectors
go run ./cmd/eval search corpus/queries.json                             # with paragraphs
```

**The queries and answers were written by an AI model (Claude), not by people
searching for something.** Treat the scores as a way to compare versions of
Saline, not as a measure of how well it serves real users.

- 90 statements were drawn at random with a fixed seed, at most three per paper.
  22 were skipped because they make no sense outside their proof. One query was
  written for each of the other 68.
- The wording was committed before any search was run with it. The author had
  just read each statement, so queries share more words with their answers than
  real ones would.
- Other valid answers were then added by reading similar statements in the same
  paper and the baseline's top five results. 19 queries have more than one.
  Answers that neither method surfaced may be missing, which can favor the
  baseline.
- Queries are split by paper into `dev` and `test`. Use `dev` to find problems
  and `test` only to report. `-v` explains `dev` queries only.

Hit@k counts the queries with a right answer in the first k results. MRR@10 is
the mean of 1/rank of the first right answer, or 0 if it is not in the top 10.
With 34 queries per split, one query moves a score by about 3 points, so small
differences mean little.

`results/search.md` has the latest scores. History:

| Statements | Ranking | Split | Hit@1 | Hit@3 | Hit@10 | MRR@10 |
|---:|---|---|---:|---:|---:|---:|
| 1,071 | Postgres `ts_rank` | dev | 20 | 23 | 28 | 0.658 |
| | | test | 22 | 29 | 31 | 0.753 |
| 1,071 | BM25 | dev | 21 | 28 | 33 | 0.744 |
| | | test | 24 | 31 | 32 | 0.795 |
| 18,950 | BM25 | dev | 18 | 22 | 29 | 0.618 |
| | | test | 19 | 26 | 31 | 0.682 |
| 18,950 | Vectors only | dev | 25 | 32 | 33 | 0.826 |
| | | test | 26 | 32 | 34 | 0.860 |
| 18,950 | Vectors and BM25 | dev | 26 | 30 | 33 | 0.839 |
| | | test | 27 | 33 | 34 | 0.877 |
| 20,190 | Same, with algorithms indexed | dev | 25 | 30 | 33 | 0.819 |
| | | test | 27 | 33 | 34 | 0.877 |
| 106,457 | Same, with paragraphs indexed | dev | 22 | 27 | 31 | 0.733 |
| | | test | 26 | 33 | 34 | 0.851 |

Searching statements only still gives the scores of the row before the last. A
paragraph never counts as right here, even when it answers the question.

The two BM25 results use the same ranking on a larger index. To see whether new
papers also answer the old queries, the new statements among each query's top
five were read. One did, a definition of differential privacy for q05, and it
was added.

The BM25 settings were chosen before any tuning. A search over 288 other
settings on `dev` reached an MRR of 0.774, a gain of about two queries. That is
too little to tell from chance, so the settings were kept. The clearest signal
was the paper's title: ignoring it lowered the average MRR from 0.723 to 0.649.
The test queries were run once per row.

### Algorithms

`queries-algorithms.json` has one query for each of 26 algorithms, from a random
draw of 30. Four were skipped as unclear on their own. The queries were written
and committed like the others. Reading the top results then added a second
answer to three of them. Nothing was tuned on these queries, but the `kind`
filter was added after seeing them: theorems about an algorithm often outrank
the algorithm itself.

| 26 queries, 20,190 statements | Hit@1 | Hit@3 | Hit@10 | MRR@10 |
|---|---:|---:|---:|---:|
| BM25 | 9 | 14 | 19 | 0.466 |
| Vectors and BM25 | 15 | 20 | 25 | 0.691 |
| Vectors and BM25, algorithms only | 23 | 25 | 26 | 0.920 |

```sh
go run ./cmd/eval search -kind algorithm corpus/queries-algorithms.json
```

### Vectors

Choices were made on `dev`, with these results:

- **Model:** Qwen3-Embedding 0.6B put a right answer first for 25 queries and
  4B for 24. The 4B is about six times slower, so the 0.6B is used.
- **Text:** leaving out the paper's title lowered MRR from 0.776 to 0.724.
  Removing `\label` lowered it from 0.826 to 0.776, so labels are kept.
- **Mixing:** ranking by vectors alone is good for questions but misses exact
  names, which the queries hardly cover. So 160 names that occur in one paper
  only, such as `SMAWK`, were drawn at random. 60 were used to choose how much
  words count (0.3; anything from 0.15 to 0.4 did about as well on `dev`), and
  100 to check it:

| Names, 100 held out | Name in first result | In top 10 |
|---|---:|---:|
| BM25 | 82 | 87 |
| Vectors only | 45 | 67 |
| Both | 78 | 87 |

For names, a result counts if it contains the name. This favors word search by
design. The new results that vectors bring up were not read for extra right
answers, so the vector scores may be slightly low.

### Questions from outside

The queries above were written by reading the statements that answer them. To see
how Saline does without that help, `questions-user.json` has 20 questions about
theory and machine learning. Claude Fable 5.2 wrote them and the user removed the
less relevant ones. Neither looked at the papers, and the questions were committed
before any search was run with them.

The top five results by words, by vectors and by both were pooled, 192 passages in
all, and shuffled. Claude Opus 5.6 and GPT-6.3-Astra each judged every passage.
They had no tools and were not told which method found it, and each yes had to
quote the passage. The user then marked 25 passages without seeing the verdicts:
all five that either judge accepted, and 20 drawn at random from the rest. The
user's mark decides where there is one. `judgments-user.json` has everything.

**Only 2 of the 20 questions got an answer in the top five.** The three methods
did equally well on those two, so this says nothing about which is better.

- **Judges:** they agreed on 191 of 192 passages. The user agreed with all 20 of
  the sampled rejections but turned down one of the four passages that both had
  accepted. With only 20 rejections checked, up to about 14% of them could still be
  wrong.
- **Missing topics:** most of the questions are about results that these 1,048
  papers do not cover. Several topics, such as sparse PCA and the
  Metropolis-adjusted Langevin algorithm, are not mentioned at all.
- **Answers outside statements:** a search of the full papers found at least part
  of an answer to four more questions (u06, u14, u19 and u20), always in ordinary
  paragraphs. One paper gives "the best current bound on the KLS constant" right
  after a theorem. Saline searched statements only at the time, so it could not
  find these. Claude did this search knowing the results, so treat it as a lead
  and not a score.

### Paragraphs

Because of those four questions, Saline now also indexes ordinary paragraphs:
86,228 of them, next to 20,230 statements. `questions-blind.json` was made to
measure the change. For 25 random papers from each category of `large.json`,
Claude Fable 5.2 read only the title and abstract and wrote one question for
someone who has never heard of the paper. Half had to be answered by the abstract
and half had not to be. GPT-6.3-Astra checked them, and 13 were rewritten.

The questions and the results of the old search were saved before any code for
paragraphs was written. Claude Opus 5.6, which wrote that code, did not read the
questions until they were scored. Abstracts are not indexed, since they would
answer half of the questions.

The top five results were pooled and judged like those above. The two judges
agreed on 687 of 726 passages, and a passage counts if both accept it. The user
then marked 25 without seeing the verdicts, and the user's mark decides: of 10
that both accepted, the user accepted 10; of 10 that only GPT accepted, 3; and of
5 that both rejected, none. `judgments-blind.json` has everything.

| Answer in the top five | All 50 | Abstract answers it (25) | It does not (25) |
|---|---:|---:|---:|
| Statements, by words | 12 | 12 | 0 |
| Statements, by vectors | 22 | 15 | 7 |
| Statements, by both | 23 | 16 | 7 |
| Everything, by words | 32 | 21 | 11 |
| **Everything, by both** | **37** | **21** | **16** |

- **Paragraphs help.** 16 questions gained an answer and 2 lost theirs (p = 0.001,
  exact sign test). Counting what either judge accepted gives 28 and 41.
- **It is not only introductions.** For 10 of the 16, an accepted passage is
  outside the introduction and conclusion. The others may partly gain from
  introductions that repeat the abstract.
- **Most misses found the right paper.** For 12 of the 13 questions without an
  answer, the top ten had other passages from the paper that the question was
  written from. The last paper uses `\subfile`, which Saline does not follow.
- **It is an easy test in one way.** Every question is about a paper in the index.

**Holding paragraphs back.** Text that announces a theorem often matches a question
better than the theorem does. With a query vector, paragraphs lose 0.05 from their
score, and without one they lose a quarter of it. These are the largest steps tried
that did not move down any of the outside questions' prose answers that came
first. On `dev`, the first raised MRR from 0.547 to 0.733 and the second from 0.249
to 0.492. Searching everything takes about 130 ms, against 30 ms for statements.

# Pilot corpus

`pilot.json` pins five CC BY 4.0 papers from arXiv, three from cs.DS and two
from cs.LG. They were used during development.

### Skipping work

A search used to compare the question with every vector and to add up the scores of
every statement that shares a word with it. It now skips what cannot reach the top;
`internal/store/search.go` explains how. Both ways were compared on the 1,998 papers
with 153 queries: those of `queries.json`, `questions-user.json` and
`questions-blind.json`, and 15 short ones such as "graph spanner".

| Search | Results kept | Median before | Median now |
|---|---:|---:|---:|
| Everything | 1,530 of 1,530 | 145 ms | 25 ms |
| Statements | 1,530 of 1,530 | 34 ms | 10 ms |
| Algorithms | 1,530 of 1,530 | 25 ms | 12 ms |
| Paragraphs | 1,529 of 1,530 | 137 ms | 23 ms |
| One paper | 1,510 of 1,510 | 23 ms | 5 ms |
| Everything, 50 results | 7,633 of 7,650 | 157 ms | 38 ms |

Among 3,966 papers, with every third query, the new way takes 28 ms for everything
(421 ms before). All 51 result lists stayed the same, also for statements, algorithms
and one paper. For paragraphs 50 did, and with 50 results 48 did.

The times are for an M5 Max with two processors for the database. They leave out the
model, which reads each new question first.

### More papers

The 20 questions from outside were asked again before and after adding the papers in
`more.json`. The top five of both, 142 passages in all, were pooled and shuffled.
Claude Opus 5.6 and Claude Sonnet 5.5 each judged every passage without knowing where
it came from.

| Answer in the top five of 20 | Both judges accept | Either accepts |
|---|---:|---:|
| 1,048 papers | 6 | 7 |
| 1,998 papers | 8 | 8 |

Three questions gained an answer (u03, u07 and u10) and one lost its answer (u18),
which newer but worse matches pushed out. This is too few to be sure of a gain. It also
favors the new papers a little, since their fields were chosen with these questions in
mind. No person checked these verdicts, and both judges are from one company.
`judgments-more.json` has them.

The blind questions were asked again too, among all 1,998 papers. The same judges, with
the same rules, read the 27 passages in the top five that they had not seen, and
agreed on all of them. 36 of the 50 questions now get an answer instead of 37: one
was gained and two were lost. `judgments-blind-more.json` has the results.

With the 2,000 papers in `earlier.json` as well, both sets were asked once more, of
3,966 papers. The same judges read only the passages they had not seen: 36 for the
questions from outside and 37 for the blind ones.

| Answer in the top five | 1,998 papers | 3,966 papers |
|---|---:|---:|
| 20 questions from outside, both judges accept | 8 | 9 |
| 20 questions from outside, either accepts | 8 | 10 |
| 50 blind questions | 36 | 36 |

No question lost its answer. The verdicts are in `judgments-earlier.json` and
`judgments-blind-earlier.json`. Older papers bring a new risk: what one of them calls the
best known result may have been improved since. For the KLS constant (u14), a
paper from 2024 with a weaker bound now ranks above one from 2026 with the newer bound.
The judges count both as answers, so the table does not show this.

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
LaTeXML makes independently. `eval run corpus/pilot.json` repeats the check, and
its output is in `results/pilot.md`.

- LaTeXML shows 97 theorem-like blocks and Saline finds 95. The other two repeat
  an earlier theorem through a wrapper environment defined by the authors.
- For all 95, the environment, printed name, presence of a title and prose words
  agree.
- Formulas were compared after macro expansion, as unordered tokens with styling
  and grouping braces removed. 93 of 95 statements match exactly. The other
  two differ in how LaTeXML writes operators and text in math.

## Text around statements

`get_statement` returns up to about 2,000 characters before a statement and 1,000
after it, in whole paragraphs from the same section. Proofs, figures, tables and
other algorithm boxes are left out. These limits were chosen after reading a
random sample of 10 algorithms.

To see how much this explains, another 12 algorithms were drawn at random and read
by hand (by Claude). Their boxes used about 29 symbols or procedures that they did
not explain. The surrounding text explained about 9 of them. The others were
mostly defined in a numbered equation that the box refers to, or much earlier in
the paper. Deciding what needs explaining is a judgment, so these are rough
counts.

## Equations that statements refer to

Statements in the large set make 6,663 references to labels outside themselves.
Of these, 4,098 point to other statements. Two thirds of the rest pointed to
equations, so Saline now reads every displayed equation that has a label, with up
to 500 characters on each side.

| References in the large set | Before | After |
|---|---:|---:|
| To a statement | 4,098 | 4,098 |
| To an equation | | 1,714 |
| Unresolved | 2,565 | 851 |

This affects 1,198 statements, 175 of them algorithms. Most of what is left points
to sections, figures, tables and list items.

In a random sample of 15 of these statements, all 20 equations were the right ones.
They were read by Claude. The text around most of them explained the main symbols,
but not always: some symbols are defined much earlier in the paper.
