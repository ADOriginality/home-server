import { useEffect, useState } from "react";
import { errorMessage } from "../api";
import { ContinueCard, PlayIcon, Row, TileSkeletons, TitleCard, WideArt } from "../Cards";
import { clearProgress, fetchHome, wideArt, type Home, type Title } from "../catalog";
import { Link } from "../router";
import { useUser } from "../userContext";

export default function HomePage() {
  const [home, setHome] = useState<Home | null>(null);
  const [error, setError] = useState<string | null>(null);
  const user = useUser();
  useEffect(() => {
    fetchHome().then(setHome, (e) => setError(errorMessage(e)));
  }, []);

  if (error) return <p className="gutter pt-24 text-red-400">{error}</p>;
  if (!home) {
    return (
      <div className="pt-24">
        <Row title="Loading">
          <TileSkeletons />
        </Row>
      </div>
    );
  }
  if (home.rows.length === 0 && user?.kids) {
    return (
      <div className="gutter mx-auto max-w-xl pt-32 text-center">
        <h1 className="mb-3 text-3xl font-black">Nothing to watch yet</h1>
        <p className="text-lg text-zinc-300">Ask a grown up to add some shows for you!</p>
      </div>
    );
  }
  if (home.rows.length === 0) {
    return (
      <div className="gutter mx-auto max-w-xl pt-32 text-center text-zinc-400">
        <h1 className="mb-3 text-2xl font-bold text-zinc-100">Nothing here yet</h1>
        Movies go in <code className="text-zinc-200">Media\Movies</code>, shows in <code className="text-zinc-200">Media\Shows</code> and other videos in{" "}
        <code className="text-zinc-200">Media\Videos</code> on the drive. They appear here after the next scan.
      </div>
    );
  }

  // Hero: the server's pick if it has artwork, else the first title with a frame grab.
  const all = home.rows.flatMap((r) => r.titles ?? []);
  const hero: Title | undefined = home.hero ?? all.find((t) => wideArt(t)) ?? all[0];

  return (
    <div className="pb-16">
      {hero ? <Hero title={hero} /> : <div className="h-24" />}
      <div className={hero ? "relative z-10 -mt-[12vw] sm:-mt-[8vw] lg:-mt-[6vw]" : ""}>
        {home.rows.map((row) => (
          <Row key={row.id} title={row.title}>
            {row.items?.map((it, i) => (
              <div key={it.file_id} className="tile tile-in" style={{ ["--i" as string]: i }}>
                <ContinueCard
                  item={it}
                  onRemove={() =>
                    void clearProgress(it.id).then(
                      () => fetchHome().then(setHome),
                      (e) => setError(errorMessage(e)),
                    )
                  }
                />
              </div>
            ))}
            {row.titles?.map((t, i) => {
              const shape = row.id.startsWith("videos") ? "wide" : "poster";
              return (
                <div key={t.id} className={`tile-in ${shape === "wide" ? "tile" : "tile-poster"}`} style={{ ["--i" as string]: i }}>
                  <TitleCard title={t} shape={shape} />
                </div>
              );
            })}
          </Row>
        ))}
      </div>
    </div>
  );
}

function Hero({ title }: { title: Title }) {
  return (
    <section className="relative h-[72svh] min-h-[420px] w-full overflow-hidden sm:h-[80vh] sm:max-h-[56.25vw] sm:min-h-[480px]">
      <div className="kenburns absolute inset-0">
        <WideArt src={wideArt(title)} id={title.id} name="" eager />
      </div>
      {/* Fades into the page like Netflix: dark at the bottom and on the left. */}
      <div className="absolute inset-0 bg-gradient-to-t from-(--page-bg) via-(--page-bg)/30 to-black/30" />
      <div className="absolute inset-0 hidden bg-gradient-to-r from-black/75 via-black/25 to-transparent sm:block" />
      <div className="absolute inset-x-0 bottom-0 h-32 bg-gradient-to-t from-(--page-bg) to-transparent" />
      <div className="gutter absolute inset-x-0 bottom-[16vw] sm:bottom-[12vw] lg:bottom-[9vw]">
        <div className="max-w-xl lg:max-w-2xl">
          <h1 className="text-[clamp(2rem,6vw,4.75rem)] leading-[1.02] font-black tracking-tight text-white drop-shadow-[0_2px_8px_rgba(0,0,0,0.6)]">
            {title.name}
          </h1>
          <p className="mt-2 flex flex-wrap gap-x-3 text-sm text-zinc-200 drop-shadow sm:text-base">
            {title.year ? <span>{title.year}</span> : null}
            {title.kind === "show" ? (
              <span>
                {title.episodes} {title.section === "videos" ? "video" : "episode"}
                {title.episodes === 1 ? "" : "s"}
              </span>
            ) : (
              <span>Movie</span>
            )}
            {title.genres.slice(0, 2).map((g) => (
              <span key={g}>{g}</span>
            ))}
          </p>
          {title.overview && <p className="mt-3 line-clamp-3 max-w-xl text-sm text-zinc-100 drop-shadow sm:text-base lg:text-lg">{title.overview}</p>}
          <div className="mt-4 flex gap-3 sm:mt-6">
            <Link
              to={`/title/${title.id}?play=1`}
              className="press flex min-h-12 items-center gap-2 rounded-full bg-white px-6 text-base font-bold text-black shadow-[0_10px_30px_-10px_rgb(255_255_255/0.5)] hover:bg-white/85 sm:px-8 sm:text-lg"
            >
              <PlayIcon className="size-6" /> Play
            </Link>
            <Link
              to={`/title/${title.id}`}
              className="flex min-h-11 items-center gap-2 glass-pill press px-5 text-base font-bold text-white hover:bg-white/20 sm:px-7 sm:text-lg"
            >
              <svg viewBox="0 0 24 24" className="size-6" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true">
                <circle cx="12" cy="12" r="9" />
                <path d="M12 11v5M12 8h.01" />
              </svg>
              More info
            </Link>
          </div>
        </div>
      </div>
    </section>
  );
}
