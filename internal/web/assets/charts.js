"use strict";

(function () {
  const { esc, t, formatAvg, formatDuration, tierColor } = window.ED_I18N;

  function renderWeeklyChart(points, scale) {
    if (!points || points.length === 0) {
      return `<div class="empty-state">${esc(t("empty_grades"))}</div>`;
    }
    const w = 640;
    const h = 195;
    const padL = 44;
    const padR = 18;
    const padT = 18;
    const padB = 28;
    const plotW = w - padL - padR;
    const plotH = h - padT - padB;

    const vals = points
      .flatMap((p) => [p.cumulative_avg, p.week_avg])
      .filter((v) => v > 0);
    if (vals.length === 0) {
      return `<div class="empty-state">${esc(t("empty_grades"))}</div>`;
    }
    let minV = Math.min(...vals);
    let maxV = Math.max(...vals);
    if (maxV - minV < 0.4) {
      minV = Math.max(0, minV - 0.35);
      maxV += 0.35;
    } else {
      const margin = (maxV - minV) * 0.14;
      minV = Math.max(0, minV - margin);
      maxV += margin;
    }

    const xAt = (i) =>
      padL +
      (points.length === 1 ? plotW / 2 : (i / (points.length - 1)) * plotW);
    const yAt = (v) => padT + plotH - ((v - minV) / (maxV - minV || 1)) * plotH;

    const cumPts = points.map(
      (p, i) => `${xAt(i).toFixed(1)},${yAt(p.cumulative_avg).toFixed(1)}`,
    );
    const wkPts = points.map(
      (p, i) => `${xAt(i).toFixed(1)},${yAt(p.week_avg).toFixed(1)}`,
    );
    const areaPath =
      `M ${xAt(0).toFixed(1)},${(padT + plotH).toFixed(1)} ` +
      cumPts.map((pt) => `L ${pt}`).join(" ") +
      ` L ${xAt(points.length - 1).toFixed(1)},${(padT + plotH).toFixed(1)} Z`;

    let grid = "";
    for (let s = 0; s <= 3; s++) {
      const y = padT + (plotH * s) / 3;
      const val = maxV - ((maxV - minV) * s) / 3;
      grid += `<line x1="${padL}" y1="${y.toFixed(1)}" x2="${w - padR}" y2="${y.toFixed(1)}" stroke="var(--border)" stroke-dasharray="3 4"/>`;
      grid += `<text x="${padL - 8}" y="${(y + 4).toFixed(1)}" text-anchor="end" font-size="10.5" fill="var(--muted)">${esc(formatAvg(val, scale))}</text>`;
    }

    const step = Math.max(1, Math.ceil(points.length / 7));
    let labels = "";
    let dots = "";
    points.forEach((p, i) => {
      const cx = xAt(i).toFixed(1);
      const cy = yAt(p.cumulative_avg).toFixed(1);
      if (i % step === 0 || i === points.length - 1) {
        labels += `<text x="${cx}" y="${h - 7}" text-anchor="middle" font-size="10.5" fill="var(--muted)">${esc(p.label)}</text>`;
      }
      const tip = `${p.label} • ${formatAvg(p.cumulative_avg, scale)} (wk: ${formatAvg(p.week_avg, scale)}, n=${p.grade_count})`;
      dots += `<circle class="svg-dot" cx="${cx}" cy="${cy}" r="4" fill="var(--accent)" stroke="var(--surface)" stroke-width="2" data-tip="${esc(tip)}"/>`;
    });

    return `<div class="svg-wrap"><svg viewBox="0 0 ${w} ${h}" width="100%" height="${h}" role="img">
      <defs>
        <linearGradient id="edAreaGrad" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stop-color="var(--accent)" stop-opacity="0.24"/>
          <stop offset="100%" stop-color="var(--accent)" stop-opacity="0.01"/>
        </linearGradient>
      </defs>
      ${grid}
      <path d="${areaPath}" fill="url(#edAreaGrad)"/>
      <polyline fill="none" stroke="var(--info)" stroke-width="1.6" stroke-dasharray="4 4" opacity="0.7" points="${wkPts.join(" ")}"/>
      <polyline fill="none" stroke="var(--accent)" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round" points="${cumPts.join(" ")}"/>
      ${dots}
      ${labels}
    </svg></div>`;
  }

  function renderDistributionBars(buckets) {
    if (!buckets || buckets.length === 0) {
      return `<div class="empty-state">${esc(t("empty_grades"))}</div>`;
    }
    const maxCnt = Math.max(1, ...buckets.map((b) => b.count || 0));
    const total = buckets.reduce((a, b) => a + (b.count || 0), 0);
    if (total === 0) {
      return `<div class="empty-state">${esc(t("empty_grades"))}</div>`;
    }
    return buckets
      .map((b) => {
        const pct = Math.round(((b.count || 0) / maxCnt) * 100);
        const share = Math.round(((b.count || 0) / total) * 100);
        const tip = `${b.label}: ${b.count} (${share}%)`;
        return `<div class="bar-row" data-tip="${esc(tip)}">
          <div class="bar-lbl">${esc(b.label)}</div>
          <div class="bar-track"><div class="bar-fill" style="width:${pct}%;background:${tierColor(b.tier)}"></div></div>
          <div class="bar-val">${b.count} <span class="muted" style="font-weight:500">${share}%</span></div>
        </div>`;
      })
      .join("");
  }

  function renderCategoryBars(categories, scale) {
    if (!categories || categories.length === 0) {
      return `<div class="empty-state">${esc(t("empty_grades"))}</div>`;
    }
    const { categoryLabel } = window.ED_I18N;
    return categories
      .map((c) => {
        const pct = Math.max(4, Math.min(100, c.weight_share_pct || 0));
        const tip = `${categoryLabel(c.category)}: ${formatAvg(c.average, scale)} (n=${c.count}, ${c.weight_share_pct}%)`;
        return `<div class="bar-row" data-tip="${esc(tip)}">
          <div class="bar-lbl">${esc(categoryLabel(c.category))}</div>
          <div class="bar-track"><div class="bar-fill" style="width:${pct}%;background:var(--accent)"></div></div>
          <div class="bar-val">${esc(formatAvg(c.average, scale))}</div>
        </div>`;
      })
      .join("");
  }

  function renderHeatmapSVG(hm) {
    if (!hm || !hm.columns || hm.columns.length === 0) {
      return `<div class="empty-state">${esc(t("empty_sessions"))}</div>`;
    }
    const cell = 14;
    const gap = 4;
    const cols = hm.columns.length;
    const w = cols * (cell + gap) + 32;
    const h = 7 * (cell + gap) + 12;
    const dayLabels = ["M", "", "W", "", "F", "", "S"];
    let svg = `<div class="svg-wrap"><svg viewBox="0 0 ${w} ${h}" width="${w}" height="${h}" role="img">`;
    for (let d = 0; d < 7; d++) {
      if (dayLabels[d]) {
        svg += `<text x="12" y="${d * (cell + gap) + 14}" font-size="10" fill="var(--muted)">${dayLabels[d]}</text>`;
      }
    }
    for (let c = 0; c < cols; c++) {
      for (let d = 0; d < 7; d++) {
        const item = hm.columns[c][d];
        if (!item || item.future) continue;
        const lv = Math.max(0, Math.min(4, item.level || 0));
        const x = 26 + c * (cell + gap);
        const y = 3 + d * (cell + gap);
        const tip = `${item.date}: ${formatDuration(item.minutes)}`;
        svg += `<rect x="${x}" y="${y}" width="${cell}" height="${cell}" rx="3.5" fill="var(--heat-${lv})" data-tip="${esc(tip)}"/>`;
      }
    }
    svg += `</svg></div>`;
    return svg;
  }

  function renderPomodoroRing(remainingSec, totalSec, running, onBreak) {
    const r = 82;
    const circ = 2 * Math.PI * r;
    const ratio =
      totalSec > 0 ? Math.max(0, Math.min(1, remainingSec / totalSec)) : 1;
    const offset = circ * (1 - ratio);
    const stroke = onBreak
      ? "var(--info)"
      : running
        ? "var(--ok)"
        : "var(--accent)";
    const mm = String(Math.floor(remainingSec / 60)).padStart(2, "0");
    const ss = String(remainingSec % 60).padStart(2, "0");
    return `<div class="pomo-ring-wrap">
      <svg viewBox="0 0 184 184" width="184" height="184">
        <circle cx="92" cy="92" r="${r}" fill="none" stroke="var(--border)" stroke-width="9"/>
        <circle cx="92" cy="92" r="${r}" fill="none" stroke="${stroke}" stroke-width="9"
          stroke-linecap="round" stroke-dasharray="${circ.toFixed(1)}" stroke-dashoffset="${offset.toFixed(1)}"/>
      </svg>
      <div>
        <div class="pomo-clock" id="pomo-clock">${mm}:${ss}</div>
        <div class="muted" style="font-size:12px;margin-top:4px">${esc(onBreak ? t("pomo_break") : t("pomo_work"))}</div>
      </div>
    </div>`;
  }

  window.ED_CHARTS = {
    renderWeeklyChart,
    renderDistributionBars,
    renderCategoryBars,
    renderHeatmapSVG,
    renderPomodoroRing,
  };
})();
