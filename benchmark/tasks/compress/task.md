Paper: "Enumerating Small Potential Maximal Cliques with Fixed-Parameter Delay" (arXiv 2610.24856, version 1)
Algorithm: Compress(H, Z, R, I_H, O_H)

    def compress(vertices, edges, z, r, inside, outside):
        """Return (edges_k, inside_k, outside_k) for the graph K.

        vertices, z, r, inside (I_H) and outside (O_H) are sets of integers, and
        edges is a set of frozensets of two vertices. In the results, a fresh
        vertex is written as the frozenset of its neighbors. edges_k is a set of
        frozensets of two vertices of K, and the other two are sets of vertices.
        """
