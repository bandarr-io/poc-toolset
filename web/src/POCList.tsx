import { useEffect, useState } from "react";
import { api, type POC, type User } from "./api";

export default function POCList({
  user, canCreate, onOpen,
}: { user: User; canCreate: boolean; onOpen: (id: string) => void }) {
  const [pocs, setPOCs] = useState<POC[]>([]);
  const [name, setName] = useState("");
  const [err, setErr] = useState("");
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    api.listPOCs().then(setPOCs).catch((e) => setErr(e.message)).finally(() => setLoading(false));
  }, []);

  // A customer belongs to exactly one engagement; send them straight into it.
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
      setPOCs([poc, ...pocs]);
      setName("");
      onOpen(poc.id);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Could not create engagement");
    }
  }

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
      ) : pocs.length === 0 ? (
        <p className="muted">
          {canCreate ? "No engagements yet. Create one above." : "You have not been added to an engagement yet."}
        </p>
      ) : (
        <div className="tablewrap">
          <table>
            <thead>
              <tr><th>Customer</th><th>Slug</th><th>Status</th><th>Created</th></tr>
            </thead>
            <tbody>
              {pocs.map((p) => (
                <tr key={p.id} style={{ cursor: "pointer" }} onClick={() => onOpen(p.id)}>
                  <td><strong>{p.customer_name}</strong></td>
                  <td className="muted">{p.slug}</td>
                  <td><span className="pill">{p.status}</span></td>
                  <td className="muted small">{new Date(p.created_at).toLocaleDateString()}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </>
  );
}
