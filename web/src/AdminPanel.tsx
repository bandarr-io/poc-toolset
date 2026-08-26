import { useEffect, useState } from "react";
import { api, LABEL, rolePillClass, type AdminUser, type OpenInvite, type POC, type Role } from "./api";
import { AuditSection } from "./AuditPanel";

/**
 * User management: the allowlist, the accounts, and password resets. This is
 * what lets an SA onboard a customer without anyone reaching for curl.
 */
export default function AdminPanel({ pocs, selfId }: { pocs: POC[]; selfId: string }) {
  const [users, setUsers] = useState<AdminUser[]>([]);
  const [invites, setInvites] = useState<OpenInvite[]>([]);
  const [err, setErr] = useState("");
  const [loading, setLoading] = useState(true);

  // invite form
  const [email, setEmail] = useState("");
  const [role, setRole] = useState<Role>("elastic_operator");
  const [pocId, setPocId] = useState("");

  // one reset link shown at a time; it is visible exactly once
  const [reset, setReset] = useState<{ email: string; url: string } | null>(null);

  const reload = () =>
    Promise.all([api.listUsers(), api.listInvites()])
      .then(([u, i]) => { setUsers(u); setInvites(i); });

  useEffect(() => {
    reload().catch((e) => setErr(e.message)).finally(() => setLoading(false));
  }, []);

  useEffect(() => {
    if (role === "customer_user" && !pocId && pocs.length) setPocId(pocs[0].id);
  }, [role, pocId, pocs]);

  async function run<T>(fn: () => Promise<T>) {
    setErr("");
    try {
      await fn();
      await reload();
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Something went wrong");
    }
  }

  async function submitInvite(e: React.FormEvent) {
    e.preventDefault();
    await run(() => api.invite(email.trim(), role, role !== "elastic_admin" && pocId ? pocId : undefined));
    setEmail("");
  }

  async function mintReset(u: AdminUser) {
    setErr("");
    try {
      const r = await api.createReset(u.id);
      setReset({ email: u.email, url: window.location.origin + r.path });
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Could not create the reset");
    }
  }

  if (loading) return <p className="muted">Loading…</p>;

  const pocName = (id: string | null) =>
    id ? (pocs.find((p) => p.id === id)?.customer_name ?? "unknown engagement") : "—";

  return (
    <>
      <h1>Admin</h1>
      {err && <div className="err">{err}</div>}

      {reset && (
        <div className="card" style={{ borderColor: "var(--accent)" }}>
          <div className="row">
            <div className="grow">
              <strong>Reset link for {reset.email}</strong>
              <p className="small muted" style={{ margin: "4px 0 8px" }}>
                Hand this to them directly — it is shown once, works once, and expires in 24 hours.
                It signs them out everywhere when used.
              </p>
              <code style={{ fontSize: 12, wordBreak: "break-all", userSelect: "all" }}>{reset.url}</code>
            </div>
            <button onClick={() => { void navigator.clipboard?.writeText(reset.url); }}>Copy</button>
            <button className="link" onClick={() => setReset(null)}>Dismiss</button>
          </div>
        </div>
      )}

      <h2>Invite someone</h2>
      <form className="card row" style={{ flexWrap: "wrap" }} onSubmit={submitInvite}>
        <input className="grow" style={{ minWidth: 220 }} type="email" placeholder="email@example.com"
          value={email} onChange={(e) => setEmail(e.target.value)} />
        <select style={{ width: 160 }} value={role} onChange={(e) => setRole(e.target.value as Role)}>
          <option value="elastic_operator">Operator</option>
          <option value="elastic_admin">Admin</option>
          <option value="elastic_viewer">Read-only (leadership)</option>
          <option value="customer_user">Customer</option>
        </select>
        {role !== "elastic_admin" && (
          <select style={{ width: 220 }} value={pocId} onChange={(e) => setPocId(e.target.value)}
            title={role === "customer_user"
              ? "Customers are pinned to exactly one engagement"
              : "Optional: the engagement this operator is joining for. More can be added from its Access tab."}>
            {role === "elastic_operator" && <option value="">No engagement yet</option>}
            {pocs.map((p) => <option key={p.id} value={p.id}>{p.customer_name}</option>)}
          </select>
        )}
        <button className="primary" disabled={!email.trim() || (role === "customer_user" && !pocId)}>
          Add to allowlist
        </button>
      </form>
      <p className="small muted">
        Only allowlisted addresses can create an account. Customers are pinned to
        one engagement; operators start in the one you pick (or none) and gain
        more from each engagement's Access tab. Read-only accounts see every
        engagement and Insights and can change nothing — for leadership.
      </p>

      {invites.length > 0 && (
        <>
          <h2>Open invites</h2>
          <div className="tablewrap">
            <table style={{ minWidth: 0 }}>
              <thead>
                <tr><th>Email</th><th style={{ width: 110 }}>Role</th><th style={{ width: 220 }}>Engagement</th><th style={{ width: 60 }} /></tr>
              </thead>
              <tbody>
                {invites.map((inv) => (
                  <tr key={inv.id}>
                    <td>{inv.email}</td>
                    <td><span className={rolePillClass(inv.role)}>{LABEL[inv.role]}</span></td>
                    <td className="muted">{pocName(inv.poc_id)}</td>
                    <td>
                      <div className="row" style={{ gap: 6, justifyContent: "flex-end" }}>
                        <CopyInviteButton email={inv.email} />
                        <button className="link danger" title="Revoke"
                          onClick={() => run(() => api.revokeInvite(inv.id))}>revoke</button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}

      <h2>Users</h2>
      <div className="tablewrap">
        <table style={{ minWidth: 0 }}>
          <thead>
            <tr>
              <th>Email</th><th>Name</th><th style={{ width: 124 }}>Role</th>
              <th style={{ width: 210 }}>Last sign-in</th><th style={{ width: 112 }}>Status</th>
              <th style={{ width: 200 }} />
            </tr>
          </thead>
          <tbody>
            {users.map((u) => (
              <tr key={u.id} style={{ opacity: u.status === "disabled" ? 0.5 : 1 }}>
                <td>{u.email}</td>
                <td className="muted">{u.display_name || "—"}</td>
                <td>
                  {u.id === selfId ? (
                    <span className={rolePillClass(u.role)} title="You cannot change your own role; ask another admin">
                      {LABEL[u.role]}
                    </span>
                  ) : (
                    <select
                      value={u.role} style={{ width: 110 }}
                      title="Changing a role takes effect on the person's next request. Customer accounts turned staff gain internal notes on their engagements -- and vice versa."
                      onChange={(e) => run(() => api.setUserRole(u.id, e.target.value as Role))}
                    >
                      <option value="elastic_admin">Admin</option>
                      <option value="elastic_operator">Operator</option>
                      <option value="elastic_viewer">Read-only</option>
                      <option value="customer_user">Customer</option>
                    </select>
                  )}
                </td>
                <td className="muted small" style={{ whiteSpace: "nowrap" }}>
                  {u.last_login_at ? new Date(u.last_login_at).toLocaleString() : "never"}
                </td>
                <td>
                  <span className={"pill status " + (u.status === "active" ? "ok" : "bad")}>{u.status}</span>
                </td>
                <td>
                  <div className="row" style={{ gap: 6, justifyContent: "flex-end" }}>
                    <button className="link" onClick={() => mintReset(u)}>reset password</button>
                    {u.id !== selfId && (
                      <button className="link danger"
                        onClick={() => run(() => api.setUserStatus(u.id, u.status === "active" ? "disabled" : "active"))}>
                        {u.status === "active" ? "disable" : "enable"}
                      </button>
                    )}
                  </div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <AuditSection pocs={pocs} />

    </>
  );
}


/** Copies a ready-to-send blurb so inviting someone is paste-into-email, not
 *  compose-from-scratch. The URL is wherever this page is being served from. */
function CopyInviteButton({ email }: { email: string }) {
  const [copied, setCopied] = useState(false);
  const text = [
    "You've been invited to Touchstone, the workspace we'll use to run this evaluation.",
    "",
    `1. Go to ${window.location.origin}`,
    `2. Choose Register and sign up with this email address: ${email}`,
    "3. Pick a password and you're in.",
    "",
    "You'll see the engagement scorecard, the requirements we're proving out, and the demo schedule. Questions — just reply here.",
  ].join("\n");
  return (
    <button className="link" title="Copy a ready-to-send invitation message"
      onClick={() => { void navigator.clipboard.writeText(text); setCopied(true); window.setTimeout(() => setCopied(false), 1500); }}>
      {copied ? "copied" : "copy invite"}
    </button>
  );
}
