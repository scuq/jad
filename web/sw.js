// Service worker of the jad workbench. It makes the page installable as
// an app, and it keeps the client files in a cache, so the window opens
// without a download. The cache holds only the page, the icons, and the
// files under /assets/, whose names carry a content hash. The API, the
// sockets, and the login never go through the cache. The build puts a
// hash of all file names into VERSION, so each new build gets a new cache
// and deletes the old one.
const VERSION = "__JAD_BUILD__";
const CACHE = `jad-${VERSION}`;
const SHELL = [
  "/",
  "/favicon.svg",
  "/icon-192.png",
  "/icon-512.png",
  "/icon-maskable-512.png",
  "/manifest.webmanifest",
];

self.addEventListener("install", (event) => {
  event.waitUntil(
    caches
      .open(CACHE)
      .then((cache) => cache.addAll(SHELL))
      .then(() => self.skipWaiting()),
  );
});

self.addEventListener("activate", (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) =>
        Promise.all(
          keys.filter((k) => (k.startsWith("jad-") || k.startsWith("aditor-")) && k !== CACHE).map((k) => caches.delete(k)),
        ),
      )
      .then(() => self.clients.claim()),
  );
});

function keep(key, response) {
  if (response.ok && response.type === "basic") {
    const copy = response.clone();
    caches.open(CACHE).then((cache) => cache.put(key, copy));
  }
  return response;
}

self.addEventListener("fetch", (event) => {
  const req = event.request;
  if (req.method !== "GET") {
    return;
  }
  const url = new URL(req.url);
  if (url.origin !== self.location.origin) {
    return;
  }
  if (url.pathname.startsWith("/api/") || url.pathname.startsWith("/ws")) {
    return;
  }
  // The page comes from the daemon first, so an update shows at once. The
  // cached copy serves only while the daemon does not answer. The ticket
  // of a login is in the fragment, which the request does not carry.
  if (req.mode === "navigate") {
    event.respondWith(
      fetch(req)
        .then((r) => keep("/", r))
        .catch(() => caches.match("/").then((r) => r ?? Response.error())),
    );
    return;
  }
  if (url.pathname.startsWith("/assets/") || SHELL.includes(url.pathname)) {
    event.respondWith(caches.match(req).then((hit) => hit ?? fetch(req).then((r) => keep(req, r))));
  }
});
