One machine has to finish many jobs, and nobody knows how long they take. Inspecting a job takes one unit of time and reveals its length. Every job has to be inspected before it can run. The goal is a small sum of completion times, compared with someone who knew the lengths. Implement the best possible method that uses no randomness. After each inspection it either runs the job now or puts it off, and the limit for this changes along the way. At the end it runs what is left, shortest first.

    def limit(n, inspected, immediate, deferred):
        """Return the limit used for the next inspection.

        n is the number of jobs and inspected the number inspected so far. immediate
        and deferred are the two counts that the method keeps, of jobs run at once
        and jobs put off. Results are compared with a tolerance of 1e-6.
        """

    def plan(lengths):
        """Run the method on jobs that are inspected in the given order.

        Return (now, cost). now is a list of booleans that says for each job
        whether it completes before the next inspection starts. cost is the sum of
        all completion times, compared with a tolerance of 1e-6.
        """
