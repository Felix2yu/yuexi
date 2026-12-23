/*
 * 月汐 Service Worker —— 依据 pwa-preset/sw-template.js（契约见 ../../PWA规范.md）
 *
 * 版本号由 Go 在 /sw.js 下发时把 __BUILD_VERSION__ 替换为内嵌静态资源的内容哈希
 * （见 internal/handler/static.go 的 swVersion）。前端资产一变，缓存名即变，
 * activate 阶段就会淘汰旧缓存 —— 不再像过去那样把 `yuexi-v3` 写死。
 */
const BUILD_VERSION = '__BUILD_VERSION__';
const CACHE_PREFIX = 'yuexi';
const SHELL_CACHE = `${CACHE_PREFIX}-shell-${BUILD_VERSION}`;
const DATA_CACHE = `${CACHE_PREFIX}-data-${BUILD_VERSION}`;
const KEEP = new Set([SHELL_CACHE, DATA_CACHE]);
const MAX_ENTRIES = 200;
const NET_TIMEOUT_MS = 8000;

// 离线可用的页面壳 + 首屏静态资源（路由需登录态，逐个缓存、单个失败不阻断整体安装）。
// 静态资源必须预缓存：首次访问时 SW 尚未接管页面，运行时 cache-first 来不及保存，
// 不预缓存的话离线打开会出现 HTML 有了但样式/脚本 404 → 白屏。
const SHELL_ASSETS = [
  '/',
  '/stats',
  '/person',
  '/settings',
  '/export',
  '/manifest.json',
  '/static/tailwind.css',
  '/static/alpine.min.js',
  '/static/confirm.js',
  '/static/chart.umd.min.js'
];

function fetchWithTimeout(request) {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), NET_TIMEOUT_MS);
  return fetch(request, { signal: controller.signal }).finally(() => clearTimeout(timer));
}

self.addEventListener('install', event => {
  event.waitUntil(
    caches.open(SHELL_CACHE).then(cache =>
      Promise.all(
        SHELL_ASSETS.map(url =>
          cache.add(new Request(url, { cache: 'reload' })).catch(() => undefined)
        )
      )
    )
  );
  self.skipWaiting();
});

self.addEventListener('activate', event => {
  event.waitUntil(
    caches.keys().then(keys =>
      Promise.all(
        keys
          .filter(k => k.startsWith(`${CACHE_PREFIX}-`) && !KEEP.has(k))
          .map(k => caches.delete(k))
      )
    )
  );
  self.clients.claim();
});

self.addEventListener('message', event => {
  if (event.data === 'SKIP_WAITING') self.skipWaiting();
});

/** 写 API 缓存并裁剪到上限（FIFO）。 */
async function putWithLimit(request, response) {
  const cache = await caches.open(DATA_CACHE);
  await cache.put(request, response);
  const keys = await cache.keys();
  if (keys.length > MAX_ENTRIES) {
    for (const k of keys.slice(0, keys.length - MAX_ENTRIES)) {
      await cache.delete(k);
    }
  }
}

self.addEventListener('fetch', event => {
  const { request } = event;
  const url = new URL(request.url);

  if (request.method !== 'GET') return;
  if (url.origin !== self.location.origin) return;

  // API 与记录变更：网络优先（带超时），失败回退缓存（带条目上限，避免无限膨胀）
  if (url.pathname.startsWith('/api/') || url.pathname.startsWith('/record/')) {
    event.respondWith(
      fetchWithTimeout(request)
        .then(response => {
          if (response.ok) putWithLimit(request, response.clone()).catch(() => undefined);
          return response;
        })
        .catch(async () => (await caches.match(request)) || Response.error())
    );
    return;
  }

  // HTML 导航（服务端渲染、带数据）：网络优先（带超时），失败回落缓存或首页壳
  if (request.mode === 'navigate') {
    event.respondWith(
      fetchWithTimeout(request)
        .then(response => {
          if (response.ok) {
            caches
              .open(SHELL_CACHE)
              .then(cache => cache.put(request, response.clone()))
              .catch(() => undefined);
          }
          return response;
        })
        .catch(async () => (await caches.match(request)) || caches.match('/'))
    );
    return;
  }

  // 静态资源：缓存优先，未命中再走网络（带超时）
  event.respondWith(
    caches.match(request).then(
      cached =>
        cached ||
        fetchWithTimeout(request).then(response => {
          if (response.ok) {
            caches
              .open(SHELL_CACHE)
              .then(cache => cache.put(request, response.clone()))
              .catch(() => undefined);
          }
          return response;
        })
    )
  );
});
