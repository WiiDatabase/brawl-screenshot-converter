// Placeholders are filled in by build-site.sh.
const VERSION = '__VERSION__';
const ASSETS = __ASSETS__;

const CACHE = `brawl-screenshot-converter-${VERSION}`;

// A Response that followed a redirect cannot answer a navigation, and the decoded
// body still carries the Content-Encoding of the wire format. Rebuilding drops both.
async function storable(response) {
    const type = response.headers.get('content-type');
    return new Response(await response.blob(), {
        status: 200,
        headers: type ? { 'content-type': type } : undefined,
    });
}

self.addEventListener('install', (event) => {
    event.waitUntil(
        caches.open(CACHE).then((cache) =>
            Promise.all(
                ASSETS.map(async (url) => {
                    // 'reload' skips the HTTP cache, where a stale copy of a file with a
                    // stable name may still be fresh.
                    const response = await fetch(url, { cache: 'reload' });
                    if (!response.ok) {
                        throw new Error(`${url} responded ${response.status}`);
                    }
                    await cache.put(url, await storable(response));
                }),
            ),
        ),
    );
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

    const key = request.mode === 'navigate' ? '/' : request;
    event.respondWith(
        caches.open(CACHE).then((cache) =>
            cache.match(key).then((cached) => cached || fetch(request)),
        ),
    );
});
