import { useCallback, useEffect, useState } from "react";
import { api, isElastic, LABEL, type User } from "./api";
import { useHashRoute } from "./useHashRoute";
import Login from "./Login";
import POCList from "./POCList";
import POCDetail from "./POCDetail";

export default function App() {
  const [user, setUser] = useState<User | null>(null);
  const [loading, setLoading] = useState(true);
  const [route, navigate] = useHashRoute();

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

  if (loading) return <main className="muted">Loading…</main>;
  if (!user) return <Login onSignedIn={refresh} />;

  const pocMatch = route.match(/^\/pocs\/([0-9a-f-]{36})$/);

  return (
    <>
      <header className="top">
        <span className="brand">POC Toolset</span>
        <button className="link" onClick={() => navigate("/")}>
          Engagements
        </button>
        <span className="spacer" />
        <span className="who">
          {user.display_name || user.email} · {LABEL[user.role]}
        </span>
        <button
          onClick={async () => {
            await api.logout();
            setUser(null);
          }}
        >
          Sign out
        </button>
      </header>
      <main>
        {pocMatch ? (
          <POCDetail
            pocId={pocMatch[1]} user={user}
            onBack={() => navigate("/")}
            onOpenPOC={(id) => navigate(`/pocs/${id}`)}
          />
        ) : (
          <POCList user={user} canCreate={isElastic(user)} onOpen={(id) => navigate(`/pocs/${id}`)} />
        )}
      </main>
    </>
  );
}
