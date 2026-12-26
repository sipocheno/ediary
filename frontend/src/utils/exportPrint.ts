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
    ? `<div class="no-print" style="display:flex;justify-content:flex-end;margin-bottom:12px;">
         <button onclick="window.print()" style="cursor:pointer;border:1px solid #cbd5e1;background:#0f172a;color:#fff;border-radius:8px;padding:7px 14px;font-size:12px;font-weight:600;">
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
  @page { size: A4; margin: 16mm; }
  * { box-sizing: border-box; }
  body { font-family: -apple-system, BlinkMacSystemFont, "Inter", "Segoe UI", sans-serif; color: #111827; background: #fff; margin: 0; padding: 20px; font-size: 12px; line-height: 1.45; }
  @media print { body { padding: 0; } .no-print { display: none !important; } }
  h1 { font-size: 20px; margin: 0 0 4px; }
  .meta { color: #64748b; font-size: 11px; margin-bottom: 16px; }
  table { width: 100%; border-collapse: collapse; margin-top: 8px; }
  th, td { border: 1px solid #e2e8f0; padding: 6px 8px; text-align: left; vertical-align: top; }
  th { background: #f8fafc; font-weight: 600; font-size: 11px; color: #475569; }
  .num { text-align: right; font-variant-numeric: tabular-nums; font-weight: 600; }
  .center { text-align: center; font-variant-numeric: tabular-nums; }
  .mark { display: inline-block; padding: 1px 5px; margin: 1px 2px 1px 0; border-radius: 4px; background: #f1f5f9; font-weight: 600; font-size: 11px; }
  .grid { display: grid; grid-template-columns: repeat(2, 1fr); gap: 10px; }
  .day { border: 1px solid #e2e8f0; border-radius: 8px; padding: 10px; break-inside: avoid; }
  .day h2 { font-size: 13px; margin: 0 0 6px; color: #1e293b; }
  .row { display: flex; justify-content: space-between; gap: 8px; padding: 3px 0; border-bottom: 1px dashed #e2e8f0; }
  .row:last-child { border-bottom: 0; }
  .act { color: #4f46e5; font-weight: 600; }
  .time { font-family: ui-monospace, monospace; font-size: 11px; color: #64748b; }
  .foot { margin-top: 18px; color: #94a3b8; font-size: 10px; text-align: right; }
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

  // In desktop builds (Wails v3 WKWebView / WebView2 / WebKitGTK), window.open & window.print
  // can be blocked or silently ignored — open a clean temp report in the OS default browser.
  void fetch("/api/v1/print/html", {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ title, html: desktopHTML }),
  })
    .then((res) => {
      if (res.ok) return;
      // Headless / browser mode (501) or fallback: print cleanly via hidden same-origin iframe (no popup blocker, no inline script CSP issue).
      printViaIframe(browserHTML);
    })
    .catch(() => {
      printViaIframe(browserHTML);
    });
}

export function printGradesReport(opts: {
  owner: string;
  academicYear: string;
  periodLabel: string;
  grades: GradeItem[];
  finalGrades: Array<{ subject: string; kind: string; period: number; raw_value: string }>;
  remarks: Array<{ subject: string; text: string; date: string }>;
  lang: "ru" | "en";
}): void {
  const ru = opts.lang === "ru";
  const bySub = new Map<string, GradeItem[]>();
  for (const g of opts.grades) {
    const arr = bySub.get(g.subject) ?? [];
    arr.push(g);
    bySub.set(g.subject, arr);
  }
  const rows = Array.from(bySub.entries())
    .sort((a, b) => a[0].localeCompare(b[0]))
    .map(([sub, list]) => {
      const avg = computeWeightedAverage(list);
      const yr = opts.finalGrades.find((f) => f.subject.toLowerCase() === sub.toLowerCase() && f.kind === "year");
      const marksHTML = list
        .map((g) => `<span class="mark">${esc(formatGradeVal(g.value_100))}${g.weight !== 1 ? `×${g.weight}` : ""}</span>`)
        .join("");
      return `<tr>
        <td>${esc(sub)}</td>
        <td>${marksHTML || "—"}</td>
        <td class="num">${esc(formatAvg(avg))}</td>
        <td class="center">${esc(yr?.raw_value ?? "—")}</td>
      </tr>`;
    })
    .join("");

  const remHTML =
    opts.remarks.length > 0
      ? `<h2 style="font-size:14px;margin:18px 0 6px;">${ru ? "Замечания (не влияют на средний балл)" : "Remarks (excluded from average)"}</h2>
         <table><thead><tr><th>${ru ? "Дата" : "Date"}</th><th>${ru ? "Предмет" : "Subject"}</th><th>${ru ? "Текст" : "Text"}</th></tr></thead>
         <tbody>${opts.remarks
           .map((r) => `<tr><td class="time">${esc(r.date.slice(0, 10))}</td><td>${esc(r.subject)}</td><td>${esc(r.text)}</td></tr>`)
           .join("")}</tbody></table>`
      : "";

  const title = ru ? "Ведомость оценок — ediary" : "Grade Report — ediary";
  openPrintWindow(
    title,
    `<h1>${esc(title)}</h1>
     <div class="meta">${esc(opts.owner || "—")} • ${esc(opts.academicYear || "")} • ${esc(opts.periodLabel)} • ${esc(new Date().toLocaleDateString(ru ? "ru-RU" : "en-US"))}</div>
     <table>
       <thead><tr><th>${ru ? "Предмет" : "Subject"}</th><th>${ru ? "Оценки" : "Grades"}</th><th class="num">${ru ? "Средний" : "Average"}</th><th class="center">${ru ? "Год" : "Year"}</th></tr></thead>
       <tbody>${rows}</tbody>
     </table>
     ${remHTML}
     <div class="foot">ediary</div>`,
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
  const title = ru ? "Расписание недели — ediary" : "Weekly Schedule — ediary";
  openPrintWindow(
    title,
    `<h1>${esc(title)}</h1>
     <div class="meta">${esc(opts.owner || "—")} • ${esc(new Date().toLocaleDateString(ru ? "ru-RU" : "en-US"))}</div>
     <div class="grid">${cards}</div>
     <div class="foot">ediary</div>`,
    opts.lang,
  );
}

/**
 * Generates a high-resolution (1080×1920) smartphone lockscreen wallpaper PNG
 * styled with the currently active theme colors.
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
  const bg = cs.getPropertyValue("--bg").trim() || "#0b1020";
  const surface = cs.getPropertyValue("--surface").trim() || "#12182b";
  const border = cs.getPropertyValue("--border").trim() || "#26304b";
  const text = cs.getPropertyValue("--text").trim() || "#f1f5f9";
  const muted = cs.getPropertyValue("--muted").trim() || "#9aa6bd";
  const accent = cs.getPropertyValue("--accent").trim() || "#818cf8";

  ctx.fillStyle = bg;
  ctx.fillRect(0, 0, W, H);

  // Subtle top glow leaving clean space for the lockscreen clock.
  const grad = ctx.createRadialGradient(W / 2, 180, 40, W / 2, 180, 620);
  grad.addColorStop(0, accent + "33");
  grad.addColorStop(1, "transparent");
  ctx.fillStyle = grad;
  ctx.fillRect(0, 0, W, 900);

  ctx.fillStyle = muted;
  ctx.font = "600 28px -apple-system, BlinkMacSystemFont, Inter, sans-serif";
  ctx.textAlign = "center";
  ctx.fillText(opts.title.toUpperCase(), W / 2, 410);

  const days = [0, 1, 2, 3, 4, 5];
  const padX = 56;
  const gap = 24;
  const colW = (W - padX * 2 - gap) / 2;
  const startY = 470;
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
    ctx.roundRect(x, y, colW, rowH, 28);
    ctx.fill();
    ctx.stroke();

    ctx.fillStyle = accent;
    ctx.font = "700 28px -apple-system, BlinkMacSystemFont, Inter, sans-serif";
    ctx.fillText(opts.weekdays[dIdx] ?? "", x + 28, y + 48);

    const list = opts.items
      .filter((it) => it.day === dIdx)
      .sort((a, b) => a.start_time.localeCompare(b.start_time))
      .slice(0, 8);

    let ly = y + 92;
    if (list.length === 0) {
      ctx.fillStyle = muted;
      ctx.font = "500 22px -apple-system, BlinkMacSystemFont, Inter, sans-serif";
      ctx.fillText("—", x + 28, ly);
    } else {
      for (const it of list) {
        ctx.fillStyle = muted;
        ctx.font = "600 20px ui-monospace, SFMono-Regular, monospace";
        ctx.fillText(it.start_time, x + 28, ly);
        ctx.fillStyle = it.isActivity ? accent : text;
        ctx.font = "500 22px -apple-system, BlinkMacSystemFont, Inter, sans-serif";
        const label = it.subject.length > 20 ? it.subject.slice(0, 19) + "…" : it.subject;
        ctx.fillText(label, x + 106, ly);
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
