Given clauses of at most two literals, find an assignment that satisfies as many of them as possible, exactly and with little memory. Before the paper's algorithms branch, they shorten the formula: as long as some pair of clauses allows it, they replace the pair by something simpler and count one clause as satisfied for certain. Implement only this first step, with the paper's order of handling the pairs.

    def shorten(clauses):
        """Return (reduced, count).

        clauses is a list of tuples of one or two nonzero integers, where -v is the
        negation of variable v. The variables in a clause are distinct. reduced is
        a list in the same form. Its order counts, but not the order inside a
        clause.
        """
