import type { ContinueItem, Title } from "./catalog";
import { fraction } from "./player";
import { Link } from "./router";

export function ProgressBar({ value }: { value: number }) {
  if (value <= 0) return null;
  return (
    <div className="h-1 w-full bg-zinc-700/80" role="progressbar" aria-valuenow={Math.round(value * 100)} aria-valuemin={0} aria-valuemax={100}>
      <div className="h-1 bg-red-600" style={{ width: `${value * 100}%` }} />
    </div>
  );
}

export function PosterCard({ title, className = "" }: { title: Title; className?: string }) {
  return (
    <Link to={`/title/${title.id}`} className={`group block ${className}`} aria-label={title.name}>
      <div className="relative aspect-[2/3] overflow-hidden rounded-md bg-zinc-800 ring-1 ring-white/5 motion-safe:transition group-hover:ring-2 group-hover:ring-zinc-300 group-focus-visible:ring-2 group-focus-visible:ring-red-500">
        {title.poster_url ? (
          <img src={title.poster_url} alt="" loading="lazy" decoding="async" className="size-full object-cover" />
        ) : (
          <div className="flex size-full items-center justify-center p-3 text-center text-sm font-semibold text-zinc-300">{title.name}</div>
        )}
      </div>
      <div className="mt-1.5 truncate text-xs text-zinc-400">
        {title.name}
        {title.year ? ` (${title.year})` : ""}
      </div>
    </Link>
  );
}

export function ContinueCard({ item }: { item: ContinueItem }) {
  const img = item.backdrop_url ?? item.poster_url;
  return (
    <Link to={`/watch/${item.file_id}`} className="group block" aria-label={`Continue ${item.label}`}>
      <div className="relative aspect-video overflow-hidden rounded-md bg-zinc-800 ring-1 ring-white/5 group-hover:ring-2 group-hover:ring-zinc-300">
        {img && <img src={img} alt="" loading="lazy" decoding="async" className="size-full object-cover" />}
        <div className="absolute inset-0 flex items-center justify-center bg-black/30 opacity-0 motion-safe:transition group-hover:opacity-100">
          <PlayIcon className="size-12 text-white" />
        </div>
        <div className="absolute inset-x-0 bottom-0">
          <ProgressBar value={fraction(item.position_s, item.duration_s)} />
        </div>
      </div>
      <div className="mt-1.5 truncate text-xs text-zinc-300">{item.label}</div>
    </Link>
  );
}

export function Row({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className="mb-8">
      <h2 className="mb-2 px-4 text-lg font-semibold text-zinc-100 sm:px-8">{title}</h2>
      <div className="no-scrollbar flex snap-x snap-mandatory gap-3 overflow-x-auto scroll-px-4 px-4 pb-2 sm:scroll-px-8 sm:px-8">{children}</div>
    </section>
  );
}

export function PosterSkeletons({ count = 8 }: { count?: number }) {
  return (
    <>
      {Array.from({ length: count }, (_, i) => (
        <div key={i} className="aspect-[2/3] w-32 shrink-0 animate-pulse rounded-md bg-zinc-800 sm:w-40" />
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
