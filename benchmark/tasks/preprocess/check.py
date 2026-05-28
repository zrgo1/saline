import random


def solve(clauses, earlier=False, last=False):
    clauses, s = [tuple(c) for c in clauses], 0

    def merged(a, b):
        """Return what replaces a pair of clauses, or None if nothing does."""
        if len(a) == len(b) == 1:
            return [] if a[0] == -b[0] else None
        if len(a) == len(b) == 2:
            shared = set(a) & set(b)
            if len(shared) == 1 and sum(a) + sum(b) == 2 * sum(shared):
                return [tuple(shared)]
        return None

    while True:
        pairs = [(i, j) for i in range(len(clauses)) for j in range(i + 1, len(clauses)) if merged(clauses[i], clauses[j]) is not None]
        if not pairs:
            return clauses, s
        i, j = pairs[-1 if last else 0]
        new = merged(clauses[i], clauses[j])
        if earlier:
            clauses = clauses[:i] + new + clauses[i + 1:j] + clauses[j + 1:]
        else:
            clauses = clauses[:i] + clauses[i + 1:j] + new + clauses[j + 1:]
        s += 1


FUNCTIONS = {"preprocess": solve}
WRONG = [
    {"preprocess": lambda c: solve(c, earlier=True)},
    {"preprocess": lambda c: solve(c, last=True)},
    {"preprocess": lambda c: (solve(c)[0], len(c) - len(solve(c)[0]))},  # A cancellation removes two clauses.
]


def cases():
    r = random.Random(18)
    for _ in range(80):
        n = r.randint(2, 5)
        literal = lambda v: v if r.random() < 0.5 else -v
        yield [tuple(literal(v) for v in r.sample(range(1, n + 1), r.choice([1, 2, 2, 2]))) for _ in range(r.randint(3, 14))]


def check(solution):
    for clauses in cases():
        reduced, s = solution.preprocess(list(clauses))
        want, count = solve(clauses)
        yield [sorted(c) for c in reduced] == [sorted(c) for c in want] and s == count
