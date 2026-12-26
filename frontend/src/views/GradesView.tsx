import { useMemo, useState } from "react";
import { AlertCircle, Calculator, History, Info, Plus, Printer, RotateCcw, Trash2 } from "lucide-react";
import { api } from "../api/client";
import type { Catalog, Lang } from "../i18n/catalog";
import {
  computeWeightedAverage,
  formatAvg,
  formatGradeVal,
  gradeColorClass,
  type GradeItem,
} from "../utils/grades";
import { printGradesReport } from "../utils/exportPrint";
import { EmptyState, Modal } from "../components/Modal";

export interface PeriodMeta {
  index: number;
  name: string;
  start_date?: string;
  end_date?: string;
  frozen?: boolean;
}

export interface RemarkItem {
  id: number;
  subject: string;
  period: number;
  text: string;
  topic?: string;
  date: string;
}

export interface FinalGradeItem {
  id: number;
  subject: string;
  kind: "period" | "year" | "exam" | "final";
  period: number;
  value_100: number;
  raw_value: string;
  source?: string;
  comment?: string;
}

interface BreakdownPayload {
  subject: string;
  formula: string;
  weighted_sum: number;
  total_weight: number;
  average: number;
  remarks_count: number;
  included_count: number;
  items?: Array<{
    id: number;
    date: string;
    value_100: number;
    weight: number;
    product: number;
    comment?: string;
    period: number;
    dropped?: boolean;
    included: boolean;
  }>;
  final_grades?: FinalGradeItem[];
}

