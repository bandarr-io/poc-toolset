import { useEffect, useState } from "react";
import { api, type Insights } from "./api";

/**
 * The cross-engagement view. Every closed engagement is structured data, and
 * these are the questions the old spreadsheets could never answer: how the
 * fit / demonstrated / confirmed funnel narrows, which capability areas keep
 * going unconfirmed, how engagements end. All numbers are computed server-side
 * over exactly the engagements this viewer can see.
 */
export function InsightsPanel() {
  const [ins, setIns] = useState<Insights | null>(null);
  const [err, setErr] = useState("");

  useEffect(() => {
    api.insights().then(setIns)
      .catch((e) => setErr(e instanceof Error ? e.message : "Could not load insights"));
  }, []);

  if (err) return <div className="err">{err}</div>;
  if (!ins) return <p className="muted">Loading…</p>;

  const pct = (n: number, of: number) => (of > 0 ? Math.round((100 * n) / of) : 0);

  return (
    <>
      <h1>Insights</h1>
      <p className="muted small" style={{ marginTop: -8 }}>
        Across the {ins.engagements === 1 ? "engagement" : "engagements"} you can
        see. Templates are excluded; every number is computed from the live rows.
      </p>

      <div className="card row" style={{ gap: 28, flexWrap: "wrap" }}>
        <Big label="Engagements" value={ins.engagements} />
        <Big label="Active" value={ins.active} />
        <Big label="Closed" value={ins.closed} />
        {ins.closed > 0 && <Big label="Avg days to close" value={ins.avg_days_to_close} />}
      </div>

      <h2>The funnel</h2>
      <p className="muted small">
        Three independent states, portfolio-wide. Where the numbers step down is
        where engagements stall: fit that never gets demonstrated, demos that
        never get confirmed.
      </p>
      <div className="card row" style={{ gap: 28, flexWrap: "wrap" }}>
        <Big label="Requirements" value={ins.requirements} />
        <Big label="Elastic meets" value={ins.fit_meets} of={ins.requirements} />
        <Big label="Demonstrated" value={ins.demonstrated} of={ins.requirements} />
        <Big label="Customer confirmed" value={ins.confirmed} of={ins.requirements} />
        {ins.rejected > 0 && <Big label="Rejected" value={ins.rejected} of={ins.requirements} bad />}
      </div>

      {ins.closed > 0 && (
        <>
          <h2>Closed-engagement outcomes</h2>
          <div className="card row" style={{ gap: 12 }}>
            <span className="pill ok">{ins.outcome_pass} passed</span>
            <span className="pill bad">{ins.outcome_fail} failed</span>
            <span className="pill warn">{ins.outcome_unsettled} closed unsettled</span>
            <span className="muted small grow">
              By the scorecard rule: key requirements only.
            </span>
          </div>
        </>
      )}

      <h2>By capability area</h2>
      <div className="tablewrap card" style={{ padding: 0 }}>
        <table>
          <thead>
            <tr>
              <th>Section</th><th>Engagements</th><th>Requirements</th>
              <th>Confirmed</th><th>Rejected</th><th>Confirm rate</th>
            </tr>
          </thead>
          <tbody>
            {ins.sections.map((s) => (
              <tr key={s.name}>
                <td><strong>{s.name}</strong></td>
                <td>{s.engagements}</td>
                <td>{s.total}</td>
                <td>{s.confirmed}</td>
                <td style={{ color: s.rejected > 0 ? "var(--bad)" : undefined }}>{s.rejected}</td>
                <td>{pct(s.confirmed, s.total)}%</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <h2>Recurring asks</h2>
      <p className="muted small">
        Requirements that appear in more than one engagement — what customers
        keep asking Elastic to prove, and whether it keeps landing. This is the
        product-feedback loop.
      </p>
      {ins.capabilities.length === 0 ? (
        <p className="muted">
          Nothing recurs yet. This table fills in as more engagements run —
          templates make capabilities comparable across them.
        </p>
      ) : (
        <div className="tablewrap card" style={{ padding: 0 }}>
          <table>
            <thead>
              <tr><th>Capability</th><th>Engagements</th><th>Confirmed</th><th>Rejected</th></tr>
            </thead>
            <tbody>
              {ins.capabilities.map((c) => (
                <tr key={c.capability}>
                  <td>{c.capability}</td>
                  <td>{c.engagements}</td>
                  <td>{c.confirmed}</td>
                  <td style={{ color: c.rejected > 0 ? "var(--bad)" : undefined }}>{c.rejected}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </>
  );
}

function Big({ label, value, of, bad }: { label: string; value: number; of?: number; bad?: boolean }) {
  return (
    <div>
      <div className="muted" style={{ fontSize: 11 }}>{label}</div>
      <div style={{ fontSize: 22, fontWeight: 650, color: bad ? "var(--bad)" : undefined }}>
        {value}
        {of !== undefined && <span className="muted" style={{ fontSize: 14, fontWeight: 400 }}> / {of}</span>}
      </div>
    </div>
  );
}
