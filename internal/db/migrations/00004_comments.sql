-- Step 4: comments.
--
-- The plan left open whether customer comments are visible to every customer
-- user or only to Elastic plus the author. Decided: visible to everyone who can
-- see the POC. The product's purpose is a shared source of truth during an
-- engagement, and a thread only half the room can read is not that. Elastic-only
-- prose already has a home -- requirements.elastic_only_notes.

-- +goose Up
CREATE TABLE comments (
    id             uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    poc_id         uuid        NOT NULL REFERENCES pocs (id) ON DELETE CASCADE,
    -- Null means a comment on the engagement as a whole rather than one row.
    requirement_id uuid,
    author_id      uuid        REFERENCES users (id) ON DELETE SET NULL,
    -- Denormalised so a deleted account does not erase who said what. The audit
    -- value of the thread outlives the user record.
    author_email   text        NOT NULL DEFAULT '',
    author_name    text        NOT NULL DEFAULT '',
    body           text        NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),

    FOREIGN KEY (poc_id, requirement_id) REFERENCES requirements (poc_id, id) ON DELETE CASCADE
);

CREATE INDEX comments_poc_idx ON comments (poc_id, created_at);
CREATE INDEX comments_requirement_idx ON comments (requirement_id, created_at);

CREATE TRIGGER comments_updated_at BEFORE UPDATE ON comments
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE IF EXISTS comments;
