import { useState, type ReactNode } from "react";
import type { User } from "./auth";
import { Link, useLocation } from "./router";

export default function Shell({ user, onSignOut, children }: { user: User; onSignOut: () => void; children: ReactNode }) {
  const { path } = useLocation();
  const [menu, setMenu] = useState(false);
  const tab = (to: string, label: string) => {
    const active = to === "/" ? path === "/" : path.startsWith(to);
    return (
      <Link
        to={to}
        className={`flex min-h-11 shrink-0 items-center px-1.5 text-sm sm:px-2 ${active ? "font-semibold text-white" : "text-zinc-400 hover:text-zinc-200"}`}
        aria-current={active ? "page" : undefined}
      >
        {label}
      </Link>
    );
  };
  return (
    <div className="min-h-dvh text-zinc-100">
      <header className="sticky top-0 z-30 bg-gradient-to-b from-black/90 to-black/40 backdrop-blur-sm">
        <nav className="flex items-center gap-1 px-3 sm:gap-3 sm:px-8">
          <Link to="/" className="mr-1 flex min-h-11 shrink-0 items-center text-xl font-black tracking-tight text-red-600 sm:mr-2 sm:text-2xl">
            DriveFlix
          </Link>
          <div className="no-scrollbar flex min-w-0 flex-1 items-center overflow-x-auto sm:gap-2">
            {tab("/", "Home")}
            {tab("/movies", "Movies")}
            {tab("/shows", "Shows")}
            {tab("/search", "Search")}
          </div>
          <div className="relative shrink-0">
            <button
              type="button"
              onClick={() => setMenu(!menu)}
              aria-expanded={menu}
              aria-label="Account menu"
              className="flex size-11 items-center justify-center rounded-full bg-zinc-800 text-sm font-semibold uppercase ring-1 ring-zinc-700"
            >
              {user.username.slice(0, 1)}
            </button>
            {menu && (
              <div className="absolute right-0 mt-2 w-48 overflow-hidden rounded-lg bg-zinc-900 text-sm shadow-xl ring-1 ring-zinc-700" onClick={() => setMenu(false)}>
                <div className="border-b border-zinc-800 px-4 py-3 text-zinc-400">Signed in as {user.username}</div>
                {user.role === "admin" && (
                  <Link to="/admin" className="block px-4 py-3 hover:bg-zinc-800">
                    Admin
                  </Link>
                )}
                <Link to="/downloads" className="block px-4 py-3 hover:bg-zinc-800">
                  Downloads
                </Link>
                <Link to="/account" className="block px-4 py-3 hover:bg-zinc-800">
                  Account
                </Link>
                <Link to="/about" className="block px-4 py-3 hover:bg-zinc-800">
                  About
                </Link>
                <button type="button" onClick={onSignOut} className="block w-full px-4 py-3 text-left hover:bg-zinc-800">
                  Sign out
                </button>
              </div>
            )}
          </div>
        </nav>
      </header>
      {children}
    </div>
  );
}
