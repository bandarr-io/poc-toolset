import { useEffect, useRef, useState } from "react";
import { api, LABEL, rolePillClass, type PocMember, type User } from "./api";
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
              <th>Person</th><th style={{ width: 124 }}>Account</th>
              <th style={{ width: 148 }}>On this engagement</th>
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
                <td><span className={rolePillClass(m.role)}>{LABEL[m.role]}</span></td>
                <td>
                  <select
                    value={m.engagement_role} style={{ width: 132 }}
                    title={m.role === "customer_user"
                      ? "Signatories confirm requirements and accept the final report. Viewers read and comment."
                      : m.role === "elastic_viewer"
                        ? "Read-only staff can only observe"
                        : "Owners manage the engagement itself; contributors edit its content; observers read only."}
                    onChange={(e) => run(() => api.setMemberRole(pocId, m.user_id, e.target.value))}
                  >
                    {m.role === "customer_user" ? (
                      <>
                        <option value="signatory">Signatory</option>
                        <option value="viewer">Viewer</option>
                      </>
                    ) : m.role === "elastic_viewer" ? (
                      <option value="observer">Observer</option>
                    ) : (
                      <>
                        <option value="owner">Owner</option>
                        <option value="contributor">Contributor</option>
                        <option value="observer">Observer</option>
                      </>
                    )}
                  </select>
                </td>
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

      <OpportunityCard pocId={pocId} />

      <LogoCard pocId={pocId} customerName={customerName} />

      {user.role === "elastic_admin" && (
        <DangerZone pocId={pocId} customerName={customerName} onDeleted={onDeleted} />
      )}
    </>
  );
}

/** The customer's logo, rendered top-right of the PDF report. */
/**
 * The Salesforce opportunity this engagement supports. Elastic-internal deal
 * metadata: staff-only, never in the customer report, never carried by clone.
 * Find the id with `tools/opp <customer>` (BigQuery lookup), then paste it.
 */
function OpportunityCard({ pocId }: { pocId: string }) {
  const [opp, setOpp] = useState<{ id: string; name: string } | null>(null);
  const [editing, setEditing] = useState(false);
  const [id, setId] = useState("");
  const [name, setName] = useState("");
  const [err, setErr] = useState("");

  useEffect(() => {
    api.getOpportunity(pocId)
      .then((o) => { setOpp(o); setId(o.id); setName(o.name); })
      .catch(() => setOpp({ id: "", name: "" }));
  }, [pocId]);

  if (!opp) return null;

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setErr("");
    try {
      const o = await api.setOpportunity(pocId, id, name);
      setOpp(o); setEditing(false);
    } catch (x) {
      setErr(x instanceof Error ? x.message : "Could not save");
    }
  }

  return (
    <div className="card" style={{ marginTop: 24 }}>
      <strong>Salesforce opportunity</strong>
      {err && <div className="err">{err}</div>}
      {!editing && opp.id ? (
        <div className="row" style={{ marginTop: 10 }}>
          <span className="grow">
            <a href={`https://elastic.lightning.force.com/lightning/r/Opportunity/${opp.id}/view`}
              target="_blank" rel="noreferrer">
              <strong>{opp.name || opp.id}</strong>
            </a>
            <span className="muted small"> · {opp.id}</span>
          </span>
          <button onClick={() => setEditing(true)}>Change</button>
          <button onClick={() => { setId(""); setName(""); void api.setOpportunity(pocId, "", "")
            .then((o) => setOpp(o)).catch((x) => setErr(String(x))); }}>Unlink</button>
        </div>
      ) : !editing ? (
        <div className="row" style={{ marginTop: 10 }}>
          <span className="muted small grow">
            Not linked. Look it up with <code>tools/opp &lt;customer&gt;</code>, then paste it here.
          </span>
          <button onClick={() => setEditing(true)}>Link opportunity</button>
        </div>
      ) : (
        <form className="row" style={{ marginTop: 10 }} onSubmit={save}>
          <input placeholder="Opportunity ID (006…)" style={{ width: 200 }}
            value={id} onChange={(e) => setId(e.target.value)} autoFocus />
          <input placeholder="Opportunity name" className="grow"
            value={name} onChange={(e) => setName(e.target.value)} />
          <button className="primary" disabled={!id.trim()}>Save</button>
          <button type="button" onClick={() => setEditing(false)}>Cancel</button>
        </form>
      )}
    </div>
  );
}

function LogoCard({ pocId, customerName }: { pocId: string; customerName: string }) {
  const [stamp, setStamp] = useState(Date.now()); // cache-bust after changes
  const [missing, setMissing] = useState(false);
  const [err, setErr] = useState("");
  const input = useRef<HTMLInputElement>(null);

  async function pick(e: React.ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    e.target.value = "";
    if (!file) return;
    setErr("");
    const form = new FormData();
    form.append("file", file);
    const res = await fetch(`/api/pocs/${pocId}/logo`, {
      method: "POST", credentials: "same-origin", body: form,
    });
    if (!res.ok) {
      const data = await res.json().catch(() => ({}));
      setErr(data.error ?? "Upload failed");
      return;
    }
    setMissing(false);
    setStamp(Date.now());
  }

  return (
    <div className="card" style={{ marginTop: 32 }}>
      <strong>Customer logo</strong>
      <p className="small muted" style={{ margin: "6px 0 10px" }}>
        Appears top-right on the PDF report, next to the {customerName} name in
        the masthead. PNG or JPEG, under 2 MB — a logo made for light
        backgrounds works best.
      </p>
      {err && <div className="err">{err}</div>}
      <div className="row">
        {!missing && (
          <img src={`/api/pocs/${pocId}/logo?v=${stamp}`} alt=""
            style={{ maxHeight: 44, maxWidth: 180, objectFit: "contain" }}
            onError={() => setMissing(true)} />
        )}
        {missing && <span className="muted small">No logo uploaded.</span>}
        <input ref={input} type="file" style={{ display: "none" }}
          accept="image/png,image/jpeg" onChange={pick} />
        <button onClick={() => input.current?.click()}>
          {missing ? "Upload logo" : "Replace"}
        </button>
        {!missing && (
          <ConfirmButton onConfirm={() =>
            fetch(`/api/pocs/${pocId}/logo`, { method: "DELETE", credentials: "same-origin" })
              .then(() => setMissing(true))}>
            remove
          </ConfirmButton>
        )}
      </div>
    </div>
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
  const [copied, setCopied] = useState(false);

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
        <button type="button" className="square" title="Copy the engagement name"
          onClick={() => {
            void navigator.clipboard.writeText(customerName).then(() => {
              setCopied(true);
              window.setTimeout(() => setCopied(false), 1500);
            });
          }}>
          {copied ? "Copied" : "Copy"}
        </button>
        <button className="danger" disabled={busy || typed !== customerName} onClick={destroy}>
          {busy ? "Deleting…" : "Delete permanently"}
        </button>
      </div>
    </div>
  );
}
