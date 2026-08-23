import { useEffect, useState } from "react";
import ConfirmButton from "./ConfirmButton";
import { api, LABEL, type CatalogEntry, type Section } from "./api";

/**
 * The shared library. Not scoped to an engagement -- that is the point of it --
 * so it is Elastic-only, and the server enforces that independently of this UI.
 *
 * Entries rank by how often they have actually been reused, which is a better
 * signal of quality than whoever curated them most recently.
 */
export default function CatalogPanel({
  pocId, sections, onInserted,
}: { pocId: string; sections: Section[]; onInserted: () => void }) {
  const [entries, setEntries] = useState<CatalogEntry[]>([]);
  const [kind, setKind] = useState("");
  const [q, setQ] = useState("");
  const [section, setSection] = useState("");
  const [err, setErr] = useState("");
  const [msg, setMsg] = useState("");
  const [loading, setLoading] = useState(true);

  const reload = () =>
    api.listCatalog(kind).then(setEntries).catch((e) => setErr(e.message)).finally(() => setLoading(false));

  useEffect(() => { void reload(); }, [kind]);
  useEffect(() => { if (sections.length && !section) setSection(sections[0].id); }, [sections, section]);

  async function insert(e: CatalogEntry) {
    setErr(""); setMsg("");
    try {
      await api.insertFromCatalog(pocId, e.id, e.kind === "requirement" ? section : undefined);
      setMsg(`Added “${e.title}” to this engagement.`);
      await reload();
      onInserted();
    } catch (x) {
      setErr(x instanceof Error ? x.message : "Could not insert");
    }
  }

  const visible = entries.filter(
    (e) => !q || e.title.toLowerCase().includes(q.toLowerCase()) ||
           e.description.toLowerCase().includes(q.toLowerCase()),
  );

  if (loading) return <p className="muted">Loading…</p>;

  return (
    <>
      {err && <div className="err">{err}</div>}
      {msg && <div className="card small" style={{ borderColor: "var(--ok)", color: "var(--ok)" }}>{msg}</div>}

      <p className="small muted">
        Requirements and use cases promoted out of past engagements. Nothing here is
        customer-specific: internal notes, dates, and confirmations are never promoted.
      </p>

      <div className="card row" style={{ gap: 8, flexWrap: "wrap" }}>
        <input className="grow" style={{ minWidth: 200 }} placeholder="Search the library…"
          value={q} onChange={(e) => setQ(e.target.value)} />
        <select style={{ width: 170 }} value={kind} onChange={(e) => setKind(e.target.value)}>
          <option value="">Everything</option>
          <option value="requirement">Requirements</option>
          <option value="use_case">Use cases</option>
        </select>
        <select style={{ width: 260 }} value={section} onChange={(e) => setSection(e.target.value)}
          title="Requirements are inserted into this section">
          {sections.length === 0 && <option value="">No sections in this engagement</option>}
          {sections.map((s) => <option key={s.id} value={s.id}>Insert into: {s.name}</option>)}
        </select>
      </div>

      {visible.length === 0 ? (
        <p className="muted">
          The library is empty. Use “Add to library” on a requirement or use case to
          promote it out of an engagement.
        </p>
      ) : (
        visible.map((e) => (
          <div className="card" key={e.id}>
            <div className="row">
              <span className="pill">{e.kind === "use_case" ? "Use case" : "Requirement"}</span>
              <strong className="grow">{e.title}</strong>
              {e.kind === "requirement" && e.fit !== "unknown" && (
                <span className="pill ok">{LABEL[e.fit]}</span>
              )}
              {e.times_used > 0 && <span className="small muted">used {e.times_used}×</span>}
              <button className="primary"
                disabled={e.kind === "requirement" && !section}
                onClick={() => insert(e)}>
                Add to this engagement
              </button>
              <ConfirmButton title="Remove from the library"
                onConfirm={() => api.deleteCatalogEntry(e.id).then(reload)}>×</ConfirmButton>
            </div>
            {e.description && <p className="small" style={{ marginBottom: 4 }}>{e.description}</p>}
            {e.demo_plan && <p className="small muted" style={{ margin: 0 }}>Demo: {e.demo_plan}</p>}
            <div className="small muted" style={{ marginTop: 6 }}>
              Added by {e.added_by_name || "unknown"}
              {e.section_hint && ` · usually in ${e.section_hint}`}
            </div>
          </div>
        ))
      )}
    </>
  );
}
