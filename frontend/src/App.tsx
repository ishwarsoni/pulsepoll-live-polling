import { useCallback, useEffect, useState } from "react";
import { clearSession, getSavedUser, getToken } from "./api";
import Dashboard from "./pages/Dashboard";
import Landing from "./pages/Landing";
import PollPage from "./pages/PollPage";
import type { User } from "./types";

/**
 * Tiny history-based routing: "/" is the landing/dashboard and
 * "/p/:slug" is a public poll. That is all this app needs, so there is
 * no router dependency to learn or explain.
 */
export default function App() {
  const [path, setPath] = useState(window.location.pathname);
  const [user, setUser] = useState<User | null>(() => (getToken() ? getSavedUser() : null));

  const navigate = useCallback((next: string) => {
    window.history.pushState(null, "", next);
    setPath(next);
    window.scrollTo({ top: 0 });
  }, []);

  useEffect(() => {
    const onPop = () => setPath(window.location.pathname);
    window.addEventListener("popstate", onPop);
    return () => window.removeEventListener("popstate", onPop);
  }, []);

  function logout() {
    clearSession();
    setUser(null);
    navigate("/");
  }

  const pollMatch = path.match(/^\/p\/([A-Za-z0-9_-]+)\/?$/);

  return (
    <div className="app">
      <header className="site-header">
        <button type="button" className="logo" onClick={() => navigate("/")}>
          <span className="logo-mark" aria-hidden="true">
            <span />
            <span />
            <span />
          </span>
          PulsePoll
        </button>
        <nav>
          {user ? (
            <>
              <span className="muted header-user">{user.name}</span>
              <button type="button" className="btn btn-ghost btn-small" onClick={logout}>
                Log out
              </button>
            </>
          ) : (
            !pollMatch && <span className="muted header-user">Live results, no refresh</span>
          )}
        </nav>
      </header>

      {pollMatch ? (
        <PollPage slug={pollMatch[1]} navigate={navigate} />
      ) : user ? (
        <Dashboard user={user} navigate={navigate} />
      ) : (
        <Landing
          onAuthed={(u) => {
            setUser(u);
            navigate("/");
          }}
        />
      )}

      <footer className="site-footer">
        PulsePoll · React + Go (Gin) + MongoDB + Redis · Results stream live via Redis pub/sub
      </footer>
    </div>
  );
}
