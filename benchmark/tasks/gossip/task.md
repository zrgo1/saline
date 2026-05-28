Paper: "Decentralized Ranking Aggregation via Gossip: Convergence and Robustness" (arXiv 2602.22847, version 3)
Algorithm: Synchronous (phi, psi)-Score Gossip for the Borda method, with the paper's optimal memory coefficient alpha_star

    def synchronous_borda_gossip(rankings, weights, gap, rounds):
        """Return (estimates, orders).

        rankings[v][i] is the rank, from 1 for the best, that voter v gives to
        alternative i. weights is the gossip matrix W, gap its spectral gap and
        rounds the number of rounds T, at least 1. estimates[v] is the vector x_v
        after the last round, compared with a tolerance of 1e-9. orders[v] lists
        the alternatives from best to worst according to voter v. No two scores of
        a voter are equal.
        """
