import { useEffect, useState } from "react";
import ConfirmButton from "./ConfirmButton";
import {
  api, canAuthor, ORG_SIDE_LABEL,
  type OrgSide, type Stakeholder, type StakeholderInput, type User,
} from "./api";

/**
 * The engagement's cast list: who is involved, on which side, and in what role.
 *
 * It exists to make attendance a tick rather than a retype. Recording a
 * fortnight of daily office hours by hand meant the same five names typed
 * fifteen times, and a name typed fifteen times is spelled several ways.
 *
 * Readable by the customer -- their own people are on it -- and writable by
 * staff, the same split the rest of the authoring surface uses.
 */
export default function StakeholdersPanel({ pocId, user }: {
  pocId: string; user: User;
}) {
  const [people, setPeople] = useState<Stakeholder[]>([]);
  const [err, setErr] = useState("");
  const [loading, setLoading] = useState(true);
  const staff = canAuthor(user);

  const reload = () => api.listStakeholders(pocId).then(setPeople);

  useEffect(() => {
    reload().catch((e) => setErr(e.message)).finally(() => setLoading(false));
  }, [pocId]);

  const run = async (fn: () => Promise<unknown>) => {
    setErr("");
    try {
      await fn();
      await reload();
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Could not save");
    }
  };

  if (loading) return <p className="muted">Loading…</p>;

  // Grouped by side, because "who is on the customer's team" is the question
  // actually being asked of this list.
  const sides: OrgSide[] = ["customer", "elastic", "partner"];

  return (
    <div className="stack">
      {err && <div className="err">{err}</div>}

      <div className="card">
        <div className="row">
          <strong className="grow">People on this engagement</strong>
          <span className="small muted">
            {people.length === 0 ? "" : `${people.length} on the list`}
          </span>
        </div>
        <p className="small muted" style={{ marginTop: 4 }}>
          Add someone once here and they can be ticked off as attending any
          meeting. Correcting a name or a role here fixes every session they
          attended, including in the report.
        </p>
        {staff && <AddPerson onAdd={(body) => run(() => api.createStakeholder(pocId, body))} />}
      </div>

      {people.length === 0 ? (
        <div className="card muted">
          Nobody on the list yet.{staff ? " Add the people you meet with." : ""}
        </div>
      ) : (
        sides.map((side) => {
          const group = people.filter((p) => p.org_side === side);
          if (group.length === 0) return null;
          return (
            <div className="card" key={side}>
              <div className="row" style={{ marginBottom: 8 }}>
                <strong className="grow">{ORG_SIDE_LABEL[side]}</strong>
                <span className="pill">{group.length}</span>
              </div>
              <div className="stack" style={{ gap: 8 }}>
                {group.map((p) => (
                  <PersonRow key={p.id} p={p} staff={staff}
                    onSave={(body) => run(() => api.updateStakeholder(pocId, p.id, body))}
                    onDelete={() => run(() => api.deleteStakeholder(pocId, p.id))} />
                ))}
              </div>
            </div>
          );
        })
      )}
    </div>
  );
}

function AddPerson({ onAdd }: { onAdd: (body: StakeholderInput) => Promise<void> }) {
  const [name, setName] = useState("");
  const [role, setRole] = useState("");
  const [side, setSide] = useState<OrgSide>("customer");

  return (
    <form className="row" style={{ gap: 8, marginTop: 10, flexWrap: "wrap" }}
      onSubmit={(e) => {
        e.preventDefault();
        if (!name.trim()) return;
        void onAdd({ name: name.trim(), role: role.trim(), org_side: side })
          .then(() => { setName(""); setRole(""); });
      }}>
      <input className="grow" placeholder="Name" style={{ minWidth: 160 }}
        value={name} onChange={(e) => setName(e.target.value)} />
      <input className="grow" placeholder="Role — e.g. SOC Manager" style={{ minWidth: 160 }}
        value={role} onChange={(e) => setRole(e.target.value)} />
      <select style={{ width: 130 }} value={side}
        onChange={(e) => setSide(e.target.value as OrgSide)}>
        {(["customer", "elastic", "partner"] as OrgSide[]).map((s) => (
          <option key={s} value={s}>{ORG_SIDE_LABEL[s]}</option>
        ))}
      </select>
      <button className="primary" disabled={!name.trim()}>Add</button>
    </form>
  );
}

/** Fields save on blur, matching how requirements and use cases edit. */
function PersonRow({ p, staff, onSave, onDelete }: {
  p: Stakeholder; staff: boolean;
  onSave: (body: StakeholderInput) => Promise<void>;
  onDelete: () => Promise<void>;
}) {
  if (!staff) {
    return (
      <div className="row">
        <strong>{p.name}</strong>
        {p.role && <span className="muted small">{p.role}</span>}
        <span className="grow" />
        {p.attended > 0 && <span className="pill">{p.attended} attended</span>}
      </div>
    );
  }
  return (
    <div className="row" style={{ gap: 8, flexWrap: "wrap" }}>
      <input className="grow" defaultValue={p.name} style={{ minWidth: 150 }}
        onBlur={(e) => e.target.value.trim() !== p.name &&
          void onSave({ name: e.target.value })} />
      <input className="grow" defaultValue={p.role} placeholder="Role" style={{ minWidth: 150 }}
        onBlur={(e) => e.target.value.trim() !== p.role &&
          void onSave({ role: e.target.value })} />
      <input className="grow" defaultValue={p.email} placeholder="Email" style={{ minWidth: 150 }}
        onBlur={(e) => e.target.value.trim() !== p.email &&
          void onSave({ email: e.target.value })} />
      <select style={{ width: 120 }} value={p.org_side}
        onChange={(e) => void onSave({ org_side: e.target.value as OrgSide })}>
        {(["customer", "elastic", "partner"] as OrgSide[]).map((s) => (
          <option key={s} value={s}>{ORG_SIDE_LABEL[s]}</option>
        ))}
      </select>
      <span className="pill" title="Sessions held that this person attended">
        {p.attended}
      </span>
      <ConfirmButton
        title="Remove from the list — sessions they attended keep their name"
        onConfirm={onDelete}>×</ConfirmButton>
    </div>
  );
}
