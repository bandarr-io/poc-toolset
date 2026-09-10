import { useState } from "react";
import {
  MEETING_KINDS, MEETING_KIND_LABEL, WEEKDAYS,
  type Frequency, type MeetingKind, type MeetingSeries, type MeetingSeriesInput,
} from "./api";

const FREQUENCY_LABEL: Record<Frequency, string> = {
  daily: "day",
  weekly: "week",
  monthly: "month",
};

/** The browser already knows the operator's zone; the server needs it named. */
const localZone = () => Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";

const isoToday = () => new Date().toISOString().slice(0, 10);

function blank(defaultEnd: string): MeetingSeriesInput {
  return {
    title: "", kind: "office_hours", internal_only: false, location: "",
    duration_mins: 30, frequency: "weekly", step: 1, weekdays: [2],
    starts_on: isoToday(), ends_on: defaultEnd,
    time_of_day: "09:00", timezone: localZone(),
  };
}

/**
 * Creates or edits a recurring schedule. The server generates every occurrence
 * from this pattern in one go, so a series must have an end -- defaulted to the
 * engagement's target close, which is the date the whole thing is bounded by
 * anyway.
 */
export default function MeetingSeriesForm({
  existing, targetClose, onSubmit, onCancel,
}: {
  existing?: MeetingSeries;
  targetClose: string | null;
  onSubmit: (body: MeetingSeriesInput) => Promise<unknown>;
  onCancel: () => void;
}) {
  const defaultEnd = targetClose ?? new Date(Date.now() + 30 * 864e5).toISOString().slice(0, 10);
  const [form, setForm] = useState<MeetingSeriesInput>(existing ?? blank(defaultEnd));
  const [busy, setBusy] = useState(false);

  const set = <K extends keyof MeetingSeriesInput>(key: K, value: MeetingSeriesInput[K]) =>
    setForm((f) => ({ ...f, [key]: value }));

  const toggleDay = (day: number) =>
    set("weekdays", form.weekdays.includes(day)
      ? form.weekdays.filter((d) => d !== day)
      : [...form.weekdays, day]);

  const incomplete = !form.title.trim() ||
    (form.frequency === "weekly" && form.weekdays.length === 0);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    try {
      await onSubmit(form);
    } finally {
      setBusy(false);
    }
  }

  return (
    <form className="card stack" onSubmit={submit}>
      <div className="row">
        <input className="grow" autoFocus placeholder="Series title, e.g. Daily office hours"
          value={form.title} onChange={(e) => set("title", e.target.value)} />
        <select style={{ width: 150 }} value={form.kind}
          onChange={(e) => set("kind", e.target.value as MeetingKind)}>
          {MEETING_KINDS.map((k) => <option key={k} value={k}>{MEETING_KIND_LABEL[k]}</option>)}
        </select>
      </div>

      <div className="row" style={{ flexWrap: "wrap", gap: 8 }}>
        <span className="small muted">Every</span>
        <input type="number" min={1} max={52} style={{ width: 64 }} value={form.step}
          onChange={(e) => set("step", Math.max(1, Number(e.target.value) || 1))} />
        <select style={{ width: 110 }} value={form.frequency}
          onChange={(e) => set("frequency", e.target.value as Frequency)}>
          {(Object.keys(FREQUENCY_LABEL) as Frequency[]).map((f) => (
            <option key={f} value={f}>
              {FREQUENCY_LABEL[f]}{form.step === 1 ? "" : "s"}
            </option>
          ))}
        </select>
        {form.frequency === "weekly" && (
          <span className="row" style={{ gap: 4 }}>
            {WEEKDAYS.map((d) => (
              <button key={d.value} type="button"
                className={form.weekdays.includes(d.value) ? "primary small" : "small"}
                onClick={() => toggleDay(d.value)}>{d.short}</button>
            ))}
          </span>
        )}
      </div>

      <div className="row" style={{ flexWrap: "wrap", gap: 8 }}>
        <label className="small muted">At
          <input type="time" value={form.time_of_day}
            onChange={(e) => set("time_of_day", e.target.value)} />
        </label>
        <label className="small muted">for
          <input type="number" min={5} max={1440} style={{ width: 76 }} value={form.duration_mins}
            onChange={(e) => set("duration_mins", Number(e.target.value) || 30)} /> min
        </label>
        <label className="small muted">From
          <input type="date" value={form.starts_on}
            onChange={(e) => set("starts_on", e.target.value)} />
        </label>
        <label className="small muted">until
          <input type="date" value={form.ends_on}
            onChange={(e) => set("ends_on", e.target.value)} />
        </label>
      </div>

      <div className="row" style={{ flexWrap: "wrap", gap: 8 }}>
        <input className="grow" placeholder="Location or link (optional)"
          value={form.location} onChange={(e) => set("location", e.target.value)} />
        <label className="small muted">
          <input type="checkbox" checked={form.internal_only}
            onChange={(e) => set("internal_only", e.target.checked)} />
          Internal only
        </label>
      </div>

      <p className="small muted" style={{ margin: 0 }}>
        Times are in {form.timezone}. Every session is created up front and can be
        edited, cancelled, or annotated on its own.
      </p>

      <div className="row">
        <button className="primary" disabled={busy || incomplete}>
          {existing ? "Save and rebuild the future" : "Create the series"}
        </button>
        <button type="button" className="link" onClick={onCancel}>Cancel</button>
      </div>
    </form>
  );
}
