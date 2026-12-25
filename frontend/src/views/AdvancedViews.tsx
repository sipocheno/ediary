import { useCallback, useEffect, useRef, useState } from "react";
import {
  BarChart3,
  BookMarked,
  CalendarRange,
  ClipboardList,
  GraduationCap,
  History,
  Layers,
  RotateCcw,
  Sparkles,
  Timer,
  Trash2,
  Undo2,
} from "lucide-react";
import { api } from "../api/client";
import type { Catalog } from "../i18n/catalog";
import { formatAvg } from "../utils/grades";
import { EmptyState } from "../components/Modal";
import type { RemarkItem } from "./GradesView";

interface SubjectStatDTO {
  subject: string;
  average: number;
  count: number;
  period_grade_100?: number;
  avg_weight?: number;
  min_100?: number;
  max_100?: number;
}

interface PrepTrackDTO {
  id: number;
  subject: string;
  title: string;
  exam_type: string;
  target_score?: number;
  max_score?: number;
  topics?: Array<{ id: number; title: string; status?: string }>;
  mocks?: Array<{ id: number; score: number; date?: string }>;
}

interface ExamDTO {
  id: number;
  subject?: string;
  title?: string;
  date?: string;
  kind?: string;
  room?: string;
}

interface PlanBlockDTO {
  subject?: string;
  title?: string;
  minutes?: number;
  kind?: string;
}

interface PlanDayDTO {
  date: string;
  is_today?: boolean;
  is_rest_day?: boolean;
  is_holiday?: boolean;
  holiday_name?: string;
  lessons_count?: number;
  planned_min?: number;
  capacity_min?: number;
  blocks?: PlanBlockDTO[];
}

interface AttendanceRecordDTO {
  id: number;
  subject: string;
  kind: string;
  lessons?: number;
  reason?: string;
  date?: string;
}

interface AttendanceSummaryDTO {
  total_records?: number;
  total_lessons?: number;
  absent_lessons?: number;
  sick_lessons?: number;
  excused_lessons?: number;
  late_count?: number;
}

interface HistoryEntryDTO {
  id: number;
  origin: string;
  label: string;
  created_at: string;
}

