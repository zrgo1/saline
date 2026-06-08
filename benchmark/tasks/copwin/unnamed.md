One pursuer and one evader take turns moving along the edges of a graph, and both always see each other. Add as few edges as possible so that the pursuer can always catch the evader. The graph has no induced path on four vertices, and it is given as the tree of unions and joins that builds it.

    def add_edges(tree):
        """Return a smallest set of edges to add, as a list of vertex pairs.

        A tree is an integer (a leaf, the vertex with that number), or a tuple
        ("union", children) or ("join", children) with at least two children.
        Any smallest set is accepted.
        """
