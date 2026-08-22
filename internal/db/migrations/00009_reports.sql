-- Archived reports: what was actually handed to the customer, and when. The
-- PDF bytes live in the row -- they are tens of kilobytes, and CONSTRAINTS.md
-- rules out the local filesystem. An archived report is immutable evidence,
-- so there is no update path, only insert and read.

-- +goose Up
CREATE TABLE reports (
    id           uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    poc_id       uuid        NOT NULL REFERENCES pocs (id) ON DELETE CASCADE,
    generated_by uuid        REFERENCES users (id) ON DELETE SET NULL,
    generated_by_name text   NOT NULL DEFAULT '',
    verdict      text        NOT NULL,
    sha256       text        NOT NULL,
    bytes        integer     NOT NULL,
    pdf          bytea       NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX reports_poc_idx ON reports (poc_id, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS reports;
