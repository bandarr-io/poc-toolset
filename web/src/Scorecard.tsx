import { useEffect, useState } from "react";
import { useNarrow } from "./mobile";
import { api, isElastic, LABEL, PRIORITY_OPTIONS, type ReportMeta, type Scorecard as SC, type Signoff, type User, type Verdict } from "./api";

/**
 * The Overall Metrics sheet, computed. Every number here comes from the server
 * aggregate on each load -- nothing is stored, and nothing is derived from
 * whichever rows the requirements table happens to have in memory.
 */
export default function Scorecard({ pocId, user }: { pocId: string; user: User }) {
  const [sc, setSC] = useState<SC | null>(null);
  const [reports, setReports] = useState<ReportMeta[]>([]);
  const [signoffs, setSignoffs] = useState<Signoff[]>([]);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");

  useEffect(() => {
    api.scorecard(pocId).then(setSC).catch((e) => setErr(e.message));
    api.listReports(pocId).then(setReports).catch(() => {});
    api.listSignoffs(pocId).then(setSignoffs).catch(() => {});
  }, [pocId]);

  async function archive() {
    setBusy(true);
    setErr("");
    try {
      await api.archiveReport(pocId);
      setReports(await api.listReports(pocId));
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Could not archive the report");
    } finally {
      setBusy(false);
    }
  }

  // Hooks before any early return -- a conditional hook is React error #310.
  const narrow = useNarrow();

  if (err) return <div className="err">{err}</div>;
  if (!sc) return <p className="muted">Loading…</p>;

  const t = sc.totals;
  return (
    <>
      <div className="row" style={{ marginBottom: 12 }}>
        <span className="grow" />
        {/* A plain link, not fetch(): the browser handles the download and the
            Content-Disposition filename, and the session cookie rides along. */}
        {isElastic(user) && (
          <button onClick={() => { window.location.hash = `/pocs/${pocId}/readout`; }}
            title="Full-screen scorecard for QBRs and readouts. Updates live; Esc exits.">
            Present
          </button>
        )}
        <a className="button-link" href={`/api/pocs/${pocId}/report.pdf`}>
          Report (PDF)
        </a>
        <a className="button-link" href={`/api/pocs/${pocId}/report.pdf?final=1`}
          title="The complete engagement record: full chronology, all discussion, completed work included">
          Final report (PDF)
        </a>
      </div>


      {reports.length > 0 && (
        <div className="card">
          <div className="small muted" style={{ textTransform: "uppercase", letterSpacing: 1, fontSize: 10, marginBottom: 8 }}>
            Archived reports — the record of what was handed over
          </div>
          {reports.map((m) => (
            <div className="row small" key={m.id} style={{ padding: "3px 0" }}>
              <a href={`/api/pocs/${pocId}/reports/${m.id}/pdf`}>
                {new Date(m.created_at).toLocaleString()}
              </a>
              <span className="muted">by {m.generated_by}</span>
              <span className={"pill " + (m.verdict === "pass" ? "ok" : m.verdict === "fail" ? "bad" : "warn")}>
                {LABEL[m.verdict] ?? m.verdict}
              </span>
              <span className="muted" style={{ fontFamily: "var(--font-mono)", fontSize: 10 }}>
                {m.sha256.slice(0, 12)}
              </span>
            </div>
          ))}
        </div>
      )}

      {signoffs.map((so) => (
        <div className="card row" key={so.id}
          style={{ borderLeft: "3px solid var(--ok)", background: "color-mix(in srgb, var(--ok) 8%, var(--bg))" }}>
          <span className="pill ok">FORMALLY ACCEPTED</span>
          <span className="grow">
            by <strong>{so.signer_name}</strong> on {new Date(so.created_at).toLocaleDateString()}
            <span className="muted small"> · signed “{so.typed_signature}”</span>
            {so.note && <div className="small muted">{so.note}</div>}
          </span>
        </div>
      ))}

      <VerdictBanner v={sc.universal.verdict} confirmed={sc.universal.confirmed} total={sc.universal.total} />

      <div className="card row" style={{ gap: 28, flexWrap: "wrap" }}>
        <Big label="Requirements" value={t.requirements} />
        <Big label="Elastic meets" value={t.fit_meets} of={t.requirements} />
        <Big label="Demonstrated" value={t.demonstrated} of={t.requirements} />
        <Big label="Customer confirmed" value={t.confirmed} of={t.requirements} />
        {t.rejected > 0 && <Big label="Rejected" value={t.rejected} of={t.requirements} bad />}
        <Big label="Reviewed internally" value={t.reviewed} of={t.requirements} />
      </div>

      <h2>By section</h2>
      {narrow ? (
        <div className="card">
          {sc.sections.map((s) => (
            <div className="stackitem" key={s.section_id}>
              <div className="row small" style={{ gap: 8 }}>
                <strong className="grow">{s.name}</strong>
                <span className="muted">{s.confirmed} / {s.total} confirmed</span>
              </div>
              {s.rejected > 0 && <span className="pill bad">{s.rejected} rejected</span>}
              <div style={{ marginTop: 6 }}>
                <Bar done={s.confirmed} shown={s.demonstrated} total={s.total} />
              </div>
            </div>
          ))}
          {sc.sections.length === 0 && <p className="muted small">No sections yet.</p>}
        </div>
      ) : (
      <div className="tablewrap">
        <table>
          <thead>
            <tr>
              <th>Section</th><th style={{ width: 70 }}>Total</th>
              <th style={{ width: 110 }}>Meets</th><th style={{ width: 110 }}>Shown</th>
              <th style={{ width: 110 }}>Confirmed</th><th style={{ width: 200 }}>Progress</th>
            </tr>
          </thead>
          <tbody>
            {sc.sections.map((s) => (
              <tr key={s.section_id}>
                <td>{s.name}</td>
                <td>{s.total}</td>
                <td>{fraction(s.fit_meets, s.total)}</td>
                <td>{fraction(s.demonstrated, s.total)}</td>
                <td>
                  {fraction(s.confirmed, s.total)}
                  {s.rejected > 0 && <span className="pill bad" style={{ marginLeft: 6 }}>{s.rejected} rejected</span>}
                </td>
                <td><Bar done={s.confirmed} shown={s.demonstrated} total={s.total} /></td>
              </tr>
            ))}
            {sc.sections.length === 0 && (
              <tr><td colSpan={6} className="muted">No sections yet.</td></tr>
            )}
          </tbody>
        </table>
      </div>
      )}

      <div className="row" style={{ gap: 16, alignItems: "flex-start", flexWrap: "wrap" }}>
        <div className="grow" style={{ minWidth: 280 }}>
          <h2>By customer priority</h2>
          <div className="tablewrap">
            <table style={{ minWidth: 0 }}>
              <thead><tr><th>Priority</th><th style={{ width: 80 }}>Count</th></tr></thead>
              <tbody>
                {PRIORITY_OPTIONS.filter((p) => sc.by_priority[p]).reverse().map((p) => (
                  <tr key={p}><td>{LABEL[p]}</td><td>{sc.by_priority[p]}</td></tr>
                ))}
                {Object.keys(sc.by_priority).length === 0 && (
                  <tr><td colSpan={2} className="muted">Nothing yet.</td></tr>
                )}
              </tbody>
            </table>
          </div>
        </div>

        <div className="grow" style={{ minWidth: 320 }}>
          <h2>By team</h2>
          <div className="tablewrap">
            <table style={{ minWidth: 0 }}>
              <thead>
                <tr><th style={{ width: 70 }}>Code</th><th>Team</th><th style={{ width: 80 }}>Reqs</th><th style={{ width: 110 }}>Confirmed</th></tr>
              </thead>
              <tbody>
                {sc.by_team.map((t) => (
                  <tr key={t.code}>
                    <td><code>{t.code}</code></td>
                    <td>{t.name}</td>
                    <td>{t.total}</td>
                    <td>{fraction(t.confirmed, t.total)}</td>
                  </tr>
                ))}
                {sc.by_team.length === 0 && (
                  <tr><td colSpan={4} className="muted">No teams yet.</td></tr>
                )}
              </tbody>
            </table>
          </div>
        </div>
      </div>

      <SignoffCard
        pocId={pocId} user={user} reports={reports} signoffs={signoffs}
        busy={busy} onIssue={archive}
        onSigned={(so) => setSignoffs((xs) => [...xs, so])}
      />

    </>
  );
}

