import random


def build(label, k, small=False, pick=max, far=True):
    n = len(label)
    near = [set(sorted(range(n), key=lambda t: label[s][t], reverse=small)[:k]) for s in range(n)]
    hub = max(range(n), key=lambda t: sum(t in near[s] for s in range(n)))
    s1 = [s for s in range(n) if hub in near[s]][:k]
    last = pick(s1, key=lambda s: label[s][hub])
    t2 = set(sorted(range(n), key=lambda t: label[last][t], reverse=far)[:n - k])
    return set(s1), t2, {(s, hub) for s in s1} | {(last, t) for t in t2}


def valid(label, k, result):
    n = len(label)
    s1, t2, z = set(result[0]), set(result[1]), {tuple(e) for e in result[2]}
    if len(s1) != k or len(t2) != n - k or len(result[2]) != len(z):
        return False
    for hub in range(n):
        if any(sum(label[s][t] < label[s][hub] for t in range(n)) >= k for s in s1):
            continue  # The hub must be among the k smallest neighbors of each.
        last = max(s1, key=lambda s: label[s][hub])
        largest = set(sorted(range(n), key=lambda t: label[last][t])[k:])
        if t2 == largest and z == {(s, hub) for s in s1} | {(last, t) for t in t2}:
            return True
    return False


FUNCTIONS = {"zorro": build}
WRONG = [
    {"zorro": lambda label, k: build(label, k, small=True)},
    {"zorro": lambda label, k: build(label, k, pick=min)},
    {"zorro": lambda label, k: build(label, k, far=False)},
]


def cases():
    r = random.Random(3)
    for _ in range(25):
        n = r.randint(3, 9)
        times = r.sample(range(1000), n * n)
        yield [times[i * n:i * n + n] for i in range(n)], r.randint(1, n - 1)


def check(solution):
    for label, k in cases():
        yield valid(label, k, solution.zorro([row[:] for row in label], k))
