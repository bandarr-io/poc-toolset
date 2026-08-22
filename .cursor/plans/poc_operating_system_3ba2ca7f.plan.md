---
name: POC operating system
overview: A hosted multi-tenant web app for running Elastic POCs end to end. SAs author requirements, use cases, and demo scripts directly in the app; customers log in to confirm what was demonstrated; the engagement closes with a customer-facing PDF report. Go + Postgres in a container on Fly.io or Render, shared instance with POC-scoped access, allowlisted local accounts. No importer, no air-gap, no SQLite.
todos:
  - id: deploy-proof
    content: Prove the hosting path early with a trivial container - pick Fly.io or Render, deploy a hello-world Go service against a managed Postgres, confirm TLS, migrations, and the DATABASE_URL wiring. Roughly an hour. Then return to local development.
    status: completed
  - id: local-foundation
    content: Postgres schema with POC-scoped multi-tenancy from the first migration, allowlist-gated local accounts (Argon2), three roles, and the audit log - built and tested locally against Postgres in Docker. Nothing else starts until a POC-scoped query is proven to isolate correctly.
    status: completed
  - id: authoring
    content: In-app authoring — create a POC, define its teams, sections, requirements, use cases, and demo scripts. This replaces the spreadsheet entirely; there is no import path.
    status: completed
  - id: scorecard-customer
    content: Living scorecard with computed rollups and the fit / demonstrated / confirmed split; customer role limited to read, comment, and confirm.
    status: completed
  - id: run-poc
    content: Demo calendar tied to requirements, action items and blockers with owners, weekly sync view.
    status: completed
  - id: clone-catalog
    content: Clone-a-POC from any accessible engagement, plus an add-to-catalog action that promotes good requirements and demo scripts into a shared library.
    status: completed
  - id: report
    content: Customer-facing PDF at POC close — executive summary, universal pass/fail verdict, per-section scorecard, demo log, confirmations, open gaps.
    status: completed
isProject: false
---

# POC operating system

A shared product for Elastic SAs, not a deliverable for one engagement. Leidos is the
first POC entered into it, not the thing being built.

Enforceable rules extracted from this plan live in [CONSTRAINTS.md](../../CONSTRAINTS.md);
repo-level working agreements in [CLAUDE.md](../../CLAUDE.md). This document holds the
reasoning behind them.

## What changed from v1 of this plan

The v1 document was designed around data gravity: everything local, nothing hosted,
air-gapped transfer between machines. That premise is reversed. The consequences are
large enough that most of the original architecture is gone.

| Area | Was | Now | Why |
|---|---|---|---|
| Hosting | localhost-only container, `127.0.0.1` bind | Fly.io or Render, public hostname, managed TLS | It has to be reachable by SAs and customers in a browser |
| Store | SQLite in a mounted volume | Managed Postgres | Multiple SAs and customers writing concurrently; managed backups |
| Distribution | `docker save` image tar, no registry pull | `fly deploy` / git push | No air-gapped network in the picture |
| Runtime parity | Docker **and** rootless Podman, identical compose | One container image on one platform | Podman parity existed only for federal jump boxes |
| Tenancy | One deployment = one environment, explicitly not multi-tenant | Single shared instance, POC-scoped row-level access | "Elastic-wide tool" means many SAs and many customers in one database |
| Getting data in | xlsm importer producing "Template 0" | **No importer.** The app is where POCs get authored | An importer only pays off if SAs bring spreadsheets; the goal is that they stop |
| Egress | "No outbound network, always" | Normal hosted app | Constraint came from the air-gap premise |
| Export | Three policies, encrypted bundles, content hashes, customer approval gate | One customer-facing PDF report at POC close | That machinery moved data between air-gapped machines; there are no air-gapped machines |
| Security packaging | SBOM, checksums, image tar for customer security review | Not applicable | Nothing gets installed on customer infrastructure |

**Net effect:** the security and packaging workstream is deleted, the import workstream
is deleted, the export workstream shrinks to report generation, and a new multi-tenancy
workstream appears that the old plan explicitly ruled out.

## Architecture

```mermaid
flowchart LR
  SA["Elastic SA<br/>browser"]
  Cust["Customer engineer<br/>browser"]
  App["pocd container<br/>Go API + React SPA"]
  PG[("Managed Postgres<br/>automated backups")]
  PDF["Customer PDF<br/>generated at POC close"]

  SA -->|"allowlisted login"| App
  Cust -->|"allowlisted login"| App
  App --> PG
  App --> PDF
```

