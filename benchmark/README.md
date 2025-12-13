# Does Saline help an agent?

A coding agent implements ten algorithms from recent papers, with and without
Saline. Hidden tests then check each solution.

```sh
python3 benchmark/run.py selftest             # no model needed
go build -o bin/saline ./cmd/saline
python3 benchmark/run.py run --model NAME
python3 benchmark/run.py report
```

This needs macOS, Claude Code signed in to a subscription, and for the Saline
runs the database and embedding server from the main README.

## Method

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
  the answers are. Without Saline, its database is blocked too. User settings
  and other MCP servers are off.
- **Billing.** The runner passes on no API keys and stops unless Claude Code
  reports that it uses the subscription.

## Limits

- Ten tasks can only show a large difference.
- All ten papers are in Saline's index, so this says nothing about papers that
  are not.
- An AI model (Claude) chose the tasks and wrote the tests and references.
- The tasks test one algorithm at a time, not a whole project.

## Results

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
answered without looking anything up. Agents with Saline never used the web.
Most of the input tokens without Saline belong to Claude Haiku, the smaller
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
