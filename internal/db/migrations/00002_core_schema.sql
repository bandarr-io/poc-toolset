-- Step 2: identity, tenancy, and audit.
--
-- The content model (teams, sections, requirements, use cases, demos) lands in
-- step 3. This migration establishes who exists, which POCs they may see, and
-- the record of what they did.
--
-- Tenancy rule: every table that will ever hold engagement data carries poc_id.
-- Access is granted by poc_memberships. elastic_admin bypasses membership.

-- +goose Up

-- The deploy-path proof from step 1 has served its purpose.
DROP TABLE IF EXISTS deploy_proof;

CREATE TABLE users (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    email           text        NOT NULL,
    -- Argon2id, PHC string format: parameters travel with the hash so they can
    -- be raised later without invalidating existing passwords.
    password_hash   text,
    display_name    text        NOT NULL DEFAULT '',
    -- Who the user is. Access to specific POCs is separate (poc_memberships).
    role            text        NOT NULL CHECK (role IN ('elastic_admin', 'elastic_operator', 'customer_user')),
    status          text        NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    last_login_at   timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);

-- Case-insensitive uniqueness: nobody registers Dan@x and dan@x as two accounts.
CREATE UNIQUE INDEX users_email_lower_key ON users (lower(email));

-- Registration is closed. An admin adds an email here; only then can that person
-- create an account. Nothing else opens the door.
CREATE TABLE allowed_emails (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    email           text        NOT NULL,
    role            text        NOT NULL CHECK (role IN ('elastic_admin', 'elastic_operator', 'customer_user')),
    -- Required for customer_user (they belong to exactly one POC), null for Elastic staff.
    poc_id          uuid,
    invited_by      uuid        REFERENCES users (id) ON DELETE SET NULL,
    expires_at      timestamptz,
    consumed_at     timestamptz,
    consumed_by     uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at      timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX allowed_emails_open_invite_key
    ON allowed_emails (lower(email))
    WHERE consumed_at IS NULL;

CREATE TABLE pocs (
    id                  uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    customer_name       text        NOT NULL,
    slug                text        NOT NULL UNIQUE,
    status              text        NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'closed', 'archived')),
    -- The engagement's own definition of what decides pass/fail.
    universal_pass_fail text        NOT NULL DEFAULT '',
    started_on          date,
    closed_on           date,
    created_by          uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now()
);

-- The tenancy boundary. Membership is a pure access grant; what a user may DO is
-- decided by users.role. Keeping the role in one place avoids the two records
-- disagreeing about who someone is.
CREATE TABLE poc_memberships (
    poc_id      uuid        NOT NULL REFERENCES pocs (id)  ON DELETE CASCADE,
    user_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    added_by    uuid        REFERENCES users (id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (poc_id, user_id)
);

CREATE INDEX poc_memberships_user_idx ON poc_memberships (user_id);

-- Opaque server-side sessions. The cookie carries a random token; only its SHA-256
-- is stored, so a database leak does not hand over live sessions.
CREATE TABLE sessions (
    token_hash  bytea       PRIMARY KEY,
    user_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    expires_at  timestamptz NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    user_agent  text        NOT NULL DEFAULT '',
    ip          inet
);

CREATE INDEX sessions_user_idx    ON sessions (user_id);
CREATE INDEX sessions_expires_idx ON sessions (expires_at);

-- Not only governance: "the customer confirmed requirement X on date Y" is the
-- defensible record the POC exists to produce.
CREATE TABLE audit_events (
    id           bigserial   PRIMARY KEY,
    occurred_at  timestamptz NOT NULL DEFAULT now(),
    actor_id     uuid        REFERENCES users (id) ON DELETE SET NULL,
    actor_email  text        NOT NULL DEFAULT '',
    poc_id       uuid        REFERENCES pocs (id) ON DELETE SET NULL,
    action       text        NOT NULL,
    entity_type  text        NOT NULL DEFAULT '',
    entity_id    text        NOT NULL DEFAULT '',
    detail       jsonb       NOT NULL DEFAULT '{}'::jsonb,
    ip           inet
);

CREATE INDEX audit_events_poc_idx    ON audit_events (poc_id, occurred_at DESC);
CREATE INDEX audit_events_actor_idx  ON audit_events (actor_id, occurred_at DESC);

-- +goose Down
DROP TABLE IF EXISTS audit_events;
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS poc_memberships;
DROP TABLE IF EXISTS pocs;
DROP TABLE IF EXISTS allowed_emails;
DROP TABLE IF EXISTS users;

CREATE TABLE deploy_proof (
    id       bigserial PRIMARY KEY,
    noted_at timestamptz NOT NULL DEFAULT now(),
    note     text        NOT NULL
);
