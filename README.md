# Touchstone

*A touchstone: the stone assayers used to test precious metals — the agreed
criterion by which something is judged.*

Touchstone runs Elastic proof-of-concept engagements end to end: SAs author the
requirements and demo plan, customers sign in to watch the scorecard and confirm
what was demonstrated, and the engagement closes with an archived, formally
accepted, customer-facing PDF.

Built to replace the POC spreadsheet, whose failure modes it exists to prevent:

- **Rollups are always computed.** The workbook this replaces maintained its
  totals by hand, and they were already wrong.
- **Three states, never conflated.** *Elastic can do this* (`fit`), *we showed
  it* (`demonstrated_on`), and *the customer agreed* (`customer_confirmation`)
  are separate columns everywhere — schema, UI, report.
- **The customer is a participant.** Confirmations are attributed and
  timestamped by the customer's own account, and the final report is accepted by
  their typed signature against a specific checksummed document. That record is
  the product.

**[Walk through the app →](docs/walkthrough.md)** — every screen explained, with
screenshots from the fictional demo engagement.

## Feature tour

The engagement navigation reads as the lifecycle — **Build** the content, **Run**
the engagement, **Prove** the outcome.

| Area | What it does |
|---|---|
| **Requirements** | The authoring grid: fit / demonstrated / confirmed kept apart, Key Reqs, priorities, teams, filters. Sections are managed inline (rename, reorder, delete). Each row expands to prose, evidence, discussion, and a field-level change history. |
| **✨ Draft from document** | Paste an RFP section or upload the file — PDF, Excel, Word, CSV — and the copilot proposes sections, requirements, and use cases. Nothing lands until the SA accepts each row. |
| **Use cases** | End-to-end stories with hierarchical refs (1.0 → 1.1 → 1.1.1), linked to the requirements they exercise; the report prints the link count and how many are confirmed. |
| **Schedule** | One tab, four views of the same dates: Agenda, Gantt (drag to reschedule), Calendar, and Manage. Click any demo or action to edit it in place. Milestones, a target close date, and slip drawn when work projects past it. Delivering a demo stamps its requirements demonstrated. |
| **Sync** | Worry-ordered weekly view (blocked → overdue → awaiting confirmation), copy-as-markdown digest, staff activity feed, and an AI risk brief written from the live data. |
| **Scorecard** | Computed totals, a pass/fail verdict from the Key Reqs alone, per-section/team/priority breakdowns, both PDFs, and the guided closing flow: issue the final report, customer formally accepts it. |
| **Present** | A full-screen, brand-styled readout for QBRs that updates live as confirmations land in the room. |
| **Templates** | Shared engagement shapes visible to all staff: start a customer engagement from one, or save a good engagement as one. Templates are ordinary engagements carrying a flag, so they are authored with the same UI — the current deployment carries SIEM, Observability, and Enterprise Search starters, created in-app rather than seeded by code. |
| **Library** | Requirements and use cases promoted from past engagements, insertable anywhere; never carries customer-specific content. |
| **Insights** | Cross-engagement analytics: the fit → demonstrated → confirmed funnel, confirm rates by capability area, recurring asks, the follow-up queue of demonstrated-but-unconfirmed work, and closed-engagement outcomes. |
| **Access / Admin** | Membership, customer logo, Salesforce opportunity link, engagement deletion; allowlist invites, role and status changes, one-time password-reset links, and the global audit view. |

Everything works on a phone: below tablet width the rail becomes a bottom tab
bar, tables become cards, and detail opens full-screen — so a customer can
confirm a requirement from the room while the demo is still on screen.

## Architecture

Go API (`pocd`) serving a compiled-in React SPA, backed by Postgres, shipped as
one container. No sidecars. The frontend is plain React — no component library —
with all assets (fonts included) bundled.

- **Tenancy**: single shared instance; every query is scoped by `poc_id` through
  `poc_memberships`. One visibility predicate, defined once. Out-of-scope reads
  return "not found", never "not allowed".
- **Roles**: `elastic_admin`, `elastic_operator`, `customer_user`. Customers
  read, comment, confirm, and sign off; they never edit content and never see
  Elastic-only notes (excluded structurally, not filtered).
- **Auth**: allowlist-gated local accounts, Argon2id, opaque server-side sessions
  (only token hashes stored), rate-limited login and reset. Optional Google
  Workspace SSO authenticates; the allowlist still authorizes.
- **The record is immutable where it matters**: archived reports and sign-offs
  are insert-only, the audit log survives the deletion of what it recorded, and
  closed engagements are read-only (`ErrLocked` → HTTP 409) except for the acts
  that legitimately follow a close.
- **Evidence** goes to any S3-compatible store (MinIO in the current deployment)
  through a narrow seam with an in-memory double for tests.
- **The AI copilot is optional.** With `BEDROCK_MODEL_ID` unset the feature does
  not exist: no endpoints answer, no UI appears.
- **Browser hardening**: strict same-origin CSP, frame-ancestors none, HSTS when
  cookies are secure. Each web build stamps an id the server announces, so a tab
  left open across a deploy reloads itself instead of running stale code.

