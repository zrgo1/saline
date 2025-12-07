Paper: "Constant-Round Massively Parallel Algorithms for Approximate MSTs in Metric Spaces"
Algorithm: TruncatedPrim(x, S_x, tau_x, omega)

    def truncated_prim(dist, x, near, tau, omega):
        """Return the chosen edges, in order, as pairs (u, v) where v is the
        newly reached vertex.

        dist[a][b] is the symmetric distance matrix, near is the set S_x (it
        contains x), tau the threshold, and omega[a] the vertex weights. No two
        distances are equal.
        """
