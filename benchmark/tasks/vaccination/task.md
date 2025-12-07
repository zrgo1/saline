Paper: "Learn to Vaccinate: Combining Structure Learning and Effective Vaccination for Epidemic and Outbreak Control"
Algorithm: the greedy vaccination algorithm (the heuristic strategy, not the exact one)

    def vaccinate(n, edges, budget):
        """Return the vaccinated nodes in the order they are chosen.

        The graph is undirected and unweighted, with nodes 0 to n-1 and edges
        given as a list of pairs. 0 <= budget < n.
        """
