export function isAndroid(): boolean {
  if (typeof navigator === "undefined") return false;
  return /android/i.test(navigator.userAgent);
}

export function isMobileNative(): boolean {
  if (typeof window === "undefined") return false;
  const w = window as { wails?: unknown; __EDIARY_PLATFORM__?: string };
  if (w.__EDIARY_PLATFORM__ === "android" || w.__EDIARY_PLATFORM__ === "ios") {
    return true;
  }
  return isAndroid() && Boolean(w.wails);
}
