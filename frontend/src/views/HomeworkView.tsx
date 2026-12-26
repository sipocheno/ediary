import { useEffect, useMemo, useState, type ClipboardEvent, type DragEvent, type ReactNode } from "react";
import {
  CalendarPlus,
  Camera,
  Check,
  CheckSquare,
  ExternalLink,
  ListChecks,
  Loader2,
  Paperclip,
  Plus,
  ScanText,
  Trash2,
  Upload,
  X,
} from "lucide-react";
import { api } from "../api/client";
import { hasNativeOfflineOCR, runNativeOfflineOCR } from "../utils/platform";
import type { Catalog, Lang } from "../i18n/catalog";
import { groupHomeworks } from "../utils/grades";
import { EmptyState, Modal } from "../components/Modal";
import {
  assessmentShortLabel,
  OCRPreviewModal,
  type HomeworkParseResult,
  type OCRRecognizeResponse,
  type OCRStatus,
} from "../components/OCRPreviewModal";

export interface HomeworkItem {
  id: number;
  subject: string;
  task: string;
  due_date: string;
  done: boolean;
  priority?: boolean;
  link?: string;
  notes?: string;
  dismissed_assessment?: boolean;
  subtasks?: Array<{ id: number; title: string; done: boolean; est_minutes?: number }>;
}

export interface HWAttachmentItem {
  id: number;
  hw_id: number;
  name: string;
  mime_type: string;
  size_bytes: number;
  source?: string;
}

interface PendingUpload {
  file: File;
  previewUrl?: string;
}

interface OCRModalState {
  open: boolean;
  hwId?: number;
  subject: string;
  dueDate: string;
  text: string;
  engine: string;
  parsed?: HomeworkParseResult;
  fromForm?: boolean;
  startEmpty?: boolean;
}

const MAX_FILE_BYTES = 15 * 1024 * 1024;
const MAX_IMAGE_DIM = 2048;

async function compressImageIfNeeded(file: File): Promise<File> {
  if (!file.type.startsWith("image/") || file.type === "image/gif" || file.type === "image/svg+xml") {
    return file;
  }
  if (file.size < 450 * 1024) {
    return file;
  }
  try {
    const imgUrl = URL.createObjectURL(file);
    try {
      const img = await new Promise<HTMLImageElement>((resolve, reject) => {
        const el = new Image();
        el.onload = () => resolve(el);
        el.onerror = () => reject(new Error("decode failed"));
        el.src = imgUrl;
      });
      const longest = Math.max(img.naturalWidth, img.naturalHeight);
      if (longest === 0) return file;
      const scale = longest > MAX_IMAGE_DIM ? MAX_IMAGE_DIM / longest : 1;
      const w = Math.max(1, Math.round(img.naturalWidth * scale));
      const h = Math.max(1, Math.round(img.naturalHeight * scale));
      const canvas = document.createElement("canvas");
      canvas.width = w;
      canvas.height = h;
      const ctx = canvas.getContext("2d");
      if (!ctx) return file;
      ctx.drawImage(img, 0, 0, w, h);
      const blob = await new Promise<Blob | null>((resolve) =>
        canvas.toBlob((b) => resolve(b), "image/jpeg", 0.82),
      );
      if (!blob || blob.size >= file.size) return file;
      const outName = file.name.replace(/\.[^.]+$/, "") + ".jpg";
      return new File([blob], outName, { type: "image/jpeg" });
    } finally {
      URL.revokeObjectURL(imgUrl);
    }
  } catch {
    return file;
  }
}

function toLocalISO(d: Date): string {
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, "0");
  const day = String(d.getDate()).padStart(2, "0");
  return `${y}-${m}-${day}`;
}

function readFileBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => {
      const result = typeof reader.result === "string" ? reader.result : "";
      resolve(result.includes(",") ? result.split(",")[1] : result);
    };
    reader.onerror = () => reject(new Error("read failed"));
    reader.readAsDataURL(file);
  });
}

function extractClipboardFiles(e: ClipboardEvent | globalThis.ClipboardEvent): File[] {
  const cd = e.clipboardData;
  if (!cd) return [];
  const files: File[] = [];
  if (cd.files && cd.files.length > 0) {
    for (let i = 0; i < cd.files.length; i++) {
      files.push(cd.files[i]);
    }
    return files;
  }
  if (cd.items) {
    for (let i = 0; i < cd.items.length; i++) {
      const item = cd.items[i];
      if (item.kind === "file") {
        const f = item.getAsFile();
        if (f) {
          const name = f.name && f.name !== "image.png"
            ? f.name
            : `paste-${Date.now()}-${i}.${(f.type.split("/")[1] || "png").replace(/[^a-z0-9]/gi, "")}`;
          files.push(new File([f], name, { type: f.type || "image/png" }));
        }
      }
    }
  }
  return files;
}

