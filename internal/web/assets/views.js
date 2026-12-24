"use strict";

(function () {
  const {
    t,
    esc,
    getLang,
    formatDuration,
    formatSignedDuration,
    formatGrade,
    formatAvg,
    tierClass,
    categoryLabel,
    attendanceLabel,
    attendanceBadgeClass,
  } = window.ED_I18N;
  const {
    renderWeeklyChart,
    renderDistributionBars,
    renderCategoryBars,
    renderHeatmapSVG,
    renderPomodoroRing,
  } = window.ED_CHARTS;

  function roDisabled(state) {
    return state.isArchive ? " disabled" : "";
  }

  // ── 1. Overview (Bento Dashboard + Weekly Review) ────────────────────────

  function renderOverview(state) {
    const data = state.summaryData;
    if (!data || !data.summary) return `<div class="empty-state">…</div>`;
    const sum = data.summary;
    const scale = sum.grading_scale || "5";
    const wr = data.weekly_review;

    const kpiAvgSub =
      sum.credit_gpa && sum.credit_gpa.valid
        ? `${t("kpi_grades_sub", { n: sum.total_grades })} • ${t("kpi_credit_gpa")}: ${formatAvg(sum.credit_gpa.avg, scale)}`
        : t("kpi_grades_sub", { n: sum.total_grades });
    const loadKey = `load_${(sum.workload && sum.workload.level) || "low"}`;

    let html = `<div class="kpi-grid">
      <div class="kpi-card" style="--kpi-accent:var(--accent)">
        <div class="kpi-label">${esc(t("kpi_avg"))}</div>
        <div class="kpi-val">${esc(formatAvg(sum.overall_avg, scale))}</div>
        <div class="kpi-sub">${esc(kpiAvgSub)}</div>
      </div>
      <div class="kpi-card" style="--kpi-accent:${sum.overdue_hw > 0 ? "var(--err)" : "var(--ok)"}">
        <div class="kpi-label">${esc(t("kpi_hw"))}</div>
        <div class="kpi-val">${sum.active_hw}</div>
        <div class="kpi-sub">${esc(sum.overdue_hw > 0 ? t("kpi_overdue", { n: sum.overdue_hw }) : t("kpi_on_track"))}</div>
      </div>
      <div class="kpi-card" style="--kpi-accent:var(--info)">
        <div class="kpi-label">${esc(t("kpi_focus"))}</div>
        <div class="kpi-val">${esc(formatDuration(sum.focus_today_min || 0))}</div>
        <div class="kpi-sub">${esc(t("kpi_streak", { w: formatDuration(sum.focus_week_min || 0), d: sum.streak_days || 0 }))}</div>
        ${
          data.goal_progress && data.goal_progress.daily_goal_min > 0
            ? `<div class="progress-track" style="margin-top:8px" title="${data.goal_progress.daily_percent}% (${esc(formatDuration(data.goal_progress.today_minutes))} / ${esc(formatDuration(data.goal_progress.daily_goal_min))})"><div class="progress-fill" style="width:${data.goal_progress.daily_percent}%"></div></div>`
            : ""
        }
      </div>
      <div class="kpi-card" style="--kpi-accent:${sum.due_reviews > 0 ? "var(--warn)" : "var(--ok)"}">
        <div class="kpi-label">${esc(t("kpi_review"))}</div>
        <div class="kpi-val">${sum.due_reviews}</div>
        <div class="kpi-sub">${esc(t("kpi_load", { lvl: t(loadKey) }))}</div>
      </div>
    </div>`;

    // Weekly Review Strip
    if (wr) {
      const deltaStr = wr.has_prior_overall
        ? ` (${wr.overall_delta >= 0 ? "+" : ""}${wr.overall_delta.toFixed(2)})`
        : "";
      html += `<section class="card">
        <div class="card-head">
          <h2 class="card-title">${esc(t("sec_weekly_review"))}</h2>
          <div class="card-actions">
            <span class="badge">${esc(wr.start_date)} – ${esc(wr.end_date)}</span>
            <button type="button" class="btn btn-xs btn-primary" data-action="open-weekly-wizard">${esc(t("btn_weekly_wizard"))}</button>
            <button type="button" class="btn btn-xs btn-ghost" data-action="open-wrapped">${esc(t("btn_wrapped"))}</button>
          </div>
        </div>
        <div class="week-strip">
          <div class="week-metric">
            <div class="lbl">${esc(t("wr_grades"))}</div>
            <div class="val">${wr.grades_count} <span class="muted" style="font-size:13px">${esc(formatAvg(wr.grades_avg, scale))}</span></div>
            <div class="sub">${esc(formatAvg(wr.overall_avg_now, scale))}${esc(deltaStr)}</div>
          </div>
          <div class="week-metric">
            <div class="lbl">${esc(t("wr_hw"))}</div>
            <div class="val">${wr.completed_hw_count} ✓</div>
            <div class="sub">${wr.active_hw_count} ${esc(t("kpi_hw").toLowerCase())} (${wr.overdue_hw_count} !)</div>
          </div>
          <div class="week-metric">
            <div class="lbl">${esc(t("wr_focus"))}</div>
            <div class="val">${esc(formatDuration(wr.focus_minutes))}</div>
            <div class="sub">${esc(formatSignedDuration(wr.focus_delta_min))} • 🔥 ${wr.streak_days}d</div>
          </div>
          <div class="week-metric">
            <div class="lbl">${esc(t("wr_review"))}</div>
            <div class="val">${wr.reviews_completed}</div>
            <div class="sub">${esc(t("kpi_review"))}: ${wr.reviews_due}</div>
          </div>
        </div>
        ${
          wr.top_priority
            ? `<div class="prio-callout">
              <div><strong>${esc(t("wr_priority"))}:</strong> ${esc(wr.top_priority.subject)} — ${esc(formatAvg(wr.top_priority.average, scale))} (${wr.top_priority.upcoming_hw} HW, ${wr.top_priority.upcoming_exams} Ex)</div>
              <button type="button" class="btn btn-xs btn-primary" data-action="open-whatif" data-subject="${esc(wr.top_priority.subject)}">${esc(t("tab_whatif"))}</button>
            </div>`
            : `<div class="muted" style="font-size:13px">✓ ${esc(t("wr_balanced"))}</div>`
        }
      </section>`;
    }

    // Main Bento Row: Priority Queue + Today Schedule
    html += `<div class="grid-asymm">
      <section class="card">
        <div class="card-head">
          <h2 class="card-title">${esc(t("sec_queue"))}</h2>
          <div class="card-actions">
            <button type="button" class="btn btn-xs btn-primary" data-action="modal-grade"${roDisabled(state)}>${esc(t("btn_add_grade"))}</button>
            <button type="button" class="btn btn-xs btn-ghost" data-action="modal-hw"${roDisabled(state)}>${esc(t("btn_add_hw"))}</button>
          </div>
        </div>
        ${
          !sum.smart_queue || sum.smart_queue.length === 0
            ? `<div class="empty-state">✓ ${esc(t("empty_queue"))}</div>`
            : `<div class="queue-list">${sum.smart_queue
                .slice(0, 6)
                .map(
                  (it) => `
              <div class="queue-item">
                <div class="queue-main">
                  <div class="queue-title">
                    <span class="badge ${it.kind === "exam" ? "badge-err" : "badge-accent"}">${esc(it.kind.toUpperCase())}</span>
                    ${esc(it.subject)} — ${esc(it.title)}
                  </div>
                  <div class="queue-meta">
                    <span>${esc(it.due_date || "")}</span>
                    ${it.est_minutes ? `<span>~${esc(formatDuration(it.est_minutes))}</span>` : ""}
                    ${it.priority ? `<span class="badge badge-warn">!</span>` : ""}
                  </div>
                </div>
                <div class="card-actions">
                  ${
                    it.kind === "hw"
                      ? `<button type="button" class="btn btn-xs btn-ghost" data-action="toggle-hw" data-id="${it.id}"${roDisabled(state)}>✓</button>`
                      : `<button type="button" class="btn btn-xs btn-ghost" data-action="toggle-exam" data-id="${it.id}"${roDisabled(state)}>✓</button>`
                  }
                  <button type="button" class="btn btn-xs btn-ghost" data-action="focus-target" data-kind="${esc(it.kind)}" data-id="${it.id}" data-subject="${esc(it.subject)}" data-title="${esc(it.title)}"${roDisabled(state)}>🍅</button>
                </div>
              </div>`,
                )
                .join("")}</div>`
        }
      </section>

      <section class="card">
        <div class="card-head">
          <h2 class="card-title">${esc(t("sec_today_sched"))}</h2>
          <button type="button" class="btn btn-xs btn-ghost" data-nav="schedule">${esc(t("nav_schedule"))} →</button>
        </div>
        ${
          !sum.today_lessons || sum.today_lessons.length === 0
            ? `<div class="empty-state">${esc(t("empty_lessons"))}</div>`
            : `<div class="queue-list">${sum.today_lessons
                .map(
                  (l) => `
              <div class="queue-item">
                <div class="queue-main">
                  <div class="queue-title"><code>${esc(l.start_time)}</code> ${esc(l.subject)} ${l.overridden ? `<span class="badge badge-warn">sub</span>` : ""}</div>
                  <div class="queue-meta">${l.room ? `${esc(t("col_room"))}: ${esc(l.room)}` : ""}${l.notes ? ` • ${esc(l.notes)}` : ""}</div>
                </div>
              </div>`,
                )
                .join("")}</div>`
        }
      </section>
    </div>`;

    // Charts Row
    html += `<div class="grid-2">
      <section class="card">
        <div class="card-head"><h2 class="card-title">${esc(t("sec_weekly_trend"))}</h2></div>
        ${renderWeeklyChart(data.weekly, scale)}
      </section>
      <section class="card">
        <div class="card-head"><h2 class="card-title">${esc(t("sec_distribution"))}</h2></div>
        ${renderDistributionBars(data.buckets || sum.buckets)}
      </section>
    </div>`;

    // Academic Health Score & Grade Forecast
    const health = data.health;
    if (health) {
      const ru = getLang() === "ru";
      const hAccent =
        health.score >= 85
          ? "var(--ok)"
          : health.score >= 70
            ? "var(--info)"
            : health.score >= 50
              ? "var(--warn)"
              : "var(--err)";
      const bars = [
        [ru ? "Средний балл" : "GPA", health.gpa_score, 35],
        [ru ? "ДЗ в срок" : "HW", health.hw_score, 25],
        [ru ? "Фокус" : "Focus", health.focus_score, 20],
        [ru ? "Посещаемость" : "Attendance", health.attendance_score, 10],
        [ru ? "Повторение" : "Review", health.review_score, 10],
      ];
      html += `<section class="card">
        <div class="card-head">
          <h2 class="card-title">🩺 ${esc(ru ? "Индекс успеваемости" : "Academic Health")}</h2>
          <span class="badge" style="background:${hAccent};color:#fff;font-weight:700">${health.score}/100 · ${esc(health.grade)}</span>
        </div>
        <div style="display:grid;grid-template-columns:repeat(auto-fit,minmax(130px,1fr));gap:10px">
          ${bars
            .map(
              ([lbl, val, maxV]) => `<div>
              <div class="muted" style="font-size:11.5px;display:flex;justify-content:space-between;margin-bottom:4px">
                <span>${esc(lbl)}</span><strong>${val}/${maxV}</strong>
              </div>
              <div class="progress-track"><div class="progress-fill" style="width:${Math.round((val * 100) / maxV)}%"></div></div>
            </div>`,
            )
            .join("")}
        </div>
        ${
          health.tips && health.tips.length > 0
            ? (() => {
                const tipMeta = {
                  overdue_hw: [ru ? "Закройте просроченные ДЗ" : "Clear overdue homework", "homework"],
                  at_risk_subjects: [ru ? "Подтяните предметы в риске" : "Boost at-risk subjects", "stats"],
                  declining_trend: [ru ? "Обратите внимание на спад" : "Watch declining trends", "stats"],
                  review_backlog: [ru ? "Разберите очередь повторений" : "Clear SM-2 review backlog", "review"],
                  focus_daily_gap: [ru ? "Доберите дневную цель фокуса" : "Hit today's focus goal", "focus"],
                  attendance_warn: [ru ? "Проверьте пропуски" : "Check attendance warnings", "attendance"],
                };
                return `<div class="chip-bar" style="margin-top:12px">${health.tips
                  .map((k) => {
                    const m = tipMeta[k];
                    if (!m) return "";
                    return `<button type="button" class="chip" data-nav="${m[1]}">💡 ${esc(m[0])}</button>`;
                  })
                  .join("")}</div>`;
              })()
            : ""
        }
      </section>`;
      const fc = (health.forecasts || []).slice(0, 6);
      if (fc.length > 0) {
        const trendIcon = (tr) =>
          tr === "up" ? "↑" : tr === "down" ? "↓" : "→";
        const riskCls = (r) =>
          r === "at_risk"
            ? "badge-err"
            : r === "borderline"
              ? "badge-warn"
              : r === "strong"
                ? "badge-ok"
                : "badge-accent";
        html += `<section class="card">
          <div class="card-head"><h2 class="card-title">📈 ${esc(ru ? "Прогноз оценок" : "Grade Forecast")}</h2></div>
          <div class="table-wrap">
            <table>
              <thead><tr>
                <th>${esc(t("col_subject"))}</th>
                <th class="num">${esc(ru ? "Сейчас" : "Now")}</th>
                <th class="num">${esc(ru ? "Прогноз" : "Projected")}</th>
                <th class="num">${esc(ru ? "Тренд" : "Trend")}</th>
                <th>${esc(ru ? "Статус" : "Status")}</th>
              </tr></thead>
              <tbody>
                ${fc
                  .map(
                    (f) => `<tr>
                  <td><button type="button" class="link-btn" data-action="open-whatif" data-subject="${esc(f.subject)}">${esc(f.subject)}</button></td>
                  <td class="num">${esc(formatAvg(f.current_avg, scale))}</td>
                  <td class="num"><strong>${esc(formatAvg(f.projected_avg, scale))}</strong></td>
                  <td class="num ${f.trend === "up" ? "ok" : f.trend === "down" ? "err" : "muted"}">${trendIcon(f.trend)}</td>
                  <td><span class="badge ${riskCls(f.risk)}">${esc(f.risk.replace("_", " "))}</span></td>
                </tr>`,
                  )
                  .join("")}
              </tbody>
            </table>
          </div>
        </section>`;
      }
    }

    // Subjects to Watch
    const riskSubjects = data.risk_subjects || sum.risk_subjects || [];
    if (riskSubjects.length > 0) {
      html += `<section class="card">
        <div class="card-head"><h2 class="card-title">${esc(t("sec_risk"))}</h2></div>
        <div class="chip-bar">
          ${riskSubjects
            .map(
              (rs) => `
            <button type="button" class="chip" data-action="open-whatif" data-subject="${esc(rs.subject)}">
              ${esc(rs.subject)} · <strong>${esc(formatAvg(rs.average, scale))}</strong>
            </button>`,
            )
            .join("")}
        </div>
      </section>`;
    }

    return html;
  }

  // ── 2. Grades & Remarks ──────────────────────────────────────────────────

  function renderGrades(state) {
    const data = state.viewData || {};
    const grades = data.grades || [];
    const remarks = data.remarks || [];
    const dropped = data.dropped_ids || {};
    const scale = data.scale || "5";
    const frozenSet = new Set(data.frozen_periods || []);
    const isCurPeriodFrozen = state.period > 0 && frozenSet.has(state.period);

    const freezeBtn =
      state.period > 0
        ? isCurPeriodFrozen
          ? `<button type="button" class="btn btn-sm btn-ghost" data-action="unfreeze-period" data-period="${state.period}"${roDisabled(state)}>🔓 ${esc(t("btn_unfreeze"))}</button>`
          : `<button type="button" class="btn btn-sm btn-ghost" data-action="freeze-period" data-period="${state.period}"${roDisabled(state)}>🔒 ${esc(t("btn_freeze"))}</button>`
        : "";

    let html = `<div class="toolbar">
      <div class="toolbar-group">
        <input id="view-search" type="search" value="${esc(state.search)}" placeholder="${esc(t("filter_placeholder"))}" />
        ${isCurPeriodFrozen ? `<span class="badge badge-warn">🔒 ${esc(t("frozen_tag"))}</span>` : ""}
      </div>
      <div class="toolbar-group">
        ${freezeBtn}
        <button type="button" class="btn btn-ghost btn-sm" data-action="modal-remark"${roDisabled(state)}>${esc(t("btn_add_remark"))}</button>
        <button type="button" class="btn btn-primary btn-sm" data-action="modal-grade"${roDisabled(state)}>${esc(t("btn_add_grade"))}</button>
      </div>
    </div>`;

    const selSet = state.selGrades || new Set();
    const selCount = grades.filter((g) => selSet.has(g.id)).length;
    const pCount =
      (state.summaryData && state.summaryData.period_count) || 4;
    if (selCount > 0 && !state.isArchive) {
      const ru = getLang() === "ru";
      const moveBtns = Array.from({ length: pCount }, (_, i) => i + 1)
        .filter((p) => !frozenSet.has(p))
        .map(
          (p) =>
            `<button type="button" class="btn btn-xs btn-ghost" data-action="bulk-grades" data-bulk="move_period" data-period="${p}">→ P${p}</button>`,
        )
        .join("");
      html += `<div class="toolbar" style="background:var(--surface-2);border:1px solid var(--border);border-radius:10px;padding:8px 12px;margin-bottom:10px">
        <div class="toolbar-group"><strong>${selCount}</strong> ${esc(ru ? "выбрано" : "selected")}</div>
        <div class="toolbar-group">
          <button type="button" class="btn btn-xs btn-ghost" data-action="bulk-grades" data-bulk="toggle_draft">${esc(ru ? "Черновик" : "Draft")}</button>
          ${moveBtns}
          <button type="button" class="btn btn-xs btn-danger" data-action="bulk-grades" data-bulk="delete">${esc(t("btn_delete"))}</button>
          <button type="button" class="btn btn-xs btn-ghost" data-action="bulk-clear">✕</button>
        </div>
      </div>`;
    }

    html += `<section class="card">
      <div class="table-wrap">
        ${
          grades.length === 0
            ? `<div class="empty-state">${esc(t("empty_grades"))}</div>`
            : `<table>
              <thead>
                <tr>
                  <th style="width:28px"><input type="checkbox" id="grade-sel-all"${grades.length > 0 && selCount === grades.length ? " checked" : ""}${roDisabled(state)} /></th>
                  <th>${esc(t("col_date"))}</th>
                  <th>${esc(t("col_period"))}</th>
                  <th>${esc(t("col_subject"))}</th>
                  <th class="num">${esc(t("col_grade"))}</th>
                  <th class="num">${esc(t("col_weight"))}</th>
                  <th>${esc(t("col_category"))}</th>
                  <th>${esc(t("col_comment"))}</th>
                  <th class="actions"></th>
                </tr>
              </thead>
              <tbody>
                ${grades
                  .map((g) => {
                    const isDropped = !!dropped[g.id];
                    const isLocked = frozenSet.has(g.period);
                    const dateStr = (g.date || "").slice(0, 10);
                    return `<tr class="${isDropped ? "row-muted" : ""}">
                    <td><input type="checkbox" class="grade-sel" data-id="${g.id}"${selSet.has(g.id) ? " checked" : ""}${isLocked || state.isArchive ? " disabled" : ""} /></td>
                    <td><code>${esc(dateStr)}</code></td>
                    <td>P${g.period}${isLocked ? " 🔒" : ""}</td>
                    <td><button type="button" class="link-btn" data-action="modal-subject-by-name" data-subject="${esc(g.subject)}"${roDisabled(state)}>${esc(g.subject)}</button></td>
                    <td class="num">
                      <button type="button" class="badge ${g.draft ? "badge-warn" : "badge-accent"}" style="border:0;cursor:${isLocked || state.isArchive ? "default" : "pointer"}" data-action="toggle-grade-draft" data-id="${g.id}" title="${esc(getLang() === "ru" ? "Переключить черновик" : "Toggle draft")}"${isLocked || state.isArchive ? " disabled" : ""}>${esc(formatGrade(g.value_100, scale))}${g.draft ? " ~" : ""}</button>
                      ${isDropped ? `<span class="badge">drop</span>` : ""}
                    </td>
                    <td class="num">×${g.weight}</td>
                    <td>${esc(categoryLabel(g.category))}</td>
                    <td class="muted">${esc(g.comment || "")}</td>
                    <td class="actions">
                      <button type="button" class="btn btn-xs btn-ghost" data-action="grade-sm2" data-id="${g.id}"${roDisabled(state)}>${esc(t("btn_to_sm2"))}</button>
                      <button type="button" class="btn btn-xs btn-ghost" data-action="edit-grade" data-id="${g.id}"${isLocked || state.isArchive ? " disabled" : ""}>${esc(t("btn_edit"))}</button>
                      <button type="button" class="btn btn-xs btn-danger" data-action="del-grade" data-id="${g.id}"${isLocked || state.isArchive ? " disabled" : ""}>${esc(t("btn_delete"))}</button>
                    </td>
                  </tr>`;
                  })
                  .join("")}
              </tbody>
            </table>`
        }
      </div>
    </section>`;

    if (remarks.length > 0) {
      html += `<section class="card">
        <div class="card-head"><h2 class="card-title">❗ ${esc(t("btn_add_remark").replace("+ ", ""))} (${remarks.length})</h2></div>
        <div class="queue-list">
          ${remarks
            .map(
              (r) => `
            <div class="queue-item ${r.resolved ? "row-muted" : ""}">
              <div class="queue-main">
                <div class="queue-title">
                  <span class="badge ${r.resolved ? "badge-ok" : "badge-err"}">${r.resolved ? "✓" : "!"}</span>
                  ${esc(r.subject)} — ${esc(r.text)}
                </div>
                <div class="queue-meta"><code>${esc((r.date || "").slice(0, 10))}</code> • P${r.period}</div>
              </div>
              <div class="card-actions">
                <button type="button" class="btn btn-xs btn-ghost" data-action="toggle-remark" data-id="${r.id}"${roDisabled(state)}>✓</button>
                <button type="button" class="btn btn-xs btn-ghost" data-action="remark-sm2" data-id="${r.id}"${roDisabled(state)}>${esc(t("btn_to_sm2"))}</button>
                <button type="button" class="btn btn-xs btn-danger" data-action="del-remark" data-id="${r.id}"${roDisabled(state)}>${esc(t("btn_delete"))}</button>
              </div>
            </div>`,
            )
            .join("")}
        </div>
      </section>`;
    }
    return html;
  }

  // ── 3. Homework ──────────────────────────────────────────────────────────

  function renderHomework(state) {
    const data = state.viewData || {};
    const hws = data.homeworks || [];
    const tags = data.tags || [];

    let html = `<div class="toolbar">
      <div class="toolbar-group">
        <input id="view-search" type="search" value="${esc(state.search)}" placeholder="${esc(t("filter_placeholder"))}" />
        <label class="ctrl-check">
          <input type="checkbox" id="hw-active-only"${state.hwActiveOnly ? " checked" : ""} />
          <span>${esc(t("hide_done"))}</span>
        </label>
      </div>
      <div class="toolbar-group">
        ${
          hws.some((h) => h.done)
            ? `<button type="button" class="btn btn-ghost btn-sm" data-action="clear-done-hw"${roDisabled(state)}>🧹 ${esc(getLang() === "ru" ? "Очистить выполненные" : "Clear done")}</button>`
            : ""
        }
        <button type="button" class="btn btn-primary btn-sm" data-action="modal-hw"${roDisabled(state)}>${esc(t("btn_add_hw"))}</button>
      </div>
    </div>`;

    if (tags.length > 0) {
      html += `<div class="chip-bar">
        <button type="button" class="chip ${state.hwTag === "" ? "active" : ""}" data-action="hw-tag" data-tag="">${esc(t("all_tags"))}</button>
        ${tags.map((tg) => `<button type="button" class="chip ${state.hwTag === tg ? "active" : ""}" data-action="hw-tag" data-tag="${esc(tg)}">#${esc(tg)}</button>`).join("")}
      </div>`;
    }

    html += `<section class="card">
      ${
        hws.length === 0
          ? `<div class="empty-state">${esc(t("empty_hw"))}</div>`
          : `<div class="queue-list">${hws
              .map(
                (h) => `
            <div class="queue-item ${h.done ? "row-done" : ""}" style="align-items:flex-start">
              <div class="queue-main">
                <div class="queue-title">
                  ${h.priority ? `<span class="badge badge-warn">!</span> ` : ""}
                  <strong>${esc(h.subject)}</strong> — ${esc(h.task)}
                </div>
                <div class="queue-meta">
                  <span>📅 ${esc(h.due_date)}</span>
                  ${h.recurrence ? `<span class="badge">↻ ${esc(h.recurrence)}</span>` : ""}
                  ${h.est_minutes ? `<span>~${esc(formatDuration(h.est_minutes))}</span>` : ""}
                  ${(h.tags || []).map((tg) => `<span class="badge badge-accent">#${esc(tg)}</span>`).join("")}
                  ${h.link && /^https?:\/\//i.test(h.link) ? `<a href="${esc(h.link)}" target="_blank" rel="noopener noreferrer">🔗 link</a>` : ""}
                </div>
                ${
                  h.subtasks && h.subtasks.length > 0
                    ? `<div class="subtasks">${h.subtasks
                        .map(
                          (st) => `
                      <div class="subtask-row ${st.done ? "done" : ""}">
                        <button type="button" class="btn btn-xs btn-ghost" data-action="toggle-subtask" data-id="${h.id}" data-sid="${st.id}"${roDisabled(state)}>${st.done ? "✓" : "○"}</button>
                        <span>${esc(st.title)}</span>
                        ${st.due_date ? `<span class="badge">${esc(st.due_date)}</span>` : ""}
                        ${st.est_minutes ? `<span class="muted xs">~${esc(formatDuration(st.est_minutes))}</span>` : ""}
                        <button type="button" class="btn btn-xs btn-danger" data-action="del-subtask" data-id="${h.id}" data-sid="${st.id}"${roDisabled(state)}>×</button>
                      </div>`,
                        )
                        .join("")}</div>`
                    : ""
                }
                ${
                  !state.isArchive
                    ? `<form class="subtask-add-form" data-hw-id="${h.id}" style="display:flex;gap:6px;margin-top:8px;flex-wrap:wrap;max-width:480px">
                      <input type="text" name="title" placeholder="${esc(t("subtask_placeholder"))}" style="padding:4px 8px;font-size:12px;flex:1;min-width:140px" />
                      <input type="date" name="due_date" style="padding:3px 6px;font-size:11px" title="Milestone due date" />
                      <input type="number" name="est_minutes" min="0" max="1440" placeholder="min" style="padding:3px 6px;font-size:11px;width:58px" title="Estimated minutes" />
                      <button type="submit" class="btn btn-xs btn-ghost">+</button>
                    </form>`
                    : ""
                }
              </div>
              <div class="card-actions">
                <button type="button" class="btn btn-xs btn-ghost" data-action="toggle-hw" data-id="${h.id}"${roDisabled(state)}>${esc(h.done ? t("btn_reopen") : t("btn_done"))}</button>
                <button type="button" class="btn btn-xs btn-ghost" data-action="edit-hw" data-id="${h.id}"${roDisabled(state)}>${esc(t("btn_edit"))}</button>
                <button type="button" class="btn btn-xs btn-danger" data-action="del-hw" data-id="${h.id}"${roDisabled(state)}>${esc(t("btn_delete"))}</button>
              </div>
            </div>`,
              )
              .join("")}</div>`
      }
    </section>`;

    return html;
  }

  // ── 4. Exams & Exam Prep Tracker ─────────────────────────────────────────

  function renderClozeHTML(prompt, revealed) {
    const raw = String(prompt || "");
    if (!raw.includes("{{")) return esc(raw);
    const re = /\{\{([^{}]+)\}\}/g;
    let out = "";
    let last = 0;
    let m;
    while ((m = re.exec(raw)) !== null) {
      out += esc(raw.slice(last, m.index));
      const inner = m[1].replace(/^c\d+::/, "");
      const sep = inner.indexOf("::");
      const ans = (sep >= 0 ? inner.slice(0, sep) : inner).trim();
      const hint = sep >= 0 ? inner.slice(sep + 2).trim() : "";
      if (!ans) {
        out += esc(m[0]);
      } else if (!revealed) {
        out += `<span class="cloze-blank">${esc(hint ? `[${hint}]` : "[...]")}</span>`;
      } else {
        out += `<span class="cloze-ans">${esc(ans)}</span>`;
      }
      last = m.index + m[0].length;
    }
    out += esc(raw.slice(last));
    return out;
  }

  function formatMockClock(sec) {
    const s = Math.max(0, Math.floor(sec || 0));
    const h = String(Math.floor(s / 3600)).padStart(2, "0");
    const m = String(Math.floor((s % 3600) / 60)).padStart(2, "0");
    const ss = String(s % 60).padStart(2, "0");
    return `${h}:${m}:${ss}`;
  }

  function renderExams(state) {
    const data = state.viewData || {};
    const exams = data.exams || [];
    const tracks = data.prep_tracks || [];

    let html = `<div class="toolbar">
      <div class="toolbar-group">
        <input id="view-search" type="search" value="${esc(state.search)}" placeholder="${esc(t("filter_placeholder"))}" />
        <label class="ctrl-check">
          <input type="checkbox" id="exams-upcoming-only"${state.examsUpcomingOnly ? " checked" : ""} />
          <span>${esc(t("upcoming_only"))}</span>
        </label>
      </div>
      <div class="toolbar-group">
        <button type="button" class="btn btn-ghost btn-sm" data-action="modal-track"${roDisabled(state)}>${esc(t("btn_add_track"))}</button>
        <button type="button" class="btn btn-primary btn-sm" data-action="modal-exam"${roDisabled(state)}>${esc(t("btn_add_exam"))}</button>
      </div>
    </div>`;

    html += `<section class="card">
      <div class="table-wrap">
        ${
          exams.length === 0
            ? `<div class="empty-state">${esc(t("empty_exams"))}</div>`
            : `<table>
              <thead>
                <tr>
                  <th>${esc(t("col_date"))}</th>
                  <th>${esc(t("col_subject"))}</th>
                  <th>${esc(t("col_type"))}</th>
                  <th>${esc(t("col_title"))}</th>
                  <th>${esc(t("col_room"))}</th>
                  <th class="actions"></th>
                </tr>
              </thead>
              <tbody>
                ${exams
                  .map(
                    (ex) => `<tr class="${ex.prepared ? "row-done" : ""}">
                  <td><code>${esc(ex.date)}</code></td>
                  <td><strong>${esc(ex.subject)}</strong></td>
                  <td><span class="badge">${esc(ex.kind || "")}</span></td>
                  <td>${esc(ex.title)}${ex.notes ? `<div class="muted" style="font-size:12px">${esc(ex.notes)}</div>` : ""}</td>
                  <td>${esc(ex.room || "—")}</td>
                  <td class="actions">
                    <button type="button" class="btn btn-xs btn-ghost" data-action="toggle-exam" data-id="${ex.id}"${roDisabled(state)}>${ex.prepared ? "✓" : "○"}</button>
                    <button type="button" class="btn btn-xs btn-ghost" data-action="edit-exam" data-id="${ex.id}"${roDisabled(state)}>${esc(t("btn_edit"))}</button>
                    <button type="button" class="btn btn-xs btn-danger" data-action="del-exam" data-id="${ex.id}"${roDisabled(state)}>${esc(t("btn_delete"))}</button>
                  </td>
                </tr>`,
                  )
                  .join("")}
              </tbody>
            </table>`
        }
      </div>
    </section>`;

    html += `<section class="card">
      <div class="card-head">
        <h2 class="card-title">🎯 ${esc(t("nav_exams"))}</h2>
        <button type="button" class="btn btn-xs btn-ghost" data-action="modal-track"${roDisabled(state)}>${esc(t("btn_add_track"))}</button>
      </div>
      ${
        tracks.length === 0
          ? `<div class="empty-state">${esc(t("empty_tracks"))}</div>`
          : tracks
              .map((tr) => {
                const topics = tr.topics || [];
                const mocks = tr.mocks || [];
                const mastered = topics.filter(
                  (tp) => tp.status === "mastered",
                ).length;
                const pct = topics.length
                  ? Math.round((mastered * 100) / topics.length)
                  : 0;
                return `<div class="prep-card">
              <div class="card-head" style="margin-bottom:6px">
                <div>
                  <strong>${esc(tr.title)}</strong>
                  <span class="badge badge-accent">${esc(tr.exam_type || tr.subject)}</span>
                  <span class="muted" style="margin-left:6px;font-size:12px">${esc(tr.subject)} • ${tr.target_score}/${tr.max_score}${tr.exam_date ? ` • ${esc(tr.exam_date)}` : ""}</span>
                </div>
                <div class="card-actions">
                  <button type="button" class="btn btn-xs btn-primary" data-action="mock-timer-start" data-track-id="${tr.id}"${roDisabled(state)}>▶ ${esc(t("btn_mock_timer"))}</button>
                  <button type="button" class="btn btn-xs btn-ghost" data-action="modal-mock" data-track-id="${tr.id}"${roDisabled(state)}>+ Mock</button>
                  <button type="button" class="btn btn-xs btn-ghost" data-action="edit-track" data-id="${tr.id}"${roDisabled(state)}>${esc(t("btn_edit"))}</button>
                  <button type="button" class="btn btn-xs btn-danger" data-action="del-track" data-id="${tr.id}"${roDisabled(state)}>${esc(t("btn_delete"))}</button>
                </div>
              </div>
              ${
                state.mockRun && state.mockRun.trackID === tr.id
                  ? `<div class="mock-timer-panel">
                      <div class="mock-timer-head">
                        <div>
                          <span id="mock-timer-clock" class="mock-timer-clock">${formatMockClock(state.mockRun.elapsedSec)}</span>
                          <span class="badge ${state.mockRun.running ? "badge-ok" : "badge-warn"}" style="margin-left:8px">${esc(state.mockRun.running ? t("mock_timer_running") : t("mock_timer_paused"))}</span>
                        </div>
                        <div class="card-actions">
                          <button type="button" class="btn btn-xs btn-ghost" data-action="mock-timer-toggle">${state.mockRun.running ? "⏸" : "▶"}</button>
                          <button type="button" class="btn btn-xs btn-primary" data-action="mock-timer-finish">${esc(t("mock_finish_save"))}</button>
                          <button type="button" class="btn btn-xs btn-danger" data-action="mock-timer-cancel">✕</button>
                        </div>
                      </div>
                      <form class="mock-mistake-form" style="display:flex;gap:6px;flex-wrap:wrap;margin-bottom:8px">
                        <select name="topic_id" class="ctrl-select" style="font-size:12px">
                          <option value="0">—</option>
                          ${topics.map((tp) => `<option value="${tp.id}">${esc(tp.title)}</option>`).join("")}
                        </select>
                        <input type="text" name="note" placeholder="${esc(t("mock_add_mistake"))}..." style="flex:1;min-width:160px;padding:5px 8px;font-size:12px" />
                        <button type="submit" class="btn btn-xs btn-ghost">+ ${esc(t("mock_add_mistake"))}</button>
                      </form>
                      ${(state.mockRun.mistakes || [])
                        .map(
                          (ms, idx) => `<div class="topic-row"><span>${ms.topic_title ? `<span class="badge">${esc(ms.topic_title)}</span> ` : ""}${esc(ms.note)}</span><button type="button" class="btn btn-xs btn-danger" data-action="mock-mistake-del" data-idx="${idx}">×</button></div>`,
                        )
                        .join("")}
                    </div>`
                  : ""
              }
              <div class="muted" style="font-size:12px">${mastered}/${topics.length} (${pct}%)</div>
              <div class="progress-track"><div class="progress-fill" style="width:${pct}%"></div></div>
              <div class="grid-2" style="margin-bottom:0">
                <div>
                  ${topics
                    .map((tp) => {
                      const icon =
                        tp.status === "mastered"
                          ? "✓"
                          : tp.status === "progress"
                            ? "~"
                            : "○";
                      const bCls =
                        tp.status === "mastered"
                          ? "badge-ok"
                          : tp.status === "progress"
                            ? "badge-warn"
                            : "";
                      return `<div class="topic-row">
                      <span>
                        <button type="button" class="btn btn-xs btn-ghost ${bCls}" data-action="cycle-topic" data-track-id="${tr.id}" data-tid="${tp.id}"${roDisabled(state)}>${icon}</button>
                        ${esc(tp.title)}
                      </span>
                      <span class="card-actions">
                        <button type="button" class="btn btn-xs btn-ghost" data-action="edit-topic" data-track-id="${tr.id}" data-tid="${tp.id}"${roDisabled(state)}>✎</button>
                        <button type="button" class="btn btn-xs btn-danger" data-action="del-topic" data-track-id="${tr.id}" data-tid="${tp.id}"${roDisabled(state)}>×</button>
                      </span>
                    </div>`;
                    })
                    .join("")}
                  ${
                    !state.isArchive
                      ? `<form class="topic-add-form" data-track-id="${tr.id}" style="display:flex;gap:6px;margin-top:8px">
                        <input type="text" name="title" placeholder="${esc(t("topic_placeholder"))}" style="padding:5px 8px;font-size:12px;flex:1" />
                        <button type="submit" class="btn btn-xs btn-ghost">+</button>
                      </form>`
                      : ""
                  }
                </div>
                <div>
                  ${
                    mocks.length === 0
                      ? `<div class="muted" style="font-size:12.5px">—</div>`
                      : mocks
                          .slice()
                          .reverse()
                          .map(
                            (mk) => `
                        <div class="topic-row">
                          <span>
                            <code>${esc(mk.date)}</code>
                            <strong class="${mk.scaled_score >= tr.target_score ? "ok" : "warn"}">${mk.scaled_score}/${tr.max_score}</strong>
                            ${mk.raw_score ? `<span class="muted">(raw ${mk.raw_score})</span>` : ""}
                            ${mk.duration_min ? `<span class="muted">[${mk.duration_min}m]</span>` : ""}
                            ${(mk.mistakes || []).length ? `<span class="badge badge-warn">err:${mk.mistakes.length}</span>` : ""}
                            ${mk.notes ? `<span class="muted">— ${esc(mk.notes)}</span>` : ""}
                          </span>
                          <span class="card-actions">
                            <button type="button" class="btn btn-xs btn-ghost" data-action="mock-sm2" data-track-id="${tr.id}" data-mid="${mk.id}"${roDisabled(state)}>${esc(t("btn_to_sm2"))}</button>
                            <button type="button" class="btn btn-xs btn-ghost" data-action="edit-mock" data-track-id="${tr.id}" data-mid="${mk.id}"${roDisabled(state)}>✎</button>
                            <button type="button" class="btn btn-xs btn-danger" data-action="del-mock" data-track-id="${tr.id}" data-mid="${mk.id}"${roDisabled(state)}>×</button>
                          </span>
                        </div>`,
                          )
                          .join("")
                  }
                </div>
              </div>
            </div>`;
              })
              .join("")
      }
    </section>`;
    return html;
  }

  // ── 5. Stats 2.0 (Subjects, Matrix, What-If, GPA Planner, Compare) ───────

  function renderStats(state) {
    const data = state.viewData || {};
    const stats = data.stats || [];
    const scale = data.scale || "5";
    const subTab = state.statsSubTab || "subjects";

    let html = `<div class="toolbar">
      <div class="segmented">
        <button type="button" class="seg-btn ${subTab === "subjects" ? "active" : ""}" data-action="stats-tab" data-tab="subjects">${esc(t("tab_subjects"))}</button>
        <button type="button" class="seg-btn ${subTab === "matrix" ? "active" : ""}" data-action="stats-tab" data-tab="matrix">${esc(t("tab_matrix"))}</button>
        <button type="button" class="seg-btn ${subTab === "whatif" ? "active" : ""}" data-action="stats-tab" data-tab="whatif">${esc(t("tab_whatif"))}</button>
        <button type="button" class="seg-btn ${subTab === "gpa" ? "active" : ""}" data-action="stats-tab" data-tab="gpa">${esc(t("tab_gpa"))}</button>
        <button type="button" class="seg-btn ${subTab === "compare" ? "active" : ""}" data-action="stats-tab" data-tab="compare">${esc(t("tab_compare"))}</button>
      </div>
      <div class="card-actions">
        <button type="button" class="btn btn-sm btn-ghost" data-action="open-wrapped">✨ ${esc(t("btn_wrapped"))}</button>
      </div>
    </div>`;

    if (subTab === "subjects") {
      html += `<section class="card">
        <div class="table-wrap">
          ${
            stats.length === 0
              ? `<div class="empty-state">${esc(t("empty_stats"))}</div>`
              : `<table>
                <thead>
                  <tr>
                    <th>${esc(t("col_subject"))}</th>
                    <th class="num">${esc(t("col_avg"))}</th>
                    <th class="num">${esc(t("col_final"))}</th>
                    <th class="num">${esc(t("col_drift"))}</th>
                    <th>${esc(t("col_goal"))}</th>
                    <th class="actions"></th>
                  </tr>
                </thead>
                <tbody>
                  ${stats
                    .map(
                      (s) => `<tr>
                    <td>
                      <button type="button" class="link-btn" data-action="modal-subject-by-name" data-subject="${esc(s.subject)}"${roDisabled(state)}>${esc(s.subject)}</button>
                      ${s.syllabus_mode === "categories" ? `<span class="badge badge-accent">Rubric</span>` : ""}
                      ${s.dropped_count > 0 ? `<span class="badge">-${s.dropped_count}</span>` : ""}
                      ${s.uncategorized_count > 0 ? `<span class="badge badge-warn">! ${s.uncategorized_count}</span>` : ""}
                    </td>
                    <td class="num"><strong>${esc(formatAvg(s.average, scale))}</strong> <span class="muted">(${s.count})</span></td>
                    <td class="num"><span class="badge ${tierClass(s.tier)}">${esc(formatGrade(s.period_grade_100, scale))}</span></td>
                    <td class="num ${s.has_drift ? (s.drift_30d >= 0 ? "ok" : "err") : "muted"}">${s.has_drift ? `${s.drift_30d >= 0 ? "+" : ""}${s.drift_30d.toFixed(2)}` : "—"}</td>
                    <td>${s.personal_goal_100 ? `<span class="badge ${s.goal_met ? "badge-ok" : "badge-warn"}">${esc(formatGrade(s.personal_goal_100, scale))}</span>` : "—"}</td>
                    <td class="actions">
                      <button type="button" class="btn btn-xs btn-ghost" data-action="open-whatif" data-subject="${esc(s.subject)}">🧮</button>
                      <button type="button" class="btn btn-xs btn-ghost" data-action="modal-subject-by-name" data-subject="${esc(s.subject)}"${roDisabled(state)}>⚙</button>
                    </td>
                  </tr>`,
                    )
                    .join("")}
                </tbody>
              </table>`
          }
        </div>
      </section>
      <div class="grid-2">
        <section class="card">
          <div class="card-head"><h2 class="card-title">${esc(t("sec_weekly_trend"))}</h2></div>
          ${renderWeeklyChart(data.weekly, scale)}
        </section>
        <section class="card">
          <div class="card-head"><h2 class="card-title">${esc(t("sec_categories"))}</h2></div>
          ${renderCategoryBars(data.categories, scale)}
        </section>
      </div>`;
      return html;
    }

    if (subTab === "matrix") {
      const rows = data.annual || [];
      const pCount = data.period_count || 4;
      const frozen = new Set(data.frozen_periods || []);
      html += `<section class="card">
        <div class="table-wrap">
          ${
            rows.length === 0
              ? `<div class="empty-state">${esc(t("empty_stats"))}</div>`
              : `<table>
                <thead>
                  <tr>
                    <th>${esc(t("col_subject"))}</th>
                    ${Array.from({ length: pCount }, (_, i) => `<th class="num">P${i + 1}${frozen.has(i + 1) ? " 🔒" : ""}</th>`).join("")}
                    <th class="num">${esc(t("col_avg"))}</th>
                    <th class="num">${esc(t("col_final"))}</th>
                  </tr>
                </thead>
                <tbody>
                  ${rows
                    .map(
                      (r) => `<tr>
                    <td><strong>${esc(r.subject)}</strong></td>
                    ${(r.periods || [])
                      .map((c) => {
                        if (!c.has_data && !c.frozen)
                          return `<td class="num muted">—</td>`;
                        const sc = c.grading_scale || scale;
                        return `<td class="num"><span class="badge ${tierClass(c.tier)}">${esc(formatGrade(c.period_grade_100, sc))}${c.frozen ? "*" : ""}</span> <span class="muted" style="font-size:11px">${esc(formatAvg(c.average, sc))}</span></td>`;
                      })
                      .join("")}
                    <td class="num">${r.has_annual ? esc(formatAvg(r.year_weighted, scale)) : "—"}</td>
                    <td class="num">${r.has_annual ? `<span class="badge ${tierClass(r.annual_tier)}">${esc(formatGrade(r.annual_grade_100, scale))}</span>` : "—"}</td>
                  </tr>`,
                    )
                    .join("")}
                </tbody>
              </table>`
          }
        </div>
      </section>`;
      return html;
    }

    if (subTab === "whatif") {
      const subjList = (state.summaryData && state.summaryData.subjects) || [];
      const spec = data.scale_spec || { quick_marks_100: [200, 300, 400, 500] };
      const quickMarks = spec.QuickMarks100 ||
        spec.quick_marks_100 || [200, 300, 400, 500];
      const cState = state.calc;
      const res = cState.result;
      const isRubric =
        res && res.base && res.base.syllabus_mode === "categories";

      html += `<section class="card">
        <div class="toolbar">
          <div class="toolbar-group">
            <label class="muted">${esc(t("calc_select_subj"))}:</label>
            <select id="calc-subject" class="ctrl-select">
              ${subjList.map((s) => `<option value="${esc(s.name)}"${s.name === cState.subject ? " selected" : ""}>${esc(s.name)}</option>`).join("")}
            </select>
            <label class="muted">${esc(t("calc_weight"))}:</label>
            <select id="calc-weight" class="ctrl-select">
              ${[0.5, 1, 1.5, 2, 3].map((w) => `<option value="${w}"${Number(cState.weight) === w ? " selected" : ""}>×${w}</option>`).join("")}
            </select>
            ${
              isRubric
                ? `<label class="muted">${esc(t("calc_category"))}:</label>
            <select id="calc-category" class="ctrl-select">
              <option value="">${esc(t("cat_none"))}</option>
              ${["hw", "classwork", "quiz", "test", "exam"].map((c) => `<option value="${c}"${cState.category === c ? " selected" : ""}>${esc(categoryLabel(c))}</option>`).join("")}
            </select>`
                : ""
            }
          </div>
          <div class="toolbar-group">
            <span class="muted">${esc(t("calc_add_mark"))}</span>
            ${quickMarks.map((m100) => `<button type="button" class="btn btn-sm btn-ghost" data-action="calc-add" data-val="${m100}">+${esc(formatGrade(m100, scale))}</button>`).join("")}
            <button type="button" class="btn btn-sm btn-danger" data-action="calc-clear">${esc(t("calc_clear"))}</button>
          </div>
        </div>
        ${
          cState.simulated.length > 0
            ? `<div class="sim-chips">${cState.simulated
                .map(
                  (sg, i) => `
              <span class="sim-chip">
                ${esc(formatGrade(sg.value_100, scale))} ×${sg.weight}${sg.category ? ` [${esc(categoryLabel(sg.category))}]` : ""}
                <button type="button" data-action="calc-remove" data-idx="${i}">×</button>
              </span>`,
                )
                .join("")}</div>`
            : ""
        }
        ${
          res
            ? `${
                res.simulated && res.simulated.uncategorized_count > 0
                  ? `<div class="warn-banner">! ${esc(t("calc_uncat_warn", { n: res.simulated.uncategorized_count }))}</div>`
                  : ""
              }
            <div class="grid-2" style="margin-bottom:12px">
              <div class="week-metric">
                <div class="lbl">${esc(t("calc_current"))}</div>
                <div class="val">${esc(formatAvg(res.base.average, scale))} <span class="badge ${tierClass(res.base.tier)}">${esc(formatGrade(res.base.period_grade_100, scale))}</span></div>
              </div>
              <div class="week-metric">
                <div class="lbl">${esc(t("calc_simulated"))}</div>
                <div class="val">${esc(formatAvg(res.simulated.average, scale))} <span class="badge ${tierClass(res.simulated.tier)}">${esc(formatGrade(res.simulated.period_grade_100, scale))}</span>
                  <span class="${res.delta >= 0 ? "ok" : "err"}" style="font-size:13px">${res.delta >= 0 ? "+" : ""}${res.delta.toFixed(2)}</span>
                </div>
              </div>
            </div>
            <div class="tier-list">
              ${(res.tiers || [])
                .map(
                  (tr) => `
                <div class="tier-row">
                  <div><span class="badge ${tierClass(tr.tier)}">${esc(formatGrade(tr.target_mark_100, scale))}</span> <span class="muted">≥ ${tr.threshold.toFixed(2)}</span></div>
                  <div>${
                    tr.reached
                      ? `<span class="ok">✓ ${esc(t("calc_reached"))}</span> <span class="muted">(${esc(t("calc_margin", { n: Math.max(0, tr.safety_margin) }))} ${esc(formatGrade(tr.margin_mark_100, scale))})</span>`
                      : tr.needed_options && tr.needed_options.length > 0
                        ? tr.needed_options
                            .map(
                              (o) =>
                                `<strong>+${o.count}×${esc(formatGrade(o.mark_100, scale))}</strong>`,
                            )
                            .join(" / ")
                        : `<span class="err">${esc(t("calc_unreachable"))}</span>`
                  }</div>
                </div>`,
                )
                .join("")}
            </div>`
            : `<div class="empty-state">${esc(t("empty_stats"))}</div>`
        }
      </section>`;
      return html;
    }

    if (subTab === "gpa") {
      const gState = state.gpa;
      const plan = gState.data && gState.data.plan;
      const cg = gState.data && gState.data.credit_gpa;
      html += `<section class="card">
        <div class="toolbar">
          <div class="toolbar-group">
            <label class="muted">${esc(t("gpa_target"))}:</label>
            <input id="gpa-target-input" type="number" step="0.05" value="${esc(gState.target || (plan ? plan.target_avg.toFixed(2) : ""))}" style="width:100px" />
            <label class="muted">${esc(t("calc_weight"))}:</label>
            <select id="gpa-weight-select" class="ctrl-select">
              ${[0.5, 1, 1.5, 2, 3].map((w) => `<option value="${w}"${Number(gState.weight) === w ? " selected" : ""}>×${w}</option>`).join("")}
            </select>
            ${cg && cg.valid ? `<label class="ctrl-check"><input type="checkbox" id="gpa-credits-toggle"${gState.useCredits ? " checked" : ""}/><span>${esc(t("gpa_use_credits"))}</span></label>` : ""}
            <button type="button" class="btn btn-sm btn-primary" data-action="gpa-refresh">↻</button>
          </div>
        </div>
        ${
          !plan || !plan.items || plan.items.length === 0
            ? `<div class="empty-state">${esc(t("empty_stats"))}</div>`
            : `<div class="prio-callout" style="margin-bottom:14px">
              ${
                plan.already_met
                  ? `<span class="ok">✓ ${esc(t("gpa_already_met"))} (${esc(formatAvg(plan.current_avg, scale))})</span>`
                  : plan.reachable
                    ? `<div><strong>${esc(t("gpa_fastest", { n: plan.total_marks_req, mark: formatGrade(plan.top_mark_100, scale), proj: formatAvg(plan.projected_avg, scale) }))}</strong> ${(plan.greedy_plan || []).map((st) => `${esc(st.subject)} ×${st.count}`).join(", ")}</div>`
                    : `<span class="err">${esc(t("gpa_unreachable", { proj: formatAvg(plan.projected_avg, scale) }))}</span>`
              }
            </div>
            <div class="table-wrap"><table>
              <thead><tr><th>${esc(t("col_subject"))}</th><th class="num">${esc(t("col_avg"))}</th><th class="num">${esc(t("col_impact"))}</th><th class="num">${esc(t("col_solo"))}</th></tr></thead>
              <tbody>
                ${plan.items
                  .map(
                    (it) => `<tr>
                  <td><strong>${esc(it.subject)}</strong></td>
                  <td class="num">${esc(formatAvg(it.current_avg, scale))}</td>
                  <td class="num ok">+${it.metric_delta.toFixed(3)}</td>
                  <td class="num">${it.solo_needed === 0 ? "✓" : it.solo_needed > 0 ? `+${it.solo_needed}×${esc(formatGrade(plan.top_mark_100, scale))}` : "—"}</td>
                </tr>`,
                  )
                  .join("")}
              </tbody>
            </table></div>`
        }
      </section>`;
      return html;
    }

    // Compare Periods / Years
    const cmpRows = data.compare || [];
    const cmpMode = data.compare_mode || "periods";
    const pCount = data.period_count || 4;
    const years = data.years || [];
    html += `<section class="card">
      <div class="toolbar">
        <div class="segmented">
          <button type="button" class="seg-btn ${cmpMode === "periods" ? "active" : ""}" data-action="cmp-mode" data-mode="periods">${esc(t("cmp_periods"))}</button>
          <button type="button" class="seg-btn ${cmpMode === "years" ? "active" : ""}" data-action="cmp-mode" data-mode="years">${esc(t("cmp_years"))}</button>
        </div>
        <div class="toolbar-group">
          ${
            cmpMode === "periods"
              ? `<select id="cmp-p-a" class="ctrl-select">${Array.from({ length: pCount }, (_, i) => `<option value="${i + 1}"${data.compare_a === `P${i + 1}` ? " selected" : ""}>P${i + 1}</option>`).join("")}</select>
               <span>→</span>
               <select id="cmp-p-b" class="ctrl-select">${Array.from({ length: pCount }, (_, i) => `<option value="${i + 1}"${data.compare_b === `P${i + 1}` ? " selected" : ""}>P${i + 1}</option>`).join("")}</select>`
              : `<select id="cmp-y-a" class="ctrl-select">${years.map((y) => `<option value="${esc(y.year)}"${data.compare_a === y.year ? " selected" : ""}>${esc(y.year)}</option>`).join("")}</select>
               <span>→</span>
               <select id="cmp-y-b" class="ctrl-select">${years.map((y) => `<option value="${esc(y.year)}"${data.compare_b === y.year ? " selected" : ""}>${esc(y.year)}</option>`).join("")}</select>`
          }
        </div>
      </div>
      <div class="table-wrap">
        ${
          cmpRows.length === 0
            ? `<div class="empty-state">${esc(t("empty_stats"))}</div>`
            : `<table>
              <thead><tr><th>${esc(t("col_subject"))}</th><th class="num">${esc(data.compare_a || "A")}</th><th class="num">${esc(data.compare_b || "B")}</th><th class="num">${esc(t("col_delta"))}</th></tr></thead>
              <tbody>
                ${cmpRows
                  .map((r) => {
                    const scaleA = data.scale_a || scale;
                    const scaleB = data.scale_b || scale;
                    const sameScale = scaleA === scaleB;
                    return `<tr>
                  <td><strong>${esc(r.subject)}</strong></td>
                  <td class="num">${r.has_a ? esc(formatAvg(r.avg_a, scaleA)) : "—"}</td>
                  <td class="num">${r.has_b ? esc(formatAvg(r.avg_b, scaleB)) : "—"}</td>
                  <td class="num ${sameScale && r.has_a && r.has_b ? (r.delta > 0.005 ? "ok" : r.delta < -0.005 ? "err" : "muted") : "muted"}">
                    ${sameScale && r.has_a && r.has_b ? `${r.delta >= 0 ? "+" : ""}${r.delta.toFixed(2)}` : "—"}
                  </td>
                </tr>`;
                  })
                  .join("")}
              </tbody>
            </table>`
        }
      </div>
    </section>`;
    return html;
  }

  // ── 6. Schedule (Weekly Grid with .sched-cell.live + Overrides) ──────────

  function renderSchedule(state) {
    const data = state.viewData || {};
    const days = data.days || [[], [], [], [], [], []];
    const bells = data.bells || [];
    const live = data.live_lesson || {};
    const todayIdx = data.today_idx ?? -1;
    const overrides = data.overrides || [];
    const conflicts = data.conflicts || [];
    const dayLabels = t("days_short");

    const conflictIDs = new Set();
    conflicts.forEach((c) => {
      if (c.lesson_a) conflictIDs.add(c.lesson_a.id);
      if (c.lesson_b) conflictIDs.add(c.lesson_b.id);
    });

    const slotSet = new Set(bells.map((b) => b.start_time));
    days.forEach((dl) => (dl || []).forEach((l) => slotSet.add(l.start_time)));
    const slots = Array.from(slotSet).sort();

    let html = `<div class="toolbar">
      <div class="segmented">
        <button type="button" class="seg-btn ${state.schedParity === 0 ? "active" : ""}" data-action="sched-parity" data-parity="0">${esc(t("parity_all"))}</button>
        <button type="button" class="seg-btn ${state.schedParity === 1 ? "active" : ""}" data-action="sched-parity" data-parity="1">${esc(t("parity_odd"))}</button>
        <button type="button" class="seg-btn ${state.schedParity === 2 ? "active" : ""}" data-action="sched-parity" data-parity="2">${esc(t("parity_even"))}</button>
      </div>
      <div class="toolbar-group">
        <button type="button" class="btn btn-ghost btn-sm" data-action="modal-override"${roDisabled(state)}>${esc(t("btn_add_override"))}</button>
        <button type="button" class="btn btn-primary btn-sm" data-action="modal-lesson"${roDisabled(state)}>${esc(t("btn_add_lesson"))}</button>
      </div>
    </div>`;

    if (conflicts.length > 0) {
      html += `<div class="warn-banner">! ${esc(t("sec_conflicts"))}: ${conflicts.length}</div>`;
    }

    html += `<section class="card"><div class="table-wrap"><table class="sched-grid">
      <thead><tr><th></th>${dayLabels.map((lbl, idx) => `<th class="${idx === todayIdx ? "today-col" : ""}">${esc(lbl)}</th>`).join("")}</tr></thead>
      <tbody>
        ${slots
          .map((slotTime) => {
            const bell = bells.find((b) => b.start_time === slotTime);
            const timeLbl = bell
              ? `${bell.lesson_number}. ${slotTime}–${bell.end_time}`
              : slotTime;
            return `<tr>
            <td class="sched-time">${esc(timeLbl)}</td>
            ${days
              .map((dl, dIdx) => {
                const matched = (dl || []).filter(
                  (l) => l.start_time === slotTime,
                );
                if (matched.length === 0)
                  return `<td class="sched-cell empty">—</td>`;
                const isLive =
                  !live.on_holiday &&
                  live.state === "in_class" &&
                  live.current_lesson &&
                  dIdx === todayIdx &&
                  matched.some((l) => l.id === live.current_lesson.id);
                const isConflict =
                  matched.length > 1 ||
                  matched.some((l) => conflictIDs.has(l.id));
                const cls = isConflict ? "conflict" : isLive ? "live" : "";
                return `<td class="sched-cell ${cls}">
                ${matched
                  .map(
                    (l) => `<div class="lesson-chip">
                  <div class="lesson-head">
                    <span>${esc(l.subject)}</span>
                    <span class="card-actions">
                      <button type="button" class="btn btn-xs btn-ghost" data-action="edit-lesson" data-id="${l.id}"${roDisabled(state)}>✎</button>
                      <button type="button" class="btn btn-xs btn-danger" data-action="del-lesson" data-id="${l.id}"${roDisabled(state)}>×</button>
                    </span>
                  </div>
                  <div class="lesson-sub">${l.room ? esc(l.room) : "—"}${l.week_parity ? ` • W${l.week_parity}` : ""}</div>
                </div>`,
                  )
                  .join("")}
              </td>`;
              })
              .join("")}
          </tr>`;
          })
          .join("")}
      </tbody>
    </table></div></section>`;

    if (overrides.length > 0) {
      html += `<section class="card">
        <div class="card-head"><h2 class="card-title">${esc(t("sec_overrides"))} (${overrides.length})</h2></div>
        <div class="queue-list">
          ${overrides
            .map(
              (ov) => `<div class="queue-item">
            <div class="queue-main">
              <div class="queue-title">
                <code>${esc(ov.date)}</code>
                ${ov.canceled ? `<span class="badge badge-err">canceled</span>` : `<span class="badge badge-warn">sub</span>`}
                ${esc(ov.subject || `#${ov.lesson_id}`)} ${ov.start_time ? `(${esc(ov.start_time)})` : ""}
              </div>
              <div class="queue-meta">${ov.room ? `${esc(t("col_room"))}: ${esc(ov.room)}` : ""}${ov.notes ? ` • ${esc(ov.notes)}` : ""}</div>
            </div>
            <button type="button" class="btn btn-xs btn-danger" data-action="del-override" data-id="${ov.id}"${roDisabled(state)}>${esc(t("btn_delete"))}</button>
          </div>`,
            )
            .join("")}
        </div>
      </section>`;
    }

    return html;
  }

  // ── 7. Attendance ────────────────────────────────────────────────────────

  function renderAttendance(state) {
    const data = state.viewData || {};
    const records = data.records || [];
    const sum = data.summary || {};
    const warnThr = data.warn_threshold || 3;
    const warned = (sum.by_subject || [])
      .filter((s) => s.warning)
      .map((s) => `${s.subject} (${s.absent_lessons})`);

    let html = `<div class="kpi-grid">
      <div class="kpi-card" style="--kpi-accent:var(--err)"><div class="kpi-label">${esc(t("att_absent"))}</div><div class="kpi-val">${sum.absent_lessons || 0}</div></div>
      <div class="kpi-card" style="--kpi-accent:var(--info)"><div class="kpi-label">${esc(t("att_sick"))}</div><div class="kpi-val">${sum.sick_lessons || 0}</div></div>
      <div class="kpi-card" style="--kpi-accent:var(--ok)"><div class="kpi-label">${esc(t("att_excused"))}</div><div class="kpi-val">${sum.excused_lessons || 0}</div></div>
      <div class="kpi-card" style="--kpi-accent:var(--warn)"><div class="kpi-label">${esc(t("att_late"))}</div><div class="kpi-val">${sum.late_count || 0}</div></div>
    </div>`;

    if (warned.length > 0) {
      html += `<div class="warn-banner">! ${esc(t("att_warn", { t: warnThr, list: warned.join(", ") }))}</div>`;
    }

    html += `<div class="toolbar">
      <input id="view-search" type="search" value="${esc(state.search)}" placeholder="${esc(t("filter_placeholder"))}" />
      <button type="button" class="btn btn-primary btn-sm" data-action="modal-att"${roDisabled(state)}>${esc(t("btn_add_att"))}</button>
    </div>`;

    html += `<section class="card"><div class="table-wrap">
      ${
        records.length === 0
          ? `<div class="empty-state">✓ ${esc(t("empty_attendance"))}</div>`
          : `<table>
            <thead><tr><th>${esc(t("col_date"))}</th><th>${esc(t("col_subject"))}</th><th>${esc(t("col_status"))}</th><th class="num">${esc(t("col_lessons"))}</th><th>${esc(t("col_reason"))}</th><th class="actions"></th></tr></thead>
            <tbody>
              ${records
                .map(
                  (a) => `<tr>
                <td><code>${esc((a.date || "").slice(0, 10))}</code></td>
                <td><strong>${esc(a.subject)}</strong></td>
                <td><button type="button" class="badge ${attendanceBadgeClass(a.kind)}" style="cursor:pointer" data-action="cycle-att" data-id="${a.id}"${roDisabled(state)}>${esc(attendanceLabel(a.kind))}</button></td>
                <td class="num">${a.lessons}</td>
                <td class="muted">${esc(a.reason || "")}</td>
                <td class="actions">
                  <button type="button" class="btn btn-xs btn-ghost" data-action="edit-att" data-id="${a.id}"${roDisabled(state)}>${esc(t("btn_edit"))}</button>
                  <button type="button" class="btn btn-xs btn-danger" data-action="del-att" data-id="${a.id}"${roDisabled(state)}>${esc(t("btn_delete"))}</button>
                </td>
              </tr>`,
                )
                .join("")}
            </tbody>
          </table>`
      }
    </div></section>`;
    return html;
  }

  // ── 8. Focus Pomodoro & Activity Heatmap ─────────────────────────────────

  function renderFocus(state) {
    const data = state.viewData || {};
    const analytics = data.analytics || {};
    const presets = data.presets || [{ work: 25, break: 5 }];
    const sessions = data.sessions || [];
    const plan = data.day_plan || {};
    const subjects = (state.summaryData && state.summaryData.subjects) || [];

    const tmr = state.timer;
    const pIdx = Math.max(
      0,
      Math.min(presets.length - 1, state.pomoPresetIdx || 0),
    );
    const curPreset = presets[pIdx] || { work: 25, break: 5 };
    const totalSec =
      (tmr && tmr.on_break ? curPreset.break : curPreset.work) * 60;
    const remSec =
      state.timerRemainingSec != null
        ? state.timerRemainingSec
        : curPreset.work * 60;
    const isRunning = !!(tmr && tmr.running);
    const isPaused = !!(tmr && !tmr.running && tmr.remaining_sec > 0);
    const selectedSubj = state.pomoSubject || (tmr && tmr.subject) || "";

    let html = `<div class="grid-2">
      <section class="card">
        <div class="pomo-hero">
          <div class="toolbar-group" style="justify-content:center;margin-bottom:8px">
            <select id="pomo-subject" class="ctrl-select"${isRunning || isPaused ? " disabled" : ""}>
              <option value="">${esc(t("pomo_general"))}</option>
              ${subjects.map((s) => `<option value="${esc(s.name)}"${s.name === selectedSubj ? " selected" : ""}>${esc(s.name)}</option>`).join("")}
            </select>
            <select id="pomo-preset" class="ctrl-select"${isRunning || isPaused ? " disabled" : ""}>
              ${presets.map((p, i) => `<option value="${i}"${i === pIdx ? " selected" : ""}>${p.work}/${p.break}m</option>`).join("")}
            </select>
          </div>
          ${renderPomodoroRing(remSec, totalSec, isRunning, !!(tmr && tmr.on_break))}
          ${tmr && tmr.target_title ? `<div class="badge badge-accent" style="margin-bottom:6px">${esc(tmr.target_title)}</div>` : ""}
          <div class="pomo-controls">
            ${
              isRunning
                ? `<button type="button" class="btn btn-ghost" data-action="pomo" data-pomo="pause">⏸ ${esc(t("btn_pause"))}</button>`
                : `<button type="button" class="btn btn-primary" data-action="pomo" data-pomo="${isPaused ? "resume" : "start"}">▶ ${esc(isPaused ? t("btn_resume") : t("btn_start"))}</button>`
            }
            <button type="button" class="btn btn-ok" data-action="pomo" data-pomo="finish"${!tmr ? " disabled" : ""}>✓ ${esc(t("btn_finish"))}</button>
            <button type="button" class="btn btn-danger" data-action="pomo" data-pomo="reset"${!tmr ? " disabled" : ""}>⏹ ${esc(t("btn_reset"))}</button>
          </div>
          <div class="muted" style="margin-top:12px;font-size:12.5px">
            ${esc(t("kpi_focus"))}: <strong>${esc(formatDuration(analytics.today_minutes))}</strong> •
            ${esc(t("kpi_streak", { w: formatDuration(analytics.week_minutes), d: analytics.streak_days || 0 }))}
            ${
              data.goal_progress && data.goal_progress.best_streak_days > 0
                ? ` • ${esc(getLang() === "ru" ? "рекорд" : "best")} ${data.goal_progress.best_streak_days}d`
                : ""
            }
          </div>
          ${
            data.goal_progress &&
            (data.goal_progress.daily_goal_min > 0 ||
              data.goal_progress.weekly_goal_min > 0)
              ? `<div style="margin-top:12px;text-align:left;display:grid;gap:8px;max-width:320px;margin-left:auto;margin-right:auto">
                  ${
                    data.goal_progress.daily_goal_min > 0
                      ? `<div>
                          <div class="muted" style="font-size:11.5px;display:flex;justify-content:space-between;margin-bottom:4px">
                            <span>${esc(getLang() === "ru" ? "Цель дня" : "Daily goal")}</span>
                            <span>${esc(formatDuration(data.goal_progress.today_minutes))} / ${esc(formatDuration(data.goal_progress.daily_goal_min))} (${data.goal_progress.daily_percent}%)</span>
                          </div>
                          <div class="progress-track"><div class="progress-fill" style="width:${data.goal_progress.daily_percent}%"></div></div>
                        </div>`
                      : ""
                  }
                  ${
                    data.goal_progress.weekly_goal_min > 0
                      ? `<div>
                          <div class="muted" style="font-size:11.5px;display:flex;justify-content:space-between;margin-bottom:4px">
                            <span>${esc(getLang() === "ru" ? "Цель недели" : "Weekly goal")}</span>
                            <span>${esc(formatDuration(data.goal_progress.week_minutes))} / ${esc(formatDuration(data.goal_progress.weekly_goal_min))} (${data.goal_progress.weekly_percent}%)</span>
                          </div>
                          <div class="progress-track"><div class="progress-fill" style="width:${data.goal_progress.weekly_percent}%"></div></div>
                        </div>`
                      : ""
                  }
                </div>`
              : ""
          }
        </div>
      </section>

      <section class="card">
        <div class="card-head">
          <h2 class="card-title">${esc(t("sec_day_plan"))}</h2>
          <span class="badge">${esc(plan.window_start || "")}–${esc(plan.window_end || "")}</span>
        </div>
        ${
          !plan.blocks || plan.blocks.length === 0
            ? `<div class="empty-state">${esc(t("empty_day_plan"))}</div>`
            : `<div class="queue-list">${plan.blocks
                .map(
                  (blk) => `<div class="queue-item">
              <div class="queue-main">
                <div class="queue-title"><code>${esc(blk.start_time)}–${esc(blk.end_time)}</code> ${esc(blk.item.subject)}</div>
                <div class="queue-meta">${esc(blk.item.title)} (${esc(formatDuration(blk.minutes))})</div>
              </div>
              <button type="button" class="btn btn-xs btn-primary" data-action="focus-target" data-kind="${esc(blk.item.kind)}" data-id="${blk.item.id}" data-subject="${esc(blk.item.subject)}" data-title="${esc(blk.item.title)}">▶</button>
            </div>`,
                )
                .join("")}</div>`
        }
      </section>
    </div>`;

    html += `<section class="card">
      <div class="card-head">
        <h2 class="card-title">${esc(t("sec_heatmap"))}</h2>
        <button type="button" class="btn btn-sm btn-ghost" data-action="modal-focus"${roDisabled(state)}>${esc(t("btn_log_focus"))}</button>
      </div>
      ${renderHeatmapSVG(data.heatmap)}
    </section>`;

    if (data.insights && data.insights.has_data) {
      const ins = data.insights;
      const ru = getLang() === "ru";
      const daysShort = t("days_short");
      const bestDayLbl =
        ins.has_best_weekday && ins.best_weekday < 6
          ? daysShort[ins.best_weekday]
          : ins.has_best_weekday
            ? ru
              ? "Вс"
              : "Sun"
            : "—";
      const peakLbl = ins.has_peak_hour
        ? `${String(ins.peak_hour).padStart(2, "0")}:00`
        : "—";
      html += `<section class="card">
        <div class="card-head"><h2 class="card-title">💡 ${esc(ru ? "Инсайты учёбы" : "Study Insights")}</h2></div>
        <div style="display:grid;grid-template-columns:repeat(auto-fit,minmax(140px,1fr));gap:10px">
          <div class="kpi-card" style="padding:10px 12px"><div class="kpi-label">${esc(ru ? "Пиковый час" : "Peak Hour")}</div><div class="kpi-val" style="font-size:18px">${esc(peakLbl)}</div></div>
          <div class="kpi-card" style="padding:10px 12px"><div class="kpi-label">${esc(ru ? "Лучший день" : "Best Day")}</div><div class="kpi-val" style="font-size:18px">${esc(bestDayLbl)}</div></div>
          <div class="kpi-card" style="padding:10px 12px"><div class="kpi-label">${esc(ru ? "Средняя сессия" : "Avg Session")}</div><div class="kpi-val" style="font-size:18px">${esc(formatDuration(ins.avg_session_min || 0))}</div></div>
          ${
            ins.top_subject
              ? `<div class="kpi-card" style="padding:10px 12px"><div class="kpi-label">${esc(ru ? "Топ предмет" : "Top Subject")}</div><div class="kpi-val" style="font-size:16px">${esc(ins.top_subject)} <span class="muted" style="font-size:12px">${ins.top_subject_share_pct}%</span></div></div>`
              : ""
          }
        </div>
        ${
          ins.under_studied_at_risk && ins.under_studied_at_risk.length > 0
            ? `<div style="margin-top:12px">
                <div class="muted" style="font-size:12px;margin-bottom:6px">${esc(ru ? "Нужно больше фокуса (риск / спад и < 1ч):" : "Needs focus (at risk / declining & < 1h):")}</div>
                <div class="chip-bar">
                  ${ins.under_studied_at_risk
                    .map(
                      (sName) =>
                        `<button type="button" class="chip" data-action="focus-target" data-kind="" data-id="0" data-subject="${esc(sName)}" data-title=""${roDisabled(state)}>▶ ${esc(sName)}</button>`,
                    )
                    .join("")}
                </div>
              </div>`
            : ""
        }
      </section>`;
    }

    html += `<section class="card">
      <div class="card-head"><h2 class="card-title">${esc(t("sec_sessions"))}</h2></div>
      <div class="table-wrap">
        ${
          sessions.length === 0
            ? `<div class="empty-state">${esc(t("empty_sessions"))}</div>`
            : `<table>
              <thead><tr><th>${esc(t("col_date"))}</th><th>${esc(t("col_subject"))}</th><th class="num">${esc(t("col_minutes"))}</th><th>${esc(t("col_notes"))}</th><th class="actions"></th></tr></thead>
              <tbody>
                ${sessions
                  .slice(0, 20)
                  .map(
                    (s) => `<tr>
                  <td><code>${esc((s.completed_at || "").slice(0, 16).replace("T", " "))}</code></td>
                  <td><strong>${esc(s.subject || t("pomo_general"))}</strong></td>
                  <td class="num">${esc(formatDuration(s.minutes))}</td>
                  <td class="muted">${esc([s.target_title, s.notes].filter(Boolean).join(" • "))}</td>
                  <td class="actions"><button type="button" class="btn btn-xs btn-danger" data-action="del-focus" data-id="${s.id}"${roDisabled(state)}>${esc(t("btn_delete"))}</button></td>
                </tr>`,
                  )
                  .join("")}
              </tbody>
            </table>`
        }
      </div>
    </section>`;
    return html;
  }

  // ── 9. SM-2 Spaced Repetition Review ─────────────────────────────────────

  function renderReview(state) {
    const data = state.viewData || {};
    const due = data.due || [];
    const all = data.all || [];
    const tracks = data.tracks || [];
    const subjects = [...new Set(all.map((c) => c.subject).filter(Boolean))].sort();
    const algo = data.algorithm || "sm2";
    const retPct = Math.round(Number(data.desired_retention || 0.9) * 100);
    const mode = state.reviewMode || "due";
    const cramList = state.cramQueue || [];
    const list = mode === "cram" ? cramList : mode === "all" ? all : due;
    const card =
      mode === "cram"
        ? list[0]
        : list.find((c) => c.id === state.reviewCardID) || list[0];
    const cf = state.cramFilter || { subject: "", trackID: 0, hardOnly: false };

    let html = `<div class="toolbar">
      <div class="segmented">
        <button type="button" class="seg-btn ${mode === "due" ? "active" : ""}" data-action="review-mode" data-mode="due">${esc(t("mode_due"))} (${due.length})</button>
        <button type="button" class="seg-btn ${mode === "all" ? "active" : ""}" data-action="review-mode" data-mode="all">${esc(t("mode_all"))} (${all.length})</button>
        <button type="button" class="seg-btn ${mode === "cram" ? "active" : ""}" data-action="review-mode" data-mode="cram">⚡ ${esc(t("mode_cram"))}</button>
      </div>
      <div class="toolbar-group">
        <button type="button" class="btn btn-ghost btn-sm" data-action="review-algo" data-next="${algo === "fsrs6" ? "sm2" : "fsrs6"}"${roDisabled(state)} title="Toggle SM-2 / FSRS-6">${algo === "fsrs6" ? `FSRS-6 · R=${retPct}%` : "SM-2"}</button>
        <button type="button" class="btn btn-ghost btn-sm" data-action="review-export" data-format="tsv">↓ ${esc(t("btn_export_tsv"))}</button>
        <button type="button" class="btn btn-ghost btn-sm" data-action="review-export" data-format="md">↓ ${esc(t("btn_export_md"))}</button>
        <button type="button" class="btn btn-ghost btn-sm" data-action="modal-import-cards"${roDisabled(state)}>↑ ${esc(t("btn_import_cards"))}</button>
        <button type="button" class="btn btn-primary btn-sm" data-action="modal-card"${roDisabled(state)}>${esc(t("btn_add_card"))}</button>
      </div>
    </div>`;

    if (mode === "cram") {
      html += `<div class="cram-banner">
        <span>⚡ ${esc(t("cram_badge"))} (${cramList.length})</span>
        <div class="cram-filters">
          <select id="cram-subj" class="ctrl-select" style="font-size:12px">
            <option value="">${esc(t("cram_all_subj"))}</option>
            ${subjects.map((s) => `<option value="${esc(s)}"${cf.subject === s ? " selected" : ""}>${esc(s)}</option>`).join("")}
          </select>
          <select id="cram-track" class="ctrl-select" style="font-size:12px">
            <option value="0">${esc(t("cram_all_tracks"))}</option>
            ${tracks.map((tr) => `<option value="${tr.id}"${Number(cf.trackID) === tr.id ? " selected" : ""}>${esc(tr.title)}</option>`).join("")}
          </select>
          <label class="ctrl-check" style="font-size:12px">
            <input type="checkbox" id="cram-hard"${cf.hardOnly ? " checked" : ""} />
            <span>${esc(t("cram_hard_only"))}</span>
          </label>
        </div>
      </div>`;
    }

    if (!card) {
      const emptyMsg = mode === "cram" ? t("cram_done") : t("empty_review");
      html += `<section class="card"><div class="empty-state">✓ ${esc(emptyMsg)}</div></section>`;
    } else {
      const tagsHtml = (card.tags || [])
        .map((tg) => `<span class="badge">#${esc(tg)}</span>`)
        .join(" ");
      const leechHtml =
        (card.lapses || 0) >= 2
          ? `<span class="badge badge-leech">!L${card.lapses}</span>`
          : "";
      const deckHtml = card.deck
        ? `<span class="badge">${esc(card.deck)}</span>`
        : "";
      const retBadge =
        card.retrievability > 0
          ? `<span class="badge badge-info">R ${Math.round(card.retrievability * 100)}%</span>`
          : "";
      const piv = Array.isArray(card.preview_intervals) ? card.preview_intervals : [];
      const ivlLbl = (i) => (piv[i] > 0 ? ` (${piv[i]}d)` : "");
      html += `<section class="card">
        <div class="flashcard">
          <div style="display:flex;align-items:center;gap:6px;flex-wrap:wrap;justify-content:center">
            <span class="badge badge-accent">${esc(card.subject)}</span>
            ${deckHtml}${leechHtml}${retBadge}${tagsHtml}
            <span class="muted" style="font-size:12px">${mode === "cram" ? `${cramList.length} left` : `${algo === "fsrs6" ? `S ${Number(card.stability || 0).toFixed(1)}d • D ${Number(card.difficulty || 0).toFixed(1)}` : `EF ${Number(card.ease_factor || 2.5).toFixed(2)} • rep ${card.repetitions || 0}`} • ${esc(t("next_review"))}: ${esc(card.next_review)}`}</span>
          </div>
          <div class="flashcard-prompt">${renderClozeHTML(card.prompt, state.reviewRevealed)}</div>
          ${
            !state.reviewRevealed
              ? `<button type="button" class="btn btn-primary" data-action="review-reveal">${esc(t("btn_reveal"))}</button>`
              : `<div class="flashcard-answer">${esc(card.answer || "—")}</div>
               ${
                 mode === "cram"
                   ? `<div class="rate-grid" style="grid-template-columns:repeat(2,minmax(0,1fr))">
                        <button type="button" class="btn btn-danger" data-action="cram-again" data-id="${card.id}">${esc(t("cram_again"))}</button>
                        <button type="button" class="btn btn-ok" data-action="cram-got-it" data-id="${card.id}">${esc(t("cram_got_it"))}</button>
                      </div>`
                   : `<div class="rate-grid">
                        <button type="button" class="btn btn-danger" data-action="review-rate" data-id="${card.id}" data-rating="1"${roDisabled(state)}>${esc(t("rate_1"))}${ivlLbl(0)}</button>
                        <button type="button" class="btn btn-ghost" data-action="review-rate" data-id="${card.id}" data-rating="2"${roDisabled(state)}>${esc(t("rate_2"))}${ivlLbl(1)}</button>
                        <button type="button" class="btn btn-primary" data-action="review-rate" data-id="${card.id}" data-rating="3"${roDisabled(state)}>${esc(t("rate_3"))}${ivlLbl(2)}</button>
                        <button type="button" class="btn btn-ok" data-action="review-rate" data-id="${card.id}" data-rating="4"${roDisabled(state)}>${esc(t("rate_4"))}${ivlLbl(3)}</button>
                      </div>`
               }`
          }
        </div>
      </section>`;
    }

    if (all.length > 0 && mode !== "cram") {
      html += `<section class="card"><div class="table-wrap"><table>
        <thead><tr><th>${esc(t("col_subject"))}</th><th>${esc(t("lbl_prompt"))}</th><th>${esc(t("next_review"))}</th><th class="actions"></th></tr></thead>
        <tbody>
          ${all
            .map(
              (c) => `<tr>
            <td><strong>${esc(c.subject)}</strong>${c.deck ? `<div class="muted" style="font-size:11px">${esc(c.deck)}</div>` : ""}</td>
            <td><button type="button" class="link-btn" data-action="review-select" data-id="${c.id}">${renderClozeHTML(c.prompt, false)}</button>${(c.lapses || 0) >= 2 ? ` <span class="badge badge-leech">!L${c.lapses}</span>` : ""}</td>
            <td><code>${esc(c.next_review)}</code></td>
            <td class="actions">
              <button type="button" class="btn btn-xs btn-ghost" data-action="edit-card" data-id="${c.id}"${roDisabled(state)}>${esc(t("btn_edit"))}</button>
              <button type="button" class="btn btn-xs btn-danger" data-action="del-card" data-id="${c.id}"${roDisabled(state)}>${esc(t("btn_delete"))}</button>
            </td>
          </tr>`,
            )
            .join("")}
        </tbody>
      </table></div></section>`;
    }
    return html;
  }

  function renderPlanner(state) {
    const data = state.viewData || {};
    const plan = data.plan || {};
    const days = plan.days || [];
    const ru = getLang() === "ru";
    const opts = plan.options || {};
    const curBudget = Number(state.planBudget) || 0;
    const respectRest = state.planRespectRest !== false;
    const wdNames = ru
      ? ["Пн", "Вт", "Ср", "Чт", "Пт", "Сб", "Вс"]
      : ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"];

    const budgetOpts = [
      { v: 0, lbl: ru ? "Авто" : "Auto" },
      { v: 60, lbl: "60m" },
      { v: 90, lbl: "90m" },
      { v: 120, lbl: "2h" },
      { v: 180, lbl: "3h" },
    ];

    let html = `<section class="card planner-toolbar-card">
      <div class="card-head">
        <h2>${esc(ru ? "Адаптивный план на 7 дней" : "7-Day Adaptive Study Plan")}</h2>
        <div class="card-actions">
          <div class="chip-row">
            ${budgetOpts
              .map(
                (o) =>
                  `<button type="button" class="chip ${curBudget === o.v ? "active" : ""}" data-action="plan-budget" data-val="${o.v}">${esc(o.lbl)}</button>`,
              )
              .join("")}
          </div>
          <button type="button" class="chip ${respectRest ? "active" : ""}" data-action="plan-rest">${esc(ru ? "Беречь выходные" : "Respect rest days")}</button>
          <button type="button" class="chip ${state.plannerMode === "timeline" ? "active" : ""}" data-action="planner-mode" data-mode="${state.plannerMode === "timeline" ? "week" : "timeline"}">${esc(ru ? (state.plannerMode === "timeline" ? "Список 7д" : "Таймлайн дня") : state.plannerMode === "timeline" ? "7d List" : "Day Timeline")}</button>
          <button type="button" class="btn btn-sm btn-primary" data-action="open-weekly-wizard">${esc(t("btn_weekly_wizard"))}</button>
          <button type="button" class="btn btn-sm btn-ghost" data-action="planner-forecast" data-days="${state.forecastDays === 60 ? 30 : 60}">${esc(ru ? (state.forecastDays === 60 ? "Карта 30д" : "Карта 60д") : state.forecastDays === 60 ? "30d Map" : "60d Map")}</button>
          <button type="button" class="btn btn-sm btn-ghost" data-action="open-batch-cmd">${esc(ru ? "Пакет ДЗ" : "Batch Add")}</button>
          <button type="button" class="btn btn-sm btn-ghost" data-action="plan-copy">📋 ${esc(ru ? "Копировать MD" : "Copy MD")}</button>
        </div>
      </div>
      <div class="kpi-grid">
        <div class="kpi-card">
          <div class="kpi-label">${esc(ru ? "Запланировано" : "Planned")}</div>
          <div class="kpi-val">${esc(formatDuration(plan.total_planned_min || 0))}</div>
          <div class="kpi-sub">${esc(ru ? "бюджет" : "budget")} ${esc(formatDuration(plan.daily_budget_min || opts.daily_budget_min || 90))}/${esc(ru ? "дн" : "d")}</div>
        </div>
        <div class="kpi-card">
          <div class="kpi-label">${esc(ru ? "Свободная ёмкость" : "Free Capacity")}</div>
          <div class="kpi-val">${esc(formatDuration(plan.total_capacity_min || 0))}</div>
          <div class="kpi-sub">${esc(plan.start_date || "")} → ${esc(plan.end_date || "")}</div>
        </div>
        <div class="kpi-card">
          <div class="kpi-label">${esc(ru ? "Перегруз" : "Overloaded Days")}</div>
          <div class="kpi-val ${plan.overloaded_days > 0 ? "t0" : "t3"}">${plan.overloaded_days || 0}</div>
          <div class="kpi-sub">${esc(ru ? "дней с 3+ дедлайнами" : "days with 3+ deadlines")}</div>
        </div>
        <div class="kpi-card">
          <div class="kpi-label">${esc(ru ? "Не поместилось" : "Unscheduled")}</div>
          <div class="kpi-val ${plan.unscheduled_count > 0 ? "t1" : "t3"}">${plan.unscheduled_count || 0}</div>
          <div class="kpi-sub">${esc(formatDuration(plan.unscheduled_min || 0))}</div>
        </div>
      </div>
      ${
        (plan.tips || []).length > 0
          ? `<div class="planner-tips">${plan.tips.map((tp) => `<div class="planner-tip">💡 ${esc(tp)}</div>`).join("")}</div>`
          : ""
      }
    </section>`;

    if (days.length > 0) {
      html += `<div class="planner-grid">`;
      days.forEach((day) => {
        const wd = wdNames[day.weekday] || "";
        const load = Math.min(100, day.load_percent || 0);
        let stateCls = "ok";
        let stateBadge = "";
        if (day.is_holiday) {
          stateCls = "muted";
          stateBadge = `<span class="badge badge-info">${esc(day.holiday_name || (ru ? "Каникулы" : "Holiday"))}</span>`;
        } else if (day.is_rest_day && plan.respect_rest_days) {
          stateCls = "muted";
          stateBadge = `<span class="badge badge-muted">${esc(ru ? "Выходной" : "Rest")}</span>`;
        } else if (day.overloaded) {
          stateCls = "err";
          stateBadge = `<span class="badge badge-err">${esc(ru ? "Перегруз" : "Overload")}</span>`;
        } else if (load >= 85) {
          stateCls = "warn";
        }
        const metaParts = [];
        if (day.lessons_count > 0) {
          metaParts.push(
            ru ? `${day.lessons_count} ур.` : `${day.lessons_count} lessons`,
          );
        }
        if (day.window_start && day.window_end && day.capacity_min > 0) {
          metaParts.push(`${day.window_start}–${day.window_end}`);
        }
        const blocks = day.blocks || [];
        html += `<section class="card planner-day ${day.is_today ? "is-today" : ""} ${day.overloaded ? "is-overloaded" : ""}">
          <div class="planner-day-head">
            <div>
              <div class="planner-day-title">${esc(wd)} · ${esc((day.date || "").slice(5))} ${day.is_today ? `<span class="badge badge-accent">${esc(ru ? "Сегодня" : "Today")}</span>` : ""} ${stateBadge}</div>
              <div class="muted xs">${esc(metaParts.join(" • ") || (ru ? "Нет уроков" : "No lessons"))}</div>
            </div>
            <div class="planner-day-cap mono">${esc(formatDuration(day.planned_min || 0))} / ${esc(formatDuration(day.capacity_min || 0))}</div>
          </div>
          <div class="progress-track"><div class="progress-fill prog-${stateCls}" style="width:${load}%"></div></div>
          ${
            blocks.length === 0
              ? `<div class="muted xs planner-free">${esc(day.is_holiday || (day.is_rest_day && plan.respect_rest_days) ? (ru ? "Отдых" : "Rest day") : ru ? "Свободно" : "Free")}</div>`
              : `<div class="planner-blocks">${blocks
                  .map((b) => {
                    const encPayload = esc(JSON.stringify(b));
                    const kindCls =
                      b.kind === "exam"
                        ? "badge-err"
                        : b.kind === "review"
                          ? "badge-info"
                          : "badge-accent";
                    const kindLbl =
                      b.kind === "exam"
                        ? ru
                          ? "ЭКЗ"
                          : "EXAM"
                        : b.kind === "review"
                          ? "SM-2"
                          : ru
                            ? "ДЗ"
                            : "HW";
                    return `<div class="planner-block">
                      <div class="planner-block-main">
                        <div class="planner-block-top">
                          <span class="mono xs">${esc(b.start_time)}–${esc(b.end_time)}</span>
                          <span class="badge ${kindCls}">${esc(kindLbl)}</span>
                          <span class="muted xs">${esc(formatDuration(b.minutes))}</span>
                          ${b.overdue ? `<span class="badge badge-err">${esc(ru ? "Просрочено" : "Overdue")}</span>` : ""}
                        </div>
                        <div class="planner-block-title"><strong>${esc(b.subject)}</strong>: ${esc(b.title)}</div>
                      </div>
                      <div class="planner-block-actions">
                        <button type="button" class="btn btn-xs btn-primary" data-action="plan-start" data-block="${encPayload}"${roDisabled(state)} title="${esc(ru ? "Запустить фокус" : "Start Focus")}">▶</button>
                        ${b.kind === "hw" && b.target_id > 0 ? `<button type="button" class="btn btn-xs btn-ghost" data-action="plan-done-hw" data-id="${b.target_id}"${roDisabled(state)} title="${esc(ru ? "Готово" : "Mark done")}">✓</button>` : ""}
                      </div>
                    </div>`;
                  })
                  .join("")}</div>`
          }
        </section>`;
      });
      html += `</div>`;
    }

    const unsch = plan.unscheduled || [];
    if (unsch.length > 0) {
      html += `<section class="card"><div class="card-head"><h2>${esc(ru ? "Не поместилось на эту неделю" : "Unscheduled This Week")}</h2></div>
        <div class="table-wrap"><table><thead><tr>
          <th>${esc(t("th_subject"))}</th><th>${esc(ru ? "Задача" : "Task")}</th><th>${esc(t("th_due"))}</th><th class="num">${esc(ru ? "Оценка" : "Est.")}</th><th></th>
        </tr></thead><tbody>
          ${unsch
            .map(
              (b) => `<tr>
                <td><strong>${esc(b.subject)}</strong></td>
                <td>${esc(b.title)}</td>
                <td class="mono">${esc(b.due_date || "—")}</td>
                <td class="num">${esc(formatDuration(b.minutes))}</td>
                <td class="row-actions"><button type="button" class="btn btn-xs btn-primary" data-action="plan-start" data-block="${esc(JSON.stringify(b))}"${roDisabled(state)}>▶</button></td>
              </tr>`,
            )
            .join("")}
        </tbody></table></div></section>`;
    }

    const readings = state.readingItems || [];
    html += `<section class="card reading-pacer-card">
      <div class="card-head">
        <h2>📚 Reading Pacer</h2>
        <div class="card-actions">
          <button type="button" class="btn btn-xs btn-ghost" data-action="cal-rotate"${roDisabled(state)} title="Rotate isolated ICS subscription token">🔗 ${esc(ru ? "Токен ICS" : "ICS Feed")}</button>
          <button type="button" class="btn btn-xs btn-primary" data-action="reading-add"${roDisabled(state)}>+ ${esc(ru ? "Добавить" : "Add")}</button>
        </div>
      </div>
      ${
        readings.length === 0
          ? `<div class="muted xs">${esc(ru ? "Добавьте учебник, курс или конспект для расчёта дневной нормы." : "Add a textbook, course, or PDF to pace reading across study days.")}</div>`
          : `<div class="reading-list">${readings
              .map((it) => {
                const p = it.pace || {};
                const pct = Math.min(100, p.progress_pct || 0);
                return `<div class="reading-row">
                  <div class="reading-main">
                    <div><strong>${esc(it.title)}</strong>${it.subject ? ` <span class="badge">${esc(it.subject)}</span>` : ""}</div>
                    <div class="progress-track"><div class="progress-fill prog-${p.behind ? "err" : "ok"}" style="width:${pct}%"></div></div>
                    <div class="muted xs">${it.completed_units}/${it.total_units} ${esc(it.unit_label)} (${pct}%)${p.units_per_day ? ` · ~${p.units_per_day}/${ru ? "дн" : "d"} (${p.minutes_per_day || 0}${ru ? "м" : "m"})` : ""}${p.effective_due ? ` · ${esc(p.effective_due)}` : ""}</div>
                  </div>
                  <div class="card-actions">
                    <button type="button" class="btn btn-xs btn-ghost" data-action="reading-prog" data-id="${it.id}" data-delta="1"${roDisabled(state)}>+1</button>
                    <button type="button" class="btn btn-xs btn-ghost" data-action="reading-prog" data-id="${it.id}" data-delta="10"${roDisabled(state)}>+10</button>
                  </div>
                </div>`;
              })
              .join("")}</div>`
      }
    </section>`;

    if (state.plannerMode === "timeline" && days.length > 0) {
      const tDay = days[0];
      const tBlocks = tDay.blocks || [];
      html += `<section class="card day-timeline-card">
        <div class="card-head">
          <h2>${esc(ru ? `Таймлайн дня · ${tDay.date}` : `Day Timeline · ${tDay.date}`)}</h2>
          <span class="muted xs">${esc(ru ? "Перетаскивайте блоки (шаг 15 мин) или используйте кнопки" : "Drag blocks (15m snap) or use slot buttons")}</span>
        </div>
        <div id="day-timeline" class="day-timeline" data-date="${esc(tDay.date)}">
          ${Array.from({ length: 15 }, (_, idx) => {
            const hr = 8 + idx;
            const hh = String(hr).padStart(2, "0") + ":00";
            return `<div class="timeline-hour" data-min="${hr * 60}"><span class="mono xs muted">${hh}</span></div>`;
          }).join("")}
          ${tBlocks
            .map((b) => {
              const parts = String(b.start_time || "09:00").split(":");
              const sm = (parseInt(parts[0], 10) || 9) * 60 + (parseInt(parts[1], 10) || 0);
              const top = Math.max(0, ((sm - 480) / 60) * 44);
              const h = Math.max(24, ((b.minutes || 30) / 60) * 44);
              return `<div class="timeline-block ${b.pinned ? "is-pinned" : ""}" style="top:${top}px;height:${h}px" data-pinned-id="${b.pinned_id || 0}" data-start="${sm}" data-dur="${b.minutes || 30}" data-kind="${esc(b.kind)}" data-ref="${b.target_id || 0}" data-subject="${esc(b.subject)}" data-title="${esc(b.title)}">
                <div class="timeline-block-body">
                  <strong>${esc(b.start_time)}–${esc(b.end_time)}</strong> ${b.pinned ? "📌 " : ""}${esc(b.subject)}: ${esc(b.title)}
                </div>
                <div class="timeline-block-ctrls">
                  <button type="button" class="btn btn-xs btn-ghost" data-action="tb-shift" data-delta="-15"${roDisabled(state)}>▲</button>
                  <button type="button" class="btn btn-xs btn-ghost" data-action="tb-shift" data-delta="15"${roDisabled(state)}>▼</button>
                  ${b.pinned_id > 0 ? `<button type="button" class="btn btn-xs btn-danger" data-action="tb-unpin" data-id="${b.pinned_id}"${roDisabled(state)}>✕</button>` : `<button type="button" class="btn btn-xs btn-primary" data-action="tb-pin"${roDisabled(state)}>📌</button>`}
                </div>
                <div class="timeline-resize-handle" data-resize="1"></div>
              </div>`;
            })
            .join("")}
        </div>
      </section>`;
    }

    const fc = state.forecastData;
    if (fc && Array.isArray(fc.days) && fc.days.length > 0) {
      html += `<section class="card forecast-card">
        <div class="card-head">
          <h2>${esc(ru ? `Тепловая карта нагрузки (${fc.days_count} дн.)` : `Future Workload Heatmap (${fc.days_count}d)`)}</h2>
          <span class="badge">${esc(fc.start_date)} → ${esc(fc.end_date)}</span>
        </div>
        <div class="forecast-grid">
          ${fc.days
            .map((dy) => {
              const tip = `${dy.date}: ${formatDuration(dy.minutes || 0)} (HW:${dy.hw_due || 0}, Ex:${dy.exams_due || 0})${dy.is_holiday ? " — " + (dy.holiday_name || "Holiday") : ""}`;
              return `<button type="button" class="forecast-cell" data-level="${dy.level || 0}" data-tip="${esc(tip)}">
                <span>${esc((dy.date || "").slice(8))}</span>
              </button>`;
            })
            .join("")}
        </div>
        ${
          (fc.peak_weeks || []).length > 0
            ? `<div class="muted" style="font-size:12px">🔥 ${esc(ru ? "Пиковая неделя" : "Peak week")}: ${esc(fc.peak_weeks[0].start_date)}–${esc(fc.peak_weeks[0].end_date)} (${esc(formatDuration(fc.peak_weeks[0].minutes || 0))})</div>`
            : `<div class="muted" style="font-size:12px">✓ ${esc(ru ? "Авральных недель нет" : "No crunch weeks detected")}</div>`
        }
      </section>`;
    }
    return html;
  }

  window.ED_VIEWS = {
    overview: renderOverview,
    grades: renderGrades,
    homework: renderHomework,
    exams: renderExams,
    stats: renderStats,
    schedule: renderSchedule,
    attendance: renderAttendance,
    planner: renderPlanner,
    focus: renderFocus,
    review: renderReview,
  };
})();
