-- Evidence: files attached to a requirement or a demo. The bytes live in
-- object storage (MinIO / any S3 API); this table is the metadata and the
-- access-control anchor. Composite foreign keys as everywhere: evidence
-- cannot attach to another engagement's rows.
--
-- Customers view; only Elastic staff upload or delete. Viewing rides the
-- normal poc_memberships scoping.

-- +goose Up
CREATE TABLE evidence (
    id               uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    poc_id           uuid        NOT NULL REFERENCES pocs (id) ON DELETE CASCADE,
    requirement_id   uuid,
    demo_event_id    uuid,
    filename         text        NOT NULL,
    content_type     text        NOT NULL,
    bytes            bigint      NOT NULL,
    object_key       text        NOT NULL UNIQUE,
    sha256           text        NOT NULL DEFAULT '',
    uploaded_by      uuid        REFERENCES users (id) ON DELETE SET NULL,
    uploaded_by_name text        NOT NULL DEFAULT '',
    created_at       timestamptz NOT NULL DEFAULT now(),

    FOREIGN KEY (poc_id, requirement_id) REFERENCES requirements (poc_id, id) ON DELETE CASCADE,
    FOREIGN KEY (poc_id, demo_event_id)  REFERENCES demo_events (poc_id, id)  ON DELETE CASCADE,
    -- Attached to one thing, or to the engagement generally -- never to two.
    CHECK (requirement_id IS NULL OR demo_event_id IS NULL)
);

CREATE INDEX evidence_poc_idx  ON evidence (poc_id, created_at DESC);
CREATE INDEX evidence_req_idx  ON evidence (requirement_id);
CREATE INDEX evidence_demo_idx ON evidence (demo_event_id);

-- +goose Down
DROP TABLE IF EXISTS evidence;
