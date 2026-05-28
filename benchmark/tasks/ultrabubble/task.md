Paper: "A rooted tree framework for linear time ultrabubble detection" (arXiv 2609.14852, version 1)
Algorithm: SWEEP

    def sweep(children, root, snarls, ftip):
        """Return the set of pairs (x, y) that the algorithm outputs.

        children[v] is the list of children of node v in the BFS tree, whose root
        is root. snarls is the list of R-L snarls (x, y), where y is a proper
        descendant of x. ftip is a set of nodes.
        """
