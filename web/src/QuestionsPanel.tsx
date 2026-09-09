import { useEffect, useState } from "react";
import Comments from "./Comments";
import ConfirmButton from "./ConfirmButton";
import EvidencePanel from "./EvidencePanel";
import ProseField from "./ProseField";
import {
  api, canAuthor, type OwnerSide, type Question, type QuestionStatus, type User,
} from "./api";

const STATUS_LABEL: Record<QuestionStatus, string> = {
  open: "Open",
  answered: "Answered",
  deferred: "Deferred",
};

/**
 * Open questions: work that needs an answer rather than a demonstration.
 *
 * Deliberately not requirements -- a question has no fit and must stay out of
 * the scorecard -- and not action items, which have nowhere to put an answer.
 * Both sides work this surface: staff author the question, and whichever side
 * owes the answer supplies it.
 */
export default function QuestionsPanel({
  pocId, user, customerName,
}: { pocId: string; user: User; customerName: string }) {
  const [questions, setQuestions] = useState<Question[]>([]);
  const [draft, setDraft] = useState("");
  const [err, setErr] = useState("");
  const [loading, setLoading] = useState(true);

  const staff = canAuthor(user);

  const reload = () => api.listQuestions(pocId).then(setQuestions);

  useEffect(() => {
    reload().catch((e) => setErr(e.message)).finally(() => setLoading(false));
  }, [pocId]);

  async function run<T>(fn: () => Promise<T>) {
    setErr("");
    try {
      await fn();
      await reload();
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Something went wrong");
    }
  }

  if (loading) return <p className="muted">Loading…</p>;

  const open = questions.filter((q) => q.status !== "answered");
  const answered = questions.filter((q) => q.status === "answered");

  return (
    <>
      {err && <div className="err">{err}</div>}

      <div className="card summary-stats">
        <div className="stat">
          <div className="stat-label">Open</div>
          <div className="stat-value">{open.length}</div>
        </div>
        <div className="stat">
          <div className="stat-label">Answered</div>
          <div className="stat-value">{answered.length} / {questions.length}</div>
        </div>
      </div>

      {staff && (
        <form className="card row" onSubmit={(e) => {
          e.preventDefault();
          if (draft.trim()) { void run(() => api.createQuestion(pocId, draft)); setDraft(""); }
        }}>
          <input className="grow" placeholder="What do we still need to find out?"
            value={draft} onChange={(e) => setDraft(e.target.value)} />
          <button className="primary" disabled={!draft.trim()}>Add question</button>
        </form>
      )}

      {questions.length === 0 ? (
        <p className="muted">
          No open questions yet. These are the things that need an answer rather
          than a demo — and they travel to the report.
        </p>
      ) : (
        <>
          <h2>Still open</h2>
          {open.length === 0 ? (
            <p className="muted">Everything asked has been answered.</p>
          ) : (
            open.map((q) => (
              <QuestionCard key={q.id} q={q} pocId={pocId} user={user} staff={staff}
                customerName={customerName} onRun={run} />
            ))
          )}

          {answered.length > 0 && (
            <>
              <h2>Answered</h2>
              {answered.map((q) => (
                <QuestionCard key={q.id} q={q} pocId={pocId} user={user} staff={staff}
                  customerName={customerName} onRun={run} />
              ))}
            </>
          )}
        </>
      )}
    </>
  );
}

