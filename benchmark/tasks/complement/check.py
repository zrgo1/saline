import itertools
import random


def solve(edges, order=None, cover=True, disjoint=True, contained=False):
    """Count from the definition, not with the paper's algorithm."""
    gamma = [0, 0, 0]
    for e1 in edges:
        others = [e for e in edges if e != e1 and (contained or e & e1)]
        for e2, e3 in itertools.combinations(others, 2):
            if (e1 <= e2 | e3 or not cover) and not (e1 & e2 & e3 if disjoint else e2 & e3):
                gamma[(e2 < e1) + (e3 < e1)] += 1
    return gamma


FUNCTIONS = {"complement_counts": solve}
WRONG = [
    {"complement_counts": lambda *a: solve(*a, cover=False)},
    {"complement_counts": lambda *a: solve(*a, disjoint=False)},  # The other two may not meet at all.
    {"complement_counts": lambda *a: solve(*a)[::-1]},
    {"complement_counts": lambda *a: solve(*a, contained=True)},  # One may miss the first entirely.
]


def cases():
    r = random.Random(17)
    for _ in range(50):
        n = r.randint(4, 8)
        edges = {frozenset(r.sample(range(n), r.choice([2, 2, 3, 3, 4]))) for _ in range(r.randint(5, 16))}
        yield sorted(edges, key=sorted), r.sample(range(n), n)


def check(solution):
    for edges, order in cases():
        yield list(solution.complement_counts(list(edges), list(order))) == solve(edges)
