import { useCallback, useEffect, useState } from "react";
import {
  api, canAuthor, type DraftProposal, type Section, type TwentyEvaluationHit,
  type TwentyKind, type TwentyPanelData, type User,
} from "./api";
import { ProposalReview } from "./DraftPanel";
import ConfirmButton from "./ConfirmButton";

/**
 * CRM: the engagement's deal as Twenty holds it. Staff-only, and reached
 * through the one technicalEvaluation this engagement is linked to.
 *
 * Nothing here is copied wholesale. Each person, call, claim, or signal is
 * added by hand and becomes an ordinary row, and the transcript draft
 * proposes criteria for review the same way the document draft does.
 * Deal roles, influence, and relationship are Elastic's read of people and
 * stay in Twenty: only a job title reaches the customer-visible roster.
 */
export default function TwentyPanel({ pocId, user, sections, onChanged }: {
  pocId: string; user: User; sections: Section[]; onChanged: () => void;
}) {
  const [data, setData] = useState<TwentyPanelData | null>(null);
  const [err, setErr] = useState("");
  const [aiOn, setAiOn] = useState(false);
  const staff = canAuthor(user);

  const load = useCallback(async () => {
    try {
      setData(await api.getTwenty(pocId));
      setErr("");
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Could not load Twenty");
    }
  }, [pocId]);

  useEffect(() => { void load(); }, [load]);
  useEffect(() => { api.aiStatus().then((s) => setAiOn(s.enabled)).catch(() => {}); }, []);

  if (err) return <div className="err">{err}</div>;
  if (!data) return <p className="muted">Loading…</p>;

  if (!data.evaluation_id) {
    return <LinkPicker pocId={pocId} canLink={staff} onLinked={load} />;
  }

  const imported = new Set(data.imports.map((i) => `${i.twenty_kind}:${i.twenty_id}`));
  const cx = data.context;

  return (
    <>
      <EvaluationCard data={data} canLink={staff} pocId={pocId} onChanged={load} />
      {data.error && <div className="err">{data.error}</div>}
      {cx && (
        <>
          <CallsCard pocId={pocId} cx={cx} imported={imported} staff={staff} aiOn={aiOn}
            sections={sections} limit={data.draft_limit ?? 400_000} onChanged={() => { void load(); onChanged(); }} />
          <PeopleCard pocId={pocId} cx={cx} imported={imported} staff={staff} onChanged={load} />
          <ClaimsCard pocId={pocId} cx={cx} imported={imported} staff={staff} sections={sections}
            onChanged={() => { void load(); onChanged(); }} />
          <SignalsCard pocId={pocId} cx={cx} imported={imported} staff={staff} onChanged={load} />
        </>
      )}
    </>
  );
}

const ACRONYMS: Record<string, string> = { poc: "POC", rfp: "RFP", qbr: "QBR", sa: "SA", ae: "AE" };
const humanize = (v: string) =>
  v ? v.toLowerCase().split("_").map((w, i) => ACRONYMS[w] ?? (i === 0 ? w[0].toUpperCase() + w.slice(1) : w)).join(" ") : "";

// Long lists (a deal can have 40+ calls and claims) show the latest ten
// until asked for the rest.
function useShowAll<T>(items: T[], first = 10) {
  const [all, setAll] = useState(false);
  const shown = all ? items : items.slice(0, first);
  const toggle = items.length > first ? (
    <button className="link small" onClick={() => setAll((v) => !v)} style={{ marginTop: 8 }}>
      {all ? "Show fewer" : `Show all ${items.length}`}
    </button>
  ) : null;
  return [shown, toggle] as const;
}

function money(micros: number, currency: string): string {
  if (!micros) return "";
  const v = micros / 1e6;
  const s = v >= 1e6 ? `${(v / 1e6).toFixed(1)}M` : v >= 1e3 ? `${Math.round(v / 1e3)}K` : `${Math.round(v)}`;
  return currency === "USD" || !currency ? `$${s}` : `${s} ${currency}`;
}

const day = (iso: string) => (iso ? iso.slice(0, 10) : "");

