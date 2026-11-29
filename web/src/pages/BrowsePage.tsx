import { useEffect, useRef, useState } from "react";
import { errorMessage } from "../api";
import { TitleCard } from "../Cards";
import {
  browse,
  browseNow,
  fetchGenres,
  fetchMyList,
  genresNow,
  myListNow,
  type BrowseParams,
  type Title,
} from "../catalog";
import { useUser } from "../userContext";

const select =
  "min-h-11 min-w-0 flex-1 truncate rounded-full border border-white/15 bg-white/10 pr-7 pl-3.5 text-[0.82rem] text-zinc-100 hover:bg-white/15 sm:flex-none sm:pr-8 sm:pl-4 sm:text-sm";

/** Posters for movies and shows, wide tiles for videos. */
function Grid({ titles, wide = false }: { titles: Title[]; wide?: boolean }) {
  if (wide) {
    return (
      <div className="grid grid-cols-2 gap-x-[var(--tile-gap)] gap-y-5 sm:grid-cols-3 lg:grid-cols-4 min-[1400px]:grid-cols-5 min-[1900px]:grid-cols-6">
        {titles.map((t, i) => (
          <div key={t.id} className="tile-in" style={{ ["--i" as string]: i }}>
            <TitleCard title={t} shape="wide" />
          </div>
        ))}
      </div>
    );
  }
  return (
    <div className="kids-grid grid grid-cols-3 gap-x-[var(--tile-gap)] gap-y-4 sm:grid-cols-4 md:grid-cols-5 lg:grid-cols-6 min-[1400px]:grid-cols-7 min-[1900px]:grid-cols-8">
      {titles.map((t, i) => (
        <div key={t.id} className="tile-in" style={{ ["--i" as string]: i }}>
          <TitleCard title={t} shape="poster" />
        </div>
      ))}
    </div>
  );
}

