# Touchstone: a walk through the app

Every screenshot below comes from **Globex Federal**, the fictional demo
engagement, so nothing here is a real customer.

The app has a short in-app **Guide** for people already inside it. This page is
the longer tour: what each screen is for, how to use it, and why it behaves the
way it does.

- [The first fifteen minutes](#the-first-fifteen-minutes)
- [Engagements](#engagements)
- [Templates](#templates)
- [Requirements](#requirements)
- [Draft from document](#draft-from-document)
- [Use cases](#use-cases)
- [Schedule](#schedule)
- [Sync](#sync)
- [Scorecard and closing](#scorecard-and-closing)
- [Present](#present)
- [Insights](#insights)
- [Library, Teams, Access, Admin](#library-teams-access-admin)
- [On a phone](#on-a-phone)
- [Who sees what](#who-sees-what)

---

## The first fifteen minutes

1. **Templates → Use** on the shape that fits (SIEM, Observability, Search).
   You land on Requirements with a populated scorecard.
2. **✨ Draft from document** — paste the customer's RFP section or upload the
   file. Untick what doesn't apply, accept the rest.
3. **Mark three to six Key Reqs.** These, and only these, decide the verdict.
4. **Schedule the first demo** and tick the requirements it will cover.
5. **Admin → invite the customer** as a Customer pinned to this engagement, and
   use *copy invite* for a ready-to-send message.

From there the loop is: demo → mark delivered → customer confirms → repeat, with
the Sync tab as your weekly agenda.

---

## Engagements

The portfolio view, and the landing page. Each row carries the numbers that tell
you whether an engagement needs you today: the verdict so far, confirmations
against total, the next demo, and attention flags for blocked and overdue work.

Operators see the engagements they belong to; admins see all of them. Closed and
archived engagements are hidden until you ask for them.

![Engagements list](img/engagements.jpg)

---

## Templates

A template is a reusable engagement shape — the sections, requirements, and use
cases a kind of POC always needs, without any one customer's facts. **Use**
clones it into a real engagement; **New template** or *Actions → Save as
template* on any engagement creates one.

Templates are ordinary engagements carrying a flag, so you author them with the
same screens. They are visible to every Elastic staff member and never to
customers.

What travels into the new engagement: capabilities, descriptions, fit, priority,
teams, use cases. What does not: dates, confirmations, demos, comments,
evidence, and Elastic-only notes. Shape travels; engagement facts do not.

![Templates](img/templates.jpg)

---

## Requirements

The heart of the tool. Each row is one testable claim, and the three states are
kept deliberately apart:

| Column | Means | Set by |
|---|---|---|
| **Fit** | Elastic can do this | You, from product knowledge |
| **Demo / Shown on** | We demonstrated it, on a date | Stamped when a demo covering it is marked delivered |
| **Customer** | The customer agreed | The customer, under their own account |

Nothing implies anything else. "Elastic can do it" is not progress; only a
customer confirmation is. Collapsing those three into one column is exactly the
spreadsheet failure this tool exists to prevent.

**Key Req** is the negotiated pass/fail bar — the short list both sides accept
as "the POC succeeded." The verdict is computed from these alone, so mark three
to six with the customer's agreement, drawn from their High/Critical items. A ⚠
appears if you mark a Key Req the customer rated lower.

Sections are managed right here: click a heading to rename it, ↑ ↓ to reorder,
× to delete (which deletes the requirements inside it), and the row at the foot
adds one. Click a section heading's triangle to collapse it.

![Requirements](img/requirements.jpg)

Expanding a row opens the detail, which is explicitly banded by audience:
**customer-visible** description and demo plan, and **Elastic-only** internal
notes that never reach the customer — not in the app, the report, search, or the
AI briefs. Below that sit evidence attachments (drag, drop, or paste a
screenshot), the discussion thread both sides can read, and **History**: who
changed which field, from what, to what, and when.

![Requirement detail](img/requirement-detail.jpg)

---

## Draft from document

The copilot turns the customer's own words into a proposed plan. Paste prose, or
upload the artifact itself — PDF, Excel (.xlsx/.xlsm), Word, CSV, plain text.
PDFs are read natively, so layouts and scans survive.

It proposes sections, requirements with suggested priorities, and use cases.
Everything arrives ticked for review: untick what doesn't belong, then accept.
**Nothing is written until you accept it**, and accepted rows go through the
same APIs as hand-authoring. The model proposes; the SA remains the author.

![Draft from document](img/draft-from-document.jpg)

---

## Use cases

Requirements are atoms; use cases are the stories the customer actually cares
about — "an analyst triages a beaconing alert end to end." Write roughly one per
customer team.

Link each to the requirements it exercises. Linked, the report prints the story
with its evidence ("Exercises 4 requirements, 2 confirmed"); unlinked, it is
prose with no proof. Refs carry hierarchy: `1.0` is a story, `1.1` a sub-point,
`1.1.1` below that.

![Use cases](img/use-cases.jpg)

---

## Schedule

One tab, four views of the same dates. **Click any demo or action item in any
view to edit it** — the editor opens over the view you were reading.

**Agenda** is the plain chronological list: past above the *now* line, upcoming
below, with the target close anchoring the end. This is the view to read aloud
on a call.

![Schedule — agenda](img/schedule-agenda.jpg)

**Gantt** shows the same dates as spans, with drag-to-reschedule. Blue is now,
yellow is the agreed close, and the forecast line shows where the work currently
lands — pink when it slips past the target. Milestones (engagement created,
reports issued, acceptances signed) are drawn from the record itself, so the
chart tells the engagement's story without anyone maintaining it.

![Schedule — Gantt](img/schedule-gantt.jpg)

**Calendar** is the month grid for "what lands when." **Manage** holds the
creation forms and bulk editing.

Two behaviors worth knowing:

- **Tie each demo to the requirements it covers.** Marking the demo delivered
  stamps every one of them demonstrated — the main path by which that date gets
  set. It never touches confirmation: showing something is not agreement.
- **Action items carry an owner side.** Elastic or customer. That column is what
  the argument at the end of a difficult POC is always about.

---

## Sync

The weekly call, ordered by worry: blocked first, then overdue, then
demonstrated-but-unconfirmed — the queue that actually decides the engagement —
then what's coming up.

**Copy weekly digest** puts the whole thing on the clipboard as markdown, ready
to paste into email or Slack. **✨ Generate risk brief** asks the copilot to
write a BLUF readout from the live data: what's stalling, what's aging, who owes
what, and what to do next. It is generated fresh each time and stored nowhere,
and Elastic-only notes are structurally excluded from the prompt, so the text is
safe to paste anywhere.

![Sync and the risk brief](img/sync-risk-brief.jpg)

---

## Scorecard and closing

Every number is computed server-side from the live rows — nothing is stored, so
nothing can drift. The verdict comes from the Key Reqs alone: **Pass** when all
are confirmed, **Fail** when any is rejected, **Open** while it is unsettled.

Breakdowns follow by section, customer priority, and team.

![Scorecard](img/scorecard.jpg)

At the bottom sits the closing flow, which walks both sides through the end of
the engagement:

1. **You issue the final report** — an immutable archived copy with a checksum.
2. **The customer formally accepts it** — from their own Scorecard tab, by
   typing their name against that exact document. Insert-only: Elastic cannot
   sign for them, and a sign-off cannot be edited away.
3. **Set the engagement to Closed.** Closed engagements go read-only, so the
   record keeps matching the report that was handed over. Reopening lifts it.

The report deliberately includes the gaps — unconfirmed requirements,
rejections, outstanding actions. A POC report that lists only what went well is
a brochure, not a record.

---

## Present

*Actions → Present* opens a full-screen readout for QBRs and exec sessions:
verdict, totals, and per-section bars showing demonstrated under confirmed. It
polls every few seconds, so a confirmation made in the room moves the screen
without anyone touching a laptop. Esc exits.

![Present](img/present-readout.jpg)

---

## Insights

The cross-engagement view, over exactly the engagements you can see. It answers
what no spreadsheet process could:

- **The funnel** — where fit → demonstrated → confirmed narrows. Where the bars
  step down is where engagements stall.
- **The follow-up queue** — demonstrated work still awaiting confirmation,
  bucketed by age. The right-hand buckets are where technical wins quietly die.
- **Weekly motion** — demonstrations against confirmations. A widening gap means
  you're showing more than customers are agreeing to.
- **By capability area and priority**, plus recurring asks across engagements —
  the product-feedback loop — and how closed engagements ended.

![Insights](img/insights.jpg)

---

## Library, Teams, Access, Admin

**Library** holds requirements and use cases promoted out of past engagements
(*Add to library* on any row), insertable into any engagement. It is the one
thing in the schema not scoped to an engagement, which is why it is Elastic-only
and never carries customer-specific content.

**Teams** are the customer's own teams — SOC, NetOps, App — attached to
requirements so the scorecard can report by team. They belong to the engagement;
there are no global team codes.

**Access** is membership (who can see this engagement), the customer logo for
the PDF, the Salesforce opportunity link (staff-only; `tools/opp <customer>`
looks up the id from BigQuery), and engagement deletion behind a typed
confirmation.

**Admin** (admins only) is the allowlist — invite people, set roles, enable or
disable accounts, mint one-time password-reset links — plus the global audit
view: every recorded action including sign-ins, failures, and rate-limits, with
a filter and paging. *No screenshot here: those screens show real account
addresses.*

---

## On a phone

Below tablet width the app is a different layout, not a squeezed one: the rail
becomes a bottom tab bar with a **More** sheet, tables become tappable cards,
and detail opens full-screen. On a laptop the same panels open as centered
dialogs.

This exists for one moment in particular — the customer confirming a requirement
from the room, on their phone, while the demo is still on screen.

Add `?narrow` to any URL to see the phone layout on a desktop.

![Phone layout](img/mobile.jpg)

---

## Who sees what

| | Admin | Operator | Read-only staff | Customer |
|---|---|---|---|---|
| Engagements | all | those they're a member of | all | their own |
| Edit content | ✓ | as owner or contributor | ✗ | ✗ |
| Comment | ✓ | ✓ | ✓ | ✓ |
| Confirm requirements | ✗ | ✗ | ✗ | signatory only |
| Formally accept the report | ✗ | ✗ | ✗ | signatory only |
| Elastic-only notes | ✓ | ✓ | ✓ | never |
| Templates, Library, Insights | ✓ | ✓ | view only | ✗ |
| Users, roles, audit log | ✓ | ✗ | ✗ | ✗ |

Two rules hold this together: **assume the customer reads everything on the
engagement except Elastic-only notes**, and treat confirmations as the
customer's to give — Elastic marking something confirmed on the customer's
behalf destroys the only thing the record is for.

*Note on confirmations:* both requirement confirmation and formal sign-off are
enforced in the server, not just hidden in the UI. Only a customer who holds the
signatory role on that engagement can give either; staff, and customers added
as viewers, are refused even through the API.
