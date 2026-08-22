import { useEffect, useRef, useState } from "react";
import {
  api, DEMO_OPTIONS, FIT_OPTIONS, isElastic, LABEL, PRIORITY_OPTIONS,
  type Confirmation, type Requirement, type Section, type Team, type User,
} from "./api";

/**
 * The data-entry surface. Fast fields (fit, priority, teams, flags) sit inline in
 * a compact grid; prose fields live in an expandable panel so they do not make
 * every row tall. Edits save on change for controls and on blur for text.
 */
export default function RequirementsTable({
  pocId, user, teams, sections, onNeedSections,
}: {
  pocId: string; user: User; teams: Team[]; sections: Section[];
  onNeedSections: () => void;
}) {
  const [reqs, setReqs] = useState<Requirement[]>([]);
  const [loading, setLoading] = useState(true);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [saving, setSaving] = useState<Record<string, boolean>>({});
  const [open, setOpen] = useState<Record<string, boolean>>({});
  const focusNext = useRef<string | null>(null);

  const staff = isElastic(user);

  useEffect(() => {
    api.listRequirements(pocId).then(setReqs).finally(() => setLoading(false));
  }, [pocId]);

  function setErr(id: string, msg: string) {
    setErrors((e) => ({ ...e, [id]: msg }));
  }

  async function save(id: string, patch: Partial<Requirement>) {
    setSaving((s) => ({ ...s, [id]: true }));
    try {
      const updated = await api.updateRequirement(pocId, id, patch);
      setReqs((rs) => rs.map((r) => (r.id === id ? updated : r)));
      setErr(id, "");
    } catch (e) {
      setErr(id, e instanceof Error ? e.message : "Could not save");
    } finally {
      setSaving((s) => ({ ...s, [id]: false }));
    }
  }

  async function addRow(sectionId: string) {
    try {
      const created = await api.createRequirement(pocId, sectionId, "New requirement");
      setReqs((rs) => [...rs, created]);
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

  if (sections.length === 0) {
    return (
      <div className="card">
        <p>Requirements live inside sections, and this engagement has none yet.</p>
        {staff && <button className="primary" onClick={onNeedSections}>Add a section</button>}
      </div>
    );
  }

  // Column count for colspan on the section header and detail rows. Customers
  // see every column except the delete action: toggle, capability, fit, demo,
  // date, priority, teams, key, customer = 9.
  const cols = staff ? 10 : 9;

  return (
    <>
      {errors.new && <div className="err">{errors.new}</div>}
      <Summary reqs={reqs} />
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
              <th style={{ width: 64 }}>Key</th>
              <th style={{ width: 110 }}>Customer</th>
              {staff && <th style={{ width: 40 }} />}
            </tr>
          </thead>
          <tbody>
            {sections.map((sec) => {
              const rows = reqs.filter((r) => r.section_id === sec.id);
              return (
                <FragmentSection
                  key={sec.id} sec={sec} rows={rows} cols={cols} staff={staff}
                  teams={teams} errors={errors} saving={saving} open={open}
                  focusNext={focusNext}
                  onToggle={(id) => setOpen((o) => ({ ...o, [id]: !o[id] }))}
                  onSave={save} onAdd={addRow} onRemove={remove} onConfirm={confirm}
                />
              );
            })}
          </tbody>
        </table>
      </div>
    </>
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
    <div className="card row small" style={{ gap: 24, flexWrap: "wrap" }}>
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
    <div>
      <div className="muted" style={{ fontSize: 11 }}>{label}</div>
      <div style={{ fontSize: 16, fontWeight: 650 }}>{value}</div>
    </div>
  );
}

function FragmentSection(props: {
  sec: Section; rows: Requirement[]; cols: number; staff: boolean; teams: Team[];
  errors: Record<string, string>; saving: Record<string, boolean>; open: Record<string, boolean>;
  focusNext: React.RefObject<string | null>;
  onToggle: (id: string) => void;
  onSave: (id: string, patch: Partial<Requirement>) => void;
  onAdd: (sectionId: string) => void;
  onRemove: (id: string) => void;
  onConfirm: (id: string, c: Confirmation) => void;
}) {
  const { sec, rows, cols, staff } = props;
  return (
    <>
      <tr className="section-head">
        <td colSpan={cols}>
          {sec.name} <span className="muted small">({rows.length})</span>
        </td>
      </tr>
      {rows.map((r) => (
        <Row key={r.id} r={r} {...props} />
      ))}
      {staff && (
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
}: {
  r: Requirement; staff: boolean; teams: Team[]; cols: number;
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
            title="Decides the engagement outcome"
            onChange={(e) => onSave(r.id, { is_universal: e.target.checked })} />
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
              <button className="link danger" title="Delete" onClick={() => onRemove(r.id)}>×</button>
            )}
          </td>
        )}
      </tr>
      {open[r.id] && (
        <tr>
          <td />
          <td colSpan={cols - 1}>
            <div className="stack" style={{ padding: "8px 0 14px" }}>
              <Field label="Description" value={r.description} readOnly={ro}
                onSave={(v) => onSave(r.id, { description: v })} />
              <Field label="Demo plan — what we would show" value={r.demo_plan} readOnly={ro}
                onSave={(v) => onSave(r.id, { demo_plan: v })} />
              {/* Absent from the payload entirely for customers, so this never renders for them. */}
              {r.elastic_only_notes !== undefined && (
                <Field
                  label="Elastic-only notes — never shown to the customer"
                  value={r.elastic_only_notes} readOnly={ro}
                  onSave={(v) => onSave(r.id, { elastic_only_notes: v })}
                />
              )}
              {staff && (
                <label className="row" style={{ gap: 6 }}>
                  <input type="checkbox" style={{ width: "auto" }} checked={r.reviewed_internal}
                    onChange={(e) => onSave(r.id, { reviewed_internal: e.target.checked })} />
                  Reviewed by the Elastic team
                </label>
              )}
              {r.confirmed_at && (
                <div className="small muted">
                  Customer confirmation recorded {new Date(r.confirmed_at).toLocaleString()}
                </div>
              )}
            </div>
          </td>
        </tr>
      )}
    </>
  );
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
  return <span className={`pill ${cls}`}>{LABEL[c]}</span>;
}
