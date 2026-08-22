-- Step 5: running the engagement rather than recording it.
--
-- Demos are tied to the requirements they exercise, which is what closes the
-- loop with the scorecard: marking a demo delivered stamps demonstrated_on for
-- every requirement it covered, so the "Demonstrated" count moves because work
-- happened, not because someone remembered to tick a box.
--
-- Action items carry an owning side. In every POC that goes wrong, the argument
-- is about who was supposed to do the thing -- so the side is a column, not a
-- convention buried in prose.

-- +goose Up
CREATE TABLE demo_events (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    poc_id        uuid        NOT NULL REFERENCES pocs (id) ON DELETE CASCADE,
    title         text        NOT NULL,
    scheduled_for timestamptz,
    duration_mins integer     NOT NULL DEFAULT 60,
    status        text        NOT NULL DEFAULT 'scheduled'
                              CHECK (status IN ('scheduled', 'delivered', 'cancelled')),
    location      text        NOT NULL DEFAULT '',
    notes         text        NOT NULL DEFAULT '',
    delivered_on  date,
    created_by    uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (poc_id, id)
);

CREATE INDEX demo_events_poc_idx ON demo_events (poc_id, scheduled_for);

-- Composite keys again, so a demo cannot cover another engagement's requirement.
CREATE TABLE demo_event_requirements (
    poc_id         uuid NOT NULL,
    demo_event_id  uuid NOT NULL,
    requirement_id uuid NOT NULL,
    PRIMARY KEY (demo_event_id, requirement_id),
    FOREIGN KEY (poc_id, demo_event_id)  REFERENCES demo_events (poc_id, id) ON DELETE CASCADE,
    FOREIGN KEY (poc_id, requirement_id) REFERENCES requirements (poc_id, id) ON DELETE CASCADE
);

CREATE INDEX demo_event_requirements_req_idx ON demo_event_requirements (requirement_id);

CREATE TABLE action_items (
    id             uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    poc_id         uuid        NOT NULL REFERENCES pocs (id) ON DELETE CASCADE,
    title          text        NOT NULL,
    detail         text        NOT NULL DEFAULT '',
    -- Which side owes the work. The argument at the end of a bad POC is always
    -- about this, so it is a column.
    owner_side     text        NOT NULL DEFAULT 'elastic'
                               CHECK (owner_side IN ('elastic', 'customer')),
    -- Free text, because the responsible person often has no account here.
    owner_name     text        NOT NULL DEFAULT '',
    status         text        NOT NULL DEFAULT 'open'
                               CHECK (status IN ('open', 'blocked', 'done')),
    due_on         date,
    -- Optional link to what the item is about.
    requirement_id uuid,
    created_by     uuid        REFERENCES users (id) ON DELETE SET NULL,
    completed_at   timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),

    FOREIGN KEY (poc_id, requirement_id) REFERENCES requirements (poc_id, id) ON DELETE SET NULL
);

CREATE INDEX action_items_poc_idx ON action_items (poc_id, status, due_on);

CREATE TRIGGER demo_events_updated_at BEFORE UPDATE ON demo_events
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER action_items_updated_at BEFORE UPDATE ON action_items
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE IF EXISTS action_items;
DROP TABLE IF EXISTS demo_event_requirements;
DROP TABLE IF EXISTS demo_events;
