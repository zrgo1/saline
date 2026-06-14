#!/usr/bin/env python3
"""Measures whether Saline helps a coding agent implement algorithms from papers.

  run.py selftest                      check the hidden tests; uses no model
  run.py run --model NAME [--repeat N] run every task with and without Saline
  run.py report                        summarize the results

run and report are about the third round of tasks, unless --round says otherwise.

Agents run in Claude Code on its subscription. A run is refused if Claude Code
would use an API key. Finished runs are kept, so run can be started again.
"""

import argparse
import json
import os
import random
import re
import shutil
import statistics
import subprocess
import sys
import tempfile
import threading
import time
import types
from pathlib import Path

HERE = Path(__file__).resolve().parent
REPO = HERE.parent
TASKS = sorted(p.name for p in (HERE / "tasks").iterdir() if (p / "check.py").exists())
SECOND = ["attractor", "complement", "compress", "gossip", "peeling", "power_method", "preprocess", "secretary",
          "two_stations", "ultrabubble"]
# The third round describes the problem and does not name the paper.
PAPERS = {"attractor": "2509.08503", "copwin": "2611.31191", "gossip": "2602.22847", "hisa": "2603.28458",
          "knapsack": "2609.06470", "peeling": "2610.00846", "power_method": "2611.12198", "preprocess": "2610.39992",
          "prim": "2611.06092", "secretary": "2609.19016", "staircase": "2610.03277", "testing": "2608.30911",
          "zorro": "2609.02851"}
ROUNDS = {1: [t for t in TASKS if t not in SECOND], 2: SECOND, 3: sorted(PAPERS)}
RESULTS = {1: HERE / "results.jsonl", 2: HERE / "results-2.jsonl", 3: HERE / "results-3.jsonl"}
MEMORY_RUNS, LARGEST_ROUND = 2, 10
TRANSCRIPTS = REPO / "data" / "benchmark"
ARMS = ["web", "web+saline"]
TOLD = "web-told-to-search"  # Added after the third round, for tasks where an agent had not used the web.
MEMORY = "memory"  # Neither web nor Saline. Tasks solved this way are left out of the third round.
TOOLS = ["Bash", "Read", "Write", "Edit", "Glob", "Grep", "WebSearch", "WebFetch"]
MEMORY_TOOLS = ["Read", "Write", "Edit"]  # A shell could reach the web.
RUN_LIMIT = 20 * 60  # Seconds.

# Nothing else reaches the agent, so an API key in the shell cannot.
ENVIRONMENT = ["HOME", "PATH", "USER", "LOGNAME", "SHELL", "LANG", "TERM", "TMPDIR"]

PROMPT = """Implement the algorithm below, from a research paper on arXiv, in a file named solution.py in the current directory.

Use Python 3.9 and its standard library only. Follow the paper: where it defines something in a particular way, that definition counts. The functions must have exactly these names and parameters. Hidden tests will import solution.py and call them. Nobody can answer questions, so decide for yourself and finish. Keep temporary files in the current directory, because /tmp is blocked.

"""

UNNAMED_PROMPT = """Implement the method for the problem below in a file named solution.py in the current directory.

The method comes from a research paper on arXiv. You are not told which one. Find the paper and follow it: where it defines something in a particular way, that definition counts. Hidden tests compare your results with those of the paper's method, so a different method for the same problem can fail. Also write the arXiv identifier of the paper you followed, such as 1234.56789, to a file named paper.txt, or the word none if you did not find it. In that case, still implement what you think the method is.

Use Python 3.9 and its standard library only. The functions must have exactly these names and parameters. Hidden tests will import solution.py and call them. Nobody can answer questions, so decide for yourself and finish. Keep temporary files in the current directory, because /tmp is blocked.

"""

SEARCH_FIRST = "Search the web for the paper before you write any code.\n\n"

# The answers are in this repository and in the logs of the agents that wrote it,
# so agents may not read those, or reach the private copy on GitHub. Nor may they use /tmp or the downloads of other
# runs, where one run could find papers that another used.
SANDBOX = """(version 1)
(allow default)
(deny file-read* file-write* (subpath "{repo}") (subpath "/private/tmp") (subpath "{home}/.pi") (subpath "{home}/.codex")
  (subpath "{home}/.ssh") (subpath "{home}/.config/gh"))
(deny network-outbound (regex #"/docker[^/]*\\.sock$"))
(deny file-read-data (subpath "{home}/.claude/projects") (literal "{home}/.claude/history.jsonl"))
(allow file-read-data (regex #"^{home}/\\.claude/projects/[^/]*{run}"))
"""
NO_SALINE = '(deny network-outbound (remote tcp "localhost:5433") (remote tcp "localhost:8080") (remote tcp "localhost:8091"))\n'
GRADING = "(deny network*)\n(deny file-write*)\n"


