// Offline-first PWA data layer backed strictly by IndexedDB.
// sw.js NEVER caches /api/* responses in CacheStorage.

const DB_NAME = "ediary-offline-v2";
const DB_VERSION = 2;
const SNAP_STORE = "snapshots";
const OUTBOX_STORE = "outbox";
const BLOB_STORE = "pending_attachments";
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

export type OutboxKind =
  | "toggle_hw"
  | "create_hw"
  | "add_subtask"
  | "update_hw_notes"
  | "add_grade";

export interface OutboxEntry {
  client_id: string;
  kind: OutboxKind;
  payload: Record<string, unknown>;
  ts: string;
  attempts?: number;
  lastError?: string;
}

export interface PendingAttachment {
  id: string;
  hw_id: number;
  name: string;
  mime_type: string;
  blob: Blob;
  run_ocr?: boolean;
  ts: string;
}

function openDB(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    if (typeof indexedDB === "undefined") {
      reject(new Error("IndexedDB unavailable"));
      return;
    }
    const req = indexedDB.open(DB_NAME, DB_VERSION);
    req.onupgradeneeded = () => {
      const db = req.result;
      if (!db.objectStoreNames.contains(SNAP_STORE)) {
        db.createObjectStore(SNAP_STORE);
      }
      if (!db.objectStoreNames.contains(OUTBOX_STORE)) {
        db.createObjectStore(OUTBOX_STORE, { keyPath: "client_id" });
      }
      if (!db.objectStoreNames.contains(BLOB_STORE)) {
        db.createObjectStore(BLOB_STORE, { keyPath: "id" });
      }
    };
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error ?? new Error("IndexedDB open failed"));
  });
}

