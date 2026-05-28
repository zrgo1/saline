import random


def descendants(children, v):
    out, stack = set(), [v]
    while stack:
        u = stack.pop()
        out.add(u)
        stack += children[u]
    return out


def solve(children, root, snarls, ftip, x_counts=True, y_counts=False, below=False):
    found = set()
    for x, y in snarls:
        between = descendants(children, x) - (set() if below else descendants(children, y))
        between = between | {y} if y_counts else between
        between = between if x_counts else between - {x}
        if not between & ftip:
            found.add((x, y))
    return found


FUNCTIONS = {"sweep": solve}
WRONG = [
    {"sweep": lambda *a: solve(*a, x_counts=False)},
    {"sweep": lambda *a: solve(*a, y_counts=True)},
    {"sweep": lambda *a: solve(*a, below=True)},  # Counts what lies beyond the snarl.
]


def cases():
    r = random.Random(16)
    for _ in range(60):
        n = r.randint(3, 25)
        names = r.sample(range(100), n)
        children = {v: [] for v in names}
        for i in range(1, n):
            children[names[r.randrange(max(0, i - 4), i)]].append(names[i])
        pairs = [(x, y) for x in names for y in sorted(descendants(children, x) - {x})]
        yield children, names[0], r.sample(pairs, min(len(pairs), r.randint(1, 12))), set(r.sample(names, r.randint(1, max(1, n // 4))))


def check(solution):
    for children, root, snarls, ftip in cases():
        got = solution.sweep({v: list(c) for v, c in children.items()}, root, list(snarls), set(ftip))
        yield {tuple(p) for p in got} == solve(children, root, snarls, ftip)
