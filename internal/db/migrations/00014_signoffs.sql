-- +goose Up
-- Formal acceptance: a customer signatory accepts a specific archived report.
-- Insert-only by design -- there is no update or delete path in the store, so
-- a sign-off, once given, is part of the record the way the archived PDF is.
CREATE TABLE poc_signoffs (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    poc_id          uuid        NOT NULL REFERENCES pocs (id) ON DELETE CASCADE,
    report_id       uuid        NOT NULL REFERENCES reports (id) ON DELETE CASCADE,
    -- Identity is copied, not just referenced: the record must still read
    -- correctly if the account is later removed.
    signed_by       uuid        REFERENCES users (id) ON DELETE SET NULL,
    signer_name     text        NOT NULL,
    signer_email    text        NOT NULL,
    typed_signature text        NOT NULL,
    note            text        NOT NULL DEFAULT '',
    created_at      timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX poc_signoffs_poc ON poc_signoffs (poc_id, created_at);

-- +goose Down
DROP TABLE poc_signoffs;
