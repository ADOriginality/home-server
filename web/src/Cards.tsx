import { useEffect, useRef, useState, type ReactNode } from "react";
import { markPictureSeen, pictureSeen } from "./cache";
import { placeholderHue, wideArt, type ContinueItem, type Title } from "./catalog";
import { fraction } from "./player";
import { Link, markTransitionArt } from "./router";

export function ProgressBar({ value, className = "" }: { value: number; className?: string }) {
  if (value <= 0) return null;
  return (
    <div className={`h-1 w-full bg-white/25 ${className}`} role="progressbar" aria-valuenow={Math.round(value * 100)} aria-valuemin={0} aria-valuemax={100}>
      <div className="h-1 bg-red-600" style={{ width: `${value * 100}%` }} />
    </div>
  );
}

/**
 * A picture that fades in the first time it loads. One that has been shown
 * before (so the phone already has it) appears at once, with no fade and
 * no empty box, which is what makes going back to a page feel instant.
 */
export function Picture({ src, className = "", eager = false, onError }: { src: string; className?: string; eager?: boolean; onError?: () => void }) {
  const known = pictureSeen(src);
  const [shown, setShown] = useState(known);
  const ref = useRef<HTMLImageElement>(null);
  useEffect(() => {
    // Already in the browser's memory: skip the fade.
    if (ref.current?.complete && ref.current.naturalWidth > 0) {
      markPictureSeen(src);
      setShown(true);
    }
  }, [src]);
  return (
    <img
      ref={ref}
      src={src}
      alt=""
      loading={eager || known ? "eager" : "lazy"}
      decoding={known ? "sync" : "async"}
      onLoad={() => {
        markPictureSeen(src);
        setShown(true);
      }}
      onError={onError}
      className={`${className} ${known ? "" : `picture ${shown ? "is-shown" : ""}`}`}
    />
  );
}

/** A 16:9 picture: TMDB backdrop, frame grab, or a colored placeholder. */
export function WideArt({ src, id, name, className = "", eager = false }: { src?: string; id: number; name: string; className?: string; eager?: boolean }) {
  const [failed, setFailed] = useState(false);
  if (src && !failed) {
    return <Picture src={src} eager={eager} onError={() => setFailed(true)} className={`size-full object-cover ${className}`} />;
  }
  const h = placeholderHue(id);
  return (
    <div
      className={`flex size-full items-center justify-center p-4 text-center ${className}`}
      style={{ background: `linear-gradient(135deg, hsl(${h} 45% 28%), hsl(${(h + 40) % 360} 50% 12%))` }}
    >
      <span className="text-lg font-black tracking-tight text-white/90 sm:text-xl">{name}</span>
    </div>
  );
}

export type CardShape = "poster" | "wide";

/** The natural card shape: posters for movies and shows, wide for videos. */
export const shapeFor = (t: Pick<Title, "section">): CardShape => (t.section === "videos" ? "wide" : "poster");

/** A title tile: the movie or show poster, or a wide picture for videos. */
export function TitleCard({ title, shape = shapeFor(title) }: { title: Title; shape?: CardShape }) {
  return shape === "poster" ? <PosterCard title={title} /> : <WideCard title={title} />;
}

/**
 * Portrait card with the official poster. Without one (no TMDB match yet)
 * a poster is drawn from a picture of the video with the name on it.
 */