export function GradesView({
  tr,
  lang = "ru",
  owner = "",
  academicYear = "",
  grades,
  remarks,
  finalGrades,
  periods,
  periodMode,
  onReload,
  onToast,
}: {
  tr: Catalog;
  lang?: Lang;
  owner?: string;
  academicYear?: string;
  grades: GradeItem[];
  remarks: RemarkItem[];
  finalGrades: FinalGradeItem[];
  periods: PeriodMeta[];
  periodMode?: string;
  onReload: () => void;
  onToast: (msg: string, tone?: "default" | "ok" | "error") => void;
}) {
  const [mode, setMode] = useState<"subjects" | "timeline">("subjects");
  const [period, setPeriod] = useState(0);
  const [whatIfSubject, setWhatIfSubject] = useState<string | null>(null);
  const [whatIfMarks, setWhatIfMarks] = useState<number[]>([]);
  const [addOpen, setAddOpen] = useState(false);
  const [subject, setSubject] = useState("");
  const [val, setVal] = useState("5");
  const [weight, setWeight] = useState("1");
  const [comment, setComment] = useState("");
  const [selectedRemark, setSelectedRemark] = useState<RemarkItem | null>(null);
  const [subjectCard, setSubjectCard] = useState<string | null>(null);
  const [breakdown, setBreakdown] = useState<BreakdownPayload | null>(null);
  const [finalEdit, setFinalEdit] = useState<{ subject: string; kind: "period" | "year"; period: number; raw: string } | null>(null);
  const [printOpen, setPrintOpen] = useState(false);
  const [printPeriod, setPrintPeriod] = useState(0);
  const [changesOpen, setChangesOpen] = useState(false);
  const [changesSubject, setChangesSubject] = useState("");
  const [changes, setChanges] = useState<Array<{
    subject: string;
    old_val: string;
    new_val?: string;
    date: string;
    deleted?: boolean;
    recorded_at: string;
  }>>([]);

  const validPeriod = period <= periods.length ? period : 0;

  const filtered = useMemo(
    () => (validPeriod === 0 ? grades : grades.filter((g) => g.period === validPeriod)),
    [grades, validPeriod],
  );

  const filteredRemarks = useMemo(
    () => (validPeriod === 0 ? remarks : remarks.filter((r) => r.period === validPeriod)),
    [remarks, validPeriod],
  );

  const bySubject = useMemo(() => {
    const map = new Map<string, { grades: GradeItem[]; remarks: RemarkItem[] }>();
    for (const g of filtered) {
      const cur = map.get(g.subject) ?? { grades: [], remarks: [] };
      cur.grades.push(g);
      map.set(g.subject, cur);
    }
    for (const r of filteredRemarks) {
      const cur = map.get(r.subject) ?? { grades: [], remarks: [] };
      cur.remarks.push(r);
      map.set(r.subject, cur);
    }
    return Array.from(map.entries()).sort((a, b) => a[0].localeCompare(b[0], lang));
  }, [filtered, filteredRemarks, lang]);

  const openBreakdown = async (sub: string) => {
    try {
      const res = await api<BreakdownPayload>(
        `/api/v1/grades/breakdown?subject=${encodeURIComponent(sub)}&period=${validPeriod}`,
      );
      setBreakdown(res);
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    }
  };

  const saveFinal = async () => {
    if (!finalEdit || !finalEdit.raw.trim()) return;
    try {
      await api("/api/v1/final-grades", {
        method: "POST",
        body: JSON.stringify({
          subject: finalEdit.subject,
          kind: finalEdit.kind,
          period: finalEdit.kind === "period" ? finalEdit.period : 0,
          raw_value: finalEdit.raw.trim(),
        }),
      });
      setFinalEdit(null);
      onReload();
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    }
  };

  const submitGrade = async () => {
    const num = Number(val);
    const wt = Number(weight);
    if (!subject.trim() || !Number.isFinite(num) || num <= 0 || num > 100) return;
    if (!Number.isFinite(wt) || wt <= 0 || wt > 10) {
      onToast(lang === "ru" ? "Вес должен быть от 0.1 до 10" : "Weight must be between 0.1 and 10", "error");
      return;
    }
    try {
      await api("/api/v1/grades", {
        method: "POST",
        body: JSON.stringify({
          subject: subject.trim(),
          value_100: Math.round(num * 100),
          weight: wt,
          period: validPeriod || 0,
          comment: comment.trim(),
        }),
      });
      setAddOpen(false);
      setSubject("");
      setComment("");
      onReload();
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    }
  };

  const activePeriodLabel =
    validPeriod > 0
      ? periods.find((p) => p.index === validPeriod)?.name ?? `${validPeriod}`
      : periodMode === "semesters"
        ? tr.grades.semester
        : tr.grades.periodFallback;

  const deduplicatedFinalGrades = useMemo(() => {
    const byKey = new Map<string, FinalGradeItem>();
    const hasNumberedPeriod = new Set<string>();
    for (const fg of finalGrades) {
      if (fg.kind === "period" && typeof fg.period === "number" && fg.period > 0) {
        hasNumberedPeriod.add(fg.subject.toLowerCase());
      }
    }
    for (const fg of finalGrades) {
      const pNum = typeof fg.period === "number" && Number.isFinite(fg.period) ? fg.period : 0;
      if (fg.kind === "period" && pNum === 0 && hasNumberedPeriod.has(fg.subject.toLowerCase())) {
        continue;
      }
      const key = `${fg.subject.toLowerCase()}|${fg.kind}|${pNum}`;
      const existing = byKey.get(key);
      if (!existing || (fg.id ?? 0) >= (existing.id ?? 0)) {
        byKey.set(key, { ...fg, period: pNum });
      }
    }
    return Array.from(byKey.values());
  }, [finalGrades]);

  // Strict period matching: never silently leak period=0 into period 1.
  const finalFor = (sub: string, kind: "period" | "year", pIdx: number) =>
    deduplicatedFinalGrades.find(
      (fg) =>
        fg.subject.toLowerCase() === sub.toLowerCase() &&
        fg.kind === kind &&
        (kind !== "period" || fg.period === pIdx),
    );

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2.5">
          <h1 className="text-2xl font-bold tracking-tight">{tr.grades.title}</h1>
          {filtered.length > 0 && (
            <span className="badge bg-[var(--surface-2)] text-[var(--muted)] tabular-nums">
              {filtered.length}
            </span>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <div className="flex rounded-xl bg-[var(--surface-2)] p-1 text-xs">
            <button
              type="button"
              onClick={() => setMode("subjects")}
              className={`rounded-lg px-3 py-1.5 font-medium ${
                mode === "subjects" ? "bg-[var(--surface)] shadow-sm" : "text-[var(--muted)]"
              }`}
            >
              {tr.grades.bySubject}
            </button>
            <button
              type="button"
              onClick={() => setMode("timeline")}
              className={`rounded-lg px-3 py-1.5 font-medium ${
                mode === "timeline" ? "bg-[var(--surface)] shadow-sm" : "text-[var(--muted)]"
              }`}
            >
              {tr.grades.timeline}
            </button>
          </div>
          <select
            className="input !w-auto !py-1.5 !text-xs"
            value={validPeriod}
            onChange={(e) => setPeriod(Number(e.target.value))}
          >
            <option value={0}>{tr.grades.allPeriods}</option>
            {periods.map((p) => (
              <option key={p.index} value={p.index}>
                {p.name}
                {p.frozen ? " ❄" : ""}
              </option>
            ))}
          </select>
          <button
            type="button"
            className="btn btn-secondary !px-2.5 !py-1.5 !text-xs"
            title={lang === "ru" ? "Печать ведомости / PDF" : "Print Grade Report / PDF"}
            onClick={() => {
              setPrintPeriod(validPeriod);
              setPrintOpen(true);
            }}
          >
            <Printer className="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            className="btn btn-secondary !px-2.5 !py-1.5 !text-xs"
            aria-label={lang === "ru" ? "История изменений оценок" : "Grade change history"}
            title={lang === "ru" ? "История изменений оценок" : "Grade change history"}
            onClick={() => {
              setChangesOpen(true);
              void api<{ changes?: typeof changes }>("/api/v1/grades/changes")
                .then((res) => setChanges(res.changes ?? []))
                .catch(() => setChanges([]));
            }}
          >
            <History className="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            className="btn btn-primary !py-1.5 !text-xs"
            onClick={() => setAddOpen(true)}
          >
            <Plus className="h-3.5 w-3.5" />
            {tr.grades.addGrade}
          </button>
        </div>
      </div>

      {filtered.length === 0 && filteredRemarks.length === 0 ? (
        <EmptyState
          icon={<Calculator className="h-6 w-6" />}
          title={tr.grades.title}
          description={tr.grades.noGrades}
          action={
            <button type="button" className="btn btn-primary" onClick={() => setAddOpen(true)}>
              <Plus className="h-4 w-4" />
              {tr.grades.addGrade}
            </button>
          }
        />
      ) : mode === "subjects" ? (
        <>
          {/* Mobile readable card layout (zero horizontal scroll) */}
          <div className="space-y-2.5 sm:hidden">
            {bySubject.map(([sub, bucket]) => {
              const list = bucket.grades;
              const rems = bucket.remarks;
              const avg = computeWeightedAverage(list);
              const isWhatIf = whatIfSubject === sub;
              const projected = isWhatIf
                ? computeWeightedAverage([
                    ...list,
                    ...whatIfMarks.map((m) => ({ value_100: m * 100, weight: 1 })),
                  ])
                : avg;
              const targetPeriod = validPeriod || periods[0]?.index || 1;
              const periodFinal = finalFor(sub, "period", targetPeriod);
              const yearFinal = finalFor(sub, "year", 0);
              const subFinals = deduplicatedFinalGrades
                .filter(
                  (fg) =>
                    fg.subject.toLowerCase() === sub.toLowerCase() &&
                    fg.kind === "period",
                )
                .sort((a, b) => a.period - b.period);
              const displayFinal =
                validPeriod === 0 ? subFinals[subFinals.length - 1] ?? periodFinal : periodFinal;
              return (
                <div key={`m-${sub}`} className="card p-3.5 space-y-2.5">
                  <div className="flex items-start justify-between gap-3">
                    <button
                      type="button"
                      onClick={() => setSubjectCard(sub)}
                      className="min-w-0 flex-1 text-left text-[15px] font-semibold leading-snug hover:text-[var(--accent)]"
                    >
                      {sub}
                    </button>
                    <button
                      type="button"
                      onClick={() => void openBreakdown(sub)}
                      className={`shrink-0 rounded-md px-2.5 py-1 text-sm font-bold tabular-nums ${
                        avg > 0 ? gradeColorClass(Math.round(avg * 100)) : "bg-[var(--surface-2)] text-[var(--muted)]"
                      }`}
                    >
                      {formatAvg(avg)}
                    </button>
                  </div>

                  <div className="privacy-sensitive flex flex-wrap gap-1.5">
                    {list.map((g, i) => (
                      <span
                        key={g.id ?? i}
                        className={`inline-flex h-8 min-w-[32px] items-center justify-center gap-0.5 rounded-md px-2 text-[14px] font-semibold tabular-nums ${gradeColorClass(g.value_100)} ${
                          g.draft ? "border border-dashed border-current opacity-80" : ""
                        }`}
                      >
                        {formatGradeVal(g.value_100)}
                        {g.weight !== 1 && (
                          <span className="text-[10px] font-medium opacity-80">×{g.weight}</span>
                        )}
                      </span>
                    ))}
                    {rems.map((rm) => (
                      <button
                        key={`m-rm-${rm.id}`}
                        type="button"
                        onClick={() => setSelectedRemark(rm)}
                        className="inline-flex h-8 min-w-[32px] items-center justify-center rounded-md bg-[var(--warn-soft)] px-2 text-[14px] font-bold text-[var(--warn)]"
                      >
                        !
                      </button>
                    ))}
                  </div>

                  {isWhatIf && (
                    <div className="flex flex-wrap items-center gap-1.5 rounded-lg bg-[var(--surface-2)] p-2">
                      {[5, 4, 3, 2].map((m) => (
                        <button
                          key={m}
                          type="button"
                          onClick={() => setWhatIfMarks((prev) => [...prev, m])}
                          className={`btn !min-h-[34px] !px-3 !py-1 !text-xs font-semibold tabular-nums ${gradeColorClass(m * 100)}`}
                        >
                          +{m}
                        </button>
                      ))}
                      {whatIfMarks.length > 0 && (
                        <>
                          <span className="ml-1 text-xs font-semibold tabular-nums">
                            → {formatAvg(projected)}
                          </span>
                          <button
                            type="button"
                            className="btn btn-ghost !p-1.5"
                            onClick={() => setWhatIfMarks([])}
                          >
                            <RotateCcw className="h-3.5 w-3.5" />
                          </button>
                        </>
                      )}
                    </div>
                  )}

                  <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--border)] pt-2 text-xs">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <button
                        type="button"
                        onClick={() =>
                          setFinalEdit({
                            subject: sub,
                            kind: "period",
                            period: displayFinal?.period || targetPeriod,
                            raw: displayFinal?.raw_value ?? "",
                          })
                        }
                        className="rounded border border-[var(--border)] bg-[var(--surface-2)] px-2 py-1 tabular-nums"
                      >
                        <span className="text-[var(--muted)]">{activePeriodLabel}: </span>
                        <strong>{displayFinal?.raw_value ?? "—"}</strong>
                      </button>
                      <button
                        type="button"
                        onClick={() =>
                          setFinalEdit({
                            subject: sub,
                            kind: "year",
                            period: 0,
                            raw: yearFinal?.raw_value ?? "",
                          })
                        }
                        className="rounded border border-[var(--border)] bg-[var(--surface-2)] px-2 py-1 tabular-nums"
                      >
                        <span className="text-[var(--muted)]">{tr.grades.year}: </span>
                        <strong>{yearFinal?.raw_value ?? "—"}</strong>
                      </button>
                    </div>
                    <button
                      type="button"
                      className={`btn !min-h-[30px] !px-2.5 !py-1 !text-[11px] ${
                        isWhatIf ? "btn-primary" : "btn-ghost"
                      }`}
                      onClick={() => {
                        if (isWhatIf) {
                          setWhatIfSubject(null);
                          setWhatIfMarks([]);
                        } else {
                          setWhatIfSubject(sub);
                          setWhatIfMarks([]);
                        }
                      }}
                    >
                      <Calculator className="h-3 w-3" />
                      {tr.grades.whatIf}
                    </button>
                  </div>
                </div>
              );
            })}
          </div>

          {/* Desktop 6-column table */}
          <div className="card hidden overflow-x-auto sm:block">
          <table className="w-full min-w-[640px] border-collapse text-sm">
            <thead>
              <tr className="border-b border-[var(--border)] text-left text-xs text-[var(--muted)]">
                <th className="px-4 py-3 font-medium">{tr.grades.subject}</th>
                <th className="px-4 py-3 font-medium">{tr.grades.marks}</th>
                <th className="px-4 py-3 text-right font-medium">{tr.grades.average}</th>
                <th className="px-3 py-3 text-center font-medium">{activePeriodLabel}</th>
                <th className="px-3 py-3 text-center font-medium">{tr.grades.year}</th>
                <th className="px-3 py-3 text-right font-medium" />
              </tr>
            </thead>
            <tbody>
              {bySubject.map(([sub, bucket]) => {
                const list = bucket.grades;
                const rems = bucket.remarks;
                const avg = computeWeightedAverage(list);
                const isWhatIf = whatIfSubject === sub;
                const projected = isWhatIf
                  ? computeWeightedAverage([
                      ...list,
                      ...whatIfMarks.map((m) => ({ value_100: m * 100, weight: 1 })),
                    ])
                  : avg;
                const targetPeriod = validPeriod || periods[0]?.index || 1;
                const periodFinal = finalFor(sub, "period", targetPeriod);
                const yearFinal = finalFor(sub, "year", 0);
                return (
                  <tr
                    key={sub}
                    className="border-b border-[var(--border)] last:border-b-0 hover:bg-[var(--surface-2)]/40"
                  >
                    <td className="px-4 py-3 font-medium">
                      <button
                        type="button"
                        onClick={() => setSubjectCard(sub)}
                        className="text-left hover:text-[var(--accent)] hover:underline"
                      >
                        {sub}
                      </button>
                    </td>
                    <td className="privacy-sensitive px-4 py-3">
                      <div className="flex flex-wrap gap-1.5">
                        {list.map((g, i) => (
                          <span
                            key={g.id ?? i}
                            title={`${g.date?.slice(0, 10) ?? ""} ${g.comment ?? ""} ×${g.weight}`.trim()}
                            className={`badge tabular-nums ${gradeColorClass(g.value_100)} ${
                              g.draft ? "border border-dashed border-current opacity-80" : ""
                            }`}
                          >
                            {formatGradeVal(g.value_100)}
                            {g.weight !== 1 && (
                              <span className="text-[10px] opacity-75">×{g.weight}</span>
                            )}
                          </span>
                        ))}
                        {rems.map((rm) => (
                          <button
                            key={`rm-${rm.id}`}
                            type="button"
                            title={`${rm.date?.slice(0, 10)}: ${rm.text}`}
                            onClick={() => setSelectedRemark(rm)}
                            className="badge cursor-pointer bg-[var(--warn-soft)] text-[var(--warn)] tabular-nums hover:brightness-95"
                          >
                            !
                          </button>
                        ))}
                      </div>
                      {isWhatIf && (
                        <div className="mt-2.5 flex flex-wrap items-center gap-1.5 rounded-xl bg-[var(--surface-2)] p-2">
                          <span className="mr-1 text-xs text-[var(--muted)]">
                            {tr.grades.whatIf}:
                          </span>
                          {[5, 4, 3, 2].map((m) => (
                            <button
                              key={m}
                              type="button"
                              onClick={() => setWhatIfMarks((prev) => [...prev, m])}
                              className={`btn !px-2.5 !py-1 !text-xs tabular-nums ${gradeColorClass(m * 100)}`}
                            >
                              +{m}
                            </button>
                          ))}
                          {whatIfMarks.length > 0 && (
                            <>
                              <span className="ml-2 text-xs font-semibold tabular-nums">
                                {tr.grades.newAvg}: {formatAvg(projected)}
                              </span>
                              <button
                                type="button"
                                className="btn btn-ghost !p-1"
                                onClick={() => setWhatIfMarks([])}
                                title={tr.grades.resetWhatIf}
                              >
                                <RotateCcw className="h-3.5 w-3.5" />
                              </button>
                            </>
                          )}
                        </div>
                      )}
                    </td>
                    <td className="privacy-sensitive px-4 py-3 text-right">
                      <button
                        type="button"
                        onClick={() => void openBreakdown(sub)}
                        className="inline-flex items-center gap-1 font-bold tabular-nums hover:text-[var(--accent)]"
                        title={tr.grades.breakdownTooltip}
                      >
                        {formatAvg(avg)}
                        <Info className="h-3 w-3 opacity-50" />
                      </button>
                    </td>
                    <td className="px-3 py-3 text-center">
                      {(() => {
                        const subFinals = deduplicatedFinalGrades
                          .filter(
                            (fg) =>
                              fg.subject.toLowerCase() === sub.toLowerCase() &&
                              fg.kind === "period",
                          )
                          .sort((a, b) => a.period - b.period);
                        if (validPeriod === 0 && subFinals.length > 1) {
                          return (
                            <div className="flex flex-wrap justify-center gap-1">
                              {subFinals.map((fg) => {
                                const pLabel =
                                  fg.period > 0
                                    ? periods.find((p) => p.index === fg.period)?.name ??
                                      `${tr.grades.periodNumLabel} ${fg.period}`
                                    : fg.comment || tr.grades.periodFallback;
                                return (
                                  <button
                                    key={fg.id}
                                    type="button"
                                    onClick={() =>
                                      setFinalEdit({
                                        subject: sub,
                                        kind: "period",
                                        period: fg.period || 1,
                                        raw: fg.raw_value ?? "",
                                      })
                                    }
                                    className={`badge justify-center tabular-nums ${
                                      fg.value_100 > 0
                                        ? gradeColorClass(fg.value_100) + " ring-1 ring-current/25"
                                        : "bg-[var(--surface-2)] text-[var(--text)]"
                                    }`}
                                    title={pLabel}
                                  >
                                    {fg.period > 0 && (
                                      <span className="text-[10px] opacity-70">{fg.period}:</span>
                                    )}
                                    {fg.raw_value}
                                  </button>
                                );
                              })}
                            </div>
                          );
                        }
                        const displayFinal =
                          validPeriod === 0 ? subFinals[subFinals.length - 1] ?? periodFinal : periodFinal;
                        return (
                          <button
                            type="button"
                            onClick={() =>
                              setFinalEdit({
                                subject: sub,
                                kind: "period",
                                period: displayFinal?.period || targetPeriod,
                                raw: displayFinal?.raw_value ?? "",
                              })
                            }
                            className={`badge min-w-8 justify-center tabular-nums ${
                              displayFinal
                                ? displayFinal.value_100 > 0
                                  ? gradeColorClass(displayFinal.value_100) + " ring-1 ring-current/25"
                                  : "bg-[var(--surface-2)] text-[var(--text)]"
                                : "bg-transparent text-[var(--muted)] hover:bg-[var(--surface-2)]"
                            }`}
                          >
                            {displayFinal?.raw_value ?? "—"}
                          </button>
                        );
                      })()}
                    </td>
                    <td className="px-3 py-3 text-center">
                      <button
                        type="button"
                        onClick={() =>
                          setFinalEdit({
                            subject: sub,
                            kind: "year",
                            period: 0,
                            raw: yearFinal?.raw_value ?? "",
                          })
                        }
                        className={`badge min-w-8 justify-center tabular-nums ${
                          yearFinal
                            ? yearFinal.value_100 > 0
                              ? gradeColorClass(yearFinal.value_100) + " ring-1 ring-current/25"
                              : "bg-[var(--surface-2)] text-[var(--text)]"
                            : "bg-transparent text-[var(--muted)] hover:bg-[var(--surface-2)]"
                        }`}
                      >
                        {yearFinal?.raw_value ?? "—"}
                      </button>
                    </td>
                    <td className="px-3 py-3 text-right">
                      <button
                        type="button"
                        className={`btn !px-2 !py-1 !text-xs ${
                          isWhatIf ? "btn-primary" : "btn-ghost"
                        }`}
                        onClick={() => {
                          if (isWhatIf) {
                            setWhatIfSubject(null);
                            setWhatIfMarks([]);
                          } else {
                            setWhatIfSubject(sub);
                            setWhatIfMarks([]);
                          }
                        }}
                      >
                        <Calculator className="h-3.5 w-3.5" />
                      </button>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
          </div>
        </>
      ) : (
        <div className="card divide-y divide-[var(--border)]">
          {[
            ...filtered.map((g) => ({ type: "grade" as const, date: g.date ?? "", g })),
            ...filteredRemarks.map((r) => ({ type: "remark" as const, date: r.date ?? "", r })),
          ]
            .sort((a, b) => b.date.localeCompare(a.date))
            .map((entry, idx) =>
              entry.type === "grade" ? (
                <div key={`g-${entry.g.id ?? idx}`} className="flex items-center justify-between px-4 py-3">
                  <div>
                    <div className="font-medium">{entry.g.subject}</div>
                    <div className="text-xs text-[var(--muted)] tabular-nums">
                      {entry.g.date?.slice(0, 10)}
                      {entry.g.comment ? ` • ${entry.g.comment}` : ""}
                      {entry.g.weight !== 1 ? ` • ×${entry.g.weight}` : ""}
                    </div>
                  </div>
                  <span className={`badge h-8 min-w-8 justify-center text-sm tabular-nums ${gradeColorClass(entry.g.value_100)}`}>
                    {formatGradeVal(entry.g.value_100)}
                  </span>
                </div>
              ) : (
                <button
                  key={`r-${entry.r.id}`}
                  type="button"
                  onClick={() => setSelectedRemark(entry.r)}
                  className="flex w-full items-center justify-between px-4 py-3 text-left hover:bg-[var(--surface-2)]/50"
                >
                  <div className="min-w-0 pr-3">
                    <div className="flex items-center gap-2 font-medium">
                      <span>{entry.r.subject}</span>
                      <span className="text-xs text-[var(--warn)]">{tr.grades.remarkLabel}</span>
                    </div>
                    <div className="truncate text-xs text-[var(--muted)]">
                      {entry.r.date?.slice(0, 10)} • {entry.r.text}
                    </div>
                  </div>
                  <span className="badge h-8 min-w-8 justify-center bg-[var(--warn-soft)] text-[var(--warn)]">
                    !
                  </span>
                </button>
              ),
            )}
        </div>
      )}

      {/* Remark detail popover modal */}
      <Modal
        open={selectedRemark !== null}
        title={selectedRemark ? `${tr.grades.remarkLabel} — ${selectedRemark.subject}` : ""}
        onClose={() => setSelectedRemark(null)}
        maxWidth="max-w-md"
      >
        {selectedRemark && (
          <div className="space-y-3 text-sm">
            <div className="flex items-center gap-2 text-xs text-[var(--muted)] tabular-nums">
              <AlertCircle className="h-4 w-4 text-[var(--warn)]" />
              <span>{selectedRemark.date?.slice(0, 10)}</span>
              {selectedRemark.topic && <span>• {selectedRemark.topic}</span>}
            </div>
            <div className="rounded-xl bg-[var(--warn-soft)]/50 p-4 leading-relaxed selectable">
              {selectedRemark.text}
            </div>
            <div className="flex items-center justify-between gap-2">
              <p className="text-xs text-[var(--muted)]">
                {tr.grades.remarkNoEffect}
              </p>
              <button
                type="button"
                className="btn btn-ghost !p-1.5 text-[var(--danger)]"
                title={tr.delete}
                onClick={async () => {
                  await api(`/api/v1/remarks/${selectedRemark.id}`, { method: "DELETE" }).catch(() => {});
                  setSelectedRemark(null);
                  onReload();
                }}
              >
                <Trash2 className="h-3.5 w-3.5" />
              </button>
            </div>
          </div>
        )}
      </Modal>

      {/* Subject detail card modal showing grades & remarks together */}
      <Modal
        open={subjectCard !== null}
        title={subjectCard ?? ""}
        onClose={() => setSubjectCard(null)}
        maxWidth="max-w-lg"
      >
        {subjectCard && (() => {
          const entry = bySubject.find(([s]) => s === subjectCard)?.[1] ?? { grades: [], remarks: [] };
          const avg = computeWeightedAverage(entry.grades);
          return (
            <div className="space-y-4 text-sm">
              <div className="flex items-center justify-between rounded-xl bg-[var(--surface-2)]/70 px-4 py-3">
                <span className="text-[var(--muted)]">{tr.grades.average}</span>
                <span className="privacy-sensitive text-xl font-bold tabular-nums">{formatAvg(avg)}</span>
              </div>
              {entry.grades.length > 0 && (
                <div>
                  <div className="mb-2 text-xs font-medium text-[var(--muted)]">{tr.grades.marks}</div>
                  <div className="privacy-sensitive flex flex-wrap gap-1.5">
                    {entry.grades.map((g, i) => (
                      <span
                        key={g.id ?? i}
                        title={`${g.date?.slice(0, 10) ?? ""} ${g.comment ?? ""} ×${g.weight}`.trim()}
                        className={`badge tabular-nums ${gradeColorClass(g.value_100)}`}
                      >
                        {formatGradeVal(g.value_100)}
                        {g.weight !== 1 && <span className="text-[10px] opacity-75">×{g.weight}</span>}
                      </span>
                    ))}
                  </div>
                </div>
              )}
              <div>
                <div className="mb-2 flex items-center justify-between text-xs font-medium text-[var(--muted)]">
                  <span>! {tr.overview.remarksTitle} ({entry.remarks.length})</span>
                </div>
                {entry.remarks.length === 0 ? (
                  <p className="text-xs text-[var(--muted)]">—</p>
                ) : (
                  <ul className="space-y-2">
                    {entry.remarks.map((rm) => (
                      <li key={rm.id} className="rounded-xl border border-[var(--warn)]/35 bg-[var(--warn-soft)]/30 p-3">
                        <div className="mb-1 flex justify-between gap-2 text-[11px] text-[var(--muted)] tabular-nums">
                          <span>{rm.date?.slice(0, 10)}</span>
                          {rm.topic && <span className="truncate">{rm.topic}</span>}
                        </div>
                        <div className="selectable privacy-sensitive">{rm.text}</div>
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            </div>
          );
        })()}
      </Modal>

      {/* Transparent 1:1 average breakdown modal */}
      <Modal
        open={breakdown !== null}
        title={breakdown ? `${tr.grades.breakdownTitle} — ${breakdown.subject}` : ""}
        onClose={() => setBreakdown(null)}
        maxWidth="max-w-xl"
      >
        {breakdown && (
          <div className="space-y-4 text-sm">
            <div className="rounded-xl bg-[var(--surface-2)] p-3 font-mono text-xs tabular-nums">
              {breakdown.formula}
            </div>
            <div className="text-xs text-[var(--muted)]">
              {tr.grades.breakdownIncluded}: {breakdown.included_count} • {tr.grades.breakdownRemarks}: {breakdown.remarks_count}
            </div>
            <div className="max-h-64 overflow-y-auto rounded-xl border border-[var(--border)]">
              <table className="w-full text-xs">
                <thead>
                  <tr className="border-b border-[var(--border)] text-left text-[var(--muted)]">
                    <th className="px-3 py-2">{tr.grades.dateCol}</th>
                    <th className="px-3 py-2">{tr.grades.gradeValue}</th>
                    <th className="px-3 py-2">{tr.grades.weight}</th>
                    <th className="px-3 py-2">{tr.grades.comment}</th>
                  </tr>
                </thead>
                <tbody>
                  {(breakdown.items ?? []).map((it) => (
                    <tr key={it.id} className="border-b border-[var(--border)] last:border-b-0">
                      <td className="px-3 py-1.5 tabular-nums">{it.date}</td>
                      <td className="px-3 py-1.5 font-semibold tabular-nums">
                        {formatGradeVal(it.value_100)}
                      </td>
                      <td className="px-3 py-1.5 tabular-nums">×{it.weight}</td>
                      <td className="px-3 py-1.5 text-[var(--muted)]">{it.comment || "—"}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        )}
      </Modal>

      {/* Final grade editor modal */}
      <Modal
        open={finalEdit !== null}
        title={finalEdit ? `${tr.grades.finalGradeTitle} — ${finalEdit.subject}` : ""}
        onClose={() => setFinalEdit(null)}
        maxWidth="max-w-sm"
      >
        {finalEdit && (
          <div className="space-y-3">
            <div className="text-xs text-[var(--muted)]">
              {finalEdit.kind === "year" ? tr.grades.yearGradeLabel : `${tr.grades.periodNumLabel} ${finalEdit.period}`}
            </div>
            <input
              className="input tabular-nums"
              value={finalEdit.raw}
              onChange={(e) => setFinalEdit({ ...finalEdit, raw: e.target.value })}
              placeholder="5, 4, 3, зач..."
            />
            <div className="flex justify-end gap-2">
              <button type="button" className="btn btn-ghost" onClick={() => setFinalEdit(null)}>
                {tr.cancel}
              </button>
              <button type="button" className="btn btn-primary" onClick={() => void saveFinal()}>
                {tr.save}
              </button>
            </div>
          </div>
        )}
      </Modal>

      <Modal open={addOpen} title={tr.grades.addGrade} onClose={() => setAddOpen(false)}>
        <div className="space-y-3">
          <div>
            <label className="text-xs text-[var(--muted)]">{tr.grades.subject}</label>
            <input
              className="input mt-1"
              value={subject}
              onChange={(e) => setSubject(e.target.value)}
              placeholder="Алгебра"
            />
          </div>
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="text-xs text-[var(--muted)]">{tr.grades.gradeValue}</label>
              <input
                className="input mt-1 tabular-nums"
                value={val}
                onChange={(e) => setVal(e.target.value)}
              />
            </div>
            <div>
              <label className="text-xs text-[var(--muted)]">{tr.grades.weight}</label>
              <input
                className="input mt-1 tabular-nums"
                value={weight}
                onChange={(e) => setWeight(e.target.value)}
              />
            </div>
          </div>
          <div>
            <label className="text-xs text-[var(--muted)]">{tr.grades.comment}</label>
            <input
              className="input mt-1"
              value={comment}
              onChange={(e) => setComment(e.target.value)}
            />
          </div>
          <div className="flex justify-end gap-2 pt-2">
            <button type="button" className="btn btn-ghost" onClick={() => setAddOpen(false)}>
              {tr.cancel}
            </button>
            <button type="button" className="btn btn-primary" onClick={submitGrade}>
              {tr.save}
            </button>
          </div>
        </div>
      </Modal>

      <Modal
        open={printOpen}
        title={lang === "ru" ? "Печать ведомости оценок" : "Print Grade Report"}
        onClose={() => setPrintOpen(false)}
        maxWidth="max-w-sm"
      >
        <div className="space-y-4">
          <div>
            <label className="text-xs text-[var(--muted)]">
              {lang === "ru" ? "Период ведомости" : "Report period"}
            </label>
            <select
              className="input mt-1"
              value={printPeriod}
              onChange={(e) => setPrintPeriod(Number(e.target.value))}
            >
              <option value={0}>
                {lang === "ru"
                  ? "За всё время (итоги за все периоды + год + средний)"
                  : "All periods (every period final + year + average)"}
              </option>
              {periods.map((p) => (
                <option key={p.index} value={p.index}>
                  {p.name}
                </option>
              ))}
            </select>
            <p className="mt-1.5 text-[11px] text-[var(--muted)]">
              {lang === "ru"
                ? "Замечания не включаются в печатную ведомость."
                : "Remarks are excluded from the printed grade sheet."}
            </p>
          </div>
          <div className="flex justify-end gap-2">
            <button type="button" className="btn btn-ghost" onClick={() => setPrintOpen(false)}>
              {tr.cancel}
            </button>
            <button
              type="button"
              className="btn btn-primary"
              onClick={() => {
                const chosenLabel =
                  printPeriod === 0
                    ? tr.grades.allPeriods
                    : periods.find((p) => p.index === printPeriod)?.name ?? `${printPeriod}`;
                printGradesReport({
                  owner,
                  academicYear,
                  periodLabel: chosenLabel,
                  periodIndex: printPeriod,
                  periods,
                  periodMode,
                  grades,
                  finalGrades: deduplicatedFinalGrades,
                  lang,
                });
                setPrintOpen(false);
              }}
            >
              <Printer className="h-3.5 w-3.5" />
              {lang === "ru" ? "Открыть для печати" : "Print / PDF"}
            </button>
          </div>
        </div>
      </Modal>
      <Modal
        open={changesOpen}
        title={lang === "ru" ? "История изменений оценок" : "Grade change history"}
        onClose={() => setChangesOpen(false)}
      >
        <div className="space-y-3">
          <input
            className="input !py-1.5 !text-xs"
            placeholder={lang === "ru" ? "Фильтр по предмету…" : "Filter by subject…"}
            value={changesSubject}
            onChange={(e) => setChangesSubject(e.target.value)}
          />
          {changes.filter((c) => !changesSubject.trim() || c.subject.toLowerCase().includes(changesSubject.trim().toLowerCase())).length === 0 ? (
            <p className="py-4 text-center text-xs text-[var(--muted)]">
              {lang === "ru"
                ? "Изменений пока не зафиксировано. Здесь появятся оценки, исправленные или удалённые учителем после синхронизации."
                : "No grade edits recorded yet. Teacher edits or deletions detected during sync will appear here."}
            </p>
          ) : (
            <ul className="max-h-72 divide-y divide-[var(--border)] overflow-y-auto rounded-lg border border-[var(--border)]">
              {changes
                .filter((c) => !changesSubject.trim() || c.subject.toLowerCase().includes(changesSubject.trim().toLowerCase()))
                .map((c, idx) => (
                  <li key={`${c.subject}-${c.date}-${idx}`} className="flex items-center justify-between gap-2 px-3 py-2 text-xs">
                    <div className="min-w-0">
                      <div className="truncate font-medium">{c.subject}</div>
                      <div className="text-[11px] text-[var(--muted)] tabular-nums">{c.date}</div>
                    </div>
                    <span className="shrink-0 font-mono tabular-nums">
                      {c.deleted
                        ? `${c.old_val} → ×`
                        : `${c.old_val} → ${c.new_val ?? "?"}`}
                    </span>
                  </li>
                ))}
            </ul>
          )}
        </div>
      </Modal>
    </div>
  );
}