function VerdictBanner({ v, confirmed, total }: { v: Verdict; confirmed: number; total: number }) {
  const copy: Record<Verdict, { title: string; body: string; cls: string }> = {
    pass: {
      title: "Pass",
      body: `All ${total} requirements that decide this engagement are confirmed by the customer.`,
      cls: "ok",
    },
    fail: {
      title: "Fail",
      body: "The customer rejected at least one of the requirements that decide this engagement.",
      cls: "bad",
    },
    pending: {
      title: "Open",
      body: `${confirmed} of ${total} deciding requirements confirmed. The outcome is not settled.`,
      cls: "warn",
    },
    undefined: {
      title: "No pass/fail bar set",
      body: "Mark the requirements that decide the outcome with the Key column to get a verdict.",
      cls: "",
    },
  };
  const c = copy[v];
  return (
    <div className="card row" style={{ gap: 14 }}>
      <span className={`pill ${c.cls}`} style={{ fontSize: 13, padding: "4px 12px" }}>{c.title}</span>
      <span className="muted">{c.body}</span>
    </div>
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

function fraction(n: number, of: number) {
  if (of === 0) return <span className="muted">—</span>;
  return <>{n} <span className="muted small">/ {of}</span></>;
}

/** Confirmed fills solid; demonstrated-but-unconfirmed shows as a lighter band. */
function Bar({ done, shown, total }: { done: number; shown: number; total: number }) {
  if (total === 0) return <span className="muted">—</span>;
  const pct = (n: number) => `${Math.round((n / total) * 100)}%`;
  return (
    <div style={{ height: 8, background: "var(--bg-subtle)", borderRadius: 999, overflow: "hidden", border: "1px solid var(--border)" }}>
      <div style={{ width: pct(Math.max(shown, done)), height: "100%", background: "var(--border-strong)" }}>
        <div style={{ width: total ? `${(done / Math.max(shown, done, 1)) * 100}%` : 0, height: "100%", background: "var(--ok)" }} />
      </div>
    </div>
  );
}




/**
 * The closing flow, in one card, state-driven so each side always sees where
 * things stand and what happens next:
 *
 *   no archive yet     staff: step 1 "issue the record" with the button;
 *                      customer: "not issued yet, you'll accept it here"
 *   issued, unsigned   staff: issued + waiting on the customer;
 *                      customer: review link + inline type-name-to-accept
 *   latest signed      the card yields to the FORMALLY ACCEPTED banners
 */
function SignoffCard({ pocId, user, reports, signoffs, busy, onIssue, onSigned }: {
  pocId: string; user: User; reports: ReportMeta[]; signoffs: Signoff[];
  busy: boolean; onIssue: () => void; onSigned: (so: Signoff) => void;
}) {
  const [name, setName] = useState("");
  const [note, setNote] = useState("");
  const [err, setErr] = useState("");
  const [signing, setSigning] = useState(false);

  const staff = isElastic(user);
  const latest = reports[0];
  const latestSigned = !!latest && signoffs.some((so) => so.report_id === latest.id);
  if (latestSigned) return null;

  const stepStyle = { display: "flex", gap: 10, alignItems: "baseline", padding: "4px 0" } as const;
  const num = (n: number, done: boolean) => (
    <span className={"pill " + (done ? "ok" : "")} style={{ flexShrink: 0 }}>{done ? "✓" : n}</span>
  );

  async function sign(e: React.FormEvent) {
    e.preventDefault();
    setSigning(true); setErr("");
    try {
      onSigned(await api.signReport(pocId, latest.id, name, note));
    } catch (x) {
      setErr(x instanceof Error ? x.message : "Could not record the sign-off");
      setSigning(false);
    }
  }

  if (staff) {
    return (
      <div className="card">
        <h2 style={{ marginTop: 0 }}>Closing this engagement</h2>
        <div style={stepStyle}>
          {num(1, reports.length > 0)}
          <span className="grow">
            <strong>Issue the final report.</strong>{" "}
            {reports.length > 0 ? (
              <span className="muted small">
                Issued {new Date(latest.created_at).toLocaleString()} · checksum{" "}
                <span style={{ fontFamily: "var(--font-mono)" }}>{latest.sha256.slice(0, 12)}</span>.
                Re-issuing replaces what the customer is asked to sign.
              </span>
            ) : (
              <span className="muted small">
                Freezes the complete record as of now — this is the document the customer accepts.
              </span>
            )}
          </span>
          <button className={reports.length === 0 ? "primary" : ""} disabled={busy} onClick={onIssue}>
            {busy ? "Issuing…" : reports.length > 0 ? "Re-issue" : "Issue final report"}
          </button>
        </div>
        <div style={stepStyle}>
          {num(2, false)}
          <span className="grow">
            <strong>Customer formally accepts.</strong>{" "}
            <span className="muted small">
              {reports.length > 0
                ? "Waiting: any customer account on this engagement now sees the acceptance control on their Scorecard tab."
                : "Once issued, customer accounts get a review-and-accept control right here."}
            </span>
          </span>
        </div>
      </div>
    );
  }

  // Customer view.
  if (!latest) {
    return (
      <div className="card small muted">
        The final engagement report has not been issued yet. When it is, you will
        review and formally accept it here.
      </div>
    );
  }
  return (
    <form className="card" onSubmit={sign}
      style={{ borderLeft: "3px solid var(--accent)" }}>
      <h2 style={{ marginTop: 0 }}>Formal acceptance</h2>
      <p className="small" style={{ marginTop: 0 }}>
        The final engagement report was issued {new Date(latest.created_at).toLocaleDateString()}.{" "}
        <a href={`/api/pocs/${pocId}/reports/${latest.id}/pdf`}><strong>Review the report (PDF)</strong></a>,
        then type your full name below to accept it on your organization's behalf.
        <span className="muted"> Signing is recorded against this exact document
        (checksum <span style={{ fontFamily: "var(--font-mono)" }}>{latest.sha256.slice(0, 12)}</span>) and cannot be undone.</span>
      </p>
      {err && <div className="err">{err}</div>}
      <div className="row">
        <input placeholder="Type your full name to sign" style={{ width: 260 }}
          value={name} onChange={(e) => setName(e.target.value)} />
        <input placeholder="Note (optional)" className="grow"
          value={note} onChange={(e) => setNote(e.target.value)} />
        <button className="primary" disabled={signing || !name.trim()}>
          {signing ? "Signing…" : "Formally accept"}
        </button>
      </div>
    </form>
  );
}
