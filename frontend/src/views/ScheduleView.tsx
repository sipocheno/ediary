import { useState } from "react";
import { CalendarDays, Plus } from "lucide-react";
import { api } from "../api/client";
import type { Catalog } from "../i18n/catalog";
import { EmptyState, Modal } from "../components/Modal";

export interface LessonItem {
  id: number;
  day: number; // 0=Mon..5=Sat
  start_time: string;
  subject: string;
  room?: string;
  canceled?: boolean;
  overridden?: boolean;
}

export function ScheduleView({
  tr,
  lessons,
  onReload,
  onToast,
}: {
  tr: Catalog;
  lessons: LessonItem[];
  onReload: () => void;
  onToast: (msg: string, tone?: "default" | "ok" | "error") => void;
}) {
  const rawIdx = (new Date().getDay() + 6) % 7;
  const todayIdx = rawIdx <= 5 ? rawIdx : -1;
  const [mode, setMode] = useState<"today" | "week">("week");
  const [addOpen, setAddOpen] = useState(false);
  const [day, setDay] = useState(Math.max(0, todayIdx));
  const [startTime, setStartTime] = useState("08:30");
  const [subject, setSubject] = useState("");
  const [room, setRoom] = useState("");

  const visibleDays = mode === "today" ? (todayIdx >= 0 ? [todayIdx] : []) : [0, 1, 2, 3, 4, 5];

  const submitLesson = async () => {
    if (!subject.trim()) return;
    try {
      await api("/api/v1/schedule", {
        method: "POST",
        body: JSON.stringify({
          day,
          start_time: startTime,
          subject: subject.trim(),
          room: room.trim(),
        }),
      });
      setAddOpen(false);
      setSubject("");
      setRoom("");
      onReload();
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    }
  };

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-bold tracking-tight">{tr.schedule.title}</h1>
        <div className="flex items-center gap-2">
          <div className="flex rounded-xl bg-[var(--surface-2)] p-1 text-xs">
            <button
              type="button"
              onClick={() => setMode("today")}
              className={`rounded-lg px-3 py-1.5 font-medium ${
                mode === "today" ? "bg-[var(--surface)] shadow-sm" : "text-[var(--muted)]"
              }`}
            >
              {tr.schedule.today}
            </button>
            <button
              type="button"
              onClick={() => setMode("week")}
              className={`rounded-lg px-3 py-1.5 font-medium ${
                mode === "week" ? "bg-[var(--surface)] shadow-sm" : "text-[var(--muted)]"
              }`}
            >
              {tr.schedule.week}
            </button>
          </div>
          <button
            type="button"
            className="btn btn-primary !py-1.5 !text-xs"
            onClick={() => setAddOpen(true)}
          >
            <Plus className="h-3.5 w-3.5" />
            {tr.schedule.addLesson}
          </button>
        </div>
      </div>

      {lessons.length === 0 ? (
        <EmptyState
          icon={<CalendarDays className="h-6 w-6" />}
          title={tr.schedule.title}
          description={tr.schedule.noLessons}
          action={
            <button type="button" className="btn btn-primary" onClick={() => setAddOpen(true)}>
              <Plus className="h-4 w-4" />
              {tr.schedule.addLesson}
            </button>
          }
        />
      ) : (
        <div className={`grid gap-4 ${mode === "week" ? "md:grid-cols-2 xl:grid-cols-3" : ""}`}>
          {visibleDays.map((dIdx) => {
            const seen = new Set<string>();
            const dayLessons = lessons
              .filter((l) => l.day === dIdx)
              .sort((a, b) => a.start_time.localeCompare(b.start_time))
              .filter((l) => {
                const key = `${l.start_time}|${l.subject.trim().toLowerCase()}`;
                if (seen.has(key)) return false;
                seen.add(key);
                return true;
              });
            const isToday = dIdx === todayIdx;
            return (
              <div
                key={dIdx}
                className="card p-4"
                style={isToday ? { borderColor: "var(--accent)" } : undefined}
              >
                <div className="mb-3 flex items-center justify-between">
                  <span className="font-semibold">{tr.schedule.weekdaysFull[dIdx]}</span>
                  {isToday && (
                    <span className="badge bg-[var(--accent-soft)] text-[var(--accent)]">
                      {tr.schedule.today}
                    </span>
                  )}
                </div>
                {dayLessons.length === 0 ? (
                  <p className="text-xs text-[var(--muted)]">{tr.schedule.noLessons}</p>
                ) : (
                  <ul className="space-y-2">
                    {dayLessons.map((l) => (
                      <li
                        key={l.id}
                        className="flex items-center justify-between gap-2 rounded-xl bg-[var(--surface-2)]/70 px-3 py-2 text-sm"
                      >
                        <div className="flex items-center gap-2.5 min-w-0">
                          <span className="shrink-0 font-mono text-xs text-[var(--muted)] tabular-nums">
                            {l.start_time}
                          </span>
                          <span className={`truncate font-medium ${l.canceled ? "line-through opacity-50" : ""}`}>
                            {l.subject}
                          </span>
                        </div>
                        <div className="flex shrink-0 items-center gap-1.5">
                          {l.overridden && (
                            <span className="badge bg-[var(--warn-soft)] text-[var(--warn)] !text-[10px]">
                              {tr.schedule.substitution}
                            </span>
                          )}
                          {l.room && (
                            <span className="text-xs text-[var(--muted)] tabular-nums">
                              {l.room}
                            </span>
                          )}
                        </div>
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            );
          })}
        </div>
      )}

      <Modal open={addOpen} title={tr.schedule.addLesson} onClose={() => setAddOpen(false)}>
        <div className="space-y-3">
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="text-xs text-[var(--muted)]">{tr.schedule.dayLabel}</label>
              <select className="input mt-1" value={day} onChange={(e) => setDay(Number(e.target.value))}>
                {tr.schedule.weekdaysFull.map((name, i) => (
                  <option key={i} value={i}>
                    {name}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className="text-xs text-[var(--muted)]">{tr.schedule.startTime}</label>
              <input
                type="time"
                className="input mt-1 tabular-nums"
                value={startTime}
                onChange={(e) => setStartTime(e.target.value)}
              />
            </div>
          </div>
          <div>
            <label className="text-xs text-[var(--muted)]">{tr.grades.subject}</label>
            <input className="input mt-1" value={subject} onChange={(e) => setSubject(e.target.value)} />
          </div>
          <div>
            <label className="text-xs text-[var(--muted)]">{tr.schedule.room}</label>
            <input className="input mt-1" value={room} onChange={(e) => setRoom(e.target.value)} />
          </div>
          <div className="flex justify-end gap-2 pt-2">
            <button type="button" className="btn btn-ghost" onClick={() => setAddOpen(false)}>
              {tr.cancel}
            </button>
            <button type="button" className="btn btn-primary" onClick={submitLesson}>
              {tr.save}
            </button>
          </div>
        </div>
      </Modal>
    </div>
  );
}
