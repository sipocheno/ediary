import { useCallback, useEffect, useState } from "react";
import { AlertCircle, ArrowRight, CalendarDays, GraduationCap, RefreshCw, Users } from "lucide-react";
import { api } from "../api/client";
import type { Lang } from "../i18n/catalog";
import { EmptyState } from "../components/Modal";

interface FamilyCard {
  id: string;
  name: string;
  academic_mode: string;
  overall_avg: number;
  borderline_count: number;
  recent_grades_count: number;
  remarks_count: number;
  missed_lessons: number;
  upcoming_exams: number;
  open_homeworks: number;
  error?: string;
}

interface FamilyFeedItem {
  profile_id: string;
  profile_name: string;
  kind: "grade" | "remark";
  subject: string;
  value: string;
  detail?: string;
  date: string;
}

interface FamilyEventItem {
  profile_id: string;
  profile_name: string;
  kind: "exam" | "homework";
  subject: string;
  title: string;
  due_date: string;
}

export function FamilyView({
  lang,
  onSwitchProfile,
}: {
  lang: Lang;
  onSwitchProfile: (profileId: string) => void;
}) {
  const ru = lang === "ru";
  const [cards, setCards] = useState<FamilyCard[]>([]);
  const [feed, setFeed] = useState<FamilyFeedItem[]>([]);
  const [events, setEvents] = useState<FamilyEventItem[]>([]);
  const [loading, setLoading] = useState(true);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api<{
        profiles?: FamilyCard[];
        feed?: FamilyFeedItem[];
        events?: FamilyEventItem[];
      }>("/api/v1/family/overview");
      setCards(res.profiles ?? []);
      setFeed(res.feed ?? []);
      setEvents(res.events ?? []);
    } catch {
      setCards([]);
      setFeed([]);
      setEvents([]);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  if (loading) {
    return (
      <div className="space-y-3">
        <div className="skeleton h-8 w-44" />
        <div className="grid gap-3 md:grid-cols-2">
          <div className="skeleton h-32" />
          <div className="skeleton h-32" />
        </div>
      </div>
    );
  }

  if (cards.length === 0) {
    return (
      <EmptyState
        icon={<Users className="h-5 w-5" />}
        title={ru ? "Сводный экран «Семья»" : "Family Overview"}
        description={
          ru
            ? "Создайте второй профиль в Настройках → Основное, чтобы видеть оценки и дедлайны всех детей на одном экране."
            : "Create another profile in Settings → General to see grades and deadlines across all students in one place."
        }
      />
    );
  }

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold tracking-tight">{ru ? "Семья" : "Family"}</h1>
          <p className="mt-0.5 text-xs text-[var(--muted)]">
            {ru
              ? "Сводка по всем профилям. Данные каждого ученика хранятся в отдельной базе."
              : "Unified read-only view across isolated student profiles."}
          </p>
        </div>
        <button type="button" className="btn btn-secondary !py-1.5 !text-xs" onClick={() => void load()}>
          <RefreshCw className="h-3.5 w-3.5" />
          {ru ? "Обновить" : "Refresh"}
        </button>
      </div>

      {/* Per-profile summary strip */}
      <div className="grid gap-3 md:grid-cols-2">
        {cards.map((c) => (
          <button
            key={c.id}
            type="button"
            onClick={() => onSwitchProfile(c.id)}
            className="card group flex flex-col gap-3 p-4 text-left transition-colors hover:border-[var(--border-strong)] hover:bg-[var(--surface-2)]/40"
          >
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-2 min-w-0">
                <GraduationCap className="h-4 w-4 shrink-0 text-[var(--accent)]" />
                <span className="truncate font-semibold">{c.name}</span>
                <span className="badge bg-[var(--surface-2)] text-[var(--muted)]">
                  {c.academic_mode === "university" ? (ru ? "Вуз" : "Uni") : ru ? "Школа" : "School"}
                </span>
              </div>
              <ArrowRight className="h-4 w-4 text-[var(--muted)] transition-transform group-hover:translate-x-0.5" />
            </div>

            {c.error ? (
              <div className="text-xs text-[var(--muted)]">
                {ru ? "База недоступна" : "Profile database unavailable"}
              </div>
            ) : (
              <div className="privacy-sensitive grid grid-cols-4 gap-2 border-t border-[var(--border)] pt-3 text-xs">
                <div>
                  <div className="text-[var(--muted)]">{ru ? "Средний" : "Avg"}</div>
                  <div className="mt-0.5 text-base font-semibold tabular-nums">
                    {c.overall_avg > 0 ? c.overall_avg.toFixed(2) : "—"}
                  </div>
                </div>
                <div>
                  <div className="text-[var(--muted)]">{ru ? "На грани" : "At risk"}</div>
                  <div className={`mt-0.5 text-base font-semibold tabular-nums ${c.borderline_count > 0 ? "text-[var(--warn)]" : ""}`}>
                    {c.borderline_count}
                  </div>
                </div>
                <div>
                  <div className="text-[var(--muted)]">{ru ? "Экзам. 7д" : "Exams 7d"}</div>
                  <div className="mt-0.5 text-base font-semibold tabular-nums">{c.upcoming_exams}</div>
                </div>
                <div>
                  <div className="text-[var(--muted)]">{ru ? "Пропуски" : "Missed"}</div>
                  <div className="mt-0.5 text-base font-semibold tabular-nums">{c.missed_lessons}</div>
                </div>
              </div>
            )}
          </button>
        ))}
      </div>

      {/* Master-detail columns: Chronological Feed + Upcoming Events */}
      <div className="grid gap-4 lg:grid-cols-12">
        <section className="card lg:col-span-7 overflow-hidden">
          <div className="flex items-center justify-between border-b border-[var(--border)] px-4 py-2.5 text-xs font-medium text-[var(--muted)]">
            <span>{ru ? "Лента оценок и замечаний (14 дней)" : "Recent grades & remarks (14 days)"}</span>
            <span className="tabular-nums">{feed.length}</span>
          </div>
          {feed.length === 0 ? (
            <div className="px-4 py-8 text-center text-xs text-[var(--muted)]">
              {ru ? "Новых записей за последние 14 дней нет." : "No new entries in the last 14 days."}
            </div>
          ) : (
            <div className="divide-y divide-[var(--border)]">
              {feed.map((it, idx) => (
                <button
                  key={`${it.profile_id}-${it.date}-${idx}`}
                  type="button"
                  onClick={() => onSwitchProfile(it.profile_id)}
                  className="flex w-full items-center gap-3 px-4 py-2.5 text-left text-xs hover:bg-[var(--surface-2)]/50"
                >
                  <span
                    className={`privacy-sensitive inline-flex h-6 min-w-6 items-center justify-center rounded px-1.5 font-semibold tabular-nums ${
                      it.kind === "remark"
                        ? "bg-[var(--warn-soft)] text-[var(--warn)]"
                        : "bg-[var(--accent-soft)] text-[var(--accent)]"
                    }`}
                  >
                    {it.kind === "remark" ? <AlertCircle className="h-3.5 w-3.5" /> : it.value}
                  </span>
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-2">
                      <span className="truncate font-medium text-[var(--text)]">{it.subject}</span>
                      <span className="badge bg-[var(--surface-2)] text-[var(--muted)] !py-0 !text-[10px]">
                        {it.profile_name}
                      </span>
                    </div>
                    {it.detail && (
                      <div className="truncate text-[11px] text-[var(--muted)]">{it.detail}</div>
                    )}
                  </div>
                  <span className="shrink-0 font-mono text-[11px] text-[var(--muted)] tabular-nums">
                    {it.date.slice(5)}
                  </span>
                </button>
              ))}
            </div>
          )}
        </section>

        <section className="card lg:col-span-5 overflow-hidden">
          <div className="flex items-center justify-between border-b border-[var(--border)] px-4 py-2.5 text-xs font-medium text-[var(--muted)]">
            <span className="inline-flex items-center gap-1.5">
              <CalendarDays className="h-3.5 w-3.5" />
              {ru ? "Ближайшие контрольные и ДЗ (7 дн.)" : "Upcoming exams & HW (7 days)"}
            </span>
            <span className="tabular-nums">{events.length}</span>
          </div>
          {events.length === 0 ? (
            <div className="px-4 py-8 text-center text-xs text-[var(--muted)]">
              {ru ? "На ближайшую неделю ничего срочного нет." : "Nothing urgent in the next 7 days."}
            </div>
          ) : (
            <div className="divide-y divide-[var(--border)]">
              {events.map((ev, idx) => (
                <button
                  key={`${ev.profile_id}-${ev.due_date}-${idx}`}
                  type="button"
                  onClick={() => onSwitchProfile(ev.profile_id)}
                  className="flex w-full items-start gap-3 px-4 py-2.5 text-left text-xs hover:bg-[var(--surface-2)]/50"
                >
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-1.5">
                      <span
                        className={`badge !py-0 !text-[10px] ${
                          ev.kind === "exam"
                            ? "bg-[var(--danger-soft)] text-[var(--danger)]"
                            : "bg-[var(--surface-2)] text-[var(--muted)]"
                        }`}
                      >
                        {ev.kind === "exam" ? (ru ? "К/р" : "Exam") : ru ? "ДЗ" : "HW"}
                      </span>
                      <span className="truncate font-medium">{ev.subject}</span>
                      <span className="text-[10px] text-[var(--muted)]">· {ev.profile_name}</span>
                    </div>
                    <div className="mt-0.5 truncate text-[11px] text-[var(--muted)]">{ev.title}</div>
                  </div>
                  <span className="shrink-0 font-mono text-[11px] text-[var(--muted)] tabular-nums">
                    {ev.due_date.slice(5)}
                  </span>
                </button>
              ))}
            </div>
          )}
        </section>
      </div>
    </div>
  );
}
