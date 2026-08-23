import { useEffect, useState } from "react";
import { api, type AuditRow, type POC } from "./api";

/**
 * The global audit view: every recorded event, auth included, newest first.
 * This is a read of the record, deliberately plain -- timestamps, actors,
 * actions, and the raw detail. Filter matches action or actor email.
 */
export function AuditSection({ pocs }: { pocs: POC[] }) {
  const [events, setEvents] = useState<AuditRow[]>([]);
  const [q, setQ] = useState("");
  const [err, setErr] = useState("");
  const [done, setDone] = useState(false);
  const pocName = new Map(pocs.map((p) => [p.id, p.customer_name]));

  const load = (query: string, before?: number) =>
    api.listAudit(query, before)
      .then((es) => {
        setDone(es.length < 50);
        setEvents((xs) => (before ? [...xs, ...es] : es));
      })
      .catch((e) => setErr(e instanceof Error ? e.message : "Could not load audit events"));

  useEffect(() => { void load(q); }, [q]);

  return (
    <>
      <h2>Audit activity</h2>
      <p className="muted small">
        Everything the app records — sign-ins and failures included. The log is
        append-only; what happened stays what happened.
      </p>
      {err && <div className="err">{err}</div>}
      <div className="row" style={{ marginBottom: 10 }}>
        <input placeholder="Filter by action or email, e.g. auth.login or @leidos" style={{ width: 320 }}
          value={q} onChange={(e) => setQ(e.target.value)} />
      </div>
      <div className="tablewrap card" style={{ padding: 0 }}>
        <table>
          <thead>
            <tr><th>When</th><th>Who</th><th>Action</th><th>Engagement</th><th>Detail</th><th>IP</th></tr>
          </thead>
          <tbody>
            {events.map((e) => (
              <tr key={e.id}>
                <td className="small" style={{ whiteSpace: "nowrap" }}>
                  {new Date(e.occurred_at).toLocaleString()}
                </td>
                <td className="small">{e.actor_email || "—"}</td>
                <td>
                  <span className="small" style={{
                    fontFamily: "var(--font-mono)",
                    color: e.action.includes("failed") || e.action.includes("rate_limited")
                      ? "var(--bad)" : undefined,
                  }}>
                    {e.action}
                  </span>
                </td>
                <td className="small">{pocName.get(e.poc_id) ?? (e.poc_id ? "(deleted)" : "—")}</td>
                <td className="small muted" style={{ maxWidth: 320, overflow: "hidden", textOverflow: "ellipsis" }}>
                  {summarize(e.detail)}
                </td>
                <td className="small muted" style={{ fontFamily: "var(--font-mono)" }}>{e.ip || "—"}</td>
              </tr>
            ))}
            {events.length === 0 && (
              <tr><td colSpan={6} className="muted">Nothing matches.</td></tr>
            )}
          </tbody>
        </table>
      </div>
      {!done && events.length > 0 && (
        <button style={{ marginTop: 10 }}
          onClick={() => load(q, events[events.length - 1].id)}>
          Load older events
        </button>
      )}
    </>
  );
}

function summarize(detail: Record<string, unknown>): string {
  const parts = Object.entries(detail ?? {})
    .filter(([, v]) => v !== null && v !== "")
    .map(([k, v]) => `${k}: ${typeof v === "string" ? v : JSON.stringify(v)}`);
  return parts.join(" · ");
}
