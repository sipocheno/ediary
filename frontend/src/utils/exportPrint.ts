import { computeWeightedAverage, formatAvg, formatGradeVal, type GradeItem } from "./grades";

function esc(s: string): string {
  return s
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function buildPrintHTML(title: string, bodyHTML: string, autoPrintScript: boolean, lang: "ru" | "en" = "ru"): string {
  const ru = lang === "ru";
  const scriptTag = autoPrintScript
    ? `<script>window.addEventListener("load", () => { setTimeout(() => { window.print(); }, 180); });</script>`
    : "";
  const toolbar = autoPrintScript
    ? `<div class="no-print" style="display:flex;justify-content:flex-end;margin-bottom:16px;">
         <button onclick="window.print()" style="cursor:pointer;border:1px solid #1b1c1a;background:#1b1c1a;color:#fff;border-radius:6px;padding:7px 14px;font-size:12px;font-weight:500;">
           ${ru ? "Печать / Сохранить как PDF" : "Print / Save as PDF"}
         </button>
       </div>`
    : "";
  return `<!doctype html>
<html lang="${lang}">
<head>
<meta charset="utf-8" />
<title>${esc(title)}</title>
<style>
  @page { size: A4; margin: 14mm; }
  * { box-sizing: border-box; }
  body { font-family: -apple-system, BlinkMacSystemFont, "Inter", "Segoe UI", sans-serif; color: #18181b; background: #fff; margin: 0; padding: 18px; font-size: 11.5px; line-height: 1.45; }
  @media print { body { padding: 0; } .no-print { display: none !important; } }
  h1 { font-size: 18px; font-weight: 650; letter-spacing: -0.02em; margin: 0 0 3px; }
  .meta { color: #52525b; font-size: 11px; margin-bottom: 14px; border-bottom: 1px solid #e4e4e7; padding-bottom: 10px; }
  table { width: 100%; border-collapse: collapse; margin-top: 6px; }
  th, td { border: 1px solid #e4e4e7; padding: 6px 8px; text-align: left; vertical-align: top; }
  th { background: #f4f4f5; font-weight: 600; font-size: 10.5px; color: #3f3f46; }
  .num { text-align: right; font-variant-numeric: tabular-nums; font-weight: 600; }
  .center { text-align: center; font-variant-numeric: tabular-nums; font-weight: 600; }
  .mark { display: inline-block; padding: 1px 4px; margin: 1px 3px 1px 0; border-radius: 3px; border: 1px solid #e4e4e7; background: #fafafa; font-weight: 600; font-size: 10.5px; font-variant-numeric: tabular-nums; }
  .summary-row td { background: #f4f4f5; font-weight: 650; }
  .grid { display: grid; grid-template-columns: repeat(2, 1fr); gap: 10px; }
  .day { border: 1px solid #e4e4e7; border-radius: 6px; padding: 10px; break-inside: avoid; }
  .day h2 { font-size: 12.5px; font-weight: 600; margin: 0 0 6px; color: #18181b; }
  .row { display: flex; justify-content: space-between; gap: 8px; padding: 3px 0; border-bottom: 1px solid #f4f4f5; }
  .row:last-child { border-bottom: 0; }
  .act { color: #2d6a54; font-weight: 600; }
  .time { font-family: ui-monospace, SFMono-Regular, monospace; font-size: 10.5px; color: #52525b; font-variant-numeric: tabular-nums; }
  .foot { margin-top: 16px; color: #71717a; font-size: 10px; text-align: right; }
</style>
</head>
<body>
${toolbar}
${bodyHTML}
${scriptTag}
</body>
</html>`;
}

function printViaIframe(html: string): void {
  const iframe = document.createElement("iframe");
  iframe.setAttribute("aria-hidden", "true");
  iframe.style.position = "fixed";
  iframe.style.right = "0";
  iframe.style.bottom = "0";
  iframe.style.width = "0";
  iframe.style.height = "0";
  iframe.style.border = "0";
  iframe.style.visibility = "hidden";
  const cleanup = () => {
    window.setTimeout(() => {
      iframe.remove();
    }, 1000);
  };
  iframe.onload = () => {
    try {
      iframe.contentWindow?.focus();
      iframe.contentWindow?.print();
    } catch {
      window.print();
    } finally {
      cleanup();
    }
  };
  iframe.srcdoc = html;
  document.body.appendChild(iframe);
}

function openPrintWindow(title: string, bodyHTML: string, lang: "ru" | "en" = "ru"): void {
  const browserHTML = buildPrintHTML(title, bodyHTML, false, lang);
  const desktopHTML = buildPrintHTML(title, bodyHTML, true, lang);

  void fetch("/api/v1/print/html", {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ title, html: desktopHTML }),
  })
    .then((res) => {
      if (res.ok) return;
      printViaIframe(browserHTML);
    })
    .catch(() => {
      printViaIframe(browserHTML);
    });
}