One service. Go process serving a compiled-in React SPA and a JSON API, talking to
managed Postgres. No sidecars, no queue, no cache tier. Deploys are a container push.

- **API:** Go (`pocd`)
- **UI:** React SPA, fully bundled — no CDN, no runtime npm
- **Store:** managed Postgres (Fly Postgres, Render Postgres, or Neon)
- **Deploy:** container image to Fly.io or Render; managed TLS; platform-managed backups
- **PDF:** server-side generation in Go

**Hosting: self-hosted for development, Elastic-provided if adopted.** Development runs
the container on a Raspberry Pi behind Tailscale -- always on, no cold starts, no storage
cap, no vendor account required. Commercial PaaS was evaluated and set aside: Render's
free Postgres is deleted after 30 days, Fly has no free tier and charges $38/month for
managed Postgres, and Tailscale's free plan is non-commercial anyway.

If the tool is adopted, it moves to an environment Elastic provides. That relocation is
the pivot the portability rules protect, so no real customer engagement data lives on the
development box in the meantime.

Vercel is ruled out permanently -- the backend is a long-running Go server, which is not
what Vercel's serverless model runs.

## Access model

Three roles. The v1 plan's `customer_approver` is gone — it existed solely to approve
export bundles, and there are no export bundles.

- **elastic_admin** — manages the email allowlist, sees and deletes any POC.
- **elastic_operator** — full edit on POCs they are a member of: requirements, demo
  scripts, demos, action items, report generation.
- **customer_user** — read the scorecard for their own POC, comment, confirm or reject
  requirements. Cannot edit fit, descriptions, or demo scripts. Never sees Elastic-only notes.

**Authentication:** local accounts only. An admin adds an email to the allowlist; that
person can then set a password; anyone not on the list cannot register. Argon2 hashing,
rate-limited login, lockout on repeated failure.

SSO was considered and deliberately left off both v1 and the roadmap. The cost is that
offboarding an Elastic employee is a manual allowlist removal — worth revisiting if the
user count grows past a couple of dozen.

**Scoping:** every query is filtered by `poc_id` through `poc_membership`. A customer
user resolves to exactly one POC. This is designed in from the first migration because
retrofitting row-level scoping after real engagements hold data is the expensive version.

## Data model

Derived from the Leidos workbook's structure, then corrected for what a spreadsheet
could not express.

- `User`, `AllowedEmail` — allowlist gates account creation; tracks who invited and when.
- `Poc` — customer, dates, status, and its own definition of the universal pass/fail bar.
- `PocMembership` — user × POC × role. The tenancy boundary.
- `Team` — **per POC.** Leidos has six (SA, IT, NE, NO, CS, CO); the next customer will
  have different ones. Team codes cannot be global constants.
- `UseCase` — the narrative sections, with Elastic feature alignment and a worked demo example.
- `Section` → `Requirement` — the capability groups and their rows.
- `RequirementStatus` — splits what the workbook overloaded into one `Meet` column:
  - `fit` — Elastic meets the requirement
  - `demonstrable` / `demonstrated_on` — planned, then actually shown, with a date
  - `reviewed_internal` — the Elastic team has reviewed it
  - `customer_confirmation` — pending / confirmed / rejected, with who and when
  - `priority`, `assigned_teams`, `is_universal`
- `DemoEvent`, `ActionItem` — scheduled demos tied to requirements; blockers with owners
  split between Elastic and customer.
- `Comment` — customer-visible thread on a requirement or demo.
- `CatalogEntry` — a requirement or demo script promoted out of an engagement for reuse.
- `AuditEvent` — who changed what, when. This is not only governance: "the customer
  confirmed requirement X on date Y" is the defensible record the POC exists to produce.
- `Report` — a generated PDF, its parameters, and when it was produced.

**Rollups are always queries.** The original workbook maintained them by hand and was
already wrong — only the percentage cells held formulas, rows 3 through 9 were pasted
constants, and the stated review counts did not match the filled-in rows. No count in
this app is ever stored.

**The other bug worth designing against:** one Leidos requirement was marked `Meet = Y`
with an empty description, and the demonstrable / date / reviewed columns were empty
across all 48 rows. `fit` means "Elastic can do this." It has never meant "we showed it
to the customer, and they agreed." Keeping those three states distinct is the single
most useful thing this app does that the spreadsheet could not.

## v1 feature bar

