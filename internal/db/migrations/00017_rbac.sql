-- +goose Up
-- Granular access. Two additions:
--
-- 1. Membership carries a role. Staff members of an engagement are owners
--    (full control including membership and lifecycle), contributors (edit
--    the content), or observers (read-only). Customer members are signatories
--    (may formally accept the report) or viewers (read and comment only).
--
-- 2. A read-only staff role, elastic_viewer, for leadership: sees every
--    engagement and the cross-engagement Insights, edits nothing anywhere.
--
-- Existing rows keep today's behaviour exactly: every current staff member of
-- an engagement becomes an owner, every current customer a signatory. Nobody
-- loses a capability they had five minutes ago.
ALTER TABLE poc_memberships
    ADD COLUMN role text NOT NULL DEFAULT 'owner'
        CHECK (role IN ('owner', 'contributor', 'observer', 'signatory', 'viewer'));

UPDATE poc_memberships m
   SET role = 'signatory'
  FROM users u
 WHERE u.id = m.user_id AND u.role = 'customer_user';

ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check;
ALTER TABLE users ADD CONSTRAINT users_role_check
    CHECK (role IN ('elastic_admin', 'elastic_operator', 'elastic_viewer', 'customer_user'));

ALTER TABLE allowed_emails DROP CONSTRAINT IF EXISTS allowed_emails_role_check;
ALTER TABLE allowed_emails ADD CONSTRAINT allowed_emails_role_check
    CHECK (role IN ('elastic_admin', 'elastic_operator', 'elastic_viewer', 'customer_user'));

-- +goose Down
ALTER TABLE poc_memberships DROP COLUMN role;
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_role_check;
ALTER TABLE users ADD CONSTRAINT users_role_check
    CHECK (role IN ('elastic_admin', 'elastic_operator', 'customer_user'));
ALTER TABLE allowed_emails DROP CONSTRAINT IF EXISTS allowed_emails_role_check;
ALTER TABLE allowed_emails ADD CONSTRAINT allowed_emails_role_check
    CHECK (role IN ('elastic_admin', 'elastic_operator', 'customer_user'));
