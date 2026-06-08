In a directed graph, find a set S of sources and a set T of targets for which the number of edges from S to T, divided by the square root of |S| times |T|, is close to half of the largest possible. The method is given a guess of that largest value and of the ratio between the sizes. It removes many vertices of low degree at once and repeats, and its limits on the degree stay the same from start to end.

    def find_dense_part(sources, targets, edges, epsilon, density, z):
        """Return the pair (S, T) as two sets.

        sources and targets are the vertex sets to start from, and edges is a list
        of pairs (a, b) with a in sources and b in targets. epsilon sets the
        accuracy, density is the guess of the largest value, and z is the guess of
        the square root of |S| / |T|. Neither side ever becomes empty.
        """
