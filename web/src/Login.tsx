import { useEffect, useState } from "react";
import { api } from "./api";

/**
 * Registration is allowlist-gated on the server, so this form offers it openly:
 * an address that has not been invited is refused regardless.
 */
export default function Login({ onSignedIn }: { onSignedIn: () => void }) {
  const [mode, setMode] = useState<"login" | "register">("login");
  const [forgot, setForgot] = useState<"idle" | "sending" | "sent">("idle");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [name, setName] = useState("");
  const [err, setErr] = useState(() => {
    // A failed SSO round-trip lands back here with the reason in the query.
    const sso = new URLSearchParams(window.location.search).get("sso_error");
    if (sso) window.history.replaceState(null, "", window.location.pathname + window.location.hash);
    return sso ?? "";
  });
  const [busy, setBusy] = useState(false);
  const [googleEnabled, setGoogleEnabled] = useState(false);

  useEffect(() => {
    api.authMethods().then((m) => setGoogleEnabled(m.google)).catch(() => {});
  }, []);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setErr("");
    setBusy(true);
    try {
      if (mode === "register") {
        await api.register(email, password, name);
      }
      await api.login(email, password);
      onSignedIn();
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Something went wrong");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="auth">
      <img src="/touchstone.png" alt="" style={{ width: 72, height: 72, display: "block", margin: "0 auto 10px" }} />
      <h1 style={{ textAlign: "center" }}>Touchstone</h1>
      <p className="muted small" style={{ textAlign: "center" }}>
        {mode === "login"
          ? "Sign in to continue."
          : "Your address must already have been invited by an administrator."}
      </p>
      <form className="card stack" onSubmit={submit}>
        {err && <div className="err">{err}</div>}
        {googleEnabled && mode === "login" && (
          <>
            <a className="button-link" style={{ textAlign: "center" }} href="/api/auth/google/start">
              Sign in with Google
            </a>
            <div className="small muted" style={{ textAlign: "center" }}>
              or with a password
            </div>
          </>
        )}
        {mode === "register" && (
          <div>
            <label htmlFor="name">Name</label>
            <input id="name" value={name} onChange={(e) => setName(e.target.value)} />
          </div>
        )}
        <div>
          <label htmlFor="email">Email</label>
          <input
            id="email" type="email" autoComplete="username" required
            value={email} onChange={(e) => setEmail(e.target.value)}
          />
        </div>
        <div>
          <label htmlFor="password">Password</label>
          <input
            id="password" type="password" required minLength={12}
            autoComplete={mode === "login" ? "current-password" : "new-password"}
            value={password} onChange={(e) => setPassword(e.target.value)}
          />
          {mode === "register" && (
            <div className="small muted" style={{ marginTop: 4 }}>
              At least 12 characters. A passphrase beats complexity rules.
            </div>
          )}
        </div>
        <button className="primary" disabled={busy}>
          {busy ? "Working…" : mode === "login" ? "Sign in" : "Create account"}
        </button>
        <button
          type="button" className="link"
          onClick={() => { setMode(mode === "login" ? "register" : "login"); setErr(""); }}
        >
          {mode === "login" ? "I was invited — create my account" : "I already have an account"}
        </button>
        {mode === "login" && (
          <button type="button" className="link" disabled={forgot === "sending"}
            onClick={async () => {
              if (!email.trim()) { setErr("Enter your email address first, then choose Forgot password."); return; }
              setErr(""); setForgot("sending");
              try {
                await api.forgotPassword(email.trim());
              } catch { /* the endpoint answers the same either way */ }
              setForgot("sent");
            }}>
            {forgot === "sent" ? "If that address has an account, a reset link is on its way."
              : forgot === "sending" ? "Sending…" : "Forgot password?"}
          </button>
        )}
      </form>
    </div>
  );
}
