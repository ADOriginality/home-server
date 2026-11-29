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

/** Whether moving between pages can animate (browser support, motion setting). */
export function canAnimatePages(): boolean {
  return (
    typeof document !== "undefined" &&
    typeof (document as VTDocument).startViewTransition === "function" &&
    !window.matchMedia?.("(prefers-reduced-motion: reduce)").matches
  );
}

export function navigate(to: string, opts: { replace?: boolean; plain?: boolean } = {}) {
  if (to === location.pathname + location.search) return;
  const go = () => {
    if (opts.replace) history.replaceState(null, "", to);
    else history.pushState(null, "", to);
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
