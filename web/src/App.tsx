import { useCallback, useEffect, useRef, useState } from "react";
import { api, isElastic, LABEL, UNAUTHORIZED_EVENT, type POC, type User } from "./api";
import { useHashRoute } from "./useHashRoute";
import Login from "./Login";
import POCList from "./POCList";
import POCDetail, { type Tab } from "./POCDetail";
import { icons, type IconName } from "./icons";
import AdminPanel from "./AdminPanel";
import ResetPage from "./ResetPage";
import SearchBox from "./SearchBox";
import { TemplatesPanel } from "./TemplatesPanel";
import { InsightsPanel } from "./InsightsPanel";
import { ReadoutPanel } from "./ReadoutPanel";
import GuidePanel from "./GuidePanel";

/**
 * Layout: a collapsible side rail on the left, content using the full display.
 * The tab lives in the route (#/pocs/:id/:tab) so sidebar links are real
 * navigation and a tab can be deep-linked.
 */

// Staff tabs read as the engagement lifecycle: build the content, run the
// engagement, prove the outcome. Within Build, Requirements leads -- it is
// the center of authoring and its empty state hands you sections, templates,
// and the copilot; the scaffolding tabs follow.
const STAFF_TAB_GROUPS: [string, [Tab, string, IconName][]][] = [
  ["Build", [
    ["requirements", "Requirements", "requirements"],
    ["usecases", "Use cases", "usecases"],
    ["sections", "Sections", "sections"],
    ["teams", "Teams", "teams"],
    ["library", "Library", "library"],
  ]],
  ["Run", [
    ["run", "Demos & actions", "run"],
    ["timeline", "Timeline", "timeline"],
    ["sync", "Sync", "sync"],
  ]],
  ["Prove", [
    ["scorecard", "Scorecard", "scorecard"],
    ["access", "Access", "access"],
  ]],
];
const STAFF_TABS: [Tab, string, IconName][] = STAFF_TAB_GROUPS.flatMap(([, t]) => t);
const CUSTOMER_TABS: [Tab, string, IconName][] = [
  ["scorecard", "Scorecard", "scorecard"], ["sync", "Sync", "sync"],
  ["requirements", "Requirements", "requirements"], ["run", "Schedule", "run"],
  ["timeline", "Timeline", "timeline"],
  ["usecases", "Use cases", "usecases"],
];

