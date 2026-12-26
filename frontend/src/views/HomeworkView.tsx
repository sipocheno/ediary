import { useEffect, useMemo, useState, type ClipboardEvent, type DragEvent, type ReactNode } from "react";
import { Check, CheckSquare, ExternalLink, Paperclip, Plus, Trash2, Upload, X } from "lucide-react";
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

interface PendingUpload {
  file: File;
  previewUrl?: string;
}

const MAX_FILE_BYTES = 15 * 1024 * 1024;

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
  const [pendingFiles, setPendingFiles] = useState<PendingUpload[]>([]);
  const [addDragActive, setAddDragActive] = useState(false);

  const [notesModal, setNotesModal] = useState<{ id: number; subject: string; notes: string } | null>(null);
  const [attModal, setAttModal] = useState<{ id: number; subject: string } | null>(null);
  const [attachments, setAttachments] = useState<HWAttachmentItem[]>([]);
  const [previewAtt, setPreviewAtt] = useState<HWAttachmentItem | null>(null);
  const [attDragActive, setAttDragActive] = useState(false);
  const [cardDragId, setCardDragId] = useState<number | null>(null);

  useEffect(() => {
    return () => {
      for (const pf of pendingFiles) {
        if (pf.previewUrl) URL.revokeObjectURL(pf.previewUrl);
      }
    };
  }, [pendingFiles]);

  const openAttachments = async (id: number, subjectName: string) => {
    setAttModal({ id, subject: subjectName });
    try {
      const res = await api<{ items: HWAttachmentItem[] }>(`/api/v1/homeworks/${id}/attachments`);
      setAttachments(res.items ?? []);
    } catch {
      setAttachments([]);
    }
  };

  const uploadAttachmentTo = async (hwId: number, file: File) => {
    if (file.size > MAX_FILE_BYTES) {
      onToast(tr.homework.fileTooLarge, "error");
      return false;
    }
    try {
      const b64 = await readFileBase64(file);
      await api(`/api/v1/homeworks/${hwId}/attachments`, {
        method: "POST",
        body: JSON.stringify({
          name: file.name || `file-${Date.now()}`,
          mime_type: file.type || "application/octet-stream",
          data_b64: b64,
        }),
      });
      return true;
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
      return false;
    }
  };

  const uploadManyTo = async (hwId: number, subjectName: string, files: File[], openAfter = false) => {
    if (files.length === 0) return;
    let okCount = 0;
    for (const f of files) {
      if (await uploadAttachmentTo(hwId, f)) okCount++;
    }
    if (okCount > 0) {
      onToast(`${tr.homework.attachments}: +${okCount}`, "ok");
      if (openAfter || attModal?.id === hwId) {
        await openAttachments(hwId, subjectName);
      }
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
        void uploadManyTo(attModal.id, attModal.subject, files, true);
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
      if (created?.id && pendingFiles.length > 0) {
        for (const pf of pendingFiles) {
          await uploadAttachmentTo(created.id, pf.file);
        }
      }
      setAddOpen(false);
      setSubject("");
      setTask("");
      clearPending();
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
      void uploadManyTo(hw.id, hw.subject, files, true);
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
          {list.map((hw) => {
            const isDraggingOver = cardDragId === hw.id;
            return (
              <div
                key={hw.id}
                data-hw-card={hw.id}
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
                      className="inline-flex items-center gap-1 text-xs text-[var(--muted)] hover:text-[var(--text)]"
                      onClick={() => void openAttachments(hw.id, hw.subject)}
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
                void uploadManyTo(attModal.id, attModal.subject, files, true);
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
                  void uploadManyTo(attModal.id, attModal.subject, files, true);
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
                    void uploadManyTo(attModal.id, attModal.subject, files, true);
                  }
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

          <div
            className={`rounded-xl border border-dashed p-3 transition-colors ${
              addDragActive
                ? "border-[var(--accent)] bg-[var(--accent-soft)]/50"
                : "border-[var(--border)] bg-[var(--surface-2)]/30"
            }`}
          >
            <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
              <span className="text-[var(--muted)]">{tr.homework.dropOrPasteHint}</span>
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
    </div>
  );
}
