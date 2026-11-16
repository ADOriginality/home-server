import { useEffect, useState } from "react";
import { errorMessage } from "../api";
import { ContinueCard, PlayIcon, PosterCard, PosterSkeletons, Row } from "../Cards";
import { fetchHome, type Home } from "../catalog";
import { Link } from "../router";

export default function HomePage() {
  const [home, setHome] = useState<Home | null>(null);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    fetchHome().then(setHome, (e) => setError(errorMessage(e)));
  }, []);

  if (error) return <p className="p-8 text-red-400">{error}</p>;
  if (!home) {
    return (
      <div className="pt-8">
        <Row title="Loading">
          <PosterSkeletons />
        </Row>
      </div>
    );
  }
  if (home.rows.length === 0) {
    return (
      <div className="mx-auto max-w-lg p-8 text-center text-zinc-400">
        <h1 className="mb-2 text-xl font-semibold text-zinc-100">Nothing here yet</h1>
        Movies go in <code className="text-zinc-200">Media\Movies</code> and shows in <code className="text-zinc-200">Media\Shows</code> on the
        drive. They appear here after the next scan.
      </div>
    );
  }
  const hero = home.hero;
  return (
    <div className="pb-12">
      {hero && (
        <section className="relative -mt-14 mb-6 aspect-[4/3] max-h-[75vh] w-full overflow-hidden sm:aspect-[21/9]">
          {hero.backdrop_url && <img src={hero.backdrop_url} alt="" className="absolute inset-0 size-full object-cover" />}
          <div className="absolute inset-0 bg-gradient-to-t from-[#0b0b0f] via-[#0b0b0f]/40 to-transparent" />
          <div className="absolute inset-x-0 bottom-0 max-w-2xl p-4 sm:p-8">
            <h1 className="text-3xl font-black drop-shadow sm:text-5xl">{hero.name}</h1>
            {hero.overview && <p className="mt-2 line-clamp-3 text-sm text-zinc-200 drop-shadow sm:text-base">{hero.overview}</p>}
            <div className="mt-4 flex gap-3">
              <Link to={`/title/${hero.id}?play=1`} className="flex min-h-11 items-center gap-2 rounded-md bg-white px-5 font-semibold text-black hover:bg-zinc-200">
                <PlayIcon className="size-5" /> Play
              </Link>
              <Link to={`/title/${hero.id}`} className="flex min-h-11 items-center rounded-md bg-zinc-600/80 px-5 font-semibold hover:bg-zinc-500/80">
                More info
              </Link>
            </div>
          </div>
        </section>
      )}
      <div className={hero ? "" : "pt-6"}>
        {home.rows.map((row) => (
          <Row key={row.id} title={row.title}>
            {row.items?.map((it) => (
              <div key={it.file_id} className="w-64 shrink-0 snap-start sm:w-72">
                <ContinueCard item={it} />
              </div>
            ))}
            {row.titles?.map((t) => (
              <div key={t.id} className="w-32 shrink-0 snap-start sm:w-40">
                <PosterCard title={t} />
              </div>
            ))}
          </Row>
        ))}
      </div>
    </div>
  );
}
