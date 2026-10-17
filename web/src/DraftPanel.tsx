import { useEffect, useRef, useState } from "react";
import { api, type DraftEvidence, type DraftProposal, type Requirement, type Section } from "./api";

/**
 * Draft-from-document: paste customer prose, get a PROPOSED plan back, and
 * accept the rows you want. Nothing lands until you accept -- every accepted
 * row goes through the normal create APIs, so the copilot can suggest but
 * only a person can author.
 */
export function DraftPanel({ pocId, sections, onAccepted }: {
  pocId: string; sections: Section[]; onAccepted: () => void;
}) {
  const [enabled, setEnabled] = useState(false);
  const [open, setOpen] = useState(false);
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const [prop, setProp] = useState<DraftProposal | null>(null);
  const fileRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    api.aiStatus().then((s) => setEnabled(s.enabled)).catch(() => {});
  }, []);
  if (!enabled) return null;

  async function draftFile(file: File | undefined | null) {
    if (!file) return;
    setBusy(true); setErr(""); setProp(null);
    try {
      const p = await api.aiDraftFile(pocId, file);
      setProp(p);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Drafting failed");
    } finally {
      setBusy(false);
      if (fileRef.current) fileRef.current.value = "";
    }
  }

  async function draft() {
    setBusy(true); setErr(""); setProp(null);
    try {
      const p = await api.aiDraft(pocId, text);
      setProp(p);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Drafting failed");
    } finally {
      setBusy(false);
    }
  }

  if (!open) {
    return (
      <button onClick={() => setOpen(true)}
        title="Paste an RFP section or call notes; the copilot proposes requirements for your review">
        ✨ Draft from document
      </button>
    );
  }

  return (
    <div className="card" style={{ marginBottom: 16 }}>
      <div className="row">
        <h2 className="grow" style={{ margin: 0 }}>Draft from document</h2>
        <button onClick={() => { setOpen(false); setProp(null); }}>Close</button>
      </div>
      <p className="muted small">
        Paste customer prose — or upload the document itself: PDF, Excel
        (.xlsx/.xlsm), Word, CSV, or plain text. The copilot proposes a plan;
        nothing is added until you accept it.
      </p>
      {err && <div className="err">{err}</div>}
      {!prop ? (
        <>
          <div
            onDragOver={(e) => e.preventDefault()}
            onDrop={(e) => { e.preventDefault(); void draftFile(e.dataTransfer.files?.[0]); }}
          >
            <textarea rows={8} style={{ width: "100%" }} value={text}
              placeholder="Paste the source text here — or drop a file anywhere in this panel…"
              onChange={(e) => setText(e.target.value)} />
            <div className="row" style={{ marginTop: 8, flexWrap: "wrap" }}>
              <button className="primary" disabled={busy || text.trim().length < 40} onClick={draft}>
                {busy ? "Drafting… (this can take a minute)" : "Draft from text"}
              </button>
              <button disabled={busy} onClick={() => fileRef.current?.click()}>
                {busy ? "Working…" : "Upload a document"}
              </button>
              <input ref={fileRef} type="file" style={{ display: "none" }}
                accept=".pdf,.xlsx,.xlsm,.docx,.csv,.tsv,.txt,.md"
                onChange={(e) => void draftFile(e.target.files?.[0])} />
            </div>
          </div>
        </>
      ) : (
        <ProposalReview pocId={pocId} sections={sections} proposal={prop}
          onDone={() => { setProp(null); setText(""); setOpen(false); onAccepted(); }}
          onCancel={() => setProp(null)} cancelLabel="Start over" />
      )}
    </div>
  );
}

/**
 * The review half of every draft: tick the rows you want, and accept them
 * through the normal create APIs. Shared by the document draft and the
 * transcript draft. When a row carries evidence (the transcript draft), the
 * quotes are written to the requirement's Elastic-only notes -- they are
 * verbatim customer speech from a recording, which is not for the customer
 * record -- and a quote the server could not find in its transcript is
 * flagged, so the SA checks it before relying on it.
 */
