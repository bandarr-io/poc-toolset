import { isElastic, type User } from "./api";

/**
 * The user guide, in the app where users actually are. Static by design:
 * when behavior changes, this page changes in the same commit.
 */
export default function GuidePanel({ user }: { user: User }) {
  const staff = isElastic(user);
  return (
    <div style={{ maxWidth: 860 }}>
      <h1>How this tool works</h1>
      <p className="muted">
        A POC engagement, run end to end: the requirements you and the customer
        agreed to test, the demos that prove them, the customer's own
        confirmations, and a report of record at the end.
      </p>

      <h2>The three states of a requirement</h2>
      <div className="card">
        <p style={{ marginTop: 0 }}>
          Every requirement tracks three independent facts. The spreadsheet this
          tool replaced collapsed them into one column, and that is precisely
          the failure it exists to prevent:
        </p>
        <ul>
          <li><strong>Fit</strong> — <em>can Elastic do this?</em> A statement about
            the product. It travels when an engagement is cloned.</li>
          <li><strong>Demonstrated</strong> — <em>did we actually show it?</em> Set
            automatically when a demo covering the requirement is marked
            delivered, with the date.</li>
          <li><strong>Customer confirmation</strong> — <em>did the customer agree?</em>{" "}
            Only the customer (or staff on their behalf) sets this, and it is
            recorded with who and when. This is the fact the engagement exists
            to produce.</li>
        </ul>
        <p className="small muted" style={{ marginBottom: 0 }}>
          "Meets" without "demonstrated" is a claim. "Demonstrated" without
          "confirmed" is a demo. Only all three together win engagements.
        </p>
      </div>

      <h2>Key requirements vs. priority</h2>
      <div className="card">
        <p style={{ marginTop: 0 }}>
          These look similar and are deliberately different:
        </p>
        <ul>
          <li><strong>Priority</strong> (Critical, High, …) is the <em>customer's </em>
            statement of how much they care. Many requirements will be Critical.</li>
          <li><strong>Key Req</strong> is the <em>agreed pass/fail bar</em>: the small
            set — usually three to six — that both sides accept as the definition
            of "the POC succeeded." The engagement's verdict (Pass / Open / Fail on
            the scorecard, the portfolio, and the report) is computed from key
            requirements only. A rejected non-key requirement does not fail the
            engagement; a rejected key requirement does.</li>
        </ul>
        <p className="small muted" style={{ marginBottom: 0 }}>
          Key requirements are normally a subset of the customer's High/Critical
          items — the app shows a ⚠ hint when one is rated lower, since that
          usually means a stale priority or an over-wide bar.
        </p>
      </div>

      <h2>Use cases: the stories</h2>
      <div className="card">
        <p style={{ marginTop: 0 }}>
          Requirements are the score; use cases are the narrative — the story you
          tell one customer team about why Elastic fits their world. Link each use
          case to the requirements it exercises and the report prints the story
          with its evidence ("Exercises 4 requirements, 1 confirmed").
        </p>
        <p className="small muted" style={{ marginBottom: 0 }}>
          Refs carry hierarchy: 1.0 is a story, 1.1 a sub-point beneath it,
          1.1.1 beneath that. Type the ref you mean, or use "+ Sub-point".
        </p>
      </div>

      {staff && (
        <>
          <h2>Running an engagement, start to finish</h2>
          <div className="card">
            <ol style={{ marginTop: 0, paddingLeft: 20, lineHeight: 1.7 }}>
              <li><strong>Create</strong> it on the Engagements page — or <strong>clone</strong> a
                previous one (product facts travel; dates, confirmations, and internal
                notes never do), or pull proven items from the <strong>Library</strong>.</li>
              <li><strong>Author</strong>: Sections → Requirements (set Fit, priority,
                teams, mark the Key Reqs) → Use cases → link them.</li>
              <li><strong>Invite</strong> people on the Admin page — teammates as
                Operators, customer engineers as Customers (pinned to this
                engagement). Add teammates to the engagement on the <strong>Access</strong> tab.</li>
              <li><strong>Run</strong>: schedule demos and tick the requirements each
                covers — marking a demo delivered stamps them demonstrated.
                Track blockers as action items with an owner side. Attach evidence
                (screenshots, recordings, PDFs) to requirements and demos.</li>
              <li><strong>Sync weekly</strong>: the Sync tab is the call agenda —
                blocked, overdue, and the shown-but-unconfirmed queue that decides
                the engagement. "Copy weekly digest" pastes it into email or Slack.</li>
              <li><strong>Confirm</strong>: the customer signs in and confirms
                requirements themselves. That attribution is the record.</li>
              <li><strong>Close</strong>: download the PDF, and <strong>Archive a copy</strong> —
                the archived report is the immutable record of what was handed over.
                Then set the engagement to Closed.</li>
            </ol>
          </div>

          <h2>Who sees what</h2>
          <div className="card">
            <ul style={{ marginTop: 0 }}>
              <li><strong>Operators</strong> see only engagements they are members of
                (Access tab). <strong>Admins</strong> see everything and manage users.</li>
              <li><strong>Customers</strong> see exactly their engagement: the same
                scorecard numbers you see, requirements, schedule, use cases, and
                evidence. They can comment and confirm — nothing else.</li>
              <li><strong>Elastic-only notes</strong> on a requirement never reach a
                customer: not in the app, not in the report, not through search.
                Everything else on the engagement, assume they can read.</li>
            </ul>
          </div>
        </>
      )}

      {!staff && (
        <>
          <h2>What you can do here</h2>
          <div className="card">
            <ul style={{ marginTop: 0 }}>
              <li>Watch the scorecard — the same numbers the Elastic team sees.</li>
              <li><strong>Confirm or reject requirements</strong> once they have been
                demonstrated to your team. Your confirmation is recorded with your
                name and the date — it is the engagement's real progress.</li>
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
