-- +goose Up
-- The Twenty CRM link. An engagement points at one technicalEvaluation --
-- Twenty's record of a POC -- and reaches the opportunity, people, calls,
-- claims, and signals through it. Elastic-internal deal metadata, exactly like
-- the Salesforce link: staff-only through the API, never in the customer
-- report, never carried by clone (the clone INSERT lists its columns).
ALTER TABLE pocs
    ADD COLUMN twenty_evaluation_id   text NOT NULL DEFAULT '',
    ADD COLUMN twenty_evaluation_name text NOT NULL DEFAULT '';

-- What has been brought over from Twenty, so the panel can say "already
-- added" instead of inviting a duplicate. One row per Twenty record per
-- engagement. The local row is created through the normal store functions;
-- this only remembers where it came from. If the local row is later deleted
-- the import row stays, and the panel treats it as not imported (the join
-- finds nothing), so re-adding is allowed and overwrites it.
CREATE TABLE twenty_imports (
    poc_id      uuid NOT NULL REFERENCES pocs (id) ON DELETE CASCADE,
    twenty_kind text NOT NULL CHECK (twenty_kind IN ('person', 'call', 'claim', 'signal')),
    twenty_id   text NOT NULL,
    local_kind  text NOT NULL CHECK (local_kind IN ('stakeholder', 'meeting', 'requirement', 'question')),
    local_id    uuid NOT NULL,
    imported_by uuid REFERENCES users (id) ON DELETE SET NULL,
    imported_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (poc_id, twenty_kind, twenty_id)
);

-- +goose Down
DROP TABLE twenty_imports;
ALTER TABLE pocs
    DROP COLUMN twenty_evaluation_id,
    DROP COLUMN twenty_evaluation_name;
