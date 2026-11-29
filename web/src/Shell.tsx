import { useEffect, useRef, useState, type ReactNode } from "react";
import type { User } from "./auth";
import Avatar from "./Avatar";
import { Toasts } from "./toast";
import { warmPages } from "./catalog";
import { Link, useLocation } from "./router";

export default function Shell({
  user,
  onSignOut,
  onSwitch,
  children,
}: {
  user: User;
  onSignOut: () => void;
  onSwitch: (mode: "pick" | "manage") => void;
  children: ReactNode;
}) {
  const who = user.profile?.name ?? user.username;
  const color = user.profile?.color ?? 0;
  const { path } = useLocation();
  const kids = !!user.kids;
  const [menu, setMenu] = useState(false);
  const [solid, setSolid] = useState(false);

  useEffect(() => {
    const onScroll = () => setSolid(window.scrollY > 24);
    onScroll();
    window.addEventListener("scroll", onScroll, { passive: true });
    return () => window.removeEventListener("scroll", onScroll);
  }, []);
  useEffect(() => setMenu(false), [path]);
  // Shortly after opening, load the other tabs quietly so they open at once.
  useEffect(() => {
    const id = window.setTimeout(warmPages, 1200);
    return () => window.clearTimeout(id);
  }, [user.id, user.kids]);
  const menuBox = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!menu) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setMenu(false);
    const onDown = (e: PointerEvent) => {
      if (menuBox.current && !menuBox.current.contains(e.target as Node)) setMenu(false);
    };
    window.addEventListener("keydown", onKey);
    window.addEventListener("pointerdown", onDown);
    return () => {
      window.removeEventListener("keydown", onKey);
      window.removeEventListener("pointerdown", onDown);
    };
  }, [menu]);

  const tabs = sections(kids);
  const activeIndex = tabs.findIndex(([to]) => (to === "/" ? path === "/" : path.startsWith(to)));

  return (
    <div className={`ambient min-h-dvh text-zinc-100 ${kids ? "kids" : ""}`}>
      <header
        className={`fixed inset-x-0 top-0 z-40 pt-[env(safe-area-inset-top)] transition-[background,box-shadow] duration-500 ${
          solid ? "bg-(--page-bg)/90 shadow-[0_10px_30px_-12px_rgb(0_0_0/0.6)] backdrop-blur-2xl backdrop-saturate-150" : "bg-gradient-to-b from-black/70 via-black/30 to-transparent"
        }`}
      >
        <nav className="gutter flex h-16 items-center gap-3 sm:h-20 sm:gap-6">
          <Link to="/" className="flex min-h-11 shrink-0 items-center gap-1 text-2xl font-black tracking-tight text-red-600 drop-shadow-[0_0_14px_rgb(229_9_20/0.45)] sm:gap-1.5 lg:text-3xl">
            DriveFlix
            {kids && <span className="rounded-full bg-gradient-to-r from-amber-300 via-pink-400 to-sky-400 px-2 py-0.5 text-xs text-[#151a44] sm:px-2.5 sm:text-base">Kids</span>}
          </Link>
          {/* Desktop and tablet: the sections in a glass capsule with a sliding highlight. */}
          <div className="hidden min-w-0 flex-1 sm:flex">
            <div className="glass-pill relative flex items-center p-1">
              {activeIndex >= 0 && (
                <span
                  aria-hidden="true"
                  className="absolute top-1 bottom-1 rounded-full bg-white/18 shadow-[inset_0_1px_0_rgb(255_255_255/0.35)] transition-all duration-500 ease-[cubic-bezier(0.2,0.8,0.2,1)]"
                  style={{ left: `calc(${activeIndex} * (100% - 0.5rem) / ${tabs.length} + 0.25rem)`, width: `calc((100% - 0.5rem) / ${tabs.length})` }}
                />
              )}
              {tabs.map(([to, label], i) => (
                <Link
                  key={to}
                  to={to}
                  aria-current={i === activeIndex ? "page" : undefined}
                  className={`relative flex min-h-10 w-24 items-center justify-center rounded-full transition-colors lg:w-28 ${kids ? "text-base font-bold" : "text-sm"} ${
                    i === activeIndex ? "font-semibold text-white" : "text-zinc-300 hover:text-white"
                  }`}
                >
                  {label}
                </Link>
              ))}
            </div>
          </div>
          <span className="flex-1 sm:hidden" />
          <Link
            to="/search"
            aria-label="Search"
            className={`glass-pill press flex size-11 shrink-0 items-center justify-center ${path === "/search" ? "text-white" : "text-zinc-200"}`}
          >
            <svg viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="2.2" aria-hidden="true">
              <circle cx="11" cy="11" r="7" />
              <path d="M20 20l-3.5-3.5" />
            </svg>
          </Link>
          <div ref={menuBox} className="relative shrink-0">
            <button type="button" onClick={() => setMenu(!menu)} aria-expanded={menu} aria-label="Account menu" className="press flex size-11 items-center justify-center rounded-xl">
              <Avatar name={who} kids={kids} color={color} size="sm" />
            </button>
            {menu && (
              <div className="glass-strong pop-in absolute right-0 mt-3 w-60 overflow-hidden rounded-2xl text-sm" style={{ transformOrigin: "top right" }}>
                <div className="flex items-center gap-3 border-b border-white/10 px-4 py-3">
                  <Avatar name={who} kids={kids} color={color} size="sm" />
                  <span className="min-w-0">
                    <span className="block truncate font-semibold text-white">{who}</span>
                    <span className="text-xs text-zinc-400">{kids ? "Kids profile" : `Signed in as ${user.username}`}</span>
                  </span>
                </div>
                <MenuButton onClick={() => onSwitch("pick")}>Switch profile</MenuButton>
                {!kids && <MenuButton onClick={() => onSwitch("manage")}>Manage profiles</MenuButton>}
                {user.role === "admin" && !kids && <MenuLink to="/admin" onClick={() => setMenu(false)}>Admin</MenuLink>}
                <MenuLink to="/downloads" onClick={() => setMenu(false)}>Downloads</MenuLink>
                {!kids && <MenuLink to="/account" onClick={() => setMenu(false)}>Account</MenuLink>}
                <MenuLink to="/about" onClick={() => setMenu(false)}>About</MenuLink>
                {!kids && (
                  <button type="button" onClick={onSignOut} className="block w-full border-t border-white/10 px-4 py-3 text-left text-zinc-400 hover:bg-white/10">
                    Sign out of this device
                  </button>
                )}
              </div>
            )}
          </div>
        </nav>
      </header>
      <main key={path} className="page-move pb-[calc(6rem+env(safe-area-inset-bottom))] sm:pb-0">
        {children}
      </main>
      <BottomTabs tabs={tabs} activeIndex={activeIndex} kids={kids} />
      <Toasts />
    </div>
  );
}

