Paper: "Instance-Optimality of Single-Pair Personalized PageRank" (arXiv 2611.12198, version 1)
Algorithm: ForwardPowerMethod(s, delta)

    def forward_power_method(out, s, t, alpha, delta):
        """Return the estimate for pi(s, t).

        out[v] is the list of out-neighbors of vertex v, which is never empty.
        Results are compared with a relative tolerance of 1e-9.
        """
