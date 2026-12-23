// Service Worker: speichert nur die Oberfläche selbst. Daten (/api/), /healthz
// und der Kalender laufen immer direkt zum Server. Version und Dateiliste setzt
// der Build ein (vite.config.js).
const PREFIX = 'pistonary-shell-';
const CACHE = PREFIX + '__VERSION__';
const PRECACHE = __PRECACHE__;

// Wie eine Anfrage behandelt wird: 'asset' (Inhalt im Namen, aus dem Speicher),
// 'page' und 'file' (erst der Server, ohne Netz der Speicher) oder null.
function strategy(method, mode, url, origin) {
  const { pathname, origin: from } = new URL(url);
  if (method !== 'GET' || from !== origin) return null;
  if (/^\/(api|kalender)(\/|$)|^\/healthz$/.test(pathname)) return null;
  if (pathname.startsWith('/assets/')) return 'asset';
  if (pathname === '/' || pathname === '/index.html') return 'page';
  if (mode === 'navigate') return null;
  return PRECACHE.includes(pathname) ? 'file' : null;
}

self.addEventListener('install', e => {
  self.skipWaiting();
  e.waitUntil(caches.open(CACHE).then(c => c.addAll(PRECACHE.map(p => new Request(p, { cache: 'reload' })))));
});

self.addEventListener('activate', e => {
  e.waitUntil(
    caches.keys()
      .then(keys => Promise.all(keys.filter(k => k.startsWith(PREFIX) && k !== CACHE).map(k => caches.delete(k))))
      .then(() => self.clients.claim()),
  );
});

async function fromCache(key) {
  return (await caches.open(CACHE)).match(key);
}

async function respond(kind, request) {
  if (kind === 'asset') {
    const hit = await fromCache(request);
    if (hit) return hit;
    const res = await fetch(request);
    if (res.ok) (await caches.open(CACHE)).put(request, res.clone());
    return res;
  }
  try {
    const res = await fetch(request);
    // Nur der Proxy antwortet: die gespeicherte Oberfläche ist besser als seine Fehlerseite.
    if (kind === 'page' && [502, 503, 504].includes(res.status)) return (await fromCache('/')) ?? res;
    return res;
  } catch (error) {
    const hit = await fromCache(kind === 'page' ? '/' : request);
    if (hit) return hit;
    throw error;
  }
}

self.addEventListener('fetch', e => {
  const kind = strategy(e.request.method, e.request.mode, e.request.url, self.location.origin);
  if (kind) e.respondWith(respond(kind, e.request));
});
