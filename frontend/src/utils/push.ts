import { api } from "../api/client";

function urlBase64ToUint8Array(base64String: string): Uint8Array<ArrayBuffer> {
  const padding = "=".repeat((4 - (base64String.length % 4)) % 4);
  const base64 = (base64String + padding).replaceAll("-", "+").replaceAll("_", "/");
  const raw = window.atob(base64);
  const buf = new ArrayBuffer(raw.length);
  const out = new Uint8Array(buf);
  for (let i = 0; i < raw.length; i++) {
    out[i] = raw.charCodeAt(i);
  }
  return out;
}

export function isSecureOriginForPWA(): boolean {
  if (typeof window === "undefined") return false;
  return Boolean(window.isSecureContext);
}

export function isPushSupported(): boolean {
  return (
    typeof window !== "undefined" &&
    window.isSecureContext &&
    "serviceWorker" in navigator &&
    "PushManager" in window &&
    "Notification" in window
  );
}

export function isIOSNeedsInstall(): boolean {
  if (typeof navigator === "undefined") return false;
  const ua = navigator.userAgent.toLowerCase();
  const isIOS = /iphone|ipad|ipod/.test(ua);
  const isStandalone =
    window.matchMedia?.("(display-mode: standalone)").matches ||
    (navigator as { standalone?: boolean }).standalone === true;
  return isIOS && !isStandalone;
}

export async function subscribeWebPush(label?: string): Promise<{ ok: boolean; endpoint?: string; error?: string }> {
  if (!window.isSecureContext) {
    return {
      ok: false,
      error: "insecure_context",
    };
  }
  if (!isPushSupported()) {
    return { ok: false, error: "Web Push unsupported in this browser" };
  }
  const perm = await Notification.requestPermission();
  if (perm !== "granted") {
    return { ok: false, error: "permission_denied" };
  }
  const { public_key } = await api<{ public_key: string }>("/api/v1/push/vapid");
  const reg = await navigator.serviceWorker.ready;
  let sub = await reg.pushManager.getSubscription();
  if (!sub) {
    sub = await reg.pushManager.subscribe({
      userVisibleOnly: true,
      applicationServerKey: urlBase64ToUint8Array(public_key),
    });
  }
  const json = sub.toJSON();
  await api("/api/v1/push/subscribe", {
    method: "POST",
    body: JSON.stringify({
      endpoint: json.endpoint,
      keys: json.keys,
      label: label || navigator.platform || "Phone PWA",
    }),
  });
  return { ok: true, endpoint: json.endpoint };
}

export async function unsubscribeWebPush(): Promise<void> {
  if (!isPushSupported()) return;
  const reg = await navigator.serviceWorker.ready;
  const sub = await reg.pushManager.getSubscription();
  if (sub) {
    await api("/api/v1/push/subscribe", {
      method: "DELETE",
      body: JSON.stringify({ endpoint: sub.endpoint }),
    }).catch(() => {});
    await sub.unsubscribe().catch(() => {});
  }
}