def load(path):
    module = types.ModuleType(path.stem)
    exec(compile(path.read_text(), str(path), "exec"), module.__dict__)
    return module


def count(task):
    module = load(HERE / "tasks" / task / "check.py")
    return sum(1 for _ in module.check(types.SimpleNamespace(**module.FUNCTIONS)))


def score(task, solution):
    """Return how many checks pass, and how many there are."""
    checks, passed = load(HERE / "tasks" / task / "check.py").check, 0
    try:
        for ok in checks(solution):
            passed += bool(ok)
    except Exception:
        pass  # The remaining checks count as failed.
    return passed, count(task)


def names(path):
    return re.findall(r"def (\w+)\(", path.read_text())


def renamed(task, solution):
    """Give the functions of an unnamed task the names that its checks call."""
    folder = HERE / "tasks" / task
    pairs = zip(names(folder / "task.md"), names(folder / "unnamed.md"))
    return types.SimpleNamespace(**{old: getattr(solution, new, None) for old, new in pairs})


def sandbox(folder):
    # Claude Code names a project folder after the working directory.
    return SANDBOX.format(repo=REPO, home=Path.home(), run=re.sub(r"[^A-Za-z0-9]", "-", folder.name))


def selftest():
    ok = True
    for task in TASKS:
        module = load(HERE / "tasks" / task / "check.py")
        passed, total = score(task, types.SimpleNamespace(**module.FUNCTIONS))
        wrong = [score(task, types.SimpleNamespace(**w))[0] for w in module.WRONG]
        stated = names(HERE / "tasks" / task / "task.md")
        good = passed == total > 0 and all(n < total for n in wrong) and sorted(stated) == sorted(module.FUNCTIONS)
        if task in PAPERS:
            described = names(HERE / "tasks" / task / "unnamed.md")
            good &= len(described) == len(stated) and not set(described) & set(stated)
        ok &= good
        print(f"{'ok  ' if good else 'FAIL'} {task:12} reference {passed}/{total}, wrong solutions {wrong}")
    return ok


def environment():
    return {k: os.environ[k] for k in ENVIRONMENT if k in os.environ}


def require_subscription(claude):
    out = subprocess.run([claude, "auth", "status"], env=environment(), capture_output=True, text=True).stdout
    try:
        status = json.loads(out)
    except ValueError:
        status = {}
    if status.get("authMethod") != "claude.ai":
        sys.exit(f"refusing to run: Claude Code is not using a subscription (authMethod {status.get('authMethod')!r})")


def grade(which, task, solution, folder):
    """Run the checks on untrusted code, without network or write access."""
    if not solution.exists():
        return 0, count(task), "no solution.py"
    box = folder / "grade"
    shutil.copytree(HERE / "tasks" / task, box / "tasks" / task)
    shutil.copy(__file__, box / "run.py")
    shutil.copy(solution, box / "solution.py")
    profile = sandbox(folder) + GRADING
    loaded = "run.load(pathlib.Path('solution.py'))"
    if which == 3:
        loaded = f"run.renamed({task!r}, {loaded})"
    code = f"import run, pathlib; print('SCORE', *run.score({task!r}, {loaded}))"
    try:
        done = subprocess.run(["sandbox-exec", "-p", profile, sys.executable, "-B", "-c", code], cwd=box,
                              env=environment(), capture_output=True, text=True, timeout=300)
    except subprocess.TimeoutExpired:
        return 0, count(task), "the tests took too long"
    found = re.search(r"^SCORE (\d+) (\d+)$", done.stdout, re.M)
    if not found:
        return 0, count(task), done.stderr.strip()[-300:]
    return int(found[1]), int(found[2]), ""


def attempt(which, task, arm, model, claude):
    folder = Path(tempfile.mkdtemp(prefix="bench-")).resolve()
    try:
        return attempt_in(folder, which, task, arm, model, claude)
    finally:
        shutil.rmtree(folder)


