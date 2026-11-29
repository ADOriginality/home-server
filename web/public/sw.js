// DriveFlix service worker: caches the app shell only (never videos or API
// data) so the app installs to the home screen and opens instantly, and
// the Downloads page works with no connection.
const CACHE = "driveflix-shell-v2";
const SHELL = ["/", "/manifest.webmanifest", "/icon-192.png", "/icon-512.png", "/favicon.svg"];

// The page's own scripts and styles, read from the HTML, so the app also
// opens offline after a single visit.
async function cacheShell(html) {
  const c = await caches.open(CACHE);
  const assets = [...html.matchAll(/(?:src|href)="(\/assets\/[^"]+)"/g)].map((m) => m[1]);
  await Promise.all(
    assets.map(async (a) => {
      if (!(await c.match(a))) {
        const res = await fetch(a);
        if (res.ok) await c.put(a, res);
      }
    }),
  );
  // Drop scripts and styles from older versions of the app.
  for (const req of await c.keys()) {
    const p = new URL(req.url).pathname;
    if (p.startsWith("/assets/") && !assets.includes(p)) await c.delete(req);
  }
}

self.addEventListener("install", (e) => {
  e.waitUntil(
    caches
      .open(CACHE)
      .then((c) => c.addAll(SHELL))
      .then(() => fetch("/"))
      .then((res) => (res.ok ? res.text().then(cacheShell) : undefined))
      .catch(() => undefined)
      .then(() => self.skipWaiting()),
  );
});

self.addEventListener("activate", (e) => {
  e.waitUntil(
    caches
      .keys()
      .then((keys) => Promise.all(keys.filter((k) => k !== CACHE).map((k) => caches.delete(k))))
      .then(() => self.clients.claim()),
  );
});

self.addEventListener("fetch", (e) => {
  const req = e.request;
  const url = new URL(req.url);
  if (req.method !== "GET" || url.origin !== location.origin || url.pathname.startsWith("/api/")) return;

  if (req.mode === "navigate") {
    // Fresh app when online, cached shell when offline.
    e.respondWith(
      fetch(req)
        .then((res) => {
          // Only a good page may become the offline copy.
          if (res.ok && (res.headers.get("Content-Type") || "").includes("text/html")) {
            const copy = res.clone();
            const text = res.clone();
            caches.open(CACHE).then((c) => c.put("/", copy));
            text.text().then(cacheShell).catch(() => undefined);
          }
          return res;
        })
        .catch(() => caches.match("/").then((hit) => hit || Response.error())),
    );
    return;
  }
  if (url.pathname.startsWith("/assets/") || SHELL.includes(url.pathname)) {
    // Fingerprinted files never change: cache first.
    e.respondWith(
      caches.match(req).then(
        (hit) =>
          hit ||
          fetch(req).then((res) => {
            if (res.ok) {
              const copy = res.clone();
              caches.open(CACHE).then((c) => c.put(req, copy));
            }
            return res;
          }),
      ),
    );
  }
});
