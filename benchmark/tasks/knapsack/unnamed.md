Spend a limited budget on items that can be bought in part. Buying in the order of value per cost is optimal, but a tiny error in the data can change completely which of two nearly equal items is bought. The method avoids this: it puts similar items into groups and treats the items of a group alike.

    def spend(values, costs, ceilings, groups, representatives, budget):
        """Return the list of amounts bought, one for each item.

        values and costs are per unit of each item, and ceilings are the largest
        amounts. groups is a list of lists of item indices that covers every item
        once. representatives[k] is the pair (value, cost) that stands for group
        k. Buying every item up to its ceiling would cost more than the budget.
        Results are compared with a tolerance of 1e-6.
        """
