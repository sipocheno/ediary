import { useEffect, useState, type ClipboardEvent } from "react";
import { Clock, Loader2, ScanText, Send, X } from "lucide-react";
import { api } from "../api/client";
import type { Lang } from "../i18n/catalog";

function extractImageFromClipboard(e: ClipboardEvent | globalThis.ClipboardEvent): File | null {
  const cd = e.clipboardData;
  if (!cd) return null;
  if (cd.files && cd.files.length > 0) {
    for (let i = 0; i < cd.files.length; i++) {
      if (cd.files[i].type.startsWith("image/")) return cd.files[i];
    }
  }
  if (cd.items) {
    for (let i = 0; i < cd.items.length; i++) {
      const it = cd.items[i];
      if (it.kind === "file" && it.type.startsWith("image/")) {
        const f = it.getAsFile();
        if (f) return f;
      }
    }
  }
  return null;
}

export function QuickCaptureApp({ lang }: { lang: Lang }) {
  const ru = lang === "ru";
  const [text, setText] = useState("");
  const [status, setStatus] = useState<{
    subject?: string;
    minutesLeft?: number;
    time?: string;
    state?: string;
  }>({});
  const [feedback, setFeedback] = useState("");
  const [busy, setBusy] = useState(false);
  const [scanning, setScanning] = useState(false);

  useEffect(() => {
    api<{
      live_lesson?: {
        state?: string;
        minutes_left?: number;
        current_lesson?: { subject?: string; start_time?: string };
        next_lesson?: { subject?: string; start_time?: string };
      };
    }>("/api/v1/quick-capture/status")
      .then((res) => {
        const l = res.live_lesson;
        const lesson = l?.current_lesson ?? l?.next_lesson;
        setStatus({
          state: l?.state,
          subject: lesson?.subject,
          time: lesson?.start_time,
          minutesLeft: l?.minutes_left,
        });
      })
      .catch(() => {});

    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        window.close();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  const runOCR = async (file: File) => {
    setScanning(true);
    setFeedback(ru ? "Распознаём текст с картинки…" : "Recognizing text from image…");
    try {
      const fd = new FormData();
      fd.append("image", file, file.name || "capture.png");
      if (status.subject) fd.append("subject", status.subject);
      const res = await fetch("/api/v1/ocr/recognize", {
        method: "POST",
        credentials: "same-origin",
        body: fd,
      });
      const data = (await res.json()) as { text?: string; engine?: string; error?: string };
      if (!res.ok) {
        setFeedback(data.error || (ru ? "Локальный OCR недоступен" : "Local OCR unavailable"));
        return;
      }
      const extracted = (data.text ?? "").replace(/\s*\n+\s*/g, "; ").trim();
      if (!extracted) {
        setFeedback(ru ? "Текст на изображении не найден" : "No text found on image");
        return;
      }
      setText((prev) => {
        const p = prev.trim();
        if (!p) {
          const prefix = status.subject ? `${ru ? "дз" : "hw"} ${status.subject} ` : "";
          return `${prefix}${extracted}`;
        }
        return `${p} ${extracted}`;
      });
      setFeedback(
        ru
          ? `Распознано (${data.engine || "OCR"}) — проверьте и нажмите Enter`
          : `Recognized (${data.engine || "OCR"}) — check and press Enter`,
      );
    } catch {
      setFeedback(ru ? "Ошибка распознавания" : "Recognition failed");
    } finally {
      setScanning(false);
    }
  };

  useEffect(() => {
    const onPaste = (e: globalThis.ClipboardEvent) => {
      const img = extractImageFromClipboard(e);
      if (!img) return;
      e.preventDefault();
      void runOCR(img);
    };
    window.addEventListener("paste", onPaste);
    return () => window.removeEventListener("paste", onPaste);
  });

  const submit = async () => {
    const q = text.trim();
    if (!q || busy || scanning) return;
    setBusy(true);
    try {
      await api("/api/v1/quickcmd", {
        method: "POST",
        body: JSON.stringify({ input: q }),
      });
      setFeedback(ru ? "Сохранено!" : "Saved!");
      setText("");
      window.setTimeout(() => window.close(), 350);
    } catch (err) {
      setFeedback(err instanceof Error ? err.message : ru ? "Ошибка" : "Error");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div
      role="dialog"
      aria-label={ru ? "Быстрый захват" : "Quick Capture"}
      className="flex h-screen w-screen flex-col justify-between bg-[var(--bg)] p-4 text-[var(--text)] select-none"
    >
      <div className="drag-region flex items-center justify-between gap-2">
        <div className="flex items-center gap-2 text-xs text-[var(--muted)]">
          <Clock className="h-3.5 w-3.5 text-[var(--accent)]" />
          {status.subject ? (
            <span className="truncate font-medium text-[var(--text)]">
              {status.state === "in_class"
                ? `${status.subject} (${status.minutesLeft ?? 0} ${ru ? "мин" : "min"})`
                : `${ru ? "Далее" : "Next"}: ${status.subject} ${status.time ?? ""}`}
            </span>
          ) : (
            <span>{ru ? "Быстрый захват — ediary" : "Quick Capture — ediary"}</span>
          )}
        </div>
        <button
          type="button"
          className="no-drag btn btn-ghost !p-1"
          onClick={() => window.close()}
          aria-label="Close"
        >
          <X className="h-3.5 w-3.5" />
        </button>
      </div>

      <div className="space-y-2">
        <div className="flex gap-2">
          <input
            autoFocus
            className="input flex-1 text-sm"
            value={text}
            onChange={(e) => setText(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") void submit();
            }}
            placeholder={
              ru
                ? "дз Алгебра №125, 5 Физика или вставьте фото (Cmd+V)"
                : "hw Algebra #125, 5 Physics or paste photo (Cmd/Ctrl+V)"
            }
          />
          <button
            type="button"
            disabled={!text.trim() || busy || scanning}
            className="btn btn-primary !px-3"
            onClick={() => void submit()}
          >
            {scanning ? <Loader2 className="h-4 w-4 animate-spin" /> : <Send className="h-4 w-4" />}
          </button>
        </div>
        <div className="flex items-center justify-between gap-2 text-[11px] text-[var(--muted)]">
          <span className="inline-flex items-center gap-1 truncate">
            <ScanText className="h-3 w-3 shrink-0 text-[var(--accent)]" />
            {feedback ||
              (ru
                ? "Enter — сохранить • Cmd/Ctrl+V — фото → текст • Esc — закрыть"
                : "Enter — save • Cmd/Ctrl+V — photo → text • Esc — close")}
          </span>
        </div>
      </div>
    </div>
  );
}