export function ProposalReview({ pocId, sections, proposal, onDone, onCancel, cancelLabel }: {
  pocId: string; sections: Section[]; proposal: DraftProposal;
  onDone: () => void; onCancel: () => void; cancelLabel: string;
}) {
  const [picked, setPicked] = useState<Record<string, boolean>>(() => {
    const all: Record<string, boolean> = {};
    proposal.sections.forEach((s, si) => s.requirements.forEach((_, ri) => { all[`r${si}.${ri}`] = true; }));
    (proposal.use_cases ?? []).forEach((_, ui) => { all[`u${ui}`] = true; });
    return all;
  });
  const [accepting, setAccepting] = useState(false);
  const [err, setErr] = useState("");
  const prop = proposal;
  const keys = [
    ...prop.sections.flatMap((s, si) => s.requirements.map((_, ri) => `r${si}.${ri}`)),
    ...(prop.use_cases ?? []).map((_, ui) => `u${ui}`),
  ];
  const allPicked = keys.length > 0 && keys.every((k) => picked[k]);
  const setAll = (on: boolean) => setPicked(Object.fromEntries(keys.map((k) => [k, on])));

  async function accept() {
    if (!prop) return;
    setAccepting(true); setErr("");
    try {
      // Existing sections are matched by name so drafting into a started
      // engagement extends it instead of duplicating structure.
      const byName = new Map(sections.map((s) => [s.name.trim().toLowerCase(), s.id]));
      for (const [si, sec] of prop.sections.entries()) {
        const wanted = sec.requirements.filter((_, ri) => picked[`r${si}.${ri}`]);
        if (wanted.length === 0) continue;
        let secID = byName.get(sec.name.trim().toLowerCase());
        if (!secID) {
          const created = await api.createSection(pocId, sec.name, sections.length + 50 + si);
          secID = created.id;
          byName.set(sec.name.trim().toLowerCase(), secID);
        }
        for (const r of wanted) {
          const row = await api.createRequirement(pocId, secID, r.capability);
          await api.updateRequirement(pocId, row.id, {
            description: r.description,
            priority: (r.priority || "unset") as Requirement["priority"],
            is_universal: r.key_requirement,
            ...(r.evidence?.length ? { elastic_only_notes: evidenceNote(r.evidence) } : {}),
          });
        }
      }
      for (const [ui, uc] of (prop.use_cases ?? []).entries()) {
        if (picked[`u${ui}`]) await api.createUseCase(pocId, { name: uc.name, poc_example: uc.description });
      }
      onDone();
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Could not add the selected rows");
    } finally {
      setAccepting(false);
    }
  }

  return (
    <>
      {err && <div className="err">{err}</div>}
      {prop.sections.length === 0 && (prop.use_cases ?? []).length === 0 && (
        <p className="muted small">The copilot found nothing new to propose.</p>
      )}
      {keys.length > 1 && (
        <div className="row small" style={{ marginBottom: 8 }}>
          <button className="link" onClick={() => setAll(!allPicked)}>
            {allPicked ? "Select none" : "Select all"}
          </button>
          <span className="muted">{Object.values(picked).filter(Boolean).length} of {keys.length} selected</span>
        </div>
      )}
      {prop.sections.map((sec, si) => (
        <div key={si} style={{ marginBottom: 10 }}>
          <div className="small" style={{ fontWeight: 650, marginBottom: 4 }}>
            {sec.name}
            {!sections.some((s) => s.name.trim().toLowerCase() === sec.name.trim().toLowerCase()) &&
              <span className="muted"> (new section)</span>}
          </div>
          {sec.requirements.map((r, ri) => (
            <label className="row small" key={ri} style={{ alignItems: "baseline", padding: "2px 0" }}>
              <input type="checkbox" style={{ width: "auto" }}
                checked={!!picked[`r${si}.${ri}`]}
                onChange={(e) => setPicked((p) => ({ ...p, [`r${si}.${ri}`]: e.target.checked }))} />
              <span className="grow">
                <strong>{r.capability}</strong>
                {r.key_requirement && <span className="pill warn" style={{ marginLeft: 6 }}>KEY?</span>}
                <span className="muted"> · {r.priority}</span>
                {r.description && <div className="muted">{r.description}</div>}
                <EvidenceList evidence={r.evidence} />
              </span>
            </label>
          ))}
        </div>
      ))}
      {(prop.use_cases ?? []).length > 0 && (
        <div style={{ marginBottom: 10 }}>
          <div className="small" style={{ fontWeight: 650, marginBottom: 4 }}>Use cases</div>
          {(prop.use_cases ?? []).map((uc, ui) => (
            <label className="row small" key={ui} style={{ alignItems: "baseline", padding: "2px 0" }}>
              <input type="checkbox" style={{ width: "auto" }} checked={!!picked[`u${ui}`]}
                onChange={(e) => setPicked((p) => ({ ...p, [`u${ui}`]: e.target.checked }))} />
              <span className="grow"><strong>{uc.name}</strong>
                {uc.description && <div className="muted">{uc.description}</div>}
                <EvidenceList evidence={uc.evidence} /></span>
            </label>
          ))}
        </div>
      )}
      <div className="row">
        <button className="primary" disabled={accepting} onClick={accept}>
          {accepting ? "Adding…" : `Add ${Object.values(picked).filter(Boolean).length} selected`}
        </button>
        <button onClick={onCancel}>{cancelLabel}</button>
      </div>
    </>
  );
}

function EvidenceList({ evidence }: { evidence?: DraftEvidence[] }) {
  if (!evidence?.length) return null;
  return (
    <ul className="evidence">
      {evidence.map((e, i) => (
        <li key={i}>
          <span className="muted">{[e.call_date, e.call_name].filter(Boolean).join(" · ")}: </span>
          “{e.quote}”
          {!e.verified && (
            <span className="pill bad" style={{ marginLeft: 6 }}
              title="This quote was not found word for word in the transcript. Check it before relying on it.">
              NOT FOUND
            </span>
          )}
        </li>
      ))}
    </ul>
  );
}

// evidenceNote is the plain-text provenance written to Elastic-only notes.
function evidenceNote(evidence: DraftEvidence[]): string {
  const lines = evidence.map((e) => {
    const where = [e.call_date, e.call_name].filter(Boolean).join(" ");
    return `- ${where}: "${e.quote}"${e.verified ? "" : " (not found verbatim in the transcript; check it)"}`;
  });
  return "Drafted from call transcripts in Twenty.\n" + lines.join("\n");
}
