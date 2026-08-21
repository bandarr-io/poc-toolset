# poc-toolset

A hosted multi-tenant web app for running Elastic POCs end to end. SAs author
requirements and demo scripts in the app, customers log in to confirm what was
demonstrated, and the engagement closes with a customer-facing PDF.

Built as an ongoing product for Elastic SAs — not a deliverable for any single
engagement.

## Read these first

- **`CONSTRAINTS.md`** — rules that must hold. Read before writing code, and before
  any change touching config, storage, the filesystem, or deployment. Breaking one is
  a plan-level decision, not a judgment call.
- **`.cursor/plans/poc_operating_system_3ba2ca7f.plan.md`** — what is being built, why,
  the data model, the build order, and the explicit non-goals.

## Stack

Go API (`pocd`) serving a compiled-in React SPA, backed by managed Postgres, shipped as
one container. Hosting target is deliberately undecided — develop locally, choose Fly.io
or Render later. See the portability rules in `CONSTRAINTS.md`.

## Local development

Postgres in Docker, the Go app on the host for fast rebuilds:

```bash
docker compose up -d db
DATABASE_URL=postgres://postgres:dev@localhost:5432/pocd go run ./cmd/pocd
```

`compose.yaml` is a local development convenience only. It is not a distribution
artifact and nothing is ever shipped by copying it.

## Status

Step 1 (prove the deploy path) is complete. The app is deployed to the development box
`nexus` (Raspberry Pi 5, Ubuntu 24.04, aarch64) and reachable over Tailscale at
`http://nexus:8080`. See `deploy/pi/README.md`.

Commercial PaaS was evaluated and set aside; if the tool is adopted it moves to an
Elastic-provided environment. No real customer engagement data belongs on the
development box.

`cmd/pocd` is deliberately trivial — `/healthz`, `/dbcheck`, and a temporary `/_proxy`
handler. It exists to prove the container can bind `$PORT`, reach a managed Postgres,
run an embedded migration, and log to stdout. Step 2 grows the real schema and auth
into this same skeleton.

Two things to delete when step 2 lands: the `/_proxy` handler in `cmd/pocd/main.go`,
and `internal/db/migrations/00001_deploy_proof.sql`.

## Working agreements

- Rollups and totals are always computed in a query. Never store a count.
- Every data access is scoped by `poc_id`. A missing scope filter is a security bug,
  not a style issue.
- `fit`, `demonstrated`, and `customer_confirmed` are three distinct states and must
  never be collapsed into one. That conflation is the specific failure of the
  spreadsheet this replaces.
- Do not add an import path for spreadsheets. It is an explicit non-goal.
