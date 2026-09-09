import { useEffect, useState } from "react";
import { useNarrow } from "./mobile";
import { api, type PortfolioPOC, type User, type Verdict } from "./api";

/**
 * The engagement index, with enough aggregate per row to answer "how is it
 * going" without opening anything -- the portfolio view. Closed and archived
 * engagements are hidden by default so the working list stays short.
 */
export default function POCList({
  user, canCreate, onOpen, onCreated,
}: { user: User; canCreate: boolean; onOpen: (id: string) => void; onCreated?: (id: string) => void }) {
  const [pocs, setPOCs] = useState<PortfolioPOC[]>([]);
  const [name, setName] = useState("");
  const [err, setErr] = useState("");
  const [loading, setLoading] = useState(true);
  const [showAll, setShowAll] = useState(false);

  useEffect(() => {
    api.portfolio().then(setPOCs).catch((e) => setErr(e.message)).finally(() => setLoading(false));
  }, []);

  useEffect(() => {
    if (!loading && user.role === "customer_user" && pocs.length === 1) onOpen(pocs[0].id);
  }, [loading, user.role, pocs, onOpen]);

  async function create(e: React.FormEvent) {
    e.preventDefault();
    setErr("");
    const slug = name.trim().toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "");
    if (!slug) return;
    try {
      const poc = await api.createPOC(name.trim(), slug);
      setName("");
      (onCreated ?? onOpen)(poc.id);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Could not create engagement");
    }
  }

  const narrow = useNarrow();
  const hiddenCount = pocs.filter((p) => p.status !== "active").length;
  const visible = showAll ? pocs : pocs.filter((p) => p.status === "active");

  return (
    <>
      <h1>Engagements</h1>
      {err && <div className="err">{err}</div>}

      {canCreate && (
        <form className="card row" onSubmit={create}>
          <input
            className="grow" placeholder="Customer name, e.g. Leidos"
            value={name} onChange={(e) => setName(e.target.value)}
          />
          <button className="primary" disabled={!name.trim()}>New engagement</button>
        </form>
      )}

      {loading ? (
        <p className="muted">Loading…</p>
      ) : visible.length === 0 ? (
        <p className="muted">
          {canCreate ? "No active engagements. Create one above." : "You have not been added to an engagement yet."}
        </p>
      ) : narrow ? (
        <div>
          {visible.map((p) => (
            <button key={p.id} className="rowcard"
              style={{ opacity: p.status === "archived" ? 0.5 : 1 }}
              onClick={() => onOpen(p.id)}>
              <div className="row" style={{ gap: 8 }}>
                <strong className="grow">{p.customer_name}</strong>
                <VerdictPill v={p.verdict} />
              </div>
              <div className="pills small">
                {p.total > 0 && <span className="pill">{p.confirmed} / {p.total} confirmed</span>}
                {p.rejected > 0 && <span className="pill bad">{p.rejected} rejected</span>}
                {p.blocked > 0 && <span className="pill bad">{p.blocked} blocked</span>}
                {p.overdue > 0 && <span className="pill warn">{p.overdue} overdue</span>}
                {p.open_questions > 0 && <span className="pill warn">{p.open_questions} open Q</span>}
                {p.status !== "active" && <span className="pill">{p.status}</span>}
              </div>
              {p.next_demo && (
                <div className="small muted" style={{ marginTop: 4 }}>
                  Next demo {new Date(p.next_demo).toLocaleDateString(undefined, { month: "short", day: "numeric" })}
                </div>
              )}
            </button>
          ))}
        </div>
      ) : (
        <div className="tablewrap">
          <table>
            <thead>
              <tr>
                <th>Customer</th>
                <th style={{ width: 110 }}>Outcome</th>
                <th style={{ width: 130 }}>Confirmed</th>
                <th style={{ width: 170 }}>Next demo</th>
                <th style={{ width: 130 }}>Attention</th>
                <th style={{ width: 100 }}>Status</th>
                <th style={{ width: 110 }}>Created</th>
              </tr>
            </thead>
            <tbody>
              {visible.map((p) => (
                <tr key={p.id} style={{ cursor: "pointer", opacity: p.status === "archived" ? 0.5 : 1 }}
                  onClick={() => onOpen(p.id)}>
                  <td><strong>{p.customer_name}</strong></td>
                  <td><VerdictPill v={p.verdict} /></td>
                  <td>
                    {p.total === 0 ? <span className="muted">—</span> : (
                      <>
                        {p.confirmed} <span className="muted small">/ {p.total}</span>
                        {p.rejected > 0 && (
                          <span className="pill bad" style={{ marginLeft: 6 }}>{p.rejected}✕</span>
                        )}
                      </>
                    )}
                  </td>
                  <td className="muted small">
                    {p.next_demo
                      ? new Date(p.next_demo).toLocaleDateString(undefined, { month: "short", day: "numeric" })
                        + " · " + new Date(p.next_demo).toLocaleTimeString(undefined, { hour: "numeric", minute: "2-digit" })
                      : "—"}
                  </td>
                  <td>
                    <span className="row" style={{ gap: 6 }}>
                      {p.blocked > 0 && <span className="pill bad">{p.blocked} blocked</span>}
                      {p.overdue > 0 && <span className="pill warn">{p.overdue} overdue</span>}
                      {p.open_questions > 0 && <span className="pill warn">{p.open_questions} open Q</span>}
                      {p.blocked === 0 && p.overdue === 0 && p.open_questions === 0 &&
                        <span className="muted">—</span>}
                    </span>
                  </td>
                  <td><span className="pill">{p.status}</span></td>
                  <td className="muted small">{new Date(p.created_at).toLocaleDateString()}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {hiddenCount > 0 && (
        <button className="link" onClick={() => setShowAll(!showAll)}>
          {showAll ? "Hide closed and archived" : `Show ${hiddenCount} closed or archived`}
        </button>
      )}
    </>
  );
}

function VerdictPill({ v }: { v: Verdict }) {
  const map: Record<Verdict, [string, string]> = {
    pass: ["Pass", "ok"], fail: ["Fail", "bad"], pending: ["Open", "warn"], undefined: ["—", ""],
  };
  const [label, cls] = map[v] ?? ["—", ""];
  return <span className={`pill ${cls}`}>{label}</span>;
}
