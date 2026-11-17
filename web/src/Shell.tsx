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
          <div className="no-scrollbar flex min-w-0 flex-1 items-center overflow-x-auto">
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
                {kids && <MenuLink to="/mylist">My List</MenuLink>}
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
      <main>{children}</main>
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
