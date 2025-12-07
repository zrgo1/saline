import math
import random


def constant():
    """2 / (u - 1), where u > 1 solves u - 3 = ln u."""
    u = 4.5
    for _ in range(200):
        u = 3 + math.log(u)
    return 2 / (u - 1)


def make(c, count_zero=False, flat=False):
    def threshold(n, tested, immediate, deferred):
        y = (deferred - (1 + c) * (immediate + deferred)) / (n - tested)
        if y <= -1 or flat:
            return 1.0
        return 1 + 0.5 * math.log((c + 2) / (c - 2 * y))

    def schedule(lengths):
        time = cost = immediate = 0
        now, later = [], []
        for i, p in enumerate(lengths):
            limit = threshold(len(lengths), i, immediate, len(later))
            time += 1
            now.append(p <= limit)
            if p <= limit:
                time += p
                cost += time
                immediate += p > 0 or count_zero
            else:
                later.append(p)
        for p in sorted(later):
            time += p
            cost += time
        return now, cost

    return {"threshold": threshold, "schedule": schedule}


FUNCTIONS = make(constant())
WRONG = [make(0.57), make(constant(), count_zero=True), make(constant(), flat=True)]


def check(solution):
    r = random.Random(9)
    for _ in range(60):
        n = r.randint(1, 40)
        tested = r.randint(0, n - 1)
        immediate = r.randint(0, tested)
        args = n, tested, immediate, r.randint(0, tested - immediate)
        yield abs(solution.threshold(*args) - FUNCTIONS["threshold"](*args)) < 1e-6
    for _ in range(60):
        lengths = [r.choice([0, 0, r.uniform(0, 1), r.uniform(1, 2), r.uniform(1, 6)]) for _ in range(r.randint(1, 40))]
        now, cost = solution.schedule(list(lengths))
        want, total = FUNCTIONS["schedule"](lengths)
        yield list(now) == want and abs(cost - total) < 1e-6
