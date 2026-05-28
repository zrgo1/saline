import random


def solve(left, right, edges, epsilon, density, z, first="left", swap=False, together=True):
    S, T = set(left), set(right)
    need_s, need_t = density / (2 * z), density * z / 2
    if swap:
        need_s, need_t = need_t, need_s
    while S and T:
        degree = dict.fromkeys(S, 0), dict.fromkeys(T, 0)
        for a, b in edges:
            if a in S and b in T:
                degree[0][a] += 1
                degree[1][b] += 1
        low_s = {v for v in S if degree[0][v] < need_s}
        low_t = {v for v in T if degree[1][v] < need_t}
        ratio = len(S) / len(T)
        if ratio >= z * z and len(low_s) <= epsilon * len(S):
            break
        if ratio <= z * z and len(low_t) <= epsilon * len(T):
            break
        if together or ratio >= z * z:
            S -= low_s
        if together or ratio < z * z:
            T -= low_t
    return S, T


FUNCTIONS = {"fixed_threshold_peeling": solve}
WRONG = [
    {"fixed_threshold_peeling": lambda *a: solve(*a, swap=True)},
    {"fixed_threshold_peeling": lambda *a: solve(*a, together=False)},  # Peels only the larger side.
    {"fixed_threshold_peeling": lambda l, r, e, eps, d, z: solve(l, r, e, 0, d, z)},
]


def cases():
    r = random.Random(11)
    made = 0
    while made < 60:
        n, m = r.randint(4, 14), r.randint(4, 14)
        dense_l, dense_r = r.randint(2, n), r.randint(2, m)
        edges = [(i, j) for i in range(n) for j in range(m) if r.random() < (0.8 if i < dense_l and j < dense_r else 0.2)]
        case = set(range(n)), set(range(m)), edges, r.choice([0.05, 0.1, 0.2, 0.3]), r.uniform(1.5, 7), r.choice([0.5, 0.7, 1.0, 1.3, 2.0])
        S, T = solve(*case)
        if S and T and (S, T) != case[:2]:
            made += 1
            yield case


def check(solution):
    for left, right, edges, epsilon, density, z in cases():
        S, T = solution.fixed_threshold_peeling(set(left), set(right), list(edges), epsilon, density, z)
        yield (set(S), set(T)) == solve(left, right, edges, epsilon, density, z)
