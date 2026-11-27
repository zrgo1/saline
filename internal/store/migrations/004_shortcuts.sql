-- What a search needs to skip most of its work. Nothing old is dropped, so an
-- old program can go on searching while its replacement starts.

-- One bit for each dimension of a vector. Reading all of these takes a fraction
-- of the time and finds the few vectors that are worth comparing.
CREATE TABLE codes (
    statement_id integer NOT NULL,
    code         bit(1024) NOT NULL
);
INSERT INTO codes SELECT statement_id, binary_quantize(vector) FROM vectors ORDER BY statement_id;
ALTER TABLE codes
    ADD PRIMARY KEY (statement_id),
    ADD FOREIGN KEY (statement_id) REFERENCES vectors (statement_id) ON DELETE CASCADE;

-- How many statements and paragraphs contain each word.
CREATE TABLE terms (
    term       text PRIMARY KEY,
    statements integer NOT NULL,
    paragraphs integer NOT NULL
);
INSERT INTO terms
SELECT term, count(*) FILTER (WHERE statement_id > 0), count(*) FILTER (WHERE statement_id < 0)
FROM occurrences GROUP BY term;
