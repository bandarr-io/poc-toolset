# Constraints

Rules that must hold regardless of what is being built. If a change requires breaking
one of these, that is a plan-level decision — raise it, don't work around it.

The original planning document that held the rationale was never committed and no
longer exists. This file is what survives of it, and it is what gets enforced.

## Portability rules

Hosting posture: **development runs on a self-hosted Raspberry Pi behind Tailscale.**
If the tool gets adopted, it moves to an Elastic-provided environment. That move is the
pivot these five rules exist to protect -- follow them and it stays a config change
rather than a migration.

The original consequence was that no real customer engagement data lives on the
development box. That was overridden by an accepted risk on 2026-08-23: real Leidos
engagement data lives there, on the basis that the box is reachable only over
Tailscale, backups run nightly with an off-site pull, and the data is POC-stage.
Revisit at the Elastic-hosted move. Any new customer's data on the box is a fresh
decision, not covered by that acceptance.

1. **All configuration comes from environment variables.** No hardcoded hosts, ports,
   paths, credentials, or URLs. No config values that differ between local and deployed
   living anywhere but the environment.

2. **The database is reached through a single `DATABASE_URL` connection string.** Not
   discrete host/port/user/password settings. Every managed Postgres provider hands you
   exactly this one string.

3. **Listen on `$PORT`.** Default to a sane local value when it is unset. Never assume a
   fixed port.

4. **Log to stdout.** Never to a file, never to a path that has to exist. Platforms
   collect stdout; they do not read your log files.

5. **Never write to the local filesystem expecting it to persist.** No uploads to disk,
   no generated files kept between requests, no SQLite, no caches on disk that matter.
   A container that writes files it expects to find later is pinned to a VM forever.

   This is the rule most likely to be broken by accident. Evidence attachments go
   through `internal/blob` (S3 API; MinIO container today, any S3-compatible service
   after a hosting move) -- never the app container's disk. Generated report PDFs are
   archived in Postgres and streamed, never saved locally and served back.

## Locked architectural decisions

Settled during planning. Changing any of these is a re-plan, not a refactor.

- **Stack:** Go API serving a compiled-in React SPA, managed Postgres, one container.
  No sidecars, no queue, no cache tier.
- **Tenancy:** single shared instance. Every query is scoped by `poc_id` through
  `poc_membership`. Row-level scoping exists from the first migration.
- **Auth:** the allowlist is the authorization gate -- an admin adds an email, and
  only allowlisted addresses get in, by either door. Doors: local accounts with
  Argon2, and (user-directed reversal of the original no-SSO line) Google Workspace
  sign-in for staff. SSO authenticates; it never bypasses the allowlist.
- **Roles:** exactly four global roles: `elastic_admin`, `elastic_operator`,
  `elastic_viewer` (read-only staff), `customer_user`. Per-engagement membership
  roles sit on top of them; see Data handling.
- **No importer.** The app is where POCs are authored. There is no xlsx or CSV import
  path, and adding one is a non-goal.
- **Rollups are always computed.** No stored counts, no cached totals, ever. The
  spreadsheet this replaces kept its rollups by hand and they were already wrong.
- **Elastic-only notes are a distinct field** and never render for `customer_user`.

## Data handling

- Evidence attachments are the largest sensitivity surface in the product. They go
  through `internal/blob` (never local disk, per rule 5). Staff upload and delete;
  customers view only, enforced in the store. Images, video, PDF, text; 200MB cap.
- Access and mutation are logged to `AuditEvent`. "The customer confirmed requirement X
  on date Y" is the record the POC exists to produce.
- Delete-a-POC is real and complete, not a soft-delete flag: admin-only, typed
  confirmation on the Access tab, cascades every child row, and removes the
  evidence objects the SQL cascade cannot reach. The audit trail survives.
- Engagement membership is managed on the Access tab. The last Elastic member of
  an engagement cannot be removed; customers get membership from their invite only.
- Access has two layers and both are enforced in the store. The global role
  says what kind of account it is (`elastic_admin`, `elastic_operator`,
  `elastic_viewer`, `customer_user`); the membership role says what that person
  may do on one engagement (`owner`, `contributor`, `observer` for staff;
  `signatory`, `viewer` for customers). `canWrite` requires an authoring global
  role AND an editing membership; `canAdminister` (membership, lifecycle, logo,
  opportunity link) requires owner or global admin. Do not add a write path
  that checks only `IsElastic` -- that name now includes read-only staff.
- A customer role must never carry an editing membership, and a staff role must
  never carry `signatory`. `checkMembershipRole` is the single place that rule
  lives.
- The last owner of an engagement cannot be demoted, enforced inside the UPDATE
  so concurrent demotions cannot race past it -- the same shape as the
  last-admin guard.
- Sign-off is the customer's act alone: `SignReport` refuses Elastic roles, the
  row references one archived report of the same POC, and the table is
  insert-only -- no update or delete path exists in the store. Signing stays
  legal on a closed engagement; accepting the record is what follows a close.
- A closed or archived engagement is read-only, enforced in the store (`canEdit`,
  `requireActive` -> `ErrLocked`). The archived report must keep matching the data
  it was built from. Reopening lifts the lock. Deliberately still allowed on a
  closed engagement: status changes, membership, deletion, report archiving,
  cloning, and promotion to the catalog. Do not add content mutations that bypass
  `canEdit`.
- The Twenty CRM integration is read-mostly. Touchstone holds its own API key and
  writes only `technicalEvaluation.outcome` and `actualEndDate` on close, never
  overwriting a value Twenty already holds. Call transcripts pass through the
  copilot per request and are not stored; Twenty-sourced data is staff-only.

## Frontend

- Fully bundled. No CDN, no external fonts, no runtime npm, no external asset hosts.
