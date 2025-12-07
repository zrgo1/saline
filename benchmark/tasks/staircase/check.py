import random


def solve(low, high, reverse=True, drop=True, shared=False):
    out, s = [], 0
    while s < len(low):
        p, e = low[s], s
        while e + 1 < len(low) and high[e + 1] >= p:
            e += 1
        rows, columns = list(range(s + 1, e + 2)), list(range(low[e], p + 1))
        out.append((rows[::-1], columns[::-1]) if reverse else (rows, columns))
        if p < high[s]:
            right = [i for i in rows if high[i - 1] > p or not drop]
            out.append((right, list(range(p if shared else p + 1, high[s] + 1))))
        s = e + 1
    return out


FUNCTIONS = {"decompose": solve}
WRONG = [
    {"decompose": lambda *a: solve(*a, reverse=False)},
    {"decompose": lambda *a: solve(*a, drop=False)},
    {"decompose": lambda *a: solve(*a, shared=True)},
]


def cases():
    r = random.Random(10)
    for _ in range(50):
        n = r.randint(1, 10)
        low = sorted((r.randint(1, 15) for _ in range(n)), reverse=True)
        high, top = [], 25
        for a in low:
            top = r.randint(a, min(top, a + 8)) if top >= a else a
            high.append(top)
        yield low, high


def check(solution):
    for low, high in cases():
        got = [(list(rows), list(columns)) for rows, columns in solution.decompose(low[:], high[:])]
        yield got == solve(low, high)
