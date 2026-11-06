-- Gives each statement one number, so that a search can sort and join tens of
-- thousands of matches quickly, and keeps what it reads in one place.
--
-- The old tables stay, so that an old program can go on searching while its
-- replacement starts.

-- Below 0 for paragraphs, like ordinal. A paper that is replaced gets new numbers.
CREATE SEQUENCE statement_ids AS integer;
ALTER TABLE statements ADD COLUMN id integer;
WITH numbered AS (
    SELECT paper_id, ordinal, row_number() OVER (PARTITION BY ordinal > 0 ORDER BY paper_id, ordinal * sign(ordinal)) AS n
    FROM statements
)
UPDATE statements s SET id = sign(s.ordinal) * n
FROM numbered WHERE numbered.paper_id = s.paper_id AND numbered.ordinal = s.ordinal;
ALTER TABLE statements ALTER COLUMN id SET NOT NULL, ADD UNIQUE (id);
SELECT setval('statement_ids', (SELECT coalesce(max(abs(id)), 0) + 1 FROM statements), false);

-- The inverted index: how often each word occurs in each field of a statement.
-- The length is that of the statement. The key holds every column, so a search
-- does not have to visit the table itself.
CREATE TABLE occurrences (
    term         text NOT NULL,
    statement_id integer NOT NULL,
    length       integer NOT NULL,
    title        smallint NOT NULL,
    body         smallint NOT NULL,
    paper_title  smallint NOT NULL,
    name         smallint NOT NULL
);
INSERT INTO occurrences
SELECT p.term, s.id, s.length, p.title, p.body, p.paper_title, p.name
FROM postings p JOIN statements s USING (paper_id, ordinal);
ALTER TABLE occurrences
    ADD PRIMARY KEY (term, statement_id) INCLUDE (length, title, body, paper_title, name),
    ADD FOREIGN KEY (statement_id) REFERENCES statements (id) ON DELETE CASCADE;
-- Used when a paper is replaced.
CREATE INDEX occurrences_statement ON occurrences (statement_id);

-- Kept apart from the text so that a search reads as little as possible.
CREATE TABLE vectors (
    statement_id integer NOT NULL,
    vector       halfvec(1024) STORAGE PLAIN NOT NULL
);
INSERT INTO vectors
SELECT s.id, e.vector FROM embeddings e JOIN statements s USING (paper_id, ordinal) ORDER BY s.id;
ALTER TABLE vectors
    ADD PRIMARY KEY (statement_id),
    ADD FOREIGN KEY (statement_id) REFERENCES statements (id) ON DELETE CASCADE;

-- The totals of each paper, which are quicker to add up than all lengths.
ALTER TABLE papers
    ADD COLUMN statements        integer NOT NULL DEFAULT 0,
    ADD COLUMN statements_length bigint NOT NULL DEFAULT 0,
    ADD COLUMN paragraphs        integer NOT NULL DEFAULT 0,
    ADD COLUMN paragraphs_length bigint NOT NULL DEFAULT 0;
UPDATE papers SET (statements, statements_length, paragraphs, paragraphs_length) = (
    SELECT count(*) FILTER (WHERE ordinal > 0), coalesce(sum(length) FILTER (WHERE ordinal > 0), 0),
        count(*) FILTER (WHERE ordinal < 0), coalesce(sum(length) FILTER (WHERE ordinal < 0), 0)
    FROM statements WHERE paper_id = papers.id);
