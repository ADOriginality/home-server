import { useState } from "react";
import { fixMatch, searchTMDB, titleLabel, type TMDBResult, type TitleItem } from "./library";

/** Lets the admin pick the right TMDB entry for a title. */
export default function FixMatch({ title, onDone }: { title: Pick<TitleItem, "id" | "kind" | "name">; onDone: () => void }) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState(title.name);
  const [results, setResults] = useState<TMDBResult[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const run = async (fn: () => Promise<void>) => {
    setBusy(true);
    setError(null);
    try {
      await fn();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  };

  if (!open) {
    return (
      <button type="button" onClick={() => setOpen(true)} className="min-h-11 shrink-0 rounded-lg px-3 text-amber-300 ring-1 ring-amber-800 hover:bg-amber-900/40">
        Fix match
      </button>
    );
  }
  return (
    <div className="mt-2 w-full">
      <form
        className="flex gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          void run(async () => setResults(await searchTMDB(title.kind, query)));
        }}
      >
        <input
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          aria-label="Search TMDB"
          className="min-h-11 min-w-0 flex-1 rounded-xl bg-black/30 px-3.5 text-zinc-100 ring-1 ring-white/15"
        />
        <button type="submit" disabled={busy} className="min-h-11 rounded-lg bg-zinc-700 px-3 text-zinc-100">
          Search
        </button>
      </form>
      {error && <p className="mt-2 text-red-400">{error}</p>}
      {results && results.length === 0 && <p className="mt-2 text-zinc-400">No results. Try a shorter name.</p>}
      {results && results.length > 0 && (
        <ul className="mt-2 divide-y divide-zinc-800">
          {results.map((r) => (
            <li key={r.id}>
              <button
                type="button"
                disabled={busy}
                onClick={() => void run(async () => {
                  await fixMatch(title.id, r.id);
                  onDone();
                })}
                className="min-h-11 w-full py-2 text-left hover:bg-zinc-800/60"
              >
                <span className="text-zinc-100">{titleLabel(r)}</span>
                {r.overview && <span className="line-clamp-2 block text-xs text-zinc-500">{r.overview}</span>}
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
