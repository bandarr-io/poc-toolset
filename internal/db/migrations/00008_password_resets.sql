-- Password resets: an admin mints a one-time link and hands it to the locked-out
-- person out of band. Only the token's hash is stored, same policy as sessions.

-- +goose Up
CREATE TABLE password_resets (
    token_hash bytea       PRIMARY KEY,
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_by uuid        REFERENCES users (id) ON DELETE SET NULL,
    expires_at timestamptz NOT NULL,
    used_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX password_resets_user_idx ON password_resets (user_id);

-- +goose Down
DROP TABLE IF EXISTS password_resets;
