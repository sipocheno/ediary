// Offline read-only snapshot storage backed strictly by IndexedDB
// (sw.js NEVER caches /api/* responses in CacheStorage).

const DB_NAME = "ediary-offline-v1";
const STORE_NAME = "snapshots";
const SNAP_KEY = "latest";

export interface OfflineSnapshot {
  savedAt: string;
  summary: unknown;
  grades: unknown[];
  remarks: unknown[];
  finalGrades: unknown[];
  periods: unknown[];
  periodMode: string;
  homeworks: unknown[];
  lessons: unknown[];
  activities: unknown[];
}

function openDB(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    if (typeof indexedDB === "undefined") {
      reject(new Error("IndexedDB unavailable"));
      return;
    }
    const req = indexedDB.open(DB_NAME, 1);
    req.onupgradeneeded = () => {
      const db = req.result;
      if (!db.objectStoreNames.contains(STORE_NAME)) {
        db.createObjectStore(STORE_NAME);
      }
    };
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error ?? new Error("IndexedDB open failed"));
  });
}

export async function saveOfflineSnapshot(snap: OfflineSnapshot): Promise<void> {
  try {
    const db = await openDB();
    await new Promise<void>((resolve, reject) => {
      const tx = db.transaction(STORE_NAME, "readwrite");
      tx.objectStore(STORE_NAME).put(snap, SNAP_KEY);
      tx.oncomplete = () => resolve();
      tx.onerror = () => reject(tx.error ?? new Error("IndexedDB write failed"));
    });
    db.close();
  } catch {
    // Best-effort offline cache; never interrupt live UX.
  }
}

export async function loadOfflineSnapshot(): Promise<OfflineSnapshot | null> {
  try {
    const db = await openDB();
    const res = await new Promise<OfflineSnapshot | null>((resolve, reject) => {
      const tx = db.transaction(STORE_NAME, "readonly");
      const req = tx.objectStore(STORE_NAME).get(SNAP_KEY);
      req.onsuccess = () => resolve((req.result as OfflineSnapshot | undefined) ?? null);
      req.onerror = () => reject(req.error ?? new Error("IndexedDB read failed"));
    });
    db.close();
    return res;
  } catch {
    return null;
  }
}

export function formatSnapshotTimestamp(iso: string, lang: "ru" | "en"): string {
  const dt = new Date(iso);
  if (Number.isNaN(dt.getTime())) return iso;
  const now = new Date();
  const sameDay =
    dt.getFullYear() === now.getFullYear() &&
    dt.getMonth() === now.getMonth() &&
    dt.getDate() === now.getDate();
  const hm = dt.toLocaleTimeString(lang === "ru" ? "ru-RU" : "en-US", {
    hour: "2-digit",
    minute: "2-digit",
  });
  if (sameDay) {
    return lang === "ru" ? `сегодня в ${hm}` : `today at ${hm}`;
  }
  const d = dt.toLocaleDateString(lang === "ru" ? "ru-RU" : "en-US", {
    day: "2-digit",
    month: "2-digit",
  });
  return `${d} ${hm}`;
}
