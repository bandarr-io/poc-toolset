import { isElastic, type User } from "./api";

/**
 * The user guide, BLUF-structured: every section leads with the sentence that
 * changes what the reader does; support follows. Static by design -- when
 * behavior changes, this page changes in the same commit.
 */
export default function GuidePanel({ user }: { user: User }) {
  const staff = isElastic(user);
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

      {staff && (
        <>
          <h2>Running an engagement</h2>
          <div className="card">
            <ol style={{ marginTop: 0, paddingLeft: 20, lineHeight: 1.7 }}>
              <li><strong>Create or clone.</strong> Cloning carries product facts;
                dates, confirmations, and internal notes never travel. The Library
                holds proven requirements and stories from past engagements.</li>
              <li><strong>Author.</strong> Sections → requirements (fit, priority,
                teams, Key Reqs) → use cases → links.</li>
              <li><strong>Invite and grant access.</strong> Admin page: teammates as
                Operators, customer engineers as Customers (pinned to this
                engagement). Then add teammates on the Access tab — operators see
                only engagements they are members of.</li>
              <li><strong>Run.</strong> Schedule demos and tick the requirements each
                covers — delivery stamps them demonstrated. Track blockers as
                action items with an owner side. Attach evidence to requirements
                and demos.</li>
              <li><strong>Sync weekly.</strong> The Sync tab is the call agenda,
                worst first: blocked, overdue, then shown-but-unconfirmed — the
                queue that decides the engagement. "Copy weekly digest" pastes it
                into email or Slack.</li>
              <li><strong>Get confirmations.</strong> The customer signs in and
                confirms requirements themselves. Their name on the record is the
                point.</li>
              <li><strong>Close.</strong> "Archive a copy" stores the immutable
                report of record, then set the engagement to Closed. Archive, not
                delete, keeps the history.</li>
            </ol>
          </div>

          <h2>Who sees what</h2>
          <div className="card">
            <p style={{ marginTop: 0 }}>
              <strong>Assume the customer reads everything on the engagement
              except Elastic-only notes.</strong> Those notes never reach them —
              not in the app, the report, or search. Everything else does.
            </p>
            <ul style={{ marginBottom: 0 }}>
              <li><strong>Operators</strong> see only engagements they are members of
                (Access tab). <strong>Admins</strong> see everything and manage users.</li>
              <li><strong>Customers</strong> see their one engagement: the same
                scorecard you see, requirements, schedule, evidence. They comment
                and confirm — nothing else.</li>
            </ul>
          </div>
        </>
      )}

      {!staff && (
        <>
          <h2>What you can do here</h2>
          <div className="card">
            <p style={{ marginTop: 0 }}>
              <strong>When something has been demonstrated to your team, confirm
              or reject it</strong> — your confirmation, under your name and date,
              is the engagement's real progress. Everything else here supports
              that decision:
            </p>
            <ul style={{ marginBottom: 0 }}>
              <li>The scorecard shows the same numbers the Elastic team sees.</li>
              <li>Comment on any requirement to ask questions or record caveats.</li>
              <li>Open evidence files attached to requirements and demos.</li>
              <li>Download the report at any time from the scorecard.</li>
            </ul>
          </div>
        </>
      )}
    </div>
  );
}
