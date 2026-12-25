export interface GradeItem {
  id?: number;
  subject: string;
  value_100: number;
  weight: number;
  period?: number;
  category?: string;
  comment?: string;
  draft?: boolean;
  date?: string;
}

/**
 * Exact integer hundredths weighted average matching Go backend Value100 math.
 */
export function computeWeightedAverage(grades: Array<{ value_100: number; weight: number }>): number {
  let num = 0;
  let den = 0;
  for (const g of grades) {
    if (!Number.isFinite(g.value_100) || g.value_100 <= 0) continue;
    const wt100 = Math.round((Number.isFinite(g.weight) && g.weight > 0 ? g.weight : 1) * 100);
    num += Math.round(g.value_100) * wt100;
    den += wt100;
  }
  if (den <= 0) return 0;
  return num / den / 100;
}

export function formatAvg(val: number): string {
  if (!Number.isFinite(val) || val <= 0) return "—";
  return val.toFixed(2);
}

export function gradeColorClass(val100: number): string {
  if (val100 >= 450) return "bg-[var(--ok-soft)] text-[var(--ok)]";
  if (val100 >= 350) return "bg-[var(--accent-soft)] text-[var(--accent)]";
  if (val100 >= 250) return "bg-[var(--warn-soft)] text-[var(--warn)]";
  return "bg-[var(--danger-soft)] text-[var(--danger)]";
}

export function formatGradeVal(val100: number): string {
  if (val100 <= 0) return "—";
  const v = val100 / 100;
  return Number.isInteger(v) ? String(v) : v.toFixed(1);
}

export function groupHomeworks<T extends { due_date?: string; done?: boolean }>(
  items: T[],
  todayISO: string,
  tomorrowISO: string,
): { overdue: T[]; soon: T[]; later: T[]; done: T[] } {
  const overdue: T[] = [];
  const soon: T[] = [];
  const later: T[] = [];
  const done: T[] = [];
  for (const hw of items) {
    if (hw.done) {
      done.push(hw);
      continue;
    }
    const due = (hw.due_date || "").slice(0, 10);
    if (due && due < todayISO) {
      overdue.push(hw);
    } else if (!due || due <= tomorrowISO) {
      soon.push(hw);
    } else {
      later.push(hw);
    }
  }
  return { overdue, soon, later, done };
}
