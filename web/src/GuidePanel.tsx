import { type User } from "./api";

/**
 * The user guide, BLUF-structured: every section leads with the sentence that
 * changes what the reader does; support follows. Static by design -- when
 * behavior changes, this page changes in the same commit.
 */
// Staff-only: the route and rail gate this page to Elastic roles.
export default function GuidePanel({ user: _user }: { user: User }) {
  return (
    <div style={{ maxWidth: 860 }}>
      <h1>How this tool works</h1>
      <p style={{ fontSize: 15 }}>
        <strong>The whole game is customer confirmations on the Key Requirements.</strong>{" "}
        Every screen here exists to get those, prove they happened, and hand the
        customer a report that shows it.
      </p>

      <h2>The three states of a requirement</h2>
      <div className="card">
        <p style={{ marginTop: 0 }}>
          <strong>Never present "Elastic can do this" as progress — only
          "the customer confirmed it" is progress.</strong> The three states are
          tracked separately and none implies another:
        </p>
        <ul>
          <li><strong>Fit</strong> — Elastic can do it. A product fact; it survives cloning.</li>
          <li><strong>Demonstrated</strong> — we showed it, on a date. Stamped
            automatically when a demo covering it is marked delivered.</li>
          <li><strong>Confirmed</strong> — the customer agreed, recorded with their
            name and date. The fact the engagement exists to produce.</li>
        </ul>
        <p className="small muted" style={{ marginBottom: 0 }}>
          The old spreadsheet collapsed these into one "Meet" column. That is the
          failure this tool exists to prevent.
        </p>
      </div>

      <h2>Key Req vs. priority</h2>
      <div className="card">
        <p style={{ marginTop: 0 }}>
          <strong>Mark three to six Key Reqs with the customer's agreement — the
          Pass/Open/Fail verdict is computed from them alone.</strong> A rejected
          non-key requirement stings; a rejected Key Req fails the engagement.
        </p>
        <ul>
          <li><strong>Priority</strong> is the customer's rating of how much they
            care. It is theirs, and many rows will be Critical.</li>
          <li><strong>Key Req</strong> is the negotiated pass/fail bar — the short
            list both sides accept as "the POC succeeded."</li>
        </ul>
        <p className="small muted" style={{ marginBottom: 0 }}>
          Draw Key Reqs from the customer's High/Critical items. The ⚠ marks one
          rated lower — usually a stale priority or an over-wide bar.
        </p>
      </div>

      <h2>Use cases</h2>
      <div className="card">
        <p style={{ marginTop: 0 }}>
          <strong>Write one use case per customer team and link it to the
          requirements it exercises</strong> — linked, the report prints the story
          with its evidence ("Exercises 4 requirements, 1 confirmed"); unlinked,
          it is prose with no proof.
        </p>
        <p className="small muted" style={{ marginBottom: 0 }}>
          Refs carry hierarchy: 1.0 is a story, 1.1 a sub-point, 1.1.1 below
          that. Type the ref you mean, or use "+ Sub-point".
        </p>
      </div>

      <h2>Building an engagement</h2>
      <div className="card">
        <p style={{ marginTop: 0 }}>
          <strong>Start from a Template when one fits; feed the customer's own
          words — pasted or uploaded — into ✨ Draft from document when one
          doesn't.</strong> Both put a reviewable plan in front of you in
          minutes; hand-authoring from zero is the fallback, not the default.
        </p>
        <ul style={{ marginBottom: 0 }}>
          <li><strong>Templates</strong> (rail) are shared engagement shapes,
            visible to every Elastic staff member. Three ship as a starting
            point — SIEM, Observability, Enterprise Search — and any good
            engagement can be saved as another. Product facts travel; dates,
            confirmations, and internal notes never do.</li>
          <li><strong>✨ Draft from document</strong> (Requirements tab) takes the
            customer's own words — paste them, or upload the file itself: PDF,
            Excel, Word, CSV. It proposes sections, requirements with suggested
            priorities, and use cases; nothing lands until you tick and accept
            the rows. It is authoring assistance, not an importer.</li>
          <li><strong>Sections live on the Requirements tab</strong> — rename one
            by clicking its heading, reorder with ↑ ↓, add one at the foot of the
            table. Requirements reorder the same way inside a section. Click a
            column heading to sort within each section — again to reverse, a
            third time to return to the authored order. Narrative fields
            throughout the engagement use rich text — bold, italic, lists, and
            links; ⌘K / Ctrl+K opens the link editor. Deleting a section deletes
            the requirements inside it.</li>
          <li>A young engagement shows a <strong>checklist</strong> on the
            Requirements tab that checks itself off as the pieces appear.</li>
        </ul>
      </div>

      <h2>Running an engagement</h2>
      <div className="card">
        <p style={{ marginTop: 0 }}>
          The rail reads as the lifecycle: <strong>Build</strong> the content,
          <strong> Run</strong> the engagement, <strong>Prove</strong> the outcome.
        </p>
        <ol style={{ marginTop: 0, paddingLeft: 20, lineHeight: 1.7 }}>
          <li><strong>Invite and grant access.</strong> Admin page: teammates as
            Operators (optionally naming the engagement they're joining — they
            land in it at registration), customer engineers as Customers (pinned
            to this engagement). "copy invite" gives you a ready-to-send blurb.
            More access later via the Access tab.</li>
          <li><strong>Schedule.</strong> One tab, four views of the same dates:
            <em>Agenda</em> (everything in order), <em>Gantt</em> (spans, with
            drag-to-reschedule), <em>Calendar</em> (what lands when), and
            <em>Manage</em> (create and bulk-edit). Click any demo or action in
            any view to edit it in place. Tie each demo to the requirements it
            covers — marking it delivered stamps them demonstrated. Track
            blockers as action items with an owner side; that column is what the
            end-of-engagement argument is always about. Set a <strong>target
            close date</strong> here and the timeline anchors to it: milestones
            above, a countdown, and slip drawn in pink when the work projects
            past the date. Attach evidence to requirements and demos by drag
            &amp; drop, or click the panel and paste a screenshot.</li>
          <li><strong>Sync weekly.</strong> The Sync tab is the call agenda, worst
            first. "Copy weekly digest" pastes it into email or Slack; the
            ✨ risk brief writes the BLUF readout from the live data.</li>
          <li><strong>Get confirmations.</strong> The customer signs in and
            confirms requirements themselves — their name on the record is the
            point. Every fit/priority/date change is kept in each requirement's
            History, so end-of-engagement disputes have receipts.</li>
          <li><strong>Share.</strong> The engagement's <strong>Actions</strong> menu
            holds the outward-facing things: <em>Present</em> opens the
            full-screen readout for QBRs and updates live as confirmations land
            in the room; the <em>Weekly report</em> is the share-as-you-go PDF,
            the <em>Final report</em> the complete engagement record.</li>
          <li><strong>Close.</strong> The closing card at the bottom of the
            scorecard walks both sides through it: you issue the final report
            (an immutable archived copy), the customer formally accepts it by
            typed signature against that exact document, then set the engagement
            to Closed. Closed engagements go read-only; the record stays
            trustworthy.</li>
        </ol>
      </div>

      <h2>On a phone</h2>
      <div className="card">
        <p style={{ marginTop: 0, marginBottom: 0 }}>
          <strong>The app is built for the customer to confirm from the room, on
          their phone.</strong> Below tablet width the rail becomes a bottom tab
          bar with a More menu, tables become tappable cards, and detail opens
          full-screen — so a customer can open a requirement, read what was
          shown, and confirm it while the demo is still on screen. On a laptop
          those same panels open as centered dialogs.
        </p>
      </div>

      <h2>Across engagements</h2>
      <div className="card">
        <p style={{ marginTop: 0 }}>
          <strong>Insights (rail) answers what no spreadsheet process could:</strong>{" "}
          where the fit → demonstrated → confirmed funnel narrows, which
          capability areas keep going unconfirmed, the follow-up queue of
          demonstrated-but-unsigned work, and how closed engagements ended.
          The Library holds proven requirements and stories to reuse piecemeal;
          the Access tab links the Salesforce opportunity (staff-only —{" "}
          <code>tools/opp</code> looks up the id).
        </p>
      </div>

      <h2>Who sees what</h2>
      <div className="card">
        <p style={{ marginTop: 0 }}>
          <strong>Assume the customer reads everything on the engagement
          except Elastic-only notes.</strong> Those notes never reach them —
          not in the app, the report, search, or the copilot's briefs.
        </p>
        <ul style={{ marginBottom: 0 }}>
          <li><strong>Operators</strong> see only engagements they are members of,
            plus the shared surfaces: Templates, Library, Insights.</li>
          <li><strong>Read-only staff</strong> (leadership) see every engagement
            and Insights and can change nothing anywhere.</li>
          <li><strong>On each engagement</strong>, membership carries its own
            role: <em>owners</em> manage the engagement itself (membership,
            lifecycle, logo, opportunity), <em>contributors</em> edit its
            content, <em>observers</em> read. Set these on the Access tab.</li>
          <li><strong>Admins</strong> see everything, manage users and roles, and
            can read the full audit log on the Admin page.</li>
          <li><strong>Customers</strong> see their one engagement: the scorecard
            you see, requirements, schedule, evidence. A <em>signatory</em>
            confirms requirements and formally accepts the final report; a
            <em>viewer</em> reads and comments. Invited customers arrive as
            signatories — demote the extra readers on the Access tab.</li>
        </ul>
      </div>

    </div>
  );
}
