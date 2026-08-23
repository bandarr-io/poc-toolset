import { useState } from "react";
import ConfirmButton from "./ConfirmButton";
import { api, type Team } from "./api";

export default function TeamsPanel({
  pocId, teams, onChange,
}: { pocId: string; teams: Team[]; onChange: () => void }) {
  const [code, setCode] = useState("");
  const [name, setName] = useState("");
  const [err, setErr] = useState("");

  async function add(e: React.FormEvent) {
    e.preventDefault();
    setErr("");
    try {
      await api.createTeam(pocId, { code: code.trim(), name: name.trim(), position: teams.length });
      setCode(""); setName("");
      onChange();
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Could not add team");
    }
  }

  return (
    <>
      {err && <div className="err">{err}</div>}
      <p className="small muted">
        Teams belong to this engagement. Codes are what you type in the Teams column
        on a requirement, so keep them short.
      </p>

      <form className="card row" onSubmit={add}>
        <input style={{ width: 90 }} placeholder="Code" value={code} onChange={(e) => setCode(e.target.value)} />
        <input className="grow" placeholder="Team name" value={name} onChange={(e) => setName(e.target.value)} />
        <button className="primary" disabled={!code.trim() || !name.trim()}>Add team</button>
      </form>

      <div className="tablewrap">
        <table>
          <thead>
            <tr><th style={{ width: 90 }}>Code</th><th style={{ width: 260 }}>Name</th><th>Primary focus</th><th style={{ width: 40 }} /></tr>
          </thead>
          <tbody>
            {teams.map((t) => (
              <tr key={t.id}>
                <td><code>{t.code}</code></td>
                <td>
                  <input defaultValue={t.name}
                    onBlur={(e) => api.updateTeam(pocId, t.id, { ...t, name: e.target.value }).then(onChange)} />
                </td>
                <td>
                  <input defaultValue={t.primary_focus} placeholder="What this team cares about"
                    onBlur={(e) => api.updateTeam(pocId, t.id, { ...t, primary_focus: e.target.value }).then(onChange)} />
                </td>
                <td>
                  <ConfirmButton onConfirm={() => api.deleteTeam(pocId, t.id).then(onChange)}>×</ConfirmButton>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {teams.length === 0 && <p className="muted">No teams yet.</p>}
    </>
  );
}
