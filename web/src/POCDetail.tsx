import { useCallback, useEffect, useState } from "react";
import { api, isElastic, type POC, type Requirement, type Section, type Team, type User } from "./api";
import RequirementsTable from "./RequirementsTable";
import { GettingStarted } from "./GettingStarted";
import TeamsPanel from "./TeamsPanel";
import SectionsPanel from "./SectionsPanel";
import UseCasesPanel from "./UseCasesPanel";
import Scorecard from "./Scorecard";
import RunPanel from "./RunPanel";
import SyncPanel from "./SyncPanel";
import CatalogPanel from "./CatalogPanel";
import TimelinePanel from "./TimelinePanel";
import AccessPanel from "./AccessPanel";

export type Tab = "scorecard" | "readout" | "sync" | "requirements" | "run" | "timeline" | "sections" | "teams" | "usecases" | "library" | "access";

export default function POCDetail({
  pocId, user, tab, onOpenPOC,
}: { pocId: string; user: User; tab: Tab; onOpenPOC: (id: string) => void }) {
  const [poc, setPOC] = useState<POC | null>(null);
  const [teams, setTeams] = useState<Team[]>([]);
  const [sections, setSections] = useState<Section[]>([]);
  const [requirements, setRequirements] = useState<Requirement[]>([]);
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

  useEffect(() => {
    if (poc) document.title = `${poc.customer_name} · Touchstone`;
    return () => { document.title = "Touchstone"; };
  }, [poc]);

  if (err) return <div className="err">{err}</div>;
  if (!poc) return <p className="muted">Loading…</p>;

  return (
    <>
      <div className="row" style={{ marginBottom: 20 }}>
        <h1 style={{ margin: 0 }}>{poc.customer_name}</h1>
        {poc.is_template && (
          <span className="pill" title="A reusable engagement shape, visible to all Elastic staff">
            TEMPLATE
          </span>
        )}
        <span className="grow" />
        {staff && !poc.is_template && (
          <select
            style={{ width: 120 }} value={poc.status}
            title="Engagement lifecycle. Closing stamps the close date; reopening clears it."
            onChange={(e) => api.setPOCStatus(pocId, e.target.value).then(reload)}
          >
            <option value="active">Active</option>
            <option value="closed">Closed</option>
            <option value="archived">Archived</option>
          </select>
        )}
        {staff && (
          <CloneButton pocId={pocId} onCloned={onOpenPOC}
            label={poc.is_template ? "Start engagement from template" : "Clone for a new customer"} />
        )}
        {staff && !poc.is_template && <SaveAsTemplateButton pocId={pocId} />}
      </div>

      {poc.status !== "active" && !poc.is_template && (
        <div className="locknote">
          This engagement is {poc.status} and read-only. Comments and
          confirmations are frozen with it{staff
            ? "; set the status back to Active to make changes."
            : "."}
        </div>
      )}

      {tab === "scorecard" && <Scorecard pocId={pocId} user={user} />}
      {tab === "sync" && <SyncPanel pocId={pocId} user={user} customerName={poc.customer_name} />}
      {tab === "timeline" && <TimelinePanel pocId={pocId} user={user} />}
      {tab === "run" && (
        <RunPanel pocId={pocId} user={user} requirements={requirements} onChanged={reload} />
      )}
      {tab === "requirements" && staff && (
        <GettingStarted pocId={pocId} sections={sections} requirements={requirements} />
      )}
      {tab === "requirements" && (
        <RequirementsTable
          pocId={pocId} user={user} teams={teams} sections={sections}
          onNeedSections={() => { window.location.hash = `/pocs/${pocId}/sections`; }}
          onStructureChanged={reload}
        />
      )}
      {tab === "sections" && staff && (
        <SectionsPanel pocId={pocId} sections={sections} onChange={reload} />
      )}
      {tab === "teams" && staff && (
        <TeamsPanel pocId={pocId} teams={teams} onChange={reload} />
      )}
      {tab === "usecases" && (
        <UseCasesPanel pocId={pocId} canEdit={staff} requirements={requirements} sections={sections} />
      )}
      {tab === "library" && staff && (
        <CatalogPanel pocId={pocId} sections={sections} onInserted={reload} />
      )}
      {tab === "access" && staff && (
        <AccessPanel pocId={pocId} user={user} customerName={poc.customer_name}
          onDeleted={() => { window.location.hash = "/"; }} />
      )}
    </>
  );
}

/**
 * Cloning starts the next engagement from this one's shape. Product facts travel;
 * dates, confirmations, and internal notes do not -- see ClonePOC in the store.
 */
function CloneButton({ pocId, onCloned, label }: {
  pocId: string; onCloned: (id: string) => void; label?: string;
}) {
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);

  if (!open) return <button onClick={() => setOpen(true)}>{label ?? "Clone for a new customer"}</button>;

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


/** Promotes this engagement's shape into a shared template (clone semantics:
 *  no dates, no confirmations, no internal notes travel). */
function SaveAsTemplateButton({ pocId }: { pocId: string }) {
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState(false);

  if (done) return <span className="small muted">Saved to Templates ✓</span>;
  if (!open) return <button onClick={() => setOpen(true)}>Save as template</button>;

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true); setErr("");
    const slug = "tpl-" + name.trim().toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "");
    try {
      await api.saveAsTemplate(pocId, name.trim(), slug);
      setDone(true);
    } catch (x) {
      setErr(x instanceof Error ? x.message : "Could not save template");
      setBusy(false);
    }
  }

  return (
    <form className="row" onSubmit={save}>
      {err && <span className="small" style={{ color: "var(--bad)" }}>{err}</span>}
      <input autoFocus placeholder="Template name, e.g. SIEM POC" style={{ width: 200 }}
        value={name} onChange={(e) => setName(e.target.value)} />
      <button className="primary" disabled={busy || !name.trim()}>
        {busy ? "Saving…" : "Save"}
      </button>
      <button type="button" onClick={() => setOpen(false)}>Cancel</button>
    </form>
  );
}
