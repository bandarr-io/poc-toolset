import { useEffect, useMemo, useRef, useState } from "react";
import ConfirmButton from "./ConfirmButton";
import {
  api, ApiError, LABEL,
  type Requirement, type Section, type UseCase, type UseCaseInput,
} from "./api";

/**
 * Use cases are the stories -- one per customer team, usually -- that the
 * scored requirements exist to back up. The list stays collapsed (one line per
 * story, with its link back to the score); the editor opens one at a time.
 */
/** "1.0" ≡ [1]; "1.1.2" ≡ [1,1,2]; null when any segment is non-numeric. */
function refSegments(ref: string): number[] | null {
  const parts = ref.trim().split(".");
  const segs: number[] = [];
  for (const p of parts) {
    if (!/^\d+$/.test(p)) return null;
    segs.push(parseInt(p, 10));
  }
  if (segs.length > 1 && segs[segs.length - 1] === 0) segs.pop();
  return segs;
}

/** Next top-level ref: one past the highest family in use, spelled "N.0". */
function nextTopRef(ucs: UseCase[]): string {
  let max = 0;
  for (const uc of ucs) {
    const segs = refSegments(uc.ref);
    if (segs && segs.length >= 1) max = Math.max(max, segs[0]);
  }
  return `${max + 1}.0`;
}

/** Next child ref under a parent: "1.0"→"1.1", "1.1"→"1.1.1", up to 4 segments. */
function nextChildRef(parent: UseCase, ucs: UseCase[]): string | null {
  const p = refSegments(parent.ref);
  if (!p || p.length >= 4) return null;
  let max = 0;
  for (const uc of ucs) {
    const segs = refSegments(uc.ref);
    if (segs && segs.length === p.length + 1 && p.every((v, i) => segs[i] === v)) {
      max = Math.max(max, segs[segs.length - 1]);
    }
  }
  return [...p, max + 1].join(".");
}

export default function UseCasesPanel({
  pocId, canEdit, requirements, sections,
}: {
  pocId: string; canEdit: boolean;
  requirements: Requirement[]; sections: Section[];
}) {
  const [ucs, setUCs] = useState<UseCase[]>([]);
  const [open, setOpen] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [err, setErr] = useState("");
  const focusNew = useRef<string | null>(null);

  const reload = () => api.listUseCases(pocId).then(setUCs);
  useEffect(() => {
    reload().catch((e) => setErr(e.message)).finally(() => setLoading(false));
  }, [pocId]);

  const reqByID = useMemo(() => {
    const m = new Map<string, Requirement>();
    for (const r of requirements) m.set(r.id, r);
    return m;
  }, [requirements]);

  async function addSub(parent: UseCase) {
    const ref = nextChildRef(parent, ucs);
    if (!ref) return;
    setErr("");
    try {
      const uc = await api.createUseCase(pocId, {
        name: "New sub-point", ref, position: parent.position,
      });
      focusNew.current = uc.id;
      setOpen(uc.id);
      await reload();
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Could not add sub-point");
    }
  }

  async function add() {
    setErr("");
    try {
      const uc = await api.createUseCase(pocId, {
        name: "New use case",
        ref: nextTopRef(ucs),
        position: ucs.length,
      });
      focusNew.current = uc.id;
      setOpen(uc.id);
      await reload();
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Could not add use case");
    }
  }

  if (loading) return <p className="muted">Loading…</p>;

  return (
    <>
      {err && <div className="err">{err}</div>}

      {ucs.length === 0 ? (
        <div className="card">
          <p style={{ marginTop: 0 }}>
            A use case is the story you tell one customer team — why Elastic fits
            their world, and what you will show them to prove it. The requirements
            are the score; use cases are the narrative that makes the score land.
          </p>
          <p className="small muted">
            A good starting shape is one use case per team on the Teams tab.
            Link each one to the requirements it exercises and the customer
            report will show the story next to its confirmations.
          </p>
          {canEdit && <button className="primary" onClick={add}>Write the first use case</button>}
        </div>
      ) : (
        <>
          {canEdit && (
            <div className="row" style={{ marginBottom: 14 }}>
              <button className="primary" onClick={add}>+ Add use case</button>
              <span className="small muted">One per customer team is the usual shape.</span>
            </div>
          )}
          {ucs.map((uc) => (
            <UseCaseCard
              key={uc.id} uc={uc} pocId={pocId} canEdit={canEdit}
              requirements={requirements} sections={sections} reqByID={reqByID}
              open={open === uc.id}
              autoFocus={focusNew.current === uc.id}
              onFocused={() => { focusNew.current = null; }}
              onToggle={() => setOpen(open === uc.id ? null : uc.id)}
              onAddSub={() => addSub(uc)}
              onChanged={reload}
            />
          ))}
        </>
      )}
    </>
  );
}

