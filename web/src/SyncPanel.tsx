import { useEffect, useState } from "react";
import { api, LABEL, type ActionItem, type Demo, type Sync, type User } from "./api";

/**
 * The weekly sync view: what is due, overdue, or waiting on somebody. Ordered by
 * what should worry you, not by what is tidiest -- blockers and overdue items
 * first, then the confirmation queue, then the schedule.
 */
export default function SyncPanel({ pocId, user }: { pocId: string; user: User }) {
  const [s, setS] = useState<Sync | null>(null);
  const [err, setErr] = useState("");

  useEffect(() => {
    api.sync(pocId).then(setS).catch((e) => setErr(e.message));
  }, [pocId]);

  if (err) return <div className="err">{err}</div>;
  if (!s) return <p className="muted">Loading…</p>;

  const nothing =
    !s.blocked_items.length && !s.overdue_items.length && !s.awaiting_confirmation.length &&
    !s.upcoming_demos.length && !s.open_items.length && !s.recently_delivered.length;

  return (
    <>
      {nothing && (
        <div className="card muted">
          Nothing outstanding. Schedule a demo or add an action item on the Run tab.
        </div>
      )}

      {s.blocked_items.length > 0 && (
        <Group title="Blocked" tone="bad" count={s.blocked_items.length}>
          <Items items={s.blocked_items} />
        </Group>
      )}

      {s.overdue_items.length > 0 && (
        <Group title="Overdue" tone="bad" count={s.overdue_items.length}>
          <Items items={s.overdue_items} />
        </Group>
      )}

      {s.awaiting_confirmation.length > 0 && (
        <Group title="Shown, awaiting customer confirmation" tone="warn"
          count={s.awaiting_confirmation.length}>
          <p className="small muted" style={{ marginTop: 0 }}>
            {user.role === "customer_user"
              ? "These were demonstrated to your team and are waiting on your sign-off."
              : "Demonstrated but not signed off. This is the queue that decides the engagement."}
          </p>
          <div className="tablewrap">
            <table>
              <thead><tr><th>Requirement</th><th style={{ width: 90 }}>Key</th><th style={{ width: 130 }}>Shown on</th></tr></thead>
              <tbody>
                {s.awaiting_confirmation.map((r) => (
                  <tr key={r.id}>
                    <td>{r.capability}</td>
                    <td>{r.is_universal && <span className="pill universal">decides outcome</span>}</td>
                    <td className="muted">{r.demonstrated_on ?? "—"}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Group>
      )}

      {s.upcoming_demos.length > 0 && (
        <Group title="Coming up (next 14 days)" count={s.upcoming_demos.length}>
          <Demos demos={s.upcoming_demos} />
        </Group>
      )}

      {s.open_items.length > 0 && (
        <Group title="Open items" count={s.open_items.length}>
          <Items items={s.open_items} />
        </Group>
      )}

      {s.recently_delivered.length > 0 && (
        <Group title="Delivered recently" tone="ok" count={s.recently_delivered.length}>
          <Demos demos={s.recently_delivered} />
        </Group>
      )}
    </>
  );
}

function Group({
  title, count, tone, children,
}: { title: string; count: number; tone?: string; children: React.ReactNode }) {
  return (
    <div className="card">
      <div className="row" style={{ marginBottom: 8 }}>
        <span className={`pill ${tone ?? ""}`}>{count}</span>
        <strong>{title}</strong>
      </div>
      {children}
    </div>
  );
}

function Items({ items }: { items: ActionItem[] }) {
  return (
    <div className="tablewrap">
      <table>
        <thead>
          <tr><th>Item</th><th style={{ width: 110 }}>Owner</th><th style={{ width: 180 }}>Who</th><th style={{ width: 120 }}>Due</th></tr>
        </thead>
        <tbody>
          {items.map((it) => (
            <tr key={it.id}>
              <td>{it.title}</td>
              <td><span className="pill">{LABEL[it.owner_side]}</span></td>
              <td className="muted">{it.owner_name || "—"}</td>
              <td className="muted">{it.due_on ?? "—"}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function Demos({ demos }: { demos: Demo[] }) {
  return (
    <div className="tablewrap">
      <table>
        <thead>
          <tr><th>Demo</th><th style={{ width: 200 }}>When</th><th style={{ width: 110 }}>Covers</th></tr>
        </thead>
        <tbody>
          {demos.map((d) => (
            <tr key={d.id}>
              <td>{d.title}</td>
              <td className="muted">
                {d.scheduled_for ? new Date(d.scheduled_for).toLocaleString() : d.delivered_on ?? "—"}
              </td>
              <td className="muted">{d.requirement_ids.length} reqs</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
