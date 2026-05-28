Paper: "Counting Hypertriangles through Hypergraph Orientations" (arXiv 2601.03573, version 2)
Algorithm: Compute-gamma, the vector of complement counts

    def complement_counts(edges, order):
        """Return [gamma[0], gamma[1], gamma[2]].

        edges is a list of distinct frozensets of at least two vertices, and order
        is the list of all vertices in the order pi.
        """
