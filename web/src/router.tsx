import { useEffect, useState, type AnchorHTMLAttributes, type MouseEvent } from "react";
import { flushSync } from "react-dom";

/** A tiny history router: enough for a handful of screens, no dependency. */
const listeners = new Set<() => void>();

// Pages call pageReady() once their content is on screen, so a page
// transition can wait (briefly) for the real thing instead of a skeleton.
let readyWaiter: (() => void) | null = null;
export function pageReady() {
  readyWaiter?.();
  readyWaiter = null;
}

type VTDocument = Document & { startViewTransition?: (cb: () => void | Promise<void>) => { finished: Promise<void> } };

/**
 * Whether moving between pages uses the browser's page transitions (the
 * tapped poster growing into the title page). Wide screens only: on a
 * phone the whole screen would be photographed and cross faded, bars and
 * all, which stutters. Phones animate just the page area instead (see
 * pageMotion and .page-move in index.css), so the bars never move.
 */
export function canAnimatePages(): boolean {
  return (
    typeof document !== "undefined" &&
    typeof (document as VTDocument).startViewTransition === "function" &&
    !window.matchMedia?.("(prefers-reduced-motion: reduce)").matches &&
    !!window.matchMedia?.("(min-width: 1024px) and (hover: hover)").matches
  );
}

/** The main sections, in the order of the tab bar. */
const TAB_ORDER = ["/", "/shows", "/movies", "/videos", "/mylist"];
const tabIndex = (path: string) => TAB_ORDER.indexOf(path.split("?")[0]);

export type PageMotion = "right" | "left" | "open" | "close" | "fade";

/**
 * How the next page should arrive: tabs slide in from the side they sit
 * on, opening a title rises, going back settles, anything else fades.
 */
export function pageMotion(from: string, to: string, back = false): PageMotion {
  const a = tabIndex(from);
  const b = tabIndex(to);
  if (a >= 0 && b >= 0 && a !== b) return b > a ? "right" : "left";
  if (back) return "close";
  if (b < 0 && to.startsWith("/title/")) return "open";
  if (a < 0 && b >= 0) return "close";
  return "fade";
}

let lastPath = typeof location !== "undefined" ? location.pathname : "/";
function setMotion(to: string, back = false) {
  document.documentElement.dataset.move = pageMotion(lastPath, to, back);
  lastPath = to.split("?")[0];
}
// Where each page was scrolled to, so Back returns you to the same spot.
const scrollSpots = new Map<number, number>();
let entry = 0;
const entryOf = (state: unknown) => (state && typeof (state as { i?: unknown }).i === "number" ? (state as { i: number }).i : 0);

if (typeof window !== "undefined") {
  try {
    history.scrollRestoration = "manual";
  } catch {
    // Older browsers restore by themselves.
  }
  entry = entryOf(history.state);
  // Going back: the phone's own swipe already slides the page, so the page
  // simply appears where you left it, with no second animation.
  window.addEventListener(
    "popstate",
    (e) => {
      scrollSpots.set(entry, window.scrollY);
      entry = entryOf(e.state);
      document.documentElement.dataset.move = "none";
      lastPath = location.pathname;
      const y = scrollSpots.get(entry) ?? 0;
      // After the page has drawn (twice, for rows that size themselves late).
      requestAnimationFrame(() => {
        window.scrollTo(0, y);
        requestAnimationFrame(() => window.scrollTo(0, y));
      });
    },
    true,
  );
}

export function navigate(to: string, opts: { replace?: boolean; plain?: boolean } = {}) {
  if (to === location.pathname + location.search) return;
  const go = () => {
    setMotion(to);
    if (opts.replace) history.replaceState({ i: entry }, "", to);
    else {
      scrollSpots.set(entry, window.scrollY);
      entry += 1;
      history.pushState({ i: entry }, "", to);
    }
    window.scrollTo(0, 0);
    listeners.forEach((fn) => fn());
  };
  // The player has its own way of appearing; everything else cross fades,
  // and a tapped poster grows into the title page.
  if (opts.plain || !canAnimatePages() || to.startsWith("/watch/") || location.pathname.startsWith("/watch/")) {
    go();
    return;
  }
  try {
    (document as VTDocument).startViewTransition!(async () => {
      flushSync(go);
      // Hold the old picture a moment while the new page loads its data.
      // Kept short: a tap must feel answered at once, above all on a phone.
      await new Promise<void>((resolve) => {
        readyWaiter = resolve;
        window.setTimeout(resolve, 140);
      });
    });
  } catch {
    go();
  }
}

/**
 * Marks the picture that was tapped so it can grow into the next page.
 * Only one element may carry the name at a time.
 */
export function markTransitionArt(el: HTMLElement | null) {
  document.querySelectorAll<HTMLElement>("[data-vt-art]").forEach((x) => {
    x.style.removeProperty("view-transition-name");
    x.removeAttribute("data-vt-art");
  });
  // Only where the title page shows the same poster (wide screens). On a
  // phone the poster would stretch into a different, wide picture.
  if (el && canAnimatePages() && window.matchMedia?.("(min-width: 1024px)").matches) {
    el.style.setProperty("view-transition-name", "art");
    el.setAttribute("data-vt-art", "");
  }
}

export function useLocation() {
  const [loc, setLoc] = useState(() => ({ path: location.pathname, search: location.search }));
  useEffect(() => {
    const update = () => setLoc({ path: location.pathname, search: location.search });
    listeners.add(update);
    window.addEventListener("popstate", update);
    return () => {
      listeners.delete(update);
      window.removeEventListener("popstate", update);
    };
  }, []);
  return loc;
}

/** Matches "/title/:id" style patterns. Returns params or null. */
export function matchPath(pattern: string, path: string): Record<string, string> | null {
  const p = pattern.split("/").filter(Boolean);
  const s = path.split("/").filter(Boolean);
  if (p.length !== s.length) return null;
  const params: Record<string, string> = {};
  for (let i = 0; i < p.length; i++) {
    if (p[i].startsWith(":")) params[p[i].slice(1)] = decodeURIComponent(s[i]);
    else if (p[i] !== s[i]) return null;
  }
  return params;
}

export function Link({ to, onClick, ...props }: AnchorHTMLAttributes<HTMLAnchorElement> & { to: string }) {
  const handle = (e: MouseEvent<HTMLAnchorElement>) => {
    onClick?.(e);
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    navigate(to);
  };
  return <a href={to} onClick={handle} {...props} />;
}
