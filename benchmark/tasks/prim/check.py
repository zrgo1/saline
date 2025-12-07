import random


def solve(dist, x, near, tau, omega, weights=True, root=True):
    reached, chosen = {x}, []
    total = omega[x] if weights and root else 0
    while total < tau and reached != set(near):
        d, u, v = min((dist[u][v], u, v) for u in reached for v in near if v not in reached)
        if d >= tau:
            break
        chosen.append((u, v))
        reached.add(v)
        total += d + (omega[v] if weights else 0)
    return chosen


FUNCTIONS = {"truncated_prim": solve}
WRONG = [
    {"truncated_prim": lambda *a: solve(*a, weights=False)},
    {"truncated_prim": lambda *a: solve(*a, root=False)},
    {"truncated_prim": lambda dist, x, near, tau, omega: solve(dist, x, near, float("inf"), omega)},
]


def cases():
    r = random.Random(5)
    for _ in range(40):
        n = r.randint(3, 9)
        points = [(r.random(), r.random()) for _ in range(n)]
        dist = [[((a - c) ** 2 + (b - d) ** 2) ** 0.5 for c, d in points] for a, b in points]
        near = set(r.sample(range(n), r.randint(1, n)))
        x = r.choice(sorted(near))
        yield dist, x, near, r.uniform(0.1, 2.5), [r.choice([0, r.uniform(0, 0.4)]) for _ in range(n)]


def check(solution):
    for dist, x, near, tau, omega in cases():
        got = solution.truncated_prim(dist, x, set(near), tau, list(omega))
        yield [tuple(e) for e in got] == solve(dist, x, near, tau, omega)
