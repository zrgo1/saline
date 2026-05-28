import math
import random


def solve(out, s, t, alpha, delta, extra=1, synchronous=True, kept=False):
    n = len(out)
    reserve, residue = [0.0] * n, [0.0] * n
    residue[s] = 1.0
    for _ in range(math.ceil(math.log(delta) / math.log(1 - alpha)) + extra):
        if synchronous:
            pushed, residue = residue, [0.0] * n
        for u in range(n):
            if synchronous:
                r = pushed[u]
            else:
                r, residue[u] = residue[u], 0.0
            reserve[u] += alpha * r
            for v in out[u]:
                residue[v] += (1 - alpha) * r / len(out[u])
    return reserve[t] + (residue[t] if kept else 0)


FUNCTIONS = {"forward_power_method": solve}
WRONG = [
    {"forward_power_method": lambda *a: solve(*a, extra=0)},
    {"forward_power_method": lambda *a: solve(*a, synchronous=False)},
    {"forward_power_method": lambda *a: solve(*a, kept=True)},
]


def cases():
    r = random.Random(13)
    for _ in range(50):
        n = r.randint(2, 8)
        out = [r.sample(range(n), r.randint(1, min(n, 3))) for _ in range(n)]
        s = r.randrange(n)
        # A vertex that is reached, and a delta that is not a power of 1 - alpha.
        reached = {s} | set(out[s])
        alpha = r.choice([0.1, 0.15, 0.2, 0.5])
        yield out, s, r.choice(sorted(reached)), alpha, (1 - alpha) ** (r.randint(1, 6) + r.uniform(0.2, 0.8))


def check(solution):
    for out, s, t, alpha, delta in cases():
        got = solution.forward_power_method([list(x) for x in out], s, t, alpha, delta)
        yield math.isclose(got, solve(out, s, t, alpha, delta), rel_tol=1e-9)
