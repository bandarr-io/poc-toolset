-- Step 3: the content model. Teams, sections, requirements, and use cases.
--
-- Two things the spreadsheet could not express are structural here:
--
--   1. fit, demonstrated, and customer_confirmation are separate columns. In the
--      workbook a single "Meet" column carried all three meanings, and one row was
--      marked Meet=Y with no description while the demonstrable, date, and reviewed
--      columns were empty across all 48 rows. "Elastic can do this" is not "we
--      showed it" and is not "the customer agreed".
--
--   2. Teams belong to a POC. Leidos has six (SA, IT, NE, NO, CS, CO); the next
--      customer will have different ones, so they cannot be global constants.
--
-- Every table carries poc_id, and the join table uses composite foreign keys so a
-- requirement can never be linked to another engagement's team.

-- +goose Up

-- Keeps updated_at honest without every caller remembering to set it.
-- StatementBegin/End: goose splits on semicolons, which would cut this function
-- body in half without these markers.
-- +goose StatementBegin
CREATE FUNCTION set_updated_at() RETURNS trigger AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- Needed as the target of the composite foreign keys below.
ALTER TABLE pocs ADD CONSTRAINT pocs_id_poc_key UNIQUE (id);

CREATE TABLE teams (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    poc_id        uuid        NOT NULL REFERENCES pocs (id) ON DELETE CASCADE,
    code          text        NOT NULL,
    name          text        NOT NULL,
    primary_focus text        NOT NULL DEFAULT '',
    position      integer     NOT NULL DEFAULT 0,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (poc_id, id)
);

CREATE UNIQUE INDEX teams_poc_code_key ON teams (poc_id, lower(code));
CREATE INDEX teams_poc_idx ON teams (poc_id, position);

CREATE TABLE sections (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    poc_id     uuid        NOT NULL REFERENCES pocs (id) ON DELETE CASCADE,
    name       text        NOT NULL,
    position   integer     NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (poc_id, id)
);

CREATE UNIQUE INDEX sections_poc_name_key ON sections (poc_id, lower(name));
CREATE INDEX sections_poc_idx ON sections (poc_id, position);

CREATE TABLE requirements (
    id          uuid    PRIMARY KEY DEFAULT gen_random_uuid(),
    poc_id      uuid    NOT NULL REFERENCES pocs (id) ON DELETE CASCADE,
    section_id  uuid    NOT NULL,
    capability  text    NOT NULL,
    description text    NOT NULL DEFAULT '',

    -- Never rendered for a customer_user. Kept in its own column so that rule is
    -- enforceable rather than a matter of remembering which prose is internal.
    elastic_only_notes text NOT NULL DEFAULT '',

    -- Can Elastic do this?
    fit text NOT NULL DEFAULT 'unknown'
        CHECK (fit IN ('unknown', 'meets', 'partial', 'no')),

    -- Will we show it, how, and did we?
    demonstrable text NOT NULL DEFAULT 'unknown'
        CHECK (demonstrable IN ('unknown', 'yes', 'no')),
    demo_plan       text NOT NULL DEFAULT '',
    demonstrated_on date,

    -- Has the Elastic team reviewed this row?
    reviewed_internal boolean NOT NULL DEFAULT false,

    -- Did the customer agree?
    customer_confirmation text NOT NULL DEFAULT 'pending'
        CHECK (customer_confirmation IN ('pending', 'confirmed', 'rejected')),
    confirmed_by uuid REFERENCES users (id) ON DELETE SET NULL,
    confirmed_at timestamptz,

    priority text NOT NULL DEFAULT 'unset'
        CHECK (priority IN ('unset', 'low', 'medium', 'medium_high', 'high', 'very_high', 'critical')),

    -- One of the few requirements that decide the engagement's outcome.
    is_universal boolean NOT NULL DEFAULT false,

    position   integer     NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),

    UNIQUE (poc_id, id),
    -- A requirement cannot belong to another engagement's section.
    FOREIGN KEY (poc_id, section_id) REFERENCES sections (poc_id, id) ON DELETE CASCADE
);

CREATE INDEX requirements_poc_idx     ON requirements (poc_id);
CREATE INDEX requirements_section_idx ON requirements (poc_id, section_id, position);

-- Composite foreign keys make cross-engagement contamination structurally
-- impossible rather than something the application has to remember.
CREATE TABLE requirement_teams (
    poc_id         uuid NOT NULL,
    requirement_id uuid NOT NULL,
    team_id        uuid NOT NULL,
    PRIMARY KEY (requirement_id, team_id),
    FOREIGN KEY (poc_id, requirement_id) REFERENCES requirements (poc_id, id) ON DELETE CASCADE,
    FOREIGN KEY (poc_id, team_id)        REFERENCES teams (poc_id, id)        ON DELETE CASCADE
);

CREATE INDEX requirement_teams_team_idx ON requirement_teams (team_id);

CREATE TABLE use_cases (
    id                        uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    poc_id                    uuid        NOT NULL REFERENCES pocs (id) ON DELETE CASCADE,
    ref                       text        NOT NULL DEFAULT '',
    name                      text        NOT NULL,
    elastic_feature_alignment text        NOT NULL DEFAULT '',
    poc_example               text        NOT NULL DEFAULT '',
    additional_notes          text        NOT NULL DEFAULT '',
    position                  integer     NOT NULL DEFAULT 0,
    created_at                timestamptz NOT NULL DEFAULT now(),
    updated_at                timestamptz NOT NULL DEFAULT now(),
    UNIQUE (poc_id, id)
);

CREATE INDEX use_cases_poc_idx ON use_cases (poc_id, position);

CREATE TRIGGER teams_updated_at        BEFORE UPDATE ON teams        FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER sections_updated_at     BEFORE UPDATE ON sections     FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER requirements_updated_at BEFORE UPDATE ON requirements FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER use_cases_updated_at    BEFORE UPDATE ON use_cases    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER pocs_updated_at         BEFORE UPDATE ON pocs         FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER users_updated_at        BEFORE UPDATE ON users        FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE IF EXISTS requirement_teams;
DROP TABLE IF EXISTS requirements;
DROP TABLE IF EXISTS use_cases;
DROP TABLE IF EXISTS sections;
DROP TABLE IF EXISTS teams;
DROP TRIGGER IF EXISTS pocs_updated_at  ON pocs;
DROP TRIGGER IF EXISTS users_updated_at ON users;
ALTER TABLE pocs DROP CONSTRAINT IF EXISTS pocs_id_poc_key;
DROP FUNCTION IF EXISTS set_updated_at();
