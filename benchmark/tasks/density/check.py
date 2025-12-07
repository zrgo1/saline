import itertools
import random


def best(value, machines, jobs):
    """Maximum-weight matching by trying every assignment."""
    slots = list(range(jobs)) + [None] * machines
    top = None
    for choice in set(itertools.permutations(slots, machines)):
        total = sum(value(i, j) for i, j in enumerate(choice) if j is not None)
        if top is None or total > top[0]:
            top = (total, list(choice))
    return top[1]


def reference(weight, size, remaining, speed):
    return best(lambda i, j: weight[j] * speed[i][j] / size[j], len(speed), len(weight))


def uses_remaining(weight, size, remaining, speed):
    return best(lambda i, j: weight[j] * speed[i][j] / remaining[j], len(speed), len(weight))


def greedy(weight, size, remaining, speed):
    out, used = [None] * len(speed), set()
    pairs = [(weight[j] * speed[i][j] / size[j], i, j) for i in range(len(speed)) for j in range(len(weight))]
    for _, i, j in sorted(pairs, reverse=True):
        if out[i] is None and j not in used:
            out[i] = j
            used.add(j)
    return out


FUNCTIONS = {"assign": reference}
WRONG = [{"assign": uses_remaining}, {"assign": greedy}]


def cases():
    r = random.Random(2)
    for _ in range(25):
        machines, jobs = r.randint(1, 3), r.randint(1, 5)
        size = [r.uniform(1, 9) for _ in range(jobs)]
        yield ([r.uniform(1, 9) for _ in range(jobs)], size, [s * r.uniform(0.05, 1) for s in size],
               [[r.uniform(1, 9) for _ in range(jobs)] for _ in range(machines)])


def check(solution):
    for args in cases():
        yield list(solution.assign(*args)) == reference(*args)
