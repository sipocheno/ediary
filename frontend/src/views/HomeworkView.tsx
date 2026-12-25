import { useMemo, useState, type ReactNode } from "react";
import { Check, CheckSquare, ExternalLink, Paperclip, Plus, Trash2 } from "lucide-react";
import { api } from "../api/client";
import type { Catalog } from "../i18n/catalog";
import { groupHomeworks } from "../utils/grades";
import { EmptyState, Modal } from "../components/Modal";

export interface HomeworkItem {
  id: number;
  subject: string;
  task: string;
  due_date: string;
  done: boolean;
  priority?: boolean;
  link?: string;
  notes?: string;
  subtasks?: Array<{ id: number; title: string; done: boolean }>;
}

export interface HWAttachmentItem {
  id: number;
  hw_id: number;
  name: string;
  mime_type: string;
  size_bytes: number;
  source?: string;
}

function toLocalISO(d: Date): string {
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, "0");
  const day = String(d.getDate()).padStart(2, "0");
  return `${y}-${m}-${day}`;
}

export function HomeworkView({
  tr,
  items,
  onReload,
  onToggleHW,
  onToast,
}: {
  tr: Catalog;
  items: HomeworkItem[];
  onReload: () => void;
  onToggleHW: (id: number) => void;
  onToast: (msg: string, tone?: "default" | "ok" | "error") => void;
}) {
  const [addOpen, setAddOpen] = useState(false);
  const [subject, setSubject] = useState("");
  const [task, setTask] = useState("");
  const [dueDate, setDueDate] = useState(() => {
    const d = new Date();
    d.setDate(d.getDate() + 1);
    return toLocalISO(d);
  });
  const [notesModal, setNotesModal] = useState<{ id: number; subject: string; notes: string } | null>(null);
  const [attModal, setAttModal] = useState<{ id: number; subject: string } | null>(null);
  const [attachments, setAttachments] = useState<HWAttachmentItem[]>([]);
  const [previewAtt, setPreviewAtt] = useState<HWAttachmentItem | null>(null);

  const openAttachments = async (id: number, subjectName: string) => {
    setAttModal({ id, subject: subjectName });
    try {
      const res = await api<{ items: HWAttachmentItem[] }>(`/api/v1/homeworks/${id}/attachments`);
      setAttachments(res.items ?? []);
    } catch {
      setAttachments([]);
    }
  };

  const uploadAttachment = (file: File) => {
    if (!attModal) return;
    if (file.size > 15 * 1024 * 1024) {
      onToast(tr.homework.fileTooLarge, "error");
      return;
    }
    const reader = new FileReader();
    reader.onload = async () => {
      const result = typeof reader.result === "string" ? reader.result : "";
      const b64 = result.includes(",") ? result.split(",")[1] : result;
      try {
        await api(`/api/v1/homeworks/${attModal.id}/attachments`, {
          method: "POST",
          body: JSON.stringify({
            name: file.name,
            mime_type: file.type || "application/octet-stream",
            data_b64: b64,
          }),
        });
        await openAttachments(attModal.id, attModal.subject);
      } catch (err) {
        onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
      }
    };
    reader.readAsDataURL(file);
  };

  const groups = useMemo(() => {
    const today = new Date();
    const tomorrow = new Date(today);
    tomorrow.setDate(tomorrow.getDate() + 1);
    return groupHomeworks(items, toLocalISO(today), toLocalISO(tomorrow));
  }, [items]);

  const submitHW = async () => {
    if (!subject.trim() || !task.trim()) return;
    try {
      await api("/api/v1/homeworks", {
        method: "POST",
        body: JSON.stringify({
          subject: subject.trim(),
          task: task.trim(),
          due_date: dueDate,
        }),
      });
      setAddOpen(false);
      setSubject("");
      setTask("");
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
          {list.map((hw) => (
            <div key={hw.id} className="flex items-start gap-3 p-4">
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
                <div className={`mt-0.5 text-sm ${hw.done ? "line-through opacity-55" : ""}`}>
                  {hw.task}
                </div>
                {hw.subtasks && hw.subtasks.length > 0 && (
                  <ul className="mt-2 space-y-1 pl-1">
                    {hw.subtasks.map((st) => (
                      <li key={st.id} className="text-xs text-[var(--muted)]">
                        {st.done ? "✓" : "○"} {st.title}
                      </li>
                    ))}
                  </ul>
                )}
                {hw.notes && (
                  <p className="mt-1.5 rounded-lg bg-[var(--surface-2)]/70 px-2.5 py-1.5 text-xs text-[var(--muted)]">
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
                    className="inline-flex items-center gap-1 text-xs text-[var(--muted)] hover:text-[var(--text)]"
                    onClick={() => void openAttachments(hw.id, hw.subject)}
                  >
                    <Paperclip className="h-3 w-3" />
                    {tr.homework.attachments}
                  </button>
                </div>
              </div>
            </div>
          ))}
        </div>
      </section>
    );
  };

  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between gap-3">
        <h1 className="text-2xl font-bold tracking-tight">{tr.homework.title}</h1>
        <button
          type="button"
          className="btn btn-primary !py-1.5 !text-xs"
          onClick={() => setAddOpen(true)}
        >
          <Plus className="h-3.5 w-3.5" />
          {tr.homework.addHW}
        </button>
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
        }}
      >
        {attModal && (
          <div className="space-y-3">
            <label className="btn btn-secondary w-full cursor-pointer justify-center !text-xs">
              <Paperclip className="h-3.5 w-3.5" />
              {tr.homework.attachFile}
              <input
                type="file"
                className="hidden"
                onChange={(e) => {
                  const file = e.target.files?.[0];
                  if (file) uploadAttachment(file);
                  e.target.value = "";
                }}
              />
            </label>
            {attachments.length === 0 ? (
              <p className="py-3 text-center text-xs text-[var(--muted)]">
                {tr.homework.noAttachments}
              </p>
            ) : (
              <div className="divide-y divide-[var(--border)] rounded-xl border border-[var(--border)]">
                {attachments.map((att) => (
                  <div key={att.id} className="flex items-center justify-between gap-2 px-3 py-2 text-xs">
                    <div className="min-w-0">
                      <div className="truncate font-medium">{att.name}</div>
                      <div className="text-[var(--muted)] tabular-nums">
                        {(att.size_bytes / 1024).toFixed(1)} KB
                      </div>
                    </div>
                    <div className="flex shrink-0 items-center gap-1">
                      {(att.mime_type.startsWith("image/") || att.mime_type === "application/pdf") && (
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
                            await openAttachments(attModal.id, attModal.subject);
                          } catch (err) {
                            onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
                          }
                        }}
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            )}
            {previewAtt && (
              <div className="overflow-hidden rounded-xl border border-[var(--border)] bg-[var(--surface-2)]">
                {previewAtt.mime_type.startsWith("image/") ? (
                  <img
                    src={`/api/v1/attachments/${previewAtt.id}`}
                    alt={previewAtt.name}
                    className="max-h-72 w-full object-contain"
                  />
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

      <Modal open={addOpen} title={tr.homework.addHW} onClose={() => setAddOpen(false)}>
        <div className="space-y-3">
          <div>
            <label className="text-xs text-[var(--muted)]">{tr.grades.subject}</label>
            <input
              className="input mt-1"
              value={subject}
              onChange={(e) => setSubject(e.target.value)}
            />
          </div>
          <div>
            <label className="text-xs text-[var(--muted)]">{tr.homework.task}</label>
            <textarea
              className="input mt-1 min-h-20"
              value={task}
              onChange={(e) => setTask(e.target.value)}
            />
          </div>
          <div>
            <label className="text-xs text-[var(--muted)]">{tr.homework.dueDate}</label>
            <input
              type="date"
              className="input mt-1 tabular-nums"
              value={dueDate}
              onChange={(e) => setDueDate(e.target.value)}
            />
          </div>
          <div className="flex justify-end gap-2 pt-2">
            <button type="button" className="btn btn-ghost" onClick={() => setAddOpen(false)}>
              {tr.cancel}
            </button>
            <button type="button" className="btn btn-primary" onClick={submitHW}>
              {tr.save}
            </button>
          </div>
        </div>
      </Modal>
    </div>
  );
}
