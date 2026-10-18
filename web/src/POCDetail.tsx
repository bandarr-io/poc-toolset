import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { api, canAuthor, isElastic, type POC, type Requirement, type Section, type Team, type User } from "./api";
import { icons } from "./icons";
import RequirementsTable from "./RequirementsTable";
import { GettingStarted } from "./GettingStarted";
import TeamsPanel from "./TeamsPanel";
import UseCasesPanel from "./UseCasesPanel";
import Scorecard from "./Scorecard";
import SyncPanel from "./SyncPanel";
import CatalogPanel from "./CatalogPanel";
import TimelinePanel from "./TimelinePanel";
import QuestionsPanel from "./QuestionsPanel";
import StakeholdersPanel from "./StakeholdersPanel";
import AccessPanel from "./AccessPanel";
import TwentyPanel from "./TwentyPanel";

export type Tab = "scorecard" | "readout" | "sync" | "requirements" | "questions" | "people" | "run" | "timeline" | "sections" | "teams" | "usecases" | "library" | "access" | "crm";

export default function POCDetail({
  pocId, user, tab, onOpenPOC,
}: { pocId: string; user: User; tab: Tab; onOpenPOC: (id: string) => void }) {
  const [poc, setPOC] = useState<POC | null>(null);
  const [teams, setTeams] = useState<Team[]>([]);
  const [sections, setSections] = useState<Section[]>([]);
  const [requirements, setRequirements] = useState<Requirement[]>([]);
  const [err, setErr] = useState("");

  const staff = canAuthor(user);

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
        {!poc.is_template && (
          <span className="pill">{poc.status.replace(/^\w/, (c) => c.toUpperCase())}</span>
        )}
        <span className="grow" />
        <EngagementMenu poc={poc} user={user} onCloned={onOpenPOC} onReload={reload} />
      </div>

      {poc.status !== "active" && !poc.is_template && (
        <div className="locknote">
          This engagement is {poc.status} and read-only. Comments and
          confirmations are frozen with it{staff
            ? "; use Actions to set the status back to Active."
            : "."}
        </div>
      )}

      {tab === "scorecard" && <Scorecard pocId={pocId} user={user} />}
      {tab === "sync" && <SyncPanel pocId={pocId} user={user} customerName={poc.customer_name} />}
      {tab === "timeline" && (
        <TimelinePanel pocId={pocId} user={user} requirements={requirements} onChanged={reload} />
      )}
      {tab === "requirements" && staff && (
        <GettingStarted pocId={pocId} sections={sections} requirements={requirements} />
      )}
      {tab === "requirements" && (
        <RequirementsTable
          pocId={pocId} user={user} teams={teams} sections={sections}
          onStructureChanged={reload}
        />
      )}
      {tab === "questions" && (
        <QuestionsPanel pocId={pocId} user={user} customerName={poc.customer_name} />
      )}
      {tab === "people" && <StakeholdersPanel pocId={pocId} user={user} />}
      {tab === "teams" && staff && (
        <TeamsPanel pocId={pocId} teams={teams} onChange={reload} />
      )}
      {tab === "usecases" && (
        <UseCasesPanel pocId={pocId} canEdit={staff} requirements={requirements} sections={sections} />
      )}
      {tab === "library" && staff && (
        <CatalogPanel pocId={pocId} sections={sections} onInserted={reload} />
      )}
      {tab === "crm" && isElastic(user) && (
        <TwentyPanel pocId={pocId} user={user} sections={sections} onChanged={reload} />
      )}
      {tab === "access" && staff && (
        <AccessPanel pocId={pocId} user={user} customerName={poc.customer_name}
          onDeleted={() => { window.location.hash = "/"; }} />
      )}
    </>
  );
}

const STATUS_OPTIONS: { value: string; label: string }[] = [
  { value: "active", label: "Active" },
  { value: "closed", label: "Closed" },
  { value: "archived", label: "Archived" },
];

