import random


def solve(tree, union=True, cheapest=True):
    if isinstance(tree, int):
        return [], tree
    kind, children = tree
    parts = [solve(c, union, cheapest) for c in children]
    if kind == "union":
        fill = [e for part, _ in parts for e in part]
        if union:
            fill += [(a[1], b[1]) for a, b in zip(parts, parts[1:])]
        return fill, parts[0][1]
    if cheapest:
        return min(parts, key=lambda part: len(part[0]))
    return [e for part, _ in parts for e in part], parts[0][1]


def reference(tree):
    return solve(tree)[0]


def edges(tree):
    """Vertices and edges of the cograph."""
    if isinstance(tree, int):
        return {tree}, set()
    vertices, out = set(), set()
    for child in tree[1]:
        v, e = edges(child)
        out |= e
        if tree[0] == "join":
            out |= {frozenset((a, b)) for a in vertices for b in v}
        vertices |= v
    return vertices, out


def dismantles(vertices, graph):
    near = {v: {v} | {u for u in vertices if frozenset((u, v)) in graph} for v in vertices}
    left = set(vertices)
    while len(left) > 1:
        v = next((v for v in left if any(u != v and near[v] & left <= near[u] for u in left)), None)
        if v is None:
            return False
        left.remove(v)
    return True


def tree(r, names, kind):
    if len(names) == 1:
        return names[0]
    parts = r.randint(2, min(3, len(names)))
    cuts = sorted(r.sample(range(1, len(names)), parts - 1))
    other = "join" if kind == "union" else "union"
    return kind, [tree(r, names[a:b], other) for a, b in zip([0] + cuts, cuts + [len(names)])]


FUNCTIONS = {"min_fill": reference}
WRONG = [
    {"min_fill": lambda t: solve(t, cheapest=False)[0]},
    {"min_fill": lambda t: solve(t, union=False)[0]},
]


def cases():
    r = random.Random(4)
    yield 0
    for _ in range(30):
        yield tree(r, list(range(r.randint(2, 11))), r.choice(["union", "join"]))


def check(solution):
    for t in cases():
        vertices, graph = edges(t)
        got = [frozenset(e) for e in solution.min_fill(t)]
        yield (len(got) == len(reference(t)) and all(len(e) == 2 and e <= vertices and e not in graph for e in got)
               and dismantles(vertices, graph | set(got)))
