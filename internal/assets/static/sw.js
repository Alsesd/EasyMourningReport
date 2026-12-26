// Versioned app-shell service worker: keeps the interface files and icons, falls back to /offline when disconnected.
// The server writes `self.LEGKYI_BUILD = {id, files}` in front of this file: the entry files of the current interface.
// Every new interface is therefore a new worker with a cache of its own.
const BUILD = self.LEGKYI_BUILD || { id: "", files: [] };
const CACHE = "legkyi-zvit-v28" + (BUILD.id ? "-" + BUILD.id : "");
const HASHED = "/static/app/assets/"; // names with a content hash: a file never changes under its name
const PRECACHE = [
  "/static/favicon.svg?v=7.1",
  "/static/icon.svg?v=7.1",
  "/static/badge-96.png?v=7.1",
  "/offline",
  "/static/icon-192.png?v=7.1",
  "/static/icon-512.png?v=7.1",
  "/static/apple-touch-icon.png?v=7.1",
  "/manifest.webmanifest",
  "/static/manifest.webmanifest"
];

self.addEventListener("install", event => {
  // No skipWaiting here: a page that is open still uses the files of its own build. The new worker waits until the
  // person agrees to update (or closes the app), see the message handler.
  event.waitUntil(caches.open(CACHE).then(cache => cache.addAll(PRECACHE.concat(BUILD.files))));
});

self.addEventListener("activate", event => {
  event.waitUntil(
    caches.keys()
      .then(async keys => {
        // Open tabs may still request the last build. Retain only immutable assets,
        // never old manifests, offline pages or another application's caches.
        const old = keys.filter(k => k.startsWith("legkyi-zvit-v") && k !== CACHE);
        const previous = old.pop();
        await Promise.all(old.map(k => caches.delete(k)));
        if (previous) {
          const cache = await caches.open(previous);
          const requests = await cache.keys();
          await Promise.all(requests.filter(r => !new URL(r.url).pathname.startsWith(HASHED)).map(r => cache.delete(r)));
        }
      })
      .then(() => self.clients.claim())
  );
});

self.addEventListener("message", event => {
  const type = event.data && event.data.type;
  if (type === "legkyi:build" && event.ports[0]) event.ports[0].postMessage({ files: BUILD.files });
  if (type === "legkyi:activate") event.waitUntil(self.skipWaiting());
});

function keep(event, request, response) {
  if (response && response.ok) {
    const copy = response.clone();
    event.waitUntil(caches.open(CACHE).then(cache => cache.put(request, copy)).catch(() => undefined));
  }
  return response;
}

self.addEventListener("fetch", event => {
  const request = event.request;
  const url = new URL(request.url);

  // Cross-origin, changes, and everything of the API (account data, downloads) go to the network untouched.
  if (request.method !== "GET" || url.origin !== self.location.origin || url.pathname.startsWith("/api/")) return;

  // Navigation requests: network-first with /offline fallback
  if (request.mode === "navigate") {
    event.respondWith(fetch(request).catch(() => caches.match("/offline")));
    return;
  }

  if (url.pathname.startsWith(HASHED)) {
    event.respondWith(
      caches.match(request).then(cached => cached || fetch(request).then(response => keep(event, request, response)))
    );
    return;
  }

  // Icons and the like: the kept copy at once, refreshed for the next time.
  if (url.pathname.startsWith("/static/")) {
    event.respondWith(
      caches.match(request).then(cached => {
        const fresh = fetch(request).then(response => keep(event, request, response));
        if (!cached) return fresh;
        event.waitUntil(fresh.catch(() => undefined));
        return cached;
      })
    );
  }
});

const windows = () => self.clients.matchAll({ type: "window", includeUncontrolled: true });

/** Tells the open pages that the list of notifications changed. */
async function announceChange() {
  for (const w of await windows()) w.postMessage({ type: "legkyi:notifications" });
}

// Web Push: the server sends {id, title, body, link}. Chrome requires every push to show a notification. The tag is
// the same one the open page uses ("legkyi-<id>"), so a message never appears twice.
self.addEventListener("push", event => {
  let data = {};
  try { data = (event.data && event.data.json()) || {}; } catch (e) { data = {}; }
  const title = data.title || "Легкий звіт";
  event.waitUntil(Promise.all([
    self.registration.showNotification(title, {
      body: data.body || "",
      tag: "legkyi-" + (data.id || "msg"),
      icon: "/static/icon-192.png?v=7.1",
      badge: "/static/badge-96.png?v=7.1",
      data: { link: data.link || "/", id: data.id || 0 }
    }),
    announceChange().catch(() => undefined)
  ]));
});

/** Only a page of this app: another site, the API or a "//host" path becomes the start page. */
function pagePath(link) {
  try {
    const url = new URL(String(link || "/"), self.location.origin);
    if (url.origin === self.location.origin && !url.pathname.startsWith("//") && !url.pathname.startsWith("/api/")) {
      return url.pathname + url.search + url.hash;
    }
  } catch (e) { /* not an address */ }
  return "/";
}

const ACK_MS = 3000;

/** Asks an open page to go to the address itself. False when nobody there answers (the offline page, a crashed tab). */
function askPage(client, link) {
  return new Promise(resolve => {
    const channel = new MessageChannel();
    const timer = setTimeout(() => resolve(false), ACK_MS);
    channel.port1.onmessage = () => { clearTimeout(timer); resolve(true); };
    client.postMessage({ type: "legkyi:open", link }, [channel.port2]);
  });
}

async function openPage(link) {
  const all = await windows();
  const page = all.find(w => w.focused) || all.find(w => w.visibilityState === "visible") || all[0];
  if (page) {
    try {
      const focused = (await page.focus()) || page;
      if (await askPage(focused, link)) return;
    } catch (e) { /* the window is gone or may not be focused: open a new one */ }
  }
  try {
    await self.clients.openWindow(link);
  } catch (e) {
    // The browser allows one window action per tap and focus() may have used it. The page did not answer, so it is
    // not the running app and has no form to lose.
    if (!page) throw e;
    await page.navigate(link);
  }
}

/** Tapping a message is reading it. The server only marks the signed-in person's own messages. */
async function markRead(id) {
  if (!Number.isInteger(id) || id <= 0) return;
  const response = await fetch("/api/v1/notifications/" + id + "/read", {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json", "X-Requested-With": "fetch" },
    body: "{}"
  });
  if (response.ok) await announceChange();
}

self.addEventListener("notificationclick", event => {
  event.notification.close();
  const data = event.notification.data || {};
  event.waitUntil(Promise.all([openPage(pagePath(data.link)), markRead(data.id).catch(() => undefined)]));
});
