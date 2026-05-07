CREATE EXTENSION IF NOT EXISTS vector SCHEMA public;

CREATE TABLE IF NOT EXISTS papers (
    id           text PRIMARY KEY, -- arXiv identifier without the version
    version      integer NOT NULL,
    title        text NOT NULL,
    authors      text[] NOT NULL,
    license      text NOT NULL,
    abstract_url text NOT NULL
);

-- Ordinary paragraphs are kept here too, so that one search can find both. They
-- count down from -1, and statements count up from 1.
CREATE TABLE IF NOT EXISTS statements (
    paper_id    text NOT NULL REFERENCES papers (id) ON DELETE CASCADE,
    ordinal     integer NOT NULL, -- position in the paper
    name        text NOT NULL,
    title       text NOT NULL,
    labels      text[] NOT NULL,
    expanded    text NOT NULL,
    path        text NOT NULL,
    line        integer NOT NULL,
    search      tsvector NOT NULL, -- stemmed words, weighted A to D by field
    length      integer NOT NULL DEFAULT 0, -- words in the title and text
    before      text NOT NULL DEFAULT '', -- nearby paragraphs, not searched
    after       text NOT NULL DEFAULT '',
    PRIMARY KEY (paper_id, ordinal)
);

-- For databases made by earlier versions.
ALTER TABLE statements
    ADD COLUMN IF NOT EXISTS length integer NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS before text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS after text NOT NULL DEFAULT '',
    DROP COLUMN IF EXISTS environment, -- these three were never read
    DROP COLUMN IF EXISTS body,
    DROP COLUMN IF EXISTS col;

-- These indexes hold everything that a search reads from a table, so it does
-- not have to visit the table itself. Those named _only are for searches that
-- leave paragraphs out.
CREATE INDEX IF NOT EXISTS statements_length ON statements (length);
CREATE INDEX IF NOT EXISTS statements_length_only ON statements (length) WHERE ordinal > 0;
CREATE INDEX IF NOT EXISTS statements_place ON statements (paper_id, ordinal) INCLUDE (length);

-- For the kind filter. A hash index has no limit on the length of a name.
CREATE INDEX IF NOT EXISTS statements_name ON statements USING hash (lower(name));

-- The inverted index: how often each word occurs in each field of a statement.
CREATE TABLE IF NOT EXISTS postings (
    term        text NOT NULL,
    paper_id    text NOT NULL,
    ordinal     integer NOT NULL,
    title       smallint NOT NULL,
    body        smallint NOT NULL,
    paper_title smallint NOT NULL,
    name        smallint NOT NULL,
    PRIMARY KEY (term, paper_id, ordinal),
    FOREIGN KEY (paper_id, ordinal) REFERENCES statements ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS postings_term ON postings (term, paper_id, ordinal) INCLUDE (title, body, paper_title, name);
CREATE INDEX IF NOT EXISTS postings_term_only ON postings (term, paper_id, ordinal) INCLUDE (title, body, paper_title, name) WHERE ordinal > 0;

-- Used when a paper is replaced.
CREATE INDEX IF NOT EXISTS postings_statement ON postings (paper_id, ordinal);

-- Equations with a label. Statements refer to them, and they are not searched.
CREATE TABLE IF NOT EXISTS equations (
    paper_id text NOT NULL REFERENCES papers (id) ON DELETE CASCADE,
    ordinal  integer NOT NULL, -- position in the paper, from 1
    labels   text[] NOT NULL,
    text     text NOT NULL, -- with the text around it
    path     text NOT NULL,
    line     integer NOT NULL,
    PRIMARY KEY (paper_id, ordinal)
);

-- Kept apart from the text so that a search reads as little as possible.
CREATE TABLE IF NOT EXISTS embeddings (
    paper_id text NOT NULL,
    ordinal  integer NOT NULL,
    vector   halfvec(1024) STORAGE PLAIN NOT NULL,
    PRIMARY KEY (paper_id, ordinal),
    FOREIGN KEY (paper_id, ordinal) REFERENCES statements ON DELETE CASCADE
);
