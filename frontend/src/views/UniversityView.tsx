import { useCallback, useEffect, useState } from "react";
import { Check, GraduationCap, Plus, Trash2 } from "lucide-react";
import { api } from "../api/client";
import type { Lang } from "../i18n/catalog";
import { EmptyState, Modal } from "../components/Modal";

interface CheckpointDTO {
  id: number;
  title: string;
  kind: string;
  points: number;
  max_points: number;
  due_date?: string;
  completed?: boolean;
  is_retake?: boolean;
}

interface UniSubjectSummary {
  subject_id: number;
  subject: string;
  attestation_type: "exam" | "credit" | "diff_credit";
  credits?: number;
  earned_points: number;
  max_points: number;
  pass_threshold: number;
  good_threshold: number;
  excellent_threshold: number;
  normalized_pct: number;
  admission_pct: number;
  admitted: boolean;
  result_label: string;
  retakes_count: number;
  session_date?: string;
  session_room?: string;
  checkpoints_done: number;
  checkpoints_total: number;
}

interface RawSubjectDTO {
  id: number;
  name: string;
  checkpoints?: CheckpointDTO[];
}

export function UniversityView({
  lang,
  onReload,
  onToast,
}: {
  lang: Lang;
  onReload: () => void;
  onToast: (msg: string, tone?: "default" | "ok" | "error") => void;
}) {
  const ru = lang === "ru";
  const [subjects, setSubjects] = useState<UniSubjectSummary[]>([]);
  const [rawMap, setRawMap] = useState<Map<number, RawSubjectDTO>>(new Map());
  const [selectedId, setSelectedId] = useState<number | null>(null);
  const [loading, setLoading] = useState(true);
  const [addOpen, setAddOpen] = useState(false);
  const [cpTitle, setCpTitle] = useState("");
  const [cpKind, setCpKind] = useState("module");
  const [cpMax, setCpMax] = useState("20");
  const [cpPts, setCpPts] = useState("0");
  const [cpDue, setCpDue] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api<{ subjects?: UniSubjectSummary[]; raw_subjects?: RawSubjectDTO[] }>(
        "/api/v1/university/overview",
      );
      const list = res.subjects ?? [];
      setSubjects(list);
      const m = new Map<number, RawSubjectDTO>();
      for (const rs of res.raw_subjects ?? []) m.set(rs.id, rs);
      setRawMap(m);
      setSelectedId((prev) => (prev && m.has(prev) ? prev : list[0]?.subject_id ?? null));
    } catch {
      setSubjects([]);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const attLabel = (k: string) => {
    if (k === "credit") return ru ? "Зачёт" : "Pass/Fail";
    if (k === "diff_credit") return ru ? "Диф. зачёт" : "Graded credit";
    return ru ? "Экзамен" : "Exam";
  };

  const resultText = (label: string) => {
    if (label === "pass") return ru ? "зачёт" : "pass";
    if (label === "fail") return ru ? "незачёт" : "fail";
    return label;
  };

  const active = subjects.find((s) => s.subject_id === selectedId) ?? null;
  const activeRaw = selectedId ? rawMap.get(selectedId) : undefined;
  const checkpoints = activeRaw?.checkpoints ?? [];

  const updateSubject = async (id: number, patch: Record<string, unknown>) => {
    try {
      await api(`/api/v1/university/subjects/${id}`, {
        method: "PUT",
        body: JSON.stringify(patch),
      });
      await load();
      onReload();
    } catch (err) {
      onToast(err instanceof Error ? err.message : ru ? "Ошибка" : "Error", "error");
    }
  };

  const addCheckpoint = async () => {
    if (!active || !cpTitle.trim()) return;
    try {
      await api(`/api/v1/university/subjects/${active.subject_id}/checkpoints`, {
        method: "POST",
        body: JSON.stringify({
          title: cpTitle.trim(),
          kind: cpKind,
          max_points: Number(cpMax) || 20,
          points: Number(cpPts) || 0,
          due_date: cpDue,
          completed: (Number(cpPts) || 0) > 0,
        }),
      });
      setAddOpen(false);
      setCpTitle("");
      setCpPts("0");
      setCpDue("");
      await load();
      onReload();
    } catch (err) {
      onToast(err instanceof Error ? err.message : ru ? "Ошибка" : "Error", "error");
    }
  };

  if (loading) {
    return <div className="skeleton h-48 w-full" />;
  }

  if (subjects.length === 0) {
    return (
      <EmptyState
        icon={<GraduationCap className="h-5 w-5" />}
        title={ru ? "БРС и сессия" : "BRS & Session"}
        description={
          ru
            ? "Добавьте предметы в Оценках или Расписании, чтобы отслеживать 100-балльный рейтинг, допуск к сессии и пересдачи."
            : "Add disciplines in Grades or Schedule to track 100-point BRS scores, exam admission, and retakes."
        }
      />
    );
  }

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-xl font-semibold tracking-tight">{ru ? "БРС и сессия" : "BRS & Session"}</h1>
        <p className="mt-0.5 text-xs text-[var(--muted)]">
          {ru
            ? "100-балльная балльно-рейтинговая система, контрольные точки, допуск и расписание сессии."
            : "100-point rating system, checkpoints, exam admission, and retake tracking."}
        </p>
      </div>

      {/* Master-detail layout */}
      <div className="grid gap-4 lg:grid-cols-12">
        <div className="card divide-y divide-[var(--border)] overflow-hidden lg:col-span-5">
          {subjects.map((s) => {
            const isSel = s.subject_id === selectedId;
            return (
              <button
                key={s.subject_id}
                type="button"
                onClick={() => setSelectedId(s.subject_id)}
                className={`flex w-full items-center justify-between gap-3 px-4 py-3 text-left transition-colors ${
                  isSel ? "bg-[var(--surface-2)]" : "hover:bg-[var(--surface-2)]/50"
                }`}
              >
                <div className="min-w-0">
                  <div className="truncate text-sm font-medium">{s.subject}</div>
                  <div className="mt-0.5 flex flex-wrap items-center gap-1.5 text-[11px] text-[var(--muted)]">
                    <span>{attLabel(s.attestation_type)}</span>
                    {s.session_date && <span className="font-mono tabular-nums">· {s.session_date}</span>}
                    {s.retakes_count > 0 && (
                      <span className="badge bg-[var(--danger-soft)] text-[var(--danger)] !py-0 !text-[10px]">
                        {ru ? `пересдач: ${s.retakes_count}` : `retakes: ${s.retakes_count}`}
                      </span>
                    )}
                  </div>
                </div>
                <div className="shrink-0 text-right">
                  <div className="font-mono text-sm font-semibold tabular-nums">
                    {s.earned_points.toFixed(0)}/{s.max_points.toFixed(0)}
                  </div>
                  <div className={`text-[11px] font-medium ${s.admitted ? "text-[var(--ok)]" : "text-[var(--warn)]"}`}>
                    {resultText(s.result_label)}
                  </div>
                </div>
              </button>
            );
          })}
        </div>

        {active && (
          <div className="space-y-4 lg:col-span-7">
            <div className="card space-y-4 p-4">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                  <h2 className="text-base font-semibold">{active.subject}</h2>
                  <div className="mt-0.5 text-xs text-[var(--muted)] tabular-nums">
                    {ru ? "Пороги:" : "Cutoffs:"} {active.pass_threshold} / {active.good_threshold} / {active.excellent_threshold}
                  </div>
                </div>
                <span
                  className={`badge ${
                    active.admitted
                      ? "bg-[var(--ok-soft)] text-[var(--ok)]"
                      : "bg-[var(--warn-soft)] text-[var(--warn)]"
                  }`}
                >
                  {active.admitted ? (ru ? "Допуск получен" : "Admitted") : ru ? "Нужны баллы" : "Below pass"}
                </span>
              </div>

              {/* Clean flat admission progress bar */}
              <div className="space-y-1">
                <div className="flex justify-between font-mono text-[11px] text-[var(--muted)] tabular-nums">
                  <span>{active.earned_points.toFixed(1)} / {active.max_points.toFixed(0)}</span>
                  <span>{active.normalized_pct.toFixed(0)}%</span>
                </div>
                <div className="relative h-2 overflow-hidden rounded-sm bg-[var(--surface-2)]">
                  <div
                    className="h-full transition-all"
                    style={{
                      width: `${active.normalized_pct}%`,
                      background: active.admitted ? "var(--ok)" : "var(--accent)",
                    }}
                  />
                  <span
                    className="absolute top-0 h-full w-px bg-[var(--warn)]"
                    style={{ left: `${Math.min(100, (active.pass_threshold / Math.max(1, active.max_points)) * 100)}%` }}
                  />
                </div>
              </div>

              {/* Inline settings */}
              <div className="grid gap-2 border-t border-[var(--border)] pt-3 sm:grid-cols-4">
                <div>
                  <label className="text-[11px] text-[var(--muted)]">{ru ? "Аттестация" : "Type"}</label>
                  <select
                    className="input mt-1 !py-1 !text-xs"
                    value={active.attestation_type}
                    onChange={(e) => void updateSubject(active.subject_id, { attestation_type: e.target.value })}
                  >
                    <option value="exam">{ru ? "Экзамен" : "Exam"}</option>
                    <option value="credit">{ru ? "Зачёт" : "Pass/Fail"}</option>
                    <option value="diff_credit">{ru ? "Диф. зачёт" : "Graded credit"}</option>
                  </select>
                </div>
                <div>
                  <label className="text-[11px] text-[var(--muted)]">{ru ? "Дата сессии" : "Exam date"}</label>
                  <input
                    type="date"
                    className="input mt-1 !py-1 !text-xs tabular-nums"
                    value={active.session_date ?? ""}
                    onChange={(e) => void updateSubject(active.subject_id, { session_date: e.target.value })}
                  />
                </div>
                <div>
                  <label className="text-[11px] text-[var(--muted)]">{ru ? "Аудитория" : "Room"}</label>
                  <input
                    className="input mt-1 !py-1 !text-xs"
                    defaultValue={active.session_room ?? ""}
                    onBlur={(e) => void updateSubject(active.subject_id, { session_room: e.target.value })}
                    placeholder="304"
                  />
                </div>
                <div>
                  <label className="text-[11px] text-[var(--muted)]">{ru ? "Пересдач" : "Retakes"}</label>
                  <input
                    type="number"
                    min={0}
                    max={10}
                    className="input mt-1 !py-1 !text-xs tabular-nums"
                    value={active.retakes_count}
                    onChange={(e) =>
                      void updateSubject(active.subject_id, {
                        retakes_count: Math.max(0, Number(e.target.value) || 0),
                      })
                    }
                  />
                </div>
              </div>
            </div>

            <div className="card overflow-hidden">
              <div className="flex items-center justify-between border-b border-[var(--border)] px-4 py-2.5">
                <span className="text-xs font-medium text-[var(--muted)]">
                  {ru ? "Контрольные точки / модули / лабы" : "Checkpoints / modules / labs"} ({checkpoints.length})
                </span>
                <button
                  type="button"
                  className="btn btn-primary !px-2.5 !py-1 !text-xs"
                  onClick={() => setAddOpen(true)}
                >
                  <Plus className="h-3.5 w-3.5" />
                  {ru ? "Добавить" : "Add"}
                </button>
              </div>
              {checkpoints.length === 0 ? (
                <div className="px-4 py-8 text-center text-xs text-[var(--muted)]">
                  {ru ? "Пока нет контрольных точек." : "No checkpoints added yet."}
                </div>
              ) : (
                <div className="divide-y divide-[var(--border)]">
                  {checkpoints.map((cp) => (
                    <div key={cp.id} className="flex items-center gap-3 px-4 py-2.5 text-xs">
                      <button
                        type="button"
                        onClick={() => {
                          void api(`/api/v1/university/subjects/${active.subject_id}/checkpoints/${cp.id}`, {
                            method: "PUT",
                            body: JSON.stringify({ completed: !cp.completed }),
                          }).then(() => load());
                        }}
                        className={`flex h-4 w-4 shrink-0 items-center justify-center rounded border ${
                          cp.completed
                            ? "border-[var(--ok)] bg-[var(--ok)] text-[var(--accent-text)]"
                            : "border-[var(--border-strong)]"
                        }`}
                      >
                        {cp.completed && <Check className="h-3 w-3" />}
                      </button>
                      <div className="min-w-0 flex-1">
                        <div className="truncate font-medium">{cp.title}</div>
                        <div className="text-[11px] text-[var(--muted)]">
                          {cp.kind}{cp.due_date ? ` · ${cp.due_date}` : ""}
                        </div>
                      </div>
                      <input
                        type="number"
                        step="0.5"
                        min={0}
                        className="input !w-16 !py-1 text-right font-mono !text-xs tabular-nums"
                        defaultValue={cp.points}
                        onBlur={(e) => {
                          const pts = Math.max(0, Number(e.target.value) || 0);
                          void api(`/api/v1/university/subjects/${active.subject_id}/checkpoints/${cp.id}`, {
                            method: "PUT",
                            body: JSON.stringify({ points: pts, completed: pts > 0 || cp.completed }),
                          }).then(() => load());
                        }}
                      />
                      <span className="font-mono text-[var(--muted)] tabular-nums">/{cp.max_points}</span>
                      <button
                        type="button"
                        className="btn btn-ghost !p-1 text-[var(--muted)] hover:text-[var(--danger)]"
                        onClick={() => {
                          void api(`/api/v1/university/subjects/${active.subject_id}/checkpoints/${cp.id}`, {
                            method: "DELETE",
                          }).then(() => load());
                        }}
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    </div>
                  ))}
                </div>
              )}
            </div>
          </div>
        )}
      </div>

      <Modal open={addOpen} title={ru ? "Новая контрольная точка" : "New Checkpoint"} onClose={() => setAddOpen(false)}>
        <div className="space-y-3">
          <div>
            <label className="text-xs text-[var(--muted)]">{ru ? "Название" : "Title"}</label>
            <input className="input mt-1" value={cpTitle} onChange={(e) => setCpTitle(e.target.value)} placeholder={ru ? "Лабораторная работа №1" : "Lab #1"} />
          </div>
          <div className="grid grid-cols-3 gap-2">
            <div>
              <label className="text-xs text-[var(--muted)]">{ru ? "Тип" : "Kind"}</label>
              <select className="input mt-1" value={cpKind} onChange={(e) => setCpKind(e.target.value)}>
                <option value="module">{ru ? "Модуль" : "Module"}</option>
                <option value="lab">{ru ? "Лабораторная" : "Lab"}</option>
                <option value="colloquium">{ru ? "Коллоквиум" : "Colloquium"}</option>
                <option value="quiz">{ru ? "Тест" : "Quiz"}</option>
                <option value="exam">{ru ? "Экзамен" : "Exam"}</option>
              </select>
            </div>
            <div>
              <label className="text-xs text-[var(--muted)]">{ru ? "Баллы" : "Points"}</label>
              <input type="number" step="0.5" className="input mt-1 tabular-nums" value={cpPts} onChange={(e) => setCpPts(e.target.value)} />
            </div>
            <div>
              <label className="text-xs text-[var(--muted)]">{ru ? "Макс." : "Max"}</label>
              <input type="number" step="0.5" className="input mt-1 tabular-nums" value={cpMax} onChange={(e) => setCpMax(e.target.value)} />
            </div>
          </div>
          <div>
            <label className="text-xs text-[var(--muted)]">{ru ? "Дедлайн" : "Due date"}</label>
            <input type="date" className="input mt-1 tabular-nums" value={cpDue} onChange={(e) => setCpDue(e.target.value)} />
          </div>
          <div className="flex justify-end gap-2 pt-2">
            <button type="button" className="btn btn-ghost" onClick={() => setAddOpen(false)}>{ru ? "Отмена" : "Cancel"}</button>
            <button type="button" className="btn btn-primary" onClick={() => void addCheckpoint()}>{ru ? "Сохранить" : "Save"}</button>
          </div>
        </div>
      </Modal>
    </div>
  );
}
