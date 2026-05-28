Paper: "Accumulating Pruning Constraints: New Exact Polynomial-Space Algorithms for Max 2-SAT" (arXiv 2610.39992, version 1)
Algorithm: Preprocess(F)

    def preprocess(clauses):
        """Return (reduced, s).

        clauses is a list of tuples of one or two nonzero integers, where -v is the
        negation of variable v. The variables in a clause are distinct. reduced is
        a list in the same form. Its order counts, but not the order inside a
        clause.
        """
