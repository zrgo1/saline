Paper: "Cop-Win Edge Completion: Hardness, Structure, and Parameterized Algorithm"
Algorithm: minimum cop-win completion of a cograph from its cotree

    def min_fill(cotree):
        """Return a minimum fill set as a list of vertex pairs.

        A cotree is an integer (a leaf, the vertex with that number), or a tuple
        ("union", children) or ("join", children) with at least two children.
        Any minimum fill set is accepted.
        """
