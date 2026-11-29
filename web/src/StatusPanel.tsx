import { useEffect, useState } from "react";
import { backupNow, fetchAdminStatus, fetchLogs, shutdownServer, type AdminStatus } from "./admin";
import { errorMessage } from "./api";
import { formatUptime } from "./health";
import { formatBytes } from "./offline";
import { Button, Card } from "./ui";

export default function StatusPanel() {
  const [st, setSt] = useState<AdminStatus | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [logs, setLogs] = useState<string[] | null>(null);
  const [stopped, setStopped] = useState(false);
  const [backingUp, setBackingUp] = useState(false);

  useEffect(() => {
    const load = () => fetchAdminStatus().then(setSt, (e) => setError(errorMessage(e)));
    void load();
    const id = window.setInterval(() => void load(), 15000);
    return () => window.clearInterval(id);
  }, []);

  if (stopped) {
    return (
      <Card title="DriveFlix has stopped">
        <p className="text-green-400">Everything is saved. It is now safe to unplug the drive.</p>
        <p className="mt-2 text-zinc-400">To start again, double click DriveFlix.exe on the drive.</p>
      </Card>
    );
  }
  if (error) return <p className="text-red-400">{error}</p>;
  if (!st) return null;
  const used = st.disk ? 1 - st.disk.free_bytes / st.disk.total_bytes : 0;

  return (
    <Card
      title="Server status"
      actions={
        <Button
          variant="plain"
          onClick={() => {
            if (!confirm("Stop DriveFlix so the drive can be unplugged? Anyone watching will be stopped.")) return;
            shutdownServer().then(() => setStopped(true), (e) => setError(errorMessage(e)));
          }}
        >
          Safe to unplug
        </Button>
      }
    >
      {st.recovered_from && (
        <p className="mb-3 rounded-lg bg-amber-950/60 p-3 text-amber-200 ring-1 ring-amber-900">
          The database was damaged (probably the drive was unplugged while DriveFlix was running) and was restored from the backup{" "}
          {st.recovered_from}. Watch progress since that backup may be missing.
        </p>
      )}
      <dl className="grid grid-cols-[8rem_1fr] gap-y-2">
        <dt className="text-zinc-500">Version</dt>
        <dd>{st.version}</dd>
        <dt className="text-zinc-500">Up for</dt>
        <dd>{formatUptime(st.uptime_s)}</dd>
        {st.disk && (
          <>
            <dt className="text-zinc-500">Drive space</dt>
            <dd>
              <span className={st.low_space ? "text-amber-300" : ""}>
                {formatBytes(st.disk.free_bytes)} free of {formatBytes(st.disk.total_bytes)}
              </span>
              <div className="mt-1 h-1.5 w-full max-w-xs rounded bg-zinc-800">
                <div className={`h-1.5 rounded ${st.low_space ? "bg-amber-400" : "bg-zinc-400"}`} style={{ width: `${Math.round(used * 100)}%` }} />
              </div>
            </dd>
          </>
        )}
        <dt className="text-zinc-500">Last backup</dt>
        <dd className="flex flex-wrap items-center gap-3">
          {st.last_backup ? new Date(st.last_backup).toLocaleString() : "Not yet (made within a minute of starting)"}
          <button
            type="button"
            disabled={backingUp}
            className="min-h-11 text-zinc-300 underline-offset-4 hover:underline disabled:opacity-50"
            onClick={() => {
              setBackingUp(true);
              backupNow()
                .then(setSt, (e) => setError(errorMessage(e)))
                .finally(() => setBackingUp(false));
            }}
          >
            {backingUp ? "Backing up..." : "Back up now"}
          </button>
        </dd>
        {st.storage && (
          <>
            <dt className="text-zinc-500">Library size</dt>
            <dd className="text-zinc-300">
              Movies {formatBytes(st.storage.movies)}, shows {formatBytes(st.storage.shows)}, videos {formatBytes(st.storage.videos)}
              {st.storage.saver > 0 ? `, data saver copies ${formatBytes(st.storage.saver)}` : ""}
            </dd>
          </>
        )}
        <dt className="text-zinc-500">Watching now</dt>
        <dd>
          {st.watching.length === 0
            ? "Nobody"
            : st.watching.map((w) => (
                <span key={w.username + w.label} className="block">
                  {w.username}: {w.label}
                </span>
              ))}
        </dd>
      </dl>
      <div className="mt-4">
        <button type="button" className="min-h-11 text-zinc-300 hover:underline" onClick={() => (logs ? setLogs(null) : void fetchLogs().then(setLogs))}>
          {logs ? "Hide log" : "Show log"}
        </button>
        {logs && (
          <pre className="mt-2 max-h-80 overflow-auto rounded-lg bg-black p-3 text-xs leading-relaxed text-zinc-400">
            {logs
              .map((l) => {
                try {
                  const o = JSON.parse(l) as Record<string, unknown>;
                  const { time, level, msg, ...rest } = o;
                  const extra = Object.entries(rest)
                    .map(([k, v]) => `${k}=${typeof v === "string" ? v : JSON.stringify(v)}`)
                    .join(" ");
                  return `${String(time).replace("T", " ").slice(0, 19)} ${level} ${msg} ${extra}`;
                } catch {
                  return l;
                }
              })
              .reverse()
              .join("\n")}
          </pre>
        )}
      </div>
    </Card>
  );
}
