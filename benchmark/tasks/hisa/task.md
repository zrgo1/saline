Paper: "HISA: Efficient Hierarchical Indexing for Fine-Grained Sparse Attention" (arXiv 2603.28458, version 5)
Algorithm: the complete HISA indexer, for a single query position that comes after all tokens

    def select_tokens(queries, gates, keys, block_size, block_budget, token_budget):
        """Return the selected token positions as a sorted list.

        queries[j] is the query's indexing vector for head j and gates[j] its
        gating weight. keys[s] is the indexing key of token s, from 0. Vectors
        are lists of floats. No two positive scores are equal, and at least
        token_budget of the tokens considered in the last stage have a positive
        score.
        """
