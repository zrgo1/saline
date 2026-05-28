import random


def components(vertices, edges):
    left, out = set(vertices), []
    while left:
        part, stack = set(), [min(left)]
        while stack:
            v = stack.pop()
            if v in part:
                continue
            part.add(v)
            stack += [w for e in edges if v in e for w in e if w in left and w not in part]
        left -= part
        out.append(part)
    return out


def neighbors(part, edges):
    return frozenset(w for e in edges if e & part for w in e - part)


def solve(vertices, edges, z, r, inside, outside, always=False, fill=True, late=True):
    around = [neighbors(c, edges) for c in components(vertices - r, edges)]
    filled = {e for e in edges if e <= r}
    if fill:
        filled |= {frozenset((a, b)) for s in around for a in s for b in s if a != b}
    result, fresh = set(filled), set()
    for s in set(around):
        full = any(neighbors(d, filled) == s for d in components(r - s, filled))
        if s and (always or not full):
            fresh.add(s)
            result |= {frozenset((s, v)) for v in s}
    return result, set(inside), (set(outside) & r) | (fresh if late else set())


FUNCTIONS = {"compress": solve}
WRONG = [
    {"compress": lambda *a: solve(*a, always=True)},
    {"compress": lambda *a: solve(*a, fill=False)},
    {"compress": lambda *a: solve(*a, late=False)},  # Forgets that fresh vertices are excluded.
]


def cases():
    r = random.Random(15)
    for _ in range(60):
        n = r.randint(4, 11)
        vertices, density = set(range(n)), r.choice([0.2, 0.3, 0.45])
        edges = {frozenset((a, b)) for a in range(n) for b in range(a) if r.random() < density}
        kept = set(r.sample(range(n), r.randint(2, n - 1)))
        some = lambda s: {v for v in s if r.random() < 0.3}
        yield vertices, edges, some(kept), kept, some(kept), some(vertices)


def check(solution):
    for case in cases():
        vertices, edges, *rest = case
        got = solution.compress(set(vertices), set(edges), *(set(s) for s in rest))
        yield tuple(set(part) for part in got) == solve(*case)
