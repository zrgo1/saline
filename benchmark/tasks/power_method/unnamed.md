A walk on a directed graph starts at s. At every step it stops with probability alpha, and otherwise it moves to a random out-neighbor. Estimate the probability that it stops at t. The method spreads probability forward from s over the whole graph in rounds, and it chooses the number of rounds from an accuracy threshold delta.

    def estimate_stop(out, s, t, alpha, delta):
        """Return the estimate.

        out[v] is the list of out-neighbors of vertex v, which is never empty.
        Results are compared with a relative tolerance of 1e-9.
        """
