import { useEffect, useState } from "react";
import { api, LABEL, type PocMember, type User } from "./api";
import ConfirmButton from "./ConfirmButton";

/**
 * Who can see this engagement. Membership is the tenancy boundary: operators
 * see only engagements they are members of; admins see everything by role.
 * Customers arrive via their invite (which pins them here) -- adding staff
 * happens on this panel.
 */
export default function AccessPanel({
  pocId, user, customerName, onDeleted,
}: { pocId: string; user: User; customerName: string; onDeleted: () => void }) {
  const [members, setMembers] = useState<PocMember[]>([]);
  const [staff, setStaff] = useState<User[]>([]);
  const [pick, setPick] = useState("");
  const [err, setErr] = useState("");
  const [loading, setLoading] = useState(true);

  const reload = () =>
    Promise.all([api.listMembers(pocId), api.staffDirectory()])
      .then(([m, s]) => { setMembers(m); setStaff(s); });

  useEffect(() => {
    reload().catch((e) => setErr(e.message)).finally(() => setLoading(false));
  }, [pocId]);

  async function run(fn: () => Promise<unknown>) {
    setErr("");
    try {
      await fn();
      await reload();
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Something went wrong");
    }
  }

  if (loading) return <p className="muted">Loading…</p>;

  const memberIDs = new Set(members.map((m) => m.user_id));
  const addable = staff.filter((s) => !memberIDs.has(s.id));

  return (
    <>
      {err && <div className="err">{err}</div>}

      <p className="small muted">
        Operators see only the engagements they are members of. Admins see every
        engagement by role. Customers get access from their invite and cannot be
        added here — invite them from the Admin page.
      </p>

      {addable.length > 0 && (
        <div className="card row">
          <select className="grow" value={pick} onChange={(e) => setPick(e.target.value)}>
            <option value="">Add an Elastic teammate…</option>
            {addable.map((s) => (
              <option key={s.id} value={s.id}>
                {s.display_name || s.email} ({LABEL[s.role]})
              </option>
            ))}
          </select>
          <button className="primary" disabled={!pick}
            onClick={() => { void run(() => api.addMember(pocId, pick)); setPick(""); }}>
            Add to engagement
          </button>
        </div>
      )}

      <div className="tablewrap">
        <table style={{ minWidth: 0 }}>
          <thead>
            <tr>
              <th>Person</th><th style={{ width: 110 }}>Role</th>
              <th style={{ width: 150 }}>Added</th><th style={{ width: 90 }} />
            </tr>
          </thead>
          <tbody>
            {members.map((m) => (
              <tr key={m.user_id}>
                <td>
                  {m.display_name || m.email}
                  {m.display_name && <span className="muted small"> · {m.email}</span>}
                </td>
                <td><span className="pill">{LABEL[m.role]}</span></td>
                <td className="muted small">{new Date(m.added_at).toLocaleDateString()}</td>
                <td>
                  <ConfirmButton title="Revoke this person's access to the engagement"
                    onConfirm={() => run(() => api.removeMember(pocId, m.user_id))}>
                    remove
                  </ConfirmButton>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      {user.role === "elastic_admin" && (
        <DangerZone pocId={pocId} customerName={customerName} onDeleted={onDeleted} />
      )}
    </>
  );
}

/**
 * Whole-engagement deletion. Typed confirmation rather than two-click: this
 * removes every requirement, demo, comment, and evidence file, permanently.
 * The audit trail survives.
 */
function DangerZone({
  pocId, customerName, onDeleted,
}: { pocId: string; customerName: string; onDeleted: () => void }) {
  const [typed, setTyped] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");

  async function destroy() {
    setBusy(true);
    setErr("");
    try {
      await api.deletePOC(pocId);
      onDeleted();
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Could not delete");
      setBusy(false);
    }
  }

  return (
    <div className="card" style={{ borderColor: "color-mix(in srgb, var(--bad) 45%, transparent)", marginTop: 32 }}>
      <strong style={{ color: "var(--bad)" }}>Delete this engagement</strong>
      <p className="small muted" style={{ margin: "6px 0 10px" }}>
        Permanently removes every requirement, use case, demo, action item,
        comment, report, and evidence file. This is not archiving — there is no
        undo. The audit log keeps a record that the deletion happened.
        To keep the record but hide it from the list, set the status to
        Archived instead.
      </p>
      {err && <div className="err">{err}</div>}
      <div className="row">
        <input style={{ maxWidth: 320 }} value={typed}
          placeholder={`Type "${customerName}" to confirm`}
          onChange={(e) => setTyped(e.target.value)} />
        <button className="danger" disabled={busy || typed !== customerName} onClick={destroy}>
          {busy ? "Deleting…" : "Delete permanently"}
        </button>
      </div>
    </div>
  );
}
