import { useEffect, useState } from "react";
import { fetchHealth, formatUptime, type Health } from "./health";
import LibraryPanel from "./LibraryPanel";

export default function App() {
  const [health, setHealth] = useState<Health | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const ctrl = new AbortController();
    fetchHealth(ctrl.signal)
      .then(setHealth)
      .catch((e: unknown) => {
        if (!ctrl.signal.aborted) setError(e instanceof Error ? e.message : String(e));
      });
    return () => ctrl.abort();
  }, []);

  return (
    <main className="flex min-h-dvh flex-col items-center gap-8 px-4 py-12 text-zinc-100">
      <h1 className="text-5xl font-black tracking-tight text-red-600 sm:text-6xl">DriveFlix</h1>
      <p className="max-w-md text-center text-zinc-400">
        Your movies and shows, straight from the drive. The full library view is coming soon.
      </p>

      <section className="w-full max-w-sm rounded-xl bg-zinc-900 p-5 text-sm ring-1 ring-zinc-800">
        <h2 className="mb-3 font-semibold text-zinc-200">Server status</h2>
        {error && <p className="text-red-400">Could not reach the server: {error}</p>}
        {!error && !health && <p className="text-zinc-500">Checking...</p>}
        {health && (
          <dl className="grid grid-cols-2 gap-y-2">
            <dt className="text-zinc-500">Status</dt>
            <dd className={health.status === "ok" ? "text-green-400" : "text-amber-400"}>
              {health.status === "ok" ? "Running" : "Needs attention"}
            </dd>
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
        )}
      </section>

      <LibraryPanel />

      <footer className="max-w-2xl text-center text-xs text-zinc-500">
        This product uses the TMDB API but is not endorsed or certified by TMDB.
      </footer>
    </main>
  );
}
