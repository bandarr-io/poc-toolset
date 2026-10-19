# Touchstone (repo: poc-toolset)

A hosted multi-tenant web app for running Elastic POCs end to end. The product
is named Touchstone -- the agreed criterion by which the engagement is judged,
i.e. the Key Requirements. The repo and module keep the poc-toolset name. SAs author
requirements and demo scripts in the app, customers log in to confirm what was
demonstrated, and the engagement closes with a customer-facing PDF.

Built as an ongoing product for Elastic SAs — not a deliverable for any single
engagement.

## Read these first

- **`CONSTRAINTS.md`** — rules that must hold. Read before writing code, and before
  any change touching config, storage, the filesystem, or deployment. Breaking one is
  a plan-level decision, not a judgment call.
- The original planning document (`.cursor/plans/poc_operating_system_*.plan.md`)
  was never committed and no longer exists. Its locked decisions and non-goals
  survive in `CONSTRAINTS.md`; the build history is the Status section below.

## Stack

Go API (`pocd`) serving a compiled-in React SPA, backed by managed Postgres, shipped as
one container. Hosting target is deliberately undecided — develop locally, choose Fly.io
or Render later. See the portability rules in `CONSTRAINTS.md`.

## Local development

```bash
make web      # build the React app into internal/webui/dist
make dev      # start Postgres, run the Go server on :8080
make web-dev  # optional: Vite dev server with hot reload, proxying /api
make test     # full suite
make deploy-pi
```

The frontend lives in `web/` and Vite builds it straight into
`internal/webui/dist`, because `//go:embed` cannot reference a parent directory.
`make build` runs the web build first, so the binary always carries a current UI.

`compose.yaml` is a local development convenience only. It is not a distribution
artifact and nothing is ever shipped by copying it.

## Status

Steps 1 and 2 of the build order are complete.

- **Step 1** proved the deploy path: the container binds `$PORT`, reaches Postgres,
  runs embedded migrations, and logs to stdout.
- **Step 2** added identity, tenancy, and audit: Argon2id passwords, allowlist-gated
  registration, opaque server-side sessions, three roles (since widened; see
  "Email and access" below), POC-scoped access, and the audit log. `internal/store/store_test.go` proves the scoping isolates.

Deployed to the development box `nexus` (Raspberry Pi 5, aarch64) at
`http://nexus:8080` over Tailscale. See `deploy/pi/README.md`.

- **Step 3** added the content model, the authoring API, and the React UI: per-POC
  teams, sections, requirements with the fit / demonstrated / confirmed split, and
  use cases. The frontend is a plain React SPA -- deliberately not EUI -- compiled
  into the binary.
- **Step 7** added the customer-facing PDF report, rendered server-side with
  `github.com/go-pdf/fpdf`. `GET /api/pocs/{id}/report.pdf`.
- **Google Workspace sign-in** (optional; on when GOOGLE_CLIENT_ID,
  GOOGLE_CLIENT_SECRET, and PUBLIC_URL are set): OIDC code flow, identity from
  Google's userinfo endpoint, state-cookie CSRF binding. SSO authenticates only --
  the allowlist still authorizes. An allowlisted-but-unregistered address gets an
  account with no password (Google is its only door); customers keep local accounts.
- **Evidence attachments**: files on requirements and demos, stored via the S3 API
  (`internal/blob`; MinIO container on the Pi, data on the NVMe, mirrored by the
  nightly backup). Staff upload and delete; customers view only -- enforced in the
  store, not just the UI. Images, video, PDF, text; 200MB cap.
- **Post-v1 hardening pass**: admin screen (/#/admin) for invites, users, and
  one-time password-reset links; nightly pg_dump on the Pi (03:17, 14-day
  retention, deploy/pi/backup.sh); portfolio aggregates on the engagement list
  with an active/closed/archived lifecycle; immutable report archive in
  Postgres (insert and read only); staff-only activity feed from the audit log;
  copy-as-markdown weekly digest.
- **Email and access** (2026-08-25/26): mail sends through SES (`internal/mail`):
  invites, self-service password reset, and the weekly digest, with a
  per-person opt-out and a guard against bouncing demo accounts. Granular RBAC
  adds a fourth global role, `elastic_viewer` (read-only staff who see every
  engagement and change nothing), and per-engagement membership roles: `owner`,
  `contributor`, `observer` for staff; `signatory`, `viewer` for customers.
  Only a customer signatory may confirm a requirement or sign the report, both
  enforced in the store. The rules live in `CONSTRAINTS.md` under Data handling.
- **Post-v1**: use cases link to the requirements they exercise
  (`use_case_requirements`). The report renders "Exercises N requirements, M
  confirmed" under each use case; links travel with a clone (they are shape, not
  engagement state).
