BEGIN;
CREATE TABLE people (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200 AND btrim(name) <> '')
);
CREATE TABLE relationships (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    parent_id bigint NOT NULL REFERENCES people(id) ON DELETE CASCADE,
    child_id bigint NOT NULL REFERENCES people(id) ON DELETE CASCADE,
    UNIQUE (parent_id, child_id),
    CHECK (parent_id <> child_id)
);
CREATE INDEX relationships_child_idx ON relationships (child_id);
COMMIT;
