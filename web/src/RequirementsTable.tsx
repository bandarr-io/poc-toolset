import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useAnchoredPanel } from "./useAnchoredPanel";
import ConfirmButton from "./ConfirmButton";
import {
  api, ApiError, DEMO_OPTIONS, FIT_OPTIONS, canAuthor, LABEL, PRIORITY_OPTIONS,
  type Confirmation, type Requirement, type Section, type Team, type User,
} from "./api";
import Comments from "./Comments";
import { type AuditRow } from "./api";
import { DraftPanel } from "./DraftPanel";
import { Sheet, useNarrow } from "./mobile";
import EvidencePanel from "./EvidencePanel";
import ProseField from "./ProseField";

type SortCol =
  | "capability" | "fit" | "demonstrable" | "demonstrated_on"
  | "priority" | "teams" | "is_universal" | "customer_confirmation";

type SortState = { col: SortCol | null; dir: "asc" | "desc" };

const SORT_COLUMNS: { col: SortCol; label: string }[] = [
  { col: "capability", label: "Capability" },
  { col: "fit", label: "Fit" },
  { col: "demonstrable", label: "Demo" },
  { col: "demonstrated_on", label: "Shown on" },
  { col: "priority", label: "Priority" },
  { col: "teams", label: "Teams" },
  { col: "is_universal", label: "Key Req" },
  { col: "customer_confirmation", label: "Customer" },
];

const FIT_RANK: Record<string, number> = { unknown: 0, no: 1, partial: 2, meets: 3, exceeds: 4 };
const DEMO_RANK: Record<string, number> = { unknown: 0, no: 1, yes: 2 };
const PRIO_RANK: Record<string, number> = Object.fromEntries(
  PRIORITY_OPTIONS.map((p, i) => [p, i]),
);
const CONFIRM_RANK: Record<string, number> = { rejected: 0, pending: 1, confirmed: 2 };

function defaultDir(col: SortCol): "asc" | "desc" {
  return col === "capability" || col === "teams" ? "asc" : "desc";
}

function sortRows(rows: Requirement[], sort: SortState): Requirement[] {
  if (!sort.col) return rows;
  const col = sort.col;
  const dir = sort.dir === "asc" ? 1 : -1;
  return [...rows].sort((a, b) => {
    if (col === "demonstrated_on") {
      const ae = !a.demonstrated_on;
      const be = !b.demonstrated_on;
      if (ae !== be) return ae ? 1 : -1;
      if (!a.demonstrated_on || !b.demonstrated_on) return a.position - b.position;
      const cmp = a.demonstrated_on.localeCompare(b.demonstrated_on);
      return cmp ? cmp * dir : a.position - b.position;
    }
    const av = sortKey(a, col);
    const bv = sortKey(b, col);
    const cmp = typeof av === "number" && typeof bv === "number"
      ? av - bv
      : String(av).localeCompare(String(bv));
    return cmp ? cmp * dir : a.position - b.position;
  });
}

function sortKey(r: Requirement, col: SortCol): string | number {
  switch (col) {
    case "capability": return r.capability.toLowerCase();
    case "fit": return FIT_RANK[r.fit] ?? 0;
    case "demonstrable": return DEMO_RANK[r.demonstrable] ?? 0;
    case "demonstrated_on": return r.demonstrated_on ?? "";
    case "priority": return PRIO_RANK[r.priority] ?? 0;
    case "teams": return r.team_codes.join(",").toLowerCase();
    case "is_universal": return r.is_universal ? 1 : 0;
    case "customer_confirmation": return CONFIRM_RANK[r.customer_confirmation] ?? 0;
  }
}

/**
 * The data-entry surface. Fast fields (fit, priority, teams, flags) sit inline in
 * a compact grid; prose fields live in an expandable panel so they do not make
 * every row tall. Edits save on change for controls and on blur for text.
 */
