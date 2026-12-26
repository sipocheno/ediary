import { useEffect, useState } from "react";
import { AlertTriangle, Award, RotateCcw } from "lucide-react";
import { api } from "../api/client";
import type { Lang } from "../i18n/catalog";

interface AttestatRow {
  subject: string;
  components?: number[];
  raw_mean_100?: number;
  final_mark?: number;
  source: string;
  is_overridden?: boolean;
  at_risk_for_five?: boolean;
}

interface AttestatReport {
  grade_level: number;
  subjects: AttestatRow[];
  average: number;
  fives_count: number;
  fours_count: number;
  threes_or_low_count: number;
  missing_count: number;
  gold_eligible: boolean;
  silver_eligible: boolean;
  needed_for_gold: number;
  needed_for_silver: number;
  at_risk_subjects?: string[];
  missing_subjects?: string[];
}

export function AttestatView({ lang }: { lang: Lang }) {
  const ru = lang === "ru";
  const [grade, setGrade] = useState<9 | 11>(11);
  const [overrides, setOverrides] = useState<Record<string, number>>({});
  const [report, setReport] = useState<AttestatReport | null>(null);

  useEffect(() => {
    const hasOverrides = Object.keys(overrides).length > 0;
    const req = hasOverrides
      ? api<AttestatReport>("/api/v1/attestat/simulate", {
          method: "POST",
          body: JSON.stringify({ grade_level: grade, overrides }),
        })
      : api<AttestatReport>(`/api/v1/attestat?grade=${grade}`);
    req.then(setReport).catch(() => {});
  }, [grade, overrides]);

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold tracking-tight">
            {ru ? "Калькулятор аттестата и медали" : "Certificate & Medal Calculator"}
          </h1>
          <p className="text-xs text-[var(--muted)]">
            {grade === 11
              ? ru
                ? "11 класс: среднее полугодовых и годовых за 10–11 класс с округлением .5 вверх"
                : "Grade 11: arithmetic mean of 10th & 11th grade marks (.5 rounds up)"
              : ru
                ? "9 класс: среднее годовой оценки и ОГЭ с округлением .5 вверх"
                : "Grade 9: mean of annual grade and OGE exam (.5 rounds up)"}
          </p>
        </div>
        <div className="flex items-center gap-2">
          <div className="flex rounded-xl bg-[var(--surface-2)] p-1 text-xs">
            <button
              type="button"
              onClick={() => {
                setGrade(9);
                setOverrides({});
              }}
              className={`rounded-lg px-3 py-1.5 font-medium ${
                grade === 9 ? "bg-[var(--surface)] shadow-sm" : "text-[var(--muted)]"
              }`}
            >
              {ru ? "9 класс" : "Grade 9"}
            </button>
            <button
              type="button"
              onClick={() => {
                setGrade(11);
                setOverrides({});
              }}
              className={`rounded-lg px-3 py-1.5 font-medium ${
                grade === 11 ? "bg-[var(--surface)] shadow-sm" : "text-[var(--muted)]"
              }`}
            >
              {ru ? "11 класс" : "Grade 11"}
            </button>
          </div>
          {Object.keys(overrides).length > 0 && (
            <button
              type="button"
              className="btn btn-secondary !py-1.5 !text-xs"
              onClick={() => setOverrides({})}
            >
              <RotateCcw className="h-3.5 w-3.5" />
              {ru ? "Сброс" : "Reset"}
            </button>
          )}
        </div>
      </div>

      {report && (
        <>
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
            <div className="card p-4">
              <div className="text-xs text-[var(--muted)]">{ru ? "Средний балл" : "Average"}</div>
              <div className="mt-1 text-2xl font-bold tabular-nums">
                {report.average > 0 ? report.average.toFixed(2) : "—"}
              </div>
            </div>
            <div className="card p-4">
              <div className="text-xs text-[var(--muted)]">{ru ? "Пятёрок / Четвёрок" : "5s / 4s"}</div>
              <div className="mt-1 text-2xl font-bold tabular-nums">
                {report.fives_count} / {report.fours_count}
              </div>
            </div>
            <div className="card p-4">
              <div className="flex items-center gap-1.5 text-xs text-[var(--muted)]">
                <Award className="h-3.5 w-3.5 text-[var(--warn)]" />
                {ru ? "Золотая медаль" : "Gold medal"}
              </div>
              <div
                className="mt-1 text-sm font-semibold"
                style={{ color: report.gold_eligible ? "var(--ok)" : "var(--muted)" }}
              >
                {report.gold_eligible
                  ? ru
                    ? "Выполняется ✓"
                    : "Eligible ✓"
                  : ru
                    ? `Нужно исправить: ${report.needed_for_gold}`
                    : `Need to raise: ${report.needed_for_gold}`}
              </div>
            </div>
            <div className="card p-4">
              <div className="flex items-center gap-1.5 text-xs text-[var(--muted)]">
                <Award className="h-3.5 w-3.5 text-[var(--accent)]" />
                {grade === 11
                  ? ru
                    ? "Серебряная медаль"
                    : "Silver medal"
                  : ru
                    ? "Красный аттестат"
                    : "Honors diploma"}
              </div>
              <div
                className="mt-1 text-sm font-semibold"
                style={{ color: report.silver_eligible ? "var(--accent)" : "var(--muted)" }}
              >
                {report.silver_eligible
                  ? ru
                    ? "Выполняется ✓"
                    : "Eligible ✓"
                  : ru
                    ? `Нужно исправить: ${report.needed_for_silver}`
                    : `Need to raise: ${report.needed_for_silver}`}
              </div>
            </div>
          </div>

          <div className="card overflow-x-auto">
            <table className="w-full min-w-[540px] border-collapse text-sm">
              <thead>
                <tr className="border-b border-[var(--border)] text-left text-xs text-[var(--muted)]">
                  <th className="px-4 py-3 font-medium">{ru ? "Предмет" : "Subject"}</th>
                  <th className="px-4 py-3 font-medium">{ru ? "Учтено" : "Components"}</th>
                  <th className="px-3 py-3 text-right font-medium">{ru ? "Среднее" : "Mean"}</th>
                  <th className="px-4 py-3 text-right font-medium">{ru ? "В аттестат (Что если)" : "Final (What-If)"}</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[var(--border)]">
                {(report.subjects ?? []).map((row) => (
                  <tr key={row.subject}>
                    <td className="px-4 py-2.5 font-medium">
                      <span className="flex items-center gap-1.5">
                        {row.subject}
                        {row.at_risk_for_five && (
                          <AlertTriangle className="h-3.5 w-3.5 text-[var(--warn)]" />
                        )}
                      </span>
                    </td>
                    <td className="px-4 py-2.5 text-xs text-[var(--muted)] tabular-nums">
                      {row.components?.length
                        ? row.components.join(", ")
                        : row.source === "current_avg"
                          ? ru
                            ? "текущий средний"
                            : "current avg"
                          : "—"}
                    </td>
                    <td className="px-3 py-2.5 text-right text-xs tabular-nums">
                      {row.raw_mean_100 ? (row.raw_mean_100 / 100).toFixed(2) : "—"}
                    </td>
                    <td className="px-4 py-2.5 text-right">
                      <select
                        className="input !w-auto !py-1 !text-xs font-semibold tabular-nums"
                        value={overrides[row.subject] ?? row.final_mark ?? 0}
                        onChange={(e) => {
                          const v = Number(e.target.value);
                          setOverrides((prev) => {
                            const next = { ...prev };
                            if (v === 0) delete next[row.subject];
                            else next[row.subject] = v;
                            return next;
                          });
                        }}
                      >
                        <option value={0}>—</option>
                        <option value={5}>5</option>
                        <option value={4}>4</option>
                        <option value={3}>3</option>
                        <option value={2}>2</option>
                      </select>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <p className="text-xs text-[var(--muted)]">
            {grade === 11
              ? ru
                ? "Напоминание: для золотой медали (I степени) также нужно набрать 70+ на ЕГЭ по русскому языку и одному предмету (базовая математика — 5); для серебряной (II степени) — 60+."
                : "Reminder: Gold medal also requires 70+ on Russian & one EGE subject; Silver medal requires 60+."
              : ru
                ? "Для красного аттестата за 9 класс все итоговые оценки должны быть «5»."
                : "For an honors 9th-grade certificate, all final marks must be 5."}
          </p>
        </>
      )}
    </div>
  );
}
