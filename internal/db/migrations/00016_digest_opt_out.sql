-- +goose Up
-- Per-person control over the scheduled weekly digest. Opting out silences
-- the mail only; nothing about what the person can see or do changes.
ALTER TABLE users ADD COLUMN digest_opt_out boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE users DROP COLUMN digest_opt_out;