export interface PrintPeriodMeta {
  index: number;
  name: string;
}

/**
 * Prints an official grade sheet PDF/HTML WITHOUT remarks.
 * Supports printing either a single period (quarter/semester) OR all periods
 * with final grade columns for every quarter/semester, year final grade, and weighted average.
 */
export function printGradesReport(opts: {
  owner: string;
  academicYear: string;
  periodLabel: string;
  periodIndex?: number; // 0 or undefined = all periods with full matrix of finals
  periods?: PrintPeriodMeta[];
  periodMode?: string;
  grades: GradeItem[];
  finalGrades: Array<{ subject: string; kind: string; period: number; raw_value: string }>;
  lang: "ru" | "en";
}): void {
  const ru = opts.lang === "ru";
  const isAll = !opts.periodIndex || opts.periodIndex === 0;
  const periodsList =
    opts.periods && opts.periods.length > 0
      ? opts.periods
      : opts.periodMode === "semesters"
        ? [
            { index: 1, name: ru ? "1 полуг." : "S1" },
            { index: 2, name: ru ? "2 полуг." : "S2" },
          ]
        : opts.periodMode === "trimesters"
          ? [
              { index: 1, name: ru ? "1 трим." : "T1" },
              { index: 2, name: ru ? "2 трим." : "T2" },
              { index: 3, name: ru ? "3 трим." : "T3" },
            ]
          : [
              { index: 1, name: ru ? "1 четв." : "Q1" },
              { index: 2, name: ru ? "2 четв." : "Q2" },
              { index: 3, name: ru ? "3 четв." : "Q3" },
              { index: 4, name: ru ? "4 четв." : "Q4" },
            ];

  const scopedGrades = isAll
    ? opts.grades
    : opts.grades.filter((g) => g.period === opts.periodIndex);

  const bySub = new Map<string, GradeItem[]>();
  for (const g of scopedGrades) {
    const arr = bySub.get(g.subject) ?? [];
    arr.push(g);
    bySub.set(g.subject, arr);
  }
  // Ensure subjects that have final grades appear even if no individual marks in the filter.
  for (const fg of opts.finalGrades) {
    if (!bySub.has(fg.subject)) {
      bySub.set(fg.subject, []);
    }
  }

  const findFinal = (sub: string, kind: string, pIdx: number): string => {
    const subLow = sub.toLowerCase();
    const hit = opts.finalGrades.find(
      (f) =>
        f.subject.toLowerCase() === subLow &&
        f.kind === kind &&
        (kind !== "period" || f.period === pIdx),
    );
    return hit?.raw_value ?? "—";
  };

  const subjects = Array.from(bySub.entries()).sort((a, b) => a[0].localeCompare(b[0], opts.lang));
  let totalAvgSum = 0;
  let totalAvgCnt = 0;

  const rows = subjects
    .map(([sub, list]) => {
      const avg = computeWeightedAverage(list);
      if (list.length > 0 && avg > 0) {
        totalAvgSum += avg;
        totalAvgCnt++;
      }
      const marksHTML = list
        .map((g) => `<span class="mark">${esc(formatGradeVal(g.value_100))}${g.weight !== 1 ? `×${g.weight}` : ""}</span>`)
        .join("");

      if (isAll) {
        const periodCells = periodsList
          .map((p) => `<td class="center">${esc(findFinal(sub, "period", p.index))}</td>`)
          .join("");
        const yr = findFinal(sub, "year", 0);
        return `<tr>
          <td>${esc(sub)}</td>
          <td>${marksHTML || "—"}</td>
          <td class="num">${esc(list.length > 0 ? formatAvg(avg) : "—")}</td>
          ${periodCells}
          <td class="center">${esc(yr)}</td>
        </tr>`;
      }

      const pFinal = findFinal(sub, "period", opts.periodIndex!);
      const yr = findFinal(sub, "year", 0);
      return `<tr>
        <td>${esc(sub)}</td>
        <td>${marksHTML || "—"}</td>
        <td class="num">${esc(list.length > 0 ? formatAvg(avg) : "—")}</td>
        <td class="center">${esc(pFinal)}</td>
        <td class="center">${esc(yr)}</td>
      </tr>`;
    })
    .join("");

  const overallAvg = totalAvgCnt > 0 ? totalAvgSum / totalAvgCnt : 0;
  const headerHTML = isAll
    ? `<tr>
         <th>${ru ? "Предмет" : "Subject"}</th>
         <th>${ru ? "Оценки" : "Grades"}</th>
         <th class="num">${ru ? "Средний" : "Avg"}</th>
         ${periodsList.map((p) => `<th class="center">${esc(p.name)}</th>`).join("")}
         <th class="center">${ru ? "Год" : "Year"}</th>
       </tr>`
    : `<tr>
         <th>${ru ? "Предмет" : "Subject"}</th>
         <th>${ru ? "Оценки" : "Grades"}</th>
         <th class="num">${ru ? "Средний" : "Avg"}</th>
         <th class="center">${esc(opts.periodLabel)}</th>
         <th class="center">${ru ? "Год" : "Year"}</th>
       </tr>`;

  const extraCols = isAll ? periodsList.length + 1 : 2;
  const summaryRow = totalAvgCnt > 0
    ? `<tr class="summary-row">
         <td colspan="2">${ru ? "Общий средний балл по предметам" : "Overall average across subjects"}</td>
         <td class="num">${esc(formatAvg(overallAvg))}</td>
         <td colspan="${extraCols}"></td>
       </tr>`
    : "";

  const title = ru ? "Ведомость оценок" : "Grade Report";
  openPrintWindow(
    `${title} — ediary`,
    `<h1>${esc(title)}</h1>
     <div class="meta">${esc(opts.owner || "—")} · ${esc(opts.academicYear || "")} · ${esc(opts.periodLabel)} · ${esc(new Date().toLocaleDateString(ru ? "ru-RU" : "en-US"))}</div>
     <table>
       <thead>${headerHTML}</thead>
       <tbody>${rows}${summaryRow}</tbody>
     </table>
     <div class="foot">ediary v7.0</div>`,
    opts.lang,
  );
}

