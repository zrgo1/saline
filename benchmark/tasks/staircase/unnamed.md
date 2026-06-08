A production planning problem, with order costs that are concave in pieces, is solved by finding the smallest entry in every row of a large matrix. The matrix is only defined on one interval of columns in each row, and both ends of the interval move left, or stay, from one row to the next. Known fast searches need a simpler shape, where only one end moves. The method therefore first splits the region into parts of that shape whose sizes add up to little. Implement this split.

    def split_region(low, high):
        """Return the parts in the order in which the method outputs them, each as a
        pair (rows, columns).

        Row i (counting from 1) covers columns low[i-1] to high[i-1], both
        included. No row is empty, and both lists are nonincreasing. rows and
        columns are lists of row and column numbers, in the method's order.
        """
