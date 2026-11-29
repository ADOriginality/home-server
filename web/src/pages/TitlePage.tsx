import { useEffect, useState } from "react";
import { errorMessage } from "../api";
import { PlayIcon, ProgressBar, WideArt } from "../Cards";
import { fetchTitle, tidyVideoName, titleNow, setInList, setKidsOverride, setWatched, wideArt, type Episode, type TitleDetail } from "../catalog";
import DownloadButton from "../DownloadButton";
import FixMatch from "../FixMatch";
import { toast } from "../toast";
import { useUser } from "../userContext";
import { formatTime, fraction } from "../player";
import { Link, navigate, pageReady } from "../router";

export default function TitlePage({ id }: { id: number }) {
  const [remembered] = useState(() => titleNow(id) ?? null);
  const [t, setT] = useState<TitleDetail | null>(remembered);
  const [error, setError] = useState<string | null>(null);
  const [season, setSeason] = useState<number | null>(null);
  const user = useUser();

  const load = () =>
    fetchTitle(id).then(
      (d) => {
        setT(d);
        setError(null);
        // Let the page transition finish with the real page in place.
        requestAnimationFrame(pageReady);
        if (new URLSearchParams(location.search).get("play") === "1" && d.play) {
          navigate(`/watch/${d.play.file_id}`, { replace: true });
        }
      },
      (e) => setError(errorMessage(e)),
    );
  useEffect(() => {
    if (remembered) requestAnimationFrame(pageReady);
    void load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id]);

  if (error) return <p className="gutter page-top text-red-400">{error}</p>;
  if (!t) {
    return (
      <div aria-busy="true">
        <div className="shimmer h-[70svh] w-full sm:h-[78vh]" />
        <div className="gutter mt-6 space-y-3">
          <div className="shimmer h-8 w-56 rounded-lg" />
          <div className="shimmer h-24 w-full rounded-xl" />
          <div className="shimmer h-24 w-full rounded-xl" />
        </div>
      </div>
    );
  }

  const seasons = t.seasons;
  const current = seasons.find((s) => s.number === season) ?? seasons.find((s) => s.number > 0) ?? seasons[0];
  const extras = t.files.filter((f) => f.extra);
  const parts = t.files.filter((f) => !f.extra);
  const firstThumb = t.files.find((f) => f.thumb_url)?.thumb_url ?? seasons.flatMap((s) => s.episodes).find((e) => e.files[0]?.thumb_url)?.files[0]?.thumb_url;
  const art = t.backdrop_url ?? firstThumb;
  const runtime = t.runtime_min ? `${Math.floor(t.runtime_min / 60) ? `${Math.floor(t.runtime_min / 60)}h ` : ""}${t.runtime_min % 60}m` : "";
  const toggleWatched = () => void setWatched(t.id, !t.watched).then(load, (e) => setError(errorMessage(e)));
  const toggleList = () =>
    void setInList(t.id, !t.in_list).then(
      () => {
        toast(t.in_list ? "Removed from My List" : "Added to My List");
        return load();
      },
      (e) => setError(errorMessage(e)),
    );
  const isVideos = t.section === "videos";
  const unit = isVideos ? "video" : "episode";
  const videoCount = seasons.reduce((n, s) => n + s.episodes.length, 0);
  const short = (label: string) => {
    const rest = label.replace(t.name + (t.section === "videos" ? ": " : " "), "");
    return t.section === "videos" ? tidyVideoName(rest) : rest;
  };
  const playLabel = t.play
    ? t.play.resume
      ? t.kind === "show"
        ? `Resume ${short(t.play.label)}`
        : `Resume from ${formatTime(t.play.position_s)}`
      : t.kind === "show"
        ? `Play ${short(t.play.label)}`
        : "Play"
    : "";

  return (
    <div className={`pb-16 ${remembered ? "no-enter" : ""}`}>
      <section className="relative min-h-[70svh] w-full overflow-hidden sm:min-h-[78vh]">
        <div className={`vt-art-wide absolute inset-0 ${t.poster_url ? "has-poster" : ""}`}>
          <div className="kenburns size-full">
            <WideArt src={art} id={t.id} name="" eager />
          </div>
        </div>
        <div className="absolute inset-0 bg-gradient-to-t from-(--page-bg) via-(--page-bg)/55 to-black/20" />
        <div className="absolute inset-0 hidden bg-gradient-to-r from-black/85 via-black/40 to-transparent md:block" />
        <div className="absolute inset-x-0 bottom-0 h-32 bg-gradient-to-t from-(--page-bg) to-transparent" />
        <div className="gutter relative flex min-h-[70svh] items-end pt-[calc(7rem+env(safe-area-inset-top))] pb-8 sm:min-h-[78vh] sm:pb-12">
          <div className="flex items-end gap-8">
            {t.poster_url && (
              <img src={t.poster_url} alt="" className="vt-art-poster hidden aspect-[2/3] w-48 shrink-0 rounded-md shadow-2xl ring-1 ring-white/10 lg:block xl:w-56" />
            )}
            <div className="max-w-2xl">
              <h1 className="text-[clamp(2rem,5.5vw,4.5rem)] leading-[1.05] font-black tracking-tight drop-shadow-[0_2px_8px_rgba(0,0,0,0.6)]">{t.name}</h1>
              <p className="mt-3 flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-zinc-300 sm:text-base">
                {t.rating ? <span className="font-semibold text-green-400">{Math.round(t.rating * 10)}% rating</span> : null}
                {t.certification && <span className="rounded border border-white/40 px-1.5 text-xs leading-5 text-zinc-200">{t.certification}</span>}
                {t.year && <span>{t.year}</span>}
                {runtime && <span>{runtime}</span>}
                {isVideos && (
                  <span>
                    {videoCount} video{videoCount === 1 ? "" : "s"}
                  </span>
                )}
                {t.kind === "show" && !isVideos && (
                  <span>
                    {seasons.filter((s) => s.number > 0).length || seasons.length} season{(seasons.filter((s) => s.number > 0).length || seasons.length) === 1 ? "" : "s"}
                  </span>
                )}
                {isVideos && t.genres[0] && (
                  <Link to={`/videos?category=${encodeURIComponent(t.genres[0])}`} className="underline-offset-4 hover:underline">
                    {t.genres[0]}
                  </Link>
                )}
                {!isVideos && t.genres.length > 0 && <span>{t.genres.slice(0, 3).join(", ")}</span>}
              </p>
              {t.tagline && <p className="mt-3 text-zinc-400 italic">{t.tagline}</p>}
              {t.overview && <Overview text={t.overview} />}
              <div className="mt-5 flex flex-wrap items-center gap-3">
                {t.play && (
                  <Link
                    to={`/watch/${t.play.file_id}`}
                    className="press flex min-h-12 items-center gap-2 rounded-full bg-white px-7 text-base font-bold text-black shadow-[0_10px_30px_-10px_rgb(255_255_255/0.5)] hover:bg-white/85 sm:text-lg"
                  >
                    <PlayIcon className="size-6" />
                    {playLabel}
                  </Link>
                )}
                <button
                  type="button"
                  onClick={toggleWatched}
                  aria-pressed={t.watched}
                  title={t.watched ? "Mark as not watched" : "Mark as watched"}
                  className="flex min-h-11 items-center gap-2 glass-pill press px-5 font-semibold hover:bg-white/20"
                >
                  <svg viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="2.5" aria-hidden="true">
                    <circle cx="12" cy="12" r="9" strokeWidth="2" />
                    {t.watched && <path className="pop origin-center" style={{ transformBox: "fill-box" }} d="M8 12.5l2.8 2.8L16 9.5" />}
                  </svg>
                  {t.watched ? "Watched" : "Mark watched"}
                </button>
                <button
                  type="button"
                  onClick={toggleList}
                  aria-pressed={!!t.in_list}
                  className="flex min-h-11 items-center gap-2 glass-pill press px-5 font-semibold hover:bg-white/20"
                >
                  <svg viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="2.5" aria-hidden="true">
                    {t.in_list ? <path className="pop origin-center" style={{ transformBox: "fill-box" }} d="M5 12l5 5L20 7" /> : <path d="M12 5v14M5 12h14" />}
                  </svg>
                  My List
                </button>
                {t.kind === "movie" && t.play && <DownloadButton fileId={t.play.file_id} titleId={t.id} label={t.name} />}
              </div>
              {user && !user.kids && (
                <details className="group mt-4 max-w-md text-sm">
                  <summary className="flex min-h-11 cursor-pointer list-none items-center gap-2 text-zinc-400 hover:text-zinc-200">
                    <svg viewBox="0 0 24 24" className="size-4 transition-transform group-open:rotate-90" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true">
                      <path d="M9 6l6 6-6 6" />
                    </svg>
                    Manage this title
                    <span className={t.kids_allowed ? "text-green-400" : "text-zinc-500"}>{t.kids_allowed ? "(kids can watch)" : "(hidden from kids)"}</span>
                  </summary>
                  <KidsControl t={t} onDone={() => void load()} onError={setError} />
                  {!isVideos && user.role === "admin" && user.admin_here && (
                    <div className="mt-4">
                      <p className="mb-1 text-zinc-500">Wrong poster or description? Pick the right one:</p>
                      <FixMatch title={t} onDone={() => void load()} />
                    </div>
                  )}
                </details>
              )}
              {t.cast && t.cast.length > 0 && (
                <p className="mt-4 text-sm text-zinc-400">
                  <span className="text-zinc-500">Cast: </span>
                  {t.cast.slice(0, 6).map((c) => c.name).join(", ")}
                </p>
              )}
            </div>
          </div>
        </div>
      </section>

      {seasons.length > 0 && current && (
        <section className="gutter mt-2">
          <div className="mb-5 flex flex-wrap items-center justify-between gap-3">
            <h2 className="text-xl font-bold sm:text-2xl">{isVideos ? "Videos" : "Episodes"}</h2>
            {seasons.length > 1 && (
              <select
                aria-label="Season"
                value={current.number}
                onChange={(e) => setSeason(Number(e.target.value))}
                className="min-h-11 rounded-full border border-white/15 bg-white/10 backdrop-blur-xl px-4 text-base font-semibold text-zinc-100"
              >
                {seasons.map((s) => (
                  <option key={s.number} value={s.number}>
                    {s.number === 0 ? "Specials" : `Season ${s.number}`}
                  </option>
                ))}
              </select>
            )}
          </div>
          <ol className="divide-y divide-white/10 border-y border-white/10">
            {current.episodes.map((e) => (
              <EpisodeRow key={e.id} ep={e} titleId={t.id} fallbackArt={wideArt(t)} unit={unit} />
            ))}
          </ol>
        </section>
      )}

      {t.kind === "movie" && parts.length > 1 && (
        <section className="gutter mt-6">
          <h2 className="mb-4 text-xl font-bold sm:text-2xl">Parts</h2>
          <div className="grid grid-cols-2 gap-[var(--tile-gap)] sm:grid-cols-3 lg:grid-cols-4">
            {parts.map((f) => (
              <Link key={f.id} to={`/watch/${f.id}`} className="group block">
                <div className="relative aspect-video overflow-hidden rounded-md bg-zinc-900">
                  <WideArt src={f.thumb_url ?? art} id={f.id} name={`Part ${f.part || 1}`} />
                  <PlayOverlay />
                </div>
                <div className="mt-1.5 text-sm text-zinc-300">Part {f.part || 1}</div>
              </Link>
            ))}
          </div>
        </section>
      )}

      {extras.length > 0 && (
        <section className="gutter mt-10">
          <h2 className="mb-4 text-xl font-bold sm:text-2xl">Extras</h2>
          <div className="grid grid-cols-2 gap-[var(--tile-gap)] sm:grid-cols-3 lg:grid-cols-4">
            {extras.map((f) => {
              const name = f.rel_path.split("/").pop()?.replace(/\.[^.]+$/, "") ?? "Extra";
              return (
                <Link key={f.id} to={`/watch/${f.id}`} className="group block">
                  <div className="relative aspect-video overflow-hidden rounded-md bg-zinc-900">
                    <WideArt src={f.thumb_url} id={f.id} name={name} />
                    <PlayOverlay />
                  </div>
                  <div className="mt-1.5 line-clamp-2 text-sm leading-snug text-zinc-300">{name}</div>
                </Link>
              );
            })}
          </div>
        </section>
      )}
    </div>
  );
}

