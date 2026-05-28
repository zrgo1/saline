Paper: "Secretary Problems with Interactive Ordinal Queries" (arXiv 2609.19016, version 1)
Algorithm: First After Second Algorithm

    def first_after_second(weights):
        """Run the algorithm on positive, distinct weights in order of arrival.

        Return (selected, queries): the index of the selected element from 0, or
        None, and the number of queries made to the oracle. There is at least one
        element.
        """
