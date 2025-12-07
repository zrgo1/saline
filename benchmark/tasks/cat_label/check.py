import itertools


def reference(indicators):
    return sum(bit << i for i, bit in enumerate(indicators))


FUNCTIONS = {"cat_label": reference}
WRONG = [
    {"cat_label": lambda bits: reference(bits[::-1])},
    {"cat_label": sum},
]


def check(solution):
    for n in range(1, 6):
        for bits in itertools.product([0, 1], repeat=n):
            yield solution.cat_label(list(bits)) == reference(bits)
