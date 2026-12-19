/* ToolBay Micro-App Runtime Service Worker */
(function () {
  var scopeUrl = (self.registration && self.registration.scope) || (self.location.origin + '/');
  var versionParam = '1';
  try {
    versionParam = new URL(self.location.href).searchParams.get('v') || '1';
  } catch (_) {}

  var CACHE_PREFIX = 'toolbay-app:' + scopeUrl + ':';
  var CACHE_NAME = CACHE_PREFIX + 'v' + versionParam;

  var OFFLINE_HTML =
    '<!doctype html><html lang="zh-CN"><head><meta charset="UTF-8">' +
    '<meta name="viewport" content="width=device-width,initial-scale=1.0">' +
    '<meta name="theme-color" content="#FAF8F5">' +
    '<title>离线模式 · 兔贝微应用</title>' +
    '<style>*{box-sizing:border-box}body{margin:0;min-height:100vh;display:grid;place-items:center;padding:24px;background:#FAF8F5;color:#171615;font-family:-apple-system,BlinkMacSystemFont,"PingFang SC","Microsoft YaHei","Segoe UI",sans-serif}.card{width:100%;max-width:380px;background:#fff;border:1px solid #E8E4DC;border-radius:16px;padding:28px 24px;text-align:center;box-shadow:0 12px 32px rgba(23,22,21,.06)}h1{margin:0 0 8px;font-size:17px;font-weight:650}p{margin:0 0 18px;font-size:14px;line-height:1.6;color:#54514B}button{border:none;border-radius:10px;background:#171615;color:#fff;font-size:14px;font-weight:500;padding:10px 20px;cursor:pointer}button:hover{opacity:.9}</style>' +
    '</head><body><main class="card"><h1>当前处于离线状态</h1><p>网络连接不可用，暂时无法加载此微应用的最新内容。</p><button type="button" onclick="location.reload()">重新加载</button></main></body></html>';

  self.addEventListener('install', function () {
    self.skipWaiting();
  });

  self.addEventListener('activate', function (event) {
    event.waitUntil(
      caches
        .keys()
        .then(function (keys) {
          return Promise.all(
            keys
              .filter(function (k) {
                return k.indexOf(CACHE_PREFIX) === 0 && k !== CACHE_NAME;
              })
              .map(function (k) {
                return caches.delete(k);
              })
          );
        })
        .then(function () {
          return self.clients.claim();
        })
    );
  });

  self.addEventListener('message', function (event) {
    if (event.data && event.data.type === 'SKIP_WAITING') {
      self.skipWaiting();
    }
  });

  function shouldBypass(url) {
    if (url.origin !== self.location.origin) return true;
    var p = url.pathname;
    if (
      p.indexOf('/api/v2/apps/') === 0 ||
      p.indexOf('/_data/') === 0 ||
      p.indexOf('/_blobs/') === 0 ||
      p.indexOf('/_proxy/') === 0 ||
      p === '/_unlock' ||
      p === '/sw.js' ||
      p.endsWith('/_unlock') ||
      p.endsWith('/sw.js')
    ) {
      return true;
    }
    return false;
  }

  self.addEventListener('fetch', function (event) {
    var req = event.request;
    if (req.method !== 'GET') return;

    var url;
    try {
      url = new URL(req.url);
    } catch (_) {
      return;
    }
    if (shouldBypass(url)) return;

    // Navigation: Network-first so fresh runtime tokens and app updates are always served online,
    // with seamless cached fallback when offline.
    if (req.mode === 'navigate') {
      event.respondWith(
        fetch(req)
          .then(function (res) {
            if (res && res.ok && res.type === 'basic') {
              var copy = res.clone();
              caches
                .open(CACHE_NAME)
                .then(function (cache) {
                  return cache.put(req, copy);
                })
                .catch(function () {});
            }
            return res;
          })
          .catch(function () {
            return caches.match(req).then(function (cached) {
              if (cached) return cached;
              return caches.match(scopeUrl).then(function (rootCached) {
                if (rootCached) return rootCached;
                return new Response(OFFLINE_HTML, {
                  status: 503,
                  headers: { 'Content-Type': 'text/html; charset=utf-8' }
                });
              });
            });
          })
      );
      return;
    }

    // Versioned immutable SDK assets (e.g., /_sdk/pwa/*.png?v=..., /_sdk/toolbay.js?v=...): Cache-first
    if (url.pathname.indexOf('/_sdk/') === 0 && url.search.indexOf('v=') !== -1) {
      event.respondWith(
        caches.match(req).then(function (cached) {
          if (cached) return cached;
          return fetch(req).then(function (res) {
            if (res && res.ok && res.type === 'basic') {
              var copy = res.clone();
              caches
                .open(CACHE_NAME)
                .then(function (cache) {
                  return cache.put(req, copy);
                })
                .catch(function () {});
            }
            return res;
          });
        })
      );
      return;
    }

    // Same-origin static assets (JS, CSS, images, fonts, wasm, manifest):
    // Stale-while-revalidate for fast startup and offline resilience.
    event.respondWith(
      caches.match(req).then(function (cached) {
        var networkPromise = fetch(req)
          .then(function (res) {
            if (res && res.ok && res.type === 'basic') {
              var copy = res.clone();
              caches
                .open(CACHE_NAME)
                .then(function (cache) {
                  return cache.put(req, copy);
                })
                .catch(function () {});
            }
            return res;
          })
          .catch(function () {
            return cached;
          });
        if (cached) {
          event.waitUntil(networkPromise);
          return cached;
        }
        return networkPromise;
      })
    );
  });
})();