function EngagementMenu({
  poc, user, onCloned, onReload,
}: {
  poc: POC; user: User; onCloned: (id: string) => void; onReload: () => Promise<void>;
}) {
  const staff = canAuthor(user);
  const [open, setOpen] = useState(false);
  const [dialog, setDialog] = useState<null | "clone" | "template" | "rename">(null);
  const wrap = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const onDoc = (e: MouseEvent) => {
      if (!wrap.current?.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => { if (e.key === "Escape") setOpen(false); };
    document.addEventListener("mousedown", onDoc);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDoc);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);

  function closeThen(fn: () => void) {
    setOpen(false);
    fn();
  }

  return (
    <div className="menu" ref={wrap}>
      <button className="menu-trigger" aria-expanded={open} aria-haspopup="menu"
        onClick={() => setOpen((v) => !v)}>
        {icons.more}
        <span>Actions</span>
      </button>
      {open && (
        <div className="menu-panel" role="menu">
          <div className="menu-label">Share</div>
          {staff && (
            <button role="menuitem"
              title="Full-screen scorecard for QBRs and readouts. Updates live; Esc exits."
              onClick={() => closeThen(() => { window.location.hash = `/pocs/${poc.id}/readout`; })}>
              Present
            </button>
          )}
          <a role="menuitem" href={`/api/pocs/${poc.id}/report.pdf`}
            onClick={() => setOpen(false)}>
            Weekly report (PDF)
          </a>
          <a role="menuitem" href={`/api/pocs/${poc.id}/report.pdf?final=1`}
            title="The complete engagement record: full chronology, all discussion, completed work included"
            onClick={() => setOpen(false)}>
            Final report (PDF)
          </a>
          {staff && (
            <>
              <div className="menu-sep" />
              <div className="menu-label">This engagement</div>
              <button role="menuitem"
                title="Change the name shown everywhere in the app. Reports already archived keep the name they were printed with."
                onClick={() => closeThen(() => setDialog("rename"))}>
                {poc.is_template ? "Rename template…" : "Rename…"}
              </button>
              <button role="menuitem"
                onClick={() => closeThen(() => setDialog("clone"))}>
                {poc.is_template ? "Start engagement from template" : "Clone for a new customer"}
              </button>
              {!poc.is_template && (
                <button role="menuitem"
                  onClick={() => closeThen(() => setDialog("template"))}>
                  Save as template
                </button>
              )}
            </>
          )}
          {staff && !poc.is_template && (
            <>
              <div className="menu-sep" />
              <div className="menu-label">Status</div>
              {STATUS_OPTIONS.map((opt) => (
                <button key={opt.value} role="menuitemradio" aria-checked={poc.status === opt.value}
                  title="Closing stamps the close date; reopening clears it."
                  onClick={() => {
                    setOpen(false);
                    if (opt.value !== poc.status) void api.setPOCStatus(poc.id, opt.value).then(onReload);
                  }}>
                  {poc.status === opt.value ? "✓ " : ""}{opt.label}
                </button>
              ))}
            </>
          )}
        </div>
      )}
      {dialog === "clone" && (
        <CloneDialog pocId={poc.id} onCloned={onCloned} onClose={() => setDialog(null)}
          label={poc.is_template ? "Start engagement from template" : "Clone for a new customer"} />
      )}
      {dialog === "template" && (
        <SaveAsTemplateDialog pocId={poc.id} onClose={() => setDialog(null)} />
      )}
      {dialog === "rename" && (
        <RenameDialog poc={poc} onClose={() => setDialog(null)}
          onRenamed={() => { setDialog(null); void onReload(); }} />
      )}
    </div>
  );
}

function Dialog({ title, children, onClose }: {
  title: string; children: ReactNode; onClose: () => void;
}) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => { if (e.key === "Escape") onClose(); };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [onClose]);
  return (
    <div className="dialog-scrim" onClick={onClose}>
      <div className="dialog card" onClick={(e) => e.stopPropagation()} role="dialog" aria-label={title}>
        <h2 style={{ marginTop: 0 }}>{title}</h2>
        {children}
      </div>
    </div>
  );
}

