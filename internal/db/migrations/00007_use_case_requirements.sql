-- A use case is the story; requirements are the score. This link is what lets
-- the report say "this use case exercised these six requirements, five of which
-- are confirmed" instead of leaving the reader to correlate them by hand.
--
-- Composite foreign keys, as everywhere: a use case cannot claim another
-- engagement's requirement.

-- +goose Up
CREATE TABLE use_case_requirements (
    poc_id         uuid NOT NULL,
    use_case_id    uuid NOT NULL,
    requirement_id uuid NOT NULL,
    PRIMARY KEY (use_case_id, requirement_id),
    FOREIGN KEY (poc_id, use_case_id)    REFERENCES use_cases (poc_id, id)    ON DELETE CASCADE,
    FOREIGN KEY (poc_id, requirement_id) REFERENCES requirements (poc_id, id) ON DELETE CASCADE
);

CREATE INDEX use_case_requirements_req_idx ON use_case_requirements (requirement_id);

-- +goose Down
DROP TABLE IF EXISTS use_case_requirements;
