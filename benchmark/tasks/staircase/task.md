Paper: "Monge matrix searching for lot sizing with piecewise-concave production costs"
Algorithm: decompose a double-staircase domain

    def decompose(low, high):
        """Return the emitted parts in order, each as a pair (rows, columns).

        Row i (counting from 1) covers columns low[i-1] to high[i-1], both
        included. No row is empty, and both lists are nonincreasing. rows and
        columns are lists of row and column numbers, in the order in which the
        algorithm emits them.
        """
