import random


def level(costs, ceilings, group, budget):
    """The height at which filling the group evenly uses the budget."""
    below, left = 0.0, budget
    items = sorted(group, key=lambda i: ceilings[i])
    active = sum(costs[i] for i in items)
    for i in items:
        step = (ceilings[i] - below) * active
        if step >= left:
            return below + left / active
        left -= step
        below = ceilings[i]
        active -= costs[i]
    return below


def solve(values, costs, ceilings, groups, representatives, capacity, rule="level", rank="representative"):
    def ratio(k):
        if rank == "average":
            return sum(values[i] / costs[i] for i in groups[k]) / len(groups[k])
        return representatives[k][0] / representatives[k][1]

    out, left = [0.0] * len(values), capacity
    for k in sorted(range(len(groups)), key=ratio, reverse=True):
        group = groups[k]
        need = sum(costs[i] * ceilings[i] for i in group)
        if need <= left:
            for i in group:
                out[i] = ceilings[i]
            left -= need
            continue
        if rule == "level":
            height = level(costs, ceilings, group, left)
            for i in group:
                out[i] = min(ceilings[i], height)
        elif rule == "proportional":
            for i in group:
                out[i] = ceilings[i] * left / need
        else:
            for i in sorted(group, key=lambda i: values[i] / costs[i], reverse=True):
                out[i] = min(ceilings[i], left / costs[i])
                left -= out[i] * costs[i]
        break
    return out


FUNCTIONS = {"allocate": solve}
WRONG = [
    {"allocate": lambda *a: solve(*a, rule="proportional")},
    {"allocate": lambda *a: solve(*a, rule="greedy")},
    {"allocate": lambda *a: solve(*a, rank="average")},
]


def cases():
    r = random.Random(8)
    for _ in range(40):
        n = r.randint(2, 12)
        items = list(range(n))
        r.shuffle(items)
        parts = r.randint(1, min(4, n))
        cuts = sorted(r.sample(range(1, n), parts - 1))
        groups = [items[a:b] for a, b in zip([0] + cuts, cuts + [n])]
        costs, ceilings = [r.uniform(1, 5) for _ in items], [r.uniform(1, 5) for _ in items]
        total = sum(c * u for c, u in zip(costs, ceilings))
        yield ([r.uniform(1, 9) for _ in items], costs, ceilings, groups,
               [(r.uniform(1, 9), r.uniform(1, 5)) for _ in groups], total * r.uniform(0, 0.98))


def check(solution):
    for args in cases():
        got, want = solution.allocate(*args), solve(*args)
        yield len(got) == len(want) and all(abs(a - b) < 1e-6 for a, b in zip(got, want))
