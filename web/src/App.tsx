import { useCallback, useEffect, useState } from "react";
import { api, isElastic, LABEL, type POC, type User } from "./api";
import { useHashRoute } from "./useHashRoute";
import Login from "./Login";
import POCList from "./POCList";
import POCDetail, { type Tab } from "./POCDetail";

/**
 * Layout: a collapsible side rail on the left, content using the full display.
 * The tab lives in the route (#/pocs/:id/:tab) so sidebar links are real
 * navigation and a tab can be deep-linked.
 */

const STAFF_TABS: [Tab, string][] = [
  ["scorecard", "Scorecard"], ["sync", "Sync"], ["requirements", "Requirements"],
  ["run", "Run"], ["sections", "Sections"], ["teams", "Teams"],
  ["usecases", "Use cases"], ["library", "Library"],
];
const CUSTOMER_TABS: [Tab, string][] = [
  ["scorecard", "Scorecard"], ["sync", "Sync"], ["requirements", "Requirements"],
  ["run", "Schedule"], ["usecases", "Use cases"],
];

export default function App() {
  const [user, setUser] = useState<User | null>(null);
  const [loading, setLoading] = useState(true);
  const [route, navigate] = useHashRoute();
  const [collapsed, setCollapsed] = useState(() => {
    try { return localStorage.getItem("side-collapsed") === "1"; } catch { return false; }
  });
  const [currentPOC, setCurrentPOC] = useState<POC | null>(null);

  const refresh = useCallback(async () => {
    try {
      setUser(await api.me());
    } catch {
      setUser(null);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  const pocMatch = route.match(/^\/pocs\/([0-9a-f-]{36})(?:\/([a-z]+))?$/);
  const pocId = pocMatch?.[1] ?? null;
  const tab = (pocMatch?.[2] as Tab | undefined) ?? "scorecard";

  // The sidebar shows which engagement you are inside.
  useEffect(() => {
    if (!pocId || !user) {
      setCurrentPOC(null);
      return;
    }
    api.getPOC(pocId).then(setCurrentPOC).catch(() => setCurrentPOC(null));
  }, [pocId, user]);

  function toggleSide() {
    setCollapsed((c) => {
      try { localStorage.setItem("side-collapsed", c ? "0" : "1"); } catch { /* private mode */ }
      return !c;
    });
  }

  if (loading) return <main className="muted">Loading…</main>;
  if (!user) return <Login onSignedIn={refresh} />;

  const tabs = isElastic(user) ? STAFF_TABS : CUSTOMER_TABS;

  return (
    <div className="shell">
      {/* Collapsed, the rail narrows to a slim strip rather than vanishing, so
          the toggle never floats over content. The brand glyph IS the toggle. */}
      <aside className={"side" + (collapsed ? " collapsed" : "")}>
        <div className="side-head">
          <button className="glyph" onClick={toggleSide}
            title={collapsed ? "Expand navigation" : "Collapse navigation"}
            aria-label={collapsed ? "Expand navigation" : "Collapse navigation"} />
          {!collapsed && <span className="brand">POC Toolset</span>}
        </div>

        {!collapsed && (
          <>
            <nav className="side-nav">
              <button aria-current={!pocId} onClick={() => navigate("/")}>Engagements</button>

              {pocId && (
                <>
                  <div className="side-label">{currentPOC?.customer_name ?? "Engagement"}</div>
                  {tabs.map(([id, label]) => (
                    <button key={id} aria-current={tab === id}
                      onClick={() => navigate(`/pocs/${pocId}/${id}`)}>
                      {label}
                    </button>
                  ))}
                </>
              )}
            </nav>

            <div className="side-foot">
              <div className="who">
                {user.display_name || user.email}
                <span className="muted"> · {LABEL[user.role]}</span>
              </div>
              <button onClick={async () => { await api.logout(); setUser(null); }}>Sign out</button>
            </div>
          </>
        )}
      </aside>

      <div className="content">
        <main>
          {pocId ? (
            <POCDetail
              pocId={pocId} user={user} tab={tab}
              onOpenPOC={(id) => navigate(`/pocs/${id}/scorecard`)}
            />
          ) : (
            <POCList user={user} canCreate={isElastic(user)}
              onOpen={(id) => navigate(`/pocs/${id}/scorecard`)} />
          )}
        </main>
      </div>
    </div>
  );
}
