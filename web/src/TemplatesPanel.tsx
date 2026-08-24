import React, { useEffect, useState } from "react";
import { api, type TemplateRow } from "./api";
import { useNarrow } from "./mobile";

/**
 * Templates are shared engagement shapes: a SIEM POC, a Search POC. Any
 * Elastic staff member can open one in the normal authoring UI, and "Use"
 * clones it into a real engagement -- product facts carried, engagement
 * facts blank, exactly like cloning a past POC.
 */
export function TemplatesPanel({ onOpen, onUse }: {
  onOpen: (id: string) => void;
  onUse: (id: string) => void;
}) {
  const narrow = useNarrow();
  const [templates, setTemplates] = useState<TemplateRow[] | null>(null);
  const [err, setErr] = useState("");

  const reload = () =>
    api.listTemplates().then(setTemplates)
      .catch((e) => setErr(e instanceof Error ? e.message : "Could not load templates"));
  useEffect(() => { void reload(); }, []);

  if (err) return <div className="err">{err}</div>;
  if (!templates) return <p className="muted">Loading…</p>;

  return (
    <>
      <div className="row" style={{ marginBottom: 20 }}>
        <h1 className="grow" style={{ margin: 0 }}>Templates</h1>
        <NewTemplateButton onCreated={onOpen} />
      </div>
      <p className="muted small" style={{ marginTop: -8 }}>
        A template is a reusable engagement shape. Open one to author it;
        use one to start a customer engagement from it.
      </p>
      {templates.length === 0 ? (
        <div className="card">
          <p className="muted">
            No templates yet. Create one from scratch, or open an engagement
            whose shape is worth repeating and choose Actions → Save as template.
          </p>
        </div>
      ) : narrow ? (
        <div>
          {templates.map((t) => (
            <div className="rowcard" key={t.id}>
              <div className="row" style={{ gap: 8 }}>
                <a className="grow" href={`#/pocs/${t.id}/requirements`}
                  onClick={(e) => { e.preventDefault(); onOpen(t.id); }}>
                  <strong>{t.customer_name}</strong>
                </a>
                <UseButton template={t} onUsed={onUse} />
              </div>
              <div className="small muted" style={{ marginTop: 4 }}>
                {t.sections} sections · {t.requirements} requirements · {t.use_cases} use cases
              </div>
            </div>
          ))}
        </div>
      ) : (
        <div className="card" style={{ padding: 0 }}>
          <table>
            <thead>
              <tr>
                <th>Template</th><th>Sections</th><th>Requirements</th>
                <th>Use cases</th><th></th>
              </tr>
            </thead>
            <tbody>
              {templates.map((t) => (
                <tr key={t.id}>
                  <td>
                    <a href={`#/pocs/${t.id}/requirements`}
                      onClick={(e) => { e.preventDefault(); onOpen(t.id); }}>
                      <strong>{t.customer_name}</strong>
                    </a>
                  </td>
                  <td>{t.sections}</td>
                  <td>{t.requirements}</td>
                  <td>{t.use_cases}</td>
                  <td style={{ textAlign: "right" }}><UseButton template={t} onUsed={onUse} /></td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </>
  );
}

function slugify(name: string) {
  return name.trim().toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "");
}

function UseButton({ template, onUsed }: { template: TemplateRow; onUsed: (id: string) => void }) {
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);

  if (!open) return <button className="primary" onClick={() => setOpen(true)}>Use</button>;

  async function use(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true); setErr("");
    try {
      const p = await api.clonePOC(template.id, name.trim(), slugify(name));
      onUsed(p.id);
    } catch (x) {
      setErr(x instanceof Error ? x.message : "Could not create engagement");
      setBusy(false);
    }
  }

  return (
    <form className="row" onSubmit={use} style={{ justifyContent: "flex-end" }}>
      {err && <span className="small" style={{ color: "var(--bad)" }}>{err}</span>}
      <input autoFocus placeholder="Customer name" style={{ width: 180 }}
        value={name} onChange={(e) => setName(e.target.value)} />
      <button className="primary" disabled={busy || !name.trim()}>
        {busy ? "Creating…" : "Create"}
      </button>
      <button type="button" onClick={() => setOpen(false)}>Cancel</button>
    </form>
  );
}

function NewTemplateButton({ onCreated }: { onCreated: (id: string) => void }) {
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);

  if (!open) return <button className="primary" onClick={() => setOpen(true)}>New template</button>;

  async function create(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true); setErr("");
    try {
      const p = await api.createTemplate(name.trim(), "tpl-" + slugify(name));
      onCreated(p.id);
    } catch (x) {
      setErr(x instanceof Error ? x.message : "Could not create template");
      setBusy(false);
    }
  }

  return (
    <form className="row" onSubmit={create}>
      {err && <span className="small" style={{ color: "var(--bad)" }}>{err}</span>}
      <input autoFocus placeholder="Template name, e.g. SIEM POC" style={{ width: 240 }}
        value={name} onChange={(e) => setName(e.target.value)} />
      <button className="primary" disabled={busy || !name.trim()}>
        {busy ? "Creating…" : "Create"}
      </button>
      <button type="button" onClick={() => setOpen(false)}>Cancel</button>
    </form>
  );
}
