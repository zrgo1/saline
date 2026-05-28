Paper: "Sparsification Framework for Directed Densest Subgraph" (arXiv 2610.00846, version 1)
Algorithm: the fixed threshold peeling algorithm

    def fixed_threshold_peeling(left, right, edges, epsilon, density, z):
        """Return the pair (S, T) as two sets.

        left and right are the vertex sets of the bipartite graph, and edges is a
        list of pairs (a, b) with a in left and b in right. density is the
        parameter D. Neither side ever becomes empty.
        """
