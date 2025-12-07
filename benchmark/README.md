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
