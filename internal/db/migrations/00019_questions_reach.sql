-- +goose Up
-- Give open questions the same reach requirements already have.
--
-- 1. A question can carry a comment thread. One answer field is enough when the
--    answer is a sentence; it is not enough when the two sides first have to
--    agree on what is being asked.
--
-- 2. A question can carry evidence. Sometimes the answer IS the architecture
--    diagram, and re-typing it into a text field loses it.
--
-- 3. A question can be promoted to the shared library. Recurring discovery
--    questions -- retention, ownership, data volumes -- are the most reusable
--    thing an engagement produces, and cloning only carries them within one
--    lineage. Like every other catalog entry, elastic_only_notes and the answer
--    are never promoted: the answer is one customer's situation.

ALTER TABLE comments ADD COLUMN question_id uuid,
    ADD CONSTRAINT comments_question_fk
        FOREIGN KEY (poc_id, question_id) REFERENCES open_questions (poc_id, id) ON DELETE CASCADE,
    -- Attached to one thing, or to the engagement generally -- never to two.
    ADD CONSTRAINT comments_one_parent
        CHECK (requirement_id IS NULL OR question_id IS NULL);

CREATE INDEX comments_question_idx ON comments (question_id, created_at);

ALTER TABLE evidence ADD COLUMN question_id uuid,
    ADD CONSTRAINT evidence_question_fk
        FOREIGN KEY (poc_id, question_id) REFERENCES open_questions (poc_id, id) ON DELETE CASCADE;

-- The two-parent check from migration 00010 becomes a three-parent check.
ALTER TABLE evidence DROP CONSTRAINT IF EXISTS evidence_check;
ALTER TABLE evidence ADD CONSTRAINT evidence_one_parent CHECK (
    (requirement_id IS NOT NULL)::int
  + (meeting_id     IS NOT NULL)::int
  + (question_id    IS NOT NULL)::int <= 1);

CREATE INDEX evidence_question_idx ON evidence (question_id);

ALTER TABLE catalog_entries DROP CONSTRAINT IF EXISTS catalog_entries_kind_check;
ALTER TABLE catalog_entries ADD CONSTRAINT catalog_entries_kind_check
    CHECK (kind IN ('requirement', 'use_case', 'question'));

-- +goose Down
ALTER TABLE catalog_entries DROP CONSTRAINT IF EXISTS catalog_entries_kind_check;
DELETE FROM catalog_entries WHERE kind = 'question';
ALTER TABLE catalog_entries ADD CONSTRAINT catalog_entries_kind_check
    CHECK (kind IN ('requirement', 'use_case'));

DROP INDEX IF EXISTS evidence_question_idx;
ALTER TABLE evidence DROP CONSTRAINT IF EXISTS evidence_one_parent;
ALTER TABLE evidence DROP COLUMN IF EXISTS question_id;
ALTER TABLE evidence ADD CONSTRAINT evidence_check
    CHECK (requirement_id IS NULL OR meeting_id IS NULL);

DROP INDEX IF EXISTS comments_question_idx;
ALTER TABLE comments DROP CONSTRAINT IF EXISTS comments_one_parent;
ALTER TABLE comments DROP COLUMN IF EXISTS question_id;
