import { useCallback, useEffect, useState } from "react";
import { onSignedOut } from "./api";
import { fetchStatus, logout, type AuthStatus, type User } from "./auth";
import { LoginScreen, SetupScreen } from "./AuthScreens";
import { BrowsePage, MyListPage, SearchPage } from "./pages/BrowsePage";
import HomePage from "./pages/HomePage";
import DownloadsPage from "./pages/DownloadsPage";
import { AboutPage, AccountPage, AdminPage } from "./pages/MiscPages";
import PlayerPage from "./pages/PlayerPage";
import TitlePage from "./pages/TitlePage";
import { matchPath, useLocation } from "./router";
import { listSaved } from "./offline";
import Shell from "./Shell";
import { UserContext } from "./userContext";

export default function App() {
  const [status, setStatus] = useState<AuthStatus | null>(null);
  const [error, setError] = useState<string | null>(null);

  const refresh = useCallback(() => {
    fetchStatus()
      .then((s) => {
        setStatus(s);
        setError(null);
      })
      .catch((e: unknown) => setError(e instanceof Error ? e.message : String(e)));
  }, []);

  useEffect(() => {
    refresh();
    return onSignedOut(refresh);
  }, [refresh]);

  if (error) {
    // Offline (or the PC is off): saved videos still play.
    if (listSaved().length > 0 || location.pathname === "/downloads") {
      return (
        <main className="min-h-dvh text-zinc-100">
          <p className="bg-amber-950/60 p-3 text-center text-sm text-amber-200">You are offline. Showing videos saved on this device.</p>
          <DownloadsPage />
        </main>
      );
    }
    return <main className="p-8 text-red-400">Could not reach DriveFlix: {error}</main>;
  }
  if (!status) return <main className="min-h-dvh" />;
  if (status.setup_needed) return <SetupScreen allowedHere={status.setup_allowed_here} onDone={refresh} />;
  if (!status.user) return <LoginScreen onSignedIn={refresh} pausedUntil={status.login_paused_until} />;
  return (
    <UserContext.Provider value={{ ...status.user, admin_here: status.admin_here !== false }}>
      <Routes user={{ ...status.user, admin_here: status.admin_here !== false }} onSignOut={() => void logout().finally(refresh)} />
    </UserContext.Provider>
  );
}

function Routes({ user, onSignOut }: { user: User; onSignOut: () => void }) {
  const { path } = useLocation();
  let m: Record<string, string> | null;

  if ((m = matchPath("/watch/:id", path))) return <PlayerPage key={m.id} fileId={Number(m.id)} />;

  let page: React.ReactNode;
  if (path === "/") page = <HomePage />;
  else if (path === "/movies") page = <BrowsePage key="movie" kind="movie" />;
  else if (path === "/shows") page = <BrowsePage key="show" kind="show" />;
  else if (path === "/videos") page = <BrowsePage key="video" kind="video" />;
  else if (path === "/mylist") page = <MyListPage />;
  else if (path === "/search") page = <SearchPage />;
  else if ((m = matchPath("/title/:id", path))) page = <TitlePage key={m.id} id={Number(m.id)} />;
  else if (path === "/admin" && user.role === "admin") page = <AdminPage me={user} />;
  else if (path === "/account") page = <AccountPage me={user} onSignOut={onSignOut} />;
  else if (path === "/about") page = <AboutPage />;
  else if (path === "/downloads") page = <DownloadsPage />;
  else page = <p className="gutter pt-24 text-zinc-400">Page not found.</p>;

  return (
    <Shell user={user} onSignOut={onSignOut}>
      {page}
    </Shell>
  );
}