**Author**
- Create a POC; define its teams, sections, requirements, use cases, and demo scripts in-app.
- Set priority, assigned teams, and the universal pass/fail flag per requirement.

**Living scorecard**
- Computed rollups per section and overall — the Overall Metrics sheet, but correct.
- Filters by team, priority, and confirmation state.
- Customer view: same numbers, no Elastic-only notes, comment and confirm only.

**Run the POC**
- Demo calendar tied to requirements.
- Action items and blockers with owners.
- Weekly sync view: open, due, unconfirmed.

**Reuse**
- Clone any accessible POC — requirements and demo scripts copied, status cleared.
- **Add to catalog** on a requirement or demo script, promoting it for reuse.
  Browsing and consuming the catalog is on the roadmap; capturing into it is in v1,
  so the library starts accumulating from the first engagement instead of starting
  empty on the day it ships.

**Close**
- Customer-facing PDF.

## The report

Generated at POC close, handed to the customer:

1. Executive summary
2. Universal pass/fail verdict — the small set of requirements that decide the outcome
3. Per-section scorecard with computed rollups
4. Demo log: what was shown, on what date, to which team
5. Customer confirmations, with names and dates
6. Open items and gaps, stated plainly

Server-side PDF generation in Go is serviceable but not pleasant. Budget real time for
layout, and expect the first version to look worse than a browser print stylesheet would.

## Roadmap (post-v1)

- **Management / cross-POC visibility** — portfolio view across engagements: which POCs
  are running, stage and health, where they are blocked and on whom, outcome and win/loss
  patterns. Flagged as important; deliberately not in v1.
- **Evidence attachments** — screenshots and files on demos and requirements. Deferred
  because it is the largest data-sensitivity surface in the product.
- **Notifications / weekly digest** — email nudges for unconfirmed requirements, demos
  due, and stale action items. Requires outbound email (SES or Resend).
- **Catalog browse and consume** — the reading half of the library, once there is enough
  promoted content to be worth curating.

## Non-goals

Listed explicitly so they do not creep back in:

- Any spreadsheet importer, xlsx or CSV.
- SQLite, local-only deployment, air-gapped install, Podman parity, image tarballs, SBOM.
- Export policies, encrypted bundles, content hashes, export approval workflow.
- Elasticsearch or Kibana as the store or the UI. This tracker is not the search cluster.
- SSO, until the allowlist becomes painful.
- Per-engagement separate deployments.

## Data governance commitments

You are handling the InfoSec conversation. The build keeps the data model defensible so
that review has answers:

- Elastic-only notes are a distinct field and never render for `customer_user`.
- Evidence file upload is absent in v1, so no customer artifacts are stored at all.
- Access and mutation are logged.
- Delete-a-POC is real and complete, not a soft-delete flag.
- Data inventory stays documentable: what fields exist, what sensitivity, what retention.

## Open questions

Not blockers — decide while building.

- Are customer comments visible to all customer users on that POC, or only to Elastic
  plus the author?
- Can a customer user retract a confirmation after giving it, or does that need an
  Elastic operator?
- Does the report get published to the customer inside the app, or handed over out of band?
- Retention: how long do closed POCs stay in the database?

## Build order

1. **Prove the deploy path.** Pick Fly or Render, push a hello-world Go container against
   a managed Postgres, confirm TLS terminates, a migration runs, and `DATABASE_URL` wiring
   works. About an hour. Do this *first and separately* - TLS, managed-database migrations,
   session cookies on a real domain, and cold starts all fail in ways localhost never
   shows you, and you want the first real deploy to be boring. Then go back to local
   development for as long as it takes.

2. **Local foundation: schema, tenancy, auth.** Postgres migrations with `poc_id` scoping
   from the first one, allowlist and Argon2 accounts, three roles, audit log - all built
   and tested locally against Postgres in Docker. Nothing else starts until a POC-scoped
   query is proven to isolate correctly. Deployment is not a gate on this step; the
   portability rules in `CONSTRAINTS.md` are what keep it deployable.
3. **Authoring.** Everything needed to enter a POC by hand. Validated by entering the
   Leidos POC through the real UI — 48 requirements, 8 sections, 6 use cases, 6 teams.
   That exercise is the acceptance test for this step; if it is tedious for you it will
   be intolerable for everyone else.
4. **Scorecard.** Computed rollups, the fit / demonstrated / confirmed split, filters,
   and the customer view with comment and confirm.
5. **Run the POC.** Demos, action items, weekly sync view.
6. **Clone and add-to-catalog.**
7. **Report PDF.**
