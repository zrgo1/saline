import random


def solve(n, edges, near=min, own=True, stations=2):
    d = [[0 if i == j else float("inf") for j in range(n)] for i in range(n)]
    for u, v, w in edges:
        d[u][v] = d[v][u] = min(d[u][v], w)
    for k in range(n):
        for i in range(n):
            for j in range(n):
                d[i][j] = min(d[i][j], d[i][k] + d[k][j])
    cost = [[near(d[v][a], d[v][b]) + (w if own else 0) for a, b, w in edges] for v in range(n)]
    best = min(max(c) for c in cost)
    if stations == 1:
        return best
    for u in range(n):
        for v in range(n):
            if u != v:
                for p in {0, *cost[u]}:
                    best = min(best, p + max([cost[v][e] for e in range(len(edges)) if cost[u][e] > p], default=0))
    return best


FUNCTIONS = {"two_station_cost": solve}
WRONG = [
    {"two_station_cost": lambda *a: solve(*a, near=max)},
    {"two_station_cost": lambda *a: solve(*a, own=False)},
    {"two_station_cost": lambda *a: solve(*a, stations=1)},
]


def cases():
    r = random.Random(19)
    for _ in range(60):
        n = r.randint(2, 10)
        pairs = {(r.randrange(max(0, i - 2), i), i) for i in range(1, n)}
        pairs |= {tuple(sorted(r.sample(range(n), 2))) for _ in range(r.randint(0, 2))}
        yield n, [(a, b, r.randint(1, 9)) for a, b in sorted(pairs)]


def check(solution):
    for n, edges in cases():
        yield solution.two_station_cost(n, list(edges)) == solve(n, edges)
