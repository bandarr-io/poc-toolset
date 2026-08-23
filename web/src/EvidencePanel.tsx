import { useEffect, useRef, useState } from "react";
import ConfirmButton from "./ConfirmButton";
import { api, type Evidence } from "./api";

/**
 * Files attached to one requirement or demo. Customers view -- files open
 * inline in a new tab -- and never see upload or delete controls; the server
 * enforces the same rule regardless.
 */
export default function EvidencePanel({
  pocId, requirementId, demoId, canEdit,
}: { pocId: string; requirementId?: string; demoId?: string; canEdit: boolean }) {
  const [files, setFiles] = useState<Evidence[]>([]);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const input = useRef<HTMLInputElement>(null);

  const scope = { requirementId, demoId };
  const reload = () => api.listEvidence(pocId, scope).then(setFiles).catch(() => {});

  useEffect(() => { void reload(); }, [pocId, requirementId, demoId]);

  async function pick(e: React.ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    e.target.value = "";
    if (!file) return;
    setBusy(true);
    setErr("");
    try {
      await api.uploadEvidence(pocId, file, scope);
      await reload();
    } catch (x) {
      setErr(x instanceof Error ? x.message : "Upload failed");
    } finally {
      setBusy(false);
    }
  }

  if (!canEdit && files.length === 0) return null;

  return (
    <div>
      <label>Evidence{files.length > 0 && ` (${files.length})`}</label>
      {err && <div className="err">{err}</div>}

      {files.map((f) => (
        <div key={f.id} className="row small" style={{ padding: "3px 0", gap: 8 }}>
          <a href={`/api/pocs/${pocId}/evidence/${f.id}/file`} target="_blank" rel="noreferrer">
            {f.filename}
          </a>
          <span className="muted">{fmtBytes(f.bytes)}</span>
          <span className="muted">by {f.uploaded_by}</span>
          <span className="muted">{new Date(f.created_at).toLocaleDateString()}</span>
          {canEdit && (
            <ConfirmButton className="link danger" title="Delete this file"
              onConfirm={() => api.deleteEvidence(pocId, f.id).then(reload)}>
              delete
            </ConfirmButton>
          )}
        </div>
      ))}

      {canEdit && (
        <div className="row" style={{ marginTop: 4 }}>
          <input ref={input} type="file" style={{ display: "none" }}
            accept="image/*,video/*,application/pdf,text/plain,text/csv" onChange={pick} />
          <button disabled={busy} onClick={() => input.current?.click()}>
            {busy ? "Uploading…" : "Attach a file"}
          </button>
          <span className="small muted">Images, video, PDF. Customers can view these.</span>
        </div>
      )}
    </div>
  );
}

function fmtBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1 << 20) return `${(n / 1024).toFixed(0)} KB`;
  return `${(n / (1 << 20)).toFixed(1)} MB`;
}
