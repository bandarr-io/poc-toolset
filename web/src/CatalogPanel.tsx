import { useEffect, useState } from "react";
import ConfirmButton from "./ConfirmButton";
import { Prose } from "./ProseField";
import { api, LABEL, type CatalogEntry, type Section } from "./api";

/**
 * The shared library. Not scoped to an engagement -- that is the point of it --
 * so it is Elastic-only, and the server enforces that independently of this UI.
 *
 * Entries rank by how often they have actually been reused, which is a better
 * signal of quality than whoever curated them most recently.
 */
const CATALOG_KIND_LABEL: Record<CatalogEntry["kind"], string> = {
  requirement: "Requirement",
  use_case: "Use case",
  question: "Question",
};

export default function CatalogPanel({
  pocId, sections, onInserted,
}: { pocId: string; sections: Section[]; onInserted: () => void }) {
  const [entries, setEntries] = useState<CatalogEntry[]>([]);
  const [kind, setKind] = useState("");
  const [q, setQ] = useState("");
  const [err, setErr] = useState("");
  const [msg, setMsg] = useState("");
  const [loading, setLoading] = useState(true);

  const reload = () =>
    api.listCatalog(kind).then(setEntries).catch((e) => setErr(e.message)).finally(() => setLoading(false));

  useEffect(() => { void reload(); }, [kind]);

  async function insert(e: CatalogEntry, sectionId?: string) {
    setErr(""); setMsg("");
    try {
      await api.insertFromCatalog(pocId, e.id, e.kind === "requirement" ? sectionId : undefined);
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
          <option value="question">Questions</option>
        </select>
      </div>

      {visible.length === 0 ? (
        <p className="muted">
          The library is empty. Use “Add to library” on a requirement or use case to
          promote it out of an engagement.
        </p>
      ) : (
        visible.map((e) => (
          <CatalogCard key={e.id} entry={e} sections={sections}
            onInsert={(sectionId) => insert(e, sectionId)}
            onDelete={() => api.deleteCatalogEntry(e.id).then(reload)} />
        ))
      )}
    </>
  );
}

function defaultSection(entry: CatalogEntry, sections: Section[]): string {
  const hinted = sections.find((s) => s.name === entry.section_hint);
  return hinted?.id ?? sections[0]?.id ?? "";
}

function CatalogCard({
  entry, sections, onInsert, onDelete,
}: {
  entry: CatalogEntry;
  sections: Section[];
  onInsert: (sectionId?: string) => void;
  onDelete: () => void;
}) {
  const [section, setSection] = useState(() => defaultSection(entry, sections));
  useEffect(() => {
    setSection((cur) => (cur && sections.some((s) => s.id === cur) ? cur : defaultSection(entry, sections)));
  }, [entry, sections]);

  const needSection = entry.kind === "requirement";

  return (
    <div className="card">
      <div className="row" style={{ flexWrap: "wrap" }}>
        <span className="pill">{CATALOG_KIND_LABEL[entry.kind]}</span>
        <strong className="grow">{entry.title}</strong>
        {entry.kind === "requirement" && entry.fit !== "unknown" && (
          <span className="pill ok">{LABEL[entry.fit]}</span>
        )}
        {entry.times_used > 0 && <span className="small muted">used {entry.times_used}×</span>}
        <ConfirmButton title="Remove from the library" onConfirm={onDelete}>×</ConfirmButton>
      </div>
      {entry.description && <div className="small" style={{ marginBottom: 4 }}><Prose text={entry.description} /></div>}
      {entry.demo_plan && <div className="small muted" style={{ margin: 0 }}>Demo: <Prose text={entry.demo_plan} /></div>}
      <div className="small muted" style={{ marginTop: 6 }}>
        Added by {entry.added_by_name || "unknown"}
        {entry.section_hint && ` · usually in ${entry.section_hint}`}
      </div>
      <div className="row" style={{ marginTop: 12, flexWrap: "wrap" }}>
        {needSection && (
          <select className="grow" style={{ minWidth: 220 }}
            value={section} onChange={(e) => setSection(e.target.value)}
            title="Requirements are inserted into this section">
            {sections.length === 0 && <option value="">No sections in this engagement</option>}
            {sections.map((s) => (
              <option key={s.id} value={s.id}>Insert into: {s.name}</option>
            ))}
          </select>
        )}
        <button className="primary" style={{ marginLeft: "auto" }}
          disabled={needSection && !section}
          onClick={() => onInsert(needSection ? section : undefined)}>
          Add to this engagement
        </button>
      </div>
    </div>
  );
}
