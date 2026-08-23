-- Customer logo, per engagement, for the report. Stored on the row: logos are
-- tens of kilobytes and belong to the engagement's lifecycle (cascade, clone
-- decisions, deletion) -- object storage would add a seam for no gain here.

-- +goose Up
ALTER TABLE pocs ADD COLUMN logo bytea;
ALTER TABLE pocs ADD COLUMN logo_type text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE pocs DROP COLUMN IF EXISTS logo;
ALTER TABLE pocs DROP COLUMN IF EXISTS logo_type;
