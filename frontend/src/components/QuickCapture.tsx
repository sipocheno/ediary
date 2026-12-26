import { useEffect, useState } from "react";
import { Clock, Send, X } from "lucide-react";
import { api } from "../api/client";
import type { Lang } from "../i18n/catalog";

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

  const submit = async () => {
    const q = text.trim();
    if (!q || busy) return;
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
    <div className="flex h-screen w-screen flex-col justify-between bg-[var(--bg)] p-4 text-[var(--text)] select-none">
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
                ? "Например: дз Алгебра №125 или 5 Физика"
                : "e.g. hw Algebra #125 or 5 Physics"
            }
          />
          <button
            type="button"
            disabled={!text.trim() || busy}
            className="btn btn-primary !px-3"
            onClick={() => void submit()}
          >
            <Send className="h-4 w-4" />
          </button>
        </div>
        <div className="flex items-center justify-between text-[11px] text-[var(--muted)]">
          <span>
            {feedback || (ru ? "Enter — сохранить • Esc — закрыть" : "Enter — save • Esc — close")}
          </span>
        </div>
      </div>
    </div>
  );
}
