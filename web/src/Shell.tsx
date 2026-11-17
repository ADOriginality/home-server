import { useEffect, useState, type ReactNode } from "react";
import type { User } from "./auth";
import { Link, useLocation } from "./router";

export default function Shell({ user, onSignOut, children }: { user: User; onSignOut: () => void; children: ReactNode }) {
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

  const tab = (to: string, label: string) => {
    const active = to === "/" ? path === "/" : path.startsWith(to);
    return (
      <Link
        to={to}
        className={`flex min-h-11 shrink-0 items-center px-1.5 transition-colors sm:px-2.5 ${kids ? "text-[0.95rem] font-bold sm:text-lg" : "text-sm sm:text-[0.95rem]"} ${active ? "font-semibold text-white" : "text-zinc-300 hover:text-zinc-100"}`}
        aria-current={active ? "page" : undefined}
      >
        {label}
      </Link>
    );
  };

  return (
    <div className={`min-h-dvh text-zinc-100 ${kids ? "kids" : ""}`}>
      <header
        className={`fixed inset-x-0 top-0 z-40 transition-colors duration-300 ${
          solid ? "bg-(--page-bg)/95 shadow-lg shadow-black/30 backdrop-blur" : "bg-gradient-to-b from-black/80 via-black/40 to-transparent"
        }`}
      >
        <nav className="gutter flex h-14 items-center gap-2 sm:h-16 sm:gap-6">
          <Link to="/" className="flex min-h-11 shrink-0 items-center gap-1 text-xl sm:gap-1.5 font-black tracking-tight text-red-600 sm:text-2xl lg:text-3xl">
            DriveFlix
            {kids && <span className="rounded-full bg-gradient-to-r from-amber-300 via-pink-400 to-sky-400 px-2 py-0.5 text-xs text-[#151a44] sm:px-2.5 sm:text-base">Kids</span>}
          </Link>
          <div className="no-scrollbar hidden min-w-0 flex-1 items-center overflow-x-auto sm:flex">
            {tab("/", "Home")}
            {kids ? (
              <>
                {tab("/videos", "Videos")}
                {tab("/shows", "Shows")}
                {tab("/movies", "Movies")}
              </>
            ) : (
              <>
                {tab("/shows", "Shows")}
                {tab("/movies", "Movies")}
                {tab("/videos", "Videos")}
                {tab("/mylist", "My List")}
              </>
            )}
          </div>
          <span className="flex-1 sm:hidden" />
          <Link to="/search" aria-label="Search" className={`flex size-11 shrink-0 items-center justify-center rounded-full hover:bg-white/10 ${path === "/search" ? "text-white" : "text-zinc-200"}`}>
            <svg viewBox="0 0 24 24" className="size-6" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true">
              <circle cx="11" cy="11" r="7" />
              <path d="M20 20l-3.5-3.5" />
            </svg>
          </Link>
          <div className="relative shrink-0">
            <button
              type="button"
              onClick={() => setMenu(!menu)}
              aria-expanded={menu}
              aria-label="Account menu"
              className={`flex size-9 items-center justify-center rounded-md text-sm font-bold uppercase shadow ${kids ? "rounded-full bg-gradient-to-br from-amber-300 to-pink-500 text-[#151a44]" : "bg-gradient-to-br from-red-500 to-red-800"}`}
            >
              {user.username.slice(0, 1)}
            </button>
            {menu && (
              <div className="absolute right-0 mt-3 w-56 overflow-hidden rounded-md border border-white/10 bg-black/95 text-sm shadow-2xl">
                <div className="border-b border-white/10 px-4 py-3 text-zinc-400">Signed in as {user.username}</div>
                {user.role === "admin" && <MenuLink to="/admin">Admin</MenuLink>}
                <MenuLink to="/downloads">Downloads</MenuLink>
                <MenuLink to="/account">Account</MenuLink>
                <MenuLink to="/about">About</MenuLink>
                <button type="button" onClick={onSignOut} className="block w-full border-t border-white/10 px-4 py-3 text-left hover:bg-white/10">
                  Sign out
                </button>
              </div>
            )}
          </div>
        </nav>
      </header>
      <main className="pb-[calc(4rem+env(safe-area-inset-bottom))] sm:pb-0">{children}</main>
      <BottomTabs path={path} kids={kids} />
    </div>
  );
}

function MenuLink({ to, children }: { to: string; children: ReactNode }) {
  return (
    <Link to={to} className="block px-4 py-3 hover:bg-white/10">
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

/** Phone navigation: a tab bar along the bottom, like streaming apps. */
function BottomTabs({ path, kids }: { path: string; kids: boolean }) {
  const tabs: [string, string][] = kids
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
  return (
    <nav
      aria-label="Sections"
      className="fixed inset-x-0 bottom-0 z-40 flex border-t border-white/10 bg-(--page-bg)/95 pb-[env(safe-area-inset-bottom)] backdrop-blur sm:hidden"
    >
      {tabs.map(([to, label]) => {
        const active = to === "/" ? path === "/" : path.startsWith(to);
        return (
          <Link
            key={to}
            to={to}
            aria-current={active ? "page" : undefined}
            className={`flex h-16 flex-1 flex-col items-center justify-center gap-1 text-[0.7rem] ${active ? "font-semibold text-white" : "text-zinc-400"} ${kids ? "text-xs" : ""}`}
          >
            <svg viewBox="0 0 24 24" className={kids ? "size-7" : "size-6"} fill="none" stroke="currentColor" strokeWidth={active ? 2.2 : 1.7} aria-hidden="true">
              <path d={icons[to]} strokeLinejoin="round" strokeLinecap="round" />
            </svg>
            {label}
          </Link>
        );
      })}
    </nav>
  );
}
