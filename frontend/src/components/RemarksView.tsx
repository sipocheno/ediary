import { useMemo, useState } from "react";
import { AlertCircle, Check, Plus, Search, Trash2 } from "lucide-react";
import { api } from "../api/client";
import type { Lang } from "../i18n/catalog";
import { EmptyState, Modal } from "./Modal";

export interface FullRemarkItem {
  id: number;
  subject: string;
  period: number;
  text: string;
  topic?: string;
  resolved?: boolean;
  date: string;
}

export function RemarksView({
  lang,
  remarks,
  onReload,
  onToast,
}: {
  lang: Lang;
  remarks: FullRemarkItem[];
  onReload: () => void;
  onToast: (msg: string, tone?: "default" | "ok" | "error") => void;
}) {
  const ru = lang === "ru";
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState<"all" | "active" | "resolved">("all");
  const [addOpen, setAddOpen] = useState(false);
  const [subject, setSubject] = useState("");
  const [text, setText] = useState("");
  const [topic, setTopic] = useState("");

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return remarks
      .filter((r) => {
        if (filter === "active" && r.resolved) return false;
        if (filter === "resolved" && !r.resolved) return false;
        if (!q) return true;
        return (
          r.subject.toLowerCase().includes(q) ||
          r.text.toLowerCase().includes(q) ||
          (r.topic ?? "").toLowerCase().includes(q)
        );
      })
      .sort((a, b) => (b.date ?? "").localeCompare(a.date ?? ""));
  }, [remarks, query, filter]);

  const submit = async () => {
    if (!subject.trim() || !text.trim()) return;
    try {
      await api("/api/v1/remarks", {
        method: "POST",
        body: JSON.stringify({
          subject: subject.trim(),
          text: text.trim(),
          topic: topic.trim(),
        }),
      });
      setAddOpen(false);
      setSubject("");
      setText("");
      setTopic("");
      onReload();
    } catch (err) {
      onToast(err instanceof Error ? err.message : ru ? "Ошибка" : "Error", "error");
    }
  };

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2.5">
          <h1 className="text-2xl font-bold tracking-tight">
            {ru ? "Замечания" : "Remarks"}
          </h1>
          <span className="badge bg-[var(--warn-soft)] text-[var(--warn)] tabular-nums">
            ! {remarks.length}
          </span>
        </div>
        <button
          type="button"
          className="btn btn-primary !py-1.5 !text-xs"
          onClick={() => setAddOpen(true)}
        >
          <Plus className="h-3.5 w-3.5" />
          {ru ? "Добавить замечание" : "Add remark"}
        </button>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <div className="relative flex-1 min-w-[200px]">
          <Search className="pointer-events-none absolute top-1/2 left-3 h-3.5 w-3.5 -translate-y-1/2 text-[var(--muted)]" />
          <input
            className="input !pl-8 !py-1.5 !text-xs"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder={ru ? "Поиск по предмету, тексту или теме…" : "Search subject, text, or topic…"}
          />
        </div>
        <div className="flex rounded-xl bg-[var(--surface-2)] p-1 text-xs">
          {(["all", "active", "resolved"] as const).map((k) => (
            <button
              key={k}
              type="button"
              onClick={() => setFilter(k)}
              className={`rounded-lg px-3 py-1 font-medium ${
                filter === k ? "bg-[var(--surface)] shadow-sm" : "text-[var(--muted)]"
              }`}
            >
              {k === "all"
                ? ru
                  ? "Все"
                  : "All"
                : k === "active"
                  ? ru
                    ? "Актуальные"
                    : "Active"
                  : ru
                    ? "Закрытые"
                    : "Resolved"}
            </button>
          ))}
        </div>
      </div>

      <p className="text-xs text-[var(--muted)]">
        {ru
          ? "Замечания (!) никогда не влияют на средний балл, GPA и калькулятор «Что если»."
          : "Remarks (!) never affect your average, GPA, or What-If calculator."}
      </p>

      {filtered.length === 0 ? (
        <EmptyState
          icon={<AlertCircle className="h-6 w-6" />}
          title={ru ? "Замечаний нет" : "No remarks"}
          description={ru ? "Отличная работа!" : "All clear!"}
        />
      ) : (
        <div className="card divide-y divide-[var(--border)]">
          {filtered.map((r) => (
            <div key={r.id} className="flex items-start justify-between gap-3 px-4 py-3.5">
              <div className="min-w-0 space-y-1">
                <div className="flex flex-wrap items-center gap-2 text-sm">
                  <span className="badge bg-[var(--warn-soft)] text-[var(--warn)]">!</span>
                  <span className="font-semibold">{r.subject}</span>
                  <span className="text-xs text-[var(--muted)] tabular-nums">
                    {(r.date ?? "").slice(0, 10)}
                  </span>
                  {r.topic && (
                    <span className="text-xs text-[var(--muted)]">• {r.topic}</span>
                  )}
                </div>
                <div className={`text-sm leading-relaxed selectable ${r.resolved ? "opacity-50 line-through" : ""}`}>
                  {r.text}
                </div>
              </div>
              <div className="flex shrink-0 items-center gap-1">
                <button
                  type="button"
                  className="btn btn-ghost !p-1.5"
                  title={ru ? "Отметить разобранным" : "Toggle resolved"}
                  onClick={async () => {
                    await api(`/api/v1/remarks/${r.id}/toggle`, { method: "POST" }).catch(() => {});
                    onReload();
                  }}
                >
                  <Check className="h-4 w-4" />
                </button>
                <button
                  type="button"
                  className="btn btn-ghost !p-1.5 text-[var(--danger)]"
                  title={ru ? "Удалить" : "Delete"}
                  onClick={async () => {
                    await api(`/api/v1/remarks/${r.id}`, { method: "DELETE" }).catch(() => {});
                    onReload();
                  }}
                >
                  <Trash2 className="h-4 w-4" />
                </button>
              </div>
            </div>
          ))}
        </div>
      )}

      <Modal
        open={addOpen}
        title={ru ? "Добавить замечание" : "Add remark"}
        onClose={() => setAddOpen(false)}
      >
        <div className="space-y-3">
          <input
            className="input"
            value={subject}
            onChange={(e) => setSubject(e.target.value)}
            placeholder={ru ? "Предмет" : "Subject"}
          />
          <input
            className="input"
            value={topic}
            onChange={(e) => setTopic(e.target.value)}
            placeholder={ru ? "Тема урока (необязательно)" : "Lesson topic (optional)"}
          />
          <textarea
            className="input min-h-24"
            value={text}
            onChange={(e) => setText(e.target.value)}
            placeholder={ru ? "Текст замечания" : "Remark text"}
          />
          <div className="flex justify-end gap-2">
            <button type="button" className="btn btn-ghost" onClick={() => setAddOpen(false)}>
              {ru ? "Отмена" : "Cancel"}
            </button>
            <button type="button" className="btn btn-primary" onClick={() => void submit()}>
              {ru ? "Сохранить" : "Save"}
            </button>
          </div>
        </div>
      </Modal>
    </div>
  );
}
