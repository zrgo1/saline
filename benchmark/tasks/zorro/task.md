Paper: "Almost Linear 3-Spanners of Temporal Cliques"
Algorithm: Zorro(G, k)

    def zorro(label, k):
        """Return (S1, T2, Z) for a balanced temporal biclique.

        S and T both have size n, with vertices 0 to n-1. label[s][t] is the time
        label of the edge between s in S and t in T. All labels are different.
        1 <= k <= n-1. S1 and T2 are sets of vertices, and Z is a set of
        (s, t) pairs. Where the algorithm allows a free choice, any is accepted.
        """
