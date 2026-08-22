-- Step 6: the shared library.
--
-- Unlike everything else in this schema, catalog entries are NOT scoped to a POC.
-- That is the entire point: they are the reusable residue of past engagements.
-- Two consequences follow, and both are enforced rather than remembered:
--
--   1. Only Elastic staff may read the catalog. It holds content derived from
--      other customers' engagements, so a customer_user must never see it.
--   2. elastic_only_notes are never promoted into it. Those notes are about one
--      customer's situation -- their budget, their politics, what they have not
--      been told yet -- and have no business travelling to the next engagement.

-- +goose Up
CREATE TABLE catalog_entries (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    kind        text        NOT NULL CHECK (kind IN ('requirement', 'use_case')),

    -- Requirement entries use title/description/demo_plan/fit/priority.
    -- Use case entries use title/description (alignment) and demo_plan (example).
    title       text        NOT NULL,
    description text        NOT NULL DEFAULT '',
    demo_plan   text        NOT NULL DEFAULT '',
    fit         text        NOT NULL DEFAULT 'unknown'
                            CHECK (fit IN ('unknown', 'meets', 'partial', 'no')),
    section_hint text       NOT NULL DEFAULT '',

    -- Provenance, for judging whether an entry is still trustworthy.
    source_poc_id uuid      REFERENCES pocs (id) ON DELETE SET NULL,
    added_by      uuid      REFERENCES users (id) ON DELETE SET NULL,
    added_by_name text      NOT NULL DEFAULT '',
    times_used    integer   NOT NULL DEFAULT 0,

    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX catalog_entries_kind_idx ON catalog_entries (kind, lower(title));

CREATE TRIGGER catalog_entries_updated_at BEFORE UPDATE ON catalog_entries
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE IF EXISTS catalog_entries;