function useBrowse(params: BrowseParams, enabled = true) {
  // What this list showed last time appears at once; a fresh copy follows.
  const [remembered] = useState(() => (enabled ? browseNow({ ...params, page: 1 }) : undefined));
  const [titles, setTitles] = useState<Title[] | null>(remembered?.titles ?? null);
  const [total, setTotal] = useState(remembered?.total ?? 0);
  const [page, setPage] = useState(1);
  const [error, setError] = useState<string | null>(null);
  const key = JSON.stringify(params);
  const keyRef = useRef(key);
  keyRef.current = key;
  useEffect(() => {
    if (!enabled) {
      setTitles(null);
      return;
    }
    let live = true;
    setPage(1);
    const before = browseNow({ ...params, page: 1 });
    if (before) {
      setTitles(before.titles);
      setTotal(before.total);
    }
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
  const loading = useRef(false);
  const more = () => {
    if (loading.current) return Promise.resolve(); // a double tap loads once
    loading.current = true;
    const forKey = key;
    return browse({ ...params, page: page + 1 })
      .then(
        (r) => {
          // Filters changed while this was loading: drop the old page.
          if (forKey !== keyRef.current) return;
          setTitles((t) => {
            const have = new Set((t ?? []).map((x) => x.id));
            return [...(t ?? []), ...r.titles.filter((x) => !have.has(x.id))];
          });
          setPage((p) => p + 1);
        },
        (e) => setError(errorMessage(e)),
      )
      .finally(() => {
        loading.current = false;
      });
  };
  return { titles, total, error, more, remembered: !!remembered };
}

const headings = { movie: "Movies", show: "Shows", video: "Videos" };

export function BrowsePage({ kind }: { kind: "movie" | "show" | "video" }) {
  const user = useUser();
  const [genres, setGenres] = useState<string[]>(() => genresNow(kind) ?? []);
  const [genre, setGenreState] = useState(() =>
    kind === "video"
      ? (new URLSearchParams(location.search).get("category") ?? "")
      : "",
  );
  const setGenre = (g: string) => {
    setGenreState(g);
    if (kind === "video")
      history.replaceState(
        history.state,
        "",
        g ? `/videos?category=${encodeURIComponent(g)}` : "/videos",
      );
  };
  const [sort, setSort] = useState("name");
  const [watched, setWatched] = useState("");
  useEffect(() => {
    fetchGenres(kind).then(setGenres, () => undefined);
  }, [kind]);
  const { titles, total, error, more, remembered } = useBrowse({
    kind,
    genre,
    sort,
    watched,
    limit: kind === "video" ? 200 : undefined,
  });
  const grouped = kind === "video" && !genre && genres.length > 0;

  return (
    <div className={`gutter page-top pb-16 ${remembered ? "no-enter" : ""}`}>
      <div className="mb-6 flex flex-wrap items-center gap-x-3 gap-y-3">
        <h1 className="w-full text-2xl font-bold sm:mr-auto sm:w-auto sm:text-3xl">
          {headings[kind]}
        </h1>
        <div className="filters w-[calc(100%+2*var(--gutter))] sm:w-auto">
        {kind !== "video" && (
          <select
            aria-label="Genre"
            value={genre}
            onChange={(e) => setGenre(e.target.value)}
            className={`${select} grow-[1.3]`}
          >
            <option value="">All genres</option>
            {genres.map((g) => (
              <option key={g}>{g}</option>
            ))}
          </select>
        )}
        {!user?.kids && (
          <>
            <select
              aria-label="Watched"
              value={watched}
              onChange={(e) => setWatched(e.target.value)}
              className={`${select} grow-[1.2]`}
            >
              <option value="">Show all</option>
              <option value="unwatched">Unwatched</option>
              <option value="watched">Watched</option>
            </select>
            <select
              aria-label="Sort"
              value={sort}
              onChange={(e) => setSort(e.target.value)}
              className={`${select} grow-[0.9]`}
            >
              <option value="name">A to Z</option>
              <option value="added">Newest</option>
              <option value="year">Year</option>
              <option value="rating">Rating</option>
            </select>
          </>
        )}
        </div>
      </div>
      {error && <p className="text-red-400">{error}</p>}
      {titles && titles.length === 0 && (genre || watched) && (
        <p className="text-zinc-400">Nothing matches these filters.</p>
      )}
      {titles && titles.length === 0 && !genre && !watched && (
        <EmptyHelp
          kind={kind}
          kids={!!user?.kids}
          admin={user?.role === "admin"}
        />
      )}
      {kind === "video" && genres.length > 0 && (
        <CategoryChips
          categories={genres}
          value={genre}
          onChange={setGenre}
          big={!!user?.kids}
        />
      )}
      {titles &&
        (grouped ? (
          <ByCategory titles={titles} categories={genres} onPick={setGenre} />
        ) : (
          <Grid titles={titles} wide={kind === "video"} />
        ))}
      {titles && titles.length < total && (
        <div className="mt-6 text-center">
          <button
            type="button"
            onClick={() => void more()}
            className="min-h-11 rounded-md border border-white/20 px-6 hover:bg-white/10"
          >
            Show more
          </button>
        </div>
      )}
    </div>
  );
}

export function SearchPage() {
  const [text, setText] = useState(
    () => new URLSearchParams(location.search).get("q") ?? "",
  );
  const [q, setQ] = useState(text);
  const input = useRef<HTMLInputElement>(null);
  useEffect(() => {
    input.current?.focus();
  }, []);
  useEffect(() => {
    const id = window.setTimeout(() => {
      setQ(text.trim());
      history.replaceState(
        history.state,
        "",
        text.trim()
          ? `/search?q=${encodeURIComponent(text.trim())}`
          : "/search",
      );
    }, 250);
    return () => window.clearTimeout(id);
  }, [text]);
  const { titles, error } = useBrowse({ q }, q.length > 0);

  return (
    <div className="gutter page-top pb-16">
      <input
        ref={input}
        type="search"
        value={text}
        onChange={(e) => setText(e.target.value)}
        placeholder="Titles, actors, episode names"
        aria-label="Search"
        className="mb-8 min-h-14 w-full max-w-3xl rounded-full border border-white/15 bg-white/10 px-6 text-lg backdrop-blur-xl text-zinc-100 placeholder:text-zinc-500 focus:border-white/60 focus:outline-none"
      />
      {error && <p className="text-red-400">{error}</p>}
      {q && titles && titles.length === 0 && (
        <p className="text-zinc-400">No matches for "{q}".</p>
      )}
      {titles && <Grid titles={titles} />}
    </div>
  );
}

function EmptyHelp({
  kind,
  kids,
  admin,
}: {
  kind: "movie" | "show" | "video";
  kids: boolean;
  admin: boolean;
}) {
  if (kids)
    return (
      <p className="text-lg text-zinc-300">
        Nothing here yet. Ask a grown up to add some!
      </p>
    );
  if (kind === "video") {
    return (
      <div className="max-w-2xl space-y-3 text-zinc-400">
        <p>
          Put videos in <code className="text-zinc-200">Media\Videos</code> on
          the drive. The first folder is the category and the folder inside it
          is the collection, for example{" "}
          <code className="text-zinc-200">Media\Videos\Science\Space</code>.
        </p>
        <p>
          Anything inside{" "}
          <code className="text-zinc-200">Media\Videos\Kids</code> shows up for
          kids accounts. Files are played in name order, so start names with
          001, 002 and so on to set the order.
        </p>
        {admin && (
          <p>
            Videos saved with yt-dlp keep their title, description and picture
            when the .info.json and .jpg files sit next to the video.
          </p>
        )}
      </div>
    );
  }
  return (
    <p className="text-zinc-400">
      Nothing here yet. {kind === "movie" ? "Movies" : "Shows"} go in{" "}
      <code className="text-zinc-200">
        Media\{kind === "movie" ? "Movies" : "Shows"}
      </code>{" "}
      on the drive.
    </p>
  );
}

export function MyListPage() {
  const [remembered] = useState(() => myListNow() ?? null);
  const [titles, setTitles] = useState<Title[] | null>(remembered);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    fetchMyList().then(setTitles, (e) => setError(errorMessage(e)));
  }, []);
  return (
    <div className={`gutter page-top pb-16 ${remembered ? "no-enter" : ""}`}>
      <h1 className="mb-6 text-2xl font-bold sm:text-3xl">My List</h1>
      {error && <p className="text-red-400">{error}</p>}
      {titles && titles.length === 0 && (
        <p className="text-zinc-400">
          Nothing saved yet. Press + My List on any title to keep it here.
        </p>
      )}
      {titles && <Grid titles={titles} />}
    </div>
  );
}