function PlayOverlay() {
  return (
    <div className="absolute inset-0 flex items-center justify-center bg-black/0 motion-safe:transition group-hover:bg-black/30">
      <span className="flex size-11 items-center justify-center rounded-full border-2 border-white/90 bg-black/50 opacity-0 motion-safe:transition group-hover:opacity-100">
        <PlayIcon className="ml-0.5 size-5 text-white" />
      </span>
    </div>
  );
}

function EpisodeRow({ ep, titleId, fallbackArt, unit }: { ep: Episode; titleId: number; fallbackArt?: string; unit: "episode" | "video" }) {
  const Unit = unit === "video" ? "Video" : "Episode";
  const file = ep.files[0];
  if (!file) return null;
  const p = file.progress;
  const label = ep.number_end > ep.number ? `${ep.number}-${ep.number_end}` : `${ep.number}`;
  const minutes = file.duration_s ? Math.round(file.duration_s / 60) : 0;
  const name = (unit === "video" && ep.name ? tidyVideoName(ep.name) : ep.name) || `${Unit} ${label}`;
  return (
    <li className="py-3 sm:py-0">
      <div className="flex items-center gap-3 sm:gap-5">
        <span className="hidden w-8 shrink-0 text-center text-2xl text-zinc-500 sm:block">{label}</span>
        <Link to={`/watch/${file.id}`} className="group flex min-w-0 flex-1 items-center gap-3 rounded-md sm:gap-5 sm:py-4">
          <div className="relative aspect-video w-32 shrink-0 overflow-hidden rounded-lg bg-zinc-900 sm:w-44 lg:w-56">
            <WideArt src={ep.still_url ?? file.thumb_url ?? fallbackArt} id={titleId * 1000 + ep.id} name={`${Unit} ${label}`} />
            <PlayOverlay />
            <div className="absolute inset-x-0 bottom-0">
              <ProgressBar value={p?.completed ? 1 : fraction(p?.position_s, p?.duration_s || file.duration_s)} />
            </div>
          </div>
          <div className="min-w-0 flex-1">
            {/* On a phone the whole name shows (up to three lines); the
                length sits on its own small line under it. */}
            <div className="flex items-baseline justify-between gap-3">
              <h3 className="line-clamp-3 text-[0.95rem] leading-snug font-semibold text-zinc-100 sm:line-clamp-1 sm:text-lg">
                <span className="sm:hidden">{label}. </span>
                {name}
              </h3>
              {minutes > 0 && <span className="hidden shrink-0 text-sm text-zinc-400 sm:block">{minutes}m</span>}
            </div>
            <p className="mt-1 flex gap-2 text-xs text-zinc-400 sm:hidden">
              {minutes > 0 && <span>{minutes} min</span>}
              {p?.completed && <span>Watched</span>}
            </p>
            {p?.completed && <span className="hidden text-xs text-zinc-500 sm:inline">Watched</span>}
            {ep.overview && <p className="mt-1 hidden text-sm text-zinc-400 sm:line-clamp-3 sm:[display:-webkit-box]">{ep.overview}</p>}
          </div>
        </Link>
        <div className="shrink-0">
          <DownloadButton fileId={file.id} label={ep.name ? (unit === "video" ? ep.name : `Episode ${label}: ${ep.name}`) : `${Unit} ${label}`} compact />
        </div>
      </div>
      {/* Phone: the description gets the full width under the picture. */}
      {ep.overview && <p className="mt-2 line-clamp-2 text-sm leading-snug text-zinc-400 sm:hidden">{ep.overview}</p>}
    </li>
  );
}

