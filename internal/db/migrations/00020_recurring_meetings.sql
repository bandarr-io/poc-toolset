-- +goose Up
-- Recurring meetings: daily office hours, a weekly checkpoint, every-other-
-- Tuesday reviews.
--
-- Occurrences are real `meetings` rows, not something expanded from a rule at
-- read time. Each session has its own attendees, notes, evidence, and
-- delivered/cancelled status, and a delivered occurrence of a demo series must
-- stamp demonstrated_on exactly like a one-off does. Expanding a rule on read
-- would mean none of that has anywhere to live.
--
-- meeting_series holds only the shape. It is deliberately a small subset of
-- iCalendar RRULE -- frequency, interval, and a weekday set -- which covers
-- every cadence this product has been asked for without importing a calendar
-- engine:
--
--   daily                     frequency daily,   interval 1
--   every third day           frequency daily,   interval 3
--   weekdays only             frequency weekly,  interval 1, weekdays {1,2,3,4,5}
--   every Tuesday             frequency weekly,  interval 1, weekdays {2}
--   every other Tuesday       frequency weekly,  interval 2, weekdays {2}
--   monthly on the 3rd        frequency monthly, interval 1
--
-- A series must end. An engagement is a bounded thing with a target close
-- date, so requiring ends_on lets occurrences be generated once, in full, in
-- a transaction -- no background job, no rows appearing later, nothing to
-- forget to run.

ALTER TABLE meetings DROP CONSTRAINT meetings_kind_check;
ALTER TABLE meetings ADD CONSTRAINT meetings_kind_check
    CHECK (kind IN ('demo', 'discovery', 'workshop', 'checkpoint', 'qbr', 'office_hours'));

CREATE TABLE meeting_series (
    id     uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    poc_id uuid NOT NULL REFERENCES pocs (id) ON DELETE CASCADE,

    -- Shape shared by every occurrence. Editing these regenerates the future.
    title         text    NOT NULL,
    kind          text    NOT NULL DEFAULT 'office_hours'
                          CHECK (kind IN ('demo', 'discovery', 'workshop',
                                          'checkpoint', 'qbr', 'office_hours')),
    internal_only boolean NOT NULL DEFAULT false,
    location      text    NOT NULL DEFAULT '',
    duration_mins integer NOT NULL DEFAULT 60 CHECK (duration_mins BETWEEN 5 AND 1440),

    frequency text    NOT NULL CHECK (frequency IN ('daily', 'weekly', 'monthly')),
    step      integer NOT NULL DEFAULT 1 CHECK (step BETWEEN 1 AND 52),
    -- ISO weekday numbers, 1 = Monday .. 7 = Sunday, comma-joined. Weekly only.
    -- A joined string rather than an array, matching how the rest of this
    -- schema hands small id sets to the app.
    weekdays  text NOT NULL DEFAULT '',

    starts_on   date NOT NULL,
    ends_on     date NOT NULL,
    time_of_day time NOT NULL,
    -- "9am daily" must stay 9am local across a DST boundary, which a UTC
    -- offset cannot express. IANA name, resolved when occurrences are built.
    timezone    text NOT NULL DEFAULT 'UTC',

    created_by uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    CHECK (ends_on >= starts_on),
    CHECK (frequency <> 'weekly' OR weekdays <> ''),
    UNIQUE (poc_id, id)
);

CREATE INDEX meeting_series_poc_idx ON meeting_series (poc_id, starts_on);

CREATE TRIGGER meeting_series_updated_at BEFORE UPDATE ON meeting_series
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- SET NULL rather than CASCADE: deleting a series cancels what has not
-- happened yet and leaves what has. A session that was held, with its notes
-- and its attendees, is a record -- removing the schedule it came from must
-- not erase it.
--
-- The column list on SET NULL is load-bearing. Without it Postgres nulls every
-- referencing column, poc_id included, and poc_id is NOT NULL -- so deleting a
-- series would fail outright rather than orphaning the meetings deliberately.
ALTER TABLE meetings ADD COLUMN series_id uuid,
    ADD CONSTRAINT meetings_series_fk
        FOREIGN KEY (poc_id, series_id) REFERENCES meeting_series (poc_id, id)
        ON DELETE SET NULL (series_id);

CREATE INDEX meetings_series_idx ON meetings (series_id, scheduled_for);

-- +goose Down
DROP INDEX IF EXISTS meetings_series_idx;
ALTER TABLE meetings DROP CONSTRAINT IF EXISTS meetings_series_fk;
ALTER TABLE meetings DROP COLUMN IF EXISTS series_id;

DROP TABLE IF EXISTS meeting_series;

DELETE FROM meetings WHERE kind = 'office_hours';
ALTER TABLE meetings DROP CONSTRAINT meetings_kind_check;
ALTER TABLE meetings ADD CONSTRAINT meetings_kind_check
    CHECK (kind IN ('demo', 'discovery', 'workshop', 'checkpoint', 'qbr'));