function PosterCard({ title }: { title: Title }) {
  const [failed, setFailed] = useState(false);
  const poster = !failed ? title.poster_url : undefined;
  const fallback = wideArt(title);
  const h = placeholderHue(title.id);
  return (
    <Link
      to={`/title/${title.id}`}
      onClick={(e) => markTransitionArt(e.currentTarget.querySelector<HTMLElement>("[data-art]"))}
      className="group block focus-visible:outline-none"
      aria-label={title.name}
    >
      <div data-art className="shine relative aspect-[2/3] overflow-hidden rounded-xl bg-zinc-900 shadow-[0_14px_30px_-12px_rgb(0_0_0/0.8)] ring-1 ring-white/10 motion-safe:transition-transform motion-safe:duration-300 motion-safe:group-hover:-translate-y-1 group-focus-visible:ring-2 group-focus-visible:ring-white motion-safe:group-hover:scale-[1.04]">
        {poster ? (
          <>
            <Picture src={poster} onError={() => setFailed(true)} className="size-full object-cover" />
            {/* With a mouse, pointing at a poster shows what it is. */}
            <div className="pointer-events-none absolute inset-x-0 bottom-0 hidden translate-y-2 bg-gradient-to-t from-black via-black/80 to-transparent px-2.5 pt-12 pb-2.5 opacity-0 transition duration-300 group-hover:translate-y-0 group-hover:opacity-100 group-focus-visible:translate-y-0 group-focus-visible:opacity-100 [@media(hover:hover)]:block">
              <div className="line-clamp-2 text-sm leading-tight font-bold text-white">{title.name}</div>
              <div className="mt-0.5 flex items-center gap-1.5 text-[0.7rem] text-zinc-300">
                {title.certification && <span className="rounded border border-white/40 px-1 leading-4">{title.certification}</span>}
                {title.year ? <span>{title.year}</span> : null}
                {title.genres[0] && <span className="truncate">{title.genres[0]}</span>}
              </div>
            </div>
          </>
        ) : (
          <div
            className="flex size-full flex-col justify-end"
            style={{ background: `linear-gradient(160deg, hsl(${h} 45% 30%), hsl(${(h + 40) % 360} 50% 10%))` }}
          >
            {fallback && <Picture src={fallback} className="absolute inset-0 size-full object-cover" />}
            <div className="relative bg-gradient-to-t from-black via-black/70 to-transparent px-2.5 pt-16 pb-3">
              <div className="line-clamp-3 text-base leading-tight font-black tracking-tight text-white drop-shadow sm:text-lg">{title.name}</div>
              {title.year ? <div className="mt-0.5 text-xs text-zinc-300">{title.year}</div> : null}
            </div>
          </div>
        )}
        {title.kind === "show" && title.section !== "videos" && title.episodes > 0 && (
          <span className="absolute top-1.5 right-1.5 rounded bg-black/70 px-1.5 py-0.5 text-[0.7rem] font-semibold text-zinc-100">
            {title.episodes} ep
          </span>
        )}
      </div>
    </Link>
  );
}

/** Landscape tile for video collections. */
function WideCard({ title }: { title: Title }) {
  const art = wideArt(title);
  return (
    <Link
      to={`/title/${title.id}`}
      onClick={(e) => markTransitionArt(e.currentTarget.querySelector<HTMLElement>("[data-art]"))}
      className="group block focus-visible:outline-none"
      aria-label={title.name}
    >
      <div data-art className="shine relative aspect-video overflow-hidden rounded-xl bg-zinc-900 shadow-[0_14px_30px_-12px_rgb(0_0_0/0.8)] ring-1 ring-white/10 motion-safe:transition-transform motion-safe:duration-300 group-hover:z-10 group-focus-visible:ring-2 group-focus-visible:ring-white motion-safe:group-hover:scale-[1.04]">
        <WideArt src={art} id={title.id} name={title.name} />
        {art && (
          <div className="absolute inset-x-0 bottom-0 bg-gradient-to-t from-black/85 via-black/40 to-transparent px-2.5 pt-8 pb-2">
            <div className="line-clamp-2 text-sm leading-tight font-semibold text-white drop-shadow sm:text-base">{title.name}</div>
          </div>
        )}
      </div>
      <div className="mt-1.5 flex gap-2 truncate px-0.5 text-xs text-zinc-400">
        {title.kind === "show" ? (
          <span>
            {title.episodes} {title.section === "videos" ? "video" : "episode"}
            {title.episodes === 1 ? "" : "s"}
          </span>
        ) : null}
        {title.genres[0] ? <span className="truncate">{title.genres[0]}</span> : null}
      </div>
    </Link>
  );
}

export function ContinueCard({ item, onRemove }: { item: ContinueItem; onRemove?: () => void }) {
  // Official artwork for movies; the episode's own picture for shows.
  const art = item.kind === "movie" ? (item.backdrop_url ?? item.file_thumb_url) : (item.file_thumb_url ?? wideArt(item));
  return (
    <div className="group relative">
      <Link to={`/watch/${item.file_id}`} className="block focus-visible:outline-none" aria-label={`Continue ${item.label}`}>
        <div className="shine relative aspect-video overflow-hidden rounded-xl bg-zinc-900 shadow-[0_14px_30px_-12px_rgb(0_0_0/0.8)] ring-1 ring-white/10 motion-safe:transition-transform motion-safe:duration-300 group-focus-within:ring-2 group-focus-within:ring-white motion-safe:group-hover:scale-[1.04]">
          <WideArt src={art} id={item.id} name={item.name} />
          <div className="absolute inset-0 flex items-center justify-center">
            <span className="glass-pill flex size-12 items-center justify-center opacity-95 motion-safe:transition group-hover:scale-110">
              <PlayIcon className="ml-0.5 size-5 text-white" />
            </span>
          </div>
          <div className="absolute inset-x-0 bottom-0">
            <ProgressBar value={fraction(item.position_s, item.duration_s)} />
          </div>
        </div>
        <div className="mt-1.5 line-clamp-2 px-0.5 text-sm leading-snug text-zinc-200">{item.label}</div>
      </Link>
      {onRemove && (
        <button
          type="button"
          onClick={onRemove}
          aria-label={`Remove ${item.label} from Continue Watching`}
          title="Remove from Continue Watching"
          className="glass-pill press absolute top-1.5 right-1.5 z-10 flex size-9 items-center justify-center text-white opacity-100 sm:opacity-0 sm:group-hover:opacity-100 sm:focus-visible:opacity-100"
        >
          <svg viewBox="0 0 24 24" className="size-4" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" aria-hidden="true">
            <path d="M6 6l12 12M18 6L6 18" />
          </svg>
        </button>
      )}
    </div>
  );
}

