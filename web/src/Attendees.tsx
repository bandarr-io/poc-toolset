import { useState } from "react";
import {
  api, ORG_SIDE_LABEL, toAttendeeInput,
  type AttendeeInput, type Meeting, type OrgSide, type Stakeholder,
} from "./api";

/**
 * Who was in the room. Attendance is ticked off the engagement roster, so the
 * same five people at daily office hours are five clicks rather than five names
 * retyped -- and spelled the same way every time, which is what makes the
 * per-person attendance count mean anything.
 *
 * Someone who was never on the roster can still be added by name; that is a
 * real thing that happens, not an edge case.
 *
 * The list is replaced wholesale on each change, and it is sent as
 * AttendeeInput, never as the fetched Attendee -- the server rejects unknown
 * fields, and a fetched attendee carries an `id` it does not accept.
 */
export default function Attendees({
  d, pocId, staff, roster, previous, onRun,
}: {
  d: Meeting; pocId: string; staff: boolean;
  roster: Stakeholder[];
  /** The prior session of the same series, if this meeting is part of one. */
  previous: Meeting | null;
  onRun: (fn: () => Promise<unknown>) => Promise<void>;
}) {
  const [name, setName] = useState("");
  const [role, setRole] = useState("");
  const [side, setSide] = useState<OrgSide>("customer");

  const save = (next: AttendeeInput[]) => onRun(() => api.setAttendees(pocId, d.id, next));
  const current = d.attendees.map(toAttendeeInput);
  const present = new Set(
    d.attendees.map((a) => a.stakeholder_id).filter((id): id is string => !!id));

  const toggle = (id: string, on: boolean) =>
    save(on
      ? [...current, { stakeholder_id: id }]
      : current.filter((a) => a.stakeholder_id !== id));

  // Copying the previous session is the whole ergonomic point for a recurring
  // meeting: office hours are usually the same room of people every day.
  const repeatable = previous?.attendees.length ? previous : null;

  return (
    <div>
      <div className="row">
        <label className="grow">
          Attendees{d.attendee_count > 0 ? ` · ${d.attendee_count}` : ""}
        </label>
        {staff && repeatable && (
          <button type="button" className="link"
            title={`Copy the ${repeatable.attendee_count} from the previous session`}
            onClick={() => save(repeatable.attendees.map(toAttendeeInput))}>
            Same as last session
          </button>
        )}
      </div>

      {d.attendees.length === 0 ? (
        <p className="muted small">Nobody recorded yet.</p>
      ) : (
        <div className="pills" style={{ marginBottom: 6 }}>
          {d.attendees.map((a) => (
            <span key={a.id} className="pill">
              {a.name}
              {a.role && <span className="muted"> · {a.role}</span>}
              {!a.role && <span className="muted"> · {ORG_SIDE_LABEL[a.org_side]}</span>}
              {staff && (
                <button type="button" className="link" title={`Remove ${a.name}`}
                  style={{ marginLeft: 4 }}
                  onClick={() => save(current.filter((_, i) => i !== d.attendees.indexOf(a)))}>×</button>
              )}
            </span>
          ))}
        </div>
      )}

      {staff && roster.length > 0 && (
        <div style={{ maxHeight: 160, overflowY: "auto", border: "1px solid var(--border)", borderRadius: "var(--radius)", padding: 8, marginBottom: 8 }}>
          {roster.map((p) => (
            <label key={p.id} className="row" style={{ gap: 8, marginBottom: 2 }}>
              <input type="checkbox" style={{ width: "auto" }} checked={present.has(p.id)}
                onChange={(e) => void toggle(p.id, e.target.checked)} />
              <span className="grow">{p.name}</span>
              {p.role && <span className="small muted">{p.role}</span>}
              <span className="small muted">{ORG_SIDE_LABEL[p.org_side]}</span>
            </label>
          ))}
        </div>
      )}

      {staff && (
        <form className="row" style={{ gap: 8, flexWrap: "wrap" }} onSubmit={(e) => {
          e.preventDefault();
          if (!name.trim()) return;
          void save([...current,
            { name: name.trim(), email: "", role: role.trim(), org_side: side }]);
          setName(""); setRole("");
        }}>
          <input className="grow" style={{ maxWidth: 200 }}
            placeholder={roster.length ? "Someone not on the list" : "Name"}
            value={name} onChange={(e) => setName(e.target.value)} />
          <input className="grow" placeholder="Role" style={{ maxWidth: 160 }}
            value={role} onChange={(e) => setRole(e.target.value)} />
          <select style={{ width: 130 }} value={side}
            onChange={(e) => setSide(e.target.value as OrgSide)}>
            <option value="customer">Customer</option>
            <option value="elastic">Elastic</option>
            <option value="partner">Partner</option>
          </select>
          <button className="link" disabled={!name.trim()}>+ Add</button>
        </form>
      )}
    </div>
  );
}
