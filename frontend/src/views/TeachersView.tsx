import { useEffect, useMemo, useState } from "react";
import { AlertCircle, CheckSquare, GraduationCap, MapPin, Pencil, Search, UserRound, Users, X } from "lucide-react";
import { api } from "../api/client";
import type { Lang } from "../i18n/catalog";
import { computeWeightedAverage, type GradeItem } from "../utils/grades";
import type { LessonItem } from "./ScheduleView";

interface SubjectRow {
  id: number;
  name: string;
  teacher?: string;
  credits?: number;
  target_grade_100?: number;
  syllabus_mode?: string;
  category_weights?: Record<string, number>;
  drop_lowest?: number;
  notes?: string;
}

export function TeachersView({
  lang,
  grades,
  lessons = [],
  onOpenTab,
  onReload,
  onToast,
}: {
  lang: Lang;
  grades: GradeItem[];
  lessons?: LessonItem[];
  onOpenTab?: (tab: "grades" | "homework" | "remarks") => void;
  onReload: () => void;
  onToast: (msg: string, tone?: "default" | "ok" | "error") => void;
}) {
  const ru = lang === "ru";
  const [subjects, setSubjects] = useState<SubjectRow[]>([]);
  const [loading, setLoading] = useState(true);
  const [query, setQuery] = useState("");
  const [editing, setEditing] = useState<SubjectRow | null>(null);
  const [teacherDraft, setTeacherDraft] = useState("");
  const [notesDraft, setNotesDraft] = useState("");
  const [saving, setSaving] = useState(false);

  const loadSubjects = async () => {
    try {
      const res = await api<{ subjects?: SubjectRow[] }>("/api/v1/summary");
      setSubjects(res.subjects ?? []);
    } catch {
      // keep previous state on offline/error
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void loadSubjects();
  }, []);

  const roomBySubject = useMemo(() => {
    const map = new Map<string, string>();
    for (const l of lessons) {
      const r = (l.room ?? "").trim();
      if (!r) continue;
      const key = l.subject.trim().toLowerCase();
      if (!map.has(key)) map.set(key, r);
    }
    return map;
  }, [lessons]);

  const statsBySubject = useMemo(() => {
    const map = new Map<string, GradeItem[]>();
    for (const g of grades) {
      if (g.draft || g.value_100 <= 0) continue;
      const key = g.subject.trim().toLowerCase();
      const list = map.get(key) ?? [];
      list.push(g);
      map.set(key, list);
    }
    const out = new Map<string, { avg: string; count: number }>();
    for (const [key, list] of map.entries()) {
      const avg = computeWeightedAverage(list);
      if (avg > 0) {
        out.set(key, { avg: avg.toFixed(2), count: list.length });
      }
    }
    return out;
  }, [grades]);

  const q = query.trim().toLowerCase();

  const { grouped, unassigned } = useMemo(() => {
    const byTeacher = new Map<string, SubjectRow[]>();
    const noTeacher: SubjectRow[] = [];
    for (const s of subjects) {
      const t = (s.teacher ?? "").trim();
      const match =
        !q ||
        s.name.toLowerCase().includes(q) ||
        t.toLowerCase().includes(q) ||
        (s.notes ?? "").toLowerCase().includes(q);
      if (!match) continue;
      if (!t) {
        noTeacher.push(s);
        continue;
      }
      const list = byTeacher.get(t) ?? [];
      list.push(s);
      byTeacher.set(t, list);
    }
    const sorted = Array.from(byTeacher.entries())
      .sort(([a], [b]) => a.localeCompare(b, ru ? "ru" : "en"))
      .map(([teacher, subs]) => ({
        teacher,
        subjects: subs.sort((a, b) => a.name.localeCompare(b.name, ru ? "ru" : "en")),
      }));
    return {
      grouped: sorted,
      unassigned: noTeacher.sort((a, b) => a.name.localeCompare(b.name, ru ? "ru" : "en")),
    };
  }, [subjects, q, ru]);

  const totalWithTeacher = subjects.filter((s) => (s.teacher ?? "").trim().length > 0).length;

  const openEdit = (s: SubjectRow) => {
    setEditing(s);
    setTeacherDraft((s.teacher ?? "").trim());
    setNotesDraft((s.notes ?? "").trim());
  };

  const saveTeacher = async () => {
    if (!editing) return;
    setSaving(true);
    try {
      await api(`/api/v1/subjects/${editing.id}`, {
        method: "PUT",
        body: JSON.stringify({
          teacher: teacherDraft.trim(),
          credits: editing.credits ?? 0,
          target_grade_100: editing.target_grade_100 ?? 0,
          syllabus_mode: editing.syllabus_mode ?? "",
          category_weights: editing.category_weights ?? {},
          drop_lowest: editing.drop_lowest ?? 0,
          notes: notesDraft.trim(),
        }),
      });
      setEditing(null);
      await loadSubjects();
      onReload();
      onToast(ru ? "Сохранено" : "Saved", "ok");
    } catch (err) {
      onToast(
        err instanceof Error ? err.message : ru ? "Не удалось сохранить" : "Save failed",
        "error",
      );
    } finally {
      setSaving(false);
    }
  };

  const formatAvg = (subjectName: string) => statsBySubject.get(subjectName.trim().toLowerCase()) ?? null;

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold tracking-tight">{ru ? "Учителя" : "Teachers"}</h1>
          <p className="mt-1 text-xs text-[var(--muted)]">
            {ru
              ? "Преподаватели, кабинеты, контакты и часы консультаций по каждому предмету."
              : "Teachers, rooms, contacts, and office hours grouped by subject."}
          </p>
        </div>
        <div className="flex items-center gap-2 text-xs text-[var(--muted)] tabular-nums">
          <span className="rounded-md border border-[var(--border)] bg-[var(--surface)] px-2.5 py-1">
            {ru ? "Учителей" : "Teachers"}: <strong className="text-[var(--text)]">{grouped.length}</strong>
          </span>
          <span className="rounded-md border border-[var(--border)] bg-[var(--surface)] px-2.5 py-1">
            {ru ? "Предметов" : "Subjects"}: <strong className="text-[var(--text)]">{totalWithTeacher}/{subjects.length}</strong>
          </span>
        </div>
      </div>

      <div className="relative">
        <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[var(--muted)]" />
        <input
          type="text"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder={ru ? "Поиск по учителю, предмету или заметке..." : "Search teacher, subject, or note..."}
          className="input w-full pl-9"
        />
      </div>

      {loading ? (
        <div className="card p-6 text-center text-sm text-[var(--muted)]">
          {ru ? "Загрузка..." : "Loading..."}
        </div>
      ) : grouped.length === 0 && unassigned.length === 0 ? (
        <div className="card flex flex-col items-center gap-2 p-8 text-center">
          <Users className="h-8 w-8 text-[var(--muted)]" />
          <div className="text-sm font-medium">{ru ? "Учителя не найдены" : "No teachers found"}</div>
          <p className="max-w-md text-xs text-[var(--muted)]">
            {ru
              ? "Синхронизируйте дневник с порталом школы, чтобы загрузить имена учителей автоматически, либо добавьте вручную."
              : "Sync with your school portal to populate teacher names automatically."}
          </p>
        </div>
      ) : (
        <div className="space-y-4">
          {grouped.length > 0 && (
            <div className="grid gap-3 md:grid-cols-2">
              {grouped.map((entry) => (
                <div key={entry.teacher} className="card flex flex-col justify-between p-4">
                  <div>
                    <div className="mb-3 flex items-center gap-2.5">
                      <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-md border border-[var(--border)] bg-[var(--surface-2)] text-[var(--accent)]">
                        <UserRound className="h-4 w-4" />
                      </div>
                      <div className="min-w-0 flex-1">
                        <div className="truncate text-sm font-semibold">{entry.teacher}</div>
                        <div className="text-[11px] text-[var(--muted)]">
                          {entry.subjects.length}{" "}
                          {ru
                            ? entry.subjects.length === 1 ? "предмет" : "предмета"
                            : entry.subjects.length === 1 ? "subject" : "subjects"}
                        </div>
                      </div>
                    </div>
                    <div className="divide-y divide-[var(--border)] border-t border-[var(--border)]">
                      {entry.subjects.map((s) => {
                        const st = formatAvg(s.name);
                        const room = roomBySubject.get(s.name.trim().toLowerCase());
                        return (
                          <div key={s.id} className="space-y-1 py-2 text-xs">
                            <div className="flex items-center justify-between gap-2">
                              <span className="truncate font-medium">{s.name}</span>
                              <div className="flex shrink-0 items-center gap-1.5">
                                {room && (
                                  <span className="inline-flex items-center gap-0.5 rounded bg-[var(--surface-2)] px-1.5 py-0.5 text-[10px] text-[var(--muted)] tabular-nums">
                                    <MapPin className="h-2.5 w-2.5" />
                                    {room}
                                  </span>
                                )}
                                {st && (
                                  <span className="rounded bg-[var(--surface-2)] px-1.5 py-0.5 font-mono text-[11px] text-[var(--muted)] tabular-nums">
                                    {st.avg} ({st.count})
                                  </span>
                                )}
                                <button
                                  type="button"
                                  onClick={() => openEdit(s)}
                                  className="rounded p-1 text-[var(--muted)] hover:bg-[var(--surface-2)] hover:text-[var(--text)]"
                                  title={ru ? "Изменить" : "Edit"}
                                >
                                  <Pencil className="h-3.5 w-3.5" />
                                </button>
                              </div>
                            </div>
                            {s.notes && (
                              <div className="text-[11px] leading-snug text-[var(--muted)]">
                                {s.notes}
                              </div>
                            )}
                          </div>
                        );
                      })}
                    </div>
                  </div>
                  {onOpenTab && (
                    <div className="mt-3 flex flex-wrap gap-1.5 border-t border-[var(--border)] pt-2.5">
                      <button type="button" onClick={() => onOpenTab("grades")} className="btn btn-ghost !px-2 !py-1 !text-[11px]">
                        <GraduationCap className="h-3 w-3" />
                        {ru ? "Оценки" : "Grades"}
                      </button>
                      <button type="button" onClick={() => onOpenTab("homework")} className="btn btn-ghost !px-2 !py-1 !text-[11px]">
                        <CheckSquare className="h-3 w-3" />
                        {ru ? "ДЗ" : "Homework"}
                      </button>
                      <button type="button" onClick={() => onOpenTab("remarks")} className="btn btn-ghost !px-2 !py-1 !text-[11px]">
                        <AlertCircle className="h-3 w-3" />
                        {ru ? "Замечания" : "Remarks"}
                      </button>
                    </div>
                  )}
                </div>
              ))}
            </div>
          )}

          {unassigned.length > 0 && (
            <section className="card p-4">
              <h2 className="mb-2 text-xs font-semibold uppercase tracking-wide text-[var(--muted)]">
                {ru ? "Предметы без указанного учителя" : "Subjects without a teacher"}
              </h2>
              <div className="divide-y divide-[var(--border)]">
                {unassigned.map((s) => {
                  const st = formatAvg(s.name);
                  const room = roomBySubject.get(s.name.trim().toLowerCase());
                  return (
                    <div key={s.id} className="flex items-center justify-between gap-3 py-2 text-xs">
                      <div className="flex min-w-0 items-center gap-2">
                        <span className="truncate font-medium">{s.name}</span>
                        {room && (
                          <span className="shrink-0 rounded bg-[var(--surface-2)] px-1.5 py-0.5 text-[10px] text-[var(--muted)] tabular-nums">
                            {ru ? "каб." : "rm."} {room}
                          </span>
                        )}
                      </div>
                      <div className="flex shrink-0 items-center gap-2">
                        {st && (
                          <span className="rounded bg-[var(--surface-2)] px-1.5 py-0.5 font-mono text-[11px] text-[var(--muted)] tabular-nums">
                            {st.avg}
                          </span>
                        )}
                        <button
                          type="button"
                          onClick={() => openEdit(s)}
                          className="btn btn-secondary !px-2.5 !py-1 !text-[11px]"
                        >
                          {ru ? "Указать" : "Assign"}
                        </button>
                      </div>
                    </div>
                  );
                })}
              </div>
            </section>
          )}
        </div>
      )}

      {editing && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/55 p-4"
          onMouseDown={(e) => {
            if (e.target === e.currentTarget) setEditing(null);
          }}
        >
          <div className="card w-full max-w-sm space-y-4 p-5">
            <div className="flex items-center justify-between">
              <h3 className="text-sm font-semibold">{editing.name}</h3>
              <button
                type="button"
                className="rounded p-1 text-[var(--muted)] hover:bg-[var(--surface-2)]"
                onClick={() => setEditing(null)}
              >
                <X className="h-4 w-4" />
              </button>
            </div>
            <label className="block space-y-1.5 text-xs">
              <span className="text-[var(--muted)]">{ru ? "ФИО учителя" : "Teacher name"}</span>
              <input
                type="text"
                className="input w-full"
                value={teacherDraft}
                onChange={(e) => setTeacherDraft(e.target.value)}
                placeholder={ru ? "Иванова Мария Петровна" : "Jane Smith"}
                autoFocus
              />
            </label>
            <label className="block space-y-1.5 text-xs">
              <span className="text-[var(--muted)]">
                {ru ? "Заметка / контакты / консультации" : "Notes / email / office hours"}
              </span>
              <textarea
                rows={3}
                className="input w-full resize-none"
                value={notesDraft}
                onChange={(e) => setNotesDraft(e.target.value)}
                placeholder={ru ? "Каб. 304, консультации по чт 15:30" : "Room 304, Tue 15:30"}
              />
            </label>
            <div className="flex justify-end gap-2">
              <button type="button" className="btn btn-secondary !text-xs" onClick={() => setEditing(null)}>
                {ru ? "Отмена" : "Cancel"}
              </button>
              <button
                type="button"
                className="btn btn-primary !text-xs"
                disabled={saving}
                onClick={() => void saveTeacher()}
              >
                {saving ? (ru ? "Сохранение..." : "Saving...") : ru ? "Сохранить" : "Save"}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