- **Step 6** added reuse: clone-a-POC, and a shared library that requirements and
  use cases can be promoted into and inserted from. The library is the one thing in
  this schema that is NOT POC-scoped, and is Elastic-only for that reason.
- **Step 5** added running the engagement: a demo schedule tied to the requirements
  each demo covers, action items and blockers carrying which side owes the work, and
  a weekly sync view. Marking a demo delivered stamps `demonstrated_on` on every
  requirement it covered.
- **Step 4** added the scorecard and comment threads: a server-side aggregate with
  per-section, per-team, and per-priority counts, a pass/fail verdict derived from
  the universal requirements, client-side filters, and a discussion thread on each
  requirement that both sides can read.

- **Questions and meetings** (2026-09-08): two kinds of work that are not demos.
 `demo_events` became `meetings` with a `kind` (demo / discovery / workshop /
 checkpoint / qbr), an `internal_only` flag, and an attendee roster. Open
 questions are their own table -- a thing that needs an answer, not a
 demonstration -- and both sides work them: staff author, whichever side owes
 the answer supplies it.

- **Twenty CRM** (2026-10-17; optional, on when TWENTY_URL and TWENTY_API_KEY
  are set): an engagement links to one Twenty `technicalEvaluation`, and the
  staff-only CRM tab shows its opportunity, deal roles, calls, capability
  claims, and product signals. Each can be added as a stakeholder, an
  internal-only meeting, a requirement, or an Elastic-owed question. Calls
  with transcripts (loaded into `saEngagement.transcriptText` by
  `~/crm/scripts/transcripts_to_twenty.py`) feed a draft of success criteria
  with verified quotes. Closing the engagement writes back the evaluation's
  `actualEndDate`, and its `outcome` on a pass/fail verdict. `internal/twenty`.

Commercial PaaS was evaluated and set aside; if the tool is adopted it moves to an
Elastic-provided environment. **Accepted risk (2026-08-23):** real Leidos engagement
data lives on the development box. Accepted deliberately on the basis that the box is
reachable only over Tailscale, backups run nightly with an off-site pull to the Mac,
and the data is POC-stage, not production customer data. Revisit at the Elastic-hosted
move.