export interface WallpaperLesson {
  day: number;
  start_time: string;
  subject: string;
  room?: string;
  isActivity?: boolean;
}

export function printWeeklySchedule(opts: {
  owner: string;
  weekdays: readonly string[];
  items: WallpaperLesson[];
  lang: "ru" | "en";
}): void {
  const ru = opts.lang === "ru";
  const cards = [0, 1, 2, 3, 4, 5, 6]
    .map((d) => {
      const list = opts.items
        .filter((it) => it.day === d)
        .sort((a, b) => a.start_time.localeCompare(b.start_time));
      if (d === 6 && list.length === 0) return "";
      const body = list.length
        ? list
            .map(
              (it) =>
                `<div class="row"><span class="time">${esc(it.start_time)}</span><span style="flex:1" class="${it.isActivity ? "act" : ""}">${esc(it.subject)}</span><span class="time">${esc(it.room ?? "")}</span></div>`,
            )
            .join("")
        : `<div class="time">—</div>`;
      return `<div class="day"><h2>${esc(opts.weekdays[d] ?? "")}</h2>${body}</div>`;
    })
    .join("");
  const title = ru ? "Расписание недели" : "Weekly Schedule";
  openPrintWindow(
    `${title} — ediary`,
    `<h1>${esc(title)}</h1>
     <div class="meta">${esc(opts.owner || "—")} · ${esc(new Date().toLocaleDateString(ru ? "ru-RU" : "en-US"))}</div>
     <div class="grid">${cards}</div>
     <div class="foot">ediary v7.0</div>`,
    opts.lang,
  );
}