function CategoryChips({
  categories,
  value,
  onChange,
  big,
}: {
  categories: string[];
  value: string;
  onChange: (c: string) => void;
  big: boolean;
}) {
  const chip = (c: string, label: string) => (
    <button
      key={label}
      type="button"
      onClick={() => onChange(c)}
      aria-pressed={value === c}
      className={`min-h-11 shrink-0 rounded-full px-4 font-semibold transition-colors ${big ? "text-lg" : "text-sm"} ${
        value === c
          ? "bg-white text-black"
          : "bg-white/10 text-zinc-100 ring-1 ring-white/20 hover:bg-white/20"
      }`}
    >
      {label}
    </button>
  );
  return (
    <div
      role="group"
      aria-label="Categories"
      className="no-scrollbar -mx-[var(--gutter)] mb-6 flex gap-2 overflow-x-auto px-[var(--gutter)] pb-1"
    >
      {chip("", "All")}
      {categories.map((c) => chip(c, c))}
    </div>
  );
}

/** One section per category, like the shelves in a library. */
function ByCategory({
  titles,
  categories,
  onPick,
}: {
  titles: Title[];
  categories: string[];
  onPick: (c: string) => void;
}) {
  const other = titles.filter(
    (t) => !t.genres.some((g) => categories.includes(g)),
  );
  return (
    <div className="space-y-10">
      {categories.map((c) => {
        const list = titles.filter((t) => t.genres.includes(c));
        if (list.length === 0) return null;
        return (
          <section key={c}>
            <h2 className="mb-3 text-lg font-bold sm:text-xl">
              <button
                type="button"
                onClick={() => onPick(c)}
                className="min-h-11 hover:underline"
              >
                {c}
              </button>
            </h2>
            <Grid titles={list} wide />
          </section>
        );
      })}
      {other.length > 0 && (
        <section>
          <h2 className="mb-3 text-lg font-bold sm:text-xl">More videos</h2>
          <Grid titles={other} wide />
        </section>
      )}
    </div>
  );
}