Enterprise pass (2026-08-23): formal sign-off (a customer signatory accepts a
specific archived report by typed signature; insert-only `poc_signoffs`,
customer-only, legal on closed engagements, rendered as a teal band on the
PDF and into the final chronology); engagement templates (a POC with `is_template`;
shared with all staff, invisible to customers, save/use both ride clone);
Salesforce opportunity link on the Access tab (staff-only metadata, `tools/opp`
does the BigQuery lookup with the operator's own gcloud ADC); staff-only
cross-engagement Insights page (`GET /api/insights`) computing the
fit/demonstrated/confirmed funnel, per-section confirm rates, recurring
capabilities, and closed-engagement outcomes over the viewer's visible
engagements.

Post-audit hardening (2026-08-23): closed/archived engagements are read-only
(`ErrLocked`, HTTP 409) except lifecycle, membership, deletion, report archiving,
cloning, and catalog promotion; security headers middleware (CSP, frame-ancestors,
HSTS when secure); GitHub Actions CI runs the full suite with Postgres on every
push; the Mac pulls `/var/backups/pocd` off-site nightly at 04:17 via launchd
(`deploy/pi/offsite-pull.sh`).

## Testing

```bash
make test     # starts Postgres, creates pocd_test, runs everything
```

Database tests skip when `TEST_DATABASE_URL` is unset, so `go test ./...` still works
on a machine with no database. `TestPOCScoping` is the acceptance test for tenancy --
if it fails, tenancy is broken, whatever else passes.

## Working agreements

- Rollups and totals are always computed in a query. Never store a count.
- Every data access is scoped by `poc_id`. A missing scope filter is a security bug,
  not a style issue.
- `fit`, `demonstrated`, and `customer_confirmed` are three distinct states and must
  never be collapsed into one. That conflation is the specific failure of the
  spreadsheet this replaces.
- Do not add a mechanical import path for spreadsheets (column-mapping,
  round-tripping). That non-goal stands. The copilot's draft-from-document
  upload (PDF/xlsx/docx/csv, 2026-08-23) is deliberately different: the model
  proposes, the SA reviews and accepts every row through the normal APIs, and
  the app remains the authoring source.
- All database access goes through `internal/store`. Handlers never hold a `*sql.DB`.
- `decode` sets `DisallowUnknownFields`, so a write path takes its own input type
  and never the read type. A client that echoes a fetched object back breaks the
  moment a read-only field is added to the response -- which is exactly how every
  use-case edit came to fail with "invalid request body" once `depth` and
  `requirement_ids` joined `publicUseCase`. `UseCaseInput` in `web/src/api.ts` is
  the shape to copy: the writable fields and nothing else, no `as` cast at the
  call site. Keep the server strict; the strictness is what caught it.
- Prefer a real patch -- pointer fields applied only when supplied, as
  `UpdateRequirement` does -- over replacing every column. A replacing update
  forces the client to resend fields it did not touch, and that is the coupling
  above. `UpdateUseCase` still replaces; do not add a third.
- Every store function that reads engagement data takes the acting `User`. If you are
  writing a query without deciding who is allowed to see the result, stop.
- `visibilityPredicate` in `internal/store/store.go` is the single definition of who
  may see a POC. Do not write a second copy of that rule.
- Out-of-scope reads return `ErrNotFound`, never `ErrNotAllowed` -- a caller must not
  be able to confirm that a record they cannot see exists.
- Audit writes must never fail a user's operation; log the failure instead.
- `fit`, `demonstrable`/`demonstrated_on`, and `customer_confirmation` are three
  independent states. Setting one must never imply another.
- Elastic-only notes leave the server through `PublicRequirement(viewer, r)` and
  nowhere else. It takes the viewer so the rule lives in one function.
- Teams belong to a POC. There are no global team codes.
- The frontend is plain React. No component library, no EUI -- a deliberate choice.
- The visual system is the official Elastic brand palette, applied per the
  `elastic-colors` skill (~/.claude/skills/elastic-colors): white/Light Gray
  dominant content, Elastic Blue (#0B64DD) as the largest colored share (primary
  buttons, links, focus, accents), Developer Blue (#101C3F) as the one dark/bold
  section (the rail, with Light Teal as its active accent), and the brights as
  small pops only. The palette has no green or red, so semantic states map:
  Light Teal = ok/confirmed, Yellow = warn/pending, Pink = bad/rejected. Tints
  derive from palette values via color-mix -- never foreign hexes. All values
  live in the token block at the top of `web/src/styles.css`; components
  reference only semantic aliases.
- Light-led, single theme, per the brand's color ratios. The old Warp dark theme
  is retired.
- Layout: a collapsible left side rail (state in localStorage) with full-width
  content -- a deliberate user override of the reference's top-bar-only rule. The
  active tab lives in the route (`#/pocs/:id/:tab`), so sidebar links are real
  navigation and tabs deep-link. Collapsed, the rail keeps an icon-only nav.
- The rail never enumerates engagements; it shows one engagement's context. The
  quick switcher is a dropdown and the Engagements page is the index, so the rail
  stays constant-size no matter how many engagements exist. Keep it that way.
- Nav icons live in `web/src/icons.tsx`: 16px inline SVG, 1.5px stroke,
  currentColor. No icon fonts, no icon library.
- The scorecard is a server-side aggregate (`GET /api/pocs/{id}/scorecard`), not
  something the client derives from whichever rows it loaded. Step 7's PDF reads the
  same numbers. The small summary bar above the requirements table is the exception:
  it is a convenience over the loaded rows and deliberately ignores active filters.
- Comments are visible to everyone on the engagement, customers included. Elastic
  prose the customer must not see belongs in `elastic_only_notes`.
- Customer-facing narrative fields use the shared `ProseField`: requirement
  descriptions and demo plans, use-case prose, meeting notes, question context
  and answers, comments, and sign-off notes. The editor persists a small HTML
  allowlist in the existing text columns. Every store write sanitizes with
  `richtext.Sanitize`; every app read uses `Prose`; every PDF read uses
  `writeProse`. Plain text remains valid for legacy rows. Adding a rich-text
  input without all three paths is incomplete -- unsanitized HTML is unsafe,
  and HTML sent through `MultiCell` prints as tags.
- An operator cannot delete a customer's comment; authors delete their own, admins
  delete any. The thread is a record, not something one side edits.
- Delivering a demo is the only thing that should set `demonstrated_on` in bulk. It
 uses `coalesce`, so re-delivering never rewrites an original date, and it must
 never touch `customer_confirmation` -- showing something is not agreement.
- A meeting stamps `demonstrated_on` only when its stored `kind` is `demo`.
 `UpdateMeeting` reads the kind from the row, not from the request, so a
 discovery call cannot demonstrate anything by relabelling itself mid-update.
- An open question is not a requirement and not an action item. It has no `fit`
 and never reaches the scorecard; unlike an action item it has an `answer`, and
 an answered one is content in the report rather than a gap. Answering runs
 through `AnswerQuestion`, which a customer may call and which touches only the
 answer, the status, and who answered -- never the question text.
- A recurring meeting is a `meeting_series` plus real `meetings` rows, one per
  occurrence. Occurrences are not expanded from a rule on read: each session
  has its own attendees, notes, evidence, and status, and a delivered
  occurrence of a demo series stamps `demonstrated_on` exactly like a one-off.
  The rule is a small RRULE subset -- frequency, interval, weekday set -- and
  the series carries an IANA timezone so "9am daily" survives a DST change.
- A series must have an end date, which is what lets every occurrence be
  generated once, in one transaction. There is no background job and no row
  that appears later. Do not add an open-ended series without adding the job.
- Editing a series rebuilds only the future, and only the untouched part of it:
  an occurrence that was delivered, cancelled, annotated, or given attendees or
  requirements is somebody's decision and survives regeneration. Deleting a
  series cancels what has not happened and keeps what has -- hence
  `ON DELETE SET NULL (series_id)`, with the column list, because the default
  form would null `poc_id` too.
- Anywhere a series would repeat itself, it is collapsed to one entry: the
  report chronology (one line with the session count and span), the demo log,
  the sync view's "coming up" (next occurrence only), and search. A series is
  never cloned -- it is dates by definition, and dates are what a clone clears.
- Attendance is recorded against a `stakeholders` roster, not retyped per
  meeting. A `meeting_attendees` row either points at a stakeholder or carries
  its own name for somebody who was not on the list; both paths are real, and
  every row written before the roster existed is the second kind. A linked row
  still snapshots the name, role, and side, so the live roster wins while the
  person is on it -- correcting a spelling fixes every session they attended --
  and the snapshot is what survives if they are later removed. Hence
  `ON DELETE SET NULL (stakeholder_id)`, with the column list, for the reason
  the series FK documents. Tidying the cast list must never anonymise a record
  of who was in the room.
- The roster is POC-scoped: these are one customer's people, so there is no
  shared-library case of the kind `catalog_entries` exists for. It is readable
  by the customer, whose own people are on it, and writable by staff. It is not
  cloned and does not ride a template -- named people are engagement facts,
  and a template carrying them into every future engagement would be worse
  than useless.
- A stakeholder has at most one optional `team_id`. It is an app-only
  organizational label, not report content. The composite foreign key keeps the
  assignment inside the engagement; deleting a team clears `team_id` and leaves
  the stakeholder. Since stakeholders do not clone, neither does the mapping.
- Attendance counts are queries. `attendee_count` on a meeting and `attended`
  on a stakeholder are both computed, never columns.
- Anywhere a recurring series would repeat itself on the timeline it collapses
  to one row -- a bar spanning first to last occurrence, expandable to the
  sessions underneath. A series is excluded from `onThePath`, occurrences
  included: office hours running to the target close would otherwise always be
  the latest unfinished date and so always "govern close", and expanding a
  series must not change the forecast. The Calendar is the exception and needs
  no collapsing, because a month grid already puts each occurrence on its own
  day.
- A question carries a comment thread and evidence, the same as a requirement.
  `comments` and `evidence` each have a nullable `question_id` and a check
  constraint that a row attaches to at most one parent -- a requirement, a
  meeting, or a question, never two.
- A question can be promoted to the catalog (`kind = 'question'`). The question
  and its context travel; the answer never does, and neither do the internal
  notes. A recycled answer is worse than no answer: it looks researched and is
  not. `section_hint` carries the owing side, the one piece of shape a question
  has that a requirement does not.
- Unanswered questions are outstanding work. They count toward `hasWork` in the
  emailed digest, appear on the engagement list, and reach the AI risk brief.
  The emailed digest (`digestFor`) and the copy-as-markdown digest are two code
  paths over one sync view; a change to either belongs in both.
- `internal_only` meetings are excluded in the store and in the report query,
 and in `Search` as well, because search is a second door onto the same rows.
 They are never filtered in the UI alone.
- `owner_side` on an action item is a column, not a convention. The argument at the
  end of a bad POC is always about who owed the work.
- Cloning carries product facts (fit, priority, description, demo plan, teams) and
  clears engagement facts (dates, confirmations, reviewed_internal). It never copies
  `elastic_only_notes`, demos, action items, or comments.
- `store.ReportData` and its types have NO field for `elastic_only_notes`. The
  report is handed to the customer, and excluding the field structurally beats
  filtering it later: there is nothing to forget to strip. Do not add one.
- The report deliberately includes gaps -- unconfirmed requirements, rejections,
  outstanding actions. A POC report listing only what went well is a brochure,
  not a record.
- A template is a POC with `is_template` set -- same schema, same authoring UI.
  Templates are shared shape: `visibilityPredicate` shows every template to every
  Elastic staff member and never to customers; they are excluded from the
  engagement list, portfolio, and search. Save-as-template and use-a-template
  are both `clonePOC`, so clone's carry/clear rules are template rules too.
- `catalog_entries` is deliberately not POC-scoped. Only Elastic staff may read or
  write it, enforced in the store as well as at the route: `catalogGuard` for
  reads, `catalogWriteGuard` (authoring roles only, so not read-only staff) for
  writes. `elastic_only_notes` are never promoted into it -- they concern one
  customer's situation.
- Twenty is reached only through the engagement's linked evaluation. Every
  handler in `internal/httpapi/twenty.go` and `ai_calls.go` re-reads that
  evaluation's context and refuses any Twenty id not in it, so one deal's
  people, calls, or transcripts can never be pulled into another engagement.
- Touchstone writes exactly two Twenty fields, `technicalEvaluation.outcome` and
  `actualEndDate`, through `RecordOutcome`, on the active-to-closed (or
  archived) transition only. It never overwrites a value already in Twenty and
  writes no outcome for a pending or undefined verdict. Like audit, a failed
  write-back is logged and never fails the close. `~/crm` rule 5 records this
  carve-out; widening it is a decision for both repos.
- Deal roles, influence, and relationship are Elastic's read of a person and
  never leave Twenty: importing a person carries name, email, and job title to
  the customer-visible roster and nothing else. Imported calls arrive
  `internal_only`, because the CRM logs internal tag-ups beside customer calls.
- A transcript draft reads every selected call in one run, up to 2.5M
  characters. Calls are packed oldest-first into batches of 350K (a call is
  never split, so its quotes stay checkable), up to three batches are drafted
  in parallel, and a merge pass that sees only the batch proposals, never the
  transcripts, folds duplicates into one draft. If the merge fails, the
  batches are joined by section name and the SA is told duplicates may remain.
- The draft runs as an in-process background job (`draftJob`): the POST
  starts it, the panel polls, and a finished job is swept after an hour.
  Every attempt is audited: `ai.draft_calls.refused` (with the reason),
  `ai.draft_calls.start`, and `ai.draft_calls` when it ends. Shutdown cancels
  running jobs through `API.StopJobs`, and they record themselves as
  interrupted. Jobs live in memory, so a restart loses a running one; that is acceptable for a
  proposal the SA can rerun, and it keeps the one-container rule. A hosting
  move to several replicas would need the job state in Postgres.
- Transcripts are read per request and never stored. The only transcript text
  that persists is the short quotes the SA accepts, written to Elastic-only
  notes. Quotes are checked against the transcript server-side (`verified`);
  an unverified quote is flagged, not dropped.
- "Add all" on a CRM card is one server call (`import-all`) that reads Twenty
  once and runs each row through the same `importOne` as a single add. Adding
  rows one by one from the browser would re-read the context per row and run
  past Twenty's 100-requests-a-minute limit on a large deal.
- `twenty_imports` remembers where an imported row came from so the panel can
  say "Added". It is provenance, not a sync: nothing re-reads Twenty to update
  an imported row, and deleting the local row makes it importable again.