export default function App() {
  const [user, setUser] = useState<User | null>(null);
  const [loading, setLoading] = useState(true);
  const [route, navigate] = useHashRoute();
  const [collapsed, setCollapsed] = useState(() => {
    try {
      const saved = localStorage.getItem("side-collapsed");
      if (saved !== null) return saved === "1";
    } catch { /* private mode */ }
    // No saved preference: start collapsed on narrow screens so content leads.
    return window.matchMedia?.("(max-width: 760px)").matches ?? false;
  });
  const [currentPOC, setCurrentPOC] = useState<POC | null>(null);
  const [pocs, setPOCs] = useState<POC[]>([]);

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

  // A 401 anywhere means the session expired: drop to the sign-in page rather
  // than letting every panel error in place.
  useEffect(() => {
    const onUnauthorized = () => setUser(null);
    window.addEventListener(UNAUTHORIZED_EVENT, onUnauthorized);
    return () => window.removeEventListener(UNAUTHORIZED_EVENT, onUnauthorized);
  }, []);

  const pocMatch = route.match(/^\/pocs\/([0-9a-f-]{36})(?:\/([a-z]+))?$/);
  const pocId = pocMatch?.[1] ?? null;
  const tab = (pocMatch?.[2] as Tab | undefined) ?? "scorecard";

  // Where you left off. Written on every engagement view, consumed once at
  // startup so a fresh session resumes instead of starting at the list.
  useEffect(() => {
    if (pocId && tab !== ("readout" as Tab)) {
      try { localStorage.setItem("pocd-last-route", `/pocs/${pocId}/${tab}`); } catch { /* ignore */ }
    }
  }, [pocId, tab]);
  const resumed = useRef(false);
  useEffect(() => {
    if (resumed.current || !user || pocs.length === 0) return;
    resumed.current = true;
    if (route !== "" && route !== "/") return;
    try {
      const last = localStorage.getItem("pocd-last-route");
      const id = last?.match(/^\/pocs\/([0-9a-f-]{36})/)?.[1];
      if (last && id && pocs.some((p) => p.id === id)) navigate(last);
    } catch { /* ignore */ }
  }, [user, pocs, route, navigate]);

  // The sidebar shows which engagement you are inside.
  useEffect(() => {
    if (!pocId || !user) {
      setCurrentPOC(null);
      return;
    }
    api.getPOC(pocId).then(setCurrentPOC).catch(() => setCurrentPOC(null));
  }, [pocId, user]);

  // The quick switcher. Refetched when the engagement changes so a fresh clone
  // appears without a reload. The rail itself never enumerates engagements --
  // the switcher is a dropdown precisely so the rail stays constant-size no
  // matter how many engagements exist.
  useEffect(() => {
    if (!user) return;
    api.listPOCs().then(setPOCs).catch(() => {});
  }, [user, pocId, route]);

  function toggleSide() {
    setCollapsed((c) => {
      try { localStorage.setItem("side-collapsed", c ? "0" : "1"); } catch { /* private mode */ }
      return !c;
    });
  }

  const resetMatch = route.match(/^\/reset\/([A-Za-z0-9_-]+)$/);
  if (resetMatch) {
    return <ResetPage token={resetMatch[1]} onDone={() => { navigate("/"); void refresh(); }} />;
  }

  if (loading) return <main className="muted">Loading…</main>;
  if (!user) return <Login onSignedIn={refresh} />;

  const tabs = isElastic(user) ? STAFF_TABS : CUSTOMER_TABS;

  if (pocId && tab === ("readout" as Tab)) {
    return <ReadoutPanel pocId={pocId} onExit={() => navigate(`/pocs/${pocId}/scorecard`)} />;
  }

  return (
    <div className="shell">
      {/* Collapsed, the rail narrows to a slim strip rather than vanishing, so
          the toggle never floats over content. The brand glyph IS the toggle. */}
      <aside className={"side" + (collapsed ? " collapsed" : "")}>
        <div className="side-head">
          <button className="glyph" onClick={toggleSide}
            title={collapsed ? "Expand navigation" : "Collapse navigation"}
            aria-label={collapsed ? "Expand navigation" : "Collapse navigation"}>
            <img src="/touchstone-mark.png" alt="" />
          </button>
          {!collapsed && <span className="brand">Touchstone</span>}
        </div>

        {!collapsed && (
          <SearchBox onOpen={(id, tab) => navigate(`/pocs/${id}/${tab}`)} />
        )}

        <nav className="side-nav">
          <button
            aria-current={!pocId && !["/admin", "/guide", "/templates", "/insights"].includes(route)}
            title="Engagements" onClick={() => navigate("/")}>
            {icons.engagements}
            <span className="nav-label">Engagements</span>
          </button>
          {isElastic(user) && (
            <button aria-current={route === "/templates"} title="Templates"
              onClick={() => navigate("/templates")}>
              {icons.templates}
              <span className="nav-label">Templates</span>
            </button>
          )}
          {isElastic(user) && (
            <button aria-current={route === "/insights"} title="Insights"
              onClick={() => navigate("/insights")}>
              {icons.insights}
              <span className="nav-label">Insights</span>
            </button>
          )}
          {user.role === "elastic_admin" && (
            <button aria-current={route === "/admin"} title="Admin" onClick={() => navigate("/admin")}>
              {icons.admin}
              <span className="nav-label">Admin</span>
            </button>
          )}
          {isElastic(user) && (
            <button aria-current={route === "/guide"} title="How this tool works" onClick={() => navigate("/guide")}>
              {icons.guide}
              <span className="nav-label">Guide</span>
            </button>
          )}

          {pocId && (
            <>
              {!collapsed && (
                <>
                  <div className="side-label">Engagement</div>
                  <select
                    className="side-switch"
                    value={pocId}
                    onChange={(e) => navigate(`/pocs/${e.target.value}/${tab}`)}
                  >
                    {!pocs.some((p) => p.id === pocId) && (
                      <option value={pocId}>{currentPOC?.customer_name ?? "Current"}</option>
                    )}
                    {pocs.map((p) => (
                      <option key={p.id} value={p.id}>{p.customer_name}</option>
                    ))}
                  </select>
                </>
              )}
              {isElastic(user) ? (
                STAFF_TAB_GROUPS.map(([group, groupTabs]) => (
                  <div key={group}>
                    {!collapsed && <div className="side-sublabel">{group}</div>}
                    {groupTabs.map(([id, label, icon]) => (
                      <button key={id} aria-current={tab === id} title={label}
                        onClick={() => navigate(`/pocs/${pocId}/${id}`)}>
                        {icons[icon]}
                        <span className="nav-label">{label}</span>
                      </button>
                    ))}
                  </div>
                ))
              ) : (
                tabs.map(([id, label, icon]) => (
                  <button key={id} aria-current={tab === id} title={label}
                    onClick={() => navigate(`/pocs/${pocId}/${id}`)}>
                    {icons[icon]}
                    <span className="nav-label">{label}</span>
                  </button>
                ))
              )}
            </>
          )}
        </nav>

        {!collapsed && (
          <div className="side-foot">
            <div className="who">
              {user.display_name || user.email}
              <span className="muted"> · {LABEL[user.role]}</span>
            </div>
            <button onClick={async () => { await api.logout(); setUser(null); }}>Sign out</button>
          </div>
        )}
      </aside>

      <div className="content">
        <main>
          {route === "/guide" && isElastic(user) ? (
            <GuidePanel user={user} />
          ) : route === "/insights" && isElastic(user) ? (
            <InsightsPanel />
          ) : route === "/templates" && isElastic(user) ? (
            <TemplatesPanel
              onOpen={(id) => navigate(`/pocs/${id}/requirements`)}
              onUse={(id) => navigate(`/pocs/${id}/requirements`)}
            />
          ) : route === "/admin" && user.role === "elastic_admin" ? (
            <AdminPanel pocs={pocs} selfId={user.id} />
          ) : pocId ? (
            <POCDetail
              pocId={pocId} user={user} tab={tab}
              onOpenPOC={(id) => navigate(`/pocs/${id}/scorecard`)}
            />
          ) : (
            <POCList user={user} canCreate={isElastic(user)}
              onOpen={(id) => navigate(`/pocs/${id}/scorecard`)}
              onCreated={(id) => navigate(`/pocs/${id}/requirements`)} />
          )}
        </main>
      </div>
    </div>
  );
}
