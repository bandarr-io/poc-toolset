import { useEffect, useState } from "react";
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
        {isElastic(user) && (
          <button disabled={busy} onClick={archive}
            title="Generates the complete final report as of now and stores it as the immutable record of what was handed over">
            {busy ? "Archiving…" : "Archive a copy"}
          </button>
        )}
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
      {user.role === "customer_user" && reports.length > 0 && (
        <SignoffForm pocId={pocId} latest={reports[0]}
          alreadySigned={signoffs.some((so) => so.report_id === reports[0].id)}
          onSigned={(so) => setSignoffs((xs) => [...xs, so])} />
      )}
      {isElastic(user) && signoffs.length === 0 && (
        <div className="card row small muted">
          {reports.length > 0
            ? "No formal acceptance yet. A customer account sees a “Formally accept…” control right here — that is where they sign off on receipt of the record."
            : "Formal acceptance needs something to accept: use “Archive a copy” to freeze the record, and the customer then gets a “Formally accept…” control right here to sign off on it."}
        </div>
      )}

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
 * The formal acceptance control: a customer signs the most recent archived
 * report by typing their name. Insert-only on the server; there is no unsign.
 * Only customers see this -- Elastic cannot accept on the customer's behalf.
 */
function SignoffForm({ pocId, latest, alreadySigned, onSigned }: {
  pocId: string; latest: ReportMeta; alreadySigned: boolean;
  onSigned: (so: Signoff) => void;
}) {
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [note, setNote] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);

  if (alreadySigned) return null;
  if (!open) {
    return (
      <div className="card row">
        <span className="grow muted small">
          The report archived {new Date(latest.created_at).toLocaleDateString()} is
          the formal record of this engagement. Signing confirms your organization
          accepts it as accurate.
        </span>
        <button className="primary" onClick={() => setOpen(true)}>Formally accept…</button>
      </div>
    );
  }

  async function sign(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true); setErr("");
    try {
      onSigned(await api.signReport(pocId, latest.id, name, note));
    } catch (x) {
      setErr(x instanceof Error ? x.message : "Could not record the sign-off");
      setBusy(false);
    }
  }

  return (
    <form className="card" onSubmit={sign}>
      {err && <div className="err">{err}</div>}
      <p className="small muted" style={{ marginTop: 0 }}>
        Typing your name below records your formal acceptance of the archived
        report of {new Date(latest.created_at).toLocaleDateString()} (checksum{" "}
        <span style={{ fontFamily: "var(--font-mono)" }}>{latest.sha256.slice(0, 12)}</span>).
        This cannot be undone.
      </p>
      <div className="row">
        <input autoFocus placeholder="Type your full name to sign" style={{ width: 260 }}
          value={name} onChange={(e) => setName(e.target.value)} />
        <input placeholder="Note (optional)" className="grow"
          value={note} onChange={(e) => setNote(e.target.value)} />
        <button className="primary" disabled={busy || !name.trim()}>
          {busy ? "Signing…" : "Sign"}
        </button>
        <button type="button" onClick={() => setOpen(false)}>Cancel</button>
      </div>
    </form>
  );
}
