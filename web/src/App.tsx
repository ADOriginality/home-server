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
import { matchPath, navigate, useLocation } from "./router";
import { listSaved } from "./offline";
import Intro, { markIntroPlayed, shouldPlayIntro } from "./Intro";
import WhoIsWatching from "./WhoIsWatching";
import Shell from "./Shell";
import { UserContext } from "./userContext";

export default function App() {
  const [status, setStatus] = useState<AuthStatus | null>(null);
  const [error, setError] = useState<string | null>(null);
  // "pick": Who's watching (Switch profile); "manage": straight to editing.
  const [choosing, setChoosing] = useState<"" | "pick" | "manage">("");
  const [intro, setIntro] = useState(
    () => shouldPlayIntro() && !location.pathname.startsWith("/watch/"),
  );
  const endIntro = useCallback(() => {
    markIntroPlayed();
    setIntro(false);
  }, []);
  const signedIn = useCallback(() => {
    setIntro(true);
    void refresh();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const refresh = useCallback(
    () =>
      fetchStatus()
        .then((s) => {
          setStatus(s);
          setError(null);
        })
        .catch((e: unknown) =>
          setError(e instanceof Error ? e.message : String(e)),
        ),
    [],
  );

  useEffect(() => {
    void refresh();
    return onSignedOut(() => void refresh());
  }, [refresh]);

  // When the connection (or the PC) comes back, pick up where we were.
  useEffect(() => {
    if (!error) return;
    const again = () => void refresh();
    const id = window.setInterval(again, 15000);
    window.addEventListener("online", again);
    return () => {
      window.clearInterval(id);
      window.removeEventListener("online", again);
    };
  }, [error, refresh]);

  const overlay = intro && (
    <Intro onDone={endIntro} kids={!!status?.profile?.kids} />
  );
  const signOut = () => {
    setChoosing("");
    void logout().finally(() => void refresh());
  };

  if (error) {
    // Offline (or the PC is off): saved videos still play.
    if (listSaved().length > 0 || location.pathname === "/downloads") {
      return (
        <main className="min-h-dvh text-zinc-100">
          <p className="bg-amber-950/60 p-3 text-center text-sm text-amber-200">
            You are offline. Showing videos saved on this device.
          </p>
          <DownloadsPage />
        </main>
      );
    }
    return (
      <main className="p-8 text-red-400">
        Could not reach DriveFlix: {error}
      </main>
    );
  }
  if (!status) return <main className="min-h-dvh">{overlay}</main>;
  if (status.setup_needed)
    return (
      <>
        {overlay}
        <SetupScreen
          allowedHere={status.setup_allowed_here}
          onDone={signedIn}
        />
      </>
    );
  if (!status.user)
    return (
      <>
        {overlay}
        <LoginScreen
          onSignedIn={signedIn}
          pausedUntil={status.login_paused_until}
        />
      </>
    );
  if (!status.profile || choosing)
    return (
      <>
        {overlay}
        <WhoIsWatching
          key={choosing}
          startManaging={choosing === "manage"}
          onChosen={() => {
            // Start the new profile at Home, and only show the app once
            // it knows who is watching (no flash of the previous profile).
            if (location.pathname !== "/") navigate("/", { replace: true });
            void refresh().then(() => setChoosing(""));
          }}
          onSignOut={signOut}
        />
      </>
    );
  // The app sees the profile: kids look and kids rules follow it.
  const me: User = {
    ...status.user,
    kids: status.profile.kids,
    profile: status.profile,
    admin_here: status.admin_here !== false,
  };
  return (
    <>
      {overlay}
      <UserContext.Provider value={me}>
        <Routes
          user={me}
          onSignOut={signOut}
          onSwitch={(mode) => setChoosing(mode)}
        />
      </UserContext.Provider>
    </>
  );
}

function Routes({
  user,
  onSignOut,
  onSwitch,
}: {
  user: User;
  onSignOut: () => void;
  onSwitch: (mode: "pick" | "manage") => void;
}) {
  const { path } = useLocation();
  let m: Record<string, string> | null;

  if ((m = matchPath("/watch/:id", path)))
    return <PlayerPage fileId={Number(m.id)} />;

  let page: React.ReactNode;
  if (path === "/") page = <HomePage />;
  else if (path === "/movies") page = <BrowsePage key="movie" kind="movie" />;
  else if (path === "/shows") page = <BrowsePage key="show" kind="show" />;
  else if (path === "/videos") page = <BrowsePage key="video" kind="video" />;
  else if (path === "/mylist") page = <MyListPage />;
  else if (path === "/search") page = <SearchPage />;
  else if ((m = matchPath("/title/:id", path)))
    page = <TitlePage key={m.id} id={Number(m.id)} />;
  else if (path === "/admin" && user.role === "admin" && !user.kids)
    page = <AdminPage me={user} />;
  else if (path === "/account" && !user.kids)
    page = <AccountPage me={user} onSignOut={onSignOut} />;
  else if (path === "/about") page = <AboutPage />;
  else if (path === "/downloads") page = <DownloadsPage />;
  else page = <p className="gutter page-top text-zinc-400">Page not found.</p>;

  return (
    <Shell user={user} onSignOut={onSignOut} onSwitch={onSwitch}>
      {page}
    </Shell>
  );
}