export default function RequirementsTable({
  pocId, user, teams, sections, onStructureChanged,
}: {
  pocId: string; user: User; teams: Team[]; sections: Section[];
  onStructureChanged?: () => void;
}) {
  const [reqs, setReqs] = useState<Requirement[]>([]);
  const [loading, setLoading] = useState(true);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [saving, setSaving] = useState<Record<string, boolean>>({});
  const [open, setOpen] = useState<Record<string, boolean>>({});
  const [openSec, setOpenSec] = useState<Record<string, boolean>>({});
  const focusNext = useRef<string | null>(null);

  // Filters are applied client-side: an engagement is tens of requirements, not
  // thousands, so a round trip per keystroke would be slower than filtering here.
  // The scorecard tab always reports the unfiltered totals.
  const [fTeam, setFTeam] = useState("");
  const [fPriority, setFPriority] = useState("");
  const [fConfirm, setFConfirm] = useState("");
  const [fText, setFText] = useState("");
  const [sort, setSort] = useState<SortState>({ col: null, dir: "asc" });

  const staff = canAuthor(user);
  const narrow = useNarrow();
  const [sheetFor, setSheetFor] = useState<string | null>(null);

  useEffect(() => {
    api.listRequirements(pocId).then(setReqs).finally(() => setLoading(false));
  }, [pocId]);

  function setErr(id: string, msg: string) {
    setErrors((e) => ({ ...e, [id]: msg }));
  }

  async function save(id: string, patch: Partial<Requirement>) {
    setSaving((s) => ({ ...s, [id]: true }));
    // The expectation makes the save conditional: if someone else changed the
    // row since we loaded it, the server answers 409 instead of clobbering.
    const current = reqs.find((r) => r.id === id);
    try {
      const updated = await api.updateRequirement(pocId, id, {
        ...patch,
        ...(current ? { expected_updated_at: current.updated_at } : {}),
      } as Partial<Requirement>);
      setReqs((rs) => rs.map((r) => (r.id === id ? updated : r)));
      setErr(id, "");
    } catch (e) {
      if (e instanceof ApiError && e.status === 409) {
        setErr(id, "Someone else edited this row — refreshed with their version. Re-apply your change if it still stands.");
        void api.listRequirements(pocId).then(setReqs);
      } else {
        setErr(id, e instanceof Error ? e.message : "Could not save");
      }
    } finally {
      setSaving((s) => ({ ...s, [id]: false }));
    }
  }

  async function addRow(sectionId: string) {
    try {
      const created = await api.createRequirement(pocId, sectionId, "New requirement");
      setReqs((rs) => [...rs, created]);
      setOpenSec((s) => ({ ...s, [sectionId]: true }));
      focusNext.current = created.id;
    } catch (e) {
      setErr("new", e instanceof Error ? e.message : "Could not add requirement");
    }
  }

  async function remove(id: string) {
    await api.deleteRequirement(pocId, id);
    setReqs((rs) => rs.filter((r) => r.id !== id));
  }

  async function confirm(id: string, confirmation: Confirmation) {
    const updated = await api.confirmRequirement(pocId, id, confirmation);
    setReqs((rs) => rs.map((r) => (r.id === id ? updated : r)));
  }

  if (loading) return <p className="muted">Loading…</p>;

  const refreshAfterDraft = () => {
    void api.listRequirements(pocId).then(setReqs);
    onStructureChanged?.();
  };

  // Section management lives here now -- sections are the grouping of this
  // table, not a separate concern. Reorder rewrites every position from the
  // new array order, so duplicate positions can never accumulate.
  async function addSection(name: string) {
    try {
      await api.createSection(pocId, name.trim(), sections.length);
      onStructureChanged?.();
    } catch (e) {
      setErr("new", e instanceof Error ? e.message : "Could not add section");
    }
  }
  async function moveSection(id: string, dir: -1 | 1) {
    const idx = sections.findIndex((x) => x.id === id);
    const j = idx + dir;
    if (idx < 0 || j < 0 || j >= sections.length) return;
    const order = [...sections];
    [order[idx], order[j]] = [order[j], order[idx]];
    await Promise.all(order.map((sec, i) =>
      api.updateSection(pocId, sec.id, { name: sec.name, position: i })));
    onStructureChanged?.();
  }

  // Reorder rewrites every position in the section from the new array order,
  // matching how sections themselves move — duplicate positions cannot accumulate.
  async function moveRequirement(id: string, dir: -1 | 1) {
    const current = reqs.find((x) => x.id === id);
    if (!current) return;
    const group = reqs.filter((x) => x.section_id === current.section_id);
    const idx = group.findIndex((x) => x.id === id);
    const j = idx + dir;
    if (idx < 0 || j < 0 || j >= group.length) return;
    const order = [...group];
    [order[idx], order[j]] = [order[j], order[idx]];
    const positioned = order.map((x, i) => ({ ...x, position: i }));
    setReqs((rs) => {
      let placed = false;
      const out: Requirement[] = [];
      for (const x of rs) {
        if (x.section_id !== current.section_id) out.push(x);
        else if (!placed) {
          out.push(...positioned);
          placed = true;
        }
      }
      return out;
    });
    try {
      const updated = await Promise.all(positioned.map((x) =>
        api.updateRequirement(pocId, x.id, { position: x.position })));
      const byId = new Map(updated.map((u) => [u.id, u]));
      setReqs((rs) => rs.map((x) => byId.get(x.id) ?? x));
    } catch (e) {
      setErr(id, e instanceof Error ? e.message : "Could not reorder");
      void api.listRequirements(pocId).then(setReqs);
    }
  }
  // Moving between sections appends to the end of the target rather than
  // guessing a slot, and goes through save() so it inherits the same stale-edit
  // check every other field edit gets. The database's composite foreign key
  // refuses a section belonging to another engagement.
  async function moveToSection(id: string, sectionId: string) {
    const current = reqs.find((x) => x.id === id);
    if (!current || current.section_id === sectionId) return;
    const position = reqs.filter((x) => x.section_id === sectionId).length;
    setOpenSec((s) => ({ ...s, [sectionId]: true }));
    await save(id, { section_id: sectionId, position });
  }

  async function renameSection(sec: Section, name: string) {
    if (!name.trim() || name === sec.name) return;
    await api.updateSection(pocId, sec.id, { name: name.trim(), position: sec.position });
    onStructureChanged?.();
  }
  async function removeSection(id: string) {
    await api.deleteSection(pocId, id);
    void api.listRequirements(pocId).then(setReqs);
    onStructureChanged?.();
  }

  if (sections.length === 0) {
    return (
      <div className="card">
        <p>Requirements live inside sections, and this engagement has none yet.</p>
        {staff && (
          <div className="stack">
            <div className="row" style={{ flexWrap: "wrap" }}>
              <button className="primary" onClick={() => {
                void (async () => {
                  for (const [i, n] of SUGGESTED_SECTIONS.entries()) await api.createSection(pocId, n, i);
                  onStructureChanged?.();
                })();
              }}>
                Add the eight standard sections
              </button>
              <DraftPanel pocId={pocId} sections={sections} onAccepted={refreshAfterDraft} />
            </div>
            <AddSection onAdd={addSection} />
          </div>
        )}
      </div>
    );
  }

  // Column count for colspan on the section header and detail rows. Customers
  // see every column except the delete action: toggle, capability, fit, demo,
  // date, priority, teams, key, customer = 9.
  const cols = staff ? 10 : 9;

  const visible = reqs.filter((r) => {
    if (fTeam && !r.team_codes.includes(fTeam)) return false;
    if (fPriority && r.priority !== fPriority) return false;
    if (fConfirm && r.customer_confirmation !== fConfirm) return false;
    if (fText && !r.capability.toLowerCase().includes(fText.toLowerCase())) return false;
    return true;
  });
  const filtered = visible.length !== reqs.length;
  const sorting = sort.col !== null;

  function toggleSort(col: SortCol) {
    setSort((s) => {
      if (s.col !== col) return { col, dir: defaultDir(col) };
      if (s.dir === defaultDir(col)) return { col, dir: s.dir === "asc" ? "desc" : "asc" };
      return { col: null, dir: "asc" };
    });
  }

  const sheetReq = sheetFor ? reqs.find((r) => r.id === sheetFor) : null;

  if (narrow) {
    return (
      <>
        {errors.new && <div className="err">{errors.new}</div>}
        <Summary reqs={reqs} />
        {staff && (
          <div style={{ marginBottom: 12 }}>
            <DraftPanel pocId={pocId} sections={sections} onAccepted={refreshAfterDraft} />
          </div>
        )}
        <input placeholder="Filter by capability…" style={{ marginBottom: 12 }}
          value={fText} onChange={(e) => setFText(e.target.value)} />
        <div className="row" style={{ gap: 8, marginBottom: 12, flexWrap: "wrap" }}>
          <select value={sort.col ?? ""} style={{ width: 180 }}
            onChange={(e) => {
              const col = e.target.value as SortCol | "";
              setSort(col ? { col, dir: defaultDir(col) } : { col: null, dir: "asc" });
            }}>
            <option value="">Section order</option>
            {SORT_COLUMNS.map((c) => (
              <option key={c.col} value={c.col}>{c.label}</option>
            ))}
          </select>
          {sort.col && (
            <button type="button" className="link"
              onClick={() => setSort((s) => ({ ...s, dir: s.dir === "asc" ? "desc" : "asc" }))}>
              {sort.dir === "desc" ? "↓" : "↑"}
            </button>
          )}
        </div>
        {sections.map((sec) => {
          const rows = sortRows(visible.filter((r) => r.section_id === sec.id), sort);
          if (rows.length === 0 && filtered) return null;
          return (
            <div key={sec.id} style={{ marginBottom: 16 }}>
              <div className="small muted" style={{ textTransform: "uppercase", letterSpacing: 1, fontSize: 10, margin: "0 0 6px 2px" }}>
                {sec.name} ({rows.length})
              </div>
              {rows.map((r) => (
                <div key={r.id} className="row" style={{ alignItems: "stretch", gap: 4, marginBottom: 6 }}>
                  <button className="rowcard grow" onClick={() => setSheetFor(r.id)}>
                    <div style={{ fontWeight: 600 }}>{r.capability || "(untitled)"}</div>
                    <div className="pills small">
                      <span className="pill">{LABEL[r.fit] ?? r.fit}</span>
                      {r.priority !== "unset" && <span className="pill">{LABEL[r.priority] ?? r.priority}</span>}
                      {r.is_universal && <span className="pill warn">KEY</span>}
                      {r.demonstrated_on && <span className="pill">shown {r.demonstrated_on.slice(5)}</span>}
                      <ConfirmBadge c={r.customer_confirmation} />
                    </div>
                    {errors[r.id] && <div className="small" style={{ color: "var(--bad)" }}>{errors[r.id]}</div>}
                  </button>
                  {staff && (
                    <span style={{ display: "flex", flexDirection: "column", justifyContent: "center" }}>
                      <button type="button" className="link" title={filtered ? "Clear filters to reorder" : sorting ? "Return to section order to reorder" : "Move up"}
                        disabled={filtered || sorting} onClick={() => moveRequirement(r.id, -1)}>↑</button>
                      <button type="button" className="link" title={filtered ? "Clear filters to reorder" : sorting ? "Return to section order to reorder" : "Move down"}
                        disabled={filtered || sorting} onClick={() => moveRequirement(r.id, 1)}>↓</button>
                    </span>
                  )}
                </div>
              ))}
              {staff && (
                <button className="link" onClick={() => addRow(sec.id)}>+ Add requirement</button>
              )}
            </div>
          );
        })}
        {staff && <AddSection onAdd={addSection} />}
        {sheetReq && (
          <Sheet title={sheetReq.capability || "Requirement"} onClose={() => setSheetFor(null)}>
            {saving[sheetReq.id] && <div className="small muted">Saving…</div>}
            {errors[sheetReq.id] && <div className="err">{errors[sheetReq.id]}</div>}
            {staff && (
              <div className="stack" style={{ marginBottom: 8 }}>
                <div>
                  <label>Capability</label>
                  <input defaultValue={sheetReq.capability}
                    onBlur={(e) => e.target.value !== sheetReq.capability && save(sheetReq.id, { capability: e.target.value })} />
                </div>
                <div>
                  <label>Section</label>
                  <select value={sheetReq.section_id}
                    onChange={(e) => moveToSection(sheetReq.id, e.target.value)}>
                    {sections.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
                  </select>
                </div>
                <div className="row" style={{ gap: 8 }}>
                  <div className="grow">
                    <label>Fit</label>
                    <Select value={sheetReq.fit} options={FIT_OPTIONS}
                      onChange={(v) => save(sheetReq.id, { fit: v as Requirement["fit"] })} />
                  </div>
                  <div className="grow">
                    <label>Priority</label>
                    <Select value={sheetReq.priority} options={PRIORITY_OPTIONS}
                      onChange={(v) => save(sheetReq.id, { priority: v as Requirement["priority"] })} />
                  </div>
                </div>
                <div>
                  <label>Teams</label>
                  <TeamSelect teams={teams} value={sheetReq.team_codes}
                    onChange={(codes) => save(sheetReq.id, { team_codes: codes })} />
                </div>
                <div className="row" style={{ gap: 8 }}>
                  <div className="grow">
                    <label>Shown on</label>
                    <input type="date" value={sheetReq.demonstrated_on ?? ""}
                      onChange={(e) => save(sheetReq.id, { demonstrated_on: e.target.value || null })} />
                  </div>
                  <label className="row" style={{ gap: 6, alignItems: "center", paddingTop: 16 }}>
                    <input type="checkbox" style={{ width: "auto" }} checked={sheetReq.is_universal}
                      onChange={(e) => save(sheetReq.id, { is_universal: e.target.checked })} />
                    <span className="small">Key Req</span>
                  </label>
                </div>
              </div>
            )}
            <RequirementDetail r={sheetReq} staff={staff} pocId={pocId} user={user}
              onSave={save} onConfirm={confirm} />
            {staff && (
              <div style={{ marginTop: 14 }}>
                <ConfirmButton className="link danger" title="Delete this requirement"
                  onConfirm={() => { setSheetFor(null); remove(sheetReq.id); }}>
                  Delete this requirement
                </ConfirmButton>
              </div>
            )}
          </Sheet>
        )}
      </>
    );
  }

  return (
    <>
      {errors.new && <div className="err">{errors.new}</div>}
      <Summary reqs={reqs} />

      {staff && (
        <div style={{ marginBottom: 12 }}>
          <DraftPanel pocId={pocId} sections={sections} onAccepted={refreshAfterDraft} />
        </div>
      )}

      <div className="card row" style={{ gap: 8, flexWrap: "wrap" }}>
        <input className="grow" style={{ minWidth: 200 }} placeholder="Filter by capability…"
          value={fText} onChange={(e) => setFText(e.target.value)} />
        <select style={{ width: 130 }} value={fTeam} onChange={(e) => setFTeam(e.target.value)}>
          <option value="">All teams</option>
          {teams.map((t) => <option key={t.id} value={t.code}>{t.code}</option>)}
        </select>
        <select style={{ width: 150 }} value={fPriority} onChange={(e) => setFPriority(e.target.value)}>
          <option value="">All priorities</option>
          {PRIORITY_OPTIONS.filter((p) => p !== "unset").map((p) => (
            <option key={p} value={p}>{LABEL[p]}</option>
          ))}
        </select>
        <select style={{ width: 220 }} value={fConfirm} onChange={(e) => setFConfirm(e.target.value)}>
          <option value="">Any confirmation</option>
          {["pending", "confirmed", "rejected"].map((c) => (
            <option key={c} value={c}>{LABEL[c]}</option>
          ))}
        </select>
        {sorting && (
          <>
            <span className="small muted">
              Sorted by {SORT_COLUMNS.find((c) => c.col === sort.col)?.label} {sort.dir === "desc" ? "↓" : "↑"}
            </span>
            <button className="link" onClick={() => setSort({ col: null, dir: "asc" })}>
              Section order
            </button>
          </>
        )}
        {filtered && (
          <>
            <span className="small muted">{visible.length} of {reqs.length}</span>
            <button className="link" onClick={() => { setFText(""); setFTeam(""); setFPriority(""); setFConfirm(""); }}>
              Clear
            </button>
          </>
        )}
      </div>

      <div className="tablewrap">
        <table>
          <thead>
            <tr>
              <th style={{ width: 28 }} />
              <SortTh col="capability" sort={sort} onSort={toggleSort}>Capability</SortTh>
              <SortTh col="fit" sort={sort} onSort={toggleSort} width={92}>Fit</SortTh>
              <SortTh col="demonstrable" sort={sort} onSort={toggleSort} width={92}>Demo</SortTh>
              <SortTh col="demonstrated_on" sort={sort} onSort={toggleSort} width={130}>Shown on</SortTh>
              <SortTh col="priority" sort={sort} onSort={toggleSort} width={120}>Priority</SortTh>
              <SortTh col="teams" sort={sort} onSort={toggleSort} width={130}>Teams</SortTh>
              <SortTh col="is_universal" sort={sort} onSort={toggleSort} width={76}
                title="Key requirements decide the engagement's pass/fail verdict">Key Req</SortTh>
              <SortTh col="customer_confirmation" sort={sort} onSort={toggleSort} width={130}>Customer</SortTh>
              {staff && <th style={{ width: 112 }} />}
            </tr>
          </thead>
          <tbody>
            {sections.map((sec) => {
              const rows = sortRows(visible.filter((r) => r.section_id === sec.id), sort);
              // While filtering, a section with no matches is noise.
              if (filtered && rows.length === 0) return null;
              return (
                <FragmentSection
                  key={sec.id} sec={sec} sections={sections} rows={rows} cols={cols} staff={staff}
                  pocId={pocId} user={user}
                  teams={teams} errors={errors} saving={saving} open={open}
                  expanded={filtered || !!openSec[sec.id]}
                  focusNext={focusNext}
                  onToggle={(id) => setOpen((o) => ({ ...o, [id]: !o[id] }))}
                  onToggleSection={() => setOpenSec((s) => ({ ...s, [sec.id]: !s[sec.id] }))}
                  onSave={save} onAdd={addRow} onRemove={remove} onConfirm={confirm}
                  onRenameSection={renameSection} onMoveSection={moveSection}
                  onRemoveSection={removeSection}
                  canReorder={!filtered && !sorting}
                  onMoveRequirement={moveRequirement}
                  onMoveToSection={moveToSection}
                />
              );
            })}
            {staff && (
              <tr>
                <td colSpan={cols}>
                  <AddSection onAdd={addSection} />
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>
    </>
  );
}

const SUGGESTED_SECTIONS = [
  "Data Ingestion & Integration", "Search & Investigation", "Observability & Monitoring",
  "Visualization & Dashboards", "Alerting & Incident Mgmt", "Security Operations (SIEM)",
  "AI & Advanced Analytics", "Platform Governance & Scale",
];

function SortTh({
  col, sort, onSort, width, title, children,
}: {
  col: SortCol; sort: SortState; onSort: (c: SortCol) => void;
  width?: number; title?: string; children: React.ReactNode;
}) {
  const active = sort.col === col;
  const aria = !active ? "none" : sort.dir === "asc" ? "ascending" : "descending";
  return (
    <th style={width ? { width } : undefined} title={title} aria-sort={aria}>
      <button type="button" className="th-sort" onClick={() => onSort(col)}>
        {children}
        {active ? (sort.dir === "asc" ? " ↑" : " ↓") : ""}
      </button>
    </th>
  );
}

/** Inline section creation -- sections are managed where they live now, on
 *  this table, not on a separate tab. */
function AddSection({ onAdd }: { onAdd: (name: string) => void }) {
  const [name, setName] = useState("");
  return (
    <form className="row" style={{ gap: 8 }}
      onSubmit={(e) => { e.preventDefault(); if (name.trim()) { onAdd(name); setName(""); } }}>
      <input placeholder="New section name…" style={{ maxWidth: 280 }}
        value={name} onChange={(e) => setName(e.target.value)} />
      <button className="link" disabled={!name.trim()}>+ Add section</button>
    </form>
  );
}

function Summary({ reqs }: { reqs: Requirement[] }) {
  const total = reqs.length;
  if (total === 0) return null;
  // Counts are derived here and nowhere stored. The spreadsheet this replaces
  // kept them by hand and they were already wrong.
  // Exceeds is a stronger meets, and counts as one everywhere.
  const meets = reqs.filter((r) => r.fit === "meets" || r.fit === "exceeds").length;
  const shown = reqs.filter((r) => r.demonstrated_on).length;
  const confirmed = reqs.filter((r) => r.customer_confirmation === "confirmed").length;
  const universal = reqs.filter((r) => r.is_universal);
  const universalConfirmed = universal.filter((r) => r.customer_confirmation === "confirmed").length;

  return (
    <div className="card summary-stats">
      <Stat label="Requirements" value={`${total}`} />
      <Stat label="Elastic meets" value={`${meets} / ${total}`} />
      <Stat label="Demonstrated" value={`${shown} / ${total}`} />
      <Stat label="Customer confirmed" value={`${confirmed} / ${total}`} />
      {universal.length > 0 && (
        <Stat label="Pass/fail confirmed" value={`${universalConfirmed} / ${universal.length}`} />
      )}
    </div>
  );
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div className="stat">
      <div className="stat-label">{label}</div>
      <div className="stat-value">{value}</div>
    </div>
  );
}

function FragmentSection(props: {
  sec: Section; sections: Section[];
  rows: Requirement[]; cols: number; staff: boolean; teams: Team[];
  pocId: string; user: User;
  errors: Record<string, string>; saving: Record<string, boolean>; open: Record<string, boolean>;
  expanded: boolean;
  focusNext: React.RefObject<string | null>;
  onToggle: (id: string) => void;
  onToggleSection: () => void;
  onSave: (id: string, patch: Partial<Requirement>) => void;
  onAdd: (sectionId: string) => void;
  onRemove: (id: string) => void;
  onConfirm: (id: string, c: Confirmation) => void;
  onRenameSection: (sec: Section, name: string) => void;
  onMoveSection: (id: string, dir: -1 | 1) => void;
  onRemoveSection: (id: string) => void;
  canReorder: boolean;
  onMoveRequirement: (id: string, dir: -1 | 1) => void;
  onMoveToSection: (id: string, sectionId: string) => void;
}) {
  const { sec, rows, cols, staff, expanded } = props;
  const stop = (e: React.SyntheticEvent) => e.stopPropagation();
  return (
    <>
      <tr className="section-head" onClick={props.onToggleSection}>
        <td colSpan={cols}>
          {staff ? (
            <span className="row" style={{ gap: 6 }}>
              <button className="link section-toggle" type="button"
                aria-expanded={expanded}
                title={expanded ? "Hide requirements" : "Show requirements"}
                onClick={(e) => { e.stopPropagation(); props.onToggleSection(); }}>
                {expanded ? "▾" : "▸"}
              </button>
              <input className="section-name grow" defaultValue={sec.name}
                onClick={stop} onFocus={stop}
                onBlur={(e) => props.onRenameSection(sec, e.target.value)} />
              <span className="muted small">({rows.length})</span>
              <button className="link" title="Move section up" onClick={(e) => { e.stopPropagation(); props.onMoveSection(sec.id, -1); }}>↑</button>
              <button className="link" title="Move section down" onClick={(e) => { e.stopPropagation(); props.onMoveSection(sec.id, 1); }}>↓</button>
              <span onClick={stop} onMouseDown={stop}>
                <ConfirmButton title="Deletes the section AND every requirement inside it"
                  armedLabel="Delete all?" className="link danger"
                  onConfirm={() => props.onRemoveSection(sec.id)}>×</ConfirmButton>
              </span>
            </span>
          ) : (
            <span className="row" style={{ gap: 6 }}>
              <button className="link section-toggle" type="button"
                aria-expanded={expanded}
                title={expanded ? "Hide requirements" : "Show requirements"}>
                {expanded ? "▾" : "▸"}
              </button>
              {sec.name} <span className="muted small">({rows.length})</span>
            </span>
          )}
        </td>
      </tr>
      {expanded && rows.map((r) => (
        <Row key={r.id} r={r} {...props} />
      ))}
      {expanded && staff && (
        <tr>
          <td colSpan={cols}>
            <button className="link" onClick={() => props.onAdd(sec.id)}>+ Add requirement</button>
          </td>
        </tr>
      )}
    </>
  );
}

function Row({
  r, staff, teams, errors, saving, open, focusNext, onToggle, onSave, onRemove, onConfirm, cols,
  pocId, user, canReorder, onMoveRequirement, sections, onMoveToSection,
}: {
  r: Requirement; staff: boolean; teams: Team[]; cols: number; pocId: string; user: User;
  sections: Section[];
  errors: Record<string, string>; saving: Record<string, boolean>; open: Record<string, boolean>;
  focusNext: React.RefObject<string | null>;
  onToggle: (id: string) => void;
  onSave: (id: string, patch: Partial<Requirement>) => void;
  onRemove: (id: string) => void;
  onConfirm: (id: string, c: Confirmation) => void;
  canReorder: boolean;
  onMoveRequirement: (id: string, dir: -1 | 1) => void;
  onMoveToSection: (id: string, sectionId: string) => void;
}) {
  const [cap, setCap] = useState(r.capability);
  const capRef = useRef<HTMLInputElement>(null);

  useEffect(() => setCap(r.capability), [r.capability]);

  // A freshly added row gets focus and its placeholder text selected, so typing
  // replaces it immediately.
  useEffect(() => {
    if (focusNext.current === r.id) {
      capRef.current?.focus();
      capRef.current?.select();
      focusNext.current = null;
    }
  }, [r.id, focusNext]);

  const ro = !staff;
  return (
    <>
      <tr>
        <td>
          <button className="link" onClick={() => onToggle(r.id)} title="Details">
            {open[r.id] ? "▾" : "▸"}
          </button>
        </td>
        <td>
          <input
            ref={capRef} value={cap} readOnly={ro}
            onChange={(e) => setCap(e.target.value)}
            onBlur={() => cap !== r.capability && onSave(r.id, { capability: cap })}
          />
          {errors[r.id] && <div className="small" style={{ color: "var(--bad)" }}>{errors[r.id]}</div>}
        </td>
        <td>
          <Select value={r.fit} options={FIT_OPTIONS} disabled={ro}
            onChange={(v) => onSave(r.id, { fit: v as Requirement["fit"] })} />
        </td>
        <td>
          <Select value={r.demonstrable} options={DEMO_OPTIONS} disabled={ro}
            onChange={(v) => onSave(r.id, { demonstrable: v as Requirement["demonstrable"] })} />
        </td>
        <td>
          <input type="date" value={r.demonstrated_on ?? ""} readOnly={ro}
            onChange={(e) => onSave(r.id, { demonstrated_on: e.target.value || null })} />
        </td>
        <td>
          <Select value={r.priority} options={PRIORITY_OPTIONS} disabled={ro}
            onChange={(v) => onSave(r.id, { priority: v as Requirement["priority"] })} />
        </td>
        <td>
          <TeamSelect teams={teams} value={r.team_codes} disabled={ro}
            onChange={(codes) => {
              if (codes.join(",") !== r.team_codes.join(",")) onSave(r.id, { team_codes: codes });
            }} />
        </td>
        <td style={{ textAlign: "center" }}>
          <input type="checkbox" style={{ width: "auto" }} checked={r.is_universal} disabled={ro}
            title="Key requirement: part of the agreed pass/fail bar for this engagement"
            onChange={(e) => onSave(r.id, { is_universal: e.target.checked })} />
          {keyPriorityMismatch(r) && (
            <span title="Unusual: this requirement decides the outcome but the customer rated it below High. Confirm it really belongs in the pass/fail bar."
              style={{ color: "var(--warn)", marginLeft: 4, cursor: "help" }}>⚠</span>
          )}
        </td>
        <td>
          {staff ? (
            <ConfirmBadge c={r.customer_confirmation} />
          ) : (
            <Select
              value={r.customer_confirmation}
              options={["pending", "confirmed", "rejected"]}
              onChange={(v) => onConfirm(r.id, v as Confirmation)}
            />
          )}
        </td>
        {staff && (
          <td>
            {saving[r.id] ? (
              <span className="saving">…</span>
            ) : (
              <span className="row" style={{ gap: 2, justifyContent: "flex-end" }}>
                <button type="button" className="link" title={canReorder ? "Move up" : "Clear filters or column sort to reorder"}
                  disabled={!canReorder} onClick={() => onMoveRequirement(r.id, -1)}>↑</button>
                <button type="button" className="link" title={canReorder ? "Move down" : "Clear filters or column sort to reorder"}
                  disabled={!canReorder} onClick={() => onMoveRequirement(r.id, 1)}>↓</button>
                <SectionMoveButton sections={sections} currentSectionId={r.section_id}
                  onMove={(sectionId) => onMoveToSection(r.id, sectionId)} />
                <ConfirmButton title="Delete this requirement" onConfirm={() => onRemove(r.id)}>×</ConfirmButton>
              </span>
            )}
          </td>
        )}
      </tr>
      {open[r.id] && (
        <tr>
          <td />
          <td colSpan={cols - 1}>
            <RequirementDetail r={r} staff={staff} pocId={pocId} user={user}
              onSave={onSave} onConfirm={onConfirm} />
          </td>
        </tr>
      )}
    </>
  );
}


/** Everything below the fold for one requirement: prose, evidence, discussion,
 *  history, and the customer's confirmation control. Shared by the desktop
 *  expanded row and the phone sheet. */
function RequirementDetail({ r, staff, pocId, user, onSave, onConfirm }: {
  r: Requirement; staff: boolean; pocId: string; user: User;
  onSave: (id: string, patch: Partial<Requirement>) => void;
  onConfirm: (id: string, c: Confirmation) => void;
}) {
  const ro = !staff;
  return (
            <div className="stack" style={{ padding: "8px 0 14px" }}>
              <div className="audience customer">
                <div className="audience-tag">
                  <span className="pill ok">Customer-visible</span>
                  <span>On the report and in the customer's view</span>
                </div>
                <Field label="Description" value={r.description} readOnly={ro}
                  onSave={(v) => onSave(r.id, { description: v })} />
                <Field label="Demo plan — what we would show" value={r.demo_plan} readOnly={ro}
                  onSave={(v) => onSave(r.id, { demo_plan: v })} />
              </div>
              {/* Absent from the payload entirely for customers, so this never renders for them. */}
              {r.elastic_only_notes !== undefined && (
                <div className="audience staff">
                  <div className="audience-tag">
                    <span className="pill">Elastic only</span>
                    <span>Never shown to the customer, never in the PDF</span>
                  </div>
                  <Field
                    label="Internal notes"
                    value={r.elastic_only_notes} readOnly={ro}
                    onSave={(v) => onSave(r.id, { elastic_only_notes: v })}
                  />
                </div>
              )}
              {staff && (
                <label className="row" style={{ gap: 6 }}>
                  <input type="checkbox" style={{ width: "auto" }} checked={r.reviewed_internal}
                    onChange={(e) => onSave(r.id, { reviewed_internal: e.target.checked })} />
                  Reviewed by the Elastic team
                </label>
              )}
              {keyPriorityMismatch(r) && (
                <div className="small" style={{ color: "var(--warn)" }}>
                  This is a key requirement (it decides the pass/fail verdict), but the
                  customer's priority is {LABEL[r.priority] === "—" ? "unset" : LABEL[r.priority]}.
                  Key requirements are usually drawn from the customer's High or Critical
                  items — confirm this one really belongs in the bar.
                </div>
              )}
              {r.confirmed_at && (
                <div className="small muted">
                  Customer confirmation recorded {new Date(r.confirmed_at).toLocaleString()}
                </div>
              )}
              {!staff && (
                <label className="row" style={{ gap: 8, alignItems: "center" }}>
                  <span className="small" style={{ fontWeight: 650 }}>Your confirmation</span>
                  <Select
                    value={r.customer_confirmation}
                    options={["pending", "confirmed", "rejected"]}
                    onChange={(v) => onConfirm(r.id, v as Confirmation)}
                  />
                </label>
              )}
              <EvidencePanel pocId={pocId} requirementId={r.id} canEdit={staff} />
              <Comments pocId={pocId} requirementId={r.id} user={user} />
              {staff && <AddToLibrary pocId={pocId} requirementId={r.id} />}
              {staff && <History pocId={pocId} requirementId={r.id} />}
            </div>
  );
}

/** A key requirement the customer rated below High is usually a mistake --
 * either the priority is stale or the bar includes something they don't
 * actually insist on. Surfaced as a hint, never enforced. */
function keyPriorityMismatch(r: Requirement): boolean {
  return r.is_universal && !["high", "very_high", "critical"].includes(r.priority);
}

function Field({
  label, value, readOnly, onSave,
}: { label: string; value: string; readOnly: boolean; onSave: (v: string) => void }) {
  return <ProseField label={label} value={value} readOnly={readOnly} onSave={onSave} />;
}

function Select({
  value, options, disabled, onChange,
}: { value: string; options: readonly string[]; disabled?: boolean; onChange: (v: string) => void }) {
  return (
    <select value={value} disabled={disabled} onChange={(e) => onChange(e.target.value)}>
      {options.map((o) => (
        <option key={o} value={o}>{LABEL[o] ?? o}</option>
      ))}
    </select>
  );
}

function sameCodes(a: string[], b: string[]): boolean {
  return a.length === b.length && a.every((c, i) => c === b[i]);
}

/** Regroups one requirement under a different section. Its comments, evidence,
 *  history, and use-case links all key off the requirement, so only the
 *  grouping changes -- nothing about the engagement's state moves with it. */
function SectionMoveButton({ sections, currentSectionId, onMove }: {
  sections: Section[];
  currentSectionId: string;
  onMove: (sectionId: string) => void;
}) {
  const targets = sections.filter((s) => s.id !== currentSectionId);
  const { open, setOpen, triggerRef, panelRef, style } = useAnchoredPanel({
    contentKey: targets.length,
  });
  if (targets.length === 0) return null;

  return (
    <>
      <button
        ref={triggerRef} type="button" className="link"
        aria-haspopup="menu" aria-expanded={open}
        title="Move to another section" onClick={() => setOpen((o) => !o)}
      >
        ⇄
      </button>
      {open && createPortal(
        <div ref={panelRef} className="popover-panel" role="menu" style={style}>
          <div className="popover-heading">Move to section</div>
          {targets.map((s) => (
            <button
              key={s.id} type="button" role="menuitem" className="popover-item"
              onClick={() => { setOpen(false); onMove(s.id); }}
            >
              {s.name}
            </button>
          ))}
        </div>,
        document.body,
      )}
    </>
  );
}

/** Checkbox dropdown of this engagement's teams. Saves on each toggle.
 *  The panel is portaled so `.tablewrap`'s overflow does not clip it. */
function TeamSelect({
  teams, value, disabled, onChange,
}: {
  teams: Team[];
  value: string[];
  disabled?: boolean;
  onChange: (codes: string[]) => void;
}) {
  const { open, setOpen, triggerRef, panelRef, style } = useAnchoredPanel({
    contentKey: teams.length,
  });

  const summary = value.join(", ");
  if (disabled) {
    return (
      <span className="team-select-readonly" title={summary || undefined}>
        {summary || "—"}
      </span>
    );
  }

  function toggle(code: string) {
    const next = new Set(value);
    if (next.has(code)) next.delete(code);
    else next.add(code);
    const ordered = teams.map((t) => t.code).filter((c) => next.has(c));
    if (!sameCodes(ordered, value)) onChange(ordered);
  }

  return (
    <div className="team-select">
      <button
        ref={triggerRef} type="button" className={"team-select-trigger" + (value.length ? "" : " empty")}
        aria-haspopup="listbox" aria-expanded={open}
        aria-label={summary ? `Teams: ${summary}` : "Teams"}
        title={summary || "Select teams"}
        onClick={() => setOpen((o) => !o)}
      >
        <span>{summary || "Select…"}</span>
        <span className="muted" aria-hidden>▾</span>
      </button>
      {open && createPortal(
        <div
          ref={panelRef} className="popover-panel" role="listbox" aria-multiselectable="true"
          style={style}
        >
          {teams.length === 0 ? (
            <div className="small muted" style={{ padding: "8px 10px" }}>
              Add teams on the Teams tab.
            </div>
          ) : teams.map((t) => {
            const on = value.includes(t.code);
            return (
              <label key={t.id} className="row popover-option">
                <input type="checkbox" style={{ width: "auto" }} checked={on}
                  onChange={() => toggle(t.code)} />
                <span style={{ fontWeight: 600 }}>{t.code}</span>
                {t.name && t.name !== t.code && <span className="muted">{t.name}</span>}
              </label>
            );
          })}
        </div>,
        document.body,
      )}
    </div>
  );
}

function ConfirmBadge({ c }: { c: Confirmation }) {
  const cls = c === "confirmed" ? "ok" : c === "rejected" ? "bad" : "warn";
  return <span className={`pill status ${cls}`}>{LABEL[c]}</span>;
}

/**
 * Promotes a requirement into the shared library. Internal notes, dates, and
 * confirmations are stripped by the server -- only the reusable parts travel.
 */
function AddToLibrary({ pocId, requirementId }: { pocId: string; requirementId: string }) {
  const [state, setState] = useState<"idle" | "busy" | "done" | "error">("idle");
  const [err, setErr] = useState("");

  if (state === "done") {
    return <div className="small" style={{ color: "var(--ok)" }}>Added to the shared library.</div>;
  }
  return (
    <div className="row" style={{ gap: 8 }}>
      <button disabled={state === "busy"} onClick={async () => {
        setState("busy");
        try {
          await api.addRequirementToCatalog(pocId, requirementId);
          setState("done");
        } catch (e) {
          setErr(e instanceof Error ? e.message : "Could not add");
          setState("error");
        }
      }}>
        {state === "busy" ? "Adding…" : "Add to library"}
      </button>
      <span className="small muted">
        Reusable in future engagements. Internal notes and dates are not copied.
      </span>
      {err && <span className="small" style={{ color: "var(--bad)" }}>{err}</span>}
    </div>
  );
}


/**
 * The requirement's own audit trail: who changed which field from what to
 * what, when it was demonstrated and via which demo, and confirmations.
 * Staff only -- the trail names internal-note edits. Loaded on demand.
 */
function History({ pocId, requirementId }: { pocId: string; requirementId: string }) {
  const [events, setEvents] = useState<AuditRow[] | null>(null);
  const [open, setOpen] = useState(false);

  useEffect(() => {
    if (open && events === null) {
      api.requirementHistory(pocId, requirementId).then(setEvents).catch(() => setEvents([]));
    }
  }, [open, events, pocId, requirementId]);

  if (!open) {
    return (
      <button className="small" style={{ alignSelf: "flex-start" }} onClick={() => setOpen(true)}>
        History
      </button>
    );
  }
  return (
    <div>
      <div className="small muted" style={{ textTransform: "uppercase", letterSpacing: 1, fontSize: 10, marginBottom: 6 }}>
        Change history
      </div>
      {events === null ? (
        <p className="muted small">Loading…</p>
      ) : events.length === 0 ? (
        <p className="muted small">No recorded changes yet — history starts when a field changes.</p>
      ) : (
        events.map((e) => (
          <div className="row small" key={e.id} style={{ padding: "2px 0", alignItems: "baseline" }}>
            <span className="muted" style={{ whiteSpace: "nowrap" }}>
              {new Date(e.occurred_at).toLocaleString()}
            </span>
            <span className="muted">{e.actor_email}</span>
            <span className="grow">{historyLine(e)}</span>
          </div>
        ))
      )}
    </div>
  );
}

function historyLine(e: AuditRow): string {
  const d = e.detail ?? {};
  switch (e.action) {
    case "requirement.confirm":
      return `confirmation set to ${String(d.confirmation ?? "?")}`;
    case "requirement.demonstrated":
      return `demonstrated via demo “${String(d.via_demo ?? "?")}”`;
    case "requirement.update": {
      const ch = (d.changes ?? {}) as Record<string, [string, string]>;
      const parts = Object.entries(ch).map(([field, [from, to]]) =>
        from === "" ? `${field} set to “${to}”` : to === "" ? `${field} cleared (was “${from}”)` : `${field}: “${from}” → “${to}”`);
      return parts.length ? parts.join(" · ") : "edited (details not recorded before change tracking)";
    }
    default:
      return e.action.replace("requirement.", "");
  }
}
