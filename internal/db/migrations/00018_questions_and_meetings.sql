-- +goose Up
-- Two additions for work that is not a demo.
--
-- 1. Meetings. demo_events was already a meeting record wearing a demo-specific
--    name: title, time, duration, location, notes, status, and the requirements
--    it covers. Discovery calls, workshops, and checkpoints need exactly that,
--    so the table is renamed and given a kind rather than duplicated. Two
--    parallel calendars would mean the schedule view has to merge them and
--    every author has to guess which object to create.
--
--    kind defaults to 'demo', so every existing row stays what it was, and
--    only kind = 'demo' may stamp demonstrated_on -- attending a discovery
--    call is not a demonstration. That rule lives in UpdateMeeting.
--
-- 2. Open questions. Questions that need an answer and belong in the write-up
--    are neither requirements nor action items. A requirement would land in
--    the scorecard, inflating the totals and depressing the confirmed rate
--    with rows that have no 'fit' to speak of. An action item has no field for
--    the answer, and the report renders action items only as gaps -- but an
--    answered question is content, not a gap.

ALTER TABLE demo_events              RENAME TO meetings;
ALTER TABLE demo_event_requirements  RENAME TO meeting_requirements;
ALTER TABLE meeting_requirements     RENAME COLUMN demo_event_id TO meeting_id;
ALTER TABLE evidence                 RENAME COLUMN demo_event_id TO meeting_id;

ALTER INDEX demo_events_poc_idx              RENAME TO meetings_poc_idx;
ALTER INDEX demo_event_requirements_req_idx  RENAME TO meeting_requirements_req_idx;
ALTER INDEX evidence_demo_idx                RENAME TO evidence_meeting_idx;
ALTER TRIGGER demo_events_updated_at ON meetings RENAME TO meetings_updated_at;

ALTER TABLE meetings
    ADD COLUMN kind text NOT NULL DEFAULT 'demo'
        CHECK (kind IN ('demo', 'discovery', 'workshop', 'checkpoint', 'qbr')),
    -- Internal preparation sessions: never shown to a customer, never in the
    -- report. Excluded in the store, not filtered in the UI.
    ADD COLUMN internal_only boolean NOT NULL DEFAULT false;

CREATE INDEX meetings_poc_kind_idx ON meetings (poc_id, kind, scheduled_for);

-- Attendees are free text with an optional account link, because the people in
-- the room routinely have no login here -- the same reason action_items.owner_name
-- is free text.
CREATE TABLE meeting_attendees (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    poc_id     uuid        NOT NULL,
    meeting_id uuid        NOT NULL,
    name       text        NOT NULL,
    email      text        NOT NULL DEFAULT '',
    org_side   text        NOT NULL DEFAULT 'elastic'
                           CHECK (org_side IN ('elastic', 'customer', 'partner')),
    user_id    uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),

    FOREIGN KEY (poc_id, meeting_id) REFERENCES meetings (poc_id, id) ON DELETE CASCADE
);

CREATE INDEX meeting_attendees_meeting_idx ON meeting_attendees (meeting_id);

CREATE TABLE open_questions (
    id       uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    poc_id   uuid NOT NULL REFERENCES pocs (id) ON DELETE CASCADE,
    question text NOT NULL,
    -- Why the answer matters. Customer-visible, like a requirement's description.
    context  text NOT NULL DEFAULT '',
    answer   text NOT NULL DEFAULT '',

    -- Same audience split as requirements, and enforced the same way: this
    -- column has no counterpart on the report types at all.
    elastic_only_notes text NOT NULL DEFAULT '',

    -- Who owes the answer. Most discovery questions are aimed at the customer,
    -- hence the default.
    owner_side text NOT NULL DEFAULT 'customer'
               CHECK (owner_side IN ('elastic', 'customer')),
    status     text NOT NULL DEFAULT 'open'
               CHECK (status IN ('open', 'answered', 'deferred')),

    due_on      date,
    answered_by uuid REFERENCES users (id) ON DELETE SET NULL,
    answered_at timestamptz,

    -- Optional: the requirement this question hangs off.
    requirement_id uuid,

    position   integer     NOT NULL DEFAULT 0,
    created_by uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    UNIQUE (poc_id, id),
    FOREIGN KEY (poc_id, requirement_id) REFERENCES requirements (poc_id, id) ON DELETE SET NULL
);

CREATE INDEX open_questions_poc_idx ON open_questions (poc_id, status, position);

CREATE TRIGGER open_questions_updated_at BEFORE UPDATE ON open_questions
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE IF EXISTS open_questions;
DROP TABLE IF EXISTS meeting_attendees;

DROP INDEX IF EXISTS meetings_poc_kind_idx;
ALTER TABLE meetings DROP COLUMN IF EXISTS internal_only;
ALTER TABLE meetings DROP COLUMN IF EXISTS kind;

ALTER TRIGGER meetings_updated_at ON meetings RENAME TO demo_events_updated_at;
ALTER INDEX evidence_meeting_idx               RENAME TO evidence_demo_idx;
ALTER INDEX meeting_requirements_req_idx       RENAME TO demo_event_requirements_req_idx;
ALTER INDEX meetings_poc_idx                   RENAME TO demo_events_poc_idx;

ALTER TABLE evidence             RENAME COLUMN meeting_id TO demo_event_id;
ALTER TABLE meeting_requirements RENAME COLUMN meeting_id TO demo_event_id;
ALTER TABLE meeting_requirements RENAME TO demo_event_requirements;
ALTER TABLE meetings             RENAME TO demo_events;