export function AdvancedView({
  view,
  tr,
  remarks = [],
  onReload,
  onToast,
}: {
  view: string;
  tr: Catalog;
  remarks?: RemarkItem[];
  onReload: () => void;
  onToast: (msg: string, tone?: "default" | "ok" | "error") => void;
}) {
  const [data, setData] = useState<unknown>(null);
  const [loading, setLoading] = useState(true);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [showAnswer, setShowAnswer] = useState(false);
  const [presets, setPresets] = useState<
    Array<{ id: string; exam_type: string; subject: string; title: string; max_primary: number; max_secondary: number }>
  >([]);
  const reqSeq = useRef(0);

  const load = useCallback(async () => {
    const seq = ++reqSeq.current;
    setLoading(true);
    setErrorMsg(null);
    setShowAnswer(false);
    const endpointMap: Record<string, string> = {
      analytics: "/api/v1/stats",
      planner: "/api/v1/plan/week",
      focus: "/api/v1/focus",
      exams: "/api/v1/exams",
      cards: "/api/v1/review",
      reading: "/api/v1/reading",
      weekly: "/api/v1/review/weekly",
      wrapped: "/api/v1/wrapped",
      attendance: "/api/v1/attendance",
      history: "/api/v1/history",
    };
    const ep = endpointMap[view];
    if (!ep) {
      setLoading(false);
      return;
    }
    try {
      const res = await api(ep);
      if (seq !== reqSeq.current) return;
      setData(res);
      if (view === "exams") {
        api<{ presets?: typeof presets }>("/api/v1/exams/presets")
          .then((r) => {
            if (seq === reqSeq.current) {
              setPresets(Array.isArray(r.presets) ? r.presets : []);
            }
          })
          .catch(() => {});
      }
    } catch (err) {
      if (seq !== reqSeq.current) return;
      setData(null);
      setErrorMsg(err instanceof Error ? err.message : tr.errors.generic);
    } finally {
      if (seq === reqSeq.current) {
        setLoading(false);
      }
    }
  }, [view, tr.errors.generic]);

  useEffect(() => {
    void load();
  }, [load]);

  if (loading) {
    return (
      <div className="space-y-3">
        <div className="skeleton h-8 w-48" />
        <div className="skeleton h-32 w-full" />
        <div className="skeleton h-32 w-full" />
      </div>
    );
  }

  if (errorMsg) {
    return (
      <EmptyState
        icon={<ClipboardList className="h-6 w-6" />}
        title={tr.errors.generic}
        description={errorMsg}
        action={
          <button type="button" className="btn btn-primary" onClick={() => void load()}>
            {tr.retry}
          </button>
        }
      />
    );
  }

  const d = data && typeof data === "object" ? (data as Record<string, unknown>) : {};

  if (view === "analytics") {
    const stats = Array.isArray(d.stats) ? (d.stats as SubjectStatDTO[]) : [];
    const categories = Array.isArray(d.categories)
      ? (d.categories as Array<{ category: string; count: number; average: number; weight_share_pct: number }>)
      : [];
    const weekly = Array.isArray(d.weekly)
      ? (d.weekly as Array<{ week_key?: string; label?: string; week_start?: string; week_avg?: number; avg?: number; average?: number; grade_count?: number }>)
      : [];
    const compare = Array.isArray(d.compare)
      ? (d.compare as Array<{ subject: string; avg_a: number; avg_b: number; delta: number; has_a: boolean; has_b: boolean }>)
      : [];
    const cmpA = typeof d.compare_a === "string" ? d.compare_a : "A";
    const cmpB = typeof d.compare_b === "string" ? d.compare_b : "B";
    const scaleMax = 5;
    const totalGrades = stats.reduce((acc, s) => acc + (s.count ?? 0), 0);
    const overallAvg =
      stats.length > 0
        ? stats.reduce((acc, s) => acc + (s.average ?? 0), 0) / stats.length
        : 0;
    const best = stats.length > 0
      ? stats.reduce((a, b) => ((b.average ?? 0) > (a.average ?? 0) ? b : a), stats[0])
      : null;
    const avgHeavy =
      stats.length > 0
        ? Math.round(
            stats.reduce(
              (acc, s) => acc + ((s as { heavy_weight_pct?: number }).heavy_weight_pct ?? 0),
              0,
            ) / stats.length,
          )
        : 0;
    return (
      <div className="space-y-5">
        <h1 className="text-2xl font-bold tracking-tight">{tr.nav.analytics}</h1>
        {stats.length === 0 ? (
          <EmptyState
            icon={<BarChart3 className="h-6 w-6" />}
            title={tr.advanced.emptyTitle}
            description={tr.advanced.emptyDesc}
          />
        ) : (
          <>
            <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
              <div className="card p-4">
                <div className="text-xs text-[var(--muted)]">{tr.advanced.analyticsOverall}</div>
                <div className="mt-1 text-2xl font-bold tabular-nums">{formatAvg(overallAvg)}</div>
              </div>
              <div className="card p-4">
                <div className="text-xs text-[var(--muted)]">{tr.advanced.analyticsGradesCount}</div>
                <div className="mt-1 text-2xl font-bold tabular-nums">{totalGrades}</div>
              </div>
              <div className="card p-4">
                <div className="text-xs text-[var(--muted)]">{tr.advanced.analyticsSubjectsCount}</div>
                <div className="mt-1 text-2xl font-bold tabular-nums">{stats.length}</div>
              </div>
              <div className="card p-4">
                <div className="text-xs text-[var(--muted)]">{tr.advanced.analyticsHeavyPct}</div>
                <div className="mt-1 text-2xl font-bold tabular-nums">{avgHeavy}%</div>
              </div>
            </div>

            {best && (
              <div className="card flex items-center justify-between gap-3 p-4 text-sm">
                <span className="text-[var(--muted)]">{tr.advanced.analyticsBest}</span>
                <span className="font-semibold">
                  {best.subject}{" "}
                  <span className="ml-1 badge bg-[var(--ok-soft)] text-[var(--ok)] tabular-nums">
                    {formatAvg(best.average ?? 0)}
                  </span>
                </span>
              </div>
            )}

            <div className="card overflow-x-auto">
              <table className="w-full min-w-[540px] text-sm">
                <thead>
                  <tr className="border-b border-[var(--border)] text-left text-xs text-[var(--muted)]">
                    <th className="px-4 py-2.5 font-medium">{tr.grades.subject}</th>
                    <th className="px-3 py-2.5 font-medium" />
                    <th className="px-3 py-2.5 text-center font-medium">{tr.grades.marks}</th>
                    <th className="px-3 py-2.5 text-center font-medium">{tr.advanced.analyticsMinMax}</th>
                    <th className="px-3 py-2.5 text-center font-medium">{tr.advanced.analyticsAvgWeight}</th>
                    <th className="px-4 py-2.5 text-right font-medium">{tr.grades.average}</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[var(--border)]">
                  {stats
                    .slice()
                    .sort((a, b) => (b.average ?? 0) - (a.average ?? 0))
                    .map((s) => (
                      <tr key={s.subject}>
                        <td className="px-4 py-2.5 font-medium">{s.subject}</td>
                        <td className="w-36 px-3 py-2.5">
                          <div className="h-2 overflow-hidden rounded-full bg-[var(--surface-2)]">
                            <div
                              className="h-full rounded-full bg-[var(--accent)]"
                              style={{
                                width: `${Math.min(100, Math.max(0, ((s.average ?? 0) / scaleMax) * 100))}%`,
                              }}
                            />
                          </div>
                        </td>
                        <td className="px-3 py-2.5 text-center text-xs text-[var(--muted)] tabular-nums">
                          {s.count}
                        </td>
                        <td className="px-3 py-2.5 text-center text-xs text-[var(--muted)] tabular-nums">
                          {s.min_100 && s.max_100
                            ? `${(s.min_100 / 100).toFixed(0)}–${(s.max_100 / 100).toFixed(0)}`
                            : "—"}
                        </td>
                        <td className="px-3 py-2.5 text-center text-xs text-[var(--muted)] tabular-nums">
                          {typeof s.avg_weight === "number" ? `×${s.avg_weight.toFixed(2)}` : "—"}
                        </td>
                        <td className="px-4 py-2.5 text-right font-bold tabular-nums">
                          {formatAvg(s.average ?? 0)}
                        </td>
                      </tr>
                    ))}
                </tbody>
              </table>
            </div>

            {categories.length > 0 && (
              <div className="card space-y-2 p-4">
                <h2 className="text-sm font-semibold">{tr.advanced.analyticsCategories}</h2>
                <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
                  {categories.map((c) => (
                    <div
                      key={c.category}
                      className="flex items-center justify-between rounded-xl bg-[var(--surface-2)]/60 px-3 py-2 text-xs"
                    >
                      <div>
                        <div className="font-medium capitalize">{c.category}</div>
                        <div className="text-[var(--muted)] tabular-nums">
                          {c.count} • {c.weight_share_pct}%
                        </div>
                      </div>
                      <span className="text-sm font-bold tabular-nums">{formatAvg(c.average ?? 0)}</span>
                    </div>
                  ))}
                </div>
              </div>
            )}

            {weekly.length > 0 && (
              <div className="card space-y-3 p-4">
                <h2 className="text-sm font-semibold">{tr.advanced.analyticsWeekly}</h2>
                <div className="flex items-end gap-1.5 overflow-x-auto pb-1">
                  {weekly.slice(-12).map((w, idx) => {
                    const val = w.week_avg ?? w.avg ?? w.average ?? 0;
                    const hPct = Math.min(100, Math.max(8, (val / scaleMax) * 100));
                    return (
                      <div key={idx} className="flex min-w-10 flex-1 flex-col items-center gap-1">
                        <span className="text-[10px] font-medium tabular-nums">
                          {val > 0 ? val.toFixed(1) : ""}
                        </span>
                        <div className="flex h-20 w-full items-end rounded-md bg-[var(--surface-2)] p-0.5">
                          <div
                            className="w-full rounded-sm bg-[var(--accent)]"
                            style={{ height: `${hPct}%` }}
                          />
                        </div>
                        <span className="truncate text-[10px] text-[var(--muted)] tabular-nums">
                          {(w.week_key || w.label || w.week_start || "").slice(-5)}
                        </span>
                      </div>
                    );
                  })}
                </div>
              </div>
            )}

            {compare.length > 0 && (
              <div className="card space-y-2 p-4">
                <h2 className="text-sm font-semibold">
                  {tr.advanced.analyticsCompare} ({cmpA} → {cmpB})
                </h2>
                <div className="divide-y divide-[var(--border)]">
                  {compare
                    .filter((r) => r.has_a || r.has_b)
                    .slice(0, 14)
                    .map((r) => (
                      <div key={r.subject} className="flex items-center justify-between py-2 text-xs">
                        <span className="font-medium">{r.subject}</span>
                        <div className="flex items-center gap-3 tabular-nums">
                          <span className="text-[var(--muted)]">
                            {r.has_a ? formatAvg(r.avg_a) : "—"} → {r.has_b ? formatAvg(r.avg_b) : "—"}
                          </span>
                          {r.has_a && r.has_b && (
                            <span
                              className="badge"
                              style={{
                                background:
                                  r.delta > 0
                                    ? "var(--ok-soft)"
                                    : r.delta < 0
                                      ? "var(--danger-soft)"
                                      : "var(--surface-2)",
                                color:
                                  r.delta > 0
                                    ? "var(--ok)"
                                    : r.delta < 0
                                      ? "var(--danger)"
                                      : "var(--muted)",
                              }}
                            >
                              {r.delta > 0 ? "+" : ""}
                              {r.delta.toFixed(2)}
                            </span>
                          )}
                        </div>
                      </div>
                    ))}
                </div>
              </div>
            )}
          </>
        )}
      </div>
    );
  }

  if (view === "planner") {
    const plan = d.plan && typeof d.plan === "object" ? (d.plan as { days?: PlanDayDTO[]; total_planned_min?: number; total_capacity_min?: number }) : {};
    const days = Array.isArray(plan.days) ? plan.days : [];
    return (
      <div className="space-y-5">
        <div className="flex flex-wrap items-baseline justify-between gap-2">
          <h1 className="text-2xl font-bold tracking-tight">{tr.advanced.plannerTitle}</h1>
          {typeof plan.total_planned_min === "number" && (
            <span className="badge bg-[var(--surface-2)] text-[var(--muted)] tabular-nums">
              {plan.total_planned_min} / {plan.total_capacity_min ?? 0} {tr.advanced.minutes}
            </span>
          )}
        </div>
        {days.length === 0 ? (
          <EmptyState
            icon={<CalendarRange className="h-6 w-6" />}
            title={tr.advanced.emptyTitle}
            description={tr.advanced.emptyDesc}
          />
        ) : (
          <div className="grid gap-3 md:grid-cols-2">
            {days.map((day) => {
              const blocks = Array.isArray(day.blocks) ? day.blocks : [];
              return (
                <div
                  key={day.date}
                  className="card space-y-2 p-4"
                  style={day.is_today ? { borderColor: "var(--accent)" } : undefined}
                >
                  <div className="flex items-center justify-between text-sm">
                    <span className="font-semibold tabular-nums">
                      {day.date}
                      {(() => {
                        const dt = new Date(`${day.date}T12:00:00`);
                        const wd = (dt.getDay() + 6) % 7;
                        const label = tr.advanced.weekdaysShort[wd];
                        return label ? (
                          <span className="ml-1.5 text-xs font-normal text-[var(--muted)]">
                            {label}
                          </span>
                        ) : null;
                      })()}
                    </span>
                    <span className="text-xs text-[var(--muted)] tabular-nums">
                      {day.is_holiday
                        ? day.holiday_name || tr.advanced.restDay
                        : day.is_rest_day
                          ? tr.advanced.restDay
                          : `${day.planned_min ?? 0} / ${day.capacity_min ?? 0} ${tr.advanced.minutes}`}
                    </span>
                  </div>
                  {blocks.length === 0 ? (
                    <p className="text-xs text-[var(--muted)]">
                      {day.is_rest_day ? tr.advanced.restDay : tr.advanced.freeDay}
                    </p>
                  ) : (
                    <ul className="space-y-1.5">
                      {blocks.map((blk, i) => (
                        <li
                          key={i}
                          className="flex items-center justify-between gap-2 rounded-lg bg-[var(--surface-2)]/70 px-3 py-1.5 text-xs"
                        >
                          <span className="truncate">
                            {blk.subject ? <strong>{blk.subject}: </strong> : null}
                            {blk.title || blk.kind || "—"}
                          </span>
                          {typeof blk.minutes === "number" && (
                            <span className="shrink-0 text-[var(--muted)] tabular-nums">
                              {blk.minutes} {tr.advanced.minutes}
                            </span>
                          )}
                        </li>
                      ))}
                    </ul>
                  )}
                </div>
              );
            })}
          </div>
        )}
      </div>
    );
  }

  if (view === "focus") {
    const sessions = Array.isArray(d.sessions)
      ? (d.sessions as Array<{ id: number; subject: string; minutes: number; completed_at?: string }>)
      : [];
    const analytics = d.analytics && typeof d.analytics === "object"
      ? (d.analytics as { today_minutes?: number; week_minutes?: number; total_minutes?: number; streak_days?: number })
      : {};
    const timer = d.active_timer && typeof d.active_timer === "object"
      ? (d.active_timer as { running?: boolean; remaining_sec?: number; subject?: string })
      : null;
    const remMin = timer && typeof timer.remaining_sec === "number" ? Math.floor(timer.remaining_sec / 60) : 25;
    const remSec = timer && typeof timer.remaining_sec === "number" ? timer.remaining_sec % 60 : 0;
    return (
      <div className="space-y-5">
        <h1 className="text-2xl font-bold tracking-tight">{tr.advanced.focusTitle}</h1>
        <div className="grid grid-cols-3 gap-3">
          <div className="card p-4">
            <div className="text-xs text-[var(--muted)]">{tr.schedule.today}</div>
            <div className="mt-1 text-xl font-bold tabular-nums">
              {analytics.today_minutes ?? 0} {tr.advanced.minutes}
            </div>
          </div>
          <div className="card p-4">
            <div className="text-xs text-[var(--muted)]">{tr.schedule.week}</div>
            <div className="mt-1 text-xl font-bold tabular-nums">
              {analytics.week_minutes ?? 0} {tr.advanced.minutes}
            </div>
          </div>
          <div className="card p-4">
            <div className="text-xs text-[var(--muted)]">Streak</div>
            <div className="mt-1 text-xl font-bold tabular-nums">{analytics.streak_days ?? 0} d</div>
          </div>
        </div>
        <div className="card flex flex-wrap items-center justify-between gap-4 p-5">
          <div>
            <div className="text-sm text-[var(--muted)]">{timer?.subject || tr.advanced.focusTitle}</div>
            <div className="mt-1 text-3xl font-bold tabular-nums">
              {String(remMin).padStart(2, "0")}:{String(remSec).padStart(2, "0")}
            </div>
          </div>
          <button
            type="button"
            className="btn btn-primary"
            onClick={async () => {
              try {
                await api("/api/v1/focus/timer", {
                  method: "POST",
                  body: JSON.stringify({ action: timer?.running ? "pause" : "start" }),
                });
                void load();
              } catch (err) {
                onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
              }
            }}
          >
            <Timer className="h-4 w-4" />
            {timer?.running ? tr.advanced.pauseTimer : tr.advanced.startTimer}
          </button>
        </div>
        {sessions.length > 0 && (
          <div className="card divide-y divide-[var(--border)]">
            {sessions.slice(0, 12).map((s) => (
              <div key={s.id} className="flex items-center justify-between px-4 py-3 text-sm">
                <span>{s.subject || "—"}</span>
                <span className="font-semibold tabular-nums">
                  {s.minutes} {tr.advanced.minutes}
                </span>
              </div>
            ))}
          </div>
        )}
      </div>
    );
  }

  if (view === "exams") {
    const tracks = Array.isArray(d.prep_tracks) ? (d.prep_tracks as PrepTrackDTO[]) : [];
    const exams = Array.isArray(d.exams) ? (d.exams as ExamDTO[]) : [];
    return (
      <div className="space-y-5">
        <h1 className="text-2xl font-bold tracking-tight">{tr.advanced.examsTitle}</h1>
        {presets.length > 0 && (
          <div className="card space-y-3 p-5">
            <div className="text-sm font-semibold">{tr.advanced.examPresetsTitle}</div>
            <div className="flex flex-wrap gap-2">
              {presets.map((p) => (
                <button
                  key={p.id}
                  type="button"
                  className="btn btn-secondary !px-3 !py-1.5 !text-xs"
                  onClick={async () => {
                    try {
                      await api(`/api/v1/exams/presets/${p.id}/apply`, { method: "POST" });
                      onReload();
                      await load();
                    } catch (err) {
                      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
                    }
                  }}
                >
                  <GraduationCap className="h-3.5 w-3.5" />
                  {p.title}
                </button>
              ))}
            </div>
          </div>
        )}

        {tracks.length > 0 && (
          <div className="grid gap-3 md:grid-cols-2">
            {tracks.map((trItem) => {
              const topicCount = Array.isArray(trItem.topics) ? trItem.topics.length : 0;
              const mockCount = Array.isArray(trItem.mocks) ? trItem.mocks.length : 0;
              return (
                <div key={trItem.id} className="card space-y-2 p-4">
                  <div className="flex items-start justify-between gap-2">
                    <div className="min-w-0">
                      <div className="truncate font-semibold">{trItem.title || trItem.subject}</div>
                      <div className="text-xs text-[var(--muted)]">
                        {trItem.subject} • {trItem.exam_type?.toUpperCase()}
                      </div>
                    </div>
                    <button
                      type="button"
                      className="btn btn-ghost !p-1.5 text-[var(--danger)]"
                      onClick={async () => {
                        await api(`/api/v1/prep-tracks/${trItem.id}`, { method: "DELETE" }).catch(() => {});
                        await load();
                      }}
                      title={tr.delete}
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </div>
                  <div className="flex flex-wrap gap-2 text-xs text-[var(--muted)] tabular-nums">
                    <span>{tr.advanced.topicsCount}: {topicCount}</span>
                    <span>• {tr.advanced.mocksCount}: {mockCount}</span>
                    {typeof trItem.target_score === "number" && trItem.target_score > 0 && (
                      <span>
                        • {tr.grades.target}: {trItem.target_score}/{trItem.max_score ?? 100}
                      </span>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        )}

        {exams.length > 0 && (
          <div className="card divide-y divide-[var(--border)]">
            {exams.map((ex) => (
              <div key={ex.id} className="flex items-center justify-between px-4 py-3 text-sm">
                <div>
                  <div className="font-medium">{ex.title || ex.subject || "—"}</div>
                  {ex.room && (
                    <div className="text-xs text-[var(--muted)]">
                      {tr.schedule.room} {ex.room}
                    </div>
                  )}
                </div>
                {ex.date && (
                  <span className="text-xs text-[var(--muted)] tabular-nums">{ex.date.slice(0, 10)}</span>
                )}
              </div>
            ))}
          </div>
        )}

        {tracks.length === 0 && exams.length === 0 && (
          <EmptyState
            icon={<GraduationCap className="h-6 w-6" />}
            title={tr.advanced.emptyTitle}
            description={tr.advanced.emptyDesc}
          />
        )}
      </div>
    );
  }

  if (view === "cards") {
    const due = Array.isArray(d.due)
      ? (d.due as Array<{ id: number; subject: string; prompt: string; answer: string }>)
      : [];
    const totalCount = typeof d.total_count === "number" ? d.total_count : 0;
    const cur = due[0];
    return (
      <div className="space-y-5">
        <div className="flex items-center justify-between">
          <h1 className="text-2xl font-bold tracking-tight">{tr.advanced.cardsTitle}</h1>
          <span className="badge bg-[var(--accent-soft)] text-[var(--accent)] tabular-nums">
            {tr.advanced.dueCards}: {due.length} / {totalCount}
          </span>
        </div>
        {!cur ? (
          <EmptyState
            icon={<Layers className="h-6 w-6" />}
            title={tr.advanced.emptyTitle}
            description={tr.advanced.emptyDesc}
          />
        ) : (
          <div className="card p-8 text-center">
            <div className="text-xs text-[var(--muted)]">{cur.subject}</div>
            <div className="mt-3 text-xl font-semibold">{cur.prompt}</div>
            {showAnswer ? (
              <>
                <div className="mt-4 rounded-xl bg-[var(--surface-2)] p-4 text-sm">{cur.answer}</div>
                <div className="mt-5 flex flex-wrap justify-center gap-2">
                  {[
                    [1, tr.advanced.rateAgain],
                    [2, tr.advanced.rateHard],
                    [3, tr.advanced.rateGood],
                    [4, tr.advanced.rateEasy],
                  ].map(([q, label]) => (
                    <button
                      key={String(q)}
                      type="button"
                      className="btn btn-secondary"
                      onClick={async () => {
                        try {
                          await api(`/api/v1/review/${cur.id}/rate`, {
                            method: "POST",
                            body: JSON.stringify({ rating: q }),
                          });
                          void load();
                        } catch (err) {
                          onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
                        }
                      }}
                    >
                      {label}
                    </button>
                  ))}
                </div>
              </>
            ) : (
              <button
                type="button"
                className="btn btn-primary mt-6"
                onClick={() => setShowAnswer(true)}
              >
                {tr.advanced.showAnswer}
              </button>
            )}
          </div>
        )}
      </div>
    );
  }

  if (view === "reading") {
    const items = Array.isArray(d.items)
      ? (d.items as Array<{ id: number; title: string; subject?: string; completed_units?: number; total_units?: number }>)
      : [];
    return (
      <div className="space-y-5">
        <h1 className="text-2xl font-bold tracking-tight">{tr.advanced.readingTitle}</h1>
        {items.length === 0 ? (
          <EmptyState
            icon={<BookMarked className="h-6 w-6" />}
            title={tr.advanced.emptyTitle}
            description={tr.advanced.emptyDesc}
          />
        ) : (
          <div className="card divide-y divide-[var(--border)]">
            {items.map((it) => (
              <div key={it.id} className="flex items-center justify-between gap-3 px-4 py-3 text-sm">
                <div className="min-w-0">
                  <div className="truncate font-medium">{it.title}</div>
                  {it.subject && <div className="text-xs text-[var(--muted)]">{it.subject}</div>}
                </div>
                <span className="text-xs text-[var(--muted)] tabular-nums">
                  {it.completed_units ?? 0} / {it.total_units ?? 0}
                </span>
              </div>
            ))}
          </div>
        )}
      </div>
    );
  }

  if (view === "weekly") {
    const weekStart = typeof d.week_start === "string" ? d.week_start : "";
    const weekEnd = typeof d.week_end === "string" ? d.week_end : "";
    const report = d.report && typeof d.report === "object"
      ? (d.report as {
          grades_count?: number;
          grades_avg?: number;
          overall_avg_now?: number;
          overall_delta?: number;
          completed_hw_count?: number;
          active_hw_count?: number;
          overdue_hw_count?: number;
          focus_minutes?: number;
          subject_deltas?: Array<{ subject: string; count: number; week_avg: number; overall_avg: number; delta: number }>;
          recent_grades?: Array<{ id?: number; subject: string; value_100: number; date?: string }>;
          top_priority?: { subject: string; average: number; upcoming_hw?: number; upcoming_exams?: number };
        })
      : {};
    const health = d.health && typeof d.health === "object" ? (d.health as { score?: number }) : {};
    const dueRev = typeof d.due_reviews_count === "number" ? d.due_reviews_count : 0;
    const absences = typeof d.new_absences_count === "number" ? d.new_absences_count : 0;
    const rems = typeof d.new_remarks_count === "number" ? d.new_remarks_count : 0;
    const triage = Array.isArray(d.triage_items) ? (d.triage_items as Array<{ id: number; subject: string; task: string }>) : [];
    const atRisk = Array.isArray(d.at_risk_subjects) ? (d.at_risk_subjects as Array<{ subject: string; current_avg?: number; average?: number }>) : [];
    const deltas = Array.isArray(report.subject_deltas) ? report.subject_deltas : [];
    const recGrades = Array.isArray(report.recent_grades) ? report.recent_grades : [];
    return (
      <div className="space-y-5">
        <div className="flex flex-wrap items-baseline justify-between gap-2">
          <h1 className="text-2xl font-bold tracking-tight">{tr.advanced.weeklyTitle}</h1>
          {weekStart && (
            <span className="text-xs text-[var(--muted)] tabular-nums">
              {weekStart} — {weekEnd}
            </span>
          )}
        </div>
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
          <div className="card p-4">
            <div className="text-xs text-[var(--muted)]">{tr.advanced.analyticsOverall}</div>
            <div className="mt-1 text-2xl font-bold tabular-nums">
              {formatAvg(report.overall_avg_now ?? 0)}
            </div>
          </div>
          <div className="card p-4">
            <div className="text-xs text-[var(--muted)]">{tr.advanced.weeklyGrades}</div>
            <div className="mt-1 text-2xl font-bold tabular-nums">
              {report.grades_count ?? 0}
              {typeof report.grades_avg === "number" && report.grades_avg > 0 && (
                <span className="ml-1.5 text-sm font-medium text-[var(--muted)]">
                  ({formatAvg(report.grades_avg)})
                </span>
              )}
            </div>
          </div>
          <div className="card p-4">
            <div className="text-xs text-[var(--muted)]">{tr.advanced.weeklyCompletedHW}</div>
            <div className="mt-1 text-2xl font-bold tabular-nums">
              {report.completed_hw_count ?? 0}
            </div>
          </div>
          <div className="card p-4">
            <div className="text-xs text-[var(--muted)]">{tr.advanced.weeklyFocus}</div>
            <div className="mt-1 text-2xl font-bold tabular-nums">
              {report.focus_minutes ?? 0} {tr.advanced.minutes}
            </div>
          </div>
        </div>

        <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
          <div className="card p-3.5 text-xs">
            <div className="text-[var(--muted)]">Health</div>
            <div className="mt-0.5 text-lg font-bold tabular-nums">{health.score ?? 0}</div>
          </div>
          <div className="card p-3.5 text-xs">
            <div className="text-[var(--muted)]">{tr.advanced.dueCards}</div>
            <div className="mt-0.5 text-lg font-bold tabular-nums">{dueRev}</div>
          </div>
          <div className="card p-3.5 text-xs">
            <div className="text-[var(--muted)]">{tr.advanced.absences}</div>
            <div className="mt-0.5 text-lg font-bold tabular-nums">{absences}</div>
          </div>
          <div className="card p-3.5 text-xs">
            <div className="text-[var(--muted)]">{tr.advanced.remarks}</div>
            <div className="mt-0.5 text-lg font-bold tabular-nums">{rems}</div>
          </div>
        </div>

        {report.top_priority && (
          <div className="card flex flex-wrap items-center justify-between gap-2 border-[var(--accent)]/40 bg-[var(--accent-soft)]/35 p-4 text-sm">
            <span className="font-medium text-[var(--accent)]">
              {tr.advanced.weeklyTopPriority}: {report.top_priority.subject}
            </span>
            <span className="badge bg-[var(--surface)] tabular-nums">
              {formatAvg(report.top_priority.average)}
            </span>
          </div>
        )}

        {deltas.length > 0 && (
          <div className="card space-y-2 p-4">
            <h2 className="text-sm font-semibold">{tr.advanced.weeklySubjectDeltas}</h2>
            <div className="divide-y divide-[var(--border)]">
              {deltas.map((sd) => (
                <div key={sd.subject} className="flex items-center justify-between py-2 text-sm">
                  <span className="font-medium">{sd.subject}</span>
                  <div className="flex items-center gap-2 text-xs tabular-nums">
                    <span className="text-[var(--muted)]">
                      {sd.count} • {formatAvg(sd.week_avg)}
                    </span>
                    {sd.delta !== 0 && (
                      <span
                        className="badge"
                        style={{
                          background: sd.delta > 0 ? "var(--ok-soft)" : "var(--danger-soft)",
                          color: sd.delta > 0 ? "var(--ok)" : "var(--danger)",
                        }}
                      >
                        {sd.delta > 0 ? "+" : ""}
                        {sd.delta.toFixed(2)}
                      </span>
                    )}
                  </div>
                </div>
              ))}
            </div>
          </div>
        )}

        {recGrades.length > 0 && (
          <div className="card space-y-2 p-4">
            <h2 className="text-sm font-semibold">{tr.advanced.weeklyRecentGrades}</h2>
            <div className="divide-y divide-[var(--border)]">
              {recGrades.slice(0, 10).map((g, i) => (
                <div key={g.id ?? i} className="flex items-center justify-between py-2 text-sm">
                  <span>{g.subject}</span>
                  <span className="font-bold tabular-nums">{(g.value_100 / 100).toFixed(0)}</span>
                </div>
              ))}
            </div>
          </div>
        )}

        {atRisk.length > 0 && (
          <div className="card p-4">
            <div className="mb-2 text-sm font-semibold">{tr.overview.atRisk}</div>
            <div className="flex flex-wrap gap-2">
              {atRisk.map((s) => (
                <span key={s.subject} className="badge bg-[var(--warn-soft)] text-[var(--warn)] tabular-nums">
                  {s.subject}: {formatAvg(s.current_avg ?? s.average ?? 0)}
                </span>
              ))}
            </div>
          </div>
        )}
        {triage.length > 0 && (
          <div className="card divide-y divide-[var(--border)]">
            {triage.slice(0, 10).map((item) => (
              <div key={item.id} className="px-4 py-2.5 text-sm">
                <span className="font-medium">{item.subject}: </span>
                <span className="text-[var(--muted)]">{item.task}</span>
              </div>
            ))}
          </div>
        )}
      </div>
    );
  }

  if (view === "wrapped") {
    const totalGrades = typeof d.total_grades === "number" ? d.total_grades : 0;
    const overallAvg = typeof d.overall_avg === "number" ? d.overall_avg : 0;
    const bestSub = typeof d.best_subject === "string" ? d.best_subject : "";
    const bestAvg = typeof d.best_subject_avg === "number" ? d.best_subject_avg : 0;
    const hwPct = typeof d.hw_completion_pct === "number" ? d.hw_completion_pct : 0;
    const focusMin = typeof d.total_focus_min === "number" ? d.total_focus_min : 0;
    const subjects = Array.isArray(d.subjects)
      ? (d.subjects as Array<{ subject: string; average?: number; avg?: number }>)
      : [];
    return (
      <div className="space-y-5">
        <h1 className="text-2xl font-bold tracking-tight">{tr.advanced.wrappedTitle}</h1>
        {totalGrades === 0 && focusMin === 0 ? (
          <EmptyState
            icon={<Sparkles className="h-6 w-6" />}
            title={tr.advanced.emptyTitle}
            description={tr.advanced.emptyDesc}
          />
        ) : (
          <>
            <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
              <div className="card p-4">
                <div className="text-xs text-[var(--muted)]">{tr.overview.avgGrade}</div>
                <div className="mt-1 text-2xl font-bold tabular-nums">{formatAvg(overallAvg)}</div>
              </div>
              <div className="card p-4">
                <div className="text-xs text-[var(--muted)]">{tr.grades.title}</div>
                <div className="mt-1 text-2xl font-bold tabular-nums">{totalGrades}</div>
              </div>
              <div className="card p-4">
                <div className="text-xs text-[var(--muted)]">{tr.nav.homework}</div>
                <div className="mt-1 text-2xl font-bold tabular-nums">{hwPct}%</div>
              </div>
              <div className="card p-4">
                <div className="text-xs text-[var(--muted)]">{tr.nav.focus}</div>
                <div className="mt-1 text-2xl font-bold tabular-nums">
                  {focusMin} {tr.advanced.minutes}
                </div>
              </div>
            </div>
            {bestSub && (
              <div className="card flex items-center justify-between p-4 text-sm">
                <span className="font-semibold">{bestSub}</span>
                <span className="badge bg-[var(--ok-soft)] text-[var(--ok)] tabular-nums">
                  {formatAvg(bestAvg)}
                </span>
              </div>
            )}
            {subjects.length > 0 && (
              <div className="card divide-y divide-[var(--border)]">
                {subjects.slice(0, 12).map((s) => (
                  <div key={s.subject} className="flex items-center justify-between px-4 py-2.5 text-sm">
                    <span>{s.subject}</span>
                    <span className="font-semibold tabular-nums">{formatAvg(s.average ?? s.avg ?? 0)}</span>
                  </div>
                ))}
              </div>
            )}
          </>
        )}
      </div>
    );
  }

  if (view === "attendance") {
    const records = Array.isArray(d.records) ? (d.records as AttendanceRecordDTO[]) : [];
    const summary = d.summary && typeof d.summary === "object" ? (d.summary as AttendanceSummaryDTO) : {};
    const safeRemarks = Array.isArray(remarks) ? remarks : [];
    return (
      <div className="space-y-5">
        <h1 className="text-2xl font-bold tracking-tight">{tr.advanced.attendanceTitle}</h1>
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
          <div className="card p-4">
            <div className="text-xs text-[var(--muted)]">{tr.advanced.absent}</div>
            <div className="mt-1 text-2xl font-bold tabular-nums">{summary.absent_lessons ?? 0}</div>
          </div>
          <div className="card p-4">
            <div className="text-xs text-[var(--muted)]">{tr.advanced.sick}</div>
            <div className="mt-1 text-2xl font-bold tabular-nums">{summary.sick_lessons ?? 0}</div>
          </div>
          <div className="card p-4">
            <div className="text-xs text-[var(--muted)]">{tr.advanced.excused}</div>
            <div className="mt-1 text-2xl font-bold tabular-nums">{summary.excused_lessons ?? 0}</div>
          </div>
          <div className="card p-4">
            <div className="text-xs text-[var(--muted)]">{tr.advanced.late}</div>
            <div className="mt-1 text-2xl font-bold tabular-nums">{summary.late_count ?? 0}</div>
          </div>
        </div>
        {records.length === 0 && safeRemarks.length === 0 ? (
          <EmptyState
            icon={<ClipboardList className="h-6 w-6" />}
            title={tr.advanced.emptyTitle}
            description={tr.advanced.emptyDesc}
          />
        ) : (
          <div className="grid gap-4 lg:grid-cols-2">
            <div className="card p-4">
              <h2 className="mb-3 text-sm font-semibold">{tr.advanced.absences}</h2>
              {records.length === 0 ? (
                <p className="text-xs text-[var(--muted)]">{tr.advanced.emptyTitle}</p>
              ) : (
                <div className="space-y-2">
                  {records.map((r) => (
                    <div
                      key={r.id}
                      className="flex items-center justify-between rounded-lg bg-[var(--surface-2)]/60 px-3 py-2 text-sm"
                    >
                      <div className="min-w-0 pr-2">
                        <div className="truncate font-medium">{r.subject}</div>
                        <div className="text-xs text-[var(--muted)] tabular-nums">
                          {(r.date ?? "").slice(0, 10)}
                          {r.reason ? ` • ${r.reason}` : ""}
                        </div>
                      </div>
                      {(() => {
                        const meta: Record<string, { label: string; bg: string; fg: string }> = {
                          absent: { label: tr.advanced.absent, bg: "var(--danger-soft)", fg: "var(--danger)" },
                          sick: { label: tr.advanced.sick, bg: "var(--warn-soft)", fg: "var(--warn)" },
                          excused: { label: tr.advanced.excused, bg: "var(--ok-soft)", fg: "var(--ok)" },
                          late: { label: tr.advanced.late, bg: "var(--accent-soft)", fg: "var(--accent)" },
                        };
                        const info = meta[r.kind?.toLowerCase()] ?? {
                          label: r.kind,
                          bg: "var(--warn-soft)",
                          fg: "var(--warn)",
                        };
                        return (
                          <span
                            className="badge shrink-0"
                            style={{ background: info.bg, color: info.fg }}
                          >
                            {info.label}
                          </span>
                        );
                      })()}
                    </div>
                  ))}
                </div>
              )}
            </div>
            <div className="card p-4">
              <h2 className="mb-3 text-sm font-semibold">{tr.advanced.remarks}</h2>
              {safeRemarks.length === 0 ? (
                <p className="text-xs text-[var(--muted)]">{tr.advanced.emptyTitle}</p>
              ) : (
                <div className="space-y-2">
                  {safeRemarks.map((r) => (
                    <div key={r.id} className="rounded-lg bg-[var(--surface-2)]/60 px-3 py-2 text-sm">
                      <div className="flex justify-between gap-2 text-xs text-[var(--muted)]">
                        <span className="truncate">{r.subject}</span>
                        <span className="shrink-0 tabular-nums">{(r.date ?? "").slice(0, 10)}</span>
                      </div>
                      <div className="mt-1">{r.text}</div>
                    </div>
                  ))}
                </div>
              )}
            </div>
          </div>
        )}
      </div>
    );
  }

  if (view === "history") {
    const entries = Array.isArray(d.entries) ? (d.entries as HistoryEntryDTO[]) : [];
    return (
      <div className="space-y-5">
        <div className="flex items-center justify-between">
          <h1 className="text-2xl font-bold tracking-tight">{tr.advanced.historyTitle}</h1>
          {entries.length > 0 && (
            <button
              type="button"
              className="btn btn-secondary !text-xs"
              onClick={async () => {
                try {
                  await api("/api/v1/undo", { method: "POST", body: JSON.stringify({}) });
                  onReload();
                  void load();
                } catch (err) {
                  onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
                }
              }}
            >
              <Undo2 className="h-3.5 w-3.5" />
              {tr.advanced.undoLast}
            </button>
          )}
        </div>
        {entries.length === 0 ? (
          <EmptyState
            icon={<History className="h-6 w-6" />}
            title={tr.advanced.emptyTitle}
            description={tr.advanced.emptyDesc}
          />
        ) : (
          <div className="card divide-y divide-[var(--border)]">
            {entries.map((it) => (
              <div key={it.id} className="flex items-center justify-between gap-3 px-4 py-3 text-sm">
                <div className="min-w-0">
                  <div className="truncate font-medium">{it.label || it.origin}</div>
                  <div className="text-xs text-[var(--muted)] tabular-nums">
                    {new Date(it.created_at).toLocaleString()}
                  </div>
                </div>
                <button
                  type="button"
                  className="btn btn-ghost !p-1.5"
                  onClick={async () => {
                    try {
                      await api("/api/v1/undo", {
                        method: "POST",
                        body: JSON.stringify({ target_id: it.id }),
                      });
                      onReload();
                      void load();
                    } catch (err) {
                      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
                    }
                  }}
                >
                  <RotateCcw className="h-3.5 w-3.5" />
                </button>
              </div>
            ))}
          </div>
        )}
      </div>
    );
  }

  return null;
}
