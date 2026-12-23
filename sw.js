// Cache apenas os arquivos estáticos da própria PWA. Nenhuma credencial ou API.
const CACHE = 'trena-soares-v8';
const SHELL = ['./', './index.html', './manifest.webmanifest', './fonts.css',
  './fonts/barlow-condensed-latin-500-normal.woff2', './fonts/barlow-condensed-latin-600-normal.woff2', './fonts/barlow-condensed-latin-700-normal.woff2',
  './fonts/atkinson-hyperlegible-latin-400-normal.woff2', './fonts/atkinson-hyperlegible-latin-700-normal.woff2',
  './fonts/ibm-plex-mono-latin-400-normal.woff2', './fonts/ibm-plex-mono-latin-500-normal.woff2',
  './icon-192.png', './icon-512.png', './icon-maskable-512.png'];
const staticURLs = new Set(SHELL.map(path => new URL(path, self.registration.scope).href));
self.addEventListener('install', event => {
  event.waitUntil(caches.open(CACHE).then(cache => cache.addAll(SHELL)).then(() => self.skipWaiting()));
});
self.addEventListener('activate', event => {
  event.waitUntil(caches.keys()
    .then(keys => Promise.all(keys.filter(key => key.startsWith('trena-soares-') && key !== CACHE).map(key => caches.delete(key))))
    .then(() => self.clients.claim()));
});
self.addEventListener('fetch', event => {
  const req = event.request;
  if (req.method !== 'GET' || new URL(req.url).origin !== self.location.origin) return;
  const url = new URL(req.url);
  if (url.pathname.startsWith('/api/')) return;
  if (req.mode === 'navigate' && url.href.startsWith(self.registration.scope)) {
    event.respondWith(fetch(req).then(async response => {
      if (response.ok && staticURLs.has(url.href)) {
        const cache = await caches.open(CACHE); await cache.put(req, response.clone());
      }
      return response;
    }).catch(async () => (await caches.match(req)) || (await caches.match('./index.html')) || Response.error()));
    return;
  }
  if (!staticURLs.has(url.href)) return;
  event.respondWith(caches.match(req).then(hit => hit || fetch(req)));
});
