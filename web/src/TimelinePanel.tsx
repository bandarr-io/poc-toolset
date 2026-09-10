import { useEffect, useMemo, useState } from "react";
import {
  api, canAuthor, MEETING_KIND_LABEL, MEETING_KINDS,
  type ActionItem, type Meeting, type MeetingSeries, type POC, type Requirement,
  type ReportMeta, type Signoff, type Stakeholder, type User,
} from "./api";
import Attendees from "./Attendees";
import RunPanel from "./RunPanel";
import ConfirmButton from "./ConfirmButton";
import { Sheet } from "./mobile";
import { useNarrow } from "./mobile";
import ProseField from "./ProseField";

/**
 * Two views of the same dates: a Gantt for spans (action items run from
 * creation to due; demos are point events) and a month calendar for "what
 * lands when". Both hand-rolled -- a charting dependency would fight the
 * bundled-only constraint for two small views.
 */
export default function TimelinePanel({ pocId, user, requirements, onChanged }: {
  pocId: string; user: User; requirements: Requirement[]; onChanged: () => void;
}) {
  const narrow = useNarrow();
  const [view, setView] = useState<"gantt" | "calendar" | "agenda" | "manage">(() => narrow ? "agenda" : "gantt");
  const [edit, setEdit] = useState<{ kind: "demo" | "action"; id: string } | null>(null);
  const [demos, setDemos] = useState<Meeting[]>([]);
  const [series, setSeries] = useState<MeetingSeries[]>([]);
  const [items, setItems] = useState<ActionItem[]>([]);
  const [poc, setPOC] = useState<POC | null>(null);
  const [reports, setReports] = useState<ReportMeta[]>([]);
  const [signoffs, setSignoffs] = useState<Signoff[]>([]);
  const [roster, setRoster] = useState<Stakeholder[]>([]);
  const [err, setErr] = useState("");
  const [loading, setLoading] = useState(true);
  // Which recurring schedules are showing their individual sessions. Lives here
  // rather than in a view so expanding on the Gantt survives a hop to Agenda.
  const [expanded, setExpanded] = useState<Set<string>>(new Set());

  const toggleSeries = (id: string) => setExpanded((prev) => {
    const next = new Set(prev);
    next.has(id) ? next.delete(id) : next.add(id);
    return next;
  });

  const reload = () =>
    Promise.all([
      api.listMeetings(pocId), api.listActions(pocId), api.getPOC(pocId),
      api.listReports(pocId).catch(() => [] as ReportMeta[]),
      api.listSignoffs(pocId).catch(() => [] as Signoff[]),
      api.listMeetingSeries(pocId).catch(() => [] as MeetingSeries[]),
      api.listStakeholders(pocId),
    ]).then(([d, a, p, r, so, sr, stakeholders]) => {
      setDemos(d); setItems(a); setPOC(p); setReports(r); setSignoffs(so); setSeries(sr);
      setRoster(stakeholders);
    });

  useEffect(() => {
    reload().catch((e) => setErr(e.message)).finally(() => setLoading(false));
  }, [pocId]);

  const canEdit = canAuthor(user);

  /** Commit a drag: demos move their scheduled date, action items their due date. */
  async function moveSpan(s: Span, days: number) {
    setErr("");
    try {
      if (s.demo) {
        // Keep the time of day; shift the date.
        const base = s.demo.scheduled_for ? new Date(s.demo.scheduled_for) : new Date(s.start);
        base.setDate(base.getDate() + days);
        await api.updateMeeting(pocId, s.demo.id, { scheduled_for: base.toISOString() });
      } else if (s.item) {
        const end = new Date(s.end);
        end.setDate(end.getDate() + days);
        await api.updateAction(pocId, s.item.id, { due_on: iso(end) });
      }
      await reload();
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Could not reschedule");
    }
  }

  if (err) return <div className="err">{err}</div>;
  if (loading) return <p className="muted">Loading…</p>;

  const empty = demos.length === 0 && items.length === 0;

  return (
    <>
      <div className="row" style={{ marginBottom: 16, flexWrap: "wrap" }}>
        <div className="seg">
          <button aria-pressed={view === "manage"} onClick={() => setView("manage")}>Manage</button>
          <button aria-pressed={view === "agenda"} onClick={() => setView("agenda")}>Agenda</button>
          <button aria-pressed={view === "gantt"} onClick={() => setView("gantt")}>Gantt</button>
          <button aria-pressed={view === "calendar"} onClick={() => setView("calendar")}>Calendar</button>
        </div>
        <span className="small muted grow">
          {view === "gantt" && canEdit
            ? "Blue is now, yellow is the agreed close. The last unfinished date is the forecast — pink means it pushes past the target. Drag to reschedule."
            : view === "gantt" ? "Blue is now, yellow is the agreed close. Pink is slip past that date."
            : view === "agenda" ? "Past, now, and what’s ahead. Click an item to edit."
            : view === "calendar" ? "Today is Now; the yellow day is the target close. Click an item to edit."
            : view === "manage" ? "Create meetings and action items; edit everything inline."
            : "Click a day's item to edit it."}
        </span>
        {poc && <TargetControl poc={poc} canEdit={canEdit} onChanged={reload} />}
      </div>

      {view === "manage" ? (
        <RunPanel pocId={pocId} user={user} requirements={requirements}
          targetClose={poc?.target_close_on ?? null}
          onChanged={() => { void reload(); onChanged(); }} />
      ) : empty ? (
        <div className="card muted">
          Nothing scheduled yet. Create a meeting or an action item under Manage.
        </div>
      ) : view === "gantt" ? (
        <Gantt demos={demos} items={items} canEdit={canEdit} onMove={moveSpan}
          milestones={milestones(poc, reports, signoffs)}
          target={poc?.target_close_on ? fromISO(poc.target_close_on) : null}
          series={series} expanded={expanded} onToggleSeries={toggleSeries}
          onOpen={setEdit} />
      ) : view === "agenda" ? (
        <Agenda demos={demos} items={items}
          milestones={milestones(poc, reports, signoffs)}
          target={poc?.target_close_on ? fromISO(poc.target_close_on) : null}
          series={series} expanded={expanded} onToggleSeries={toggleSeries}
          onOpen={setEdit} />
      ) : (
        <Calendar demos={demos} items={items}
          milestones={milestones(poc, reports, signoffs)}
          target={poc?.target_close_on ? fromISO(poc.target_close_on) : null}
          onOpen={setEdit} />
      )}

      {edit && (() => {
        const demo = edit.kind === "demo" ? demos.find((d) => d.id === edit.id) : null;
        const item = edit.kind === "action" ? items.find((a) => a.id === edit.id) : null;
        if (!demo && !item) return null;
        const done = () => { setEdit(null); void reload(); onChanged(); };
        return (
          <Sheet title={demo ? demo.title || "Meeting" : item!.title || "Action item"}
            onClose={() => { setEdit(null); void reload(); }}>
            {demo && <DemoEditor pocId={pocId} demo={demo} requirements={requirements}
              canEdit={canEdit} roster={roster} previous={previousOccurrence(demo, demos)}
              onDeleted={done} onSaved={async () => { await reload(); onChanged(); }} />}
            {item && <ActionEditor pocId={pocId} item={item}
              canEdit={canEdit} onDeleted={done} onSaved={() => { void reload(); onChanged(); }} />}
          </Sheet>
        );
      })()}
    </>
  );
}

