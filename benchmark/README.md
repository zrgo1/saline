# Does Saline help an agent?

A coding agent implements algorithms from recent papers, with and without Saline.
Hidden tests then check each solution. There are three rounds.

- **Told which paper to use** (rounds one and two), agents were right equally often
  with and without Saline, and about twice as fast with it.
- **Told only the problem** (round three), they solved 29 of 30 runs with Saline and
  17 of 30 without. Most of that gap is not about finding things on the web: in 10
  of the 13 failures the agent never searched it. Told to search first, agents
  without Saline would reach 23.

```sh
python3 benchmark/run.py selftest             # no model needed
go build -o bin/saline ./cmd/saline
python3 benchmark/run.py run --model NAME --repeat 3
python3 benchmark/run.py report               # add --round 1 or 2 for earlier rounds
```

Running agents needs macOS, Claude Code signed in to a subscription, and for
Saline runs the database and embedding server from the main README. The runner
counts existing non-excluded results per task and setup, regardless of model.
The checked-in results already satisfy one run per setup in the first round and
three in the second.

## Method of the first round

- **Two setups.** Both have a shell, file tools, web search and web fetch, so
  either agent can read the papers on arXiv. One also has Saline's two tools.
  The prompt is the same and does not mention Saline.
- **Tasks.** All extracted algorithms were put in a random order with a fixed
  seed. A word filter removed those that are random, train a model, or lean on
  other parts of the paper, and one was kept per paper. From the top of that
  list, the first ten were taken whose answer is definite and depends on the
  paper's own rules. Textbook algorithms, and ones that need long definitions
  from elsewhere, were skipped by judgment.
- **Prompts.** Each gives the paper's title, the algorithm's name, and the
  function to write. It does not give the paper's rules.
- **Hidden tests.** Each task has a reference solution written from the paper
  and at least two plausible wrong ones. `selftest` checks that the tests accept
  the first and reject the others.
- **Isolation.** Agents run in a sandbox that cannot read this repository, where
  the answers are, or use `/tmp`, where one run could find what another left.
  Without Saline, its database is blocked too. User settings and other MCP
  servers are off.
- **Billing.** The runner passes on no API keys and stops unless Claude Code
  reports that it uses the subscription.

## Limits

- Ten tasks can only show a large difference.
- All ten papers are in Saline's index, so this says nothing about papers that
  are not.
- An AI model (Claude) chose the tasks and wrote the tests and references.
- The tasks test one algorithm at a time, not a whole project.

## Results of the first round

One run per task and setup, on Claude Sonnet 5.5 in Claude Code 2.1.333,
December 2026.

| | Web | Web + Saline |
|---|---:|---:|
| Tasks solved (every test passes) | 8 of 10 | 8 of 10 |
| Median time | 35 s | 14 s |
| Median input tokens, all models | 195,383 | 42,492 |
| Median input tokens, Sonnet only | 58,181 | 42,492 |
| Median output tokens, all models | 4,951 | 1,396 |

**Saline did not make solutions more correct here. It made them quicker to
reach**, in 9 of the 10 tasks. In the tenth, `density`, the agent without Saline
answered without looking anything up. One agent with Saline, on `testing`, also
downloaded the paper's source from arXiv. The others used only Saline. Most of the input tokens without Saline belong to Claude Haiku, the smaller
model Claude Code uses to read web pages.

The four failures were all mistakes in the solutions. Correcting the faulty rule
in each makes every test pass.

| Task | Setup | Mistake |
|---|---|---|
| `knapsack` | Saline | Had the right algorithm, but one wrong variable in its own helper |
| `prim` | Saline | Guessed how the edge set is weighed. The definition is in the text before the algorithm, which Saline does not index |
| `prim` | Web | Left out a stopping rule that it had read |
| `vaccination` | Web | Stopped its eigenvalue iteration too early |

