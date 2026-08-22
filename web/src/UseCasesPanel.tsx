import { useEffect, useState } from "react";
import { api, type UseCase } from "./api";

export default function UseCasesPanel({ pocId, canEdit }: { pocId: string; canEdit: boolean }) {
  const [ucs, setUCs] = useState<UseCase[]>([]);
  const [loading, setLoading] = useState(true);
  const [err, setErr] = useState("");

  const reload = () => api.listUseCases(pocId).then(setUCs).finally(() => setLoading(false));
  useEffect(() => { void reload(); }, [pocId]);

  async function add() {
    try {
      await api.createUseCase(pocId, { name: "New use case", position: ucs.length });
      await reload();
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Could not add use case");
    }
  }

  if (loading) return <p className="muted">Loading…</p>;

  return (
    <>
      {err && <div className="err">{err}</div>}
      {canEdit && <button className="primary" onClick={add} style={{ marginBottom: 12 }}>+ Add use case</button>}
      {ucs.length === 0 && <p className="muted">No use cases yet.</p>}

      {ucs.map((uc) => (
        <div className="card stack" key={uc.id}>
          <div className="row">
            <input style={{ width: 80 }} defaultValue={uc.ref} placeholder="4.1" readOnly={!canEdit}
              onBlur={(e) => api.updateUseCase(pocId, uc.id, { ...uc, ref: e.target.value }).then(reload)} />
            <input className="grow" defaultValue={uc.name} placeholder="Name" readOnly={!canEdit}
              onBlur={(e) => api.updateUseCase(pocId, uc.id, { ...uc, name: e.target.value }).then(reload)} />
            {canEdit && (
              <button className="link danger" onClick={() => api.deleteUseCase(pocId, uc.id).then(reload)}>×</button>
            )}
          </div>
          <div>
            <label>Elastic feature alignment</label>
            <textarea defaultValue={uc.elastic_feature_alignment} readOnly={!canEdit} style={{ minHeight: 100 }}
              onBlur={(e) => api.updateUseCase(pocId, uc.id, { ...uc, elastic_feature_alignment: e.target.value }).then(reload)} />
          </div>
          <div>
            <label>POC example — what we would show</label>
            <textarea defaultValue={uc.poc_example} readOnly={!canEdit}
              onBlur={(e) => api.updateUseCase(pocId, uc.id, { ...uc, poc_example: e.target.value }).then(reload)} />
          </div>
          <div>
            <label>Additional notes</label>
            <textarea defaultValue={uc.additional_notes} readOnly={!canEdit}
              onBlur={(e) => api.updateUseCase(pocId, uc.id, { ...uc, additional_notes: e.target.value }).then(reload)} />
          </div>
        </div>
      ))}
    </>
  );
}
