"use strict";
const CACHE = "ediary-shell-v8";
const SHELL = ["/", "/manifest.json", "/icon.svg", "/icon-192.png", "/icon-512.png", "/apple-touch-icon.png"];

self.addEventListener("install", (e) => {
  e.waitUntil(
    caches
      .open(CACHE)
      .then((c) => Promise.allSettled(SHELL.map((u) => c.add(u))))
      .then(() => self.skipWaiting()),
  );
});

self.addEventListener("activate", (e) => {
  e.waitUntil(
    caches.keys().then((keys) =>
      Promise.all(keys.filter((k) => k !== CACHE).map((k) => caches.delete(k))),
    ).then(() => self.clients.claim()),
  );
});

self.addEventListener("fetch", (e) => {
  const url = new URL(e.request.url);
  // INVARIANT: NEVER cache API responses, SSE streams, or URLs containing tokens.
  if (
    e.request.method !== "GET" ||
    url.pathname.startsWith("/api/") ||
    url.searchParams.has("token")
  ) {
    return;
  }
  e.respondWith(
    fetch(e.request)
      .then((res) => {
        if (res.ok && url.origin === self.location.origin) {
          const cp = res.clone();
          caches.open(CACHE).then((c) => c.put(e.request, cp));
        }
        return res;
      })
      .catch(() => caches.match(e.request)),
  );
});

// Native Web Push (RFC 8291 / VAPID) notification handler
self.addEventListener("push", (e) => {
  let payload = { title: "ediary", body: "", url: "/", tag: "ediary" };
  try {
    if (e.data) {
      const parsed = e.data.json();
      payload = { ...payload, ...parsed };
    }
  } catch {
    if (e.data) {
      payload.body = e.data.text();
    }
  }
  e.waitUntil(
    self.registration.showNotification(payload.title || "ediary", {
      body: payload.body || "",
      icon: "/icon-192.png",
      badge: "/icon-192.png",
      tag: payload.tag || "ediary",
      data: { url: payload.url || "/" },
    }),
  );
});

self.addEventListener("notificationclick", (e) => {
  e.notification.close();
  const targetUrl = (e.notification.data && e.notification.data.url) || "/";
  e.waitUntil(
    self.clients.matchAll({ type: "window", includeUncontrolled: true }).then((clients) => {
      for (const client of clients) {
        if ("focus" in client) {
          return client.focus();
        }
      }
      if (self.clients.openWindow) {
        return self.clients.openWindow(targetUrl);
      }
    }),
  );
});
