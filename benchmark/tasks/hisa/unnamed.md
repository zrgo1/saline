In a language model with a very long input, each position attends only to a few earlier tokens, which a small extra scoring network picks. Scoring every earlier token is slow. The method makes this faster without retraining: it first scores whole blocks of neighboring tokens, and then only the tokens in the blocks it keeps.

    def pick_tokens(queries, gates, keys, block_size, block_budget, token_budget):
        """Return the picked token positions as a sorted list, for one query
        position that comes after all the tokens.

        queries[j] is the query's scoring vector for head j and gates[j] is that
        head's weight. keys[s] is the scoring key of token s, from 0. Vectors are
        lists of floats. No two positive scores are equal, and at least
        token_budget of the tokens scored in the last stage have a positive score.
        """
