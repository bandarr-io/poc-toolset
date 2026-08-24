import { useEffect, useRef, useState } from "react";
import ConfirmButton from "./ConfirmButton";
import {
  api, ApiError, DEMO_OPTIONS, FIT_OPTIONS, isElastic, LABEL, PRIORITY_OPTIONS,
  type Confirmation, type Requirement, type Section, type Team, type User,
} from "./api";
import Comments from "./Comments";
import { type AuditRow } from "./api";
import { DraftPanel } from "./DraftPanel";
import { Sheet, useNarrow } from "./mobile";
import EvidencePanel from "./EvidencePanel";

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

  const staff = isElastic(user);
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
        {sections.map((sec) => {
          const rows = visible.filter((r) => r.section_id === sec.id);
          if (rows.length === 0 && filtered) return null;
          return (
            <div key={sec.id} style={{ marginBottom: 16 }}>
              <div className="small muted" style={{ textTransform: "uppercase", letterSpacing: 1, fontSize: 10, margin: "0 0 6px 2px" }}>
                {sec.name} ({rows.length})
              </div>
              {rows.map((r) => (
                <button key={r.id} className="rowcard" onClick={() => setSheetFor(r.id)}>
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
              <th>Capability</th>
              <th style={{ width: 92 }}>Fit</th>
              <th style={{ width: 92 }}>Demo</th>
              <th style={{ width: 130 }}>Shown on</th>
              <th style={{ width: 120 }}>Priority</th>
              <th style={{ width: 130 }}>Teams</th>
              <th style={{ width: 76 }} title="Key requirements decide the engagement's pass/fail verdict">Key Req</th>
              <th style={{ width: 130 }}>Customer</th>
              {staff && <th style={{ width: 40 }} />}
            </tr>
          </thead>
          <tbody>
            {sections.map((sec) => {
              const rows = visible.filter((r) => r.section_id === sec.id);
              // While filtering, a section with no matches is noise.
              if (filtered && rows.length === 0) return null;
              return (
                <FragmentSection
                  key={sec.id} sec={sec} rows={rows} cols={cols} staff={staff}
                  pocId={pocId} user={user}
                  teams={teams} errors={errors} saving={saving} open={open}
                  expanded={filtered || !!openSec[sec.id]}
                  focusNext={focusNext}
                  onToggle={(id) => setOpen((o) => ({ ...o, [id]: !o[id] }))}
                  onToggleSection={() => setOpenSec((s) => ({ ...s, [sec.id]: !s[sec.id] }))}
                  onSave={save} onAdd={addRow} onRemove={remove} onConfirm={confirm}
                  onRenameSection={renameSection} onMoveSection={moveSection}
                  onRemoveSection={removeSection}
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
  const meets = reqs.filter((r) => r.fit === "meets").length;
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
  sec: Section; rows: Requirement[]; cols: number; staff: boolean; teams: Team[];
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
  pocId, user,
}: {
  r: Requirement; staff: boolean; teams: Team[]; cols: number; pocId: string; user: User;
  errors: Record<string, string>; saving: Record<string, boolean>; open: Record<string, boolean>;
  focusNext: React.RefObject<string | null>;
  onToggle: (id: string) => void;
  onSave: (id: string, patch: Partial<Requirement>) => void;
  onRemove: (id: string) => void;
  onConfirm: (id: string, c: Confirmation) => void;
}) {
  const [cap, setCap] = useState(r.capability);
  const [teamText, setTeamText] = useState(r.team_codes.join(", "));
  const capRef = useRef<HTMLInputElement>(null);

  useEffect(() => setCap(r.capability), [r.capability]);
  useEffect(() => setTeamText(r.team_codes.join(", ")), [r.team_codes]);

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
          <input
            value={teamText} readOnly={ro} placeholder={teams.map((t) => t.code).slice(0, 3).join(", ")}
            title="Comma-separated team codes"
            onChange={(e) => setTeamText(e.target.value)}
            onBlur={() => {
              const codes = teamText.split(",").map((s) => s.trim()).filter(Boolean);
              if (codes.join(",") !== r.team_codes.join(",")) onSave(r.id, { team_codes: codes });
            }}
          />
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
              <ConfirmButton title="Delete this requirement" onConfirm={() => onRemove(r.id)}>×</ConfirmButton>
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
  const [v, setV] = useState(value);
  useEffect(() => setV(value), [value]);
  return (
    <div>
      <label>{label}</label>
      <textarea value={v} readOnly={readOnly} onChange={(e) => setV(e.target.value)}
        onBlur={() => v !== value && onSave(v)} />
    </div>
  );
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
