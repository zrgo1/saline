Paper: "Approximation Algorithms for Emergency Vertex Cover with Few Stations and Fault-Tolerant Coverage" (arXiv 2610.19537, version 1)
Algorithm: optimal ordinary coverage with at most two stations

    def two_station_cost(n, edges):
        """Return the total cost A_2.

        The vertices are 0 to n - 1, with n at least 2. edges is a list of
        (u, v, length) with positive integer lengths, and the graph is connected.
        """