/* ---------------------------------------------------------------- shared */

const DAY = 86_400_000;
const startOfDay = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate());

/** The nearest earlier session in this recurring series, for copying attendance. */
function previousOccurrence(current: Meeting, meetings: Meeting[]): Meeting | null {
  if (!current.series_id || !current.scheduled_for) return null;
  const currentTime = new Date(current.scheduled_for).getTime();
  return meetings
    .filter((meeting) =>
      meeting.series_id === current.series_id &&
      meeting.id !== current.id &&
      !!meeting.scheduled_for &&
      new Date(meeting.scheduled_for).getTime() < currentTime)
    .sort((a, b) =>
      new Date(b.scheduled_for!).getTime() - new Date(a.scheduled_for!).getTime())[0] ?? null;
}
const iso = (d: Date) =>
  `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
/** Parse a YYYY-MM-DD as local time, not UTC. */
const fromISO = (s: string) => {
  const [y, m, d] = s.slice(0, 10).split("-").map(Number);
  return new Date(y, m - 1, d);
};

const demoClass = (d: Meeting) =>
  d.status === "delivered" ? "ok" : d.status === "cancelled" ? "muted" : "violet";

function actionClass(a: ActionItem, today: Date): string {
  if (a.status === "done") return "ok";
  if (a.status === "blocked") return "bad";
  if (a.due_on && fromISO(a.due_on) < today) return "bad";
  return "neutral";
}

function countdown(target: Date, today: Date): { text: string; cls: string; days: number } {
  const days = Math.round((target.getTime() - today.getTime()) / DAY);
  if (days < 0) return { text: `${-days}d past`, cls: "bad", days };
  if (days === 0) return { text: "Today", cls: "warn", days };
  return { text: `${days}d left`, cls: days <= 7 ? "warn" : "ok", days };
}

/* ------------------------------------------------------------- milestones */

interface Milestone {
  when: Date;
  label: string;
}

/** The engagement's own arc, from data that already exists: kickoff, each
 *  issued report, each formal acceptance, and the close. */
function milestones(poc: POC | null, reports: ReportMeta[], signoffs: Signoff[]): Milestone[] {
  if (!poc) return [];
  const out: Milestone[] = [];
  out.push({ when: startOfDay(new Date(poc.created_at)), label: "Engagement created" });
  for (const r of reports) {
    out.push({ when: startOfDay(new Date(r.created_at)), label: "Final report issued" });
  }
  for (const so of signoffs) {
    out.push({ when: startOfDay(new Date(so.created_at)), label: `Accepted by ${so.signer_name}` });
  }
  return out.sort((a, b) => a.when.getTime() - b.when.getTime());
}

/** The target close date: the countdown the whole timeline anchors to. */
function TargetControl({ poc, canEdit, onChanged }: {
  poc: POC; canEdit: boolean; onChanged: () => Promise<unknown>;
}) {
  const today = startOfDay(new Date());
  const target = poc.target_close_on ? fromISO(poc.target_close_on) : null;
  const days = target ? Math.round((target.getTime() - today.getTime()) / DAY) : null;
  const tone = days === null ? "" : days < 0 ? "bad" : days <= 7 ? "warn" : "ok";
  return (
    <span className="row" style={{ gap: 8 }}>
      {days !== null && poc.status === "active" && (
        <span className={`pill ${tone}`}>
          {days < 0 ? `${-days}d past target` : days === 0 ? "target is today" : `${days}d to target`}
        </span>
      )}
      {canEdit ? (
        <input type="date" style={{ width: 150 }} value={poc.target_close_on ?? ""}
          title="Target close date — the date both sides are steering toward. Clear it to remove."
          onChange={(e) => void api.setTarget(poc.id, e.target.value).then(onChanged)} />
      ) : target ? (
        <span className="small muted">target {iso(target)}</span>
      ) : null}
    </span>
  );
}

/* ---------------------------------------------------------------- agenda */

/** Chronological list of everything dated -- the phone-first view. Events
 *  read as a story: past recedes, a Now break, the target close as the
 *  destination both sides steered toward. Status pills stay short. */
function Agenda({
  demos, items, milestones: mils, target, series, expanded, onToggleSeries, onOpen,
}: {
  demos: Meeting[]; items: ActionItem[]; milestones: Milestone[]; target: Date | null;
  series: MeetingSeries[]; expanded: Set<string>;
  onToggleSeries: (id: string) => void;
  onOpen: (ref: OpenRef) => void;
}) {
  const today = startOfDay(new Date());
  type Kind = "milestone" | "demo" | "action" | "target" | "series";
  interface Entry {
    when: Date; kind: Kind; label: string; detail: string;
    status?: { text: string; cls: string }; mark?: string; open?: OpenRef;
    toggle?: string; child?: boolean;
  }
  const entries: Entry[] = [];
  for (const m of mils) {
    entries.push({ when: m.when, kind: "milestone", label: m.label, detail: "" });
  }

  const meetingEntry = (d: Meeting, child: boolean): Entry => {
    const status = d.status === "delivered" ? { text: "Delivered", cls: "ok" }
      : d.status === "cancelled" ? { text: "Cancelled", cls: "" }
      : undefined;
    const bits: string[] = [];
    if (d.requirement_ids.length) {
      bits.push(`${d.requirement_ids.length} requirement${d.requirement_ids.length === 1 ? "" : "s"}`);
    }
    if (d.attendee_count > 0) bits.push(`${d.attendee_count} attended`);
    return {
      when: meetingDate(d)!, kind: "demo", label: d.title, detail: bits.join(" · "),
      status, mark: d.status === "delivered" ? "ok" : "",
      open: { kind: "demo", id: d.id }, child,
    };
  };

  for (const g of groupMeetings(demos, series)) {
    if (!g.series) {
      entries.push(meetingEntry(g.meeting!, false));
      continue;
    }
    const last = meetingDate(g.sessions[g.sessions.length - 1])!;
    const sameDay = last.getTime() === g.when.getTime();
    const fmt = (d: Date) => d.toLocaleDateString(undefined, { month: "short", day: "numeric" });
    entries.push({
      when: g.when, kind: "series", label: g.series.title,
      detail: seriesNote(g) + (sameDay ? "" : ` · ${fmt(g.when)} to ${fmt(last)}`),
      toggle: g.series.id,
    });
    if (expanded.has(g.series.id)) {
      for (const s of g.sessions) entries.push(meetingEntry(s, true));
    }
  }
  for (const a of items) {
    if (!a.due_on) continue;
    const due = fromISO(a.due_on);
    const overdue = a.status !== "done" && due < today;
    const status = a.status === "done" ? { text: "Done", cls: "ok" }
      : a.status === "blocked" ? { text: "Blocked", cls: "bad" }
      : overdue ? { text: "Overdue", cls: "bad" }
      : undefined;
    const who = a.owner_side === "customer" ? "Customer" : "Elastic";
    entries.push({
      when: due, kind: "action", label: a.title,
      detail: a.owner_name ? `${who} · ${a.owner_name}` : who,
      status, mark: status?.cls ?? "",
      open: { kind: "action", id: a.id },
    });
  }
  if (target) {
    entries.push({
      when: target, kind: "target", label: "Target close",
      detail: "The date both sides agreed to steer toward.",
      status: countdown(target, today),
    });
  }
  // A session sorts by its series' date, not its own, so expanding a schedule
  // opens the sessions underneath it instead of scattering them down the page.
  // Ties keep insertion order, which already puts a series before its sessions.
  const anchor = new Map<Entry, number>();
  let group = 0;
  for (const e of entries) {
    if (e.kind === "series") group = e.when.getTime();
    anchor.set(e, e.child ? group : e.when.getTime());
  }
  const ordered = entries
    .map((e, i) => ({ e, i }))
    .sort((a, b) => anchor.get(a.e)! === anchor.get(b.e)!
      ? a.i - b.i
      : anchor.get(a.e)! - anchor.get(b.e)!)
    .map(({ e }) => e);

  const firstUpcoming = ordered.findIndex((e) => e.when >= today);

  return (
    <div className="card agenda">
      {ordered.map((e, i) => {
        const act = e.toggle ? () => onToggleSeries(e.toggle!) : e.open ? () => onOpen(e.open!) : undefined;
        return (
          <div key={i}>
            {i === firstUpcoming && <div className="agenda-now">Now</div>}
            <div
              className={"agenda-event" + (e.kind === "target" ? " target" : "") + (e.when < today && e.kind !== "target" ? " past" : "")}
              style={{ cursor: act ? "pointer" : undefined, paddingLeft: e.child ? 18 : undefined }}
              onClick={act}
              role={act ? "button" : undefined}
            >
              <span className="agenda-when">
                {e.when.toLocaleDateString(undefined, { month: "short", day: "numeric" })}
              </span>
              <span className={`kind-mark ${e.kind}${e.mark ? " " + e.mark : ""}`} />
              <span className="agenda-body">
                <span className="agenda-title">
                  {e.toggle
                    ? <a onClick={(ev) => ev.preventDefault()} href="#">
                        {expanded.has(e.toggle) ? "▾ " : "▸ "}{e.label}
                      </a>
                    : e.open
                      ? <a onClick={(ev) => ev.preventDefault()} href="#">{e.label}</a>
                      : e.label}
                </span>
                {e.detail && <span className="muted small">{e.detail}</span>}
              </span>
              {e.status && <span className={e.status.cls ? `pill ${e.status.cls}` : "pill"}>{e.status.text}</span>}
            </div>
          </div>
        );
      })}
      {ordered.length === 0 && <p className="muted small">Nothing has dates yet.</p>}
    </div>
  );
}

/* ---------------------------------------------------------------- gantt */

type OpenRef = { kind: "demo" | "action"; id: string };

interface Span {
  label: string;
  kind: "milestone" | "demo" | "action" | "series";
  start: Date;
  end: Date;
  point: boolean;
  cls: string;
  note: string;
  dashed?: boolean;
  draggable: boolean;
  demo?: Meeting;
  item?: ActionItem;
  series?: MeetingSeries;
  /** An occurrence shown beneath its series, indented to read as a child. */
  child?: boolean;
}

interface DragState {
  idx: number;
  startX: number;
  trackWidth: number;
  days: number;
}

/** Unfinished work with a date. Without predecessor links this is the honest
 *  critical path: the latest of these dates is what currently governs close.
 *
 *  A recurring session is deliberately excluded, series bar and occurrences
 *  alike. Office hours scheduled to the last day of the engagement would
 *  otherwise always be the latest unfinished date and so always "govern close",
 *  which is both wrong -- a cadence is not a deliverable -- and unstable, since
 *  merely expanding a series would change the forecast. */
function onThePath(s: Span): boolean {
  if (s.kind === "series" || s.child) return false;
  if (s.kind === "demo") return s.demo?.status === "scheduled";
  if (s.kind === "action") return s.item?.status !== "done" && !!s.item?.due_on;
  return false;
}

/** When a meeting sits on the timeline: the day it was held, else its slot. */
function meetingDate(d: Meeting): Date | null {
  if (d.status === "delivered" && d.delivered_on) return fromISO(d.delivered_on);
  return d.scheduled_for ? startOfDay(new Date(d.scheduled_for)) : null;
}

/**
 * Group the meetings into what the timeline should show as rows: one entry per
 * recurring schedule, plus every one-off. A fortnight of daily office hours is
 * one row that says so, not fourteen rows saying the same thing -- and the
 * sessions are still there underneath when the question is "what did we
 * actually do, and when".
 */
interface MeetingGroup {
  when: Date;
  series?: MeetingSeries;
  /** Dated occurrences of the series, chronological. Empty for a one-off. */
  sessions: Meeting[];
  meeting?: Meeting;
}

function groupMeetings(demos: Meeting[], series: MeetingSeries[]): MeetingGroup[] {
  const out: MeetingGroup[] = [];

  for (const sr of series) {
    const sessions = demos
      .filter((d) => d.series_id === sr.id && meetingDate(d))
      .sort((a, b) => meetingDate(a)!.getTime() - meetingDate(b)!.getTime());
    if (sessions.length === 0) continue;
    out.push({ when: meetingDate(sessions[0])!, series: sr, sessions });
  }

  // An occurrence whose series was deleted keeps its date and becomes a one-off,
  // which is exactly what deleting a series is defined to leave behind.
  const grouped = new Set(series.map((s) => s.id));
  for (const d of demos) {
    if (d.series_id && grouped.has(d.series_id)) continue;
    const when = meetingDate(d);
    if (!when) continue;
    out.push({ when, sessions: [], meeting: d });
  }

  return out.sort((a, b) => a.when.getTime() - b.when.getTime());
}

/** "15 sessions · 9 held", and the span they cover. */
function seriesNote(g: MeetingGroup): string {
  const held = g.sessions.filter((s) => s.status === "delivered").length;
  const n = g.sessions.length;
  let note = `${n} session${n === 1 ? "" : "s"}`;
  if (held > 0) note += ` · ${held} held`;
  const people = new Set(
    g.sessions.flatMap((s) => s.attendees.map((a) => a.stakeholder_id ?? a.name))).size;
  if (people > 0) note += ` · ${people} ${people === 1 ? "person" : "people"}`;
  return note;
}

function GanttTrack({
  ticks, pct, today, target, forecast, labeled,
}: {
  ticks: Date[]; pct: (d: Date) => number; today: Date;
  target: Date | null; forecast: Date | null; labeled?: boolean;
}) {
  const same = (a: Date | null, b: Date | null) => !!a && !!b && a.getTime() === b.getTime();
  const slip = !!(target && forecast && forecast > target);
  const showForecast = !!forecast && !same(forecast, target) && !same(forecast, today);
  const pin = (d: Date) => Math.max(0, Math.min(pct(d), 99.2));
  return (
    <>
      {ticks.map((t) => labeled ? (
        <span key={+t} className="gantt-tick-label" style={{ left: `${pct(t)}%` }}>
          {t.toLocaleDateString(undefined, { month: "short", day: "numeric" })}
        </span>
      ) : (
        <span key={+t} className="gantt-tick" style={{ left: `${pct(t)}%` }} />
      ))}
      {target && today < target && (
        <span className="gantt-steer" style={{
          left: `${pin(today)}%`,
          width: `${Math.max(pin(target) - pin(today), 0)}%`,
        }} />
      )}
      {slip && (
        <span className="gantt-slip" style={{
          left: `${pin(target!)}%`,
          width: `${Math.max(pin(forecast!) - pin(target!), 0)}%`,
        }} />
      )}
      <span className="gantt-today" style={{ left: `${pin(today)}%` }}>
        {labeled && <span className="gantt-flag now">Now</span>}
      </span>
      {target && (
        <span className="gantt-target" style={{ left: `${pin(target)}%` }}>
          {labeled && <span className="gantt-flag target">Target</span>}
        </span>
      )}
      {showForecast && (
        <span className={"gantt-forecast" + (slip ? " slip" : "")} style={{ left: `${pin(forecast!)}%` }}>
          {labeled && <span className="gantt-flag forecast">{slip ? "Pushes" : "Lands"}</span>}
        </span>
      )}
    </>
  );
}

function Gantt({
  demos, items, canEdit, onMove, milestones: mils, target,
  series, expanded, onToggleSeries, onOpen,
}: {
  demos: Meeting[]; items: ActionItem[]; canEdit: boolean;
  onMove: (s: Span, days: number) => Promise<void>;
  milestones: Milestone[]; target: Date | null;
  series: MeetingSeries[]; expanded: Set<string>;
  onToggleSeries: (id: string) => void;
  onOpen: (ref: OpenRef) => void;
}) {
  const today = startOfDay(new Date());
  const [drag, setDrag] = useState<DragState | null>(null);

  const spans = useMemo<Span[]>(() => {
    const out: Span[] = [];
    for (const m of mils) {
      out.push({
        label: m.label, kind: "milestone", start: m.when, end: m.when, point: true,
        cls: "milestone", note: "", draggable: false,
      });
    }

    const meetingSpan = (d: Meeting, child: boolean): Span => ({
      label: d.title, kind: "demo", start: meetingDate(d)!, end: meetingDate(d)!,
      point: true, cls: demoClass(d),
      note: (() => {
        const bits: string[] = [];
        if (d.status === "delivered") bits.push("Delivered");
        if (d.status === "cancelled") bits.push("Cancelled");
        const n = d.requirement_ids.length;
        if (n) bits.push(`${n} req${n === 1 ? "" : "s"}`);
        if (d.attendee_count > 0) bits.push(`${d.attendee_count} attended`);
        return bits.join(" · ");
      })(),
      draggable: d.status === "scheduled",
      demo: d, child,
    });

    // Series first as one bar, then its sessions beneath when expanded, so a
    // schedule reads as one thing that can be opened rather than as noise.
    for (const g of groupMeetings(demos, series)) {
      if (!g.series) {
        out.push(meetingSpan(g.meeting!, false));
        continue;
      }
      const last = meetingDate(g.sessions[g.sessions.length - 1])!;
      const allDone = g.sessions.every((s) => s.status !== "scheduled");
      out.push({
        label: g.series.title, kind: "series",
        start: g.when, end: last, point: false,
        cls: allDone ? "ok" : "violet",
        note: seriesNote(g),
        draggable: false,
        series: g.series,
      });
      if (expanded.has(g.series.id)) {
        for (const s of g.sessions) out.push(meetingSpan(s, true));
      }
    }

    for (const a of items) {
      const created = startOfDay(new Date(a.created_at));
      const due = a.due_on ? fromISO(a.due_on) : null;
      // An overdue item created after its due date still needs a sane bar.
      const start = due && due < created ? due : created;
      const end = due ?? today;
      out.push({
        label: a.title, kind: "action", start, end: end < start ? start : end, point: false,
        cls: actionClass(a, today),
        note: a.status === "done" ? "Done"
          : a.status === "blocked" ? "Blocked"
          : due && due < today ? "Overdue"
          : due ? `Due ${due.toLocaleDateString(undefined, { month: "short", day: "numeric" })}`
          : "No due date",
        dashed: !due && a.status !== "done",
        draggable: a.status !== "done",
        item: a,
      });
    }
    // Milestones first, then meetings, then actions. The meetings were built in
    // order by groupMeetings and must not be re-sorted here: a sort on start
    // date alone would scatter a series' sessions away from the row they belong
    // under. Only the three bands are ordered.
    const band = (s: Span) => s.kind === "milestone" ? 0 : s.kind === "action" ? 2 : 1;
    return out
      .map((s, i) => ({ s, i }))
      .sort((x, y) => band(x.s) === band(y.s)
        ? (band(x.s) === 1 ? x.i - y.i : x.s.start.getTime() - y.s.start.getTime())
        : band(x.s) - band(y.s))
      .map(({ s }) => s);
  }, [demos, items, mils, series, expanded, today]);

  if (spans.length === 0) return <div className="card muted">Nothing has dates yet.</div>;

  const staticForecast = spans.reduce<Date | null>((latest, s) => {
    if (!onThePath(s)) return latest;
    return !latest || s.end > latest ? s.end : latest;
  }, null);
  const extra = [today.getTime(), ...(target ? [target.getTime()] : []), ...(staticForecast ? [staticForecast.getTime()] : [])];
  const min = new Date(Math.min(...spans.map((s) => s.start.getTime()), ...extra) - 3 * DAY);
  const max = new Date(Math.max(...spans.map((s) => s.end.getTime()), ...extra) + 4 * DAY);
  const total = max.getTime() - min.getTime();
  const pct = (d: Date) => ((d.getTime() - min.getTime()) / total) * 100;

  // Weekly gridlines from the first Monday at or after min.
  const ticks: Date[] = [];
  const first = new Date(min);
  first.setDate(first.getDate() + ((8 - first.getDay()) % 7));
  for (let t = startOfDay(first); t < max; t = new Date(t.getTime() + 7 * DAY)) ticks.push(t);

  const dayPct = (DAY / total) * 100;

  function down(e: React.PointerEvent, i: number) {
    if (!canEdit || !spans[i].draggable) return;
    const track = (e.currentTarget as HTMLElement).parentElement!;
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
    setDrag({ idx: i, startX: e.clientX, trackWidth: track.getBoundingClientRect().width, days: 0 });
    e.preventDefault();
  }
  function move(e: React.PointerEvent, i: number) {
    if (!drag || drag.idx !== i) return;
    const days = Math.round(((e.clientX - drag.startX) / drag.trackWidth) * (total / DAY));
    if (days !== drag.days) setDrag({ ...drag, days });
  }
  function up(i: number) {
    if (!drag || drag.idx !== i) {
      // Not a drag (delivered demo, done item): a plain tap opens the editor.
      openSpan(spans[i]);
      return;
    }
    const days = drag.days;
    setDrag(null);
    // A press without movement is a click: open the editor instead.
    if (days === 0) openSpan(spans[i]);
    else void onMove(spans[i], days);
  }
  function openSpan(sp: Span) {
    // A series bar has no editor of its own: the thing to do with a schedule on
    // the timeline is look inside it.
    if (sp.series) onToggleSeries(sp.series.id);
    else if (sp.demo) onOpen({ kind: "demo", id: sp.demo.id });
    else if (sp.item) onOpen({ kind: "action", id: sp.item.id });
  }

  const shiftDays = (i: number) => (drag && drag.idx === i ? drag.days : 0);
  const shift = (i: number) => shiftDays(i) * dayPct;
  const liveEnd = (s: Span, i: number) => new Date(s.end.getTime() + shiftDays(i) * DAY);
  const forecast = spans.reduce<Date | null>((latest, s, i) => {
    if (!onThePath(s)) return latest;
    const end = liveEnd(s, i);
    return !latest || end > latest ? end : latest;
  }, null);
  const slipDays = target && forecast && forecast > target
    ? Math.round((forecast.getTime() - target.getTime()) / DAY) : 0;
  const slackDays = target && forecast && forecast < target
    ? Math.round((target.getTime() - forecast.getTime()) / DAY) : 0;
  const governs = (s: Span, i: number) =>
    !!forecast && onThePath(s) && liveEnd(s, i).getTime() === forecast.getTime();

  const liveNote = (s: Span, i: number) => {
    if (drag && drag.idx === i && drag.days !== 0) {
      const end = liveEnd(s, i);
      const push = target && end > target
        ? ` · pushes ${Math.round((end.getTime() - target.getTime()) / DAY)}d`
        : "";
      return `→ ${iso(end)}${push}`;
    }
    if (governs(s, i)) return slipDays > 0 ? `Pushes ${slipDays}d` : "Governs close";
    return s.note;
  };

  const close = target ? countdown(target, today) : null;
  const mark = (s: Span) => {
    const tone = (s.kind === "demo" && s.cls === "ok") || s.kind === "action"
      ? s.cls === "ok" || s.cls === "bad" ? " " + s.cls : ""
      : "";
    return `kind-mark ${s.kind}${tone}`;
  };
  const recedes = (s: Span) =>
    (s.kind === "milestone" && s.start < today)
    || (s.kind === "demo" && (s.cls === "ok" || s.cls === "muted"))
    || (s.kind === "series" && s.cls === "ok")
    || (s.kind === "action" && s.cls === "ok");
  const closeNote = !forecast || !target ? (close?.text ?? "")
    : slipDays > 0 ? `Pushes ${slipDays}d past`
    : slackDays > 0 ? `${slackDays}d slack`
    : "Lands on target";

  return (
    <div className="card" style={{ padding: 0, overflow: "hidden" }}>
      <div className="gantt-head">
        <div className="gantt-label small muted" style={{ textTransform: "uppercase", letterSpacing: 1, fontSize: 10 }}>
          Item
        </div>
        <div className="gantt-track gantt-axis">
          <GanttTrack ticks={ticks} pct={pct} today={today} target={target} forecast={forecast} labeled />
        </div>
      </div>

      {spans.map((s, i) => (
        <div className={"gantt-row"
          + (recedes(s) && !governs(s, i) ? " past" : "")
          + (governs(s, i) ? (slipDays > 0 ? " critical slipping" : " critical") : "")} key={i}>
          <div className="gantt-label" title={s.label}
            style={s.child ? { paddingLeft: 18 } : undefined}>
            {s.series ? (
              <button type="button" className="link"
                style={{ padding: 0, marginRight: 2 }}
                title={expanded.has(s.series.id) ? "Hide the sessions" : "Show each session"}
                onClick={() => onToggleSeries(s.series!.id)}>
                {expanded.has(s.series.id) ? "▾" : "▸"}
              </button>
            ) : null}
            <span className={mark(s)} />
            <span className="gantt-label-text">{s.label}</span>
          </div>
          <div className="gantt-track">
            <GanttTrack ticks={ticks} pct={pct} today={today} target={target} forecast={forecast} />
            {s.point ? (
              <span
                className={`gantt-point ${s.kind} ${s.cls}` +
                  (governs(s, i) ? (slipDays > 0 ? " critical slipping" : " critical") : "") +
                  (s.demo || s.item ? " clickable" : "") +
                  (canEdit && s.draggable ? " draggable" : "") +
                  (drag?.idx === i ? " dragging" : "")}
                style={{ left: `${pct(s.start) + shift(i)}%` }}
                title={`${s.label} — ${liveNote(s, i)}`}
                onPointerDown={(e) => down(e, i)}
                onPointerMove={(e) => move(e, i)}
                onPointerUp={() => up(i)}
              />
            ) : (
              <span
                className={`gantt-bar ${s.cls}${s.dashed ? " dashed" : ""}` +
                  (governs(s, i) ? (slipDays > 0 ? " critical slipping" : " critical") : "") +
                  (s.demo || s.item ? " clickable" : "") +
                  (canEdit && s.draggable ? " draggable" : "") +
                  (drag?.idx === i ? " dragging" : "")}
                style={{
                  left: `${pct(s.start)}%`,
                  width: `${Math.max(pct(s.end) - pct(s.start) + shift(i), 0.8)}%`,
                }}
                title={`${s.label} — ${liveNote(s, i)}`}
                onPointerDown={(e) => down(e, i)}
                onPointerMove={(e) => move(e, i)}
                onPointerUp={() => up(i)}
              />
            )}
            <span className={"gantt-note small" + (governs(s, i) && slipDays > 0 ? "" : " muted")}
              style={{
                left: `${Math.min(pct(s.end) + shift(i) + 1, 88)}%`,
                color: governs(s, i) && slipDays > 0 ? "var(--bad)" : undefined,
              }}>
              {liveNote(s, i)}
            </span>
          </div>
        </div>
      ))}

      {target && close && (
        <div className={"gantt-row target" + (slipDays > 0 ? " slipped" : "")}>
          <div className="gantt-label">
            <span className="kind-mark target" />
            <span className="gantt-label-text">Target close</span>
          </div>
          <div className="gantt-track">
            <GanttTrack ticks={ticks} pct={pct} today={today} target={target} forecast={forecast} />
            <span className="gantt-point target" style={{ left: `${pct(target)}%` }} />
            {forecast && forecast.getTime() !== target.getTime() && (
              <span className={"gantt-point forecast" + (slipDays > 0 ? " slip" : "")}
                style={{ left: `${pct(forecast)}%` }} />
            )}
            <span className="gantt-note small"
              style={{
                left: `${Math.min(pct(slipDays > 0 && forecast ? forecast : target) + 1.5, 88)}%`,
                color: slipDays > 0 ? "var(--bad)" : undefined,
              }}>
              {closeNote}
            </span>
          </div>
        </div>
      )}
    </div>
  );
}

/* ---------------------------------------------------------------- calendar */

interface Chip {
  text: string;
  kind: "milestone" | "demo" | "action" | "target";
  cls: string;
  title: string;
  open?: OpenRef;
}

function Calendar({ demos, items, milestones: mils, target, onOpen }: {
  demos: Meeting[]; items: ActionItem[]; milestones: Milestone[]; target: Date | null;
  onOpen: (ref: OpenRef) => void;
}) {
  const today = startOfDay(new Date());
  const [month, setMonth] = useState(() => new Date(today.getFullYear(), today.getMonth(), 1));
  const close = target ? countdown(target, today) : null;
  const targetKey = target ? iso(target) : null;

  const byDay = useMemo(() => {
    const map = new Map<string, Chip[]>();
    const add = (key: string, chip: Chip) => {
      if (!map.has(key)) map.set(key, []);
      map.get(key)!.push(chip);
    };
    for (const m of mils) {
      add(iso(m.when), {
        text: m.label, kind: "milestone", cls: "milestone",
        title: m.label,
      });
    }
    for (const d of demos) {
      if (d.status === "delivered" && d.delivered_on) {
        add(d.delivered_on, {
          text: d.title, kind: "demo", cls: "ok",
          title: `${d.title} — Delivered`,
          open: { kind: "demo", id: d.id },
        });
      } else if (d.scheduled_for) {
        const t = new Date(d.scheduled_for);
        add(iso(t), {
          text: `${t.toLocaleTimeString(undefined, { hour: "numeric", minute: "2-digit" })} ${d.title}`,
          kind: "demo",
          cls: d.status === "cancelled" ? "muted" : "violet",
          title: `${d.title} — ${d.status === "cancelled" ? "Cancelled" : "Scheduled"}`,
          open: { kind: "demo", id: d.id },
        });
      }
    }
    for (const a of items) {
      if (!a.due_on) continue;
      const cls = actionClass(a, today);
      add(a.due_on, {
        text: a.title, kind: "action", cls,
        title: `${a.title} — ${cls === "ok" ? "Done" : cls === "bad" && a.status === "blocked" ? "Blocked" : cls === "bad" ? "Overdue" : a.owner_side}`,
        open: { kind: "action", id: a.id },
      });
    }
    if (target && targetKey && close) {
      add(targetKey, {
        text: `Target close · ${close.text}`,
        kind: "target", cls: "target",
        title: "The date both sides agreed to steer toward.",
      });
    }
    return map;
  }, [demos, items, mils, today, target, targetKey, close]);

  const gridStart = new Date(month);
  gridStart.setDate(1 - gridStart.getDay());
  const cells = Array.from({ length: 42 }, (_, i) => new Date(gridStart.getTime() + i * DAY));

  return (
    <div className="card" style={{ padding: 0, overflow: "hidden" }}>
      <div className="row" style={{ padding: "14px 16px" }}>
        <strong style={{ fontSize: 16, letterSpacing: "-0.18px" }}>
          {month.toLocaleDateString(undefined, { month: "long", year: "numeric" })}
        </strong>
        <span className="grow" />
        <button className="link" onClick={() => setMonth(new Date(month.getFullYear(), month.getMonth() - 1, 1))}>←</button>
        <button className="link" onClick={() => setMonth(new Date(today.getFullYear(), today.getMonth(), 1))}>Today</button>
        <button className="link" onClick={() => setMonth(new Date(month.getFullYear(), month.getMonth() + 1, 1))}>→</button>
      </div>

      <div className="cal-grid cal-head">
        {["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"].map((d) => (
          <div key={d}>{d}</div>
        ))}
      </div>
      <div className="cal-grid">
        {cells.map((day) => {
          const inMonth = day.getMonth() === month.getMonth();
          const isToday = day.getTime() === today.getTime();
          const isTarget = !!target && day.getTime() === target.getTime();
          const chips = byDay.get(iso(day)) ?? [];
          const cls = "cal-cell"
            + (inMonth ? "" : " dim")
            + (isToday ? " now" : "")
            + (isTarget ? " target" : "")
            + (inMonth && day < today && !isTarget ? " past" : "");
          return (
            <div key={+day} className={cls}>
              <div className="cal-dayrow">
                <span className={"cal-day" + (isToday ? " today" : "")}>{day.getDate()}</span>
                {isToday && <span className="cal-flag now">Now</span>}
                {isTarget && <span className="cal-flag target">Target</span>}
              </div>
              {chips.map((c, i) => (
                <span key={i} className={`cal-chip ${c.kind} ${c.cls}` + (c.open ? " clickable" : "")}
                  title={c.title} role={c.open ? "button" : undefined}
                  onClick={c.open ? () => onOpen(c.open!) : undefined}>
                  <span className={`kind-mark ${c.kind}${c.cls === "ok" || c.cls === "bad" ? " " + c.cls : ""}`} />
                  {c.text}
                </span>
              ))}
            </div>
          );
        })}
      </div>
    </div>
  );
}


/* ---------------------------------------------------------------- editors */

/** The demo, editable in a sheet: fields save on change, coverage is the
 *  checkbox list, delivery is just the status -- same semantics as Manage. */
function DemoEditor({
  pocId, demo, requirements, canEdit, roster, previous, onDeleted, onSaved,
}: {
  pocId: string; demo: Meeting; requirements: Requirement[]; canEdit: boolean;
  roster: Stakeholder[]; previous: Meeting | null;
  onDeleted: () => void; onSaved: () => Promise<void>;
}) {
  const [err, setErr] = useState("");
  const covered = new Set(demo.requirement_ids);
  const run = async (fn: () => Promise<unknown>) => {
    setErr("");
    try {
      await fn();
      await onSaved();
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Could not save");
    }
  };
  const save = (patch: Partial<Meeting>) => run(() => api.updateMeeting(pocId, demo.id, patch));
  const ro = !canEdit;
  // Only a demo demonstrates anything, so only a demo offers the coverage list.
  const isDemo = demo.kind === "demo";

  return (
    <div className="stack">
      {err && <div className="err">{err}</div>}
      <div>
        <label>Title</label>
        <input defaultValue={demo.title} readOnly={ro}
          onBlur={(e) => e.target.value !== demo.title && void save({ title: e.target.value })} />
      </div>
      <div className="row" style={{ gap: 8, flexWrap: "wrap" }}>
        <div className="grow">
          <label>When</label>
          <input type="datetime-local" readOnly={ro}
            defaultValue={demo.scheduled_for ? demo.scheduled_for.slice(0, 16) : ""}
            onChange={(e) => e.target.value &&
              void save({ scheduled_for: new Date(e.target.value).toISOString() })} />
        </div>
        <div>
          <label>Kind</label>
          <select value={demo.kind} disabled={ro}
            onChange={(e) => void save({ kind: e.target.value as Meeting["kind"] })}>
            {MEETING_KINDS.map((k) => <option key={k} value={k}>{MEETING_KIND_LABEL[k]}</option>)}
          </select>
        </div>
        <div>
          <label>Status</label>
          <select value={demo.status} disabled={ro}
            onChange={(e) => void save({ status: e.target.value as Meeting["status"] })}>
            <option value="scheduled">Scheduled</option>
            <option value="delivered">{isDemo ? "Delivered" : "Held"}</option>
            <option value="cancelled">Cancelled</option>
          </select>
        </div>
      </div>
      {demo.status === "delivered" && demo.delivered_on && (
        <p className="small muted" style={{ margin: 0 }}>
          {isDemo
            ? `Delivered ${demo.delivered_on} — covered requirements were stamped as
               demonstrated. Confirmation is still the customer's to give.`
            : `Held ${demo.delivered_on} — a session of this kind demonstrates
               nothing, so no requirement dates changed.`}
        </p>
      )}
      <ProseField label="Notes" value={demo.notes} readOnly={ro}
        onSave={(v) => void save({ notes: v })} />
      <Attendees d={demo} pocId={pocId} staff={canEdit} roster={roster}
        previous={previous} onRun={run} />
      {isDemo && (
        <div>
          <label>Covers {covered.size} requirement{covered.size === 1 ? "" : "s"}</label>
          <div style={{ maxHeight: 220, overflowY: "auto", border: "1px solid var(--border)", borderRadius: 8, padding: "6px 10px" }}>
            {requirements.map((r) => (
              <label className="row small" key={r.id} style={{ gap: 8, padding: "2px 0" }}>
                <input type="checkbox" style={{ width: "auto" }} disabled={ro}
                  checked={covered.has(r.id)}
                  onChange={(e) => {
                    const ids = e.target.checked
                      ? [...demo.requirement_ids, r.id]
                      : demo.requirement_ids.filter((x) => x !== r.id);
                    void save({ requirement_ids: ids });
                  }} />
                <span className="grow">{r.capability}</span>
              </label>
            ))}
            {requirements.length === 0 && <p className="muted small">No requirements yet.</p>}
          </div>
        </div>
      )}
      {canEdit && (
        <div>
          <ConfirmButton className="link danger" title="Delete this meeting"
            onConfirm={() => api.deleteMeeting(pocId, demo.id).then(onDeleted)}>
            Delete this meeting
          </ConfirmButton>
        </div>
      )}
    </div>
  );
}

