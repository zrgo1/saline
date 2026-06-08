Choose positions in a string so that every distinct substring occurs somewhere in a way that covers at least one of them. There should be few positions, but the method does not promise the fewest possible. It is greedy, and it works on the automaton that recognizes the suffixes of the string.

    def cover_substrings(text):
        """Return the set of positions that the method outputs for a nonempty
        string. Positions count from 1. The input is the string itself, so build
        what the method needs from it.
        """
