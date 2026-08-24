import { Component, type ReactNode } from "react";

/**
 * The last line of defense: a component crash renders an apology and a
 * reload button instead of a blank page, and reports itself to the server
 * log so crashes are heard about, not discovered.
 */
export class ErrorBoundary extends Component<{ children: ReactNode }, { err: Error | null }> {
  state = { err: null as Error | null };

  static getDerivedStateFromError(err: Error) {
    return { err };
  }

  componentDidCatch(err: Error, info: { componentStack?: string | null }) {
    reportClientError(`render: ${err.message}`, (info.componentStack ?? "").slice(0, 1500));
  }

  render() {
    if (!this.state.err) return this.props.children;
    return (
      <div style={{ maxWidth: 480, margin: "80px auto", padding: 24, textAlign: "center" }}>
        <h1 style={{ fontSize: 20 }}>Something broke on this screen</h1>
        <p className="muted">
          The error has been reported. Reloading usually clears it — your data
          is on the server and is not affected.
        </p>
        <button className="primary" onClick={() => window.location.reload()}>Reload</button>
      </div>
    );
  }
}

// One report per distinct message per session -- a render loop or a flaky
// network must not turn into a log flood.
const reported = new Set<string>();

export function reportClientError(message: string, detail = "") {
  if (reported.has(message) || reported.size > 20) return;
  reported.add(message);
  try {
    void fetch("/api/client-error", {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        message: message.slice(0, 500),
        detail: detail.slice(0, 1500),
        url: window.location.href.slice(0, 300),
        ua: navigator.userAgent.slice(0, 200),
      }),
    });
  } catch { /* reporting must never throw */ }
}

// Uncaught errors and rejections outside React render also get reported.
export function installErrorReporting() {
  window.addEventListener("error", (e) => {
    reportClientError(`uncaught: ${e.message}`, `${e.filename}:${e.lineno}`);
  });
  window.addEventListener("unhandledrejection", (e) => {
    reportClientError(`unhandled rejection: ${String(e.reason).slice(0, 300)}`);
  });
}
