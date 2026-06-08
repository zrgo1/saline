Many machines with little memory each build a nearly shortest tree that connects all points, given the distances between them, and need only a constant number of rounds. One step of this grows a small tree from a point: it always adds the nearest point that is not in the tree yet, looks only at a given set of points around the start, and stops early because of a limit. Points can carry weights, since one point may stand for a part that is already connected.

    def grow_small_tree(dist, start, nearby, limit, weights):
        """Return the chosen edges, in order, as pairs (u, v) where v is the
        newly reached point.

        dist[a][b] is the symmetric distance matrix, nearby is the set of points to
        look at (it contains start), and weights[a] is the weight of point a. No
        two distances are equal.
        """
