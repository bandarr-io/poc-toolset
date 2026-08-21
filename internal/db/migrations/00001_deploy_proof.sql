-- Step 1 only: proves a migration can run against a managed Postgres instance.
-- Deleted in step 2 when the real schema lands.
-- +goose Up
CREATE TABLE deploy_proof (
    id          bigserial PRIMARY KEY,
    noted_at    timestamptz NOT NULL DEFAULT now(),
    note        text        NOT NULL
);

INSERT INTO deploy_proof (note) VALUES ('deploy path proven');

-- +goose Down
DROP TABLE deploy_proof;
