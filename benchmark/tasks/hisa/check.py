import random


def score(queries, gates, key, relu=True):
    dots = [sum(a * b for a, b in zip(q, key)) for q in queries]
    return sum(g * (max(d, 0) if relu else d) for g, d in zip(gates, dots))


def candidates(queries, gates, keys, size, budget, ends=True, relu=True):
    blocks = [range(a, min(a + size, len(keys))) for a in range(0, len(keys), size)]

    def mean(block):
        return [sum(keys[s][d] for s in block) / len(block) for d in range(len(keys[0]))]

    order = sorted(range(len(blocks)), key=lambda b: -score(queries, gates, mean(blocks[b]), relu))
    kept = set(order[:budget]) | ({0, len(blocks) - 1} if ends else set())
    return [s for b in kept for s in blocks[b]]


def solve(queries, gates, keys, size, budget, tokens, **options):
    pool = candidates(queries, gates, keys, size, budget, **options)
    relu = options.get("relu", True)
    return sorted(sorted(pool, key=lambda s: -score(queries, gates, keys[s], relu))[:tokens])


FUNCTIONS = {"select_tokens": solve}
WRONG = [
    {"select_tokens": lambda *a: solve(*a, ends=False)},
    {"select_tokens": lambda *a: solve(*a, relu=False)},
    {"select_tokens": lambda q, g, k, size, m, t: solve(q, g, k, size, len(k), t)},
]


def cases():
    r = random.Random(7)
    count = 0
    while count < 60:
        heads, dims, n = r.randint(1, 3), r.randint(2, 4), r.randint(6, 30)
        vector = lambda: [r.gauss(0, 1) for _ in range(dims)]
        args = ([vector() for _ in range(heads)], [r.uniform(0.1, 1) for _ in range(heads)],
                [vector() for _ in range(n)], r.randint(2, 5), r.randint(1, 3), r.randint(1, 4))
        queries, gates, keys, size, budget, tokens = args
        blocks = [range(a, min(a + size, n)) for a in range(0, n, size)]
        means = [[sum(keys[s][d] for s in b) / len(b) for d in range(dims)] for b in blocks]
        enough = sum(score(queries, gates, m) > 0 for m in means) >= min(budget, len(blocks))
        pool = candidates(queries, gates, keys, size, budget)
        if enough and sum(score(queries, gates, keys[s]) > 0 for s in pool) >= tokens:
            count += 1
            yield args


def check(solution):
    for args in cases():
        yield list(solution.select_tokens(*args)) == solve(*args)
