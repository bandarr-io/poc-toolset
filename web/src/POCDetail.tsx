import { useCallback, useEffect, useState } from "react";
import { api, isElastic, type POC, type Requirement, type Section, type Team, type User } from "./api";
import RequirementsTable from "./RequirementsTable";
import TeamsPanel from "./TeamsPanel";
import SectionsPanel from "./SectionsPanel";
import UseCasesPanel from "./UseCasesPanel";
import Scorecard from "./Scorecard";
import RunPanel from "./RunPanel";
import SyncPanel from "./SyncPanel";
import CatalogPanel from "./CatalogPanel";

type Tab = "scorecard" | "sync" | "requirements" | "run" | "sections" | "teams" | "usecases" | "library";

export default function POCDetail({
  pocId, user, onBack, onOpenPOC,
}: { pocId: string; user: User; onBack: () => void; onOpenPOC: (id: string) => void }) {
  const [poc, setPOC] = useState<POC | null>(null);
  const [teams, setTeams] = useState<Team[]>([]);
  const [sections, setSections] = useState<Section[]>([]);
  const [requirements, setRequirements] = useState<Requirement[]>([]);
  const [tab, setTab] = useState<Tab>("scorecard");
  const [err, setErr] = useState("");

  const staff = isElastic(user);

  // Teams and sections are needed by the requirements table (for the team picker
  // and the section grouping), so they are loaded here and passed down.
  const reload = useCallback(async () => {
    try {
      const [p, t, s, r] = await Promise.all([
        api.getPOC(pocId), api.listTeams(pocId), api.listSections(pocId),
        api.listRequirements(pocId),
      ]);
      setPOC(p); setTeams(t); setSections(s); setRequirements(r);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Could not load engagement");
    }
  }, [pocId]);

  useEffect(() => { void reload(); }, [reload]);

  if (err) return <div className="err">{err}</div>;
  if (!poc) return <p className="muted">Loading…</p>;

  const tabs: [Tab, string][] = staff
    ? [["scorecard", "Scorecard"], ["sync", "Sync"], ["requirements", "Requirements"],
       ["run", "Run"], ["sections", "Sections"], ["teams", "Teams"], ["usecases", "Use cases"],
       ["library", "Library"]]
    : [["scorecard", "Scorecard"], ["sync", "Sync"], ["requirements", "Requirements"],
       ["run", "Schedule"], ["usecases", "Use cases"]];

  return (
    <>
      <div className="row" style={{ marginBottom: 12 }}>
        <button onClick={onBack}>← Engagements</button>
        <h1 className="grow" style={{ margin: 0 }}>{poc.customer_name}</h1>
        {staff && <CloneButton pocId={pocId} onCloned={onOpenPOC} />}
      </div>

      <div className="tabs">
        {tabs.map(([id, label]) => (
          <button key={id} aria-selected={tab === id} onClick={() => setTab(id)}>{label}</button>
        ))}
      </div>

      {tab === "scorecard" && <Scorecard pocId={pocId} />}
      {tab === "sync" && <SyncPanel pocId={pocId} user={user} />}
      {tab === "run" && (
        <RunPanel pocId={pocId} user={user} requirements={requirements} onChanged={reload} />
      )}
      {tab === "requirements" && (
        <RequirementsTable
          pocId={pocId} user={user} teams={teams} sections={sections}
          onNeedSections={() => setTab("sections")}
        />
      )}
      {tab === "sections" && staff && (
        <SectionsPanel pocId={pocId} sections={sections} onChange={reload} />
      )}
      {tab === "teams" && staff && (
        <TeamsPanel pocId={pocId} teams={teams} onChange={reload} />
      )}
      {tab === "usecases" && (
        <UseCasesPanel pocId={pocId} canEdit={staff} requirements={requirements} />
      )}
      {tab === "library" && staff && (
        <CatalogPanel pocId={pocId} sections={sections} onInserted={reload} />
      )}
    </>
  );
}

/**
 * Cloning starts the next engagement from this one's shape. Product facts travel;
 * dates, confirmations, and internal notes do not -- see ClonePOC in the store.
 */
function CloneButton({ pocId, onCloned }: { pocId: string; onCloned: (id: string) => void }) {
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);

  if (!open) return <button onClick={() => setOpen(true)}>Clone for a new customer</button>;

  async function clone(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setErr("");
    const slug = name.trim().toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "");
    try {
      const p = await api.clonePOC(pocId, name.trim(), slug);
      setOpen(false);
      setName("");
      onCloned(p.id);
    } catch (x) {
      setErr(x instanceof Error ? x.message : "Could not clone");
    } finally {
      setBusy(false);
    }
  }

  return (
    <form className="row" onSubmit={clone}>
      {err && <span className="small" style={{ color: "var(--bad)" }}>{err}</span>}
      <input autoFocus placeholder="New customer name" style={{ width: 220 }}
        value={name} onChange={(e) => setName(e.target.value)} />
      <button className="primary" disabled={busy || !name.trim()}>
        {busy ? "Cloning…" : "Clone"}
      </button>
      <button type="button" onClick={() => setOpen(false)}>Cancel</button>
    </form>
  );
}
