There are two groups of n people. Every person of one group meets every person of the other exactly once, and all meetings are at different times. News travels through meetings one after another in time. Keep only few of the meetings, so that news can still get from anyone to anyone in at most three meetings. The method is recursive and keeps nearly linearly many. Implement its building block: for a number k it picks k people of the first group, n - k of the second, and at most n meetings that carry news from each of the former to each of the latter.

    def building_block(time, k):
        """Return (senders, receivers, meetings).

        Both groups are numbered 0 to n-1. time[s][t] is when s of the first group
        meets t of the second. 1 <= k <= n-1. senders is a set of k people of the
        first group, receivers a set of n - k people of the second, and meetings a
        set of (s, t) pairs. Where the method allows a free choice, any is accepted.
        """