/** The action item, editable in a sheet. Owner side is a column, not a
 *  convention -- it is the field the end-of-engagement argument is about. */
function ActionEditor({ pocId, item, canEdit, onDeleted, onSaved }: {
  pocId: string; item: ActionItem; canEdit: boolean;
  onDeleted: () => void; onSaved: () => void;
}) {
  const [err, setErr] = useState("");
  const save = (patch: Partial<ActionItem>) =>
    api.updateAction(pocId, item.id, patch).then(onSaved)
      .catch((e) => setErr(e instanceof Error ? e.message : "Could not save"));
  const ro = !canEdit;

  return (
    <div className="stack">
      {err && <div className="err">{err}</div>}
      <div>
        <label>Title</label>
        <input defaultValue={item.title} readOnly={ro}
          onBlur={(e) => e.target.value !== item.title && void save({ title: e.target.value })} />
      </div>
      <div className="row" style={{ gap: 8, flexWrap: "wrap" }}>
        <div>
          <label>Owed by</label>
          <select value={item.owner_side} disabled={ro}
            onChange={(e) => void save({ owner_side: e.target.value as ActionItem["owner_side"] })}>
            <option value="elastic">Elastic</option>
            <option value="customer">Customer</option>
          </select>
        </div>
        <div className="grow">
          <label>Who</label>
          <input defaultValue={item.owner_name} placeholder="Name" readOnly={ro}
            onBlur={(e) => e.target.value !== item.owner_name && void save({ owner_name: e.target.value })} />
        </div>
        <div>
          <label>Due</label>
          <input type="date" defaultValue={item.due_on ?? ""} readOnly={ro}
            onChange={(e) => void save({ due_on: e.target.value || null })} />
        </div>
        <div>
          <label>Status</label>
          <select value={item.status} disabled={ro}
            onChange={(e) => void save({ status: e.target.value as ActionItem["status"] })}>
            <option value="open">Open</option>
            <option value="blocked">Blocked</option>
            <option value="done">Done</option>
          </select>
        </div>
      </div>
      {canEdit && (
        <div>
          <ConfirmButton className="link danger" title="Delete this action item"
            onConfirm={() => api.deleteAction(pocId, item.id).then(onDeleted)}>
            Delete this action item
          </ConfirmButton>
        </div>
      )}
    </div>
  );
}