function UseCaseCard({
  uc, pocId, canEdit, requirements, sections, reqByID, open, autoFocus,
  onFocused, onToggle, onAddSub, onChanged,
}: {
  uc: UseCase; pocId: string; canEdit: boolean;
  requirements: Requirement[]; sections: Section[];
  reqByID: Map<string, Requirement>;
  open: boolean; autoFocus: boolean;
  onFocused: () => void; onToggle: () => void; onAddSub: () => void;
  onChanged: () => Promise<unknown>;
}) {
  const nameRef = useRef<HTMLInputElement>(null);
  const [filter, setFilter] = useState("");
  const [promoted, setPromoted] = useState(false);

  useEffect(() => {
    if (open && autoFocus) {
      nameRef.current?.focus();
      nameRef.current?.select();
      onFocused();
    }
  }, [open, autoFocus, onFocused]);

  const linked = uc.requirement_ids
    .map((id) => reqByID.get(id))
    .filter((r): r is Requirement => !!r);
  const confirmed = linked.filter((r) => r.customer_confirmation === "confirmed").length;
  const rejected = linked.filter((r) => r.customer_confirmation === "rejected").length;

  const [conflict, setConflict] = useState("");
  // An update replaces every writable field, so each edit resends all of them
  // with the one change applied. Only the writable ones: the server rejects
  // unknown fields, and a UseCase also carries id, depth, requirement_ids, and
  // updated_at, which it does not accept.
  const save = (edit: Partial<UseCaseInput>) => {
    const next = { ...uc, ...edit };
    return api.updateUseCase(pocId, uc.id, {
      ref: next.ref,
      name: next.name,
      elastic_feature_alignment: next.elastic_feature_alignment,
      poc_example: next.poc_example,
      additional_notes: next.additional_notes,
      position: next.position,
      expected_updated_at: uc.updated_at,
    }).then(onChanged).catch((e) => {
      if (e instanceof ApiError && e.status === 409) {
        setConflict("Someone else edited this use case — refreshed with their version.");
        void onChanged();
      } else {
        setConflict(e instanceof Error ? e.message : "Could not save");
      }
    });
  };

  return (
    <div className="card" style={{ padding: open ? 24 : "12px 24px" }}>
      {/* Collapsed row: the story and its score, one line. */}
      <div className="row" style={{ cursor: "pointer", paddingLeft: uc.depth * 22 }} onClick={onToggle}>
        <button className="link" onClick={(e) => { e.stopPropagation(); onToggle(); }}>
          {open ? "▾" : "▸"}
        </button>
        <span className="muted small" style={{ width: 44 }}>{uc.ref}</span>
        <strong className="grow" style={uc.depth > 0 ? { fontWeight: 400 } : undefined}>{uc.name}</strong>
        {linked.length === 0 ? (
          <span className="pill">no requirements linked</span>
        ) : (
          <>
            <span className={"pill " + (confirmed === linked.length ? "ok" : "")}>
              {confirmed} / {linked.length} confirmed
            </span>
            {rejected > 0 && <span className="pill bad">{rejected} rejected</span>}
          </>
        )}
      </div>

      {open && (
        <div className="stack" style={{ marginTop: 16 }}>
          {conflict && <div className="err">{conflict}</div>}
          <div className="row">
            <div style={{ width: 110 }}>
              <label>Ref</label>
              <input defaultValue={uc.ref} readOnly={!canEdit}
                title="Dotted refs nest: 1.0 is a story, 1.1 a sub-point beneath it, 1.1.1 beneath that."
                onBlur={(e) => e.target.value !== uc.ref && save({ ref: e.target.value })} />
            </div>
            <div className="grow">
              <label>Team / story name</label>
              <input ref={nameRef} defaultValue={uc.name} readOnly={!canEdit}
                placeholder="e.g. CSIRT"
                onBlur={(e) => e.target.value !== uc.name && save({ name: e.target.value })} />
            </div>
          </div>

          <div>
            <label>Why Elastic fits — the story for this team</label>
            <textarea defaultValue={uc.elastic_feature_alignment} readOnly={!canEdit}
              style={{ minHeight: 110 }}
              placeholder="The features that matter to this team, and why they beat the status quo…"
              onBlur={(e) => e.target.value !== uc.elastic_feature_alignment &&
                save({ elastic_feature_alignment: e.target.value })} />
          </div>
          <div>
            <label>The proof — what we will show in the demo</label>
            <textarea defaultValue={uc.poc_example} readOnly={!canEdit}
              placeholder="The concrete walkthrough that makes the story credible…"
              onBlur={(e) => e.target.value !== uc.poc_example && save({ poc_example: e.target.value })} />
          </div>
          <div>
            <label>Additional notes</label>
            <textarea defaultValue={uc.additional_notes} readOnly={!canEdit}
              onBlur={(e) => e.target.value !== uc.additional_notes &&
                save({ additional_notes: e.target.value })} />
          </div>

          <div>
            <label>
              Requirements this story exercises
              {linked.length > 0 && ` — ${confirmed} of ${linked.length} confirmed`}
            </label>
            <p className="small muted" style={{ margin: "0 0 8px" }}>
              The customer report prints these under the story with their
              confirmation state, so the narrative carries its own evidence.
            </p>
            {requirements.length === 0 ? (
              <p className="muted small">No requirements in this engagement yet.</p>
            ) : (
              <>
                {requirements.length > 8 && (
                  <input placeholder="Filter requirements…" value={filter}
                    onChange={(e) => setFilter(e.target.value)}
                    style={{ marginBottom: 8 }} />
                )}
                <div style={{ maxHeight: 280, overflowY: "auto", border: "1px solid var(--border)", borderRadius: "var(--radius)", padding: 10 }}>
                  {sections.map((sec) => {
                    const rows = requirements.filter((r) =>
                      r.section_id === sec.id &&
                      (!filter || r.capability.toLowerCase().includes(filter.toLowerCase())));
                    if (rows.length === 0) return null;
                    return (
                      <div key={sec.id} style={{ marginBottom: 8 }}>
                        <div className="small muted"
                          style={{ textTransform: "uppercase", letterSpacing: 1, fontSize: 10, margin: "4px 0" }}>
                          {sec.name}
                        </div>
                        {rows.map((r) => {
                          const isLinked = uc.requirement_ids.includes(r.id);
                          return (
                            <label key={r.id} className="row" style={{ gap: 8, marginBottom: 2 }}>
                              <input type="checkbox" style={{ width: "auto" }}
                                disabled={!canEdit} checked={isLinked}
                                onChange={(e) => {
                                  const next = e.target.checked
                                    ? [...uc.requirement_ids, r.id]
                                    : uc.requirement_ids.filter((x) => x !== r.id);
                                  void api.setUseCaseRequirements(pocId, uc.id, next).then(onChanged);
                                }} />
                              <span className="grow">{r.capability}</span>
                              {r.is_universal && <span className="pill universal">key</span>}
                              <span className="small muted">{LABEL[r.customer_confirmation]}</span>
                            </label>
                          );
                        })}
                      </div>
                    );
                  })}
                </div>
              </>
            )}
          </div>

          {canEdit && (
            <div className="row">
              <AddSubButton uc={uc} onAddSub={onAddSub} />
              {promoted ? (
                <span className="small" style={{ color: "var(--ok)" }}>Added to the shared library.</span>
              ) : (
                <button onClick={() =>
                  api.addUseCaseToCatalog(pocId, uc.id).then(() => setPromoted(true))}>
                  Add to library
                </button>
              )}
              <span className="grow" />
              <ConfirmButton className="danger" armedLabel="Really delete?"
                onConfirm={() => api.deleteUseCase(pocId, uc.id).then(onChanged)}>
                Delete use case
              </ConfirmButton>
            </div>
          )}
        </div>
      )}
    </div>
  );
}

function AddSubButton({ uc, onAddSub }: { uc: UseCase; onAddSub: () => void }) {
  const segs = refSegments(uc.ref);
  if (!segs || segs.length >= 4) return null;
  return (
    <button onClick={onAddSub}
      title="Creates a nested point beneath this one, numbered automatically">
      + Sub-point
    </button>
  );
}