function LinkPicker({ pocId, canLink, onLinked }: { pocId: string; canLink: boolean; onLinked: () => void }) {
  const [q, setQ] = useState("");
  const [all, setAll] = useState<TwentyEvaluationHit[] | null>(null);
  const [remote, setRemote] = useState<TwentyEvaluationHit[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");

  // Every evaluation is loaded up front (a workspace has tens, not
  // thousands), so the list shows before anything is typed and narrows on
  // each keystroke without a round trip.
  useEffect(() => {
    if (!canLink) return;
    api.searchTwenty("").then(setAll).catch((e) => setErr(e instanceof Error ? e.message : "Could not reach Twenty"));
  }, [canLink]);

  // If the up-front load hit the server's cap, the local list may be
  // incomplete, so typed searches also go to the server.
  const capped = (all?.length ?? 0) >= 200;
  useEffect(() => {
    if (!capped || q.trim().length < 2) { setRemote(null); return; }
    const t = setTimeout(() => {
      api.searchTwenty(q).then(setRemote).catch(() => {});
    }, 200);
    return () => clearTimeout(t);
  }, [q, capped]);

  // Every typed word must appear in the evaluation name, the deal, or the type.
  const words = q.toLowerCase().split(/\s+/).filter(Boolean);
  const hits = (remote ?? all ?? []).filter((h) => {
    const hay = `${h.name} ${h.opportunity_name} ${h.evaluation_type}`.toLowerCase();
    return words.every((w) => hay.includes(w));
  });

  async function link(id: string) {
    setBusy(true); setErr("");
    try {
      await api.setTwenty(pocId, id);
      onLinked();
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Could not link");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="card">
      <h2 style={{ marginTop: 0 }}>Link this engagement to Twenty</h2>
      <p className="muted small">
        Pick the technical evaluation in Twenty that this engagement is. Its
        opportunity, people, calls, claims, and product signals then show here,
        and closing this engagement records the outcome back on the evaluation.
      </p>
      {!canLink ? (
        <p className="muted small">An engagement owner or admin can set the link.</p>
      ) : (
        <>
          {err && <div className="err">{err}</div>}
          <input autoFocus placeholder="Filter by evaluation, deal, or customer…" value={q}
            onChange={(e) => setQ(e.target.value)}
            onKeyDown={(e) => { if (e.key === "Enter" && hits.length === 1 && !busy) void link(hits[0].id); }} />
          {all === null && !err && <p className="muted small">Loading evaluations from Twenty…</p>}
          {all !== null && hits.length === 0 && (
            <p className="muted small">No evaluation matches "{q}".</p>
          )}
          {hits.length > 0 && (
            <ul className="twenty-list" style={{ marginTop: 8 }}>
              {hits.map((h) => (
                <li key={h.id} className="row">
                  <span className="grow">
                    <strong>{h.name}</strong>
                    {h.evaluation_type && <span className="pill" style={{ marginLeft: 6 }}>{humanize(h.evaluation_type)}</span>}
                    {h.opportunity_name && <div className="muted small">{h.opportunity_name}</div>}
                  </span>
                  <button disabled={busy} onClick={() => link(h.id)}>Link</button>
                </li>
              ))}
            </ul>
          )}
        </>
      )}
    </div>
  );
}

function EvaluationCard({ data, canLink, pocId, onChanged }: {
  data: TwentyPanelData; canLink: boolean; pocId: string; onChanged: () => void;
}) {
  const [busy, setBusy] = useState(false);
  const ev = data.context?.evaluation;
  const opp = ev?.opportunity;

  async function unlink() {
    setBusy(true);
    try { await api.setTwenty(pocId, ""); onChanged(); } finally { setBusy(false); }
  }

  const facts: [string, string][] = opp ? [
    ["Stage", humanize(opp.stage)],
    ["Close date", day(opp.close_date)],
    ["Amount", money(opp.amount_micros, opp.currency)],
    ["AE", opp.account_executive || opp.ae_owner],
    ["Primary SA", opp.primary_sa],
  ] : [];
  const nextStep = opp ? [day(opp.next_step_date), opp.next_step].filter(Boolean).join(": ") : "";
  const evalFacts: [string, string][] = ev ? [
    ["Planned end", day(ev.planned_end_date)],
    ["Criteria documented", day(ev.criteria_documented_at)],
    ["Criteria confirmed", day(ev.criteria_confirmed_at)],
    ["Actual end", day(ev.actual_end_date)],
    ["Outcome", humanize(ev.outcome)],
  ] : [];

  return (
    <div className="card">
      <div className="row" style={{ flexWrap: "wrap" }}>
        <div className="grow">
          <div className="muted small">Twenty evaluation</div>
          <h2 style={{ margin: "2px 0" }}>{data.evaluation_name}</h2>
          {opp && <div className="muted small">{opp.name}{opp.company_name ? ` · ${opp.company_name}` : ""}</div>}
        </div>
        {canLink && <button disabled={busy} onClick={unlink}>Unlink</button>}
      </div>
      {facts.length > 0 && (
        <dl className="twenty-facts">
          {[...facts, ...evalFacts].filter(([, v]) => v).map(([k, v]) => (
            <div key={k}><dt>{k}</dt><dd>{v}</dd></div>
          ))}
        </dl>
      )}
      {nextStep && (
        <div className="twenty-note">
          <div className="twenty-note-label">Next step</div>
          <div>{nextStep}</div>
        </div>
      )}
      {opp?.decision_criteria && (
        <details className="twenty-note">
          <summary>
            Decision criteria{opp.decision_criteria_strength ? ` (${humanize(opp.decision_criteria_strength)})` : ""}
          </summary>
          <div>{opp.decision_criteria}</div>
        </details>
      )}
      <p className="muted small" style={{ marginBottom: 0 }}>
        Closing this engagement records its actual end date on the evaluation, and
        the outcome when the verdict is pass or fail. Values already in Twenty are
        never overwritten.
      </p>
    </div>
  );
}

type CardProps = {
  pocId: string; cx: NonNullable<TwentyPanelData["context"]>; imported: Set<string>;
  staff: boolean; onChanged: () => void;
};

function useImport(pocId: string, onChanged: () => void) {
  const [busy, setBusy] = useState("");
  const [err, setErr] = useState("");
  const [note, setNote] = useState("");
  async function add(kind: TwentyKind, id: string, sectionId?: string) {
    setBusy(id); setErr(""); setNote("");
    try {
      await api.importTwenty(pocId, kind, id, sectionId);
      onChanged();
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Could not add it");
    } finally {
      setBusy("");
    }
  }
  // One server call adds every remaining record of the kind; the server
  // reads Twenty once for the lot.
  async function addAll(kind: TwentyKind, sectionId?: string) {
    setBusy("*"); setErr(""); setNote("");
    try {
      const r = await api.importAllTwenty(pocId, kind, sectionId);
      const msg = `Added ${r.added}.` + (r.failed.length
        ? ` ${r.failed.length} could not be added: ${r.failed.map((f) => `${f.name} (${f.error})`).join("; ")}`
        : "");
      if (r.failed.length) setErr(msg); else setNote(msg);
      onChanged();
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Could not add them");
    } finally {
      setBusy("");
    }
  }
  return { busy, err, note, add, addAll };
}

// AddAll is the card-level button: hidden when nothing is left to add, and a
// second click confirms, since it can create dozens of rows at once.
function AddAll({ staff, remaining, busy, onConfirm }: {
  staff: boolean; remaining: number; busy: boolean; onConfirm: () => void;
}) {
  if (!staff || remaining === 0) return null;
  if (busy) return <button disabled>Adding…</button>;
  return (
    <ConfirmButton className="" armedLabel={`Add ${remaining}?`} onConfirm={onConfirm}
      title="Add every item in this list that is not already added">
      Add all {remaining}
    </ConfirmButton>
  );
}

function AddButton({ done, busy, staff, label, onClick }: {
  done: boolean; busy: boolean; staff: boolean; label: string; onClick: () => void;
}) {
  if (done) return <span className="pill ok">Added</span>;
  if (!staff) return null;
  return <button disabled={busy} onClick={onClick}>{busy ? "Adding…" : label}</button>;
}

const kchars = (n: number) => `${Math.round(n / 1000)}K`;

function CallsCard({ pocId, cx, imported, staff, aiOn, sections, limit, onChanged }: CardProps & {
  aiOn: boolean; sections: Section[]; limit: number;
}) {
  const { busy, err, note, add, addAll } = useImport(pocId, onChanged);
  const [picked, setPicked] = useState<Record<string, boolean>>({});
  const remaining = cx.calls.filter((c) => !imported.has(`call:${c.id}`)).length;
  const [drafting, setDrafting] = useState(false);
  const [draftErr, setDraftErr] = useState("");
  const [proposal, setProposal] = useState<DraftProposal | null>(null);
  const [missing, setMissing] = useState<string[]>([]);
  const chosen = Object.keys(picked).filter((k) => picked[k]);
  const [calls, more] = useShowAll(cx.calls);
  const withText = cx.calls.filter((c) => c.has_transcript);
  const size = (id: string) => cx.calls.find((c) => c.id === id)?.transcript_chars ?? 0;
  const chosenChars = chosen.reduce((n, id) => n + size(id), 0);
  const totalChars = withText.reduce((n, c) => n + c.transcript_chars, 0);
  const allFit = totalChars <= limit;

  // Select all takes every call with a transcript when they fit in one
  // draft; otherwise the newest ones that do (the list is newest first),
  // skipping any single call too large to fit beside the others.
  function selectAll() {
    const next: Record<string, boolean> = {};
    let used = 0;
    for (const c of withText) {
      if (used + c.transcript_chars > limit) continue;
      next[c.id] = true;
      used += c.transcript_chars;
    }
    setPicked(next);
  }

  // The draft runs on the server; this polls it. The job id is kept for the
  // tab session, so leaving the CRM tab and coming back picks a running or
  // finished draft back up instead of losing it.
  const jobKey = `twenty-draft-job:${pocId}`;
  const [stage, setStage] = useState("");
  const [notice, setNotice] = useState("");

  const follow = useCallback(async (jobId: string) => {
    setDrafting(true); setDraftErr(""); setStage("Starting…");
    try {
      for (;;) {
        const j = await api.aiDraftCallsJob(pocId, jobId);
        setStage(j.batches_total > 1
          ? `${j.stage} (${j.batches_done} of ${j.batches_total} batches read)`
          : j.stage);
        if (j.status === "done") {
          setProposal(j.proposal ?? null);
          setMissing(j.missing_transcripts ?? []);
          setNotice(j.notice ?? "");
          break;
        }
        if (j.status === "failed") {
          setDraftErr(j.error ?? "Drafting failed");
          break;
        }
        await new Promise((r) => setTimeout(r, 2500));
      }
    } catch (e) {
      // A 404 means the server restarted or the job expired.
      setDraftErr(e instanceof Error ? e.message : "Lost track of the draft; start it again");
    } finally {
      try { sessionStorage.removeItem(jobKey); } catch { /* storage unavailable */ }
      setDrafting(false);
      setStage("");
    }
  }, [pocId, jobKey]);

  useEffect(() => {
    let saved: string | null = null;
    try { saved = sessionStorage.getItem(jobKey); } catch { /* storage unavailable */ }
    if (saved) void follow(saved);
  }, [jobKey, follow]);

  async function draft() {
    setDraftErr(""); setMissing([]); setNotice("");
    try {
      const j = await api.aiDraftCalls(pocId, chosen);
      try { sessionStorage.setItem(jobKey, j.job_id); } catch { /* storage unavailable */ }
      await follow(j.job_id);
    } catch (e) {
      setDraftErr(e instanceof Error ? e.message : "Drafting failed");
    }
  }

  return (
    <div className="card">
      <div className="row" style={{ flexWrap: "wrap" }}>
        <h2 className="grow" style={{ margin: 0 }}>Calls ({cx.calls.length})</h2>
        {!proposal && (
          <AddAll staff={staff} remaining={remaining} busy={busy === "*"} onConfirm={() => addAll("call")} />
        )}
        {staff && aiOn && !proposal && withText.length > 0 && (
          chosen.length > 0
            ? <button disabled={drafting} onClick={() => setPicked({})}>Clear selection</button>
            : <button disabled={drafting} onClick={selectAll}
                title={allFit ? "Tick every call that has a transcript"
                  : `All ${withText.length} transcripts total ${kchars(totalChars)}, over the ${kchars(limit)} a draft can read`}>
                {allFit ? `Select all ${withText.length}` : "Select newest that fit"}
              </button>
        )}
        {staff && aiOn && !proposal && (
          <button className="primary" disabled={drafting || chosen.length === 0 || chosenChars > limit} onClick={draft}
            title="Read the selected calls' transcripts and propose success criteria, each with a quote">
            {drafting ? `${stage || "Reading transcripts…"} This can take several minutes.`
              : `✨ Draft success criteria from ${chosen.length || "selected"} call${chosen.length === 1 ? "" : "s"}`}
          </button>
        )}
      </div>
      <p className="muted small">
        Tick calls with a transcript, or select them all, to draft success criteria
        from what the customer said. Large selections are read in batches and
        merged into one draft. The deal's decision criteria and capability claims guide
        the draft, but every proposal must be backed by quotes from the calls;
        accepted quotes go to the requirement's Elastic-only notes. Adding a call to the
        schedule makes it an internal-only meeting until you change that. Add people
        first: a call's attendees join only if they are already stakeholders.
      </p>
      {err && <div className="err">{err}</div>}
      {note && !err && <p className="small">{note}</p>}
      {staff && aiOn && !proposal && chosen.length > 0 && (
        <p className={chosenChars > limit ? "err" : "small"}>
          {chosen.length} selected · {kchars(chosenChars)} characters of transcript
          {chosenChars > limit
            ? `, over the ${kchars(limit)} one draft reads. Untick some calls.`
            : chosenChars > 350_000 ? ". Read in batches and merged into one draft." : ""}
        </p>
      )}
      {draftErr && <div className="err">{draftErr}</div>}
      {proposal ? (
        <div className="card" style={{ background: "var(--bg-subtle)" }}>
          <h3 style={{ marginTop: 0 }}>Proposed success criteria</h3>
          {notice && <p className="err">{notice}</p>}
          {missing.length > 0 && (
            <p className="muted small">Not read, because the transcript is not loaded into Twenty yet: {missing.join(", ")}.</p>
          )}
          <ProposalReview pocId={pocId} sections={sections} proposal={proposal}
            onDone={() => { setProposal(null); setPicked({}); onChanged(); }}
            onCancel={() => setProposal(null)} cancelLabel="Discard" />
        </div>
      ) : (
        <ul className="twenty-list">
          {calls.map((c) => (
            <li key={c.id} className="row" style={{ alignItems: "baseline" }}>
              {staff && aiOn && (
                <input type="checkbox" style={{ width: "auto" }} disabled={!c.has_transcript}
                  title={c.has_transcript ? "Include in the draft" : "No transcript recorded for this call"}
                  checked={!!picked[c.id]}
                  onChange={(e) => setPicked((p) => ({ ...p, [c.id]: e.target.checked }))} />
              )}
              <span className="grow">
                <strong>{c.name}</strong>
                <div className="muted small">
                  {[day(c.date), humanize(c.type), humanize(c.status),
                    c.attendees.length ? `${c.attendees.length} attended` : "",
                    c.has_transcript ? `transcript, ${kchars(c.transcript_chars)}` : "no transcript"].filter(Boolean).join(" · ")}
                </div>
              </span>
              <AddButton done={imported.has(`call:${c.id}`)} busy={busy === c.id} staff={staff}
                label="Add to schedule" onClick={() => add("call", c.id)} />
            </li>
          ))}
        </ul>
      )}
      {!proposal && more}
    </div>
  );
}

function PeopleCard({ pocId, cx, imported, staff, onChanged }: CardProps) {
  const { busy, err, note, add, addAll } = useImport(pocId, onChanged);
  const [roles, more] = useShowAll(cx.roles);
  const remaining = new Set(cx.roles.filter((r) => r.person.id && r.person.name && !imported.has(`person:${r.person.id}`))
    .map((r) => r.person.id)).size;
  return (
    <div className="card">
      <div className="row" style={{ flexWrap: "wrap" }}>
        <h2 className="grow" style={{ margin: 0 }}>People ({cx.roles.length})</h2>
        <AddAll staff={staff} remaining={remaining} busy={busy === "*"} onConfirm={() => addAll("person")} />
      </div>
      <p className="muted small">
        Deal roles and influence are Elastic's read and stay here; adding a
        person to Stakeholders carries only their name, email, and title.
      </p>
      {err && <div className="err">{err}</div>}
      {note && !err && <p className="small">{note}</p>}
      <ul className="twenty-list">
        {roles.map((r) => (
          <li key={r.id} className="row" style={{ alignItems: "baseline" }}>
            <span className="grow">
              <strong>{r.person.name || "(no person)"}</strong>
              {r.role_type && <span className="pill" style={{ marginLeft: 6 }}>{humanize(r.role_type)}</span>}
              <div className="muted small">
                {[r.person.job_title, r.person.email,
                  r.influence ? `${humanize(r.influence)} influence` : "",
                  r.relationship ? humanize(r.relationship) : ""].filter(Boolean).join(" · ")}
              </div>
            </span>
            {r.person.id && (
              <AddButton done={imported.has(`person:${r.person.id}`)} busy={busy === r.person.id} staff={staff}
                label="Add to stakeholders" onClick={() => add("person", r.person.id)} />
            )}
          </li>
        ))}
      </ul>
      {more}
    </div>
  );
}

function ClaimsCard({ pocId, cx, imported, staff, sections, onChanged }: CardProps & { sections: Section[] }) {
  const { busy, err, note, add, addAll } = useImport(pocId, onChanged);
  const [section, setSection] = useState("");
  const target = section || sections[0]?.id || "";
  const [claims, more] = useShowAll(cx.claims);
  return (
    <div className="card">
      <div className="row" style={{ flexWrap: "wrap" }}>
        <h2 className="grow" style={{ margin: 0 }}>Capability claims ({cx.claims.length})</h2>
        {staff && sections.length > 0 && (
          <label className="row small" style={{ gap: 6 }}>
            Add into
            <select value={target} onChange={(e) => setSection(e.target.value)}>
              {sections.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
            </select>
          </label>
        )}
        {target && (
          <AddAll staff={staff} busy={busy === "*"} onConfirm={() => addAll("claim", target)}
            remaining={cx.claims.filter((c) => !imported.has(`claim:${c.id}`)).length} />
        )}
      </div>
      <p className="muted small">
        What was said about what Elastic can do, waiting to be proven. Adding one
        makes it a requirement in the section chosen above; the full claim goes
        to its Elastic-only notes.
      </p>
      {note && !err && <p className="small">{note}</p>}
      {staff && sections.length === 0 && (
        <p className="muted small">Create a section on Requirements first, then add claims into it.</p>
      )}
      {err && <div className="err">{err}</div>}
      <ul className="twenty-list">
        {claims.map((c) => (
          <li key={c.id} className="row" style={{ alignItems: "baseline" }}>
            <span className="grow">
              {c.name}
              <div className="muted small">
                {[humanize(c.context), humanize(c.status), c.raised_at ? `raised ${c.raised_at}` : ""].filter(Boolean).join(" · ")}
              </div>
            </span>
            {target && (
              <AddButton done={imported.has(`claim:${c.id}`)} busy={busy === c.id} staff={staff}
                label="Add as requirement" onClick={() => add("claim", c.id, target)} />
            )}
          </li>
        ))}
      </ul>
      {more}
    </div>
  );
}

function SignalsCard({ pocId, cx, imported, staff, onChanged }: CardProps) {
  const { busy, err, note, add, addAll } = useImport(pocId, onChanged);
  if (cx.signals.length === 0) return null;
  return (
    <div className="card">
      <div className="row" style={{ flexWrap: "wrap" }}>
        <h2 className="grow" style={{ margin: 0 }}>Product signals ({cx.signals.length})</h2>
        <AddAll staff={staff} busy={busy === "*"} onConfirm={() => addAll("signal")}
          remaining={cx.signals.filter((s) => !imported.has(`signal:${s.id}`)).length} />
      </div>
      <p className="muted small">
        Gaps and requests the customer raised. Adding one opens a question Elastic owes an answer to.
      </p>
      {err && <div className="err">{err}</div>}
      {note && !err && <p className="small">{note}</p>}
      <ul className="twenty-list">
        {cx.signals.map((s) => (
          <li key={s.id} className="row" style={{ alignItems: "baseline" }}>
            <span className="grow">
              {s.name}
              <div className="muted small">
                {[s.area, s.priority ? `${humanize(s.priority)} priority` : "", humanize(s.status)].filter(Boolean).join(" · ")}
              </div>
            </span>
            <AddButton done={imported.has(`signal:${s.id}`)} busy={busy === s.id} staff={staff}
              label="Add as question" onClick={() => add("signal", s.id)} />
          </li>
        ))}
      </ul>
    </div>
  );
}
