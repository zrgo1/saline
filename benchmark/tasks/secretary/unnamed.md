Candidates arrive one at a time in random order, and each has to be hired or turned away at once. You want to hire the very best one. After turning a candidate away, you may ask how many of those still to come are better than everyone seen so far, and you may ask this as often as you like. Implement the method with the best possible chance of success.

    def hire(scores):
        """Run the method on positive, distinct scores in order of arrival.

        Return (hired, questions): the index of the hired candidate from 0, or None,
        and the number of questions asked. There is at least one candidate.
        """
