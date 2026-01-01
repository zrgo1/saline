CREATE EXTENSION IF NOT EXISTS vector SCHEMA public;

CREATE TABLE IF NOT EXISTS papers (
    id           text PRIMARY KEY, -- arXiv identifier without the version
    version      integer NOT NULL,
    title        text NOT NULL,
    authors      text[] NOT NULL,
    license      text NOT NULL,
    abstract_url text NOT NULL
);

CREATE TABLE IF NOT EXISTS statements (
    paper_id    text NOT NULL REFERENCES papers (id) ON DELETE CASCADE,
    ordinal     integer NOT NULL, -- position in the paper, from 1
    environment text NOT NULL,
    name        text NOT NULL,
    title       text NOT NULL,
    labels      text[] NOT NULL,
    body        text NOT NULL,
    expanded    text NOT NULL,
    path        text NOT NULL,
    line        integer NOT NULL,
    col         integer NOT NULL,
    search      tsvector NOT NULL, -- stemmed words, weighted A to D by field
    length      integer NOT NULL DEFAULT 0, -- words in the title and text
    before      text NOT NULL DEFAULT '', -- nearby paragraphs, not searched
    after       text NOT NULL DEFAULT '',
    PRIMARY KEY (paper_id, ordinal)
);

-- For databases made before these columns existed.
ALTER TABLE statements
    ADD COLUMN IF NOT EXISTS length integer NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS before text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS after text NOT NULL DEFAULT '';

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
