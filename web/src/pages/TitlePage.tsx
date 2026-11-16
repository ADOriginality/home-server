import { useEffect, useState } from "react";
import { errorMessage } from "../api";
import { PlayIcon, ProgressBar } from "../Cards";
import DownloadButton from "../DownloadButton";
import { fetchTitle, setWatched, type Episode, type TitleDetail } from "../catalog";
import { formatTime, fraction } from "../player";
import { Link, navigate } from "../router";

export default function TitlePage({ id }: { id: number }) {
  const [t, setT] = useState<TitleDetail | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [season, setSeason] = useState<number | null>(null);

  const load = () =>
    fetchTitle(id).then(
      (d) => {
        setT(d);
        setError(null);
        if (new URLSearchParams(location.search).get("play") === "1" && d.play) {
          navigate(`/watch/${d.play.file_id}`, { replace: true });
        }
      },
      (e) => setError(errorMessage(e)),
    );
  useEffect(() => {
    void load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id]);

  if (error) return <p className="p-8 text-red-400">{error}</p>;
  if (!t) return <div className="m-8 h-64 animate-pulse rounded-xl bg-zinc-900" />;

  const seasons = t.seasons;
  const current = seasons.find((s) => s.number === season) ?? seasons.find((s) => s.number > 0) ?? seasons[0];
  const extras = t.files.filter((f) => f.extra);
  const runtime = t.runtime_min ? `${Math.floor(t.runtime_min / 60) ? `${Math.floor(t.runtime_min / 60)}h ` : ""}${t.runtime_min % 60}m` : "";
  const toggleWatched = () => void setWatched(t.id, !t.watched).then(load, (e) => setError(errorMessage(e)));

  return (
    <div className="pb-12">
      <section className="relative -mt-14 min-h-[55vh] w-full overflow-hidden">
        {t.backdrop_url && <img src={t.backdrop_url} alt="" className="absolute inset-0 size-full object-cover" />}
        <div className="absolute inset-0 bg-gradient-to-t from-[#0b0b0f] via-[#0b0b0f]/70 to-[#0b0b0f]/20" />
        <div className="relative flex min-h-[55vh] items-end gap-6 px-4 pt-24 pb-6 sm:px-8">
          {t.poster_url && (
            <img src={t.poster_url} alt="" className="hidden aspect-[2/3] w-44 shrink-0 rounded-lg shadow-2xl ring-1 ring-white/10 sm:block" />
          )}
          <div className="max-w-2xl">
            <h1 className="text-3xl font-black sm:text-5xl">{t.name}</h1>
            <p className="mt-2 flex flex-wrap gap-x-3 text-sm text-zinc-300">
              {t.year && <span>{t.year}</span>}
              {runtime && <span>{runtime}</span>}
              {t.rating ? <span>{t.rating.toFixed(1)} / 10</span> : null}
              {t.kind === "show" && <span>{t.seasons.filter((s) => s.number > 0).length || t.seasons.length} seasons</span>}
              {t.genres.length > 0 && <span>{t.genres.join(", ")}</span>}
            </p>
            {t.tagline && <p className="mt-3 text-zinc-400 italic">{t.tagline}</p>}
            {t.overview && <p className="mt-3 text-zinc-200">{t.overview}</p>}
            <div className="mt-5 flex flex-wrap gap-3">
              {t.play && (
                <Link
                  to={`/watch/${t.play.file_id}`}
                  className="flex min-h-11 items-center gap-2 rounded-md bg-white px-5 font-semibold text-black hover:bg-zinc-200"
                >
                  <PlayIcon className="size-5" />
                  {t.play.resume ? `Resume ${t.kind === "show" ? t.play.label.replace(t.name + " ", "") : `from ${formatTime(t.play.position_s)}`}` : t.kind === "show" ? `Play ${t.play.label.replace(t.name + " ", "")}` : "Play"}
                </Link>
              )}
              <button
                type="button"
                onClick={toggleWatched}
                className="min-h-11 rounded-md bg-zinc-700/80 px-5 font-semibold hover:bg-zinc-600"
                aria-pressed={t.watched}
              >
                {t.watched ? "Watched" : "Mark watched"}
              </button>
              {t.kind === "movie" && t.play && <DownloadButton fileId={t.play.file_id} titleId={t.id} label={t.name} />}
            </div>
            {t.cast && t.cast.length > 0 && (
              <p className="mt-4 text-sm text-zinc-400">
                <span className="text-zinc-500">Cast: </span>
                {t.cast.slice(0, 6).map((c) => c.name).join(", ")}
              </p>
            )}
          </div>
        </div>
      </section>

      {seasons.length > 0 && current && (
        <section className="px-4 sm:px-8">
          <div className="no-scrollbar mb-4 flex gap-2 overflow-x-auto">
            {seasons.map((s) => (
              <button
                key={s.number}
                type="button"
                onClick={() => setSeason(s.number)}
                className={`min-h-11 shrink-0 rounded-full px-4 text-sm ring-1 ${s.number === current.number ? "bg-white font-semibold text-black ring-white" : "text-zinc-300 ring-zinc-700 hover:bg-zinc-800"}`}
              >
                {s.number === 0 ? "Specials" : `Season ${s.number}`}
              </button>
            ))}
          </div>
          <ol className="space-y-3">
            {current.episodes.map((e) => (
              <EpisodeRow key={e.id} ep={e} />
            ))}
          </ol>
        </section>
      )}

      {t.kind === "movie" && t.files.filter((f) => !f.extra).length > 1 && (
        <section className="px-4 sm:px-8">
          <h2 className="mb-3 text-lg font-semibold">Parts</h2>
          <ul className="space-y-2">
            {t.files
              .filter((f) => !f.extra)
              .map((f) => (
                <li key={f.id}>
                  <Link to={`/watch/${f.id}`} className="flex min-h-11 items-center gap-3 rounded-md bg-zinc-900 px-4 hover:bg-zinc-800">
                    <PlayIcon className="size-4" /> Part {f.part || 1}
                  </Link>
                </li>
              ))}
          </ul>
        </section>
      )}

      {extras.length > 0 && (
        <section className="mt-8 px-4 sm:px-8">
          <h2 className="mb-3 text-lg font-semibold">Extras</h2>
          <ul className="space-y-2">
            {extras.map((f) => (
              <li key={f.id}>
                <Link to={`/watch/${f.id}`} className="flex min-h-11 items-center gap-3 rounded-md bg-zinc-900 px-4 hover:bg-zinc-800">
                  <PlayIcon className="size-4" /> {f.rel_path.split("/").pop()?.replace(/\.[^.]+$/, "")}
                </Link>
              </li>
            ))}
          </ul>
        </section>
      )}
    </div>
  );
}

