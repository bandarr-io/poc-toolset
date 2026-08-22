import { useEffect, useMemo, useState } from "react";
import { api, isElastic, type ActionItem, type Demo, type User } from "./api";

/**
 * Two views of the same dates: a Gantt for spans (action items run from
 * creation to due; demos are point events) and a month calendar for "what
 * lands when". Both hand-rolled -- a charting dependency would fight the
 * bundled-only constraint for two small views.
 */
export default function TimelinePanel({ pocId, user }: { pocId: string; user: User }) {
  const [view, setView] = useState<"gantt" | "calendar">("gantt");
  const [demos, setDemos] = useState<Demo[]>([]);
  const [items, setItems] = useState<ActionItem[]>([]);
  const [err, setErr] = useState("");
  const [loading, setLoading] = useState(true);

  const reload = () =>
    Promise.all([api.listDemos(pocId), api.listActions(pocId)])
      .then(([d, a]) => { setDemos(d); setItems(a); });

  useEffect(() => {
    reload().catch((e) => setErr(e.message)).finally(() => setLoading(false));
  }, [pocId]);

  const canEdit = isElastic(user);

  /** Commit a drag: demos move their scheduled date, action items their due date. */
  async function moveSpan(s: Span, days: number) {
    setErr("");
    try {
      if (s.demo) {
        // Keep the time of day; shift the date.
        const base = s.demo.scheduled_for ? new Date(s.demo.scheduled_for) : new Date(s.start);
        base.setDate(base.getDate() + days);
        await api.updateDemo(pocId, s.demo.id, { scheduled_for: base.toISOString() });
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
      <div className="row" style={{ marginBottom: 16 }}>
        <div className="seg">
          <button aria-pressed={view === "gantt"} onClick={() => setView("gantt")}>Gantt</button>
          <button aria-pressed={view === "calendar"} onClick={() => setView("calendar")}>Calendar</button>
        </div>
        <span className="small muted">
          {view === "gantt" && canEdit
            ? "Drag a bar or diamond to reschedule. Delivered demos and done items stay put."
            : "Demos and action items. Schedule them on the Run tab."}
        </span>
      </div>

      {empty ? (
        <div className="card muted">Nothing scheduled yet.</div>
      ) : view === "gantt" ? (
        <Gantt demos={demos} items={items} canEdit={canEdit} onMove={moveSpan} />
      ) : (
        <Calendar demos={demos} items={items} />
      )}
    </>
  );
}

/* ---------------------------------------------------------------- shared */

const DAY = 86_400_000;
const startOfDay = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate());
const iso = (d: Date) =>
  `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
/** Parse a YYYY-MM-DD as local time, not UTC. */
const fromISO = (s: string) => {
  const [y, m, d] = s.slice(0, 10).split("-").map(Number);
  return new Date(y, m - 1, d);
};

const demoClass = (d: Demo) =>
  d.status === "delivered" ? "ok" : d.status === "cancelled" ? "muted" : "violet";

function actionClass(a: ActionItem, today: Date): string {
  if (a.status === "done") return "ok";
  if (a.status === "blocked") return "bad";
  if (a.due_on && fromISO(a.due_on) < today) return "bad";
  return "neutral";
}

/* ---------------------------------------------------------------- gantt */

interface Span {
  label: string;
  kind: "demo" | "action";
  start: Date;
  end: Date;
  point: boolean;
  cls: string;
  note: string;
  dashed?: boolean;
  draggable: boolean;
  demo?: Demo;
  item?: ActionItem;
}

interface DragState {
  idx: number;
  startX: number;
  trackWidth: number;
  days: number;
}

function Gantt({
  demos, items, canEdit, onMove,
}: {
  demos: Demo[]; items: ActionItem[]; canEdit: boolean;
  onMove: (s: Span, days: number) => Promise<void>;
}) {
  const today = startOfDay(new Date());
  const [drag, setDrag] = useState<DragState | null>(null);

  const spans = useMemo<Span[]>(() => {
    const out: Span[] = [];
    for (const d of demos) {
      const when = d.status === "delivered" && d.delivered_on
        ? fromISO(d.delivered_on)
        : d.scheduled_for ? startOfDay(new Date(d.scheduled_for)) : null;
      if (!when) continue;
      out.push({
        label: d.title, kind: "demo", start: when, end: when, point: true,
        cls: demoClass(d),
        note: d.status === "delivered" ? "delivered" : d.status,
        draggable: d.status === "scheduled",
        demo: d,
      });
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
        note: a.status === "done" ? "done"
          : due ? (due < today ? "overdue" : `due ${iso(due)}`)
          : "no due date — drag to set one",
        dashed: !due && a.status !== "done",
        draggable: a.status !== "done",
        item: a,
      });
    }
    // Demos first (chronological), then actions (chronological).
    return out.sort((x, y) =>
      x.kind === y.kind ? x.start.getTime() - y.start.getTime() : x.kind === "demo" ? -1 : 1);
  }, [demos, items, today]);

  if (spans.length === 0) return <div className="card muted">Nothing has dates yet.</div>;

  const min = new Date(Math.min(...spans.map((s) => s.start.getTime()), today.getTime()) - 3 * DAY);
  const max = new Date(Math.max(...spans.map((s) => s.end.getTime()), today.getTime()) + 4 * DAY);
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
    if (!drag || drag.idx !== i) return;
    const days = drag.days;
    setDrag(null);
    if (days !== 0) void onMove(spans[i], days);
  }

  const shift = (i: number) => (drag && drag.idx === i ? drag.days * dayPct : 0);
  const liveNote = (s: Span, i: number) => {
    if (!drag || drag.idx !== i || drag.days === 0) return s.note;
    const target = new Date(s.end.getTime() + drag.days * DAY);
    return `→ ${iso(target)}`;
  };

  return (
    <div className="card" style={{ padding: 0, overflow: "hidden" }}>
      <div className="gantt-head">
        <div className="gantt-label small muted" style={{ textTransform: "uppercase", letterSpacing: 1, fontSize: 10 }}>
          Item
        </div>
        <div className="gantt-track" style={{ height: 26 }}>
          {ticks.map((t) => (
            <span key={+t} className="gantt-tick-label" style={{ left: `${pct(t)}%` }}>
              {t.toLocaleDateString(undefined, { month: "short", day: "numeric" })}
            </span>
          ))}
        </div>
      </div>

      {spans.map((s, i) => (
        <div className="gantt-row" key={i}>
          <div className="gantt-label" title={s.label}>
            <span className="small muted" style={{ marginRight: 8 }}>
              {s.kind === "demo" ? "◇" : "—"}
            </span>
            {s.label}
          </div>
          <div className="gantt-track">
            {ticks.map((t) => (
              <span key={+t} className="gantt-tick" style={{ left: `${pct(t)}%` }} />
            ))}
            <span className="gantt-today" style={{ left: `${pct(today)}%` }} />
            {s.point ? (
              <span
                className={`gantt-point ${s.cls}` +
                  (canEdit && s.draggable ? " draggable" : "") +
                  (drag?.idx === i ? " dragging" : "")}
                style={{ left: `${pct(s.start) + shift(i)}%` }}
                title={`${s.label} — ${s.note}`}
                onPointerDown={(e) => down(e, i)}
                onPointerMove={(e) => move(e, i)}
                onPointerUp={() => up(i)}
              />
            ) : (
              <span
                className={`gantt-bar ${s.cls}${s.dashed ? " dashed" : ""}` +
                  (canEdit && s.draggable ? " draggable" : "") +
                  (drag?.idx === i ? " dragging" : "")}
                style={{
                  left: `${pct(s.start)}%`,
                  width: `${Math.max(pct(s.end) - pct(s.start) + shift(i), 0.8)}%`,
                }}
                title={`${s.label} — ${s.note}`}
                onPointerDown={(e) => down(e, i)}
                onPointerMove={(e) => move(e, i)}
                onPointerUp={() => up(i)}
              />
            )}
            <span className="gantt-note small muted"
              style={{ left: `${Math.min(pct(s.end) + shift(i) + 1, 88)}%` }}>
              {liveNote(s, i)}
            </span>
          </div>
        </div>
      ))}
    </div>
  );
}

/* ---------------------------------------------------------------- calendar */

interface Chip {
  text: string;
  cls: string;
  title: string;
}

function Calendar({ demos, items }: { demos: Demo[]; items: ActionItem[] }) {
  const today = startOfDay(new Date());
  const [month, setMonth] = useState(() => new Date(today.getFullYear(), today.getMonth(), 1));

  const byDay = useMemo(() => {
    const map = new Map<string, Chip[]>();
    const add = (key: string, chip: Chip) => {
      if (!map.has(key)) map.set(key, []);
      map.get(key)!.push(chip);
    };
    for (const d of demos) {
      if (d.status === "delivered" && d.delivered_on) {
        add(d.delivered_on, { text: d.title, cls: "ok", title: `${d.title} — delivered` });
      } else if (d.scheduled_for) {
        const t = new Date(d.scheduled_for);
        add(iso(t), {
          text: `${t.toLocaleTimeString(undefined, { hour: "numeric", minute: "2-digit" })} ${d.title}`,
          cls: d.status === "cancelled" ? "muted" : "violet",
          title: `${d.title} — ${d.status}`,
        });
      }
    }
    for (const a of items) {
      if (!a.due_on) continue;
      add(a.due_on, {
        text: a.title,
        cls: actionClass(a, today),
        title: `${a.title} — ${a.status}, due ${a.due_on} (${a.owner_side})`,
      });
    }
    return map;
  }, [demos, items, today]);

  // Six weeks starting the Sunday on or before the 1st.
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
          const chips = byDay.get(iso(day)) ?? [];
          return (
            <div key={+day} className={"cal-cell" + (inMonth ? "" : " dim")}>
              <span className={"cal-day" + (isToday ? " today" : "")}>{day.getDate()}</span>
              {chips.map((c, i) => (
                <span key={i} className={`cal-chip ${c.cls}`} title={c.title}>{c.text}</span>
              ))}
            </div>
          );
        })}
      </div>
    </div>
  );
}
