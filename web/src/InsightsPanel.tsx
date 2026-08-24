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
      <h1 className="insights-title">Insights</h1>
      <p className="muted small">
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
      <div className="card">
        <div className="row funnel-stats">
          <Big label="Requirements" value={ins.requirements} />
          <Big label="Elastic meets" value={ins.fit_meets} of={ins.requirements} />
          <Big label="Demonstrated" value={ins.demonstrated} of={ins.requirements} />
          <Big label="Customer confirmed" value={ins.confirmed} of={ins.requirements} />
          {ins.rejected > 0 && <Big label="Rejected" value={ins.rejected} of={ins.requirements} bad />}
          {ins.avg_days_to_confirm > 0 && <Big label="Avg days shown→confirmed" value={ins.avg_days_to_confirm} />}
        </div>
        <div>
          <FunnelBar label="Elastic meets" value={ins.fit_meets} of={ins.requirements} color="var(--accent)" />
          <FunnelBar label="Demonstrated" value={ins.demonstrated} of={ins.requirements} color="var(--accent)" />
          <FunnelBar label="Confirmed" value={ins.confirmed} of={ins.requirements} color="var(--ok)" />
        </div>
      </div>

      <div className="insight-pair">
        <div className="insight-col">
          <h2>The follow-up queue</h2>
          <p className="muted small">
            Demonstrated work still awaiting confirmation on active engagements,
            by how long it has waited. The right-hand buckets are where technical
            wins quietly die — chase those first.
          </p>
          <div className="card row" style={{ gap: 12, flexWrap: "wrap" }}>
            <AgeBucket label="≤ 1 week" n={ins.aging_week1} tone="ok" />
            <AgeBucket label="1–2 weeks" n={ins.aging_week2} tone="warn" />
            <AgeBucket label="2–4 weeks" n={ins.aging_month} tone="warn" />
            <AgeBucket label="over a month" n={ins.aging_stale} tone="bad" />
          </div>
        </div>
        {ins.weekly.length > 1 && (
          <div className="insight-col">
            <h2>Weekly motion</h2>
            <p className="muted small">
              Demonstrations (blue) against confirmations (teal), last 12 weeks.
              A widening gap means engagements are showing more than customers
              are agreeing to — the stall signal.
            </p>
            <div className="card"><WeeklyChart weeks={ins.weekly} /></div>
          </div>
        )}
      </div>

      <h2>By customer priority</h2>
      <div className="tablewrap card" style={{ padding: 0 }}>
        <table>
          <thead>
            <tr><th>Priority</th><th>Requirements</th><th>Confirmed</th><th>Rejected</th><th>Confirm rate</th></tr>
          </thead>
          <tbody>
            {ins.by_priority.map((p) => (
              <tr key={p.priority}>
                <td style={{ textTransform: "capitalize" }}><strong>{p.priority}</strong></td>
                <td>{p.total}</td>
                <td>{p.confirmed}</td>
                <td style={{ color: p.rejected > 0 ? "var(--bad)" : undefined }}>{p.rejected}</td>
                <td>{pct(p.confirmed, p.total)}%</td>
              </tr>
            ))}
          </tbody>
        </table>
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


function FunnelBar({ label, value, of, color }: { label: string; value: number; of: number; color: string }) {
  const w = of > 0 ? Math.max(1, Math.round((100 * value) / of)) : 0;
  return (
    <div className="row small" style={{ alignItems: "center", padding: "2px 0" }}>
      <span className="muted" style={{ width: 110, flexShrink: 0 }}>{label}</span>
      <div style={{ flexGrow: 1, height: 12, background: "var(--bg-subtle)", borderRadius: "var(--radius)", overflow: "hidden" }}>
        <div style={{ width: `${w}%`, height: "100%", background: color, borderRadius: "var(--radius)", transition: "width 400ms ease" }} />
      </div>
      <span style={{ width: 40, textAlign: "right" }}>{value}</span>
    </div>
  );
}

function AgeBucket({ label, n, tone }: { label: string; n: number; tone: "ok" | "warn" | "bad" }) {
  const dim = n === 0;
  return (
    <div style={{
      padding: "10px 16px", borderRadius: "var(--radius)", minWidth: 110,
      background: dim ? "var(--bg-subtle)" : `color-mix(in srgb, var(--${tone}) 12%, var(--bg))`,
      border: `1px solid ${dim ? "var(--border)" : `color-mix(in srgb, var(--${tone}) 40%, var(--bg))`}`,
    }}>
      <div style={{ fontSize: 22, fontWeight: 650, color: dim ? "var(--text-dim)" : undefined }}>{n}</div>
      <div className="muted" style={{ fontSize: 11 }}>{label}</div>
    </div>
  );
}

/** Hand-rolled SVG (no chart library, per the frontend rule): paired weekly
 *  bars, demonstrations in Elastic Blue and confirmations in the ok teal. */
function WeeklyChart({ weeks }: { weeks: { week_start: string; demonstrated: number; confirmed: number }[] }) {
  const W = 720, H = 150, pad = 24;
  const max = Math.max(1, ...weeks.map((w) => Math.max(w.demonstrated, w.confirmed)));
  const group = (W - pad * 2) / weeks.length;
  const bw = Math.min(18, group / 2.6);
  const y = (n: number) => H - 22 - ((H - 40) * n) / max;
  return (
    <svg viewBox={`0 0 ${W} ${H}`} style={{ width: "100%", height: "auto", display: "block" }}
      role="img" aria-label="Weekly demonstrations and confirmations">
      {weeks.map((w, i) => {
        const x0 = pad + i * group + group / 2;
        return (
          <g key={w.week_start}>
            {w.demonstrated > 0 && (
              <rect x={x0 - bw - 1} y={y(w.demonstrated)} width={bw} rx={2}
                height={H - 22 - y(w.demonstrated)} fill="var(--accent)" />
            )}
            {w.confirmed > 0 && (
              <rect x={x0 + 1} y={y(w.confirmed)} width={bw} rx={2}
                height={H - 22 - y(w.confirmed)} fill="var(--ok)" />
            )}
            {w.demonstrated > 0 && (
              <text x={x0 - bw / 2 - 1} y={y(w.demonstrated) - 3} textAnchor="middle"
                fontSize={9} fill="var(--text-dim)">{w.demonstrated}</text>
            )}
            {w.confirmed > 0 && (
              <text x={x0 + bw / 2 + 1} y={y(w.confirmed) - 3} textAnchor="middle"
                fontSize={9} fill="var(--text-dim)">{w.confirmed}</text>
            )}
            <text x={x0} y={H - 8} textAnchor="middle" fontSize={9} fill="var(--text-dim)">
              {w.week_start.slice(5)}
            </text>
          </g>
        );
      })}
      <line x1={pad} y1={H - 22} x2={W - pad} y2={H - 22} stroke="var(--border)" />
    </svg>
  );
}
