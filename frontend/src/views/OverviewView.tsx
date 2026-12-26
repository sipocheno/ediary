import {
  AlertTriangle,
  ArrowRight,
  Check,
  Clock,
  Plus,
  RefreshCw,
} from "lucide-react";
import type { Catalog } from "../i18n/catalog";
import { formatAvg, formatGradeVal, gradeColorClass } from "../utils/grades";

export interface SummaryPayload {
  summary?: {
    owner?: string;
    academic_year?: string;
    overall_avg?: number;
    active_hw?: number;
    overdue_hw?: number;
    due_reviews?: number;
    live_lesson?: {
      state?: string;
      minutes_left?: number;
      current_lesson?: { subject?: string; room?: string; start_time?: string };
      next_lesson?: { subject?: string; room?: string; start_time?: string };
    };
  };
  risk_subjects?: Array<{ subject: string; avg?: number; average?: number }>;
}

export interface RadarItem {
  subject: string;
  average: number;
  threshold: number;
  target_grade_100: number;
  needed_marks: number;
  direction: "below" | "above";
}

function formatShortGreetingName(raw: string): string {
  const parts = raw.trim().split(/\s+/).filter(Boolean);
  if (parts.length >= 3) {
    // Russian FIO format: "Фамилия Имя Отчество" -> "Имя Фамилия"
    return `${parts[1]} ${parts[0]}`;
  }
  return parts.join(" ");
}

