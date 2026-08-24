-- +goose Up
-- The date both sides are steering toward. Engagement state, not shape:
-- clone's explicit column list already leaves it behind.
ALTER TABLE pocs ADD COLUMN target_close_on date;

-- +goose Down
ALTER TABLE pocs DROP COLUMN target_close_on;
