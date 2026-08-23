import { useState } from "react";
import ConfirmButton from "./ConfirmButton";
import { api, type Section } from "./api";

// The eight capability groups. Offered as a starting point because every POC so
// far has used a similar shape -- but they are ordinary editable rows, not a
// fixed schema.
const SUGGESTED = [
  "Data Ingestion & Integration", "Search & Investigation", "Observability & Monitoring",
  "Visualization & Dashboards", "Alerting & Incident Mgmt", "Security Operations (SIEM)",
  "AI & Advanced Analytics", "Platform Governance & Scale",
];

export default function SectionsPanel({
  pocId, sections, onChange,
}: { pocId: string; sections: Section[]; onChange: () => void }) {
  const [name, setName] = useState("");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);

  async function add(n: string, position: number) {
    setErr("");
    try {
      await api.createSection(pocId, n, position);
      onChange();
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Could not add section");
    }
  }

  async function addAllSuggested() {
    setBusy(true);
    try {
      const have = new Set(sections.map((s) => s.name.toLowerCase()));
      for (const [i, n] of SUGGESTED.entries()) {
        if (!have.has(n.toLowerCase())) await api.createSection(pocId, n, i);
      }
      onChange();
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Could not add sections");
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      {err && <div className="err">{err}</div>}

      {sections.length === 0 && (
        <div className="card">
          <p className="muted">
            Start from the usual eight capability groups, then edit them to fit this customer.
          </p>
          <button className="primary" disabled={busy} onClick={addAllSuggested}>
            {busy ? "Adding…" : "Add the eight standard sections"}
          </button>
        </div>
      )}

      <form
        className="card row"
        onSubmit={(e) => { e.preventDefault(); if (name.trim()) { void add(name.trim(), sections.length); setName(""); } }}
      >
        <input className="grow" placeholder="Section name" value={name} onChange={(e) => setName(e.target.value)} />
        <button className="primary" disabled={!name.trim()}>Add section</button>
      </form>

      <div className="tablewrap">
        <table>
          <thead><tr><th style={{ width: 70 }}>Order</th><th>Name</th><th style={{ width: 40 }} /></tr></thead>
          <tbody>
            {sections.map((s) => (
              <tr key={s.id}>
                <td>
                  <input type="number" defaultValue={s.position}
                    onBlur={(e) => api.updateSection(pocId, s.id, { name: s.name, position: Number(e.target.value) }).then(onChange)} />
                </td>
                <td>
                  <input defaultValue={s.name}
                    onBlur={(e) => e.target.value !== s.name &&
                      api.updateSection(pocId, s.id, { name: e.target.value, position: s.position }).then(onChange)} />
                </td>
                <td>
                  <ConfirmButton title="Deletes the section AND every requirement inside it"
                    armedLabel="Delete all?"
                    onConfirm={() => api.deleteSection(pocId, s.id).then(onChange)}>×</ConfirmButton>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {sections.length > 0 && (
        <p className="small muted">Deleting a section deletes the requirements inside it.</p>
      )}
    </>
  );
}
