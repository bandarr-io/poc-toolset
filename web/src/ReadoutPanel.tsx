import { useCallback, useEffect, useState } from "react";
import { api, LABEL, type POC, type Scorecard as SC } from "./api";

/**
 * Readout mode: the scorecard as a full-screen presentation surface for QBRs
 * and exec readouts. Developer Blue full-bleed -- the brand's one bold
 * section -- with the verdict, the funnel, and the per-section bars big
 * enough for the back of the room. Esc or the corner button exits.
 */
export function ReadoutPanel({ pocId, onExit }: { pocId: string; onExit: () => void }) {
  const [poc, setPOC] = useState<POC | null>(null);
  const [sc, setSC] = useState<SC | null>(null);
  const [hasLogo, setHasLogo] = useState(false);

  const reload = useCallback(() => {
    api.getPOC(pocId).then(setPOC).catch(() => {});
    api.scorecard(pocId).then(setSC).catch(() => {});
  }, [pocId]);

  useEffect(() => {
    reload();
    // Live: confirmations made in the room appear without touching the laptop.
    const t = window.setInterval(reload, 5000);
    return () => window.clearInterval(t);
  }, [reload]);

  useEffect(() => {
    fetch(`/api/pocs/${pocId}/logo`, { method: "GET", credentials: "same-origin" })
      .then((r) => setHasLogo(r.ok)).catch(() => {});
    const esc = (e: KeyboardEvent) => { if (e.key === "Escape") onExit(); };
    window.addEventListener("keydown", esc);
    return () => window.removeEventListener("keydown", esc);
  }, [pocId, onExit]);

  if (!poc || !sc) return <div className="readout"><p className="muted">Loading…</p></div>;

  const t = sc.totals;
  const u = sc.universal;
  const verdictTone = u.verdict === "pass" ? "ok" : u.verdict === "fail" ? "bad" : "warn";
  const verdictText =
    u.verdict === "pass" ? "PASS" :
    u.verdict === "fail" ? "NOT MET" :
    u.verdict === "pending" ? `${u.confirmed} OF ${u.total} DECIDING REQUIREMENTS CONFIRMED` :
    "NO DECIDING REQUIREMENTS SET";

  return (
    <div className="readout">
      <button className="readout-exit" onClick={onExit} title="Exit (Esc)">✕</button>

      <header className="readout-head">
        {hasLogo && <img src={`/api/pocs/${pocId}/logo`} alt="" />}
        <div>
          <div className="readout-kicker">Proof-of-concept evaluation</div>
          <h1>{poc.customer_name}</h1>
        </div>
      </header>

      <div className={`readout-verdict ${verdictTone}`}>{verdictText}</div>

      <div className="readout-stats">
        <div><span>{t.requirements}</span>Requirements</div>
        <div><span>{t.fit_meets}</span>Elastic meets</div>
        <div><span>{t.demonstrated}</span>Demonstrated</div>
        <div><span>{t.confirmed}</span>Customer confirmed</div>
        {t.rejected > 0 && <div className="bad"><span>{t.rejected}</span>Rejected</div>}
      </div>

      <div className="readout-sections">
        {sc.sections.map((s) => (
          <div className="readout-section" key={s.name}>
            <div className="row">
              <span className="grow">{s.name}</span>
              <span className="readout-frac">{s.confirmed} / {s.total} confirmed</span>
            </div>
            <div className="readout-bar">
              <div className="shown" style={{ width: `${s.total ? (100 * s.demonstrated) / s.total : 0}%` }} />
              <div className="agreed" style={{ width: `${s.total ? (100 * s.confirmed) / s.total : 0}%` }} />
            </div>
          </div>
        ))}
      </div>

      <footer className="readout-foot">
        <span><i className="dot shown" /> demonstrated</span>
        <span><i className="dot agreed" /> customer confirmed</span>
        <span className="grow" />
        <span>{LABEL[poc.status] ?? poc.status} · updates live</span>
      </footer>
    </div>
  );
}