function makeClientID(): string {
  if (typeof crypto !== "undefined" && typeof crypto.randomUUID === "function") {
    return crypto.randomUUID();
  }
  return `op-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
}

export async function saveOfflineSnapshot(snap: OfflineSnapshot): Promise<void> {
  try {
    const db = await openDB();
    await new Promise<void>((resolve, reject) => {
      const tx = db.transaction(SNAP_STORE, "readwrite");
      tx.objectStore(SNAP_STORE).put(snap, SNAP_KEY);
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
      const tx = db.transaction(SNAP_STORE, "readonly");
      const req = tx.objectStore(SNAP_STORE).get(SNAP_KEY);
      req.onsuccess = () => resolve((req.result as OfflineSnapshot | undefined) ?? null);
      req.onerror = () => reject(req.error ?? new Error("IndexedDB read failed"));
    });
    db.close();
    return res;
  } catch {
    return null;
  }
}

export async function enqueueOutboxOp(
  kind: OutboxKind,
  payload: Record<string, unknown>,
): Promise<OutboxEntry> {
  const entry: OutboxEntry = {
    client_id: makeClientID(),
    kind,
    payload,
    ts: new Date().toISOString(),
    attempts: 0,
  };
  const db = await openDB();
  await new Promise<void>((resolve, reject) => {
    const tx = db.transaction(OUTBOX_STORE, "readwrite");
    tx.objectStore(OUTBOX_STORE).put(entry);
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error ?? new Error("Outbox enqueue failed"));
  });
  db.close();
  return entry;
}

export async function listOutboxOps(): Promise<OutboxEntry[]> {
  try {
    const db = await openDB();
    const res = await new Promise<OutboxEntry[]>((resolve, reject) => {
      const tx = db.transaction(OUTBOX_STORE, "readonly");
      const req = tx.objectStore(OUTBOX_STORE).getAll();
      req.onsuccess = () => {
        const rows = ((req.result as OutboxEntry[] | undefined) ?? []).sort((a, b) =>
          a.ts.localeCompare(b.ts),
        );
        resolve(rows);
      };
      req.onerror = () => reject(req.error ?? new Error("Outbox read failed"));
    });
    db.close();
    return res;
  } catch {
    return [];
  }
}

async function removeOutboxOps(ids: string[]): Promise<void> {
  if (ids.length === 0) return;
  const db = await openDB();
  await new Promise<void>((resolve, reject) => {
    const tx = db.transaction(OUTBOX_STORE, "readwrite");
    const store = tx.objectStore(OUTBOX_STORE);
    for (const id of ids) store.delete(id);
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error ?? new Error("Outbox delete failed"));
  });
  db.close();
}

/**
 * Compresses large camera photos client-side before storing in IndexedDB offline queue.
 */
export async function compressImageBlob(file: File, maxDim = 1600, quality = 0.82): Promise<Blob> {
  if (!file.type.startsWith("image/") || file.size < 350 * 1024) return file;
  try {
    const bmp = await createImageBitmap(file);
    let { width, height } = bmp;
    if (Math.max(width, height) > maxDim) {
      const scale = maxDim / Math.max(width, height);
      width = Math.round(width * scale);
      height = Math.round(height * scale);
    }
    const canvas = document.createElement("canvas");
    canvas.width = width;
    canvas.height = height;
    const ctx = canvas.getContext("2d");
    if (!ctx) {
      bmp.close();
      return file;
    }
    ctx.drawImage(bmp, 0, 0, width, height);
    bmp.close();
    const out = await new Promise<Blob | null>((res) => canvas.toBlob(res, "image/jpeg", quality));
    return out ?? file;
  } catch {
    return file;
  }
}

export async function enqueueOfflineAttachment(
  hwId: number,
  file: File,
  runOCR = true,
): Promise<PendingAttachment> {
  const blob = await compressImageBlob(file);
  const item: PendingAttachment = {
    id: makeClientID(),
    hw_id: hwId,
    name: file.name || `board-${Date.now()}.jpg`,
    mime_type: blob.type || file.type || "image/jpeg",
    blob,
    run_ocr: runOCR,
    ts: new Date().toISOString(),
  };
  const db = await openDB();
  await new Promise<void>((resolve, reject) => {
    const tx = db.transaction(BLOB_STORE, "readwrite");
    tx.objectStore(BLOB_STORE).put(item);
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error ?? new Error("Attachment enqueue failed"));
  });
  db.close();
  return item;
}

export async function listPendingAttachments(): Promise<PendingAttachment[]> {
  try {
    const db = await openDB();
    const res = await new Promise<PendingAttachment[]>((resolve, reject) => {
      const tx = db.transaction(BLOB_STORE, "readonly");
      const req = tx.objectStore(BLOB_STORE).getAll();
      req.onsuccess = () => resolve((req.result as PendingAttachment[] | undefined) ?? []);
      req.onerror = () => reject(req.error ?? new Error("Pending attachments read failed"));
    });
    db.close();
    return res;
  } catch {
    return [];
  }
}

async function removePendingAttachment(id: string): Promise<void> {
  const db = await openDB();
  await new Promise<void>((resolve, reject) => {
    const tx = db.transaction(BLOB_STORE, "readwrite");
    tx.objectStore(BLOB_STORE).delete(id);
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error ?? new Error("Pending attachment delete failed"));
  });
  db.close();
}

function blobToBase64(blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => {
      const s = typeof reader.result === "string" ? reader.result : "";
      resolve(s.includes(",") ? s.split(",")[1] : s);
    };
    reader.onerror = () => reject(new Error("blob read failed"));
    reader.readAsDataURL(blob);
  });
}

export interface FlushResult {
  applied: number;
  conflicts: number;
  remaining: number;
  attachmentsSynced: number;
}

/**
 * Flushes all queued offline operations and pending photo attachments to the server.
 * Leaves items in IndexedDB if still unreachable.
 */
export async function flushOutbox(): Promise<FlushResult> {
  const ops = await listOutboxOps();
  const atts = await listPendingAttachments();
  let applied = 0;
  let conflicts = 0;
  let attachmentsSynced = 0;

  if (ops.length > 0) {
    const res = await fetch("/api/v1/outbox/batch", {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ ops }),
    });
    if (!res.ok) {
      throw new Error(`HTTP ${res.status}`);
    }
    const data = (await res.json()) as {
      results?: Array<{ client_id: string; status: string }>;
    };
    const doneIds: string[] = [];
    for (const r of data.results ?? []) {
      if (r.status === "applied" || r.status === "duplicate") {
        applied++;
        doneIds.push(r.client_id);
      } else if (r.status === "conflict") {
        conflicts++;
        doneIds.push(r.client_id);
      }
    }
    await removeOutboxOps(doneIds);
  }

  for (const att of atts) {
    const b64 = await blobToBase64(att.blob);
    const up = await fetch(`/api/v1/homeworks/${att.hw_id}/attachments`, {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        name: att.name,
        mime_type: att.mime_type,
        data_b64: b64,
      }),
    });
    if (up.ok) {
      const created = (await up.json()) as { id?: number };
      if (att.run_ocr && created?.id) {
        // Trigger deferred OCR on synced attachment best-effort.
        void fetch("/api/v1/ocr/recognize", {
          method: "POST",
          credentials: "same-origin",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ attachment_id: created.id }),
        }).catch(() => {});
      }
      await removePendingAttachment(att.id);
      attachmentsSynced++;
    }
  }

  const remaining = (await listOutboxOps()).length + (await listPendingAttachments()).length;
  return { applied, conflicts, remaining, attachmentsSynced };
}

export async function getOutboxPendingCount(): Promise<number> {
  const [ops, atts] = await Promise.all([listOutboxOps(), listPendingAttachments()]);
  return ops.length + atts.length;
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
