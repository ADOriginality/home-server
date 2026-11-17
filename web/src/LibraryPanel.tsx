import { useCallback, useEffect, useState } from "react";
import FixMatch from "./FixMatch";
import {
  describeScan,
  fetchSummary,
  fetchTitles,
  showSize,
  startScan,
  titleLabel,
  type FileNote,
  type LibrarySummary,
  type TitleItem,
} from "./library";

export default function LibraryPanel() {
  const [summary, setSummary] = useState<LibrarySummary | null>(null);
  const [titles, setTitles] = useState<TitleItem[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [requested, setRequested] = useState(false);

  const load = useCallback(async () => {
    try {
      const [s, t] = await Promise.all([fetchSummary(), fetchTitles()]);
      setSummary(s);
      setTitles(t);
      setError(null);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  // While a scan runs, refresh every 2 seconds.
  const scanning = (summary?.scanning ?? false) || (summary?.metadata_running ?? false) || requested;
  useEffect(() => {
    if (!scanning) return;
    const id = window.setInterval(() => {
      void load().then(() => setRequested(false));
    }, 2000);
    return () => window.clearInterval(id);
  }, [scanning, load]);

  const onScan = async () => {
    setRequested(true);
    try {
      await startScan();
    } catch (e) {
      setRequested(false);
      setError(e instanceof Error ? e.message : String(e));
    }
  };

  const movies = titles.filter((t) => t.kind === "movie");
  const shows = titles.filter((t) => t.kind === "show" && t.section !== "videos");
  const videos = titles.filter((t) => t.section === "videos");

  return (
    <section className="w-full max-w-3xl rounded-lg bg-[#1f1f1f] p-5 text-sm shadow-lg shadow-black/30 sm:p-6">
      <div className="mb-4 flex items-center justify-between gap-4">
        <h2 className="font-semibold text-zinc-200">Library</h2>
        <button
          type="button"
          onClick={onScan}
          disabled={scanning}
          className="min-h-11 rounded-lg bg-red-600 px-4 font-semibold text-white hover:bg-red-500 disabled:cursor-wait disabled:opacity-60"
        >
          {scanning ? "Scanning..." : "Scan now"}
        </button>
      </div>

      {error && <p className="mb-3 text-red-400">{error}</p>}
      {!summary && !error && <p className="text-zinc-500">Loading...</p>}

      {summary && (
        <>
          <dl className="mb-3 grid grid-cols-3 gap-3 text-center">
            <Stat label="Movies" value={summary.movies} />
            <Stat label="Shows" value={summary.shows} />
            <Stat label="Episodes" value={summary.episodes} />
          </dl>
          <p className="mb-2 text-zinc-400">{describeScan(summary.last_scan, summary.scanning || requested)}</p>
          {summary.metadata_running && <p className="mb-2 text-zinc-400">Fetching posters and descriptions...</p>}
          {!summary.tmdb_configured && (
            <p className="mb-2 text-zinc-400">
              Posters and descriptions are off. Paste your free TMDB API key in Settings below.
            </p>
          )}
          <div className="mb-5" />

          {titles.length === 0 && (
            <p className="text-zinc-400">
              No videos found yet. Put movies in <code className="text-zinc-200">Media\Movies</code> and shows in{" "}
              <code className="text-zinc-200">Media\Shows</code>, then press Scan now.
            </p>
          )}

          <TitleList heading="Movies" items={movies} detail={() => ""} />
          <TitleList heading="Shows" items={shows} detail={showSize} />
          <TitleList heading="Videos" items={videos} detail={(t) => `${t.episodes} video${t.episodes === 1 ? "" : "s"}`} />

          {summary.needs_match.length > 0 && (
            <div className="mb-5 rounded-lg bg-amber-950/40 p-3 ring-1 ring-amber-900/60">
              <h3 className="font-semibold text-amber-300">Titles TMDB could not match ({summary.needs_match.length})</h3>
              <p className="mb-2 text-xs text-amber-200/70">Search for the right one, or add [tmdbid-123] to the folder name.</p>
              <ul className="divide-y divide-amber-900/40">
                {summary.needs_match.map((t) => (
                  <li key={t.id} className="flex flex-wrap items-center justify-between gap-2 py-2">
                    <span className="text-zinc-200">
                      {titleLabel(t)}
                      {t.metadata_error && <span className="block text-xs text-zinc-400">{t.metadata_error}</span>}
                    </span>
                    <FixMatch title={t} onDone={() => void load()} />
                  </li>
                ))}
              </ul>
            </div>
          )}

          <FileNotes
            heading="Files DriveFlix could not sort"
            hint="Rename these to match the examples in the README.txt files inside Media\Movies and Media\Shows."
            notes={summary.unplaced}
          />
          <FileNotes
            heading="Files DriveFlix could not read"
            hint="These may be damaged or still copying. They will be checked again when they change."
            notes={summary.problems}
          />
        </>
      )}
    </section>
  );
}

function Stat({ label, value }: { label: string; value: number }) {
  return (
    <div className="rounded-lg bg-zinc-800/60 py-3">
      <dd className="text-2xl font-bold text-zinc-100">{value}</dd>
      <dt className="text-xs text-zinc-500">{label}</dt>
    </div>
  );
}

function TitleList({
  heading,
  items,
  detail,
}: {
  heading: string;
  items: TitleItem[];
  detail: (t: TitleItem) => string;
}) {
  if (items.length === 0) return null;
  return (
    <div className="mb-5">
      <h3 className="mb-2 text-xs font-semibold tracking-wide text-zinc-500 uppercase">{heading}</h3>
      <ul className="divide-y divide-zinc-800">
        {items.map((t) => (
          <li key={t.id} className="flex items-center justify-between gap-4 py-2">
            <span className="flex items-center gap-3 text-zinc-100">
              {t.poster_url ? (
                <img src={t.poster_url} alt="" loading="lazy" className="h-15 w-10 shrink-0 rounded bg-zinc-800 object-cover" />
              ) : (
                <span className="h-15 w-10 shrink-0 rounded bg-zinc-800" />
              )}
              {titleLabel(t)}
            </span>
            <span className="shrink-0 text-zinc-500">{detail(t)}</span>
          </li>
        ))}
      </ul>
    </div>
  );
}

function FileNotes({ heading, hint, notes }: { heading: string; hint: string; notes: FileNote[] }) {
  if (notes.length === 0) return null;
  return (
    <div className="mb-5 rounded-lg bg-amber-950/40 p-3 ring-1 ring-amber-900/60">
      <h3 className="font-semibold text-amber-300">
        {heading} ({notes.length})
      </h3>
      <p className="mb-2 text-xs text-amber-200/70">{hint}</p>
      <ul className="space-y-2">
        {notes.map((n) => (
          <li key={n.rel_path}>
            <div className="break-all text-zinc-200">{n.rel_path}</div>
            <div className="text-xs text-zinc-400">{n.reason}</div>
          </li>
        ))}
      </ul>
    </div>
  );
}
