import random


def automaton(word):
    """Return the longest length, suffix link and first end position of each
    state of the suffix automaton, and the state of each prefix."""
    length, link, first, step, prefix = [0], [-1], [0], [{}], [0]
    for i, c in enumerate(word, 1):
        new = len(length)
        length.append(i), link.append(0), first.append(i), step.append({})
        p = prefix[-1]
        while p != -1 and c not in step[p]:
            step[p][c] = new
            p = link[p]
        if p != -1:
            q = step[p][c]
            if length[q] == length[p] + 1:
                link[new] = q
            else:
                clone = len(length)
                length.append(length[p] + 1), link.append(link[q]), first.append(first[q]), step.append(dict(step[q]))
                while p != -1 and step[p].get(c) == q:
                    step[p][c] = clone
                    p = link[p]
                link[q] = link[new] = clone
        prefix.append(new)
    return length, link, first, prefix


def solve(word, stop=True, longest=False, every=False):
    length, link, first, prefix = automaton(word)
    least = [0] + [length[link[q]] + 1 for q in range(1, len(length))]
    if longest:
        least = length
    d = [float("inf")] * len(length)
    chosen, checked, j = set(), {0}, len(word)
    while j > 0:
        i, k = j, 1
        while k <= i:
            q = prefix[i]
            while first[q] == i or every and q:
                if d[q] >= least[q]:
                    k = max(k, i - least[q] + 1)
                q = link[q]
            i -= 1
        chosen.add(k)
        for i in range(k, j + 1):
            e, q = i - k, prefix[i]
            while q != 0 and e < d[q]:
                d[q] = e
                if e < least[q]:
                    checked.add(q)
                    if stop and len(checked) == len(length):
                        return chosen
                q = link[q]
        j = k - 1
    return chosen


FUNCTIONS = {"get_an_attractor": solve}
WRONG = [
    {"get_an_attractor": lambda word: solve(word, stop=False)},
    {"get_an_attractor": lambda word: solve(word, longest=True)},
    {"get_an_attractor": lambda word: solve(word, every=True)},  # Ignores the first positions.
]


def cases():
    r = random.Random(12)
    yield "a"
    yield "aabbabb"  # The paper's example.
    for _ in range(78):
        yield "".join(r.choice("abcd"[:r.randint(1, 4)]) for _ in range(r.randint(2, 30)))


def check(solution):
    for word in cases():
        yield set(solution.get_an_attractor(word)) == solve(word)