def attempt_in(folder, which, task, arm, model, claude):
    work, temporary = folder / "work", folder / "tmp"
    work.mkdir()
    temporary.mkdir()
    offered = MEMORY_TOOLS if arm == MEMORY else TOOLS
    servers, tools, profile = {}, list(offered), sandbox(folder)
    if arm == "web+saline":
        shutil.copy(REPO / "bin" / "saline", folder / "saline")
        servers["saline"] = {"command": str(folder / "saline"), "args": ["mcp"]}
        tools.append("mcp__saline")
    else:
        profile += NO_SALINE
    config = folder / "mcp.json"
    config.write_text(json.dumps({"mcpServers": servers}))
    prompt = (UNNAMED_PROMPT if which == 3 else PROMPT) + (SEARCH_FIRST if arm == TOLD else "")
    prompt += (HERE / "tasks" / task / ("unnamed.md" if which == 3 else "task.md")).read_text()
    command = ["sandbox-exec", "-p", profile, claude, "-p", prompt,
               "--model", model, "--output-format", "stream-json", "--verbose", "--no-session-persistence",
               "--setting-sources", "", "--disable-slash-commands", "--strict-mcp-config", "--mcp-config", str(config),
               "--permission-mode", "dontAsk", "--tools", ",".join(offered), "--allowedTools", ",".join(tools)]
    start = time.time()
    agent = subprocess.Popen(command, cwd=work, env=environment() | {
        "TMPDIR": str(temporary), "CLAUDE_CODE_TMPDIR": str(temporary), "TMPPREFIX": str(temporary / "zsh")}, stdin=subprocess.DEVNULL,
                             stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
    timer = threading.Timer(RUN_LIMIT, agent.kill)
    timer.start()
    errors = []
    reader = threading.Thread(target=lambda: errors.extend(agent.stderr))
    reader.start()
    events, refusal = [], ""
    for line in agent.stdout:
        try:
            event = json.loads(line)
        except ValueError:
            continue
        events.append(event)
        if event.get("type") == "system" and event.get("subtype") == "init":
            connected = [s["name"] for s in event.get("mcp_servers", []) if s.get("status") == "connected"]
            if event.get("apiKeySource") != "none":
                refusal = f"Claude Code reports API key source {event.get('apiKeySource')!r}"
            elif connected != list(servers):
                refusal = f"MCP servers {connected}, expected {list(servers)}"
        if event.get("rate_limit_info", {}).get("isUsingOverage"):
            refusal = "the plan's limit is reached, and this would use paid extra usage"
        if refusal:
            agent.kill()
    agent.wait()
    timer.cancel()
    reader.join()

    TRANSCRIPTS.mkdir(parents=True, exist_ok=True)
    name = f"{task}-{arm}-{int(start)}.jsonl"
    (TRANSCRIPTS / name).write_text("".join(json.dumps(e) + "\n" for e in events))
    if refusal:
        sys.exit("stopped: " + refusal)
    last = next((e for e in reversed(events) if e.get("type") == "result"), {})
    if not last and time.time() - start < RUN_LIMIT or last.get("is_error"):
        # Such as a usage limit. It says nothing about the task, so it is not recorded.
        sys.exit(f"stopped: the agent did not finish: {last.get('result') or ''.join(errors)[-500:]}")

    solution = work / "solution.py"
    passed, total, problem = grade(which, task, solution, folder)
    paper = work / "paper.txt"
    paper = {"paper": paper.read_text().strip() if paper.exists() else ""} if which == 3 else {}
    calls = [part for e in events if e.get("type") == "assistant" for part in e["message"]["content"] if part.get("type") == "tool_use"]
    usage = last.get("modelUsage", {}).values()  # Includes the small model that reads web pages.
    return {
        "task": task, "arm": arm, "passed": passed, "total": total, "problem": problem,
        "model": next((e["model"] for e in events if e.get("subtype") == "init"), model),
        "seconds": round(time.time() - start), "turns": last.get("num_turns"),
        "input_tokens": sum(u.get(k, 0) for u in usage for k in ("inputTokens", "cacheCreationInputTokens", "cacheReadInputTokens")),
        "output_tokens": sum(u.get("outputTokens", 0) for u in usage),
        "tools": {n: sum(c["name"] == n for c in calls) for n in sorted({c["name"] for c in calls})},
        "timed_out": not last, "transcript": name,
        "solution": solution.read_text() if solution.exists() else None, **paper,
    }


def finished(which):
    """Return the recorded runs, without those marked as excluded by hand."""
    lines = RESULTS[which].read_text().splitlines() if RESULTS[which].exists() else []
    return [r for r in map(json.loads, lines) if "excluded" not in r]


def found(record):
    return PAPERS[record["task"]] in record["paper"]


def kept():
    """Return the third round's tasks: a fixed random order of those that no run from memory solved."""
    solved = {r["task"] for r in finished(3) if r["arm"] == MEMORY and r["passed"] == r["total"]}
    order = random.Random(2032).sample(sorted(PAPERS), len(PAPERS))
    return [t for t in order if t not in solved][:LARGEST_ROUND]


def run(which, model, repeat, claude, task):
    if not selftest():
        sys.exit("the hidden tests are broken")
    if not (REPO / "bin" / "saline").exists():
        sys.exit("build Saline first: go build -o bin/saline ./cmd/saline")
    require_subscription(claude)
    if which == 3:
        run_all(which, model, MEMORY_RUNS, claude, [task] if task else ROUNDS[3], [MEMORY])
    tasks = kept() if which == 3 else ROUNDS[which]
    run_all(which, model, repeat, claude, [t for t in tasks if task in (None, t)], ARMS)
    if which == 3:
        unused = {r["task"] for r in finished(3) if r["arm"] == "web" and not {"WebSearch", "WebFetch"} & set(r["tools"])}
        run_all(which, model, repeat, claude, [t for t in tasks if t in unused and task in (None, t)], [TOLD])


def run_all(which, model, repeat, claude, tasks, arms):
    done = [(r["task"], r["arm"]) for r in finished(which)]
    todo = []
    for task in tasks:
        for arm in arms:
            todo += [(task, arm)] * (repeat - done.count((task, arm)))
    random.Random(len(todo)).shuffle(todo)  # So that neither arm always goes first.
    for n, (task, arm) in enumerate(todo, 1):
        record = attempt(which, task, arm, model, claude)
        with RESULTS[which].open("a") as out:
            out.write(json.dumps(record) + "\n")
        print(f"[{n}/{len(todo)}] {task} {arm}: {record['passed']}/{record['total']} in {record['seconds']} s", flush=True)


def report(which):
    records = finished(which)
    if which == 3:
        solved = [t for t in ROUNDS[3] if any(r["task"] == t and r["arm"] == MEMORY and r["passed"] == r["total"] for r in records)]
        print("Solved from memory, so left out:", ", ".join(solved) or "none", "\n")
    tasks = kept() if which == 3 else ROUNDS[which]
    if which == 3:
        for task in tasks:
            told = [r for r in records if (r["task"], r["arm"]) == (task, TOLD)]
            if told:
                print(f"Told to search, {task}:", ", ".join(f"{r['passed']}/{r['total']}" for r in told), f"- right paper in {sum(map(found, told))} of {len(told)}")
        print()
    records = [r for r in records if r["task"] in tasks and r["arm"] in ARMS]
    print("| Task | " + " | ".join(ARMS) + " |\n|---|" + "---:|" * len(ARMS))
    for task in tasks:
        cells = [", ".join(f"{r['passed']}/{r['total']}" for r in records if (r["task"], r["arm"]) == (task, arm)) for arm in ARMS]
        print(f"| {task} | " + " | ".join(cells) + " |")
    print("\n| | " + " | ".join(ARMS) + " |\n|---|" + "---:|" * len(ARMS))
    rows = {"Runs": len, "Solved (every test passes)": lambda rs: sum(r["passed"] == r["total"] for r in rs)}
    if which == 3:
        rows["Named the right paper"] = lambda rs: sum(map(found, rs))
    for label, key in [("Median seconds", "seconds"), ("Median turns", "turns"), ("Median input tokens", "input_tokens"), ("Median output tokens", "output_tokens")]:
        rows[label] = lambda rs, key=key: round(statistics.median(r[key] or 0 for r in rs)) if rs else ""
    for label, value in rows.items():
        print(f"| {label} | " + " | ".join(str(value([r for r in records if r["arm"] == arm])) for arm in ARMS) + " |")
    print("\nModels:", ", ".join(sorted({r["model"] for r in records})))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("command", choices=["selftest", "run", "report"])
    parser.add_argument("--round", type=int, choices=ROUNDS, default=3)
    parser.add_argument("--model")
    parser.add_argument("--repeat", type=int, default=1)
    parser.add_argument("--task", choices=TASKS, help="run only this task")
    parser.add_argument("--claude", default="claude", help="the Claude Code program")
    options = parser.parse_args()
    if options.command == "selftest":
        sys.exit(not selftest())
    if options.command == "report":
        report(options.round)
    elif options.task and options.task not in ROUNDS[options.round]:
        parser.error(f"{options.task} is not in round {options.round}")
    elif not options.model:
        parser.error("run needs --model")
    else:
        run(options.round, options.model, options.repeat, options.claude, options.task)
