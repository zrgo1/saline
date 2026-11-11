-- Version 2 moved these to occurrences and vectors.
DROP TABLE postings, embeddings;
-- Only the pass over all lengths used these.
DROP INDEX statements_length, statements_length_only, statements_place;
