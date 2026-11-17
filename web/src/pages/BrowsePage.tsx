import { useEffect, useRef, useState } from "react";
import { errorMessage } from "../api";
import { TitleCard } from "../Cards";
import { browse, fetchGenres, fetchMyList, type BrowseParams, type Title } from "../catalog";
import { useUser } from "../userContext";

const select = "min-h-11 rounded-md border border-white/20 bg-black/60 px-3 text-sm text-zinc-100 hover:border-white/40";

function Grid({ titles }: { titles: Title[] }) {
  return (
    <div className="grid grid-cols-2 gap-x-[var(--tile-gap)] gap-y-5 sm:grid-cols-3 lg:grid-cols-4 min-[1400px]:grid-cols-5 min-[1900px]:grid-cols-6">
      {titles.map((t) => (
        <TitleCard key={t.id} title={t} />
      ))}
    </div>
  );
}

function useBrowse(params: BrowseParams, enabled = true) {
  const [titles, setTitles] = useState<Title[] | null>(null);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [error, setError] = useState<string | null>(null);
  const key = JSON.stringify(params);
  useEffect(() => {
    if (!enabled) {
      setTitles(null);
      return;
    }
    let live = true;
    setPage(1);
    browse({ ...params, page: 1 }).then(
      (r) => {
        if (!live) return;
        setTitles(r.titles);
        setTotal(r.total);
        setError(null);
      },
      (e) => live && setError(errorMessage(e)),
    );
    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, enabled]);
  const more = () =>
    browse({ ...params, page: page + 1 }).then((r) => {
      setTitles((t) => [...(t ?? []), ...r.titles]);
      setPage(page + 1);
    });
  return { titles, total, error, more };
}

const headings = { movie: "Movies", show: "Shows", video: "Videos" };

export function BrowsePage({ kind }: { kind: "movie" | "show" | "video" }) {
  const user = useUser();
  const [genres, setGenres] = useState<string[]>([]);
  const [genre, setGenre] = useState("");
  const [sort, setSort] = useState("name");
  const [watched, setWatched] = useState("");
  useEffect(() => {
    fetchGenres().then(setGenres, () => undefined);
  }, []);
  const { titles, total, error, more } = useBrowse({ kind, genre, sort, watched });

  return (
    <div className="gutter pt-20 pb-16 sm:pt-24">
      <div className="mb-6 flex flex-wrap items-center gap-3">
        <h1 className="mr-auto text-2xl font-bold sm:text-3xl">{headings[kind]}</h1>
        {kind !== "video" && (
          <select aria-label="Genre" value={genre} onChange={(e) => setGenre(e.target.value)} className={select}>
            <option value="">All genres</option>
            {genres.map((g) => (
              <option key={g}>{g}</option>
            ))}
          </select>
        )}
        <select aria-label="Watched" value={watched} onChange={(e) => setWatched(e.target.value)} className={select}>
          <option value="">Watched and unwatched</option>
          <option value="unwatched">Unwatched</option>
          <option value="watched">Watched</option>
        </select>
        <select aria-label="Sort" value={sort} onChange={(e) => setSort(e.target.value)} className={select}>
          <option value="name">A to Z</option>
          <option value="added">Recently added</option>
          <option value="year">Year</option>
          <option value="rating">Rating</option>
        </select>
      </div>
      {error && <p className="text-red-400">{error}</p>}
      {titles && titles.length === 0 && (genre || watched) && <p className="text-zinc-400">Nothing matches these filters.</p>}
      {titles && titles.length === 0 && !genre && !watched && <EmptyHelp kind={kind} kids={!!user?.kids} admin={user?.role === "admin"} />}
      {titles && <Grid titles={titles} />}
      {titles && titles.length < total && (
        <div className="mt-6 text-center">
          <button type="button" onClick={() => void more()} className="min-h-11 rounded-md border border-white/20 px-6 hover:bg-white/10">
            Show more
          </button>
        </div>
      )}
    </div>
  );
}

export function SearchPage() {
  const [text, setText] = useState(() => new URLSearchParams(location.search).get("q") ?? "");
  const [q, setQ] = useState(text);
  const input = useRef<HTMLInputElement>(null);
  useEffect(() => {
    input.current?.focus();
  }, []);
  useEffect(() => {
    const id = window.setTimeout(() => {
      setQ(text.trim());
      history.replaceState(null, "", text.trim() ? `/search?q=${encodeURIComponent(text.trim())}` : "/search");
    }, 250);
    return () => window.clearTimeout(id);
  }, [text]);
  const { titles, error } = useBrowse({ q }, q.length > 0);

  return (
    <div className="gutter pt-20 pb-16 sm:pt-24">
      <input
        ref={input}
        type="search"
        value={text}
        onChange={(e) => setText(e.target.value)}
        placeholder="Titles, actors, episode names"
        aria-label="Search"
        className="mb-8 min-h-12 w-full max-w-3xl rounded-md border border-white/20 bg-black/60 px-4 text-lg text-zinc-100 placeholder:text-zinc-500 focus:border-white/60 focus:outline-none"
      />
      {error && <p className="text-red-400">{error}</p>}
      {q && titles && titles.length === 0 && <p className="text-zinc-400">No matches for "{q}".</p>}
      {titles && <Grid titles={titles} />}
    </div>
  );
}

function EmptyHelp({ kind, kids, admin }: { kind: "movie" | "show" | "video"; kids: boolean; admin: boolean }) {
  if (kids) return <p className="text-lg text-zinc-300">Nothing here yet. Ask a grown up to add some!</p>;
  if (kind === "video") {
    return (
      <div className="max-w-2xl space-y-3 text-zinc-400">
        <p>
          Put videos in <code className="text-zinc-200">Media\Videos</code> on the drive, one folder per collection (for example{" "}
          <code className="text-zinc-200">Media\Videos\Kids\Sign Language</code>).
        </p>
        <p>
          Anything inside <code className="text-zinc-200">Media\Videos\Kids</code> shows up for kids accounts. Files are played in name order, so start names
          with 001, 002 and so on to set the order.
        </p>
        {admin && <p>Videos saved with yt-dlp keep their title, description and picture when the .info.json and .jpg files sit next to the video.</p>}
      </div>
    );
  }
  return (
    <p className="text-zinc-400">
      Nothing here yet. {kind === "movie" ? "Movies" : "Shows"} go in <code className="text-zinc-200">Media\{kind === "movie" ? "Movies" : "Shows"}</code> on the drive.
    </p>
  );
}

export function MyListPage() {
  const [titles, setTitles] = useState<Title[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    fetchMyList().then(setTitles, (e) => setError(errorMessage(e)));
  }, []);
  return (
    <div className="gutter pt-20 pb-16 sm:pt-24">
      <h1 className="mb-6 text-2xl font-bold sm:text-3xl">My List</h1>
      {error && <p className="text-red-400">{error}</p>}
      {titles && titles.length === 0 && <p className="text-zinc-400">Nothing saved yet. Press + My List on any title to keep it here.</p>}
      {titles && <Grid titles={titles} />}
    </div>
  );
}
