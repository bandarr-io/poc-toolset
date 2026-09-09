import { useEffect, useState } from "react";
import { api, type Requirement, type Section } from "./api";

/**
 * The walkthrough for a young engagement: the build steps as a live
 * checklist, each with its done-state read from the real data and a link to
 * where it happens. Disappears on its own once the engagement is genuinely
 * running (requirements, a demo, and a customer all exist), or when
 * dismissed. Staff only.
 */
export function GettingStarted({ pocId, sections, requirements }: {
  pocId: string; sections: Section[]; requirements: Requirement[];
}) {
  const [useCases, setUseCases] = useState(0);
  const [demos, setDemos] = useState(0);
  const [customers, setCustomers] = useState(0);
  const [loaded, setLoaded] = useState(false);
  const [dismissed, setDismissed] = useState(() => {
    try { return localStorage.getItem(`pocd-gs-${pocId}`) === "1"; } catch { return false; }
  });

  useEffect(() => {
    Promise.all([
      api.listUseCases(pocId).then((u) => setUseCases(u.length)).catch(() => {}),
      api.listMeetings(pocId)
        .then((ms) => setDemos(ms.filter((m) => m.kind === "demo").length))
        .catch(() => {}),
      api.listMembers(pocId)
        .then((m) => setCustomers(m.filter((x) => x.role === "customer_user").length))
        .catch(() => {}),
    ]).finally(() => setLoaded(true));
  }, [pocId]);

  const hasReqs = requirements.length > 0;
  const hasKey = requirements.some((r) => r.is_universal);
  const done = hasReqs && hasKey && demos > 0 && customers > 0;
  if (!loaded || dismissed || done) return null;

  const go = (tab: string) => { window.location.hash = `/pocs/${pocId}/${tab}`; };
  const Step = ({ ok, label, detail, tab, action }: {
    ok: boolean; label: string; detail: string; tab?: string; action?: () => void;
  }) => (
    <div className="row small" style={{ padding: "4px 0", alignItems: "baseline" }}>
      <span className={"pill " + (ok ? "ok" : "")} style={{ flexShrink: 0, minWidth: 26, textAlign: "center" }}>
        {ok ? "✓" : "·"}
      </span>
      <span className="grow">
        <strong>{label}</strong> <span className="muted">{detail}</span>
      </span>
      {!ok && (tab || action) && (
        <button className="link" onClick={action ?? (() => go(tab!))}>go</button>
      )}
    </div>
  );

  return (
    <div className="card" style={{ marginBottom: 16, borderLeft: "3px solid var(--accent)" }}>
      <div className="row">
        <h2 className="grow" style={{ margin: 0 }}>Getting this engagement running</h2>
        <button className="link" title="Hide this checklist for this engagement"
          onClick={() => { setDismissed(true); try { localStorage.setItem(`pocd-gs-${pocId}`, "1"); } catch { /* ignore */ } }}>
          dismiss
        </button>
      </div>
      <p className="muted small" style={{ marginTop: 4 }}>
        Checks itself off as the engagement takes shape, then gets out of the way.
      </p>
      <Step ok={sections.length > 0} label="Structure the scorecard."
        detail="Sections group requirements by capability area — add them right on the Requirements tab, or skip ahead: a Template or ✨ Draft from document creates them for you." tab="requirements" />
      <Step ok={hasReqs} label="Add the requirements."
        detail="What the customer needs proven, one testable row each." tab="requirements" />
      <Step ok={hasKey} label="Mark the Key Reqs."
        detail="The few requirements that decide pass/fail. Tick the Key Req column — the verdict is computed from these alone." tab="requirements" />
      <Step ok={useCases > 0} label="Capture use cases (optional)."
        detail="The end-to-end workflows the requirements add up to." tab="usecases" />
      <Step ok={demos > 0} label="Schedule the first demo."
        detail="Tie it to the requirements it will cover; delivering it stamps them demonstrated." tab="timeline" />
      <Step ok={customers > 0} label="Invite the customer."
        detail="From the Admin page — their invite pins them to this engagement, and they confirm what they see."
        action={() => { window.location.hash = "/admin"; }} />
    </div>
  );
}
