import { useEffect, useState, type ClipboardEvent, type DragEvent } from "react";
import {
  Check,
  ImagePlus,
  Layers,
  ListChecks,
  Loader2,
  NotebookPen,
  Plus,
  RotateCcw,
  ScanText,
  Sparkles,
} from "lucide-react";
import { api } from "../api/client";
import { hasNativeOfflineOCR, runNativeOfflineOCR } from "../utils/platform";
import type { Catalog, Lang } from "../i18n/catalog";
import { Modal } from "./Modal";

export interface ParsedSubtask {
  title: string;
  est_minutes?: number;
}

export interface ParsedAssessment {
  kind: "control" | "quiz" | "essay" | "lab" | string;
  kind_label: string;
  title: string;
  subject?: string;
  due_date?: string;
  topic?: string;
  matched?: string;
}

export interface HomeworkParseResult {
  suggested_subtasks?: ParsedSubtask[];
  suggested_est_minutes?: number;
  detected_assessment?: ParsedAssessment;
  assessment_exists?: boolean;
}

export interface OCRStatus {
  available: boolean;
  engine?: string;
  languages?: string[];
  hint?: string;
}

export interface OCRRecognizeResponse {
  text: string;
  lines?: string[];
  engine: string;
  confidence?: number;
  parsed?: HomeworkParseResult;
}

export function assessmentShortLabel(kind: string, lang: Lang): string {
  const ru = lang === "ru";
  switch (kind) {
    case "control":
      return ru ? "к/р" : "exam";
    case "quiz":
      return ru ? "с/р" : "quiz";
    case "essay":
      return ru ? "диктант/сочинение" : "dictation/essay";
    case "lab":
      return ru ? "лаб./зачёт" : "lab/oral";
    default:
      return ru ? "проверочная" : "test";
  }
}

function extractImageFromEvent(
  e: ClipboardEvent | globalThis.ClipboardEvent,
): File | null {
  const cd = e.clipboardData;
  if (!cd) return null;
  if (cd.files && cd.files.length > 0) {
    for (let i = 0; i < cd.files.length; i++) {
      if (cd.files[i].type.startsWith("image/")) return cd.files[i];
    }
  }
  if (cd.items) {
    for (let i = 0; i < cd.items.length; i++) {
      const item = cd.items[i];
      if (item.kind === "file" && item.type.startsWith("image/")) {
        const f = item.getAsFile();
        if (f) return f;
      }
    }
  }
  return null;
}

