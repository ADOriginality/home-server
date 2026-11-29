import { useEffect, useState, type FormEvent } from "react";
import { deleteSaverCopies, fetchSettings, saveSettings, type Settings } from "./admin";
import { errorMessage } from "./api";
import { formatBytes } from "./offline";
import { Button, Card } from "./ui";

export default function SettingsPanel() {
  const [s, setS] = useState<Settings | null>(null);
  const [key, setKey] = useState("");
  const [rescan, setRescan] = useState("30");
  const [error, setError] = useState<string | null>(null);
  const [note, setNote] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const show = (v: Settings) => {
    setS(v);
    setRescan(String(v.rescan_minutes));
  };
  useEffect(() => {
    fetchSettings().then(show, (e) => setError(errorMessage(e)));
  }, []);
  // Keep the copy progress fresh while copies are being made.
  const running = !!s?.saver?.running;
  useEffect(() => {
    if (!running) return;
    const id = window.setInterval(() => fetchSettings().then(show, () => undefined), 10000);
    return () => window.clearInterval(id);
  }, [running]);

  const save = async (p: Parameters<typeof saveSettings>[0], done: string) => {
    setBusy(true);
    setError(null);
    setNote(null);
    try {
      show(await saveSettings(p));
      setNote(done);
      return true;
    } catch (e) {
      setError(errorMessage(e));
      return false;
    } finally {
      setBusy(false);
    }
  };

  const saveKey = async (e: FormEvent) => {
    e.preventDefault();
    if (await save({ tmdb_key: key }, "TMDB key saved. Posters and descriptions are being fetched now.")) setKey("");
  };

  if (!s) {
    return <Card title="Settings">{error ? <p className="text-red-400">{error}</p> : <p className="text-zinc-500">Loading...</p>}</Card>;
  }
  return (
    <Card title="Settings">
      {error && <p role="alert" className="mb-3 text-red-400">{error}</p>}
      {note && <p className="mb-3 text-green-400">{note}</p>}
      {s.restart_needed && (
        <p className="mb-4 rounded-lg bg-amber-950/50 p-3 text-amber-200 ring-1 ring-amber-900">
          Some changes apply the next time DriveFlix starts. Use Quit in the tray icon, then open DriveFlix again.
        </p>
      )}

      <form onSubmit={saveKey} className="space-y-2">
        <h3 className="font-semibold text-zinc-200">Posters and descriptions (TMDB)</h3>
        <p className="text-zinc-400">
          {s.tmdb_key_set ? `A key is saved${s.tmdb_key_hint ? ` (${s.tmdb_key_hint})` : ""}.` : "No key yet."} Get a free key at themoviedb.org: Settings,
          API, then copy the API Key.
        </p>
        {s.tmdb_from_env && <p className="text-xs text-zinc-500">A key is also set by the DRIVEFLIX_TMDB_API_KEY environment variable.</p>}
        <div className="flex flex-wrap gap-2">
          <input
            type="password"
            autoComplete="off"
            spellCheck={false}
            aria-label="TMDB API key"
            placeholder={s.tmdb_key_set ? "Paste a new key to replace it" : "Paste your TMDB API key"}
            value={key}
            onChange={(e) => setKey(e.target.value)}
            className="min-h-11 min-w-0 flex-1 rounded-xl bg-black/30 px-3.5 text-zinc-100 ring-1 ring-white/15 focus:ring-2 focus:ring-red-600 focus:outline-none"
          />
          <Button type="submit" disabled={busy || key.trim() === ""}>
            Save key
          </Button>
          {s.tmdb_key_set && !s.tmdb_from_env && (
            <Button type="button" variant="danger" disabled={busy} onClick={() => void save({ tmdb_key: "" }, "TMDB key removed.")}>
              Remove
            </Button>
          )}
        </div>
      </form>

      <div className="mt-6 space-y-2 border-t border-zinc-800 pt-5">
        <h3 className="font-semibold text-zinc-200">Data saver</h3>
        <label className="flex min-h-11 items-start gap-3 text-zinc-300">
          <input
            type="checkbox"
            checked={s.saver_copies}
            disabled={busy}
            onChange={(e) => void save({ saver_copies: e.target.checked }, e.target.checked ? "Data saver copies turned on." : "Data saver copies paused.")}
            className="mt-3 size-5 accent-red-600"
          />
          <span className="pt-2.5">
            Make a smaller copy of each video for watching away from home
            <span className="block text-sm text-zinc-500">
              480p at about 450 MB an hour instead of 1.5 GB or more. Away from home DriveFlix plays these automatically, and anyone can switch in
              the player. This PC makes them slowly in the background, newest videos first.
            </span>
          </span>
        </label>
        <label className="flex min-h-11 items-start gap-3 text-zinc-300">
          <input
            type="checkbox"
            checked={s.saver_remote_only}
            disabled={busy}
            onChange={(e) => void save({ saver_remote_only: e.target.checked }, e.target.checked ? "Away from home now always uses data saver." : "Full quality is allowed away from home again.")}
            className="mt-3 size-5 accent-red-600"
          />
          <span className="pt-2.5">
            Away from home, always use the data saver copy
            <span className="block text-sm text-zinc-500">
              Turns off the Full quality choice outside your home network, so nobody can use up your internet or their mobile data by accident.
              Videos without a copy yet still play in full quality.
            </span>
          </span>
        </label>
        {s.saver && (
          <div className="rounded-lg bg-zinc-800/50 p-3 text-zinc-400">
            <p>
              {s.saver.ready} ready, {s.saver.waiting} to go{s.saver.failed ? `, ${s.saver.failed} could not be made (see the log)` : ""}. Using{" "}
              {formatBytes(s.saver.size_bytes)} on the drive.
            </p>
            {s.saver.running && s.saver.total > 0 && (
              <p className="mt-1 text-zinc-300">
                Working on {s.saver.current || "a video"} ({s.saver.done + 1} of {s.saver.total})
              </p>
            )}
            {s.saver.size_bytes > 0 && (
              <Button
                type="button"
                variant="danger"
                className="mt-3"
                disabled={busy}
                onClick={() => {
                  if (!confirm("Delete all data saver copies? They are made again later if copies stay turned on.")) return;
                  setBusy(true);
                  deleteSaverCopies().then(
                    (v) => {
                      show(v);
                      setBusy(false);
                      setNote("Copies deleted.");
                    },
                    (e) => {
                      setBusy(false);
                      setError(errorMessage(e));
                    },
                  );
                }}
              >
                Delete copies to free space
              </Button>
            )}
          </div>
        )}
      </div>

      <div className="mt-6 space-y-2 border-t border-zinc-800 pt-5">
        <h3 className="font-semibold text-zinc-200">Watching on your home Wi-Fi</h3>
        <label className="flex min-h-11 items-start gap-3 text-zinc-300">
          <input
            type="checkbox"
            checked={s.bind_lan}
            disabled={busy}
            onChange={(e) => void save({ bind_lan: e.target.checked }, "Saved.")}
            className="mt-3 size-5 accent-red-600"
          />
          <span className="pt-2.5">
            Let phones and TVs on this network open DriveFlix directly
            <span className="block text-sm text-zinc-500">
              They go to this computer's address on port {s.port}. Windows may ask to allow DriveFlix through the firewall. Remote access works either way.
            </span>
          </span>
        </label>
      </div>

      <form
        className="mt-6 space-y-2 border-t border-zinc-800 pt-5"
        onSubmit={(e) => {
          e.preventDefault();
          void save({ rescan_minutes: Number(rescan) }, "Saved.");
        }}
      >
        <h3 className="font-semibold text-zinc-200">Checking the drive for new videos</h3>
        <label className="flex flex-wrap items-center gap-2 text-zinc-300">
          Look for new videos every
          <input
            type="number"
            min={0}
            max={1440}
            inputMode="numeric"
            aria-label="Minutes between scans"
            value={rescan}
            onChange={(e) => setRescan(e.target.value)}
            className="min-h-11 w-24 rounded-xl bg-black/30 px-3.5 text-zinc-100 ring-1 ring-white/15"
          />
          minutes
          <Button type="submit" variant="plain" disabled={busy || rescan === String(s.rescan_minutes)}>
            Save
          </Button>
        </label>
        <p className="text-sm text-zinc-500">0 turns this off. You can always press Scan now in Library.</p>
      </form>

      <div className="mt-6 border-t border-zinc-800 pt-5 text-zinc-400">
        <h3 className="mb-1 font-semibold text-zinc-200">Videos folder</h3>
        Clips such as lessons go in <code className="text-zinc-200">{s.videos_folder || "Media\\Videos"}</code>, with a folder per category (Science, History) and a folder per
        collection inside it. Put kid-safe ones in the <code className="text-zinc-200">Kids</code> folder inside it.
      </div>
    </Card>
  );
}
