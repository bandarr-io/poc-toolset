import { useEffect, useState } from "react";
import { useNarrow } from "./mobile";
import { api, ApiError, canAuthor, LABEL, type ActionItem, type ActivityEvent, type Meeting, type Question, type Sync, type User } from "./api";

/**
 * The weekly sync view: what is due, overdue, or waiting on somebody. Ordered by
 * what should worry you, not by what is tidiest -- blockers and overdue items
 * first, then the confirmation queue, then the schedule.
 */
export default function SyncPanel({
  pocId, user, customerName,
}: { pocId: string; user: User; customerName: string }) {
  const [s, setS] = useState<Sync | null>(null);
  const [events, setEvents] = useState<ActivityEvent[]>([]);
  const [copied, setCopied] = useState(false);
  const [err, setErr] = useState("");

  const staff = canAuthor(user);
  const narrow = useNarrow();

  useEffect(() => {
    api.sync(pocId).then(setS).catch((e) => setErr(e.message));
    if (staff) api.activity(pocId, 7).then(setEvents).catch(() => {});
  }, [pocId, staff]);

  /** The weekly digest as markdown, BLUF-structured: a tagged subject line,
   * the asks in one to three sentences, then the detail as background --
   * ready to paste into the sync email or Slack. */
  function copyDigest() {
    if (!s) return;

    const awaiting = s.awaiting_confirmation;
    const keyCount = awaiting.filter((r) => r.is_universal).length;
    const hasWork = awaiting.length > 0 || s.blocked_items.length > 0 ||
      s.overdue_items.length > 0 || s.unanswered_questions.length > 0;
    const tag = hasWork ? "ACTION" : "INFO";

    const counts: string[] = [];
    if (awaiting.length > 0) counts.push(`${awaiting.length} sign-off${awaiting.length === 1 ? "" : "s"} needed`);
    if (s.blocked_items.length > 0) counts.push(`${s.blocked_items.length} blocked`);
    if (s.overdue_items.length > 0) counts.push(`${s.overdue_items.length} overdue`);
    const subject = `${tag} - ${customerName} POC sync` +
      (counts.length ? ` — ${counts.join(", ")}` : " — on track");

    const bluf: string[] = [];
    if (awaiting.length > 0) {
      bluf.push(
        `${awaiting.length} demonstrated requirement${awaiting.length === 1 ? "" : "s"} await customer confirmation` +
        (keyCount > 0 ? `, including ${keyCount} that decide${keyCount === 1 ? "s" : ""} the outcome` : "") +
        " — that sign-off is the engagement's progress.");
    }
    const owners = (items: typeof s.blocked_items) =>
      [...new Set(items.map((i) => LABEL[i.owner_side]))].join(" and ");
    if (s.blocked_items.length > 0) {
      bluf.push(`${s.blocked_items.length} item${s.blocked_items.length === 1 ? " is" : "s are"} blocked on ${owners(s.blocked_items)}.`);
    }
    if (s.overdue_items.length > 0) {
      bluf.push(`${s.overdue_items.length} overdue (${owners(s.overdue_items)}).`);
    }
    if (s.upcoming_demos.length > 0) {
      const d = s.upcoming_demos[0];
      bluf.push(`Next demo: ${d.title}${d.scheduled_for ? ", " + new Date(d.scheduled_for).toLocaleDateString(undefined, { month: "short", day: "numeric" }) : ""}.`);
    }
    if (bluf.length === 0) {
      bluf.push("On track — nothing blocked, nothing overdue, nothing awaiting sign-off.");
    }

    const lines: string[] = [
      `Subject: ${subject}`,
      "",
      `BLUF: ${bluf.join(" ")}`,
      "",
      "Background:",
      "",
    ];
    const section = (title: string, rows: string[]) => {
      if (rows.length === 0) return;
      lines.push(`## ${title}`, ...rows.map((r) => `- ${r}`), "");
    };
    section("Blocked", s.blocked_items.map((i) =>
      `${i.title} — ${LABEL[i.owner_side]}${i.owner_name ? ` (${i.owner_name})` : ""}`));
    section("Overdue", s.overdue_items.map((i) =>
      `${i.title} — due ${i.due_on}, ${LABEL[i.owner_side]}${i.owner_name ? ` (${i.owner_name})` : ""}`));
    section("Shown, awaiting customer confirmation", s.awaiting_confirmation.map((r) =>
      `${r.capability}${r.is_universal ? " [decides outcome]" : ""} — shown ${r.demonstrated_on ?? "?"}`));
    section("Questions awaiting an answer", s.unanswered_questions.map((q) =>
      `${q.question} — ${LABEL[q.owner_side]} to answer${q.due_on ? `, due ${q.due_on}` : ""}`));
    section("Coming up", s.upcoming_demos.map((d) =>
      `${d.title} — ${d.scheduled_for ? new Date(d.scheduled_for).toLocaleString() : "unscheduled"}`));
    section("Open items", s.open_items.map((i) =>
      `${i.title} — ${LABEL[i.owner_side]}${i.due_on ? `, due ${i.due_on}` : ""}`));
    section("Delivered recently", s.recently_delivered.map((d) =>
      `${d.title} — ${d.delivered_on ?? ""}`));
    void navigator.clipboard?.writeText(lines.join("\n")).then(() => {
      setCopied(true);
      setTimeout(() => setCopied(false), 2500);
    });
  }

  if (err) return <div className="err">{err}</div>;
  if (!s) return <p className="muted">Loading…</p>;

  const nothing =
    !s.blocked_items.length && !s.overdue_items.length && !s.awaiting_confirmation.length &&
    !s.upcoming_demos.length && !s.open_items.length && !s.recently_delivered.length &&
    !s.unanswered_questions.length;

  return (
    <>
      {staff && !nothing && (
        <div className="row" style={{ marginBottom: 14 }}>
          <span className="grow" />
          <button onClick={copyDigest}
            title="Copies this view as markdown, ready to paste into the sync email or Slack">
            {copied ? "Copied" : "Copy weekly digest"}
          </button>
          {staff && <EmailDigestButton pocId={pocId} />}
          {staff && <DigestPref user={user} />}
        </div>
      )}

      {staff && <RiskBrief pocId={pocId} />}
      {nothing && (
        <div className="card muted">
          Nothing outstanding. Schedule a demo or add an action item on the Schedule tab.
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
          {narrow ? (
            <div>
              {s.awaiting_confirmation.map((r) => (
                <div className="stackitem small" key={r.id}>
                  <div>{r.capability}</div>
                  <div className="row" style={{ gap: 6, marginTop: 4 }}>
                    {r.is_universal && <span className="pill universal">decides outcome</span>}
                    <span className="muted">shown {r.demonstrated_on ?? "—"}</span>
                  </div>
                </div>
              ))}
            </div>
          ) : (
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
          )}
        </Group>
      )}

      {s.upcoming_demos.length > 0 && (
        <Group title="Coming up (next 14 days)" count={s.upcoming_demos.length}>
          <Demos demos={s.upcoming_demos} />
        </Group>
      )}

      {s.unanswered_questions.length > 0 && (
        <Group title="Questions awaiting an answer" tone="warn"
          count={s.unanswered_questions.length}>
          <Questions questions={s.unanswered_questions} customerName={customerName} />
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

      {staff && events.length > 0 && (
        <Group title="What moved (last 7 days)" count={events.length}>
          <div style={{ maxHeight: 320, overflowY: "auto" }}>
            {events.map((e, i) => (
              <div key={i} className="row small" style={{ padding: "3px 0", gap: 8 }}>
                <span className="muted" style={{ width: 120, flexShrink: 0 }}>
                  {new Date(e.occurred_at).toLocaleString(undefined, {
                    month: "short", day: "numeric", hour: "numeric", minute: "2-digit",
                  })}
                </span>
                <span className="muted" style={{ width: 190, flexShrink: 0, overflow: "hidden", textOverflow: "ellipsis" }}>
                  {e.actor}
                </span>
                <span>{humanize(e)}</span>
              </div>
            ))}
          </div>
        </Group>
      )}
    </>
  );
}

/** Audit action names, turned into sentences a human scans in a sync call. */
function humanize(e: ActivityEvent): string {
  const d = e.detail ?? {};
  const str = (k: string) => (typeof d[k] === "string" ? (d[k] as string) : "");
  switch (e.action) {
    case "requirement.confirm":
      return `set a requirement to ${str("confirmation") || "a new state"}`;
    case "requirement.create": return `added requirement “${str("capability")}”`;
    case "requirement.update": return "updated a requirement";
    case "requirement.delete": return "deleted a requirement";
    case "demo.delivered": return `delivered a demo covering ${d["requirements"] ?? "?"} requirements`;
    case "demo.create": return `scheduled “${str("title")}”`;
    case "demo.update": return "updated a demo";
    case "action.create": return "added an action item";
    case "action.update": return `updated an action item${str("status") ? ` (${str("status")})` : ""}`;
    case "comment.create": return "commented";
    case "usecase.create": return "added a use case";
    case "usecase.update": return "updated a use case";
    case "usecase.link": return `linked a use case to ${d["requirements"] ?? "?"} requirements`;
    case "section.create": return `added section “${str("name")}”`;
    case "team.create": return `added team ${str("code")}`;
    case "poc.status": return `set the engagement to ${str("status")}`;
    case "report.generate": return "downloaded the report";
    case "report.archive": return "archived a report";
    case "catalog.add": return `promoted “${str("title")}” to the library`;
    case "catalog.insert": return "inserted from the library";
    case "poc.clone": return "cloned this engagement";
    default: return e.action.replace(/[._]/g, " ");
  }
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

function Questions({
  questions, customerName,
}: { questions: Question[]; customerName: string }) {
  return (
    <div>
      {questions.map((q) => (
        <div className="stackitem small" key={q.id}>
          <div>{q.question}</div>
          <div className="row" style={{ gap: 6, marginTop: 4 }}>
            <span className="pill">
              {q.owner_side === "customer" ? customerName : "Elastic"} to answer
            </span>
            {q.due_on && <span className="muted">due {q.due_on}</span>}
          </div>
        </div>
      ))}
    </div>
  );
}

function Items({ items }: { items: ActionItem[] }) {
  const narrow = useNarrow();
  if (narrow) {
    return (
      <div>
        {items.map((it) => (
          <div className="stackitem small" key={it.id}>
            <div>{it.title}</div>
            <div className="row" style={{ gap: 6, marginTop: 4 }}>
              <span className="pill">{LABEL[it.owner_side]}</span>
              {it.owner_name && <span className="muted">{it.owner_name}</span>}
              {it.due_on && <span className="muted">due {it.due_on}</span>}
            </div>
          </div>
        ))}
      </div>
    );
  }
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

function Demos({ demos }: { demos: Meeting[] }) {
  const narrow = useNarrow();
  if (narrow) {
    return (
      <div>
        {demos.map((d) => (
          <div className="stackitem small" key={d.id}>
            <div>{d.title}</div>
            <div className="muted" style={{ marginTop: 2 }}>
              {d.scheduled_for ? new Date(d.scheduled_for).toLocaleString() : d.delivered_on ?? "—"}
              {" · "}{d.requirement_ids.length} reqs
            </div>
          </div>
        ))}
      </div>
    );
  }
  return (
    <div className="tablewrap">
      <table>
        <thead>
          <tr><th>Meeting</th><th style={{ width: 200 }}>When</th><th style={{ width: 110 }}>Covers</th></tr>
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


/**
 * The copilot's BLUF risk brief: generated on demand from the engagement's
 * live data, stored nowhere, staff-only. Internal notes are excluded at the
 * server, so the text is safe to paste into a customer-visible channel.
 */
function RiskBrief({ pocId }: { pocId: string }) {
  const [enabled, setEnabled] = useState(false);
  const [brief, setBrief] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    api.aiStatus().then((s) => setEnabled(s.enabled)).catch(() => {});
  }, []);
  if (!enabled) return null;

  async function generate() {
    setBusy(true); setErr(""); setCopied(false);
    try {
      setBrief((await api.aiBrief(pocId)).brief);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "The copilot did not answer");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="card" style={{ marginTop: 16 }}>
      <div className="row">
        <h2 className="grow" style={{ margin: 0 }}>Risk brief</h2>
        {brief && (
          <button onClick={() => { void navigator.clipboard.writeText(brief); setCopied(true); }}>
            {copied ? "Copied" : "Copy"}
          </button>
        )}
        <button className="primary" disabled={busy} onClick={generate}
          title="A BLUF-style readout of where this engagement stands, computed from the live data">
          {busy ? "Thinking…" : brief ? "Regenerate" : "✨ Generate risk brief"}
        </button>
      </div>
      {err && <div className="err">{err}</div>}
      {brief && (
        <div style={{ whiteSpace: "pre-wrap", marginTop: 8, lineHeight: 1.55 }}>{brief}</div>
      )}
      {!brief && !err && (
        <p className="muted small" style={{ marginBottom: 0 }}>
          A plain-prose readout of risks: aging unconfirmed work, stalled demos,
          who owes what. Generated fresh from the data each time; nothing is stored.
        </p>
      )}
    </div>
  );
}


/** Sends this engagement's digest to the signed-in staff member -- the way to
 *  see what Monday's scheduled mail will look like. Hidden when the server has
 *  no SMTP configured, which the endpoint reports as 503. */
function EmailDigestButton({ pocId }: { pocId: string }) {
  const [state, setState] = useState<"idle" | "sending" | "sent" | "off" | "err">("idle");
  if (state === "off") return null;
  return (
    <button
      disabled={state === "sending"}
      title="Emails you this digest now, so you can see what the weekly mail will look like"
      onClick={async () => {
        setState("sending");
        try {
          await api.sendDigestNow(pocId);
          setState("sent");
          window.setTimeout(() => setState("idle"), 4000);
        } catch (e) {
          setState(e instanceof ApiError && e.status === 503 ? "off" : "err");
        }
      }}>
      {state === "sending" ? "Sending…" : state === "sent" ? "Sent to your inbox" :
       state === "err" ? "Could not send" : "Email it to me"}
    </button>
  );
}


/** The weekly-mail switch. Personal: it silences the scheduled digest for the
 *  signed-in person only, and changes nothing about what they can see. */
function DigestPref({ user }: { user: User }) {
  const [optOut, setOptOut] = useState(!!user.digest_opt_out);
  const [busy, setBusy] = useState(false);
  return (
    <label className="row small" style={{ gap: 6, alignItems: "center" }}
      title="The Monday morning digest of your active engagements">
      <input type="checkbox" style={{ width: "auto" }} checked={!optOut} disabled={busy}
        onChange={async (e) => {
          const want = !e.target.checked;
          setBusy(true);
          try {
            await api.setDigestPref(want);
            setOptOut(want);
          } finally {
            setBusy(false);
          }
        }} />
      <span className="muted">Weekly digest email</span>
    </label>
  );
}
