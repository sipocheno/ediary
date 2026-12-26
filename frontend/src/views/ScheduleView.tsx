import { useState } from "react";
import { CalendarDays, Image as ImageIcon, Plus, Printer, Trash2 } from "lucide-react";
import { api, type ActivityItem } from "../api/client";
import type { Catalog, Lang } from "../i18n/catalog";
import { EmptyState, Modal } from "../components/Modal";
import { downloadScheduleWallpaper, printWeeklySchedule } from "../utils/exportPrint";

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
  lang,
  owner,
  lessons,
  activities = [],
  onReload,
  onToast,
}: {
  tr: Catalog;
  lang: Lang;
  owner?: string;
  lessons: LessonItem[];
  activities?: ActivityItem[];
  onReload: () => void;
  onToast: (msg: string, tone?: "default" | "ok" | "error") => void;
}) {
  const ru = lang === "ru";
  const rawIdx = (new Date().getDay() + 6) % 7;
  const todayIdx = rawIdx <= 6 ? rawIdx : 0;
  const [mode, setMode] = useState<"today" | "week">("week");
  const [addOpen, setAddOpen] = useState(false);
  const [addKind, setAddKind] = useState<"lesson" | "activity">("lesson");
  const [day, setDay] = useState(Math.min(5, todayIdx));
  const [startTime, setStartTime] = useState("08:30");
  const [endTime, setEndTime] = useState("17:30");
  const [subject, setSubject] = useState("");
  const [room, setRoom] = useState("");
  const [category, setCategory] = useState("club");

  const visibleDays = mode === "today" ? [todayIdx] : [0, 1, 2, 3, 4, 5, 6];

  const allWeekItems = [
    ...lessons.map((l) => ({
      day: l.day,
      start_time: l.start_time,
      subject: l.subject,
      room: l.room,
      isActivity: false,
    })),
    ...activities
      .filter((a) => a.enabled)
      .map((a) => ({
        day: a.day,
        start_time: a.start_time,
        subject: a.title,
        room: a.location,
        isActivity: true,
      })),
  ];

  const weekdays7 = ru
    ? ["Понедельник", "Вторник", "Среда", "Четверг", "Пятница", "Суббота", "Воскресенье"]
    : ["Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"];

  const submit = async () => {
    if (!subject.trim()) return;
    try {
      if (addKind === "lesson") {
        await api("/api/v1/schedule", {
          method: "POST",
          body: JSON.stringify({
            day: Math.min(5, day),
            start_time: startTime,
            subject: subject.trim(),
            room: room.trim(),
          }),
        });
      } else {
        await api("/api/v1/activities", {
          method: "POST",
          body: JSON.stringify({
            title: subject.trim(),
            category,
            day,
            start_time: startTime,
            end_time: endTime,
            location: room.trim(),
          }),
        });
      }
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
        <div className="flex flex-wrap items-center gap-2">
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
            className="btn btn-secondary !px-2.5 !py-1.5 !text-xs"
            title={ru ? "Печать A4 / PDF" : "Print A4 / PDF"}
            onClick={() =>
              printWeeklySchedule({
                owner: owner ?? "",
                weekdays: weekdays7,
                items: allWeekItems,
                lang,
              })
            }
          >
            <Printer className="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            className="btn btn-secondary !px-2.5 !py-1.5 !text-xs"
            title={ru ? "Обои на телефон (PNG)" : "Phone Wallpaper (PNG)"}
            onClick={() =>
              downloadScheduleWallpaper({
                title: ru ? "Расписание недели" : "Weekly Schedule",
                weekdays: weekdays7,
                items: allWeekItems,
              })
            }
          >
            <ImageIcon className="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            className="btn btn-secondary !py-1.5 !text-xs"
            onClick={() => {
              setAddKind("activity");
              setStartTime("16:30");
              setEndTime("18:00");
              setAddOpen(true);
            }}
          >
            <Plus className="h-3.5 w-3.5" />
            {ru ? "Моё занятие" : "My activity"}
          </button>
          <button
            type="button"
            className="btn btn-primary !py-1.5 !text-xs"
            onClick={() => {
              setAddKind("lesson");
              setStartTime("08:30");
              setAddOpen(true);
            }}
          >
            <Plus className="h-3.5 w-3.5" />
            {tr.schedule.addLesson}
          </button>
        </div>
      </div>

      {lessons.length === 0 && activities.length === 0 ? (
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
            const dayActs = activities
              .filter((a) => a.enabled && a.day === dIdx)
              .sort((a, b) => a.start_time.localeCompare(b.start_time));
            if (mode === "week" && dIdx === 6 && dayActs.length === 0) return null;
            const isToday = dIdx === todayIdx;
            return (
              <div
                key={dIdx}
                className="card p-4"
                style={isToday ? { borderColor: "var(--accent)" } : undefined}
              >
                <div className="mb-3 flex items-center justify-between">
                  <span className="font-semibold">{weekdays7[dIdx]}</span>
                  {isToday && (
                    <span className="badge bg-[var(--accent-soft)] text-[var(--accent)]">
                      {tr.schedule.today}
                    </span>
                  )}
                </div>
                {dayLessons.length === 0 && dayActs.length === 0 ? (
                  <p className="text-xs text-[var(--muted)]">{tr.schedule.noLessons}</p>
                ) : (
                  <ul className="space-y-2">
                    {dayLessons.map((l) => (
                      <li
                        key={`l-${l.id}`}
                        className="flex items-center justify-between gap-2 rounded-xl bg-[var(--surface-2)]/70 px-3 py-2 text-sm"
                      >
                        <div className="flex min-w-0 items-center gap-2.5">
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
                    {dayActs.map((a) => (
                      <li
                        key={`a-${a.id}`}
                        className="flex items-center justify-between gap-2 rounded-xl border border-[var(--accent)]/35 bg-[var(--accent-soft)]/60 px-3 py-2 text-sm"
                      >
                        <div className="flex min-w-0 items-center gap-2.5">
                          <span className="shrink-0 font-mono text-xs text-[var(--accent)] tabular-nums">
                            {a.start_time}
                          </span>
                          <div className="min-w-0">
                            <div className="truncate font-medium text-[var(--text)]">{a.title}</div>
                            {a.location && (
                              <div className="truncate text-[11px] text-[var(--muted)]">{a.location}</div>
                            )}
                          </div>
                        </div>
                        <button
                          type="button"
                          className="btn btn-ghost !p-1 text-[var(--muted)] hover:text-[var(--danger)]"
                          aria-label={tr.delete}
                          onClick={async () => {
                            await api(`/api/v1/activities/${a.id}`, { method: "DELETE" }).catch(() => {});
                            onReload();
                          }}
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                        </button>
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            );
          })}
        </div>
      )}

      <Modal
        open={addOpen}
        title={addKind === "lesson" ? tr.schedule.addLesson : ru ? "Новое внешкольное занятие" : "New extracurricular activity"}
        onClose={() => setAddOpen(false)}
      >
        <div className="space-y-3">
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="text-xs text-[var(--muted)]">{tr.schedule.dayLabel}</label>
              <select className="input mt-1" value={day} onChange={(e) => setDay(Number(e.target.value))}>
                {weekdays7.slice(0, addKind === "lesson" ? 6 : 7).map((name, i) => (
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
          {addKind === "activity" && (
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="text-xs text-[var(--muted)]">{ru ? "Окончание" : "End time"}</label>
                <input
                  type="time"
                  className="input mt-1 tabular-nums"
                  value={endTime}
                  onChange={(e) => setEndTime(e.target.value)}
                />
              </div>
              <div>
                <label className="text-xs text-[var(--muted)]">{ru ? "Категория" : "Category"}</label>
                <select className="input mt-1" value={category} onChange={(e) => setCategory(e.target.value)}>
                  <option value="tutor">{ru ? "Репетитор" : "Tutor"}</option>
                  <option value="course">{ru ? "Курс" : "Course"}</option>
                  <option value="club">{ru ? "Кружок" : "Club"}</option>
                  <option value="olympiad">{ru ? "Олимпиада" : "Olympiad"}</option>
                  <option value="sport">{ru ? "Тренировка" : "Sport"}</option>
                  <option value="other">{ru ? "Другое" : "Other"}</option>
                </select>
              </div>
            </div>
          )}
          <div>
            <label className="text-xs text-[var(--muted)]">
              {addKind === "lesson" ? tr.grades.subject : ru ? "Название" : "Title"}
            </label>
            <input className="input mt-1" value={subject} onChange={(e) => setSubject(e.target.value)} />
          </div>
          <div>
            <label className="text-xs text-[var(--muted)]">
              {addKind === "lesson" ? tr.schedule.room : ru ? "Место / ссылка" : "Location / link"}
            </label>
            <input className="input mt-1" value={room} onChange={(e) => setRoom(e.target.value)} />
          </div>
          <div className="flex justify-end gap-2 pt-2">
            <button type="button" className="btn btn-ghost" onClick={() => setAddOpen(false)}>
              {tr.cancel}
            </button>
            <button type="button" className="btn btn-primary" onClick={() => void submit()}>
              {tr.save}
            </button>
          </div>
        </div>
      </Modal>
    </div>
  );
}