export function OverviewView({
  tr,
  summary,
  recentGrades,
  recentRemarks,
  upcomingHW,
  radar,
  radarPeriodName,
  providersCount,
  onNavigate,
  onToggleHW,
  onOpenConnect,
}: {
  tr: Catalog;
  summary: SummaryPayload | null;
  recentGrades: Array<{ id?: number; subject: string; value_100: number; weight: number; comment?: string; date?: string }>;
  recentRemarks?: Array<{ id: number; subject: string; text: string; date?: string }>;
  upcomingHW: Array<{ id: number; subject: string; task: string; due_date: string; done: boolean }>;
  radar?: RadarItem[];
  radarPeriodName?: string;
  providersCount: number;
  onNavigate: (tab: string) => void;
  onToggleHW: (id: number) => void;
  onOpenConnect: () => void;
}) {
  const s = summary?.summary;
  const avg = s?.overall_avg ?? 0;
  const activeHW = s?.active_hw ?? 0;
  const overdueHW = s?.overdue_hw ?? 0;
  const atRisk = summary?.risk_subjects ?? [];
  const lesson = s?.live_lesson?.current_lesson ?? s?.live_lesson?.next_lesson;
  const inClass = s?.live_lesson?.state === "in_class";
  const owner = s?.owner;
  const academicYear = s?.academic_year;

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold tracking-tight">
            {tr.overview.greeting}
            {owner ? `, ${formatShortGreetingName(owner)}` : ""}
          </h1>
          {academicYear && (
            <p className="text-sm text-[var(--muted)]">{academicYear}</p>
          )}
        </div>
        <div className="flex gap-2">
          <button
            type="button"
            className="btn btn-secondary !py-1.5 !text-xs"
            onClick={() => onNavigate("grades")}
          >
            <Plus className="h-3.5 w-3.5" />
            {tr.overview.quickAddGrade}
          </button>
          <button
            type="button"
            className="btn btn-primary !py-1.5 !text-xs"
            onClick={() => onNavigate("homework")}
          >
            <Plus className="h-3.5 w-3.5" />
            {tr.overview.quickAddHW}
          </button>
        </div>
      </div>

      {providersCount === 0 && (
        <div className="card flex flex-wrap items-center justify-between gap-4 border-[var(--accent)]/40 bg-[var(--accent-soft)]/50 p-4">
          <div className="flex items-center gap-3">
            <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-[var(--accent)] text-[var(--accent-text)]">
              <RefreshCw className="h-4 w-4" />
            </div>
            <div>
              <div className="text-sm font-semibold">{tr.overview.syncPromptTitle}</div>
              <div className="text-xs text-[var(--muted)]">{tr.overview.syncPromptDesc}</div>
            </div>
          </div>
          <button type="button" className="btn btn-primary !text-xs" onClick={onOpenConnect}>
            {tr.connect}
            <ArrowRight className="h-3.5 w-3.5" />
          </button>
        </div>
      )}

      {/* Key metrics — unified hairline strip */}
      <div className="card grid grid-cols-2 divide-y divide-[var(--border)] overflow-hidden sm:grid-cols-4 sm:divide-x sm:divide-y-0">
        <div className="p-4 sm:p-5">
          <div className="font-mono text-[10px] uppercase tracking-[0.12em] text-[var(--muted)]">
            {tr.overview.avgGrade}
          </div>
          <div className="privacy-sensitive mt-1.5 text-3xl font-bold tracking-tight tabular-nums">
            {formatAvg(avg)}
          </div>
        </div>
        <div className="border-l border-[var(--border)] p-4 sm:border-l-0 sm:p-5">
          <div className="font-mono text-[10px] uppercase tracking-[0.12em] text-[var(--muted)]">
            {tr.overview.activeHW}
          </div>
          <div className="mt-1.5 text-3xl font-bold tracking-tight tabular-nums">{activeHW}</div>
        </div>
        <button
          type="button"
          onClick={() => onNavigate("homework")}
          className="p-4 text-left transition-colors hover:bg-[var(--surface-2)]/60 sm:p-5"
          title={tr.overview.overdueHint}
        >
          <div className="font-mono text-[10px] uppercase tracking-[0.12em] text-[var(--muted)]">
            {tr.overview.overdue}
          </div>
          <div
            className="mt-1.5 text-3xl font-bold tracking-tight tabular-nums"
            style={{ color: overdueHW > 0 ? "var(--danger)" : "var(--text)" }}
          >
            {overdueHW}
          </div>
          {overdueHW > 0 && (
            <div className="mt-0.5 text-[11px] leading-tight text-[var(--muted)]">
              {tr.overview.overdueHint}
            </div>
          )}
        </button>
        <div className="border-l border-[var(--border)] p-4 sm:border-l-0 sm:p-5">
          <div className="font-mono text-[10px] uppercase tracking-[0.12em] text-[var(--muted)]">
            {tr.overview.atRisk}
          </div>
          <div
            className="mt-1.5 text-3xl font-bold tracking-tight tabular-nums"
            style={{ color: atRisk.length > 0 ? "var(--warn)" : "var(--text)" }}
          >
            {atRisk.length}
          </div>
        </div>
      </div>

      {/* Live / Next Lesson */}
      <div className="card p-5">
        <div className="mb-2 flex items-center gap-2 text-xs font-medium text-[var(--muted)]">
          <Clock className="h-3.5 w-3.5" />
          {tr.overview.nextLesson}
        </div>
        {lesson?.subject ? (
          <div>
            <div className="flex flex-wrap items-baseline justify-between gap-2">
              <div className="text-lg font-semibold">{lesson.subject}</div>
              <div className="text-sm text-[var(--muted)] tabular-nums">
                {lesson.start_time}
                {lesson.room ? ` • ${tr.schedule.room} ${lesson.room}` : ""}
              </div>
            </div>
            {inClass && typeof s?.live_lesson?.minutes_left === "number" && (
              <div className="mt-2 text-xs text-[var(--accent)] tabular-nums">
                {tr.overview.minLeft.replace("{n}", String(s.live_lesson.minutes_left))}
              </div>
            )}
          </div>
        ) : (
          <div className="text-sm text-[var(--muted)]">{tr.overview.noLessonsToday}</div>
        )}
      </div>

      <div className="grid gap-4 lg:grid-cols-2">
        {/* Upcoming HW */}
        <div className="card p-5">
          <div className="mb-3 flex items-center justify-between">
            <h2 className="text-sm font-semibold">{tr.overview.upcomingHW}</h2>
            <button
              type="button"
              className="btn btn-ghost !px-2 !py-1 !text-xs"
              onClick={() => onNavigate("homework")}
            >
              <ArrowRight className="h-3.5 w-3.5" />
            </button>
          </div>
          {upcomingHW.length === 0 ? (
            <p className="text-sm text-[var(--muted)]">{tr.overview.noHW}</p>
          ) : (
            <ul className="space-y-2">
              {upcomingHW.slice(0, 6).map((hw) => (
                <li
                  key={hw.id}
                  className="flex items-start gap-3 rounded-xl border border-[var(--border)] p-3"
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
                    aria-label={hw.task}
                  >
                    {hw.done && <Check className="h-3.5 w-3.5" />}
                  </button>
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center justify-between gap-2">
                      <span className="truncate text-xs font-medium text-[var(--muted)]">
                        {hw.subject}
                      </span>
                      <span className="shrink-0 text-xs text-[var(--muted)] tabular-nums">
                        {hw.due_date}
                      </span>
                    </div>
                    <div className={`text-sm ${hw.done ? "line-through opacity-50" : ""}`}>
                      {hw.task}
                    </div>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </div>

        {/* Recent Grades */}
        <div className="card p-5">
          <div className="mb-3 flex items-center justify-between">
            <h2 className="text-sm font-semibold">{tr.overview.recentGrades}</h2>
            <button
              type="button"
              className="btn btn-ghost !px-2 !py-1 !text-xs"
              onClick={() => onNavigate("grades")}
            >
              <ArrowRight className="h-3.5 w-3.5" />
            </button>
          </div>
          {recentGrades.length === 0 ? (
            <p className="text-sm text-[var(--muted)]">{tr.overview.noGrades}</p>
          ) : (
            <ul className="space-y-2">
              {recentGrades.slice(0, 6).map((g, i) => (
                <li
                  key={g.id ?? i}
                  className="flex items-center justify-between gap-3 rounded-xl border border-[var(--border)] px-3 py-2.5"
                >
                  <div className="min-w-0">
                    <div className="truncate text-sm font-medium">{g.subject}</div>
                    <div className="truncate text-xs text-[var(--muted)] tabular-nums">
                      {g.date?.slice(0, 10)}
                      {g.comment ? ` • ${g.comment}` : ""}
                    </div>
                  </div>
                  <span
                    className={`privacy-sensitive badge h-8 min-w-8 justify-center text-sm tabular-nums ${gradeColorClass(g.value_100)}`}
                  >
                    {formatGradeVal(g.value_100)}
                  </span>
                </li>
              ))}
            </ul>
          )}
        </div>
      </div>

      {(radar?.length ?? 0) > 0 && (
        <div className="card border-[var(--accent)]/35 bg-[var(--accent-soft)]/30 p-4">
          <div className="mb-2 flex items-center justify-between gap-2 text-sm font-semibold text-[var(--accent)]">
            <span>{tr.overview.radarTitle}{radarPeriodName ? ` · ${radarPeriodName}` : ""}</span>
            <button
              type="button"
              className="btn btn-ghost !px-2 !py-0.5 !text-xs"
              onClick={() => onNavigate("grades")}
            >
              {tr.overview.calculatorArrow}
            </button>
          </div>
          <div className="flex flex-wrap gap-2">
            {radar?.slice(0, 6).map((item) => (
              <span
                key={item.subject}
                className="badge bg-[var(--surface)] text-[var(--text)] tabular-nums"
              >
                {item.subject}: {formatAvg(item.average)} → {Math.round(item.target_grade_100 / 100)}
                {item.direction === "below" && item.needed_marks > 0 ? ` (+${item.needed_marks}×5)` : ""}
              </span>
            ))}
          </div>
        </div>
      )}

      {(recentRemarks?.length ?? 0) > 0 && (
        <div className="card border-[var(--warn)]/40 bg-[var(--warn-soft)]/25 p-4">
          <div className="mb-2 flex items-center justify-between text-sm font-semibold text-[var(--warn)]">
            <span>! {tr.overview.remarksTitle} ({recentRemarks?.length})</span>
            <button
              type="button"
              className="btn btn-ghost !px-2 !py-0.5 !text-xs"
              onClick={() => onNavigate("grades")}
            >
              {tr.grades.title} →
            </button>
          </div>
          <ul className="privacy-sensitive space-y-1.5 text-sm">
            {recentRemarks?.slice(0, 4).map((rm) => (
              <li key={rm.id} className="flex flex-wrap items-baseline justify-between gap-2">
                <span className="selectable">
                  <strong>{rm.subject}:</strong> {rm.text}
                </span>
                <span className="text-xs text-[var(--muted)] tabular-nums">{rm.date?.slice(0, 10)}</span>
              </li>
            ))}
          </ul>
        </div>
      )}

      {atRisk.length > 0 && (
        <div className="card border-[var(--warn)]/40 bg-[var(--warn-soft)]/30 p-4">
          <div className="mb-2 flex items-center gap-2 text-sm font-semibold text-[var(--warn)]">
            <AlertTriangle className="h-4 w-4" />
            {tr.overview.atRisk}
          </div>
          <div className="flex flex-wrap gap-2">
            {atRisk.map((item) => (
              <span key={item.subject} className="badge bg-[var(--surface)] text-[var(--text)] tabular-nums">
                {item.subject}: {formatAvg(item.avg ?? item.average ?? 0)}
              </span>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
