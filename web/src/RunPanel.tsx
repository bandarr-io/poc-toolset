import { useEffect, useState } from "react";
import ConfirmButton from "./ConfirmButton";
import {
  api, LABEL, MEETING_KIND_LABEL, MEETING_KINDS, ORG_SIDE_LABEL,
  type ActionItem, type Attendee, type Meeting, type MeetingKind,
  type MeetingSeries, type OrgSide, type Requirement, type User,
} from "./api";
import EvidencePanel from "./EvidencePanel";
import MeetingSeriesForm from "./MeetingSeriesForm";
import SeriesGroup from "./SeriesGroup";

/**
 * Running the engagement: what is scheduled, what was delivered, and who owes
 * what. Marking a demo delivered stamps a demonstration date on every
 * requirement it covers, which is how the scorecard stays honest without
 * anyone maintaining it by hand.
 */
export default function RunPanel({
  pocId, user, requirements, targetClose, onChanged,
}: {
  pocId: string; user: User; requirements: Requirement[];
  targetClose: string | null; onChanged: () => void;
}) {
  const [demos, setDemos] = useState<Meeting[]>([]);
  const [series, setSeries] = useState<MeetingSeries[]>([]);
  const [items, setItems] = useState<ActionItem[]>([]);
  const [demoTitle, setDemoTitle] = useState("");
  const [demoKind, setDemoKind] = useState<MeetingKind>("demo");
  const [itemTitle, setItemTitle] = useState("");
  const [editingSeries, setEditingSeries] = useState<MeetingSeries | "new" | null>(null);
  const [err, setErr] = useState("");
  const [loading, setLoading] = useState(true);

  const staff = user.role !== "customer_user";

  const reload = async () => {
    const [d, sr, a] = await Promise.all([
      api.listMeetings(pocId), api.listMeetingSeries(pocId), api.listActions(pocId),
    ]);
    setDemos(d); setSeries(sr); setItems(a);
  };

  useEffect(() => { reload().catch((e) => setErr(e.message)).finally(() => setLoading(false)); }, [pocId]);

  async function run<T>(fn: () => Promise<T>) {
    setErr("");
    try {
      await fn();
      await reload();
      onChanged();
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Something went wrong");
    }
  }

  if (loading) return <p className="muted">Loading…</p>;

  return (
    <>
      {err && <div className="err">{err}</div>}

      <h2>Meetings</h2>
      {staff && (
        <form className="card row" onSubmit={(e) => {
          e.preventDefault();
          if (demoTitle.trim()) {
            void run(() => api.createMeeting(pocId, demoTitle, demoKind));
            setDemoTitle("");
          }
        }}>
          <input className="grow" placeholder="Meeting title, e.g. Attack Discovery walkthrough for CSIRT"
            value={demoTitle} onChange={(e) => setDemoTitle(e.target.value)} />
          <select style={{ width: 150 }} value={demoKind}
            onChange={(e) => setDemoKind(e.target.value as MeetingKind)}>
            {MEETING_KINDS.map((k) => <option key={k} value={k}>{MEETING_KIND_LABEL[k]}</option>)}
          </select>
          <button className="primary" disabled={!demoTitle.trim()}>Schedule</button>
          <button type="button" onClick={() => setEditingSeries("new")}>Repeating…</button>
        </form>
      )}

      {editingSeries && (
        <MeetingSeriesForm
          existing={editingSeries === "new" ? undefined : editingSeries}
          targetClose={targetClose}
          onCancel={() => setEditingSeries(null)}
          onSubmit={async (body) => {
            await run(() => editingSeries === "new"
              ? api.createMeetingSeries(pocId, body)
              : api.updateMeetingSeries(pocId, editingSeries.id, body));
            setEditingSeries(null);
          }} />
      )}

      {demos.length === 0 && series.length === 0 && <p className="muted">Nothing scheduled yet.</p>}

      {/* Recurring schedules collapse into one row each; a fortnight of daily
          office hours is otherwise fourteen cards saying the same thing. */}
      {series.map((sr) => (
        <SeriesGroup key={sr.id} series={sr} pocId={pocId} staff={staff}
          requirements={requirements}
          occurrences={demos.filter((d) => d.series_id === sr.id)}
          onEdit={() => setEditingSeries(sr)}
          onRun={run} />
      ))}

      {demos.filter((d) => !d.series_id).map((d) => (
        <MeetingCard key={d.id} d={d} pocId={pocId} staff={staff} requirements={requirements}
          onRun={run} />
      ))}

      <h2>Action items and blockers</h2>
      {staff && (
        <form className="card row" onSubmit={(e) => {
          e.preventDefault();
          if (itemTitle.trim()) { void run(() => api.createAction(pocId, itemTitle)); setItemTitle(""); }
        }}>
          <input className="grow" placeholder="What needs doing, and by whom"
            value={itemTitle} onChange={(e) => setItemTitle(e.target.value)} />
          <button className="primary" disabled={!itemTitle.trim()}>Add item</button>
        </form>
      )}

      {items.length === 0 ? (
        <p className="muted">Nothing outstanding.</p>
      ) : (
        <div className="tablewrap">
          <table>
            <thead>
              <tr>
                <th>Item</th><th style={{ width: 120 }}>Owner side</th>
                <th style={{ width: 180 }}>Who</th><th style={{ width: 140 }}>Due</th>
                <th style={{ width: 120 }}>Status</th>{staff && <th style={{ width: 40 }} />}
              </tr>
            </thead>
            <tbody>
              {items.map((it) => {
                const overdue = it.status !== "done" && it.due_on && it.due_on < today();
                return (
                  <tr key={it.id}>
                    <td>
                      <input defaultValue={it.title} readOnly={!staff}
                        style={{ textDecoration: it.status === "done" ? "line-through" : undefined }}
                        onBlur={(e) => e.target.value !== it.title &&
                          run(() => api.updateAction(pocId, it.id, { title: e.target.value }))} />
                    </td>
                    <td>
                      <select value={it.owner_side} disabled={!staff}
                        onChange={(e) => run(() => api.updateAction(pocId, it.id, { owner_side: e.target.value as ActionItem["owner_side"] }))}>
                        <option value="elastic">Elastic</option>
                        <option value="customer">Customer</option>
                      </select>
                    </td>
                    <td>
                      <input defaultValue={it.owner_name} placeholder="Name" readOnly={!staff}
                        onBlur={(e) => e.target.value !== it.owner_name &&
                          run(() => api.updateAction(pocId, it.id, { owner_name: e.target.value }))} />
                    </td>
                    <td>
                      <input type="date" defaultValue={it.due_on ?? ""} readOnly={!staff}
                        style={{ color: overdue ? "var(--bad)" : undefined }}
                        onChange={(e) => run(() => api.updateAction(pocId, it.id, { due_on: e.target.value || null }))} />
                    </td>
                    <td>
                      <select value={it.status} disabled={!staff}
                        onChange={(e) => run(() => api.updateAction(pocId, it.id, { status: e.target.value as ActionItem["status"] }))}>
                        <option value="open">Open</option>
                        <option value="blocked">Blocked</option>
                        <option value="done">Done</option>
                      </select>
                    </td>
                    {staff && (
                      <td>
                        <ConfirmButton title="Delete this action item" onConfirm={() => run(() => api.deleteAction(pocId, it.id))}>×</ConfirmButton>
                      </td>
                    )}
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </>
  );
}

function MeetingCard({
  d, pocId, staff, requirements, onRun,
}: {
  d: Meeting; pocId: string; staff: boolean; requirements: Requirement[];
  onRun: (fn: () => Promise<unknown>) => Promise<void>;
}) {
  const [open, setOpen] = useState(false);
  const covered = new Set(d.requirement_ids);
  // Only a demo demonstrates anything, so only a demo offers the coverage list.
  const isDemo = d.kind === "demo";

  return (
    <div className="card stack">
      <div className="row">
        <button className="link" onClick={() => setOpen(!open)}>{open ? "▾" : "▸"}</button>
        <input className="grow" defaultValue={d.title} readOnly={!staff}
          onBlur={(e) => e.target.value !== d.title && onRun(() => api.updateMeeting(pocId, d.id, { title: e.target.value }))} />
        <select style={{ width: 130 }} value={d.kind} disabled={!staff}
          onChange={(e) => onRun(() => api.updateMeeting(pocId, d.id, { kind: e.target.value as MeetingKind }))}>
          {MEETING_KINDS.map((k) => <option key={k} value={k}>{MEETING_KIND_LABEL[k]}</option>)}
        </select>
        <input type="datetime-local" style={{ width: 210 }} readOnly={!staff}
          defaultValue={d.scheduled_for ? toLocalInput(d.scheduled_for) : ""}
          onChange={(e) => onRun(() => api.updateMeeting(pocId, d.id, {
            scheduled_for: e.target.value ? new Date(e.target.value).toISOString() : null,
          }))} />
        <select style={{ width: 130 }} value={d.status} disabled={!staff}
          onChange={(e) => onRun(() => api.updateMeeting(pocId, d.id, { status: e.target.value as Meeting["status"] }))}>
          <option value="scheduled">Scheduled</option>
          <option value="delivered">{isDemo ? "Delivered" : "Held"}</option>
          <option value="cancelled">Cancelled</option>
        </select>
        {isDemo && <span className="pill">{d.requirement_ids.length} reqs</span>}
        {d.internal_only && <span className="pill warn">Internal</span>}
        {staff && <ConfirmButton title="Delete this meeting" onConfirm={() => onRun(() => api.deleteMeeting(pocId, d.id))}>×</ConfirmButton>}
      </div>

      {d.status === "delivered" && d.delivered_on && (
        <div className="small muted">
          {isDemo ? "Delivered " : "Held "}{d.delivered_on}
          {!isDemo
            ? " — a session of this kind demonstrates nothing, so no requirement dates changed."
            : d.requirement_ids.length === 0
              ? " — no requirements were linked, so nothing was stamped as demonstrated."
              : ` — ${d.requirement_ids.length} requirement${d.requirement_ids.length === 1 ? " was" : "s were"}` +
                " stamped as demonstrated. Confirmation is still the customer's to give."}
        </div>
      )}

      {open && (
        <>
          {staff && (
            <label className="row" style={{ gap: 6, alignItems: "center" }}>
              <input type="checkbox" style={{ width: "auto" }} checked={d.internal_only}
                onChange={(e) => onRun(() => api.updateMeeting(pocId, d.id, { internal_only: e.target.checked }))} />
              <span className="small">Internal only — never shown to the customer or in the report</span>
            </label>
          )}
          <div>
            <label>Notes</label>
            <textarea defaultValue={d.notes} readOnly={!staff}
              onBlur={(e) => e.target.value !== d.notes && onRun(() => api.updateMeeting(pocId, d.id, { notes: e.target.value }))} />
          </div>
          <Attendees d={d} pocId={pocId} staff={staff} onRun={onRun} />
          <EvidencePanel pocId={pocId} meetingId={d.id} canEdit={staff} />
          {isDemo && (
            <div>
              <label>Requirements this demo covers</label>
              {requirements.length === 0 && <p className="muted small">No requirements yet.</p>}
              <div style={{ maxHeight: 260, overflowY: "auto", border: "1px solid var(--border)", borderRadius: "var(--radius)", padding: 8 }}>
                {requirements.map((r) => (
                  <label key={r.id} className="row" style={{ gap: 8, marginBottom: 2 }}>
                    <input type="checkbox" style={{ width: "auto" }} disabled={!staff} checked={covered.has(r.id)}
                      onChange={(e) => {
                        const next = e.target.checked
                          ? [...d.requirement_ids, r.id]
                          : d.requirement_ids.filter((x) => x !== r.id);
                        void onRun(() => api.updateMeeting(pocId, d.id, { requirement_ids: next }));
                      }} />
                    <span className="grow">{r.capability}</span>
                    {r.is_universal && <span className="pill universal">key</span>}
                    <span className="small muted">{LABEL[r.customer_confirmation]}</span>
                  </label>
                ))}
              </div>
            </div>
          )}
        </>
      )}
    </div>
  );
}

/** Who was in the room. Names are free text: attendees routinely have no
 *  account here. The roster is replaced wholesale on each change. */
function Attendees({
  d, pocId, staff, onRun,
}: {
  d: Meeting; pocId: string; staff: boolean;
  onRun: (fn: () => Promise<unknown>) => Promise<void>;
}) {
  const [name, setName] = useState("");
  const [side, setSide] = useState<OrgSide>("customer");

  const save = (next: Attendee[]) => onRun(() => api.setAttendees(pocId, d.id, next));

  return (
    <div>
      <label>Attendees</label>
      {d.attendees.length === 0 ? (
        <p className="muted small">Nobody recorded yet.</p>
      ) : (
        <div className="pills" style={{ marginBottom: 6 }}>
          {d.attendees.map((a) => (
            <span key={a.id ?? a.name} className="pill">
              {a.name}
              <span className="muted"> · {ORG_SIDE_LABEL[a.org_side]}</span>
              {staff && (
                <button type="button" className="link" title={`Remove ${a.name}`}
                  style={{ marginLeft: 4 }}
                  onClick={() => save(d.attendees.filter((x) => x !== a))}>×</button>
              )}
            </span>
          ))}
        </div>
      )}
      {staff && (
        <form className="row" style={{ gap: 8 }} onSubmit={(e) => {
          e.preventDefault();
          if (!name.trim()) return;
          void save([...d.attendees, { name: name.trim(), email: "", org_side: side }]);
          setName("");
        }}>
          <input className="grow" placeholder="Name" style={{ maxWidth: 240 }}
            value={name} onChange={(e) => setName(e.target.value)} />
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

function today() {
  return new Date().toISOString().slice(0, 10);
}

/** datetime-local wants a local-time string with no zone suffix. */
function toLocalInput(iso: string) {
  const d = new Date(iso);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}
