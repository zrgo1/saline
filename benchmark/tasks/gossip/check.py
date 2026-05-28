import math
import random


def paper(gap):
    return (2 - 2 * math.sqrt(gap * (1 - gap / 4))) / (1 - gap / 2) ** 2


def solve(rankings, weights, gap, rounds, alpha=paper, first=False):
    n, m = len(rankings), len(rankings[0])
    alpha = alpha(gap)
    mix = lambda x: [[sum(weights[v][u] * x[u][i] for u in range(n)) for i in range(m)] for v in range(n)]
    now, before = [list(map(float, r)) for r in rankings], None
    for t in range(rounds):
        mixed = mix(now)
        if t > 0 or first:
            old = before or now
            mixed = [[(1 - alpha) * old[v][i] + alpha * mixed[v][i] for i in range(m)] for v in range(n)]
        now, before = mixed, now
    return now, [sorted(range(m), key=lambda i: now[v][i]) for v in range(n)]


FUNCTIONS = {"synchronous_borda_gossip": solve}
WRONG = [
    {"synchronous_borda_gossip": lambda *a: solve(*a, alpha=lambda gap: 1)},
    {"synchronous_borda_gossip": lambda *a: solve(*a, alpha=lambda gap: 2 / (1 + math.sqrt(1 - (1 - gap) ** 2)))},  # The usual formula.
    {"synchronous_borda_gossip": lambda *a: solve(*a, first=True)},
    {"synchronous_borda_gossip": lambda *a: (solve(*a)[0], [o[::-1] for o in solve(*a)[1]])},
]


def cases():
    r = random.Random(20)
    made = 0
    while made < 40:
        n, m = r.randint(3, 7), r.randint(2, 5)
        # A ring with a chord or two, and the lazy Metropolis weights.
        edges = {frozenset((v, (v + 1) % n)) for v in range(n)} | {frozenset(r.sample(range(n), 2)) for _ in range(2)}
        degree = [sum(v in e for e in edges) for v in range(n)]
        W = [[0.0] * n for _ in range(n)]
        for e in edges:
            a, b = e
            W[a][b] = W[b][a] = 1 / (1 + max(degree[a], degree[b]))
        for v in range(n):
            W[v][v] = 1 - sum(W[v])
        rankings = [r.sample(range(1, m + 1), m) for _ in range(n)]
        gap = spectral_gap(W)
        rounds = r.randint(1, 8)
        estimates, _ = solve(rankings, W, gap, rounds)
        if all(abs(a - b) > 1e-6 for x in estimates for i, a in enumerate(x) for b in x[:i]):
            made += 1
            yield rankings, W, gap, rounds


def spectral_gap(W):
    """Power iteration on the square of W without its eigenvalue 1."""
    n = len(W)
    x = [math.sin(3 * i + 1) for i in range(n)]
    size = 0
    for _ in range(3000):
        mean = sum(x) / n
        x = [a - mean for a in x]
        for _ in range(2):
            x = [sum(W[i][j] * x[j] for j in range(n)) for i in range(n)]
        size = math.sqrt(sum(a * a for a in x))
        x = [a / size for a in x]
    return 1 - math.sqrt(size)


def check(solution):
    for rankings, weights, gap, rounds in cases():
        estimates, orders = solution.synchronous_borda_gossip([list(x) for x in rankings], [list(w) for w in weights], gap, rounds)
        want, order = solve(rankings, weights, gap, rounds)
        close = all(abs(a - b) <= 1e-9 for x, y in zip(estimates, want) for a, b in zip(x, y))
        yield close and len(estimates) == len(want) and [list(o) for o in orders] == order