Read `CONSTRAINTS.md` before changing anything — it holds the portability rules
(config from env, one `DATABASE_URL`, `$PORT`, stdout logs, no persistent local
filesystem) that keep the deploy target swappable, plus the locked architectural
decisions. `CLAUDE.md` carries the working agreements and build history.

## Using the tool

The in-app **Guide** is the short manual for people already inside the app: the
three states of a requirement, Key Reqs vs. priority, the lifecycle, and who
sees what. It is staff-only.

`docs/walkthrough.md` is the longer illustrated tour — what every screen is for
and how to use it. This README stays developer-facing.

## Development

Requires Go 1.27+, Node 24+, and Docker (for local Postgres).

```bash
make web        # build the React app (required before first run)
make dev        # start Postgres in Docker, run the server on :8080
make test       # full suite (creates a pocd_test database)
make web-dev    # optional: Vite dev server with hot reload, /api proxied
make deploy-pi  # rsync + rebuild on the deployment box
```

Set `BOOTSTRAP_ADMIN_EMAIL=you@example.com` for the first run: that address is
allowlisted as an admin while the database has no users, and registering it
claims the account. Everyone else is invited from `/#/admin`.

Add `?narrow` to any URL to force the phone layouts on a desktop — useful for
working on them, and for demoing the mobile experience on a projector.

| Env var | Default | Purpose |
|---|---|---|
| `DATABASE_URL` | *(required)* | Postgres connection string |
| `PORT` | `8080` | Listen port |
| `APP_ENV` | `local` | Label in logs |
| `SESSION_COOKIE_SECURE` | `true` | Set `false` only for plain-HTTP development |
| `TRUST_PROXY` | `false` | Trust `X-Forwarded-*` (only behind a proxy that overwrites them) |
| `SESSION_TTL` | `168h` | Login lifetime |
| `BOOTSTRAP_ADMIN_EMAIL` | *(unset)* | First-run admin allowlist entry |
| `BLOB_ENDPOINT` | *(unset)* | S3-compatible endpoint for evidence; unset disables uploads |
| `BLOB_ACCESS_KEY` / `BLOB_SECRET_KEY` | *(unset)* | Object-store credentials |
| `BLOB_BUCKET` | `evidence` | Bucket name |
| `BLOB_USE_SSL` | `false` | TLS to the object store |
| `BEDROCK_MODEL_ID` | *(unset)* | Enables the AI copilot, e.g. `us.anthropic.claude-sonnet-5`; AWS credentials come from the standard chain |
| `SMTP_HOST` | *(unset)* | Enables outbound email; unset means messages are logged, not sent |
| `SMTP_PORT` | `587` | STARTTLS submission port |
| `SMTP_USERNAME` / `SMTP_PASSWORD` | *(unset)* | SMTP auth (a Gmail/Workspace app password works) |
| `SMTP_FROM` | *(unset)* | Visible From address; required alongside the host |
| `SMTP_FROM_NAME` | `Touchstone` | Display name on outbound mail |
| `GOOGLE_CLIENT_ID` / `GOOGLE_CLIENT_SECRET` | *(unset)* | Enables Google Workspace sign-in |
| `PUBLIC_URL` | *(unset)* | External base URL, required for SSO callbacks |

Migrations are embedded in the binary and run at startup; there is no separate
migrate step.

## Testing

`make test` runs the whole suite serially (`-p 1`: the store and route suites
share a database). Database tests skip when `TEST_DATABASE_URL` is unset, so
`go test ./...` still works without Postgres. GitHub Actions runs the same suite
plus the frontend typecheck and `gofmt` on every push.

`TestPOCScoping` is the acceptance test for tenancy — if it fails, tenancy is
broken, whatever else passes. Alongside it: a route-level authorization matrix,
the closed-engagement lock, template visibility, sign-off authorization, the
copilot's structural exclusion of internal notes, and the report's inability to
carry them.

## Deployment

The app is a plain container honouring the portability rules, so moving it to any
host with Postgres is a config change: build the image, point `DATABASE_URL` at
the database, done.

The current deployment is a Raspberry Pi behind Tailscale — see `deploy/pi/` for
the compose file, the nightly `pg_dump` and evidence mirror, the off-site pull to
a second machine, and the liveness check. Restores are drilled, not assumed.

## Status and roadmap

The v1 build order is complete, along with an enterprise pass (templates,
Salesforce link, cross-engagement insights, formal sign-off), a security and ops
pass (closed-engagement lock, security headers, CI, off-site backups, liveness
alerts, client crash reporting), the AI copilot, and a phone-first UI.

Not built yet, in rough priority order:

- **Slack**: an ambient channel pulse when requirements are confirmed or work
  goes blocked.
- **Deeper Salesforce integration**: today the opportunity is a link; pushing
  technical-validation status back to the opp is the natural next step.
- **SAML and read-only API tokens**, if adoption reaches customer IdPs and
  external reporting.
