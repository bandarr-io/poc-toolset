# Touchstone

*A touchstone: the stone assayers used to test precious metals — the agreed
criterion by which something is judged.*

Touchstone runs Elastic proof-of-concept engagements end to end: SAs
author the requirements and demo plan, customers sign in to watch the scorecard
and confirm what was demonstrated, and the engagement closes with an archived
customer-facing PDF.

Built to replace the POC spreadsheet, whose failure modes it exists to prevent:

- **Rollups are always computed.** The workbook this replaces maintained its
  totals by hand, and they were already wrong.
- **Three states, never conflated.** *Elastic can do this* (`fit`), *we showed
  it* (`demonstrated_on`), and *the customer agreed* (`customer_confirmation`)
  are separate columns everywhere -- schema, UI, report.
- **The customer is a participant.** Confirmations are attributed and
  timestamped by the customer's own account. That record is the product.

## Feature tour

| Area | What it does |
|---|---|
| Scorecard | Computed totals, pass/fail verdict from the "decides outcome" requirements, per-section/team/priority breakdowns, PDF download and immutable report archive |
| Requirements | Data-entry grid with filters; per-row discussion threads; Elastic-only notes the customer can never receive |
| Sync | Worry-ordered weekly view (blocked → overdue → awaiting confirmation), copy-as-markdown digest, staff-only activity feed |
| Run | Demo schedule tied to the requirements each demo covers -- delivering stamps them demonstrated; action items with owner side |
| Timeline | Gantt (drag to reschedule) and month calendar over the same dates |
| Library | Requirements and use cases promoted from past engagements; insert into any engagement; never carries customer-specific content |
| Clone | New engagement from an old one: product facts travel, engagement facts and internal notes never do |
| Admin | Allowlist invites, user enable/disable, one-time password-reset links |

## Architecture

Go API (`pocd`) serving a compiled-in React SPA, backed by Postgres, shipped as
one container. No sidecars. The frontend is plain React -- no component
library -- with all assets (fonts included) bundled.

- **Tenancy**: single shared instance; every query is scoped by `poc_id`
  through `poc_memberships`. One visibility predicate, defined once.
- **Roles**: `elastic_admin`, `elastic_operator`, `customer_user`. Customers
  read, comment, and confirm; they never edit content and never see
  Elastic-only notes (excluded structurally, not filtered).
- **Auth**: allowlist-gated local accounts, Argon2id, opaque server-side
  sessions (only token hashes stored).
- **Audit**: every mutation logged. "The customer confirmed X on date Y" is
  the defensible record the engagement exists to produce.

Read `CONSTRAINTS.md` before changing anything -- it holds the portability
rules (config from env, one `DATABASE_URL`, `$PORT`, stdout logs, no persistent
local filesystem) that keep the deploy target swappable, plus the locked
architectural decisions. `CLAUDE.md` carries the working agreements and build
history; `.cursor/plans/` holds the full plan and its reasoning.

## Using the tool

The in-app **Guide** (last item in the navigation rail) is the user manual: the
three states of a requirement, Key Reqs vs. priority, the engagement lifecycle,
and who sees what. It renders per role, so customers get their own version.
This README stays developer-facing.

## Development

Requires Go 1.27+, Node 20+, and Docker (for local Postgres).

```bash
make web        # build the React app (required before first run)
make dev        # start Postgres in Docker, run the server on :8080
make test       # full suite (creates a pocd_test database)
make web-dev    # optional: Vite dev server with hot reload, /api proxied
```

Set `BOOTSTRAP_ADMIN_EMAIL=you@example.com` for the first run: that address is
allowlisted as an admin while the database has no users, and registering it
claims the account. Everything else is invited from `/#/admin`.

| Env var | Default | Purpose |
|---|---|---|
| `DATABASE_URL` | *(required)* | Postgres connection string |
| `PORT` | `8080` | Listen port |
| `APP_ENV` | `local` | Label in logs |
| `SESSION_COOKIE_SECURE` | `true` | Set `false` only for plain-HTTP development |
| `TRUST_PROXY` | `false` | Trust `X-Forwarded-*` (only behind a proxy that overwrites them) |
| `SESSION_TTL` | `168h` | Login lifetime |
| `BOOTSTRAP_ADMIN_EMAIL` | *(unset)* | First-run admin allowlist entry |

Migrations are embedded in the binary and run at startup; there is no separate
migrate step.

## Deployment

The current development deployment is a Raspberry Pi behind Tailscale -- see
`deploy/pi/` (compose file, nightly backup script, README). The app is a plain
container honouring the portability rules, so moving it to any host with
Postgres is a config change: build the image, point `DATABASE_URL` at the
database, done. No real customer engagement data belongs on the development box.

## Status

All seven steps of the v1 build order are complete, plus a hardening pass
(admin, backups, portfolio, report archive, activity, digest). Remaining
roadmap: automated digest email (needs an email provider account), evidence
attachments (needs a blob-storage decision), catalog curation, and the move to
Elastic-provided hosting when adoption calls for it.