/** Renames the engagement. Owners and admins only; the server says so if not. */
function RenameDialog({ poc, onClose, onRenamed }: {
  poc: POC; onClose: () => void; onRenamed: () => void;
}) {
  const [name, setName] = useState(poc.customer_name);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const changed = name.trim() !== "" && name.trim() !== poc.customer_name;

  async function rename(e: React.FormEvent) {
    e.preventDefault();
    if (!changed) return;
    setBusy(true); setErr("");
    try {
      await api.renamePOC(poc.id, name.trim());
      onRenamed();
    } catch (x) {
      setErr(x instanceof Error ? x.message : "Could not rename");
      setBusy(false);
    }
  }

  return (
    <Dialog title={poc.is_template ? "Rename template" : "Rename engagement"} onClose={onClose}>
      <form className="stack" onSubmit={rename}>
        {err && <div className="err">{err}</div>}
        <div>
          <label>Name</label>
          <input autoFocus value={name} maxLength={200}
            onFocus={(e) => e.currentTarget.select()}
            onChange={(e) => setName(e.target.value)} />
        </div>
        <p className="muted small" style={{ margin: 0 }}>
          The new name shows everywhere, including new reports. Reports already
          archived keep the name they were printed with.
        </p>
        <div className="row">
          <span className="grow" />
          <button type="button" onClick={onClose}>Cancel</button>
          <button className="primary" disabled={busy || !changed}>
            {busy ? "Renaming…" : "Rename"}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

/**
 * Cloning starts the next engagement from this one's shape. Product facts travel;
 * dates, confirmations, and internal notes do not -- see ClonePOC in the store.
 */
function CloneDialog({ pocId, onCloned, onClose, label }: {
  pocId: string; onCloned: (id: string) => void; onClose: () => void; label: string;
}) {
  const [name, setName] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);

  async function clone(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setErr("");
    const slug = name.trim().toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "");
    try {
      const p = await api.clonePOC(pocId, name.trim(), slug);
      onCloned(p.id);
    } catch (x) {
      setErr(x instanceof Error ? x.message : "Could not clone");
      setBusy(false);
    }
  }

  return (
    <Dialog title={label} onClose={onClose}>
      <form className="stack" onSubmit={clone}>
        {err && <div className="err">{err}</div>}
        <div>
          <label>New customer name</label>
          <input autoFocus placeholder="e.g. Booz Allen Hamilton"
            value={name} onChange={(e) => setName(e.target.value)} />
        </div>
        <div className="row">
          <span className="grow" />
          <button type="button" onClick={onClose}>Cancel</button>
          <button className="primary" disabled={busy || !name.trim()}>
            {busy ? "Cloning…" : "Clone"}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

/** Promotes this engagement's shape into a shared template (clone semantics:
 *  no dates, no confirmations, no internal notes travel). */
function SaveAsTemplateDialog({ pocId, onClose }: { pocId: string; onClose: () => void }) {
  const [name, setName] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState(false);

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
    <Dialog title="Save as template" onClose={onClose}>
      {done ? (
        <div className="stack">
          <p className="muted" style={{ margin: 0 }}>Saved. It is on the Templates page for every Elastic staff member.</p>
          <div className="row">
            <span className="grow" />
            <button className="primary" type="button" onClick={onClose}>Done</button>
          </div>
        </div>
      ) : (
        <form className="stack" onSubmit={save}>
          {err && <div className="err">{err}</div>}
          <div>
            <label>Template name</label>
            <input autoFocus placeholder="e.g. SIEM POC"
              value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          <div className="row">
            <span className="grow" />
            <button type="button" onClick={onClose}>Cancel</button>
            <button className="primary" disabled={busy || !name.trim()}>
              {busy ? "Saving…" : "Save"}
            </button>
          </div>
        </form>
      )}
    </Dialog>
  );
}


