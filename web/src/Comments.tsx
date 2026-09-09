import { useEffect, useState } from "react";
import ConfirmButton from "./ConfirmButton";
import { api, type Comment, type User } from "./api";

/**
 * A comment thread on one requirement or one question. Both sides read the
 * whole thread -- a shared source of truth that only half the room can read is
 * not one. Elastic prose the customer should not see belongs in
 * elastic_only_notes instead.
 */
export default function Comments({
  pocId, requirementId = "", questionId = "", user,
}: { pocId: string; requirementId?: string; questionId?: string; user: User }) {
  const [comments, setComments] = useState<Comment[]>([]);
  const [body, setBody] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");

  const reload = () =>
    api.listComments(pocId, { requirementId, questionId })
      .then(setComments).catch((e) => setErr(e.message));

  useEffect(() => { void reload(); }, [pocId, requirementId, questionId]);

  async function post() {
    if (!body.trim()) return;
    setBusy(true);
    setErr("");
    try {
      await api.addComment(pocId, requirementId, body, questionId);
      setBody("");
      await reload();
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Could not post");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div>
      <label>Discussion{comments.length > 0 && ` (${comments.length})`}</label>
      <p className="small muted" style={{ margin: "0 0 8px" }}>
        Visible to everyone on this engagement, including the customer.
      </p>
      {err && <div className="err">{err}</div>}

      {comments.map((c) => (
        <div key={c.id} style={{ borderLeft: "2px solid var(--border)", padding: "4px 0 4px 10px", marginBottom: 8 }}>
          <div className="small muted">
            <strong style={{ color: "var(--text)" }}>{c.author_name || c.author_email}</strong>
            {" · "}
            {new Date(c.created_at).toLocaleString()}
            {(c.author_id === user.id || user.role === "elastic_admin") && (
              <ConfirmButton className="link danger"
                onConfirm={() => api.deleteComment(pocId, c.id).then(reload)}>
                delete
              </ConfirmButton>
            )}
          </div>
          <div style={{ whiteSpace: "pre-wrap" }}>{c.body}</div>
        </div>
      ))}

      <div className="row" style={{ alignItems: "flex-end", gap: 8 }}>
        <textarea
          className="grow" style={{ minHeight: 44 }} placeholder="Add a comment…"
          value={body} onChange={(e) => setBody(e.target.value)}
          onKeyDown={(e) => {
            // Enter posts; Shift+Enter is a newline. Comments are usually one line.
            if (e.key === "Enter" && !e.shiftKey) { e.preventDefault(); void post(); }
          }}
        />
        <button className="primary" disabled={busy || !body.trim()} onClick={post}>Post</button>
      </div>
    </div>
  );
}