/** Admin only: who can see this title on kids accounts. */
function KidsControl({ t, onDone, onError }: { t: TitleDetail; onDone: () => void; onError: (m: string) => void }) {
  const why = t.kids_override
    ? ""
    : t.kids_allowed
      ? t.certification
        ? ` (rated ${t.certification})`
        : " (in a Kids folder)"
      : t.certification
        ? ` (rated ${t.certification})`
        : " (no rating)";
  return (
    <label className="mt-4 flex max-w-md flex-wrap items-center gap-2 text-sm text-zinc-400">
      <span>
        Kids profiles on this account: <span className={t.kids_allowed ? "text-green-400" : "text-amber-300"}>{t.kids_allowed ? "can watch" : "hidden"}</span>
        {why}
      </span>
      <select
        aria-label="Kids profiles"
        value={t.kids_override ?? ""}
        onChange={(e) => void setKidsOverride(t.id, e.target.value as "" | "allow" | "deny").then(onDone, (err) => onError(errorMessage(err)))}
        className="min-h-11 rounded-full border border-white/15 bg-white/10 backdrop-blur-xl px-3 text-zinc-100"
      >
        <option value="">Follow each kids profile's rating level</option>
        <option value="allow">Always allow for kids</option>
        <option value="deny">Always hide from kids</option>
      </select>
    </label>
  );
}

/** The description: a few lines on a phone, with the rest one tap away. */
function Overview({ text }: { text: string }) {
  const [open, setOpen] = useState(false);
  const long = text.length > 260;
  return (
    <div className="mt-3">
      <p className={`text-sm leading-relaxed text-zinc-100 sm:text-base lg:text-lg ${long && !open ? "line-clamp-4 lg:line-clamp-6" : ""}`}>{text}</p>
      {long && (
        <button type="button" onClick={() => setOpen(!open)} aria-expanded={open} className="mt-1 min-h-11 font-semibold text-zinc-300 underline-offset-4 hover:underline">
          {open ? "Show less" : "Read more"}
        </button>
      )}
    </div>
  );
}