**Excluded pair.** `hisa` was run twice. The first prompt did not name a version
of the paper, and the web agent followed version 1, which has a different rule
from version 5, on which the tests are based. It scored 45 of 60, against 60 of
60 with Saline. The prompt now names the version, and both setups were run again.
The first pair is still in `results.jsonl`, marked as excluded.

With one run per task, a difference of one or two solved tasks would mean
little. Scores can change from run to run.

These runs came before `/tmp` was blocked and the prompt said so. Their
transcripts show no agent reading files that another run had left.

## Second round

In the first round both setups solved 8 of 10, which left little room to see a
difference in correctness. The second round asks about that. It was fixed as
follows before any of it was run:

- **Tasks.** The algorithms in the large set were put in a random order with a new
  seed, one per paper, without the papers of the first round. A word filter removed
  those that are random, or that train or query a model. Unlike before, algorithms
  that need definitions from elsewhere in the paper were kept. The first ten were
  taken whose answer is definite and depends on the paper's own rules. One was
  passed over because its pseudocode and its text disagree.
- **Prompts** also name the arXiv version, since a missing one spoiled a pair in the
  first round. This helps the setup without Saline find the paper.
- **Hidden tests.** References were also checked in a second way where there was
  one, such as brute force, the paper's example, or the paper's pseudocode against
  its definition.
- **Runs.** Three per task and setup, 60 in all, on Claude Sonnet 5.5 as before.
  Saline now also searches paragraphs.
- **Measure.** The number of runs in which every hidden test passes, out of 30 per
  setup. Time and tokens come second. A run only counts as missing if the
  subscription's limit stops it, and it is then repeated.

The limits above apply here too. Ten tasks run three times are still ten tasks.

### Results of the second round

Claude Sonnet 5.5 in Claude Code 2.1.358, December 2026. The records are in
`results-2.jsonl`.

| | Web | Web + Saline |
|---|---:|---:|
| Runs solved (every test passes) | 30 of 30 | 30 of 30 |
| Median time | 31 s | 13 s |
| Median input tokens, all models | 181,572 | 51,958 |
| Median input tokens, Sonnet only | 54,850 | 51,958 |
| Median output tokens, all models | 4,645 | 1,477 |

- **The tasks were too easy to answer the question.** They were meant to be harder
  than the first ten, but every run of both setups solved them. This cannot show
  whether Saline helps with correctness. It does show that the model, given the
  exact paper, can read it on the web and get these algorithms right.
- **Saline was faster in all ten tasks**, by the median of three runs. The smallest
  gain was in `complement`, whose definitions are spread over the paper. One of its
  runs with Saline also downloaded the source from arXiv.
- **The saving in input tokens is in reading web pages**, which Claude Code gives to
  the smaller Claude Haiku. Sonnet itself read about as much in both setups.
- No other run with Saline used the web. Every run without it read the paper there.

## Third round

The first two rounds named the paper. The third describes the problem in plain
words and leaves finding the paper to the agent. It was fixed as follows before any
of it was run:

- **Tasks.** The algorithms of the first two rounds, with the same hidden tests.
  Agents solved nearly all of them when told the paper, so a failure now mostly
  means that they did not find it. Seven of the 20 were left out by judgment. For
  `cat_label`, `complement`, `density`, `two_stations` and `vaccination`, a
  description gives the method away or the problem alone fixes the answer.
  `compress` and `ultrabubble` are steps that mean nothing outside their paper.
- **Descriptions** are in `unnamed.md` of each task. Claude, which knew the papers,
  wrote them in its own words and without trying them in Saline. Functions have new
  names. No description shares four words in a row with its paper's title or
  abstract, except "one unit of time" in `testing`.
- **Runs from memory.** Each task first goes twice to an agent without the web,
  Saline or a shell. A task that either run solves is left out, since it does not
  need the paper. Of the rest, the first ten in a fixed random order are kept.