/**
 * Generates a crisp 1080x1920 smartphone lockscreen wallpaper PNG using the active theme colors.
 */
export function downloadScheduleWallpaper(opts: {
  title: string;
  weekdays: readonly string[];
  items: WallpaperLesson[];
}): void {
  const W = 1080;
  const H = 1920;
  const canvas = document.createElement("canvas");
  canvas.width = W;
  canvas.height = H;
  const ctx = canvas.getContext("2d");
  if (!ctx) return;

  const cs = getComputedStyle(document.documentElement);
  const bg = cs.getPropertyValue("--bg").trim() || "#141415";
  const surface = cs.getPropertyValue("--surface").trim() || "#1b1b1d";
  const border = cs.getPropertyValue("--border").trim() || "#2e2e32";
  const text = cs.getPropertyValue("--text").trim() || "#ececed";
  const muted = cs.getPropertyValue("--muted").trim() || "#91919a";
  const accent = cs.getPropertyValue("--accent").trim() || "#58a88a";

  ctx.fillStyle = bg;
  ctx.fillRect(0, 0, W, H);

  ctx.fillStyle = muted;
  ctx.font = "600 26px -apple-system, BlinkMacSystemFont, Inter, sans-serif";
  ctx.textAlign = "center";
  ctx.fillText(opts.title.toUpperCase(), W / 2, 410);

  const days = [0, 1, 2, 3, 4, 5];
  const padX = 56;
  const gap = 22;
  const colW = (W - padX * 2 - gap) / 2;
  const startY = 468;
  const rowH = 420;

  ctx.textAlign = "left";
  days.forEach((dIdx, idx) => {
    const col = idx % 2;
    const row = Math.floor(idx / 2);
    const x = padX + col * (colW + gap);
    const y = startY + row * (rowH + gap);

    ctx.fillStyle = surface;
    ctx.strokeStyle = border;
    ctx.lineWidth = 2;
    ctx.beginPath();
    ctx.roundRect(x, y, colW, rowH, 16);
    ctx.fill();
    ctx.stroke();

    ctx.fillStyle = accent;
    ctx.font = "600 26px -apple-system, BlinkMacSystemFont, Inter, sans-serif";
    ctx.fillText(opts.weekdays[dIdx] ?? "", x + 26, y + 48);

    const list = opts.items
      .filter((it) => it.day === dIdx)
      .sort((a, b) => a.start_time.localeCompare(b.start_time))
      .slice(0, 8);

    let ly = y + 92;
    if (list.length === 0) {
      ctx.fillStyle = muted;
      ctx.font = "500 22px -apple-system, BlinkMacSystemFont, Inter, sans-serif";
      ctx.fillText("—", x + 26, ly);
    } else {
      for (const it of list) {
        ctx.fillStyle = muted;
        ctx.font = "500 20px ui-monospace, SFMono-Regular, monospace";
        ctx.fillText(it.start_time, x + 26, ly);
        ctx.fillStyle = it.isActivity ? accent : text;
        ctx.font = "500 22px -apple-system, BlinkMacSystemFont, Inter, sans-serif";
        const label = it.subject.length > 20 ? it.subject.slice(0, 19) + "…" : it.subject;
        ctx.fillText(label, x + 104, ly);
        ly += 38;
      }
    }
  });

  ctx.fillStyle = muted;
  ctx.textAlign = "center";
  ctx.font = "500 20px -apple-system, BlinkMacSystemFont, Inter, sans-serif";
  ctx.fillText("ediary", W / 2, H - 72);

  canvas.toBlob((blob) => {
    if (!blob) return;
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = "ediary-schedule-wallpaper.png";
    a.click();
    window.setTimeout(() => URL.revokeObjectURL(url), 1000);
  }, "image/png");
}
