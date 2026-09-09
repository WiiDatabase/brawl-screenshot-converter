// Placeholders are filled in by build-site.sh.
const VERSION = '__VERSION__';
const ASSETS = __ASSETS__;

const CACHE = `brawl-screenshot-converter-${VERSION}`;

self.addEventListener('install', (event) => {
    // 'reload' skips the HTTP cache, where a stale copy of a file with a stable name
    // may still be fresh.
    const requests = ASSETS.map((url) => new Request(url, { cache: 'reload' }));
    event.waitUntil(caches.open(CACHE).then((cache) => cache.addAll(requests)));
});

self.addEventListener('activate', (event) => {
    event.waitUntil(
        caches
            .keys()
            .then((keys) => Promise.all(keys.filter((key) => key !== CACHE).map((key) => caches.delete(key))))
            .then(() => self.clients.claim()),
    );
});

self.addEventListener('message', (event) => {
    if (event.data === 'SKIP_WAITING') {
        self.skipWaiting();
    }
});

self.addEventListener('fetch', (event) => {
    const request = event.request;
    if (request.method !== 'GET') {
        return;
    }

    const url = new URL(request.url);
    if (url.origin !== self.location.origin || url.pathname === '/404.html') {
        return;
    }

    const key = request.mode === 'navigate' ? '/index.html' : request;
    event.respondWith(
        caches.open(CACHE).then((cache) =>
            cache.match(key).then((cached) => cached || fetch(request)),
        ),
    );
});