export function HomeworkView({
  tr,
  lang,
  items,
  parsedMap = {},
  onReload,
  onToggleHW,
  onUndo,
  onToast,
}: {
  tr: Catalog;
  lang: Lang;
  items: HomeworkItem[];
  parsedMap?: Record<string, HomeworkParseResult>;
  onReload: () => void;
  onToggleHW: (id: number) => void;
  onUndo?: () => void;
  onToast: (msg: string, tone?: "default" | "ok" | "error", undoAction?: () => void) => void;
}) {
  const [addOpen, setAddOpen] = useState(false);
  const [subject, setSubject] = useState("");
  const [task, setTask] = useState("");
  const [dueDate, setDueDate] = useState(() => {
    const d = new Date();
    d.setDate(d.getDate() + 1);
    return toLocalISO(d);
  });
  const [pendingFiles, setPendingFiles] = useState<PendingUpload[]>([]);
  const [addDragActive, setAddDragActive] = useState(false);
  const [formParsed, setFormParsed] = useState<HomeworkParseResult | null>(null);
  const [formSelectedSubtasks, setFormSelectedSubtasks] = useState<boolean[]>([]);
  const [formAddExam, setFormAddExam] = useState(false);
  const [formParsing, setFormParsing] = useState(false);

  const [notesModal, setNotesModal] = useState<{ id: number; subject: string; notes: string } | null>(null);
  const [attModal, setAttModal] = useState<{ id: number; subject: string; dueDate: string } | null>(null);
  const [attachments, setAttachments] = useState<HWAttachmentItem[]>([]);
  const [previewAtt, setPreviewAtt] = useState<HWAttachmentItem | null>(null);
  const [attDragActive, setAttDragActive] = useState(false);
  const [cardDragId, setCardDragId] = useState<number | null>(null);

  const [splitModal, setSplitModal] = useState<{
    hw: HomeworkItem;
    parsed: HomeworkParseResult;
    selected: boolean[];
  } | null>(null);

  const [ocrStatus, setOcrStatus] = useState<OCRStatus>({ available: false });
  const [ocrBusyKey, setOcrBusyKey] = useState<string | null>(null);
  const [ocrModal, setOcrModal] = useState<OCRModalState>({
    open: false,
    subject: "",
    dueDate: "",
    text: "",
    engine: "",
  });

  useEffect(() => {
    api<OCRStatus>("/api/v1/ocr/status")
      .then((st) => setOcrStatus(st.available || hasNativeOfflineOCR() ? { ...st, available: true } : st))
      .catch(() => setOcrStatus({ available: hasNativeOfflineOCR() }));
  }, []);

  useEffect(() => {
    return () => {
      for (const pf of pendingFiles) {
        if (pf.previewUrl) URL.revokeObjectURL(pf.previewUrl);
      }
    };
  }, [pendingFiles]);

  const openAttachments = async (id: number, subjectName: string, due = "") => {
    setAttModal({ id, subject: subjectName, dueDate: due });
    try {
      const res = await api<{ items: HWAttachmentItem[] }>(`/api/v1/homeworks/${id}/attachments`);
      setAttachments(res.items ?? []);
    } catch {
      setAttachments([]);
    }
  };

  const uploadAttachmentTo = async (hwId: number, rawFile: File) => {
    const file = await compressImageIfNeeded(rawFile);
    if (file.size > MAX_FILE_BYTES) {
      onToast(tr.homework.fileTooLarge, "error");
      return false;
    }
    try {
      const b64 = await readFileBase64(file);
      const queueDeferredOCR = file.type.startsWith("image/") && !ocrStatus.available;
      await api(`/api/v1/homeworks/${hwId}/attachments`, {
        method: "POST",
        body: JSON.stringify({
          name: file.name || `file-${Date.now()}`,
          mime_type: file.type || "application/octet-stream",
          data_b64: b64,
          source_kind: queueDeferredOCR ? "deferred-ocr" : "user",
        }),
      });
      return true;
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
      return false;
    }
  };

  const uploadManyTo = async (hwId: number, subjectName: string, files: File[], openAfter = false, due = "") => {
    if (files.length === 0) return;
    let okCount = 0;
    for (const f of files) {
      if (await uploadAttachmentTo(hwId, f)) okCount++;
    }
    if (okCount > 0) {
      onToast(`${tr.homework.attachments}: +${okCount}`, "ok");
      if (openAfter || attModal?.id === hwId) {
        await openAttachments(hwId, subjectName, due);
      }
    }
  };

  const scanAttachmentOCR = async (att: HWAttachmentItem, hwId: number, subjectName: string, due: string) => {
    const key = `att-${att.id}`;
    if (ocrBusyKey) return;
    setOcrBusyKey(key);
    try {
      if (hasNativeOfflineOCR()) {
        const blobRes = await fetch(`/api/v1/attachments/${att.id}`, { credentials: "same-origin" });
        const blob = await blobRes.blob();
        const b64 = await readFileBase64(new File([blob], att.name || "img.jpg", { type: blob.type || att.mime_type }));
        const native = await runNativeOfflineOCR(b64);
        const parsed = await api<HomeworkParseResult>("/api/v1/homeworks/parse", {
          method: "POST",
          body: JSON.stringify({ text: native.text, subject: subjectName, due_date: due }),
        }).catch(() => undefined);
        setOcrModal({
          open: true,
          hwId,
          subject: subjectName,
          dueDate: due,
          text: native.text,
          engine: native.engine,
          parsed,
          fromForm: false,
        });
        return;
      }
      const res = await api<OCRRecognizeResponse>("/api/v1/ocr/recognize", {
        method: "POST",
        body: JSON.stringify({
          attachment_id: att.id,
          subject: subjectName,
          due_date: due,
        }),
      });
      setOcrModal({
        open: true,
        hwId,
        subject: subjectName,
        dueDate: due,
        text: res.text ?? "",
        engine: res.engine || ocrStatus.engine || "Local OCR",
        parsed: res.parsed,
        fromForm: false,
      });
    } catch (err) {
      onToast(
        err instanceof Error ? err.message : ocrStatus.hint || tr.homework.ocrUnavailable,
        "error",
      );
    } finally {
      setOcrBusyKey(null);
    }
  };

  const scanPendingFileOCR = async (pf: PendingUpload, idx: number) => {
    const key = `pending-${idx}`;
    if (ocrBusyKey) return;
    setOcrBusyKey(key);
    try {
      if (hasNativeOfflineOCR()) {
        const b64 = await readFileBase64(pf.file);
        const native = await runNativeOfflineOCR(b64);
        const parsed = await api<HomeworkParseResult>("/api/v1/homeworks/parse", {
          method: "POST",
          body: JSON.stringify({ text: native.text, subject: subject.trim(), due_date: dueDate.trim() }),
        }).catch(() => undefined);
        setOcrModal({
          open: true,
          subject: subject.trim(),
          dueDate: dueDate.trim(),
          text: native.text,
          engine: native.engine,
          parsed,
          fromForm: true,
        });
        return;
      }
      const fd = new FormData();
      fd.append("image", pf.file, pf.file.name || "image.png");
      if (subject.trim()) fd.append("subject", subject.trim());
      if (dueDate.trim()) fd.append("due_date", dueDate.trim());
      const res = await fetch("/api/v1/ocr/recognize", {
        method: "POST",
        credentials: "same-origin",
        body: fd,
      });
      const data = (await res.json()) as OCRRecognizeResponse & { error?: string };
      if (!res.ok) {
        onToast(data.error || ocrStatus.hint || tr.homework.ocrUnavailable, "error");
        return;
      }
      setOcrModal({
        open: true,
        subject: subject.trim(),
        dueDate: dueDate.trim(),
        text: data.text ?? "",
        engine: data.engine || ocrStatus.engine || "Local OCR",
        parsed: data.parsed,
        fromForm: true,
      });
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.homework.ocrUnavailable, "error");
    } finally {
      setOcrBusyKey(null);
    }
  };

  const parseFormTask = async () => {
    const q = task.trim();
    if (!q || formParsing) return;
    setFormParsing(true);
    try {
      const res = await api<HomeworkParseResult>("/api/v1/homeworks/parse", {
        method: "POST",
        body: JSON.stringify({
          text: q,
          subject: subject.trim(),
          due_date: dueDate.trim(),
        }),
      });
      setFormParsed(res);
      setFormSelectedSubtasks((res.suggested_subtasks ?? []).map(() => true));
      setFormAddExam(Boolean(res.detected_assessment));
      if ((!res.suggested_subtasks || res.suggested_subtasks.length === 0) && !res.detected_assessment) {
        onToast(tr.homework.noSubtasksFound, "default");
      }
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    } finally {
      setFormParsing(false);
    }
  };

  const queuePendingFiles = (files: File[]) => {
    const valid: PendingUpload[] = [];
    for (const file of files) {
      if (file.size > MAX_FILE_BYTES) {
        onToast(tr.homework.fileTooLarge, "error");
        continue;
      }
      valid.push({
        file,
        previewUrl: file.type.startsWith("image/") ? URL.createObjectURL(file) : undefined,
      });
    }
    if (valid.length > 0) {
      setPendingFiles((prev) => [...prev, ...valid]);
    }
  };

  const removePending = (idx: number) => {
    setPendingFiles((prev) => {
      const copy = [...prev];
      const [removed] = copy.splice(idx, 1);
      if (removed?.previewUrl) URL.revokeObjectURL(removed.previewUrl);
      return copy;
    });
  };

  const clearPending = () => {
    setPendingFiles((prev) => {
      for (const pf of prev) {
        if (pf.previewUrl) URL.revokeObjectURL(pf.previewUrl);
      }
      return [];
    });
  };

  // Allow global Cmd/Ctrl+V paste while either the Add modal or Attachments modal is open.
  useEffect(() => {
    if (!addOpen && !attModal) return;
    const onPaste = (e: globalThis.ClipboardEvent) => {
      const files = extractClipboardFiles(e);
      if (files.length === 0) return;
      e.preventDefault();
      if (attModal) {
        void uploadManyTo(attModal.id, attModal.subject, files, true, attModal.dueDate);
      } else if (addOpen) {
        queuePendingFiles(files);
      }
    };
    window.addEventListener("paste", onPaste);
    return () => window.removeEventListener("paste", onPaste);
  });

  const groups = useMemo(() => {
    const today = new Date();
    const tomorrow = new Date(today);
    tomorrow.setDate(tomorrow.getDate() + 1);
    return groupHomeworks(items, toLocalISO(today), toLocalISO(tomorrow));
  }, [items]);

  const submitHW = async () => {
    if (!subject.trim() || !task.trim()) return;
    try {
      const created = await api<{ id?: number }>("/api/v1/homeworks", {
        method: "POST",
        body: JSON.stringify({
          subject: subject.trim(),
          task: task.trim(),
          due_date: dueDate,
        }),
      });
      if (created?.id) {
        for (const pf of pendingFiles) {
          await uploadAttachmentTo(created.id, pf.file);
        }
        const chosenSubtasks = (formParsed?.suggested_subtasks ?? []).filter(
          (_, idx) => formSelectedSubtasks[idx],
        );
        if (chosenSubtasks.length > 0) {
          await api(`/api/v1/homeworks/${created.id}/apply-subtasks`, {
            method: "POST",
            body: JSON.stringify({
              subtasks: chosenSubtasks,
              est_minutes: formParsed?.suggested_est_minutes,
            }),
          });
        }
        if (formAddExam && formParsed?.detected_assessment) {
          await api(`/api/v1/homeworks/${created.id}/create-exam`, {
            method: "POST",
            body: JSON.stringify({
              kind: formParsed.detected_assessment.kind,
              date: dueDate,
            }),
          });
        }
      }
      setAddOpen(false);
      setSubject("");
      setTask("");
      setFormParsed(null);
      setFormSelectedSubtasks([]);
      setFormAddExam(false);
      clearPending();
      onReload();
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    }
  };

  const applySplitSubtasks = async () => {
    if (!splitModal) return;
    const chosen = (splitModal.parsed.suggested_subtasks ?? []).filter(
      (_, idx) => splitModal.selected[idx],
    );
    if (chosen.length === 0) return;
    try {
      await api(`/api/v1/homeworks/${splitModal.hw.id}/apply-subtasks`, {
        method: "POST",
        body: JSON.stringify({
          subtasks: chosen,
          est_minutes: splitModal.parsed.suggested_est_minutes,
        }),
      });
      setSplitModal(null);
      onReload();
      onToast(tr.homework.subtasksAdded, "ok", onUndo);
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    }
  };

  const createExamFromHW = async (hw: HomeworkItem, parsed: HomeworkParseResult) => {
    if (!parsed.detected_assessment) return;
    try {
      const res = await api<{ created: boolean; duplicate: boolean }>(
        `/api/v1/homeworks/${hw.id}/create-exam`,
        {
          method: "POST",
          body: JSON.stringify({
            kind: parsed.detected_assessment.kind,
            date: hw.due_date,
          }),
        },
      );
      onReload();
      if (res.duplicate) {
        onToast(tr.homework.examExists, "default");
      } else {
        onToast(tr.homework.examAdded, "ok", onUndo);
      }
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    }
  };

  const dismissAssessmentHint = async (hw: HomeworkItem) => {
    try {
      await api(`/api/v1/homeworks/${hw.id}/dismiss-assessment`, {
        method: "POST",
        body: JSON.stringify({ dismissed: true }),
      });
      onReload();
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    }
  };

  const markAllOverdueDone = async () => {
    const ids = groups.overdue.map((hw) => hw.id);
    if (ids.length === 0) return;
    try {
      await api("/api/v1/homeworks/complete-batch", {
        method: "POST",
        body: JSON.stringify({ ids }),
      });
      onReload();
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    }
  };

  const handleCardDrop = (e: DragEvent<HTMLDivElement>, hw: HomeworkItem) => {
    e.preventDefault();
    e.stopPropagation();
    setCardDragId(null);
    const files = Array.from(e.dataTransfer.files ?? []);
    if (files.length > 0) {
      void uploadManyTo(hw.id, hw.subject, files, true, hw.due_date);
    }
  };

  const toggleSubtask = async (hwId: number, subId: number) => {
    try {
      await api(`/api/v1/homeworks/${hwId}/subtasks/${subId}/toggle`, {
        method: "POST",
      });
      onReload();
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    }
  };

  const deleteSubtask = async (hwId: number, subId: number) => {
    try {
      await api(`/api/v1/homeworks/${hwId}/subtasks/${subId}`, {
        method: "DELETE",
      });
      onReload();
      onToast(tr.homework.subtaskDoneToast, "ok", onUndo);
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    }
  };

  const openOCRDropModal = (opts: { hwId?: number; subject?: string; dueDate?: string; fromForm?: boolean }) => {
    setOcrModal({
      open: true,
      hwId: opts.hwId,
      subject: opts.subject ?? "",
      dueDate: opts.dueDate ?? dueDate,
      text: "",
      engine: ocrStatus.engine || "Local OCR",
      parsed: undefined,
      fromForm: opts.fromForm,
      startEmpty: true,
    });
  };

  const renderGroup = (
    title: string,
    list: HomeworkItem[],
    accent?: string,
    hint?: string,
    headerAction?: ReactNode,
  ) => {
    if (list.length === 0) return null;
    return (
      <section className="space-y-2">
        <div className="flex flex-wrap items-end justify-between gap-2">
          <div>
            <h2
              className="text-xs font-semibold tracking-wide uppercase"
              style={{ color: accent ?? "var(--muted)" }}
            >
              {title} ({list.length})
            </h2>
            {hint && <p className="mt-0.5 text-xs text-[var(--muted)]">{hint}</p>}
          </div>
          {headerAction}
        </div>
        <div className="card divide-y divide-[var(--border)]">
          {list.map((hw) => {
            const isDraggingOver = cardDragId === hw.id;
            const parsed = parsedMap[String(hw.id)];
            const suggestedSubs = parsed?.suggested_subtasks ?? [];
            const showSplitChip =
              !hw.done && (!hw.subtasks || hw.subtasks.length === 0) && suggestedSubs.length >= 2;
            const showAssessmentBadge =
              !hw.done &&
              Boolean(parsed?.detected_assessment) &&
              !hw.dismissed_assessment &&
              !parsed?.assessment_exists;

            return (
              <div
                key={hw.id}
                data-hw-card={hw.id}
                onTouchStart={(e) => {
                  const t = e.touches[0];
                  if (t) {
                    e.currentTarget.dataset.sx = String(t.clientX);
                    e.currentTarget.dataset.sy = String(t.clientY);
                  }
                }}
                onTouchEnd={(e) => {
                  const sx = Number(e.currentTarget.dataset.sx ?? "");
                  const sy = Number(e.currentTarget.dataset.sy ?? "");
                  const t = e.changedTouches[0];
                  if (!t || !Number.isFinite(sx) || !Number.isFinite(sy)) return;
                  const dx = t.clientX - sx;
                  const dy = t.clientY - sy;
                  if (Math.abs(dx) < 85 || Math.abs(dy) > Math.abs(dx) * 0.6) return;
                  if (dx > 0) {
                    onToggleHW(hw.id);
                  } else {
                    void api(`/api/v1/homeworks/${hw.id}`, { method: "DELETE" })
                      .then(() => {
                        onReload();
                        onToast(lang === "ru" ? "Задание удалено" : "Homework deleted", "default", onUndo);
                      })
                      .catch(() => {});
                  }
                }}
                onDragOver={(e) => {
                  e.preventDefault();
                  if (cardDragId !== hw.id) setCardDragId(hw.id);
                }}
                onDragLeave={() => {
                  if (cardDragId === hw.id) setCardDragId(null);
                }}
                onDrop={(e) => handleCardDrop(e, hw)}
                className={`flex items-start gap-3 p-4 transition-colors ${
                  isDraggingOver ? "bg-[var(--accent-soft)]/60 ring-2 ring-inset ring-[var(--accent)]" : ""
                }`}
              >
                <button
                  type="button"
                  onClick={() => onToggleHW(hw.id)}
                  className="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-md border border-[var(--border)] transition-colors hover:border-[var(--accent)]"
                  style={
                    hw.done
                      ? { background: "var(--ok)", borderColor: "var(--ok)", color: "#fff" }
                      : undefined
                  }
                >
                  {hw.done && <Check className="h-3.5 w-3.5" />}
                </button>
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <span className="text-xs font-medium text-[var(--muted)]">{hw.subject}</span>
                    <span className="text-xs text-[var(--muted)] tabular-nums">{hw.due_date}</span>
                  </div>
                  <div className={`mt-0.5 text-sm selectable ${hw.done ? "line-through opacity-55" : ""}`}>
                    {hw.task}
                  </div>
                  {hw.subtasks && hw.subtasks.length > 0 && (() => {
                    const doneCount = hw.subtasks.filter((s) => s.done).length;
                    const totalCount = hw.subtasks.length;
                    const pct = Math.round((doneCount / totalCount) * 100);
                    return (
                      <div className="mt-2.5 space-y-1.5 rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/35 p-2.5">
                        <div className="flex items-center justify-between gap-2 text-[11px] text-[var(--muted)]">
                          <span className="font-medium text-[var(--text)]">{tr.homework.subtasks}</span>
                          <span className="tabular-nums">
                            {doneCount}/{totalCount}
                          </span>
                        </div>
                        <div className="h-1 w-full overflow-hidden rounded-full bg-[var(--border)]/70">
                          <div
                            className="h-full rounded-full transition-all"
                            style={{ width: `${pct}%`, background: doneCount === totalCount ? "var(--ok)" : "var(--accent)" }}
                          />
                        </div>
                        <ul className="space-y-1 pt-0.5">
                          {hw.subtasks.map((st) => (
                            <li key={st.id} className="group flex items-start gap-2">
                              <button
                                type="button"
                                role="checkbox"
                                aria-checked={st.done}
                                data-testid={`hw-subtask-toggle-${hw.id}-${st.id}`}
                                onClick={() => void toggleSubtask(hw.id, st.id)}
                                className="mt-0.5 flex h-4 w-4 shrink-0 items-center justify-center rounded border border-[var(--border)] bg-[var(--surface)] transition-colors hover:border-[var(--accent)]"
                                style={
                                  st.done
                                    ? { background: "var(--ok)", borderColor: "var(--ok)", color: "#fff" }
                                    : undefined
                                }
                              >
                                {st.done && <Check className="h-3 w-3" />}
                              </button>
                              <button
                                type="button"
                                onClick={() => void toggleSubtask(hw.id, st.id)}
                                className={`flex-1 text-left text-xs transition-opacity ${
                                  st.done ? "text-[var(--muted)] line-through opacity-65" : "text-[var(--text)]"
                                }`}
                              >
                                {st.title}
                              </button>
                              {st.est_minutes ? (
                                <span className="shrink-0 text-[10px] text-[var(--muted)] tabular-nums">
                                  {st.est_minutes} {tr.homework.minShort}
                                </span>
                              ) : null}
                              <button
                                type="button"
                                title={tr.homework.deleteSubtask}
                                aria-label={tr.homework.deleteSubtask}
                                onClick={() => void deleteSubtask(hw.id, st.id)}
                                className="shrink-0 text-[var(--muted)] opacity-0 transition-opacity hover:text-[var(--danger)] group-hover:opacity-100 focus:opacity-100"
                              >
                                <X className="h-3 w-3" />
                              </button>
                            </li>
                          ))}
                        </ul>
                      </div>
                    );
                  })()}
                  {(showSplitChip || showAssessmentBadge) && (
                    <div className="mt-2 flex flex-wrap items-center gap-2">
                      {showSplitChip && (
                        <button
                          type="button"
                          data-testid={`hw-split-chip-${hw.id}`}
                          className="inline-flex items-center gap-1.5 rounded-full border border-[var(--border)] bg-[var(--surface-2)]/70 px-2.5 py-1 text-[11px] font-medium text-[var(--text)] transition-colors hover:border-[var(--accent)] hover:text-[var(--accent)]"
                          onClick={() =>
                            setSplitModal({
                              hw,
                              parsed,
                              selected: suggestedSubs.map(() => true),
                            })
                          }
                        >
                          <ListChecks className="h-3 w-3 text-[var(--accent)]" />
                          {tr.homework.splitChip.replace("{n}", String(suggestedSubs.length))}
                        </button>
                      )}
                      {showAssessmentBadge && parsed.detected_assessment && (
                        <div className="inline-flex items-center overflow-hidden rounded-full border border-[var(--warn)]/50 bg-[var(--warn-soft)] text-[11px] font-medium text-[var(--text)]">
                          <button
                            type="button"
                            data-testid={`hw-assessment-badge-${hw.id}`}
                            className="inline-flex items-center gap-1.5 px-2.5 py-1 transition-colors hover:brightness-105"
                            onClick={() => void createExamFromHW(hw, parsed)}
                          >
                            <CalendarPlus className="h-3 w-3 text-[var(--warn)]" />
                            {tr.homework.assessmentBadge.replace(
                              "{kind}",
                              assessmentShortLabel(parsed.detected_assessment.kind, lang),
                            )}
                          </button>
                          <button
                            type="button"
                            data-testid={`hw-assessment-dismiss-${hw.id}`}
                            className="border-l border-[var(--warn)]/40 px-1.5 py-1 opacity-75 transition-opacity hover:opacity-100"
                            title={tr.homework.dismissHint}
                            aria-label={tr.homework.dismissHint}
                            onClick={() => void dismissAssessmentHint(hw)}
                          >
                            <X className="h-3 w-3" />
                          </button>
                        </div>
                      )}
                    </div>
                  )}
                  {hw.notes && (
                    <p className="mt-1.5 rounded-lg bg-[var(--surface-2)]/70 px-2.5 py-1.5 text-xs text-[var(--muted)] selectable">
                      {hw.notes}
                    </p>
                  )}
                  <div className="mt-2 flex flex-wrap items-center gap-3">
                    {hw.link && (
                      <a
                        href={hw.link}
                        target="_blank"
                        rel="noreferrer"
                        className="inline-flex items-center gap-1 text-xs text-[var(--accent)] hover:underline"
                      >
                        <ExternalLink className="h-3 w-3" />
                        {tr.homework.openLink}
                      </a>
                    )}
                    <button
                      type="button"
                      className="text-xs text-[var(--muted)] hover:text-[var(--text)]"
                      onClick={() =>
                        setNotesModal({ id: hw.id, subject: hw.subject, notes: hw.notes ?? "" })
                      }
                    >
                      {hw.notes ? tr.homework.editNote : tr.homework.addNote}
                    </button>
                    <button
                      type="button"
                      className="inline-flex items-center gap-1 text-xs text-[var(--muted)] hover:text-[var(--accent)]"
                      title={
                        ocrStatus.available
                          ? tr.homework.ocrButton
                          : ocrStatus.hint || tr.homework.ocrUnavailable
                      }
                      onClick={() =>
                        openOCRDropModal({
                          hwId: hw.id,
                          subject: hw.subject,
                          dueDate: hw.due_date,
                        })
                      }
                    >
                      <ScanText className="h-3 w-3" />
                      {tr.homework.ocrButton}
                    </button>
                    <button
                      type="button"
                      className="inline-flex items-center gap-1 text-xs text-[var(--muted)] hover:text-[var(--text)]"
                      onClick={() => void openAttachments(hw.id, hw.subject, hw.due_date)}
                    >
                      <Paperclip className="h-3 w-3" />
                      {tr.homework.attachments}
                    </button>
                  </div>
                </div>
              </div>
            );
          })}
        </div>
      </section>
    );
  };

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-bold tracking-tight">{tr.homework.title}</h1>
        <div className="flex items-center gap-2">
          <button
            type="button"
            data-testid="hw-ocr-header-btn"
            className="btn btn-secondary !py-1.5 !text-xs"
            title={
              ocrStatus.available
                ? `${ocrStatus.engine || "OCR"} — ${tr.homework.ocrReadyOffline}`
                : ocrStatus.hint || tr.homework.ocrUnavailable
            }
            onClick={() => openOCRDropModal({ dueDate })}
          >
            <ScanText className="h-3.5 w-3.5 text-[var(--accent)]" />
            {tr.homework.ocrButton}
          </button>
          <button
            type="button"
            className="btn btn-primary !py-1.5 !text-xs"
            onClick={() => setAddOpen(true)}
          >
            <Plus className="h-3.5 w-3.5" />
            {tr.homework.addHW}
          </button>
        </div>
      </div>

      {items.length === 0 ? (
        <EmptyState
          icon={<CheckSquare className="h-6 w-6" />}
          title={tr.homework.title}
          description={tr.homework.noHW}
          action={
            <button type="button" className="btn btn-primary" onClick={() => setAddOpen(true)}>
              <Plus className="h-4 w-4" />
              {tr.homework.addHW}
            </button>
          }
        />
      ) : (
        <div className="space-y-5">
          {renderGroup(
            tr.homework.overdue,
            groups.overdue,
            "var(--danger)",
            tr.homework.overdueHint,
            groups.overdue.length > 0 ? (
              <button
                type="button"
                className="btn btn-secondary !px-2.5 !py-1 !text-xs"
                onClick={() => void markAllOverdueDone()}
              >
                {tr.homework.markAllDone}
              </button>
            ) : undefined,
          )}
          {renderGroup(tr.homework.tomorrow, groups.soon, "var(--accent)")}
          {renderGroup(tr.homework.thisWeek, groups.later)}
          {renderGroup(tr.homework.completed, groups.done, "var(--ok)")}
        </div>
      )}

      {/* Split preview modal */}
      <Modal
        open={splitModal !== null}
        title={splitModal ? `${tr.homework.splitPreviewTitle} — ${splitModal.hw.subject}` : ""}
        onClose={() => setSplitModal(null)}
      >
        {splitModal && (
          <div className="space-y-3">
            {splitModal.parsed.suggested_est_minutes ? (
              <div className="text-xs text-[var(--muted)] tabular-nums">
                {tr.homework.parseEst}: ~{splitModal.parsed.suggested_est_minutes} {tr.homework.minShort}
              </div>
            ) : null}
            <div className="divide-y divide-[var(--border)] rounded-xl border border-[var(--border)]">
              {(splitModal.parsed.suggested_subtasks ?? []).map((st, idx) => (
                <label
                  key={`${st.title}-${idx}`}
                  className="flex cursor-pointer items-start gap-2.5 px-3 py-2.5 text-sm hover:bg-[var(--surface-2)]/40"
                >
                  <input
                    type="checkbox"
                    className="mt-1 accent-[var(--accent)]"
                    checked={Boolean(splitModal.selected[idx])}
                    onChange={(e) => {
                      const next = [...splitModal.selected];
                      next[idx] = e.target.checked;
                      setSplitModal({ ...splitModal, selected: next });
                    }}
                  />
                  <span className="flex-1">{st.title}</span>
                  {st.est_minutes ? (
                    <span className="shrink-0 text-xs text-[var(--muted)] tabular-nums">
                      {st.est_minutes} {tr.homework.minShort}
                    </span>
                  ) : null}
                </label>
              ))}
            </div>
            <div className="flex justify-end gap-2">
              <button type="button" className="btn btn-ghost" onClick={() => setSplitModal(null)}>
                {tr.cancel}
              </button>
              <button
                type="button"
                disabled={!splitModal.selected.some(Boolean)}
                className="btn btn-primary"
                onClick={() => void applySplitSubtasks()}
              >
                <Check className="h-4 w-4" />
                {tr.homework.applySubtasks}
              </button>
            </div>
          </div>
        )}
      </Modal>

      <Modal
        open={notesModal !== null}
        title={notesModal ? `${tr.homework.noteTitle} — ${notesModal.subject}` : ""}
        onClose={() => setNotesModal(null)}
      >
        {notesModal && (
          <div className="space-y-3">
            <textarea
              className="input min-h-32 text-sm"
              value={notesModal.notes}
              onChange={(e) => setNotesModal({ ...notesModal, notes: e.target.value })}
              placeholder={tr.homework.notePlaceholder}
            />
            <div className="flex justify-end gap-2">
              <button type="button" className="btn btn-ghost" onClick={() => setNotesModal(null)}>
                {tr.cancel}
              </button>
              <button
                type="button"
                className="btn btn-primary"
                onClick={async () => {
                  try {
                    await api(`/api/v1/homeworks/${notesModal.id}/notes`, {
                      method: "POST",
                      body: JSON.stringify({ notes: notesModal.notes }),
                    });
                    setNotesModal(null);
                    onReload();
                  } catch (err) {
                    onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
                  }
                }}
              >
                {tr.save}
              </button>
            </div>
          </div>
        )}
      </Modal>

      <Modal
        open={attModal !== null}
        title={attModal ? `${tr.homework.attachments} — ${attModal.subject}` : ""}
        onClose={() => {
          setAttModal(null);
          setPreviewAtt(null);
          setAttDragActive(false);
        }}
      >
        {attModal && (
          <div
            className="space-y-3"
            onPaste={(e: ClipboardEvent<HTMLDivElement>) => {
              const files = extractClipboardFiles(e);
              if (files.length > 0) {
                e.preventDefault();
                e.stopPropagation();
                void uploadManyTo(attModal.id, attModal.subject, files, true, attModal.dueDate);
              }
            }}
          >
            <label
              data-testid="hw-att-dropzone"
              onDragOver={(e) => {
                e.preventDefault();
                setAttDragActive(true);
              }}
              onDragLeave={() => setAttDragActive(false)}
              onDrop={(e) => {
                e.preventDefault();
                setAttDragActive(false);
                const files = Array.from(e.dataTransfer.files ?? []);
                if (files.length > 0) {
                  void uploadManyTo(attModal.id, attModal.subject, files, true, attModal.dueDate);
                }
              }}
              className={`flex cursor-pointer flex-col items-center justify-center gap-1.5 rounded-xl border-2 border-dashed px-4 py-5 text-center transition-colors ${
                attDragActive
                  ? "border-[var(--accent)] bg-[var(--accent-soft)]/60"
                  : "border-[var(--border)] bg-[var(--surface-2)]/40 hover:border-[var(--accent)]/60"
              }`}
            >
              <Upload className="h-5 w-5 text-[var(--accent)]" />
              <span className="text-xs font-medium">{tr.homework.attachFile}</span>
              <span className="text-[11px] text-[var(--muted)]">{tr.homework.dropOrPasteHint}</span>
              <input
                type="file"
                multiple
                className="hidden"
                onChange={(e) => {
                  const files = Array.from(e.target.files ?? []);
                  if (files.length > 0) {
                    void uploadManyTo(attModal.id, attModal.subject, files, true, attModal.dueDate);
                  }
                  e.target.value = "";
                }}
              />
            </label>
            <div className="flex justify-center">
              <label className="btn btn-secondary cursor-pointer !text-xs">
                <Camera className="h-3.5 w-3.5" />
                {lang === "ru" ? "Снять на камеру" : "Take photo"}
                <input
                  type="file"
                  accept="image/*"
                  capture="environment"
                  className="hidden"
                  onChange={(e) => {
                    const files = Array.from(e.target.files ?? []);
                    if (files.length > 0) {
                      void uploadManyTo(attModal.id, attModal.subject, files, true, attModal.dueDate);
                    }
                    e.target.value = "";
                  }}
                />
              </label>
            </div>

            {attachments.length === 0 ? (
              <p className="py-3 text-center text-xs text-[var(--muted)]">
                {tr.homework.noAttachments}
              </p>
            ) : (
              <div className="divide-y divide-[var(--border)] rounded-xl border border-[var(--border)]">
                {attachments.map((att) => {
                  const isImage = att.mime_type.startsWith("image/");
                  const scanningThis = ocrBusyKey === `att-${att.id}`;
                  return (
                    <div key={att.id} className="flex items-center justify-between gap-2 px-3 py-2 text-xs">
                      <div className="min-w-0">
                        <div className="truncate font-medium">{att.name}</div>
                        <div className="text-[var(--muted)] tabular-nums">
                          {(att.size_bytes / 1024).toFixed(1)} KB
                        </div>
                      </div>
                      <div className="flex shrink-0 items-center gap-1">
                        {isImage && (
                          <button
                            type="button"
                            disabled={!ocrStatus.available || Boolean(ocrBusyKey)}
                            className="btn btn-ghost !px-2 !py-1 !text-xs"
                            title={
                              ocrStatus.available
                                ? tr.homework.scanText
                                : ocrStatus.hint || tr.homework.ocrUnavailable
                            }
                            onClick={() =>
                              void scanAttachmentOCR(att, attModal.id, attModal.subject, attModal.dueDate)
                            }
                          >
                            {scanningThis ? (
                              <Loader2 className="h-3.5 w-3.5 animate-spin" />
                            ) : (
                              <ScanText className="h-3.5 w-3.5" />
                            )}
                            <span className="hidden sm:inline">{tr.homework.scanText}</span>
                          </button>
                        )}
                        {(isImage || att.mime_type === "application/pdf") && (
                          <button
                            type="button"
                            className="btn btn-ghost !px-2 !py-1 !text-xs"
                            onClick={() => setPreviewAtt(att)}
                          >
                            {tr.homework.preview}
                          </button>
                        )}
                        <a
                          href={`/api/v1/attachments/${att.id}`}
                          target="_blank"
                          rel="noreferrer"
                          className="btn btn-ghost !px-2 !py-1 !text-xs"
                        >
                          <ExternalLink className="h-3 w-3" />
                        </a>
                        <button
                          type="button"
                          className="btn btn-ghost !p-1 text-[var(--danger)]"
                          title={tr.homework.deleteAttachment}
                          onClick={async () => {
                            try {
                              await api(`/api/v1/attachments/${att.id}`, { method: "DELETE" });
                              if (previewAtt?.id === att.id) setPreviewAtt(null);
                              await openAttachments(attModal.id, attModal.subject, attModal.dueDate);
                            } catch (err) {
                              onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
                            }
                          }}
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                        </button>
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
            {previewAtt && (
              <div className="space-y-2 overflow-hidden rounded-xl border border-[var(--border)] bg-[var(--surface-2)] p-2">
                {previewAtt.mime_type.startsWith("image/") ? (
                  <>
                    <img
                      src={`/api/v1/attachments/${previewAtt.id}`}
                      alt={previewAtt.name}
                      className="max-h-72 w-full object-contain"
                    />
                    <div className="flex justify-end">
                      <button
                        type="button"
                        disabled={!ocrStatus.available || Boolean(ocrBusyKey)}
                        className="btn btn-secondary !px-2.5 !py-1 !text-xs"
                        title={
                          ocrStatus.available
                            ? tr.homework.scanText
                            : ocrStatus.hint || tr.homework.ocrUnavailable
                        }
                        onClick={() =>
                          void scanAttachmentOCR(
                            previewAtt,
                            attModal.id,
                            attModal.subject,
                            attModal.dueDate,
                          )
                        }
                      >
                        <ScanText className="h-3.5 w-3.5" />
                        {tr.homework.scanText}
                      </button>
                    </div>
                  </>
                ) : (
                  <iframe
                    src={`/api/v1/attachments/${previewAtt.id}`}
                    title={previewAtt.name}
                    className="h-72 w-full"
                  />
                )}
              </div>
            )}
          </div>
        )}
      </Modal>

      <Modal
        open={addOpen}
        title={tr.homework.addHW}
        onClose={() => {
          setAddOpen(false);
          setAddDragActive(false);
        }}
      >
        <div
          className="space-y-3"
          onDragOver={(e) => {
            e.preventDefault();
            setAddDragActive(true);
          }}
          onDragLeave={() => setAddDragActive(false)}
          onDrop={(e) => {
            e.preventDefault();
            setAddDragActive(false);
            queuePendingFiles(Array.from(e.dataTransfer.files ?? []));
          }}
        >
          <div>
            <label className="text-xs text-[var(--muted)]">{tr.grades.subject}</label>
            <input
              className="input mt-1"
              value={subject}
              onChange={(e) => setSubject(e.target.value)}
            />
          </div>
          <div>
            <div className="flex flex-wrap items-center justify-between gap-2">
              <label className="text-xs text-[var(--muted)]">{tr.homework.task}</label>
              <div className="flex items-center gap-3">
                <button
                  type="button"
                  className="inline-flex items-center gap-1 text-[11px] font-medium text-[var(--accent)] hover:underline"
                  title={
                    ocrStatus.available
                      ? tr.homework.ocrButton
                      : ocrStatus.hint || tr.homework.ocrUnavailable
                  }
                  onClick={() =>
                    openOCRDropModal({
                      subject: subject.trim(),
                      dueDate,
                      fromForm: true,
                    })
                  }
                >
                  <ScanText className="h-3 w-3" />
                  {tr.homework.ocrButton}
                </button>
                {task.trim().length >= 12 && (
                  <button
                    type="button"
                    disabled={formParsing}
                    className="inline-flex items-center gap-1 text-[11px] font-medium text-[var(--accent)] hover:underline"
                    onClick={() => void parseFormTask()}
                  >
                    {formParsing ? (
                      <Loader2 className="h-3 w-3 animate-spin" />
                    ) : (
                      <ListChecks className="h-3 w-3" />
                    )}
                    {tr.homework.parseText}
                  </button>
                )}
              </div>
            </div>
            <textarea
              className="input mt-1 min-h-20"
              value={task}
              onChange={(e) => setTask(e.target.value)}
            />
          </div>
          {formParsed &&
            ((formParsed.suggested_subtasks && formParsed.suggested_subtasks.length > 0) ||
              formParsed.detected_assessment) && (
              <div className="space-y-2 rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/40 p-3 text-xs">
                {formParsed.suggested_subtasks && formParsed.suggested_subtasks.length > 0 && (
                  <div className="space-y-1.5">
                    <div className="flex items-center justify-between text-[11px] text-[var(--muted)]">
                      <span className="font-medium text-[var(--text)]">{tr.homework.subtasks}</span>
                      {formParsed.suggested_est_minutes ? (
                        <span className="tabular-nums">
                          ~{formParsed.suggested_est_minutes} {tr.homework.minShort}
                        </span>
                      ) : null}
                    </div>
                    {formParsed.suggested_subtasks.map((st, idx) => (
                      <label key={`${st.title}-${idx}`} className="flex cursor-pointer items-start gap-2">
                        <input
                          type="checkbox"
                          className="mt-0.5 accent-[var(--accent)]"
                          checked={Boolean(formSelectedSubtasks[idx])}
                          onChange={(e) => {
                            const next = [...formSelectedSubtasks];
                            next[idx] = e.target.checked;
                            setFormSelectedSubtasks(next);
                          }}
                        />
                        <span className="flex-1">{st.title}</span>
                      </label>
                    ))}
                  </div>
                )}
                {formParsed.detected_assessment && (
                  <label className="flex cursor-pointer items-center gap-2 rounded-lg border border-[var(--warn)]/50 bg-[var(--warn-soft)] px-2.5 py-1.5 text-[var(--text)]">
                    <input
                      type="checkbox"
                      className="accent-[var(--warn)]"
                      checked={formAddExam}
                      onChange={(e) => setFormAddExam(e.target.checked)}
                    />
                    <span>
                      {tr.homework.alsoAddExam}:{" "}
                      <strong>{formParsed.detected_assessment.title}</strong>
                    </span>
                  </label>
                )}
              </div>
            )}
          <div>
            <label className="text-xs text-[var(--muted)]">{tr.homework.dueDate}</label>
            <input
              type="date"
              className="input mt-1 tabular-nums"
              value={dueDate}
              onChange={(e) => setDueDate(e.target.value)}
            />
          </div>

          <div
            className={`rounded-xl border border-dashed p-3 transition-colors ${
              addDragActive
                ? "border-[var(--accent)] bg-[var(--accent-soft)]/50"
                : "border-[var(--border)] bg-[var(--surface-2)]/30"
            }`}
          >
            <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
              <span className="text-[var(--muted)]">{tr.homework.dropOrPasteHint}</span>
              <div className="flex items-center gap-1.5">
                <label className="btn btn-ghost cursor-pointer !px-2 !py-1 !text-xs">
                  <Camera className="h-3.5 w-3.5" />
                  {lang === "ru" ? "Камера" : "Camera"}
                  <input
                    type="file"
                    accept="image/*"
                    capture="environment"
                    className="hidden"
                    onChange={(e) => {
                      queuePendingFiles(Array.from(e.target.files ?? []));
                      e.target.value = "";
                    }}
                  />
                </label>
                <label className="btn btn-ghost cursor-pointer !px-2 !py-1 !text-xs">
                  <Paperclip className="h-3.5 w-3.5" />
                  {tr.homework.attachFile}
                  <input
                    type="file"
                    multiple
                    className="hidden"
                    onChange={(e) => {
                      queuePendingFiles(Array.from(e.target.files ?? []));
                      e.target.value = "";
                    }}
                  />
                </label>
              </div>
            </div>
            {pendingFiles.length > 0 && (
              <div className="mt-2 flex flex-wrap gap-2">
                {pendingFiles.map((pf, idx) => (
                  <div
                    key={`${pf.file.name}-${idx}`}
                    className="relative flex items-center gap-2 rounded-lg border border-[var(--border)] bg-[var(--surface)] px-2 py-1 text-[11px]"
                  >
                    {pf.previewUrl && (
                      <img
                        src={pf.previewUrl}
                        alt={pf.file.name}
                        className="h-8 w-8 rounded object-cover"
                      />
                    )}
                    <span className="max-w-32 truncate">{pf.file.name}</span>
                    {pf.file.type.startsWith("image/") && (
                      <button
                        type="button"
                        disabled={!ocrStatus.available || Boolean(ocrBusyKey)}
                        className="text-[var(--accent)] hover:opacity-80 disabled:opacity-40"
                        title={
                          ocrStatus.available
                            ? tr.homework.scanText
                            : ocrStatus.hint || tr.homework.ocrUnavailable
                        }
                        onClick={() => void scanPendingFileOCR(pf, idx)}
                      >
                        <ScanText className="h-3.5 w-3.5" />
                      </button>
                    )}
                    <button
                      type="button"
                      className="text-[var(--muted)] hover:text-[var(--danger)]"
                      onClick={() => removePending(idx)}
                    >
                      <X className="h-3 w-3" />
                    </button>
                  </div>
                ))}
              </div>
            )}
          </div>

          <div className="flex justify-end gap-2 pt-2">
            <button type="button" className="btn btn-ghost" onClick={() => setAddOpen(false)}>
              {tr.cancel}
            </button>
            <button type="button" className="btn btn-primary" onClick={() => void submitHW()}>
              {tr.save}
            </button>
          </div>
        </div>
      </Modal>

      <OCRPreviewModal
        open={ocrModal.open}
        tr={tr}
        ocrStatus={ocrStatus}
        hwId={ocrModal.hwId}
        subject={ocrModal.subject}
        dueDate={ocrModal.dueDate}
        initialText={ocrModal.text}
        engine={ocrModal.engine}
        initialParsed={ocrModal.parsed}
        startEmpty={ocrModal.startEmpty}
        onClose={() => setOcrModal((prev) => ({ ...prev, open: false, startEmpty: false }))}
        onInsertIntoForm={
          ocrModal.fromForm
            ? (inserted, parsedRes) => {
                setTask((prev) => (prev.trim() ? `${prev.trim()}\n${inserted}` : inserted));
                if (parsedRes) {
                  setFormParsed(parsedRes);
                  setFormSelectedSubtasks((parsedRes.suggested_subtasks ?? []).map(() => true));
                  setFormAddExam(Boolean(parsedRes.detected_assessment));
                }
              }
            : undefined
        }
        onApplied={() => onReload()}
        onToast={(msg, tone, withUndo) => onToast(msg, tone, withUndo ? onUndo : undefined)}
      />
    </div>
  );
}