function sections(kids: boolean): [string, string][] {
  return kids
    ? [
        ["/", "Home"],
        ["/videos", "Videos"],
        ["/shows", "Shows"],
        ["/movies", "Movies"],
        ["/mylist", "My List"],
      ]
    : [
        ["/", "Home"],
        ["/shows", "Shows"],
        ["/movies", "Movies"],
        ["/videos", "Videos"],
        ["/mylist", "My List"],
      ];
}

function MenuButton({ onClick, children }: { onClick: () => void; children: ReactNode }) {
  return (
    <button type="button" onClick={onClick} className="block w-full px-4 py-3 text-left hover:bg-white/10">
      {children}
    </button>
  );
}

function MenuLink({ to, children, onClick }: { to: string; children: ReactNode; onClick?: () => void }) {
  return (
    <Link to={to} onClick={onClick} className="block px-4 py-3 hover:bg-white/10">
      {children}
    </Link>
  );
}

const icons: Record<string, string> = {
  "/": "M4 11l8-7 8 7v9a1 1 0 0 1-1 1h-4v-6h-6v6H5a1 1 0 0 1-1-1z",
  "/shows": "M3 6h18v11H3zM8 21h8M12 17v4",
  "/movies": "M4 5h16v14H4zM4 9h16M4 15h16M8 5v4M16 5v4M8 15v4M16 15v4",
  "/videos": "M4 6h12v12H4zM16 10l5-3v10l-5-3",
  "/mylist": "M12 5v14M5 12h14",
};

/** Phone navigation: a floating glass tab bar, like iOS. */
function BottomTabs({ tabs, activeIndex, kids }: { tabs: [string, string][]; activeIndex: number; kids: boolean }) {
  return (
    <nav aria-label="Sections" className="fixed inset-x-3 bottom-[calc(0.75rem+env(safe-area-inset-bottom))] z-40 sm:hidden">
      <div className="glass-strong tabbar relative flex rounded-[1.75rem] p-1.5">
        {activeIndex >= 0 && (
          <span
            aria-hidden="true"
            className="absolute top-1.5 bottom-1.5 rounded-[1.4rem] bg-white/15 shadow-[inset_0_1px_0_rgb(255_255_255/0.3)] transition-all duration-500 ease-[cubic-bezier(0.2,0.8,0.2,1)]"
            style={{ left: `calc(${activeIndex} * (100% - 0.75rem) / ${tabs.length} + 0.375rem)`, width: `calc((100% - 0.75rem) / ${tabs.length})` }}
          />
        )}
        {tabs.map(([to, label], i) => {
          const active = i === activeIndex;
          return (
            <Link
              key={to}
              to={to}
              aria-current={active ? "page" : undefined}
              className={`press relative flex h-14 flex-1 flex-col items-center justify-center gap-0.5 ${kids ? "text-xs" : "text-[0.68rem]"} ${active ? "font-semibold text-white" : "text-zinc-400"}`}
            >
              <svg
                viewBox="0 0 24 24"
                className={`transition-transform duration-300 ${active ? "scale-110" : ""} ${kids ? "size-7" : "size-6"}`}
                fill="none"
                stroke="currentColor"
                strokeWidth={active ? 2.2 : 1.7}
                aria-hidden="true"
              >
                <path d={icons[to]} strokeLinejoin="round" strokeLinecap="round" />
              </svg>
              {label}
            </Link>
          );
        })}
      </div>
    </nav>
  );
}
