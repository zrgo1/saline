Paper: "Speed-Oblivious Online Scheduling: Knowing (Precise) Speeds is not Necessary"
Algorithm: Maximum Density, the clairvoyant algorithm. Implement the decision it makes at one point in time.

    def assign(weight, size, remaining, speed):
        """Return a list with, for each machine, the index of the job it should
        process now, or None if it should be idle.

        The jobs are those alive now. weight[j] is a job's weight, size[j] its
        processing requirement and remaining[j] the part of it not yet done.
        speed[i][j] is the predicted speed of machine i on job j. All numbers
        are positive. The best assignment is unique.
        """
