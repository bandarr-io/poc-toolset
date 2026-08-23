-- +goose Up
-- A template is a POC with this flag: same schema, same authoring UI, cloned
-- into being and cloned out of. Templates are visible to all Elastic staff
-- regardless of membership (like the catalog) and never to customers.
ALTER TABLE pocs ADD COLUMN is_template boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE pocs DROP COLUMN is_template;
