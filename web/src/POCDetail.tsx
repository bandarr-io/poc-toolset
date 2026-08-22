import { useCallback, useEffect, useState } from "react";
import { api, isElastic, type POC, type Requirement, type Section, type Team, type User } from "./api";
import RequirementsTable from "./RequirementsTable";
import TeamsPanel from "./TeamsPanel";
import SectionsPanel from "./SectionsPanel";
import UseCasesPanel from "./UseCasesPanel";
import Scorecard from "./Scorecard";
import RunPanel from "./RunPanel";
import SyncPanel from "./SyncPanel";

type Tab = "scorecard" | "sync" | "requirements" | "run" | "sections" | "teams" | "usecases";

export default function POCDetail({
  pocId, user, onBack,
}: { pocId: string; user: User; onBack: () => void }) {
  const [poc, setPOC] = useState<POC | null>(null);
  const [teams, setTeams] = useState<Team[]>([]);
  const [sections, setSections] = useState<Section[]>([]);
  const [requirements, setRequirements] = useState<Requirement[]>([]);
  const [tab, setTab] = useState<Tab>("scorecard");
  const [err, setErr] = useState("");

  const staff = isElastic(user);

  // Teams and sections are needed by the requirements table (for the team picker
  // and the section grouping), so they are loaded here and passed down.
  const reload = useCallback(async () => {
    try {
      const [p, t, s, r] = await Promise.all([
        api.getPOC(pocId), api.listTeams(pocId), api.listSections(pocId),
        api.listRequirements(pocId),
      ]);
      setPOC(p); setTeams(t); setSections(s); setRequirements(r);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Could not load engagement");
    }
  }, [pocId]);

  useEffect(() => { void reload(); }, [reload]);

  if (err) return <div className="err">{err}</div>;
  if (!poc) return <p className="muted">Loading…</p>;

  const tabs: [Tab, string][] = staff
    ? [["scorecard", "Scorecard"], ["sync", "Sync"], ["requirements", "Requirements"],
       ["run", "Run"], ["sections", "Sections"], ["teams", "Teams"], ["usecases", "Use cases"]]
    : [["scorecard", "Scorecard"], ["sync", "Sync"], ["requirements", "Requirements"],
       ["run", "Schedule"], ["usecases", "Use cases"]];

  return (
    <>
      <div className="row" style={{ marginBottom: 12 }}>
        <button onClick={onBack}>← Engagements</button>
        <h1 className="grow" style={{ margin: 0 }}>{poc.customer_name}</h1>
      </div>

      <div className="tabs">
        {tabs.map(([id, label]) => (
          <button key={id} aria-selected={tab === id} onClick={() => setTab(id)}>{label}</button>
        ))}
      </div>

      {tab === "scorecard" && <Scorecard pocId={pocId} />}
      {tab === "sync" && <SyncPanel pocId={pocId} user={user} />}
      {tab === "run" && (
        <RunPanel pocId={pocId} user={user} requirements={requirements} onChanged={reload} />
      )}
      {tab === "requirements" && (
        <RequirementsTable
          pocId={pocId} user={user} teams={teams} sections={sections}
          onNeedSections={() => setTab("sections")}
        />
      )}
      {tab === "sections" && staff && (
        <SectionsPanel pocId={pocId} sections={sections} onChange={reload} />
      )}
      {tab === "teams" && staff && (
        <TeamsPanel pocId={pocId} teams={teams} onChange={reload} />
      )}
      {tab === "usecases" && <UseCasesPanel pocId={pocId} canEdit={staff} />}
    </>
  );
}
