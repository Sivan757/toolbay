/* ToolBay Studio Service Worker */
const CACHE_PREFIX = 'toolbay-studio-';
const CACHE_NAME = CACHE_PREFIX + 'v3';

const PRECACHE_URLS = [
  '/',
  '/manifest.webmanifest',
  '/favicon.ico',
  '/favicon-32x32.png',
  '/favicon-64x64.png',
  '/apple-touch-icon.png',
  '/pwa-192x192.png',
  '/pwa-512x512.png',
  '/pwa-maskable-512x512.png'
];

const OFFLINE_HTML = `<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <meta name="theme-color" content="#FAF8F5" />
  <title>离线模式 · 兔贝 ToolBay</title>
  <style>
    :root { color-scheme: light; }
    * { box-sizing: border-box; }
    body {
      margin: 0;
      min-height: 100vh;
      display: grid;
      place-items: center;
      padding: 24px;
      background: #FAF8F5;
      color: #171615;
      font-family: -apple-system, BlinkMacSystemFont, "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Segoe UI", sans-serif;
    }
    .card {
      width: 100%;
      max-width: 400px;
      background: #FFFFFF;
      border: 1px solid #E8E4DC;
      border-radius: 16px;
      padding: 28px 24px;
      text-align: center;
      box-shadow: 0 12px 32px rgba(23, 22, 21, 0.06);
    }
    h1 { margin: 0 0 8px; font-size: 18px; font-weight: 650; letter-spacing: -0.02em; }
    p { margin: 0 0 20px; font-size: 14px; line-height: 1.6; color: #54514B; }
    button {
      border: none;
      border-radius: 10px;
      background: #171615;
      color: #FFFFFF;
      font-size: 14px;
      font-weight: 500;
      padding: 10px 20px;
      cursor: pointer;
    }
    button:hover { opacity: 0.9; }
  </style>
</head>
<body>
  <main class="card">
    <h1>当前处于离线状态</h1>
    <p>无法连接到兔贝 ToolBay 服务器，请检查网络连接后重试。</p>
    <button type="button" onclick="location.reload()">重新加载</button>
  </main>
</body>
</html>`;

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches.open(CACHE_NAME).then((cache) =>
      Promise.all(
        PRECACHE_URLS.map((url) =>
          cache.add(new Request(url, { cache: 'reload' })).catch(() => undefined)
        )
      )
    )
  );
  self.skipWaiting();
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) =>
        Promise.all(
          keys
            .filter((key) => key.startsWith(CACHE_PREFIX) && key !== CACHE_NAME)
            .map((key) => caches.delete(key))
        )
      )
      .then(() => self.clients.claim())
  );
});

self.addEventListener('message', (event) => {
  if (event.data && event.data.type === 'SKIP_WAITING') {
    self.skipWaiting();
  }
});

function shouldBypass(url) {
  if (url.origin !== self.location.origin) return true;
  const p = url.pathname;
  return (
    p.startsWith('/api/') ||
    p.startsWith('/api/toolbay/auth/oidc/') ||
    p === '/auth/callback' ||
    p.startsWith('/auth/callback/') ||
    p.startsWith('/_/') ||
    p === '/_' ||
    p === '/mcp' ||
    p.startsWith('/mcp/') ||
    p.startsWith('/downloads/') ||
    p.startsWith('/skills/') ||
    p.startsWith('/skill/') ||
    p.startsWith('/.well-known/') ||
    p === '/sitemap.xml' ||
    p === '/robots.txt' ||
    p === '/explore' ||
    p.startsWith('/explore/') ||
    p === '/sw.js'
  );
}

self.addEventListener('fetch', (event) => {
  const req = event.request;
  if (req.method !== 'GET') return;

  const url = new URL(req.url);
  if (shouldBypass(url)) return;

  // Navigation requests: Network-first with cached SPA shell fallback
  if (req.mode === 'navigate') {
    event.respondWith(
      fetch(req)
        .then((res) => {
          if (res && res.ok && res.type === 'basic') {
            const copy = res.clone();
            caches.open(CACHE_NAME).then((cache) => cache.put('/', copy)).catch(() => undefined);
          }
          return res;
        })
        .catch(async () => {
          const cached = (await caches.match(req)) || (await caches.match('/'));
          if (cached) return cached;
          return new Response(OFFLINE_HTML, {
            status: 503,
            headers: { 'Content-Type': 'text/html; charset=utf-8' }
          });
        })
    );
    return;
  }

  // Hashed Vite assets & static brand/PWA icons: Cache-first for instant WebAppIconDownloader hits
  if (url.pathname.startsWith('/assets/') || /\.(?:png|ico|webp)$/i.test(url.pathname)) {
    event.respondWith(
      caches.match(req).then((cached) => {
        if (cached) return cached;
        return fetch(req).then((res) => {
          if (res && res.ok && res.type === 'basic') {
            const copy = res.clone();
            caches.open(CACHE_NAME).then((cache) => cache.put(req, copy)).catch(() => undefined);
          }
          return res;
        });
      })
    );
    return;
  }

  // Manifest and other same-origin shell assets: Stale-while-revalidate
  event.respondWith(
    caches.match(req).then((cached) => {
      const networkFetch = fetch(req)
        .then((res) => {
          if (res && res.ok && res.type === 'basic') {
            const copy = res.clone();
            caches.open(CACHE_NAME).then((cache) => cache.put(req, copy)).catch(() => undefined);
          }
          return res;
        })
        .catch(() => cached);
      if (cached) {
        event.waitUntil(networkFetch);
        return cached;
      }
      return networkFetch;
    })
  );
});
