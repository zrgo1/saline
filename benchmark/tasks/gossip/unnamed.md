Each person in a network has ranked the same alternatives. Without any central server, they want to agree on the order by average rank, and each of them can only exchange numbers with direct neighbors. In every round, all of them update at the same time. To agree sooner, an update also uses a person's own numbers from the round before, and the weight of that memory is set to the value that the paper proves best for the network.

    def agree_on_ranking(rankings, weights, gap, rounds):
        """Return (estimates, orders).

        rankings[v][i] is the rank, from 1 for the best, that person v gives to
        alternative i. weights is the matrix used for averaging over neighbors,
        gap is its spectral gap, and rounds is the number of rounds, at least 1.
        estimates[v] is the list of numbers that v holds after the last round,
        compared with a tolerance of 1e-9. orders[v] lists the alternatives from
        best to worst according to v. No two numbers of a person are equal.
        """