- **Runs.** Three per kept task and setup, on Claude Sonnet 5.5.
- **Measure.** The number of runs in which every hidden test passes. Second is the
  number that name the right paper in `paper.txt`. Time and tokens come after that.
- **Isolation.** Agents can no longer read the logs of other agents on the machine,
  downloads of other runs, or this repository's private copy on GitHub, and cannot
  use Docker, through which the database could be reached.

**This round favors Saline.** Every paper is among the 1,048 in its index, while the
web has all of arXiv. It shows what Saline adds when the right paper is indexed, and
says nothing about how often that is so.

### Results of the third round

Claude Sonnet 5.5 in Claude Code 2.1.358, December 2026. The records are in
`results-3.jsonl`. Runs from memory solved `copwin` and `power_method`, so these were
left out. `knapsack` was eleventh in the random order, and only ten were kept.

| | Web | Web + Saline |
|---|---:|---:|
| Runs solved (every test passes) | 17 of 30 | 29 of 30 |
| Runs that named the right paper | 17 of 30 | 30 of 30 |
| Median time | 34 s | 14 s |
| Median input tokens, all models | 189,372 | 62,040 |

Saline did better in six tasks, worse in none and the same in four (two-sided sign
test, p = 0.03).

**Most failures came from not searching.** The prompt says to find the paper. Every
agent with Saline searched it. None searched the web, though three went on to download
the source of the paper that Saline had found. Without Saline, 10 of 30
never looked anything up, and all 10 failed. The 20 that did search always found a
paper with the right method: 17 named the paper, and 3 found an older one with the
same peeling algorithm. They solved 17 of 20.

**Added afterwards: telling agents to search.** The four tasks where that happened were
run three more times without Saline, with the sentence "Search the web for the paper
before you write any code."

| Task | Web | Web, told to search | Web + Saline |
|---|---:|---:|---:|
| `zorro` | 0 of 3 | 3 of 3 | 3 of 3 |
| `prim` | 1 of 3 | 3 of 3 | 3 of 3 |
| `gossip` | 0 of 3 | 1 of 3 | 3 of 3 |
| `secretary` | 0 of 3 | 0 of 3 | 2 of 3 |

With these in place of the first runs, the web solves 23 of 30, at a median of 37 s.
Only for `secretary` did searching the web never find the paper.

**The tests were too strict in places**, which counts against the web:

- They accept only the paper's own method. All three failed `zorro` solutions met the
  problem as described in 200 of 200 random cases. Two failed `secretary` solutions
  were as likely to hire the best candidate as the paper's, but asked a different
  number of questions.
- For `gossip`, agents read version 2 of the paper, whose first round differs from
  version 3, on which the tests are based. That accounts for one failure in the main
  runs and both of those told to search.

Not counting these against the web, it would have 23 of 30 in the main runs. The one
failure with Saline missed the case of a single candidate in `secretary`.

## Follow-up: the text around a statement

`get_statement` now also returns the paragraphs around a statement, and search
results point to it. In the first runs no agent had called it. The task `prim`
had failed for lack of a definition in that text, so it was run again five times
on each version. The records are in `results-context.jsonl`.

| `prim`, with Saline | Before | After |
|---|---:|---:|
| Solved | 3 of 5 | 5 of 5 |
| Solved without downloading the paper | 0 of 5 | 5 of 5 |
| Median time | 18 s | 11 s |
| Median input tokens | 121,955 | 64,741 |

All five agents on the new version called `get_statement`. The other nine tasks
were run once each on the new version and all were solved, including `knapsack`,
which had failed through a slip in the agent's own code. That is luck rather than
an effect of the change.

This change was made because `prim` failed, so the task shows that the fix works,
not how often it helps. `corpus/README.md` has a check on other papers.

Two earlier attempts at this comparison were discarded. In the first, some agents
found paper sources that other runs had left in `/tmp`. In the second, blocking
`/tmp` also broke the shell and the agents' downloads.
