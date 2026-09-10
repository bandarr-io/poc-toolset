import { Fragment, useState } from "react";
import ConfirmButton from "./ConfirmButton";
import {
  api, MEETING_KIND_LABEL, WEEKDAYS,
  type Meeting, type MeetingSeries, type Requirement, type Stakeholder,
} from "./api";
import Attendees from "./Attendees";

/** "Every other Tue and Thu", "Every 3 days", "Monthly". */
export function cadenceLabel(s: MeetingSeries): string {
  const every = s.step === 1 ? "Every" : `Every ${s.step}`;
  if (s.frequency === "daily") return s.step === 1 ? "Daily" : `${every} days`;
  if (s.frequency === "monthly") return s.step === 1 ? "Monthly" : `${every} months`;

  const days = WEEKDAYS.filter((d) => s.weekdays.includes(d.value)).map((d) => d.short);
  const isWeekdays = days.length === 5 && !s.weekdays.includes(6) && !s.weekdays.includes(7);
  const which = isWeekdays ? "weekday" : days.join(", ");
  return s.step === 1 ? `Every ${which}` : `${every} weeks on ${which}`;
}

/**
 * One recurring schedule, collapsed. The sessions are ordinary meetings and
 * each opens on its own; showing them all by default would bury every one-off
 * meeting on the page.
 */
export default function SeriesGroup({
  series, occurrences, pocId, staff, requirements, roster, onEdit, onRun,
}: {
  series: MeetingSeries;
  occurrences: Meeting[];
  pocId: string;
  staff: boolean;
  requirements: Requirement[];
  roster: Stakeholder[];
  onEdit: () => void;
  onRun: (fn: () => Promise<unknown>) => Promise<void>;
}) {
  const [open, setOpen] = useState(false);
  const held = occurrences.filter((o) => o.status === "delivered").length;
  // Distinct people across the whole series -- the "overall" counterpart to a
  // single session's headcount.
  const distinct = new Set(
    occurrences.flatMap((o) => o.attendees.map((a) => a.stakeholder_id ?? a.name))).size;

  return (
    <div className="card stack">
      <div className="row" style={{ flexWrap: "wrap" }}>
        <button type="button" className="link" onClick={() => setOpen(!open)}>
          {open ? "▾" : "▸"}
        </button>
        <strong className="grow">{series.title}</strong>
        <span className="pill">{MEETING_KIND_LABEL[series.kind]}</span>
        {series.internal_only && <span className="pill warn">Internal</span>}
        {staff && <button type="button" className="link" onClick={onEdit}>Edit</button>}
        {staff && (
          <ConfirmButton
            title="Delete this series — cancels the sessions still to come and keeps the ones already held"
            onConfirm={() => onRun(() => api.deleteMeetingSeries(pocId, series.id))}>×</ConfirmButton>
        )}
      </div>

      <div className="small muted">
        {cadenceLabel(series)} at {series.time_of_day} · {series.duration_mins} min ·{" "}
        {series.occurrences} session{series.occurrences === 1 ? "" : "s"}
        {held > 0 && `, ${held} held`}
        {distinct > 0 && ` · ${distinct} ${distinct === 1 ? "person" : "people"} across the series`}
        {series.next_at && ` · next ${new Date(series.next_at).toLocaleString()}`}
        {series.location && ` · ${series.location}`}
      </div>

      {open && (
        occurrences.length === 0
          ? <p className="small muted">No sessions.</p>
          : <SessionList sessions={occurrences} pocId={pocId} staff={staff}
              requirements={requirements} roster={roster} onRun={onRun} />
      )}
    </div>
  );
}

/**
 * The sessions, one line each, with attendance a click away. A row expands
 * rather than opening a card, because the reason to open one session out of
 * fifteen is almost always to record who turned up.
 */
function SessionList({
  sessions, pocId, staff, roster, onRun,
}: {
  sessions: Meeting[]; pocId: string; staff: boolean;
  requirements: Requirement[];
  roster: Stakeholder[];
  onRun: (fn: () => Promise<unknown>) => Promise<void>;
}) {
  const [openID, setOpenID] = useState<string | null>(null);

  return (
    <table className="small">
      <tbody>
        {sessions.map((s, i) => (
          <Fragment key={s.id}>
            <tr>
              <td style={{ whiteSpace: "nowrap" }}>
                <button type="button" className="link"
                  onClick={() => setOpenID(openID === s.id ? null : s.id)}>
                  {openID === s.id ? "▾" : "▸"}
                </button>
                {s.scheduled_for ? new Date(s.scheduled_for).toLocaleString() : "—"}
              </td>
              <td>
                <span className={s.status === "cancelled" ? "pill bad"
                  : s.status === "delivered" ? "pill ok" : "pill"}>{s.status}</span>
              </td>
              <td className="grow muted">
                {s.attendee_count > 0 && (
                  <span className="pill" style={{ marginRight: 6 }}>
                    {s.attendee_count} attended
                  </span>
                )}
                {s.notes}
              </td>
              {staff && (
                <td style={{ whiteSpace: "nowrap" }}>
                  {s.status !== "delivered" && (
                    <button type="button" className="link"
                      onClick={() => onRun(() => api.updateMeeting(pocId, s.id, { status: "delivered" }))}>
                      delivered
                    </button>
                  )}
                  {s.status !== "cancelled" && (
                    <button type="button" className="link"
                      onClick={() => onRun(() => api.updateMeeting(pocId, s.id, { status: "cancelled" }))}>
                      cancel
                    </button>
                  )}
                </td>
              )}
            </tr>
            {openID === s.id && (
              <tr>
                <td colSpan={staff ? 4 : 3}>
                  <div className="stack" style={{ padding: "4px 0 10px" }}>
                    <Attendees d={s} pocId={pocId} staff={staff} roster={roster}
                      previous={i > 0 ? sessions[i - 1] : null} onRun={onRun} />
                    <div>
                      <label>Notes</label>
                      <textarea defaultValue={s.notes} readOnly={!staff}
                        onBlur={(e) => e.target.value !== s.notes &&
                          onRun(() => api.updateMeeting(pocId, s.id, { notes: e.target.value }))} />
                    </div>
                  </div>
                </td>
              </tr>
            )}
          </Fragment>
        ))}
      </tbody>
    </table>
  );
}
