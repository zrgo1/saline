Paper: "Test or Run? Scheduling Jobs of Unknown Length"
Algorithm: the optimal deterministic algorithm for the model where every job has to be tested (obligatory testing)

    def threshold(n, tested, immediate, deferred):
        """Return the threshold used for the next test.

        n is the number of jobs and tested the number tested so far. immediate
        and deferred are the two counts the algorithm keeps. Results are compared
        with a tolerance of 1e-6.
        """

    def schedule(lengths):
        """Run the algorithm on jobs tested in the given order.

        Return (now, cost). now is a list of booleans that says for each job
        whether it completes before the next test starts. cost is the sum of all
        completion times, compared with a tolerance of 1e-6.
        """
