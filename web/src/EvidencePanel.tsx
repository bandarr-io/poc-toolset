import { useEffect, useRef, useState } from "react";
import ConfirmButton from "./ConfirmButton";
import { api, type Evidence } from "./api";

/**
 * Files attached to one requirement, meeting, or question. Customers view --
 * files open inline in a new tab -- and never see upload or delete controls;
 * the server enforces the same rule regardless.
 */
export default function EvidencePanel({
  pocId, requirementId, meetingId, questionId, canEdit,
}: {
  pocId: string; requirementId?: string; meetingId?: string; questionId?: string;
  canEdit: boolean;
}) {
  const [files, setFiles] = useState<Evidence[]>([]);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const input = useRef<HTMLInputElement>(null);

  const scope = { requirementId, meetingId, questionId };
  const reload = () => api.listEvidence(pocId, scope).then(setFiles).catch(() => {});

  useEffect(() => { void reload(); }, [pocId, requirementId, meetingId, questionId]);

  async function send(file: File | undefined | null) {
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

  function pick(e: React.ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    e.target.value = "";
    void send(file);
  }

  if (!canEdit && files.length === 0) return null;

  return (
    <div
      // A screenshot on the clipboard or a file in hand should land with one
      // gesture: drop anywhere on the panel, or click into it and paste.
      tabIndex={-1}
      onDragOver={canEdit ? (e) => e.preventDefault() : undefined}
      onDrop={canEdit ? (e) => { e.preventDefault(); void send(e.dataTransfer.files?.[0]); } : undefined}
      onPaste={canEdit ? (e) => {
        const f = Array.from(e.clipboardData?.items ?? []).find((i) => i.kind === "file")?.getAsFile();
        if (f) { e.preventDefault(); void send(f); }
      } : undefined}
    >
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
          <span className="small muted">Images, video, PDF — or drag &amp; drop, or click here and paste a screenshot. Customers can view these.</span>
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