function QuestionCard({
  q, pocId, user, staff, customerName, onRun,
}: {
  q: Question; pocId: string; user: User; staff: boolean; customerName: string;
  onRun: (fn: () => Promise<unknown>) => Promise<void>;
}) {
  const [open, setOpen] = useState(q.status !== "answered");
  const owed = q.owner_side === "customer" ? customerName : "Elastic";
  const overdue = q.status !== "answered" && q.due_on && q.due_on < today();

  return (
    <div className="card stack">
      <div className="row">
        <button className="link" onClick={() => setOpen(!open)}>{open ? "▾" : "▸"}</button>
        <input className="grow" defaultValue={q.question} readOnly={!staff}
          onBlur={(e) => e.target.value !== q.question &&
            onRun(() => api.updateQuestion(pocId, q.id, { question: e.target.value }))} />
        <span className={"pill status " + (q.status === "answered" ? "ok" : "warn")}>
          {STATUS_LABEL[q.status]}
        </span>
        {staff && (
          <select style={{ width: 130 }} value={q.owner_side}
            onChange={(e) => onRun(() => api.updateQuestion(pocId, q.id, {
              owner_side: e.target.value as OwnerSide,
            }))}>
            <option value="customer">Customer</option>
            <option value="elastic">Elastic</option>
          </select>
        )}
        {staff && (
          <input type="date" defaultValue={q.due_on ?? ""}
            style={{ width: 150, color: overdue ? "var(--bad)" : undefined }}
            onChange={(e) => onRun(() => api.updateQuestion(pocId, q.id, {
              due_on: e.target.value || null,
            }))} />
        )}
        {staff && (
          <button type="button" className="link"
            title="Promote to the shared library — the question travels, the answer does not"
            onClick={() => onRun(() => api.addQuestionToCatalog(pocId, q.id))}>↗</button>
        )}
        {staff && (
          <ConfirmButton title="Delete this question"
            onConfirm={() => onRun(() => api.deleteQuestion(pocId, q.id))}>×</ConfirmButton>
        )}
      </div>

      {!staff && q.status !== "answered" && (
        <div className="small muted">{owed} to answer{q.due_on ? `, due ${q.due_on}` : ""}.</div>
      )}

      {open && (
        <>
          <div className="audience customer">
            <div className="audience-tag">
              <span className="pill ok">Customer-visible</span>
              <span>On the report and in the customer's view</span>
            </div>
            <ProseField label="Why this matters" value={q.context} readOnly={!staff}
              onSave={(v) => onRun(() => api.updateQuestion(pocId, q.id, { context: v }))} />
          </div>

          {/* Absent from the payload entirely for customers. */}
          {q.elastic_only_notes !== undefined && (
            <div className="audience staff">
              <div className="audience-tag">
                <span className="pill">Elastic only</span>
                <span>Never shown to the customer, never in the PDF</span>
              </div>
              <ProseField label="Internal notes" value={q.elastic_only_notes} readOnly={!staff}
                onSave={(v) => onRun(() => api.updateQuestion(pocId, q.id, { elastic_only_notes: v }))} />
            </div>
          )}

          <Answer q={q} pocId={pocId} onRun={onRun} />
          {/* Sometimes the answer IS the diagram. */}
          <EvidencePanel pocId={pocId} questionId={q.id} canEdit={staff} />
          <Comments pocId={pocId} questionId={q.id} user={user} />
        </>
      )}
    </div>
  );
}

/** The answer, editable by whoever owes it -- customers included. It posts to
 *  the dedicated answer route, which can reach the answer and nothing else. */
function Answer({
  q, pocId, onRun,
}: {
  q: Question; pocId: string;
  onRun: (fn: () => Promise<unknown>) => Promise<void>;
}) {
  const [text, setText] = useState(q.answer);

  useEffect(() => setText(q.answer), [q.answer]);
  const dirty = text !== q.answer;

  return (
    <div className="stack">
      <div>
        <label>Answer</label>
        <textarea value={text} rows={3} onChange={(e) => setText(e.target.value)} />
      </div>
      <div className="row" style={{ gap: 8 }}>
        <button className="primary" disabled={!dirty && q.status === "answered"}
          onClick={() => onRun(() => api.answerQuestion(pocId, q.id, text, "answered"))}>
          {q.status === "answered" ? "Update answer" : "Save answer"}
        </button>
        {q.status === "answered" ? (
          <button onClick={() => onRun(() => api.answerQuestion(pocId, q.id, text, "open"))}>
            Reopen
          </button>
        ) : (
          <button onClick={() => onRun(() => api.answerQuestion(pocId, q.id, text, "deferred"))}>
            Defer
          </button>
        )}
        {q.status === "answered" && q.answered_by_name && (
          <span className="small muted">
            Answered by {q.answered_by_name}
            {q.answered_at ? ` on ${new Date(q.answered_at).toLocaleDateString()}` : ""}
          </span>
        )}
      </div>
    </div>
  );
}

function today() {
  return new Date().toISOString().slice(0, 10);
}
