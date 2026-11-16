import { useCallback, useEffect, useState } from "react";
import AccountPanel from "./AccountPanel";
import { onSignedOut } from "./api";
import { fetchStatus, logout, type AuthStatus, type User } from "./auth";
import { LoginScreen, SetupScreen } from "./AuthScreens";
import { fetchHealth, formatUptime, type Health } from "./health";
import LibraryPanel from "./LibraryPanel";
import { Button, Card, Logo } from "./ui";
import UsersPanel from "./UsersPanel";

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
    return <main className="p-8 text-red-400">Could not reach DriveFlix: {error}</main>;
  }
  if (!status) return <main className="p-8 text-zinc-500">Loading...</main>;
  if (status.setup_needed) return <SetupScreen allowedHere={status.setup_allowed_here} onDone={refresh} />;
  if (!status.user) return <LoginScreen onSignedIn={refresh} pausedUntil={status.login_paused_until} />;
  return <Home user={status.user} onSignOut={() => void logout().finally(refresh)} />;
}

function Home({ user, onSignOut }: { user: User; onSignOut: () => void }) {
  const [health, setHealth] = useState<Health | null>(null);
  useEffect(() => {
    const ctrl = new AbortController();
    fetchHealth(ctrl.signal).then(setHealth).catch(() => undefined);
    return () => ctrl.abort();
  }, []);

  return (
    <main className="flex min-h-dvh flex-col items-center gap-8 px-4 py-8 text-zinc-100">
      <header className="flex w-full max-w-2xl items-center justify-between">
        <Logo className="text-3xl" />
        <span className="flex items-center gap-3 text-sm text-zinc-400">
          {user.username}
          <Button variant="plain" onClick={onSignOut}>
            Sign out
          </Button>
        </span>
      </header>
      <p className="max-w-md text-center text-zinc-400">
        Your movies and shows, straight from the drive. The full library and player arrive in the next update.
      </p>

      {user.role === "admin" && health && (
        <Card title="Server status">
          <dl className="grid grid-cols-2 gap-y-2">
            <dt className="text-zinc-500">Status</dt>
            <dd className={health.status === "ok" ? "text-green-400" : "text-amber-400"}>{health.status === "ok" ? "Running" : "Needs attention"}</dd>
            <dt className="text-zinc-500">Version</dt>
            <dd>{health.version}</dd>
            <dt className="text-zinc-500">Up for</dt>
            <dd>{formatUptime(health.uptime_s)}</dd>
            <dt className="text-zinc-500">Database</dt>
            <dd>
              {health.database} (schema {health.schema_version})
            </dd>
            <dt className="text-zinc-500">ffmpeg</dt>
            <dd>{health.ffmpeg && health.ffprobe ? "Found" : "Missing from bin folder"}</dd>
          </dl>
        </Card>
      )}

      {user.role === "admin" && <LibraryPanel />}
      {user.role === "admin" && <UsersPanel me={user} />}
      <AccountPanel />

      <footer className="max-w-2xl text-center text-xs text-zinc-500">
        This product uses the TMDB API but is not endorsed or certified by TMDB.
      </footer>
    </main>
  );
}
