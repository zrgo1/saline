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
    search      tsvector NOT NULL,
    PRIMARY KEY (paper_id, ordinal)
);

CREATE INDEX IF NOT EXISTS statements_search ON statements USING gin (search);
