import { useState } from "react";
import { api } from "./api";

/** The landing page for a one-time reset link. Reachable signed out. */
export default function ResetPage({ token, onDone }: { token: string; onDone: () => void }) {
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState<string | null>(null);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    if (password !== confirm) {
      setErr("The passwords do not match.");
      return;
    }
    setBusy(true);
    setErr("");
    try {
      const r = await api.consumeReset(token, password);
      setDone(r.email);
    } catch (x) {
      setErr(x instanceof Error ? x.message : "Something went wrong");
    } finally {
      setBusy(false);
    }
  }

  if (done) {
    return (
      <div className="auth">
        <h1>POC Toolset</h1>
        <div className="card stack">
          <p>Password set for <strong>{done}</strong>. Sign in with it now.</p>
          <button className="primary" onClick={onDone}>Go to sign in</button>
        </div>
      </div>
    );
  }

  return (
    <div className="auth">
      <h1>POC Toolset</h1>
      <p className="muted small">Choose a new password.</p>
      <form className="card stack" onSubmit={submit}>
        {err && <div className="err">{err}</div>}
        <div>
          <label htmlFor="pw">New password</label>
          <input id="pw" type="password" required minLength={12} autoComplete="new-password"
            value={password} onChange={(e) => setPassword(e.target.value)} />
          <div className="small muted" style={{ marginTop: 4 }}>
            At least 12 characters. A passphrase beats complexity rules.
          </div>
        </div>
        <div>
          <label htmlFor="pw2">Confirm</label>
          <input id="pw2" type="password" required minLength={12} autoComplete="new-password"
            value={confirm} onChange={(e) => setConfirm(e.target.value)} />
        </div>
        <button className="primary" disabled={busy}>{busy ? "Working…" : "Set password"}</button>
      </form>
    </div>
  );
}
