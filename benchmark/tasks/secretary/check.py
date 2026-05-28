import random


def solve(weights, single=True, classical=False, stop=1):
    n = len(weights)
    remaining, seen, queries = n, 0, 0
    if n == 1 and not single:
        remaining = 2
    while remaining > stop:
        seen += 1
        queries += 1
        record = max(weights[:seen])
        remaining = sum(w > record for w in weights[seen:])
    if remaining == 0:
        return None, queries
    record = max(weights[:seen], default=0)
    return next(i for i in range(seen, n) if weights[i] > record), queries


FUNCTIONS = {"first_after_second": solve}
WRONG = [
    {"first_after_second": lambda w: solve(w, single=False)},
    {"first_after_second": lambda w: solve(w, stop=2)},
    {"first_after_second": lambda w: (solve(w)[0], len(w) if solve(w)[0] is None else solve(w)[0])},  # Queries until the end.
]


def cases():
    r = random.Random(14)
    yield [3]
    yield [1, 2]
    yield [2, 1]
    for _ in range(57):
        yield r.sample(range(1, 100), r.randint(2, 9))


def check(solution):
    for weights in cases():
        yield tuple(solution.first_after_second(list(weights))) == solve(weights)