function EpisodeRow({ ep }: { ep: Episode }) {
  const file = ep.files[0];
  if (!file) return null;
  const p = file.progress;
  const label = ep.number_end > ep.number ? `${ep.number}-${ep.number_end}` : `${ep.number}`;
  return (
    <li>
      <Link to={`/watch/${file.id}`} className="group flex gap-4 rounded-lg p-2 hover:bg-zinc-900">
        <div className="relative aspect-video w-36 shrink-0 overflow-hidden rounded-md bg-zinc-800 sm:w-52">
          {ep.still_url && <img src={ep.still_url} alt="" loading="lazy" className="size-full object-cover" />}
          <div className="absolute inset-0 flex items-center justify-center opacity-0 group-hover:opacity-100">
            <PlayIcon className="size-10 text-white drop-shadow" />
          </div>
          <div className="absolute inset-x-0 bottom-0">
            <ProgressBar value={p?.completed ? 1 : fraction(p?.position_s, p?.duration_s || file.duration_s)} />
          </div>
        </div>
        <div className="min-w-0 py-1">
          <h3 className="font-semibold text-zinc-100">
            {label}. {ep.name || `Episode ${label}`}
            {p?.completed && <span className="ml-2 text-xs font-normal text-zinc-500">Watched</span>}
          </h3>
          {file.duration_s ? <p className="text-xs text-zinc-500">{Math.round(file.duration_s / 60)} min</p> : null}
          {ep.overview && <p className="mt-1 line-clamp-2 text-sm text-zinc-400 sm:line-clamp-3">{ep.overview}</p>}
        </div>
      </Link>
      <div className="flex justify-end px-2">
        <DownloadButton fileId={file.id} label={ep.name ? `Episode ${label}: ${ep.name}` : `Episode ${label}`} compact />
      </div>
    </li>
  );
}