export function OCRPreviewModal({
  open,
  tr,
  ocrStatus,
  hwId,
  subject,
  dueDate,
  initialText,
  engine,
  initialParsed,
  startEmpty = false,
  onClose,
  onInsertIntoForm,
  onApplied,
  onToast,
}: {
  open: boolean;
  tr: Catalog;
  ocrStatus: OCRStatus;
  hwId?: number;
  subject: string;
  dueDate: string;
  initialText: string;
  engine: string;
  initialParsed?: HomeworkParseResult;
  startEmpty?: boolean;
  onClose: () => void;
  onInsertIntoForm?: (text: string, parsed?: HomeworkParseResult) => void;
  onApplied?: (withUndo?: boolean) => void;
  onToast: (msg: string, tone?: "default" | "ok" | "error", withUndo?: boolean) => void;
}) {
  const [phase, setPhase] = useState<"drop" | "result">(startEmpty ? "drop" : "result");
  const [scanning, setScanning] = useState(false);
  const [dragActive, setDragActive] = useState(false);
  const [text, setText] = useState(initialText);
  const [activeEngine, setActiveEngine] = useState(engine);
  const [busy, setBusy] = useState(false);
  const [parsed, setParsed] = useState<HomeworkParseResult | null>(initialParsed ?? null);
  const [showSubtasks, setShowSubtasks] = useState(false);
  const [selected, setSelected] = useState<boolean[]>([]);
  const [targetSubject, setTargetSubject] = useState(subject);
  const [targetDue, setTargetDue] = useState(dueDate);
  const [cardMode, setCardMode] = useState(false);
  const [cardSubject, setCardSubject] = useState(subject);
  const [cardFront, setCardFront] = useState("");
  const [cardBack, setCardBack] = useState("");

  useEffect(() => {
    if (!open) return;
    setPhase(startEmpty && !initialText ? "drop" : "result");
    setScanning(false);
    setDragActive(false);
    setText(initialText);
    setActiveEngine(engine || ocrStatus.engine || "Local OCR");
    setParsed(initialParsed ?? null);
    setShowSubtasks(false);
    setCardMode(false);
    setTargetSubject(subject);
    setTargetDue(dueDate);
    setCardSubject(subject);
    const lines = initialText
      .split("\n")
      .map((l) => l.trim())
      .filter(Boolean);
    setCardFront(lines[0] ?? initialText.trim());
    setCardBack(lines.length > 1 ? lines.slice(1).join("\n") : "");
    const subs = initialParsed?.suggested_subtasks ?? [];
    setSelected(subs.map(() => true));
  }, [open, startEmpty, initialText, initialParsed, engine, ocrStatus.engine, subject, dueDate]);

  const recognizeFile = async (file: File) => {
    const canNative = hasNativeOfflineOCR();
    if (!ocrStatus.available && !canNative) {
      onToast(ocrStatus.hint || tr.homework.ocrUnavailable, "error");
      return;
    }
    setScanning(true);
    try {
      let nextText = "";
      let nextEngine = ocrStatus.engine || "Local OCR";
      let nextParsed: HomeworkParseResult | null = null;
      if (canNative) {
        const b64 = await new Promise<string>((resolve, reject) => {
          const reader = new FileReader();
          reader.onload = () => resolve(String(reader.result ?? ""));
          reader.onerror = () => reject(new Error("Read error"));
          reader.readAsDataURL(file);
        });
        const native = await runNativeOfflineOCR(b64);
        nextText = native.text;
        nextEngine = native.engine;
        nextParsed = await api<HomeworkParseResult>("/api/v1/homeworks/parse", {
          method: "POST",
          body: JSON.stringify({
            text: nextText,
            subject: targetSubject.trim(),
            due_date: targetDue.trim(),
          }),
        }).catch(() => null);
      } else {
        const fd = new FormData();
        fd.append("image", file, file.name || "photo.png");
        if (targetSubject.trim()) fd.append("subject", targetSubject.trim());
        if (targetDue.trim()) fd.append("due_date", targetDue.trim());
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
        nextText = data.text ?? "";
        nextEngine = data.engine || nextEngine;
        nextParsed = data.parsed ?? null;
      }
      setText(nextText);
      setActiveEngine(nextEngine);
      setParsed(nextParsed);
      const subs = nextParsed?.suggested_subtasks ?? [];
      setSelected(subs.map(() => true));
      setShowSubtasks(subs.length >= 2);
      setPhase("result");
      if (!nextText.trim()) {
        onToast(tr.homework.ocrNoText, "default");
      }
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.homework.ocrUnavailable, "error");
    } finally {
      setScanning(false);
    }
  };

  useEffect(() => {
    if (!open || phase !== "drop") return;
    const onPaste = (e: globalThis.ClipboardEvent) => {
      const img = extractImageFromEvent(e);
      if (!img) return;
      e.preventDefault();
      void recognizeFile(img);
    };
    window.addEventListener("paste", onPaste);
    return () => window.removeEventListener("paste", onPaste);
  });

  const runParse = async () => {
    const q = text.trim();
    if (!q) return;
    setBusy(true);
    try {
      const res = await api<HomeworkParseResult>("/api/v1/homeworks/parse", {
        method: "POST",
        body: JSON.stringify({ text: q, subject: targetSubject, due_date: targetDue }),
      });
      setParsed(res);
      setSelected((res.suggested_subtasks ?? []).map(() => true));
      setShowSubtasks(true);
      if (!res.suggested_subtasks || res.suggested_subtasks.length === 0) {
        onToast(tr.homework.noSubtasksFound, "default");
      }
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    } finally {
      setBusy(false);
    }
  };

  const appendText = async (target: "notes" | "task") => {
    const q = text.trim();
    if (!q) return;
    if (!hwId) {
      onInsertIntoForm?.(q, parsed ?? undefined);
      onClose();
      return;
    }
    setBusy(true);
    try {
      await api(`/api/v1/homeworks/${hwId}/append-text`, {
        method: "POST",
        body: JSON.stringify({ text: q, target }),
      });
      onToast(tr.homework.ocrAdded, "ok", true);
      onApplied?.(true);
      onClose();
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    } finally {
      setBusy(false);
    }
  };

  const createHWFromOCR = async () => {
    const q = text.trim();
    const sub = targetSubject.trim();
    if (!q || !sub) return;
    setBusy(true);
    try {
      const created = await api<{ id?: number }>("/api/v1/homeworks", {
        method: "POST",
        body: JSON.stringify({
          subject: sub,
          task: q,
          due_date: targetDue || undefined,
        }),
      });
      if (created?.id) {
        const chosen = (parsed?.suggested_subtasks ?? []).filter((_, idx) => selected[idx]);
        if (showSubtasks && chosen.length > 0) {
          await api(`/api/v1/homeworks/${created.id}/apply-subtasks`, {
            method: "POST",
            body: JSON.stringify({
              subtasks: chosen,
              est_minutes: parsed?.suggested_est_minutes,
            }),
          });
        }
      }
      onToast(tr.homework.ocrCreatedHW, "ok", true);
      onApplied?.(true);
      onClose();
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    } finally {
      setBusy(false);
    }
  };

  const applySubtasks = async () => {
    const items = (parsed?.suggested_subtasks ?? []).filter((_, idx) => selected[idx]);
    if (items.length === 0) return;
    if (!hwId) {
      onInsertIntoForm?.(text.trim(), { ...parsed, suggested_subtasks: items });
      onClose();
      return;
    }
    setBusy(true);
    try {
      await api(`/api/v1/homeworks/${hwId}/apply-subtasks`, {
        method: "POST",
        body: JSON.stringify({
          subtasks: items,
          est_minutes: parsed?.suggested_est_minutes,
        }),
      });
      onToast(tr.homework.subtasksAdded, "ok", true);
      onApplied?.(true);
      onClose();
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    } finally {
      setBusy(false);
    }
  };

  const saveCard = async () => {
    if (!cardSubject.trim() || !cardFront.trim()) return;
    setBusy(true);
    try {
      await api("/api/v1/review", {
        method: "POST",
        body: JSON.stringify({
          subject: cardSubject.trim(),
          prompt: cardFront.trim(),
          answer: cardBack.trim(),
        }),
      });
      onToast(tr.homework.cardSaved, "ok", true);
      setCardMode(false);
      onApplied?.(true);
      onClose();
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    } finally {
      setBusy(false);
    }
  };

  const handleDrop = (e: DragEvent<HTMLLabelElement>) => {
    e.preventDefault();
    setDragActive(false);
    const f = Array.from(e.dataTransfer.files ?? []).find((file) => file.type.startsWith("image/"));
    if (f) void recognizeFile(f);
  };

  return (
    <Modal open={open} title={phase === "drop" ? tr.homework.ocrButton : tr.homework.ocrTitle} onClose={onClose}>
      <div className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] text-[var(--muted)]">
          <span className="inline-flex items-center gap-1.5">
            <ScanText className="h-3.5 w-3.5 text-[var(--accent)]" />
            {ocrStatus.available ? (
              <>
                <span className="font-medium text-[var(--text)]">
                  {activeEngine || ocrStatus.engine || "Local OCR"}
                </span>
                <span>• {tr.homework.ocrReadyOffline}</span>
              </>
            ) : (
              <span className="text-[var(--warn)]">
                {ocrStatus.hint || tr.homework.ocrUnavailable}
              </span>
            )}
          </span>
          {phase === "result" && (
            <button
              type="button"
              className="inline-flex items-center gap-1 text-[11px] text-[var(--accent)] hover:underline"
              onClick={() => setPhase("drop")}
            >
              <RotateCcw className="h-3 w-3" />
              {tr.homework.ocrPickFile}
            </button>
          )}
        </div>

        {phase === "drop" ? (
          <label
            data-testid="ocr-dropzone"
            onDragOver={(e) => {
              e.preventDefault();
              setDragActive(true);
            }}
            onDragLeave={() => setDragActive(false)}
            onDrop={handleDrop}
            className={`flex cursor-pointer flex-col items-center justify-center gap-2.5 rounded-2xl border-2 border-dashed px-6 py-10 text-center transition-colors ${
              dragActive
                ? "border-[var(--accent)] bg-[var(--accent-soft)]/60"
                : "border-[var(--border)] bg-[var(--surface-2)]/40 hover:border-[var(--accent)]/60"
            }`}
          >
            {scanning ? (
              <>
                <Loader2 className="h-8 w-8 animate-spin text-[var(--accent)]" />
                <div className="text-sm font-medium">{tr.homework.ocrRunning}</div>
              </>
            ) : (
              <>
                <div className="flex h-12 w-12 items-center justify-center rounded-2xl bg-[var(--accent-soft)] text-[var(--accent)]">
                  <ImagePlus className="h-6 w-6" />
                </div>
                <div className="text-sm font-medium">{tr.homework.ocrDropTitle}</div>
                <div className="max-w-xs text-xs text-[var(--muted)]">{tr.homework.ocrDropHint}</div>
                <span className="btn btn-primary mt-1 !px-3 !py-1.5 !text-xs">
                  <ScanText className="h-3.5 w-3.5" />
                  {tr.homework.ocrPickFile}
                </span>
              </>
            )}
            <input
              type="file"
              accept="image/*"
              className="hidden"
              disabled={scanning || !ocrStatus.available}
              onChange={(e) => {
                const f = e.target.files?.[0];
                if (f) void recognizeFile(f);
                e.target.value = "";
              }}
            />
          </label>
        ) : !cardMode ? (
          <>
            <textarea
              data-testid="ocr-result-textarea"
              className="input min-h-36 text-sm"
              value={text}
              onChange={(e) => setText(e.target.value)}
              placeholder={tr.homework.ocrNoText}
            />

            {!hwId && !onInsertIntoForm && (
              <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                <div>
                  <label className="text-[11px] text-[var(--muted)]">{tr.grades.subject}</label>
                  <input
                    className="input mt-1 !py-1.5 text-sm"
                    value={targetSubject}
                    onChange={(e) => setTargetSubject(e.target.value)}
                    placeholder={tr.homework.ocrSubjectPlaceholder}
                  />
                </div>
                <div>
                  <label className="text-[11px] text-[var(--muted)]">{tr.homework.dueDate}</label>
                  <input
                    type="date"
                    className="input mt-1 !py-1.5 text-sm tabular-nums"
                    value={targetDue}
                    onChange={(e) => setTargetDue(e.target.value)}
                  />
                </div>
              </div>
            )}

            {showSubtasks && parsed?.suggested_subtasks && parsed.suggested_subtasks.length > 0 && (
              <div className="space-y-2 rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/40 p-3">
                <div className="flex items-center justify-between text-xs">
                  <span className="inline-flex items-center gap-1.5 font-medium">
                    <Sparkles className="h-3.5 w-3.5 text-[var(--accent)]" />
                    {tr.homework.splitPreviewTitle}
                  </span>
                  {parsed.suggested_est_minutes ? (
                    <span className="text-[var(--muted)] tabular-nums">
                      {tr.homework.parseEst}: ~{parsed.suggested_est_minutes} {tr.homework.minShort}
                    </span>
                  ) : null}
                </div>
                <div className="space-y-1.5">
                  {parsed.suggested_subtasks.map((st, idx) => (
                    <label
                      key={`${st.title}-${idx}`}
                      className="flex cursor-pointer items-start gap-2 text-xs"
                    >
                      <input
                        type="checkbox"
                        className="mt-0.5 accent-[var(--accent)]"
                        checked={Boolean(selected[idx])}
                        onChange={(e) => {
                          const next = [...selected];
                          next[idx] = e.target.checked;
                          setSelected(next);
                        }}
                      />
                      <span className="flex-1">{st.title}</span>
                      {st.est_minutes ? (
                        <span className="text-[var(--muted)] tabular-nums">
                          {st.est_minutes} {tr.homework.minShort}
                        </span>
                      ) : null}
                    </label>
                  ))}
                </div>
                {(hwId || onInsertIntoForm) && (
                  <div className="flex justify-end">
                    <button
                      type="button"
                      disabled={busy || !selected.some(Boolean)}
                      className="btn btn-primary !px-3 !py-1 !text-xs"
                      onClick={() => void applySubtasks()}
                    >
                      <Check className="h-3.5 w-3.5" />
                      {tr.homework.applySubtasks}
                    </button>
                  </div>
                )}
              </div>
            )}

            <div className="flex flex-wrap gap-2 pt-1">
              {!hwId && !onInsertIntoForm ? (
                <button
                  type="button"
                  disabled={busy || !text.trim() || !targetSubject.trim()}
                  className="btn btn-primary !px-3 !py-1.5 !text-xs"
                  onClick={() => void createHWFromOCR()}
                >
                  <Plus className="h-3.5 w-3.5" />
                  {tr.homework.ocrCreateHW}
                </button>
              ) : (
                <button
                  type="button"
                  disabled={busy || !text.trim()}
                  className="btn btn-primary !px-3 !py-1.5 !text-xs"
                  onClick={() => void appendText(hwId ? "notes" : "task")}
                >
                  <NotebookPen className="h-3.5 w-3.5" />
                  {hwId ? tr.homework.ocrAddToNotes : tr.homework.ocrAddToTask}
                </button>
              )}
              {hwId && (
                <button
                  type="button"
                  disabled={busy || !text.trim()}
                  className="btn btn-secondary !px-3 !py-1.5 !text-xs"
                  onClick={() => void appendText("task")}
                >
                  <Plus className="h-3.5 w-3.5" />
                  {tr.homework.ocrAddToTask}
                </button>
              )}
              <button
                type="button"
                disabled={busy || !text.trim()}
                className="btn btn-secondary !px-3 !py-1.5 !text-xs"
                onClick={() => void runParse()}
              >
                {busy ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <ListChecks className="h-3.5 w-3.5" />}
                {tr.homework.ocrSplitSubtasks}
              </button>
              <button
                type="button"
                disabled={busy || !text.trim()}
                className="btn btn-ghost !px-3 !py-1.5 !text-xs"
                onClick={() => {
                  const lines = text
                    .split("\n")
                    .map((l) => l.trim())
                    .filter(Boolean);
                  setCardSubject(targetSubject || subject);
                  setCardFront(lines[0] ?? text.trim());
                  setCardBack(lines.length > 1 ? lines.slice(1).join("\n") : "");
                  setCardMode(true);
                }}
              >
                <Layers className="h-3.5 w-3.5" />
                {tr.homework.ocrCreateCard}
              </button>
            </div>
          </>
        ) : (
          <div className="space-y-3">
            <div className="text-xs font-medium">{tr.homework.createCardTitle}</div>
            <div>
              <label className="text-xs text-[var(--muted)]">{tr.grades.subject}</label>
              <input
                className="input mt-1 text-sm"
                value={cardSubject}
                onChange={(e) => setCardSubject(e.target.value)}
              />
            </div>
            <div>
              <label className="text-xs text-[var(--muted)]">{tr.homework.cardFront}</label>
              <textarea
                className="input mt-1 min-h-20 text-sm"
                value={cardFront}
                onChange={(e) => setCardFront(e.target.value)}
              />
            </div>
            <div>
              <label className="text-xs text-[var(--muted)]">{tr.homework.cardBack}</label>
              <textarea
                className="input mt-1 min-h-20 text-sm"
                value={cardBack}
                onChange={(e) => setCardBack(e.target.value)}
              />
            </div>
            <div className="flex justify-end gap-2">
              <button
                type="button"
                className="btn btn-ghost !text-xs"
                onClick={() => setCardMode(false)}
              >
                {tr.cancel}
              </button>
              <button
                type="button"
                disabled={busy || !cardSubject.trim() || !cardFront.trim()}
                className="btn btn-primary !text-xs"
                onClick={() => void saveCard()}
              >
                {tr.save}
              </button>
            </div>
          </div>
        )}
      </div>
    </Modal>
  );
}