/** A titled horizontal row with arrow buttons on bigger screens. */
export function Row({ title, children }: { title: string; children: ReactNode }) {
  const scroller = useRef<HTMLDivElement>(null);
  const [atStart, setAtStart] = useState(true);
  const [atEnd, setAtEnd] = useState(false);
  const update = () => {
    const el = scroller.current;
    if (!el) return;
    setAtStart(el.scrollLeft < 8);
    setAtEnd(el.scrollLeft + el.clientWidth >= el.scrollWidth - 8);
  };
  const page = (dir: 1 | -1) => {
    const el = scroller.current;
    if (el) el.scrollBy({ left: dir * el.clientWidth * 0.85, behavior: "smooth" });
  };
  // Rise into place the first time the row scrolls into view.
  const section = useRef<HTMLElement>(null);
  const [seen, setSeen] = useState(typeof IntersectionObserver === "undefined");
  useEffect(() => {
    const el = section.current;
    if (!el || seen) return;
    const io = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) {
          setSeen(true);
          io.disconnect();
        }
      },
      { rootMargin: "0px 0px -8% 0px" },
    );
    io.observe(el);
    return () => io.disconnect();
  }, [seen]);
  const arrow = "absolute top-1/2 z-20 hidden size-12 -translate-y-1/2 items-center justify-center rounded-full glass-pill text-white opacity-0 motion-safe:transition-opacity group-hover/row:opacity-100 hover:bg-black/70 focus-visible:opacity-100 md:flex";
  return (
    <section ref={section} className={`group/row reveal row-lazy relative mb-8 sm:mb-10 ${seen ? "is-in" : ""}`}>
      <h2 className="gutter mb-2 text-lg font-bold tracking-tight text-zinc-100 sm:text-xl lg:text-2xl">{title}</h2>
      <div className="relative">
        {!atStart && (
          <button type="button" aria-label={`Scroll ${title} left`} onClick={() => page(-1)} className={`${arrow} left-2`}>
            <Chevron dir="left" />
          </button>
        )}
        <div
          ref={scroller}
          onScroll={update}
          className="no-scrollbar flex snap-x snap-mandatory gap-[var(--tile-gap)] overflow-x-auto overscroll-x-contain scroll-pl-[var(--gutter)] py-2 pl-[var(--gutter)]"
        >
          {children}
          <div aria-hidden className="w-[calc(var(--gutter)-var(--tile-gap))] flex-none" />
        </div>
        {!atEnd && (
          <button type="button" aria-label={`Scroll ${title} right`} onClick={() => page(1)} className={`${arrow} right-2`}>
            <Chevron dir="right" />
          </button>
        )}
      </div>
    </section>
  );
}

function Chevron({ dir }: { dir: "left" | "right" }) {
  return (
    <svg viewBox="0 0 24 24" className="size-8" fill="none" stroke="currentColor" strokeWidth="2.5" aria-hidden="true">
      <path d={dir === "left" ? "M15 18l-6-6 6-6" : "M9 6l6 6-6 6"} />
    </svg>
  );
}

export function TileSkeletons({ count = 8 }: { count?: number }) {
  return (
    <>
      {Array.from({ length: count }, (_, i) => (
        <div key={i} className="tile-poster">
          <div className="shimmer aspect-[2/3] rounded-xl" />
        </div>
      ))}
    </>
  );
}

export function PlayIcon({ className = "" }: { className?: string }) {
  return (
    <svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true" className={className}>
      <path d="M8 5.14v13.72a1 1 0 0 0 1.5.86l11.04-6.86a1 1 0 0 0 0-1.72L9.5 4.28A1 1 0 0 0 8 5.14z" />
    </svg>
  );
}
