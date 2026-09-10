-- +goose Up
-- A stakeholder is on at most one engagement team. Both rows are POC-scoped,
-- and the composite foreign key makes cross-engagement assignment impossible.
--
-- Deleting a team leaves the person on the roster and clears only team_id.
-- The column list is required because poc_id is part of the foreign key and
-- cannot be nulled.
ALTER TABLE stakeholders
    ADD COLUMN team_id uuid,
    ADD CONSTRAINT stakeholders_team_fk
        FOREIGN KEY (poc_id, team_id) REFERENCES teams (poc_id, id)
        ON DELETE SET NULL (team_id);

CREATE INDEX stakeholders_team_idx ON stakeholders (poc_id, team_id);

-- +goose Down
DROP INDEX IF EXISTS stakeholders_team_idx;
ALTER TABLE stakeholders DROP CONSTRAINT IF EXISTS stakeholders_team_fk;
ALTER TABLE stakeholders DROP COLUMN IF EXISTS team_id;
