import random


def radius(nodes, edges):
    """Spectral radius of the induced subgraph, by power iteration on A + I."""
    nodes = sorted(nodes)
    near = {v: [] for v in nodes}
    for a, b in edges:
        if a in near and b in near:
            near[a].append(b)
            near[b].append(a)
    x = {v: 1.0 for v in nodes}
    size = 1.0
    for _ in range(500):
        y = {v: x[v] + sum(x[u] for u in near[v]) for v in nodes}
        size = max(y.values())
        x = {v: y[v] / size for v in nodes}
    return size - 1


def reference(n, edges, budget, gap=None):
    left, chosen = set(range(n)), []
    for _ in range(budget):
        scores = sorted((radius(left - {v}, edges), v) for v in left)
        if gap is not None and len(scores) > 1:
            gap.append(scores[1][0] - scores[0][0])
        chosen.append(scores[0][1])
        left.remove(scores[0][1])
    return chosen


def by_degree(n, edges, budget):
    left, chosen = set(range(n)), []
    for _ in range(budget):
        v = max(left, key=lambda v: (sum(v in e and set(e) <= left for e in edges), -v))
        chosen.append(v)
        left.remove(v)
    return chosen


def without_updating(n, edges, budget):
    everyone = set(range(n))
    return sorted(everyone, key=lambda v: (radius(everyone - {v}, edges), v))[:budget]


FUNCTIONS = {"vaccinate": reference}
WRONG = [{"vaccinate": by_degree}, {"vaccinate": without_updating}]


def cases():
    r = random.Random(1)
    out = [((3, [(0, 1), (1, 2)], 0), [])]
    while len(out) < 14:
        n = r.randint(6, 9)
        edges = [(a, b) for a in range(n) for b in range(a) if r.random() < 0.4]
        gap = []
        answer = reference(n, edges, 3, gap)
        if min(gap) > 1e-3:  # No ties, so any correct eigenvalue method agrees.
            out.append(((n, edges, 3), answer))
    return out


def check(solution):
    for args, want in cases():
        yield list(solution.vaccinate(*args)) == want
