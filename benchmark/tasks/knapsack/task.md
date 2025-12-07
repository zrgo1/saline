Paper: "A Group-Based Resource Allocation Model for the Fractional Knapsack Problem"
Algorithm: Grouped Knapsack Allocation, including the routine it calls

    def allocate(values, costs, ceilings, groups, representatives, capacity):
        """Return the list of allocated amounts, one for each item.

        values, costs and ceilings hold v, w and u for each item. groups is a list
        of lists of item indices that covers every item once. representatives[k]
        is the pair (v, w) at the representative attribute of group k. The cost
        of allocating every item up to its ceiling is more than the capacity.
        Results are compared with a tolerance of 1e-6.
        """
