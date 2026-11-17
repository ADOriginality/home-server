import { useEffect, useState, type FormEvent } from "react";
import { fetchSettings, saveSettings, type Settings } from "./admin";
import { errorMessage } from "./api";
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
            className="min-h-11 min-w-0 flex-1 rounded-lg bg-zinc-800 px-3 text-zinc-100 ring-1 ring-zinc-700 focus:ring-2 focus:ring-red-600 focus:outline-none"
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
            className="min-h-11 w-24 rounded-lg bg-zinc-800 px-3 text-zinc-100 ring-1 ring-zinc-700"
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
