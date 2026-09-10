-- +goose Up
-- Stakeholders: the engagement's cast list, and attendance recorded against it.
--
-- meeting_attendees already held a name, an email, and a side, typed in fresh
-- for every meeting. That is tolerable for a one-off demo and miserable for a
-- recurring one -- three weeks of daily office hours meant retyping the same
-- five people fifteen times -- and it had nowhere to record a role, so "who
-- was in the room" could not answer "and who are they?".
--
-- The roster is POC-scoped. These are one customer's people, so there is no
-- shared-library case here of the kind catalog_entries exists for.

CREATE TABLE stakeholders (
    id     uuid NOT NULL DEFAULT gen_random_uuid(),
    poc_id uuid NOT NULL REFERENCES pocs (id) ON DELETE CASCADE,

    name  text NOT NULL,
    email text NOT NULL DEFAULT '',
    -- Free text on purpose. "SOC Manager", "Detection Engineer", "Platform
    -- Lead" -- job titles are the customer's vocabulary, not ours, and a
    -- controlled list would be wrong at the first engagement.
    role  text NOT NULL DEFAULT '',

    org_side text NOT NULL DEFAULT 'customer'
             CHECK (org_side IN ('elastic', 'customer', 'partner')),

    created_by uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    PRIMARY KEY (id),
    CHECK (btrim(name) <> ''),
    -- Lets meeting_attendees reference (poc_id, stakeholder_id), so a row can
    -- never point at a person belonging to another engagement.
    UNIQUE (poc_id, id)
);

CREATE INDEX stakeholders_poc_idx ON stakeholders (poc_id, org_side, lower(name));

CREATE TRIGGER stakeholders_updated_at BEFORE UPDATE ON stakeholders
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Attendance points at the roster when it can, and carries its own name when it
-- cannot. Both paths are real: someone walks into a session who was never on
-- the list, and every row written before this migration has only a name.
--
-- A linked row still snapshots the name, role, and side it was written with.
-- While the stakeholder exists the roster wins, so fixing a spelling or a job
-- title corrects every session that person attended. If they are later removed
-- from the roster the snapshot is what remains, which is the whole point of
-- SET NULL here -- an attendance record must not become anonymous because
-- somebody tidied up the cast list afterwards.
--
-- SET NULL takes the column list for the reason meetings_series_fk documents:
-- the bare form nulls every referencing column, and poc_id is NOT NULL.
ALTER TABLE meeting_attendees
    ADD COLUMN stakeholder_id uuid,
    ADD COLUMN role           text NOT NULL DEFAULT '',
    ADD CONSTRAINT meeting_attendees_stakeholder_fk
        FOREIGN KEY (poc_id, stakeholder_id) REFERENCES stakeholders (poc_id, id)
        ON DELETE SET NULL (stakeholder_id);

-- One person is present once. Partial, because the ad-hoc rows have no
-- stakeholder and two unnamed walk-ins are not a conflict.
CREATE UNIQUE INDEX meeting_attendees_stakeholder_uniq
    ON meeting_attendees (meeting_id, stakeholder_id)
 WHERE stakeholder_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS meeting_attendees_stakeholder_uniq;
ALTER TABLE meeting_attendees DROP CONSTRAINT IF EXISTS meeting_attendees_stakeholder_fk;
ALTER TABLE meeting_attendees DROP COLUMN IF EXISTS stakeholder_id;
ALTER TABLE meeting_attendees DROP COLUMN IF EXISTS role;

DROP TABLE IF EXISTS stakeholders;
