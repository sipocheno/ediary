(() => {
  const $ = (id) => document.getElementById(id);
  const esc = (s) =>
    String(s ?? "").replace(
      /[&<>"']/g,
      (c) =>
        ({
          "&": "&amp;",
          "<": "&lt;",
          ">": "&gt;",
          '"': "&quot;",
          "'": "&#39;",
        })[c],
    );

  const state = {
    view: "overview",
    period: 0,
    drafts: false,
    lang: "en",
    scale: "5",
    summary: null,
    subjects: [],
    gradesData: null,
    hwData: null,
    exData: null,
    statsData: null,
    schedData: null,
    focusData: null,
    reviewData: null,
    // View-local filters
    gradeSubj: "",
    gradeQ: "",
    hwTag: "",
    hwHideDone: true,
    statsSubj: "",
    statsSort: "subject",
    chartCum: true,
    schedParity: 0,
    reviewRevealed: false,
    reviewCardId: 0,
    pomoTickHandle: null,
    serverOffsetMs: 0,
  };

  let es = null;

  const I18N = {
    en: {
      nav_overview: "Overview",
      nav_grades: "Grades",
      nav_hw: "Homework",
      nav_exams: "Exams & Prep",
      nav_stats: "Stats & Matrix",
      nav_schedule: "Schedule",
      nav_focus: "Focus",
      nav_review: "SM-2 Review",
      drafts: "Drafts",
      allPeriods: "All periods",
      periodN: (n) => `Period ${n}`,
      weekdays: ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat"],
    },
    ru: {
      nav_overview: "Обзор",
      nav_grades: "Оценки",
      nav_hw: "ДЗ",
      nav_exams: "Экзамены и ЕГЭ",
      nav_stats: "Статистика",
      nav_schedule: "Расписание",
      nav_focus: "Фокус",
      nav_review: "Повтор SM-2",
      drafts: "Черновики",
      allPeriods: "Все периоды",
      periodN: (n) => `Период ${n}`,
      weekdays: ["Пн", "Вт", "Ср", "Чт", "Пт", "Сб"],
    },
  };

  const t = (key) => (I18N[state.lang] || I18N.en)[key] || key;

  function tierColor(tier) {
    if (tier >= 3) return "var(--ok)";
    if (tier === 2) return "var(--info)";
    if (tier === 1) return "var(--warn)";
    return "var(--err)";
  }

  function fmtVal(val100, scale) {
    const sc = scale || state.scale || "5";
    if (sc === "gpa4") {
      if (val100 >= 385) return "A";
      if (val100 >= 350) return "A-";
      if (val100 >= 315) return "B+";
      if (val100 >= 285) return "B";
      if (val100 >= 250) return "B-";
      if (val100 >= 215) return "C+";
      if (val100 >= 185) return "C";
      if (val100 >= 150) return "C-";
      if (val100 >= 115) return "D+";
      if (val100 >= 85) return "D";
      if (val100 >= 50) return "D-";
      return "F";
    }
    const v = val100 / 100;
    const str =
      val100 % 100 === 0
        ? String(v)
        : v.toFixed(2).replace(/0+$/, "").replace(/\.$/, "");
    return sc === "100" ? str + "%" : str;
  }

  function fmtAvg(avg, scale) {
    const sc = scale || state.scale || "5";
    if (!Number.isFinite(avg)) return "0.00";
    return sc === "100" ? avg.toFixed(1) + "%" : avg.toFixed(2);
  }

  function fmtDur(min) {
    const m = Math.max(0, Math.round(min || 0));
    if (m < 60) return `${m}m`;
    const h = Math.floor(m / 60);
    const r = m % 60;
    return r ? `${h}h ${r}m` : `${h}h`;
  }

  function toast(msg, kind = "ok") {
    const el = $("toast");
    el.textContent = msg;
    el.className = "toast " + kind;
    clearTimeout(el._timer);
    el._timer = setTimeout(() => el.classList.add("hidden"), 3200);
  }

  // ── Theme Persistence ────────────────────────────────────────────────────

  function initTheme() {
    const saved = localStorage.getItem("ediary_theme");
    const dark = saved
      ? saved === "dark"
      : window.matchMedia("(prefers-color-scheme: dark)").matches;
    applyTheme(dark ? "dark" : "light");
  }

  function applyTheme(theme) {
    document.documentElement.setAttribute("data-theme", theme);
    localStorage.setItem("ediary_theme", theme);
    const btn = $("theme-toggle");
    if (btn) btn.textContent = theme === "dark" ? "Light" : "Dark";
  }

  // ── API & Session Auth ───────────────────────────────────────────────────

  async function api(path, opts = {}) {
    const headers = Object.assign({}, opts.headers || {});
    if (opts.body && !headers["Content-Type"]) {
      headers["Content-Type"] = "application/json";
    }
    const res = await fetch(
      path,
      Object.assign({ credentials: "same-origin" }, opts, { headers }),
    );
    if (res.status === 401) {
      showAuth();
      throw new Error("Unauthorized");
    }
    const data = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(data.error || "HTTP " + res.status);
    return data;
  }

  function showAuth() {
    if (es) {
      es.close();
      es = null;
    }
    stopPomoTicker();
    $("app-shell").classList.add("hidden");
    $("auth-screen").classList.remove("hidden");
  }

  function qs(extra = {}) {
    const p = new URLSearchParams();
    if (state.period > 0) p.set("period", String(state.period));
    if (state.drafts) p.set("drafts", "1");
    for (const [k, v] of Object.entries(extra)) {
      if (v !== "" && v !== null && v !== undefined && v !== false)
        p.set(k, String(v));
    }
    const s = p.toString();
    return s ? "?" + s : "";
  }

  function openModal(title, html, onSubmit) {
    $("modal-title").textContent = title;
    $("modal-body").innerHTML = html;
    $("modal-backdrop").classList.remove("hidden");
    const form = $("modal-body").querySelector("form");
    if (form && onSubmit) {
      form.addEventListener("submit", async (e) => {
        e.preventDefault();
        try {
          await onSubmit(new FormData(form));
          closeModal();
        } catch (err) {
          toast(err.message, "err");
        }
      });
    }
  }

  function closeModal() {
    $("modal-backdrop").classList.add("hidden");
    $("modal-body").innerHTML = "";
  }

  // ── Data Loading & Chrome Sync ───────────────────────────────────────────

  async function loadChrome() {
    const res = await api("/api/v1/summary" + qs());
    state.summary = res;
    state.lang = res.language === "ru" ? "ru" : "en";
    state.scale = res.summary.grading_scale || "5";
    state.subjects = res.subjects || [];

    // Update i18n nav labels
    document.querySelectorAll("[data-i18n]").forEach((el) => {
      el.textContent = t(el.getAttribute("data-i18n"));
    });
    $("sb-owner").textContent = res.summary.owner || "Student";
    $("sb-year").textContent =
      `${res.summary.academic_year} • ${res.summary.period}`;
    $("subj-list").innerHTML = state.subjects
      .map((s) => `<option value="${esc(s.name)}">`)
      .join("");

    // Period select
    const pCount = res.period_count || 4;
    const frozenSet = new Set(res.frozen_periods || []);
    const pSel = $("period-select");
    const opts = [`<option value="0">${esc(t("allPeriods"))}</option>`];
    for (let i = 1; i <= pCount; i++) {
      opts.push(
        `<option value="${i}">${esc(t("periodN")(i))}${frozenSet.has(i) ? " *" : ""}</option>`,
      );
    }
    pSel.innerHTML = opts.join("");
    pSel.value = String(state.period);

    // Nav badges
    setBadge("badge-remarks", res.summary.active_remarks);
    setBadge("badge-hw", res.summary.active_hw);
    setBadge("badge-review", res.summary.due_reviews);

    const timerBadge = $("badge-timer");
    if (res.summary.active_timer && res.summary.active_timer.running) {
      timerBadge.textContent = "ON";
      timerBadge.classList.remove("hidden");
    } else {
      timerBadge.classList.add("hidden");
    }

    // Live lesson pill
    const pill = $("live-pill");
    const live = res.summary.live_lesson;
    if (live && live.on_holiday) {
      pill.textContent = live.holiday_name;
      pill.className = "live-pill holiday";
    } else if (live && live.state === "in_class" && live.current_lesson) {
      pill.textContent = `▶ ${live.current_lesson.subject} (${live.minutes_left}m)`;
      pill.className = "live-pill";
    } else if (live && live.state === "break" && live.next_lesson) {
      pill.textContent = `Break ${live.minutes_left}m → ${live.next_lesson.subject}`;
      pill.className = "live-pill break";
    } else {
      pill.className = "live-pill hidden";
    }
  }

  function setBadge(id, count) {
    const el = $(id);
    if (!el) return;
    if (count > 0) {
      el.textContent = String(count);
      el.classList.remove("hidden");
    } else {
      el.classList.add("hidden");
    }
  }

  async function refreshView() {
    await loadChrome();
    $("page-title").textContent = t(
      "nav_" + (state.view === "homework" ? "hw" : state.view),
    );
    document.querySelectorAll(".nav-item").forEach((b) => {
      b.classList.toggle("active", b.getAttribute("data-view") === state.view);
    });
    stopPomoTicker();

    switch (state.view) {
      case "overview":
        renderOverview();
        break;
      case "grades":
        state.gradesData = await api(
          "/api/v1/grades" + qs({ subject: state.gradeSubj, q: state.gradeQ }),
        );
        renderGrades();
        break;
      case "homework":
        state.hwData = await api(
          "/api/v1/homeworks" +
            qs({ active: state.hwHideDone ? "1" : "", tag: state.hwTag }),
        );
        renderHomework();
        break;
      case "exams":
        state.exData = await api("/api/v1/exams" + qs({ upcoming: "1" }));
        renderExams();
        break;
      case "stats":
        state.statsData = await api(
          "/api/v1/stats" + qs({ subject: state.statsSubj }),
        );
        renderStats();
        break;
      case "schedule":
        state.schedData = await api(
          "/api/v1/schedule" + qs({ parity: state.schedParity }),
        );
        renderSchedule();
        break;
      case "focus":
        state.focusData = await api("/api/v1/focus" + qs());
        if (state.focusData.server_now) {
          state.serverOffsetMs =
            new Date(state.focusData.server_now).getTime() - Date.now();
        }
        renderFocus();
        startPomoTicker();
        break;
      case "review":
        state.reviewData = await api("/api/v1/review" + qs());
        renderReview();
        break;
    }
  }

  // ── SVG Chart Helpers (Zero-Dependency) ──────────────────────────────────

  function buildWeeklyLineSVG(points, scaleSpec, cumulative) {
    if (!points || points.length === 0)
      return '<div class="empty-state">Not enough data to plot weekly trend.</div>';
    const W = 620,
      H = 190,
      padL = 42,
      padR = 16,
      padT = 16,
      padB = 28;
    const minY = scaleSpec ? scaleSpec.ChartMin : 2;
    const maxY = scaleSpec ? scaleSpec.ChartMax : 5;
    const vals = points.map((p) =>
      cumulative ? p.cumulative_avg : p.week_avg,
    );
    const lo = Math.min(minY, ...vals);
    const span = Math.max(0.5, maxY - lo);

    const xOf = (i) =>
      padL +
      (points.length === 1
        ? (W - padL - padR) / 2
        : (i / (points.length - 1)) * (W - padL - padR));
    const yOf = (v) =>
      padT +
      (1 - Math.max(0, Math.min(1, (v - lo) / span))) * (H - padT - padB);

    let grid = "";
    for (let s = 0; s <= 4; s++) {
      const v = lo + (span * s) / 4;
      const y = yOf(v);
      grid += `<line x1="${padL}" y1="${y.toFixed(1)}" x2="${W - padR}" y2="${y.toFixed(1)}" stroke="var(--border)" stroke-dasharray="3,3"/>`;
      grid += `<text x="${padL - 6}" y="${(y + 4).toFixed(1)}" text-anchor="end" font-size="10" fill="var(--muted)">${v.toFixed(1)}</text>`;
    }

    const coords = points.map((p, i) => [xOf(i), yOf(vals[i]), p, vals[i]]);
    const poly = coords
      .map((c) => `${c[0].toFixed(1)},${c[1].toFixed(1)}`)
      .join(" ");
    const area = `${padL},${H - padB} ${poly} ${coords[coords.length - 1][0].toFixed(1)},${H - padB}`;

    const dots = coords
      .map(
        ([x, y, p, v]) =>
          `<circle cx="${x.toFixed(1)}" cy="${y.toFixed(1)}" r="4" fill="var(--accent)"><title>${esc(p.label)}: ${esc(fmtAvg(v))}</title></circle>` +
          `<text x="${x.toFixed(1)}" y="${H - 8}" text-anchor="middle" font-size="10" fill="var(--muted)">${esc(p.label)}</text>`,
      )
      .join("");

    return `<div class="svg-wrap"><svg viewBox="0 0 ${W} ${H}" width="100%" style="max-width:${W}px;height:auto">
      ${grid}
      <polygon points="${area}" fill="var(--accent)" opacity="0.12"/>
      <polyline points="${poly}" fill="none" stroke="var(--accent)" stroke-width="2.5" stroke-linejoin="round" stroke-linecap="round"/>
      ${dots}
    </svg></div>`;
  }

  function buildHeatmapSVG(hm) {
    if (!hm || !hm.columns) return "";
    const cell = 14,
      gap = 3,
      padL = 28,
      padT = 10;
    const W = padL + hm.weeks * (cell + gap) + 8;
    const H = padT + 7 * (cell + gap) + 6;
    const days = ["M", "", "W", "", "F", "", "S"];
    let rects = "";
    for (let d = 0; d < 7; d++) {
      if (days[d]) {
        rects += `<text x="${padL - 6}" y="${padT + d * (cell + gap) + 11}" text-anchor="end" font-size="9" fill="var(--muted)">${days[d]}</text>`;
      }
      for (let w = 0; w < hm.weeks; w++) {
        const c = hm.columns[w][d];
        if (c.future) continue;
        const x = padL + w * (cell + gap);
        const y = padT + d * (cell + gap);
        rects += `<rect x="${x}" y="${y}" width="${cell}" height="${cell}" rx="3" fill="var(--heat-${c.level})"><title>${esc(c.date)}: ${c.minutes}m</title></rect>`;
      }
    }
    return `<div class="svg-wrap"><svg viewBox="0 0 ${W} ${H}" width="100%" style="max-width:${W}px;height:auto">${rects}</svg></div>`;
  }

  function buildSparklineSVG(values, maxVal) {
    if (!values || values.length < 2 || !maxVal) return "";
    const W = 120,
      H = 26;
    const pts = values
      .map(
        (v, i) =>
          `${((i / (values.length - 1)) * (W - 8) + 4).toFixed(1)},${(H - 4 - (v / maxVal) * (H - 8)).toFixed(1)}`,
      )
      .join(" ");
    return `<svg viewBox="0 0 ${W} ${H}" width="${W}" height="${H}" style="vertical-align:middle"><polyline points="${pts}" fill="none" stroke="var(--ok)" stroke-width="2" stroke-linecap="round"/></svg>`;
  }

  // ── 1. Overview ──────────────────────────────────────────────────────────

  function renderOverview() {
    const res = state.summary;
    const s = res.summary;
    const scale = s.grading_scale || "5";
    const spec = res.scale_spec || { Min: 1, Max: 5 };

    const kpis = `
      <div class="kpi-grid">
        <div class="kpi-card">
          <div class="kpi-label">Overall Average</div>
          <div class="kpi-val" style="color:${tierColor(s.overall_tier)}">${esc(fmtAvg(s.overall_avg, scale))}</div>
          <div class="kpi-sub">${s.total_grades} grades${s.credit_gpa ? " • Credit GPA " + esc(fmtAvg(s.credit_gpa.avg, scale)) : ""}</div>
        </div>
        <div class="kpi-card">
          <div class="kpi-label">Active Homework</div>
          <div class="kpi-val ${s.overdue_hw > 0 ? "err" : ""}">${s.active_hw}</div>
          <div class="kpi-sub">${s.overdue_hw > 0 ? s.overdue_hw + " overdue" : "On track"}</div>
        </div>
        <div class="kpi-card">
          <div class="kpi-label">Focus Today</div>
          <div class="kpi-val ok">${esc(fmtDur(s.focus_today_min))}</div>
          <div class="kpi-sub">Week: ${esc(fmtDur(s.focus_week_min))} • Streak: ${s.streak_days}d</div>
        </div>
        <div class="kpi-card">
          <div class="kpi-label">SM-2 &amp; Workload</div>
          <div class="kpi-val">${s.due_reviews}</div>
          <div class="kpi-sub">Due cards • Load: ${esc(s.workload?.level || "low")}</div>
        </div>
      </div>`;

    const queue = s.smart_queue || [];
    const queueHTML = queue.length
      ? `<div class="queue-list">${queue
          .slice(0, 6)
          .map(
            (it) => `<div class="queue-item">
          <div class="queue-main">
            <div class="queue-title"><span class="badge ${it.kind === "exam" ? "badge-err" : "badge-info"}">${it.kind.toUpperCase()}</span> ${esc(it.subject)} — ${esc(it.title)}</div>
            <div class="queue-meta"><span>Due ${esc(it.due_date)}</span><span>Score P${it.score}</span>${it.focus_minutes ? `<span>${esc(fmtDur(it.focus_minutes))} logged</span>` : ""}</div>
          </div>
          <div class="card-actions">
            <button type="button" class="btn btn-ghost btn-xs" data-action="focus-item" data-kind="${esc(it.kind)}" data-id="${it.id}" data-subj="${esc(it.subject)}" data-title="${esc(it.title)}">Focus</button>
            <button type="button" class="btn btn-ok btn-xs" data-action="${it.kind === "exam" ? "toggle-exam" : "toggle-hw"}" data-id="${it.id}">✓</button>
          </div>
        </div>`,
          )
          .join("")}</div>`
      : '<div class="empty-state">All homework done and upcoming exams prepared.</div>';

    const stats = s.subject_stats || [];
    const barsHTML = stats.length
      ? stats
          .map((st) => {
            const pct = Math.max(
              4,
              Math.min(
                100,
                ((st.average - spec.Min) / Math.max(1, spec.Max - spec.Min)) *
                  100,
              ),
            );
            return `<div class="bar-row"><div class="bar-lbl">${esc(st.subject)}</div><div class="bar-track"><div class="bar-fill" style="width:${pct.toFixed(1)}%;background:${tierColor(st.tier)}"></div></div><div class="bar-val" style="color:${tierColor(st.tier)}">${esc(fmtAvg(st.average, scale))}</div></div>`;
          })
          .join("")
      : '<div class="empty-state">No grades recorded for this period yet.</div>';

    const lessons = s.today_lessons || [];
    const todayHTML = lessons.length
      ? `<table><thead><tr><th>Time</th><th>Subject</th><th>Room</th></tr></thead><tbody>${lessons
          .map(
            (l) =>
              `<tr><td><code>${esc(l.start_time)}</code></td><td><b>${esc(l.subject)}</b>${l.overridden ? ' <span class="badge badge-warn">sub</span>' : ""}</td><td class="muted">${esc(l.room || "—")}</td></tr>`,
          )
          .join("")}</tbody></table>`
      : '<div class="empty-state">No lessons scheduled for today.</div>';

    $("view-root").innerHTML = `
      ${kpis}
      <div class="grid-2">
        <section class="card">
          <div class="card-head">
            <h2 class="card-title">Do Next (Smart Queue)</h2>
            <div class="card-actions">
              <button type="button" class="btn btn-primary btn-xs" data-action="modal-grade">+ Grade</button>
              <button type="button" class="btn btn-ghost btn-xs" data-action="modal-hw">+ HW</button>
            </div>
          </div>
          ${queueHTML}
        </section>
        <section class="card">
          <div class="card-head"><h2 class="card-title">Subject Averages</h2></div>
          ${barsHTML}
        </section>
      </div>
      <div class="grid-2">
        <section class="card">
          <div class="card-head"><h2 class="card-title">Weekly Average Trend</h2></div>
          ${buildWeeklyLineSVG(res.weekly || [], spec, true)}
        </section>
        <section class="card">
          <div class="card-head"><h2 class="card-title">Today's Schedule</h2></div>
          ${todayHTML}
        </section>
      </div>`;
  }

  // ── 2. Grades & Remarks ──────────────────────────────────────────────────

  function renderGrades() {
    const data = state.gradesData;
    const grades = data.grades || [];
    const remarks = data.remarks || [];
    const dropped = data.dropped_ids || {};
    const frozen = new Set(data.frozen_periods || []);
    const scale = data.scale || state.scale;

    const subjOpts = [`<option value="">All subjects</option>`]
      .concat(
        state.subjects.map(
          (s) =>
            `<option value="${esc(s.name)}"${s.name === state.gradeSubj ? " selected" : ""}>${esc(s.name)}</option>`,
        ),
      )
      .join("");

    const rows = grades.length
      ? grades
          .map((g) => {
            const isFrz = frozen.has(g.period);
            return `<tr class="${dropped[g.id] ? "row-muted" : ""}">
              <td>${esc(String(g.date).slice(0, 10))}</td>
              <td><span class="badge">P${g.period}${isFrz ? "*" : ""}</span></td>
              <td><b>${esc(g.subject)}</b></td>
              <td class="num"><b>${esc(fmtVal(g.value_100, scale))}</b></td>
              <td class="num">×${esc(g.weight)}</td>
              <td>${dropped[g.id] ? '<span class="badge badge-info">drop</span> ' : ""}${g.draft ? '<span class="badge badge-warn">draft</span> ' : ""}${g.category ? `<span class="badge">${esc(g.category)}</span> ` : ""}${esc(g.comment)}</td>
              <td class="actions">
                <button type="button" class="btn btn-ghost btn-xs" data-action="grade-to-sm2" data-id="${g.id}" title="Create SM-2 card">→ SM-2</button>
                ${!isFrz ? `<button type="button" class="btn btn-ghost btn-xs" data-action="edit-grade" data-id="${g.id}">Edit</button><button type="button" class="btn btn-danger btn-xs" data-action="del-grade" data-id="${g.id}">✕</button>` : ""}
              </td>
            </tr>`;
          })
          .join("")
      : '<tr><td colspan="7" class="empty-state">No grades match current filter.</td></tr>';

    const remRows = remarks.length
      ? remarks
          .map(
            (r) => `<tr class="${r.resolved ? "row-done" : ""}">
            <td>${esc(String(r.date).slice(0, 10))}</td>
            <td><b>${esc(r.subject)}</b></td>
            <td>${esc(r.text)}</td>
            <td class="actions">
              <button type="button" class="btn btn-ghost btn-xs" data-action="rem-to-sm2" data-id="${r.id}">→ SM-2</button>
              <button type="button" class="btn btn-ghost btn-xs" data-action="toggle-rem" data-id="${r.id}">${r.resolved ? "Reopen" : "✓"}</button>
              <button type="button" class="btn btn-danger btn-xs" data-action="del-rem" data-id="${r.id}">✕</button>
            </td>
          </tr>`,
          )
          .join("")
      : '<tr><td colspan="4" class="empty-state">No remarks recorded.</td></tr>';

    $("view-root").innerHTML = `
      <div class="toolbar">
        <div class="toolbar-group">
          <select id="grade-subj-filter" class="ctrl-select">${subjOpts}</select>
          <input id="grade-q-filter" placeholder="Search comment..." value="${esc(state.gradeQ)}" />
        </div>
        <div class="toolbar-group">
          <button type="button" class="btn btn-primary" data-action="modal-grade">+ Add Grade</button>
          <button type="button" class="btn btn-ghost" data-action="modal-rem">+ Remark (!)</button>
        </div>
      </div>
      <section class="card">
        <div class="card-head"><h2 class="card-title">Grades (${grades.length})</h2></div>
        <div class="table-wrap"><table>
          <thead><tr><th>Date</th><th>Per</th><th>Subject</th><th class="num">Grade</th><th class="num">Weight</th><th>Comment</th><th></th></tr></thead>
          <tbody>${rows}</tbody>
        </table></div>
      </section>
      <section class="card">
        <div class="card-head"><h2 class="card-title">Remarks (!) (${remarks.length})</h2></div>
        <div class="table-wrap"><table>
          <thead><tr><th>Date</th><th>Subject</th><th>Text</th><th></th></tr></thead>
          <tbody>${remRows}</tbody>
        </table></div>
      </section>`;

    $("grade-subj-filter").addEventListener("change", (e) => {
      state.gradeSubj = e.target.value;
      refreshView();
    });
    $("grade-q-filter").addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        state.gradeQ = e.target.value.trim();
        refreshView();
      }
    });
  }

  // ── 3. Homework & Subtasks ───────────────────────────────────────────────

  function renderHomework() {
    const hws = state.hwData.homeworks || [];
    const tags = state.hwData.tags || [];

    const chips = tags.length
      ? `<div class="chip-bar"><button type="button" class="chip ${state.hwTag === "" ? "active" : ""}" data-action="hw-tag" data-tag="">All tags</button>${tags
          .map(
            (tg) =>
              `<button type="button" class="chip ${state.hwTag === tg ? "active" : ""}" data-action="hw-tag" data-tag="${esc(tg)}">#${esc(tg)}</button>`,
          )
          .join("")}</div>`
      : "";

    const rows = hws.length
      ? hws
          .map((h) => {
            const subs = (h.subtasks || [])
              .map(
                (st) => `<div class="subtask-row ${st.done ? "done" : ""}">
                <button type="button" class="btn btn-ghost btn-xs" data-action="toggle-sub" data-hwid="${h.id}" data-sid="${st.id}">${st.done ? "☑" : "☐"}</button>
                <span>${esc(st.title)}</span>
                <button type="button" class="btn btn-danger btn-xs" data-action="del-sub" data-hwid="${h.id}" data-sid="${st.id}">✕</button>
              </div>`,
              )
              .join("");
            const tagBadges = (h.tags || [])
              .map(
                (tg) => `<span class="badge badge-accent">#${esc(tg)}</span>`,
              )
              .join(" ");
            return `<tr class="${h.done ? "row-done" : ""}">
              <td style="width:42px"><button type="button" class="btn ${h.done ? "btn-ok" : "btn-ghost"} btn-xs" data-action="toggle-hw" data-id="${h.id}">${h.done ? "✓" : "○"}</button></td>
              <td><code>${esc(h.due_date)}</code></td>
              <td><b>${esc(h.subject)}</b></td>
              <td>
                <div>${h.priority ? '<span class="badge badge-err">!</span> ' : ""}${esc(h.task)} ${h.est_minutes ? `<span class="badge">~${esc(fmtDur(h.est_minutes))}</span>` : ""} ${tagBadges}</div>
                ${subs ? `<div class="subtasks">${subs}</div>` : ""}
              </td>
              <td class="actions">
                <button type="button" class="btn btn-ghost btn-xs" data-action="modal-sub" data-id="${h.id}">+ Sub</button>
                <button type="button" class="btn btn-ghost btn-xs" data-action="edit-hw" data-id="${h.id}">Edit</button>
                <button type="button" class="btn btn-danger btn-xs" data-action="del-hw" data-id="${h.id}">✕</button>
              </td>
            </tr>`;
          })
          .join("")
      : '<tr><td colspan="5" class="empty-state">No homework tasks found.</td></tr>';

    $("view-root").innerHTML = `
      <div class="toolbar">
        <div class="toolbar-group">
          <label class="ctrl-check"><input type="checkbox" id="hw-hide-done" ${state.hwHideDone ? "checked" : ""}/> Hide completed</label>
        </div>
        <button type="button" class="btn btn-primary" data-action="modal-hw">+ Add Homework</button>
      </div>
      ${chips}
      <section class="card">
        <div class="table-wrap"><table>
          <thead><tr><th></th><th>Due</th><th>Subject</th><th>Task &amp; Subtasks</th><th></th></tr></thead>
          <tbody>${rows}</tbody>
        </table></div>
      </section>`;

    $("hw-hide-done").addEventListener("change", (e) => {
      state.hwHideDone = e.target.checked;
      refreshView();
    });
  }

  // ── 4. Exams & Exam Prep Tracker ─────────────────────────────────────────

  function renderExams() {
    const exams = state.exData.exams || [];
    const tracks = state.exData.prep_tracks || [];

    const exRows = exams.length
      ? exams
          .map(
            (ex) => `<tr>
          <td style="width:42px"><button type="button" class="btn ${ex.prepared ? "btn-ok" : "btn-ghost"} btn-xs" data-action="toggle-exam" data-id="${ex.id}">${ex.prepared ? "✓" : "○"}</button></td>
          <td><code>${esc(ex.date)}</code></td>
          <td><b>${esc(ex.subject)}</b></td>
          <td>${esc(ex.title)} <span class="badge">${esc(ex.kind)}</span>${ex.room ? ` <span class="muted">rm. ${esc(ex.room)}</span>` : ""}</td>
          <td class="actions">
            <button type="button" class="btn btn-danger btn-xs" data-action="del-exam" data-id="${ex.id}">✕</button>
          </td>
        </tr>`,
          )
          .join("")
      : '<tr><td colspan="5" class="empty-state">No upcoming tests or exams.</td></tr>';

    const tracksHTML = tracks.length
      ? tracks
          .map((tr) => {
            const topics = tr.topics || [];
            const mocks = tr.mocks || [];
            const mastered = topics.filter(
              (x) => x.status === "mastered",
            ).length;
            const pct = topics.length
              ? Math.round((mastered * 100) / topics.length)
              : 0;
            const spark = buildSparklineSVG(
              mocks.map((m) => m.scaled_score),
              tr.max_score || 100,
            );
            const topicRows = topics
              .map((tp) => {
                const badge =
                  tp.status === "mastered"
                    ? "badge-ok"
                    : tp.status === "progress"
                      ? "badge-warn"
                      : "";
                const mark =
                  tp.status === "mastered"
                    ? "✓"
                    : tp.status === "progress"
                      ? "~"
                      : "○";
                return `<div class="topic-row">
                  <div><button type="button" class="btn btn-ghost btn-xs ${badge}" data-action="cycle-topic" data-tid="${tr.id}" data-topid="${tp.id}">${mark}</button> ${esc(tp.title)}</div>
                  <button type="button" class="btn btn-danger btn-xs" data-action="del-topic" data-tid="${tr.id}" data-topid="${tp.id}">✕</button>
                </div>`;
              })
              .join("");
            const mockRows = mocks
              .slice(-4)
              .reverse()
              .map(
                (m) =>
                  `<div class="topic-row"><span><code>${esc(m.date)}</code> <b>${m.scaled_score}/${tr.max_score}</b> ${esc(m.notes || "")}</span><button type="button" class="btn btn-danger btn-xs" data-action="del-mock" data-tid="${tr.id}" data-mid="${m.id}">✕</button></div>`,
              )
              .join("");
            return `<div class="prep-card">
              <div class="card-head" style="margin-bottom:6px">
                <div><b>${esc(tr.title)}</b> <span class="badge badge-accent">${esc(tr.exam_type || "Exam")}</span> <span class="muted">Target ${tr.target_score}/${tr.max_score}${tr.exam_date ? " • " + esc(tr.exam_date) : ""}</span></div>
                <div class="card-actions">
                  ${spark}
                  <button type="button" class="btn btn-ghost btn-xs" data-action="modal-topic" data-id="${tr.id}">+ Topic</button>
                  <button type="button" class="btn btn-ghost btn-xs" data-action="modal-mock" data-id="${tr.id}">+ Mock</button>
                  <button type="button" class="btn btn-danger btn-xs" data-action="del-track" data-id="${tr.id}">✕</button>
                </div>
              </div>
              <div class="progress-track"><div class="progress-fill" style="width:${pct}%"></div></div>
              <div class="grid-2" style="margin-bottom:0">
                <div><div class="kpi-label" style="margin-bottom:4px">Syllabus Topics (${mastered}/${topics.length})</div>${topicRows || '<div class="muted">No topics yet.</div>'}</div>
                <div><div class="kpi-label" style="margin-bottom:4px">Recent Mocks (${mocks.length})</div>${mockRows || '<div class="muted">No mocks logged.</div>'}</div>
              </div>
            </div>`;
          })
          .join("")
      : '<div class="empty-state">No exam preparation tracks yet.</div>';

    $("view-root").innerHTML = `
      <section class="card">
        <div class="card-head">
          <h2 class="card-title">Upcoming Tests &amp; Exams</h2>
          <button type="button" class="btn btn-primary btn-sm" data-action="modal-exam">+ Add Exam</button>
        </div>
        <div class="table-wrap"><table>
          <thead><tr><th></th><th>Date</th><th>Subject</th><th>Title</th><th></th></tr></thead>
          <tbody>${exRows}</tbody>
        </table></div>
      </section>
      <section class="card">
        <div class="card-head">
          <h2 class="card-title">Exam Preparation Tracker</h2>
          <button type="button" class="btn btn-primary btn-sm" data-action="modal-track">+ New Track</button>
        </div>
        ${tracksHTML}
      </section>`;
  }

  // ── 5. Stats, Weekly Chart & Annual Matrix ───────────────────────────────

  function renderStats() {
    const d = state.statsData;
    const scale = d.scale || state.scale;
    const stats = [...(d.stats || [])];
    stats.sort((a, b) => {
      if (state.statsSort === "avg_desc") return b.average - a.average;
      if (state.statsSort === "avg_asc") return a.average - b.average;
      if (state.statsSort === "drift")
        return (a.drift_30d || 0) - (b.drift_30d || 0);
      return a.subject.localeCompare(b.subject);
    });

    const subjOpts = [`<option value="">All subjects</option>`]
      .concat(
        state.subjects.map(
          (s) =>
            `<option value="${esc(s.name)}"${s.name === state.statsSubj ? " selected" : ""}>${esc(s.name)}</option>`,
        ),
      )
      .join("");

    const statRows = stats.length
      ? stats
          .map(
            (s) => `<tr>
          <td><b>${esc(s.subject)}</b>${s.credits ? ` <span class="badge">${esc(s.credits)} cr</span>` : ""}</td>
          <td class="num">${s.count}</td>
          <td class="num" style="font-weight:700;color:${tierColor(s.tier)}">${esc(fmtAvg(s.average, scale))}</td>
          <td class="num"><b>${esc(fmtVal(s.period_grade_100, scale))}</b></td>
          <td class="num ${s.drift_30d < 0 ? "err" : s.drift_30d > 0 ? "ok" : "muted"}">${s.has_drift ? (s.drift_30d >= 0 ? "+" : "") + s.drift_30d.toFixed(2) : "—"}</td>
        </tr>`,
          )
          .join("")
      : '<tr><td colspan="5" class="empty-state">No graded subjects.</td></tr>';

    const annual = d.annual || [];
    const pCount = annual[0]?.periods?.length || 4;
    const matrixHead =
      "<tr><th>Subject</th>" +
      Array.from(
        { length: pCount },
        (_, i) => `<th class="num">P${i + 1}</th>`,
      ).join("") +
      '<th class="num">Yr Avg</th><th class="num">Annual</th></tr>';
    const matrixRows = annual.length
      ? annual
          .map((r) => {
            const cells = (r.periods || [])
              .map(
                (c) =>
                  `<td class="num">${c.has_data ? esc(fmtVal(c.period_grade_100, c.grading_scale || scale)) + (c.frozen ? "*" : "") : "—"}</td>`,
              )
              .join("");
            return `<tr><td><b>${esc(r.subject)}</b></td>${cells}<td class="num">${r.has_annual ? esc(fmtAvg(r.year_weighted, scale)) : "—"}</td><td class="num" style="font-weight:700;color:${tierColor(r.annual_tier)}">${r.has_annual ? esc(fmtVal(r.annual_grade_100, scale)) : "—"}</td></tr>`;
          })
          .join("")
      : `<tr><td colspan="${pCount + 3}" class="empty-state">No annual data.</td></tr>`;

    const cmpRows = (d.compare || [])
      .map(
        (r) =>
          `<tr><td><b>${esc(r.subject)}</b></td><td class="num">${r.has_a ? esc(fmtAvg(r.avg_a, scale)) : "—"}</td><td class="num">${r.has_b ? esc(fmtAvg(r.avg_b, scale)) : "—"}</td><td class="num ${r.delta > 0.005 ? "ok" : r.delta < -0.005 ? "err" : "muted"}">${r.has_a && r.has_b ? (r.delta >= 0 ? "+" : "") + r.delta.toFixed(2) : "—"}</td></tr>`,
      )
      .join("");

    $("view-root").innerHTML = `
      <div class="toolbar">
        <div class="toolbar-group">
          <select id="stats-subj-filter" class="ctrl-select">${subjOpts}</select>
          <select id="stats-sort-select" class="ctrl-select">
            <option value="subject" ${state.statsSort === "subject" ? "selected" : ""}>Sort: Subject</option>
            <option value="avg_desc" ${state.statsSort === "avg_desc" ? "selected" : ""}>Sort: Avg ↓</option>
            <option value="avg_asc" ${state.statsSort === "avg_asc" ? "selected" : ""}>Sort: Avg ↑</option>
            <option value="drift" ${state.statsSort === "drift" ? "selected" : ""}>Sort: 30d Drift</option>
          </select>
        </div>
        <button type="button" class="btn btn-ghost btn-sm" id="chart-mode-btn">${state.chartCum ? "Chart: Cumulative" : "Chart: Weekly"}</button>
      </div>
      <div class="grid-2">
        <section class="card">
          <div class="card-head"><h2 class="card-title">Subject Statistics</h2></div>
          <div class="table-wrap"><table>
            <thead><tr><th>Subject</th><th class="num">Count</th><th class="num">Avg</th><th class="num">Final</th><th class="num">30d</th></tr></thead>
            <tbody>${statRows}</tbody>
          </table></div>
        </section>
        <section class="card">
          <div class="card-head"><h2 class="card-title">Weekly Trend (${state.chartCum ? "Cumulative" : "Per Week"})</h2></div>
          ${buildWeeklyLineSVG(d.weekly || [], d.scale_spec, state.chartCum)}
        </section>
      </div>
      <section class="card">
        <div class="card-head"><h2 class="card-title">Period Matrix &amp; Annual Summary</h2></div>
        <div class="table-wrap"><table><thead>${matrixHead}</thead><tbody>${matrixRows}</tbody></table></div>
      </section>
      <section class="card">
        <div class="card-head"><h2 class="card-title">Period Delta Comparison (P${d.compare_a} → P${d.compare_b})</h2></div>
        <div class="table-wrap"><table>
          <thead><tr><th>Subject</th><th class="num">P${d.compare_a}</th><th class="num">P${d.compare_b}</th><th class="num">Delta</th></tr></thead>
          <tbody>${cmpRows || '<tr><td colspan="4" class="empty-state">Not enough adjacent period data.</td></tr>'}</tbody>
        </table></div>
      </section>`;

    $("stats-subj-filter").addEventListener("change", (e) => {
      state.statsSubj = e.target.value;
      refreshView();
    });
    $("stats-sort-select").addEventListener("change", (e) => {
      state.statsSort = e.target.value;
      renderStats();
    });
    $("chart-mode-btn").addEventListener("click", () => {
      state.chartCum = !state.chartCum;
      renderStats();
    });
  }

  // ── 6. Weekly Schedule Grid & Overrides ──────────────────────────────────

  function renderSchedule() {
    const d = state.schedData;
    const days = d.days || [[], [], [], [], [], []];
    const bells = d.bells || [];
    const overrides = d.overrides || [];
    const weekdays = t("weekdays");
    const todayIdx = (new Date().getDay() + 6) % 7;

    const slotSet = new Set(bells.map((b) => b.start_time));
    days.forEach((dl) => (dl || []).forEach((l) => slotSet.add(l.start_time)));
    const slots = [...slotSet].sort();

    const gridRows = slots
      .map((st) => {
        const bell = bells.find((b) => b.start_time === st);
        const timeLbl = bell
          ? `#${bell.lesson_number}<br>${esc(st)}–${esc(bell.end_time)}`
          : esc(st);
        const cols = days
          .map((dl) => {
            const matched = (dl || []).filter((l) => l.start_time === st);
            if (!matched.length) return '<td class="sched-cell empty">—</td>';
            const cls =
              matched.length > 1 ? "sched-cell conflict" : "sched-cell";
            return `<td class="${cls}">${matched
              .map(
                (l) => `<div class="lesson-chip">
                <div class="lesson-head"><span>${esc(l.subject)}</span><button type="button" class="btn btn-danger btn-xs" data-action="del-lesson" data-id="${l.id}">✕</button></div>
                <div class="lesson-sub">${l.room ? "rm. " + esc(l.room) : ""}${l.week_parity === 1 ? " [Odd]" : l.week_parity === 2 ? " [Even]" : ""}</div>
              </div>`,
              )
              .join("")}</td>`;
          })
          .join("");
        return `<tr><td class="sched-time">${timeLbl}</td>${cols}</tr>`;
      })
      .join("");

    const ovRows = overrides.length
      ? overrides
          .map(
            (ov) => `<tr>
          <td><code>${esc(ov.date)}</code></td>
          <td><span class="badge ${ov.canceled ? "badge-err" : "badge-warn"}">${ov.canceled ? "Canceled" : "Override"}</span></td>
          <td>${ov.start_time ? `<code>${esc(ov.start_time)}</code> ` : ""}<b>${esc(ov.subject || "Lesson #" + ov.lesson_id)}</b>${ov.room ? ` (rm. ${esc(ov.room)})` : ""} ${esc(ov.notes || "")}</td>
          <td class="actions"><button type="button" class="btn btn-danger btn-xs" data-action="del-ov" data-id="${ov.id}">✕</button></td>
        </tr>`,
          )
          .join("")
      : '<tr><td colspan="4" class="empty-state">No single-date schedule overrides.</td></tr>';

    $("view-root").innerHTML = `
      <div class="toolbar">
        <div class="toolbar-group">
          <button type="button" class="chip ${state.schedParity === 0 ? "active" : ""}" data-action="sched-par" data-par="0">All Weeks</button>
          <button type="button" class="chip ${state.schedParity === 1 ? "active" : ""}" data-action="sched-par" data-par="1">Odd</button>
          <button type="button" class="chip ${state.schedParity === 2 ? "active" : ""}" data-action="sched-par" data-par="2">Even</button>
        </div>
        <div class="toolbar-group">
          <button type="button" class="btn btn-primary btn-sm" data-action="modal-lesson">+ Add Lesson</button>
          <button type="button" class="btn btn-ghost btn-sm" data-action="modal-override">+ Override</button>
        </div>
      </div>
      <section class="card">
        <div class="table-wrap"><table class="sched-grid">
          <thead><tr><th>Time</th>${weekdays.map((w, i) => `<th class="${i === todayIdx ? "today-col" : ""}">${esc(w)}</th>`).join("")}</tr></thead>
          <tbody>${gridRows || '<tr><td colspan="7" class="empty-state">No lessons scheduled yet.</td></tr>'}</tbody>
        </table></div>
      </section>
      <section class="card">
        <div class="card-head"><h2 class="card-title">Single-Date Overrides &amp; Substitutions</h2></div>
        <div class="table-wrap"><table>
          <thead><tr><th>Date</th><th>Type</th><th>Details</th><th></th></tr></thead>
          <tbody>${ovRows}</tbody>
        </table></div>
      </section>`;
  }

  // ── 7. Focus (Synchronized Pomodoro + Heatmap) ───────────────────────────

  function computePomoClock() {
    const ts = state.focusData && state.focusData.active_timer;
    if (!ts) {
      const presets = (state.focusData && state.focusData.presets) || [
        { work: 25 },
      ];
      return `${String(presets[0].work).padStart(2, "0")}:00`;
    }
    let sec = ts.remaining_sec || 0;
    if (ts.running && ts.deadline) {
      const nowMs = Date.now() + state.serverOffsetMs;
      sec = Math.max(
        0,
        Math.round((new Date(ts.deadline).getTime() - nowMs) / 1000),
      );
    }
    return `${String(Math.floor(sec / 60)).padStart(2, "0")}:${String(sec % 60).padStart(2, "0")}`;
  }

  function startPomoTicker() {
    stopPomoTicker();
    if (
      !state.focusData ||
      !state.focusData.active_timer ||
      !state.focusData.active_timer.running
    )
      return;
    state.pomoTickHandle = setInterval(() => {
      const el = $("pomo-clock");
      if (el) el.textContent = computePomoClock();
    }, 1000);
  }

  function stopPomoTicker() {
    if (state.pomoTickHandle) {
      clearInterval(state.pomoTickHandle);
      state.pomoTickHandle = null;
    }
  }

  function renderFocus() {
    const d = state.focusData;
    const ts = d.active_timer;
    const a = d.analytics || {};
    const presets = d.presets || [{ work: 25, break: 5 }];
    const sessions = d.sessions || [];

    const subjOpts = [`<option value="">General Study</option>`]
      .concat(
        state.subjects.map(
          (s) =>
            `<option value="${esc(s.name)}"${ts && ts.subject === s.name ? " selected" : ""}>${esc(s.name)}</option>`,
        ),
      )
      .join("");
    const presetOpts = presets
      .map(
        (p, i) =>
          `<option value="${i}"${ts && ts.preset_idx === i ? " selected" : ""}>${p.work}/${p.break} min</option>`,
      )
      .join("");

    const sessRows = sessions.length
      ? sessions
          .slice(0, 15)
          .map(
            (s) => `<tr>
          <td><code>${esc(String(s.completed_at).slice(0, 16).replace("T", " "))}</code></td>
          <td><b>${esc(s.subject || "General Study")}</b></td>
          <td class="num ok"><b>${esc(fmtDur(s.minutes))}</b></td>
          <td class="muted">${esc(s.target_title || s.notes || "—")}</td>
          <td class="actions"><button type="button" class="btn btn-danger btn-xs" data-action="del-focus" data-id="${s.id}">✕</button></td>
        </tr>`,
          )
          .join("")
      : '<tr><td colspan="5" class="empty-state">No focus sessions logged yet.</td></tr>';

    $("view-root").innerHTML = `
      <div class="grid-2">
        <section class="card">
          <div class="pomo-hero">
            <span class="badge ${ts && ts.running ? "badge-ok" : "badge-accent"}">${ts && ts.running ? "RUNNING" : ts ? "PAUSED" : "READY"}</span>
            <div id="pomo-clock" class="pomo-clock">${computePomoClock()}</div>
            <div class="toolbar-group" style="justify-content:center">
              <select id="pomo-subj" class="ctrl-select">${subjOpts}</select>
              <select id="pomo-preset" class="ctrl-select">${presetOpts}</select>
            </div>
            <div class="pomo-controls">
              ${!ts || !ts.running ? '<button type="button" class="btn btn-primary" data-action="pomo" data-pact="start">▶ Start</button>' : '<button type="button" class="btn btn-ghost" data-action="pomo" data-pact="pause">⏸ Pause</button>'}
              ${ts ? '<button type="button" class="btn btn-ok" data-action="pomo" data-pact="finish">✓ Log &amp; Finish</button><button type="button" class="btn btn-danger" data-action="pomo" data-pact="reset">⏹ Reset</button>' : ""}
            </div>
          </div>
        </section>
        <section class="card">
          <div class="card-head">
            <h2 class="card-title">12-Week Focus Heatmap</h2>
            <span class="muted">Today: <b>${esc(fmtDur(a.today_minutes))}</b> • Week: <b>${esc(fmtDur(a.week_minutes))}</b> • Streak: <b>${a.streak_days || 0}d</b></span>
          </div>
          ${buildHeatmapSVG(d.heatmap)}
        </section>
      </div>
      <section class="card">
        <div class="card-head">
          <h2 class="card-title">Recent Focus Sessions</h2>
          <button type="button" class="btn btn-primary btn-sm" data-action="modal-focus">+ Log Session</button>
        </div>
        <div class="table-wrap"><table>
          <thead><tr><th>Date</th><th>Subject</th><th class="num">Duration</th><th>Notes</th><th></th></tr></thead>
          <tbody>${sessRows}</tbody>
        </table></div>
      </section>`;
  }

  // ── 8. SM-2 Spaced Repetition Review ─────────────────────────────────────

  function renderReview() {
    const d = state.reviewData;
    const due = d.due || [];
    const all = d.all || [];

    let cardHero =
      '<div class="empty-state">All review cards are caught up for today!</div>';
    if (due.length > 0) {
      const c = due[0];
      if (state.reviewCardId !== c.id) {
        state.reviewCardId = c.id;
        state.reviewRevealed = false;
      }
      cardHero = `<div class="flashcard">
        <div class="toolbar-group" style="justify-content:center">
          <span class="badge badge-accent">${esc(c.subject)}</span>
          <span class="muted">${due.length} due today • EF ${c.ease_factor.toFixed(2)} • rep ${c.repetitions}</span>
        </div>
        <div class="flashcard-prompt">${esc(c.prompt)}</div>
        ${
          !state.reviewRevealed
            ? '<button type="button" class="btn btn-primary" data-action="rev-reveal">Show Answer</button>'
            : `<div class="flashcard-answer">${esc(c.answer || "—")}</div>
              <div class="rate-grid">
                <button type="button" class="btn btn-danger" data-action="rev-rate" data-id="${c.id}" data-r="1">1: Again</button>
                <button type="button" class="btn btn-ghost" data-action="rev-rate" data-id="${c.id}" data-r="2">2: Hard</button>
                <button type="button" class="btn btn-primary" data-action="rev-rate" data-id="${c.id}" data-r="3">3: Good</button>
                <button type="button" class="btn btn-ok" data-action="rev-rate" data-id="${c.id}" data-r="4">4: Easy</button>
              </div>`
        }
      </div>`;
    }

    const allRows = all.length
      ? all
          .map(
            (c) => `<tr>
          <td><b>${esc(c.subject)}</b></td>
          <td>${esc(c.prompt)}</td>
          <td class="muted">${esc(c.answer || "—")}</td>
          <td><code>${esc(c.next_review)}</code></td>
          <td class="actions">
            <button type="button" class="btn btn-ghost btn-xs" data-action="edit-card" data-id="${c.id}">Edit</button>
            <button type="button" class="btn btn-danger btn-xs" data-action="del-card" data-id="${c.id}">✕</button>
          </td>
        </tr>`,
          )
          .join("")
      : '<tr><td colspan="5" class="empty-state">No review cards created yet.</td></tr>';

    $("view-root").innerHTML = `
      <section class="card">
        <div class="card-head">
          <h2 class="card-title">Due Review Session (${due.length})</h2>
          <button type="button" class="btn btn-primary btn-sm" data-action="modal-card">+ New Card</button>
        </div>
        ${cardHero}
      </section>
      <section class="card">
        <div class="card-head"><h2 class="card-title">All Review Cards (${all.length})</h2></div>
        <div class="table-wrap"><table>
          <thead><tr><th>Subject</th><th>Prompt</th><th>Answer</th><th>Next Review</th><th></th></tr></thead>
          <tbody>${allRows}</tbody>
        </table></div>
      </section>`;
  }

  // ── Modal Builders ───────────────────────────────────────────────────────

  function showGradeModal(existing) {
    const scale = state.scale || "5";
    const valStr = existing ? fmtVal(existing.value_100, scale) : "";
    openModal(
      existing ? "Edit Grade" : "Add Grade",
      `<form class="form-stack">
        <div class="form-field"><label>Subject</label><input name="subject" list="subj-list" value="${esc(existing?.subject || "")}" required /></div>
        <div class="form-row">
          <div class="form-field"><label>Grade (scale ${esc(scale)})</label><input name="value" value="${esc(valStr)}" placeholder="5 / 4.5 / A-" required /></div>
          <div class="form-field"><label>Weight</label><input name="weight" type="number" step="0.1" min="0.1" max="10" value="${esc(existing?.weight || 1)}" /></div>
        </div>
        <div class="form-row">
          <div class="form-field"><label>Category</label><select name="category">
            <option value="">None</option>
            ${["hw", "classwork", "quiz", "test", "exam"].map((c) => `<option value="${c}"${existing?.category === c ? " selected" : ""}>${c}</option>`).join("")}
          </select></div>
          <div class="form-field"><label>Period</label><input name="period" type="number" min="1" max="4" value="${esc(existing?.period || (state.period > 0 ? state.period : ""))}" placeholder="Auto" /></div>
        </div>
        <div class="form-field"><label>Comment</label><input name="comment" value="${esc(existing?.comment || "")}" /></div>
        <label class="ctrl-check"><input type="checkbox" name="draft" ${existing?.draft ? "checked" : ""}/> Draft / forecast only</label>
        <div class="modal-foot"><button type="submit" class="btn btn-primary">Save</button></div>
      </form>`,
      async (fd) => {
        const body = {
          subject: fd.get("subject"),
          value: fd.get("value"),
          weight: parseFloat(fd.get("weight")) || 1,
          category: fd.get("category"),
          period: parseInt(fd.get("period"), 10) || 0,
          comment: fd.get("comment"),
          draft: fd.get("draft") === "on",
        };
        if (existing) {
          await api(`/api/v1/grades/${existing.id}`, {
            method: "PUT",
            body: JSON.stringify(body),
          });
          toast("Grade updated");
        } else {
          await api("/api/v1/grades", {
            method: "POST",
            body: JSON.stringify(body),
          });
          toast("Grade added");
        }
        await refreshView();
      },
    );
  }

  function showHWModal(existing) {
    openModal(
      existing ? "Edit Homework" : "Add Homework",
      `<form class="form-stack">
        <div class="form-field"><label>Subject</label><input name="subject" list="subj-list" value="${esc(existing?.subject || "")}" required /></div>
        <div class="form-field"><label>Task</label><input name="task" value="${esc(existing?.task || "")}" required /></div>
        <div class="form-row">
          <div class="form-field"><label>Due Date</label><input name="due_date" type="date" value="${esc(existing?.due_date || "")}" /></div>
          <div class="form-field"><label>Est. Minutes</label><input name="est_minutes" type="number" min="0" max="1440" value="${esc(existing?.est_minutes || 0)}" /></div>
        </div>
        <div class="form-field"><label>Tags (space/comma separated)</label><input name="tags" value="${esc((existing?.tags || []).map((x) => "#" + x).join(" "))}" placeholder="#lab #algebra" /></div>
        <label class="ctrl-check"><input type="checkbox" name="priority" ${existing?.priority ? "checked" : ""}/> High priority (!)</label>
        <div class="modal-foot"><button type="submit" class="btn btn-primary">Save</button></div>
      </form>`,
      async (fd) => {
        const tags = String(fd.get("tags") || "")
          .split(/[\s,]+/)
          .map((x) => x.replace(/^#/, "").trim())
          .filter(Boolean);
        const body = {
          subject: fd.get("subject"),
          task: fd.get("task"),
          due_date: fd.get("due_date"),
          est_minutes: parseInt(fd.get("est_minutes"), 10) || 0,
          priority: fd.get("priority") === "on",
          tags,
        };
        if (existing) {
          await api(`/api/v1/homeworks/${existing.id}`, {
            method: "PUT",
            body: JSON.stringify(body),
          });
          toast("Homework updated");
        } else {
          await api("/api/v1/homeworks", {
            method: "POST",
            body: JSON.stringify(body),
          });
          toast("Homework added");
        }
        await refreshView();
      },
    );
  }

  function showCardModal(existing) {
    openModal(
      existing ? "Edit Review Card" : "New SM-2 Review Card",
      `<form class="form-stack">
        <div class="form-field"><label>Subject</label><input name="subject" list="subj-list" value="${esc(existing?.subject || "")}" required /></div>
        <div class="form-field"><label>Question / Mistake</label><textarea name="prompt" rows="3" required>${esc(existing?.prompt || "")}</textarea></div>
        <div class="form-field"><label>Explanation / Answer</label><textarea name="answer" rows="3">${esc(existing?.answer || "")}</textarea></div>
        <div class="modal-foot"><button type="submit" class="btn btn-primary">Save</button></div>
      </form>`,
      async (fd) => {
        const body = {
          subject: fd.get("subject"),
          prompt: fd.get("prompt"),
          answer: fd.get("answer"),
        };
        if (existing) {
          await api(`/api/v1/review/${existing.id}`, {
            method: "PUT",
            body: JSON.stringify(body),
          });
          toast("Card updated");
        } else {
          await api("/api/v1/review", {
            method: "POST",
            body: JSON.stringify(body),
          });
          toast("Card created");
        }
        await refreshView();
      },
    );
  }

  // ── Global Delegated Click Handler ───────────────────────────────────────

  async function handleAction(el) {
    const act = el.getAttribute("data-action");
    const id = parseInt(el.getAttribute("data-id"), 10);

    switch (act) {
      case "modal-grade":
        showGradeModal(null);
        break;
      case "edit-grade":
        showGradeModal(
          (state.gradesData?.grades || []).find((g) => g.id === id),
        );
        break;
      case "del-grade":
        await api(`/api/v1/grades/${id}`, { method: "DELETE" });
        toast("Grade deleted");
        await refreshView();
        break;
      case "grade-to-sm2":
        await api(`/api/v1/grades/${id}/review-card`, {
          method: "POST",
          body: "{}",
        });
        toast("SM-2 card created from grade");
        await loadChrome();
        break;
      case "modal-rem":
        openModal(
          "Add Remark (!)",
          `<form class="form-stack">
            <div class="form-field"><label>Subject</label><input name="subject" list="subj-list" required /></div>
            <div class="form-field"><label>Remark text</label><textarea name="text" rows="3" required></textarea></div>
            <div class="modal-foot"><button type="submit" class="btn btn-primary">Save</button></div>
          </form>`,
          async (fd) => {
            await api("/api/v1/remarks", {
              method: "POST",
              body: JSON.stringify({
                subject: fd.get("subject"),
                text: fd.get("text"),
              }),
            });
            toast("Remark added");
            await refreshView();
          },
        );
        break;
      case "toggle-rem":
        await api(`/api/v1/remarks/${id}/toggle`, { method: "POST" });
        await refreshView();
        break;
      case "del-rem":
        await api(`/api/v1/remarks/${id}`, { method: "DELETE" });
        toast("Remark deleted");
        await refreshView();
        break;
      case "rem-to-sm2":
        await api(`/api/v1/remarks/${id}/review-card`, {
          method: "POST",
          body: "{}",
        });
        toast("SM-2 card created from remark");
        await loadChrome();
        break;
      case "modal-hw":
        showHWModal(null);
        break;
      case "edit-hw":
        showHWModal((state.hwData?.homeworks || []).find((h) => h.id === id));
        break;
      case "toggle-hw":
        await api(`/api/v1/homeworks/${id}/toggle`, { method: "POST" });
        toast("Homework updated");
        await refreshView();
        break;
      case "del-hw":
        await api(`/api/v1/homeworks/${id}`, { method: "DELETE" });
        toast("Homework deleted");
        await refreshView();
        break;
      case "hw-tag":
        state.hwTag = el.getAttribute("data-tag") || "";
        await refreshView();
        break;
      case "modal-sub":
        openModal(
          "Add Subtask",
          `<form class="form-stack">
            <div class="form-field"><label>Subtask title</label><input name="title" required /></div>
            <div class="modal-foot"><button type="submit" class="btn btn-primary">Add</button></div>
          </form>`,
          async (fd) => {
            await api(`/api/v1/homeworks/${id}/subtasks`, {
              method: "POST",
              body: JSON.stringify({ title: fd.get("title") }),
            });
            await refreshView();
          },
        );
        break;
      case "toggle-sub":
        await api(
          `/api/v1/homeworks/${el.getAttribute("data-hwid")}/subtasks/${el.getAttribute("data-sid")}/toggle`,
          { method: "POST" },
        );
        await refreshView();
        break;
      case "del-sub":
        await api(
          `/api/v1/homeworks/${el.getAttribute("data-hwid")}/subtasks/${el.getAttribute("data-sid")}`,
          { method: "DELETE" },
        );
        await refreshView();
        break;
      case "modal-exam":
        openModal(
          "Add Exam / Test",
          `<form class="form-stack">
            <div class="form-field"><label>Subject</label><input name="subject" list="subj-list" required /></div>
            <div class="form-field"><label>Title</label><input name="title" required /></div>
            <div class="form-row">
              <div class="form-field"><label>Date</label><input name="date" type="date" required /></div>
              <div class="form-field"><label>Kind</label><input name="kind" value="Test" /></div>
            </div>
            <div class="form-field"><label>Room</label><input name="room" /></div>
            <div class="modal-foot"><button type="submit" class="btn btn-primary">Save</button></div>
          </form>`,
          async (fd) => {
            await api("/api/v1/exams", {
              method: "POST",
              body: JSON.stringify({
                subject: fd.get("subject"),
                title: fd.get("title"),
                date: fd.get("date"),
                kind: fd.get("kind"),
                room: fd.get("room"),
              }),
            });
            toast("Exam added");
            await refreshView();
          },
        );
        break;
      case "toggle-exam":
        await api(`/api/v1/exams/${id}/toggle`, { method: "POST" });
        await refreshView();
        break;
      case "del-exam":
        await api(`/api/v1/exams/${id}`, { method: "DELETE" });
        toast("Exam deleted");
        await refreshView();
        break;
      case "modal-track":
        openModal(
          "New Exam Prep Track",
          `<form class="form-stack">
            <div class="form-field"><label>Subject</label><input name="subject" list="subj-list" required /></div>
            <div class="form-field"><label>Title</label><input name="title" placeholder="CS National Exam / ЕГЭ" required /></div>
            <div class="form-row">
              <div class="form-field"><label>Type</label><input name="exam_type" value="Exam" /></div>
              <div class="form-field"><label>Exam Date</label><input name="exam_date" type="date" /></div>
            </div>
            <div class="form-row">
              <div class="form-field"><label>Target Score</label><input name="target_score" type="number" value="90" /></div>
              <div class="form-field"><label>Max Score</label><input name="max_score" type="number" value="100" /></div>
            </div>
            <div class="modal-foot"><button type="submit" class="btn btn-primary">Create</button></div>
          </form>`,
          async (fd) => {
            await api("/api/v1/prep-tracks", {
              method: "POST",
              body: JSON.stringify({
                subject: fd.get("subject"),
                title: fd.get("title"),
                exam_type: fd.get("exam_type"),
                exam_date: fd.get("exam_date"),
                target_score: parseInt(fd.get("target_score"), 10) || 90,
                max_score: parseInt(fd.get("max_score"), 10) || 100,
              }),
            });
            toast("Prep track created");
            await refreshView();
          },
        );
        break;
      case "del-track":
        await api(`/api/v1/prep-tracks/${id}`, { method: "DELETE" });
        toast("Track deleted");
        await refreshView();
        break;
      case "modal-topic":
        openModal(
          "Add Syllabus Topic",
          `<form class="form-stack">
            <div class="form-field"><label>Topic title</label><input name="title" required /></div>
            <div class="modal-foot"><button type="submit" class="btn btn-primary">Add</button></div>
          </form>`,
          async (fd) => {
            await api(`/api/v1/prep-tracks/${id}/topics`, {
              method: "POST",
              body: JSON.stringify({ title: fd.get("title") }),
            });
            await refreshView();
          },
        );
        break;
      case "cycle-topic":
        await api(
          `/api/v1/prep-tracks/${el.getAttribute("data-tid")}/topics/${el.getAttribute("data-topid")}/cycle`,
          { method: "POST" },
        );
        await refreshView();
        break;
      case "del-topic":
        await api(
          `/api/v1/prep-tracks/${el.getAttribute("data-tid")}/topics/${el.getAttribute("data-topid")}`,
          { method: "DELETE" },
        );
        await refreshView();
        break;
      case "modal-mock":
        openModal(
          "Log Mock Exam Attempt",
          `<form class="form-stack">
            <div class="form-row">
              <div class="form-field"><label>Date</label><input name="date" type="date" value="${new Date().toISOString().slice(0, 10)}" /></div>
              <div class="form-field"><label>Scaled Score</label><input name="scaled_score" type="number" required /></div>
            </div>
            <div class="form-field"><label>Notes</label><input name="notes" /></div>
            <div class="modal-foot"><button type="submit" class="btn btn-primary">Save</button></div>
          </form>`,
          async (fd) => {
            await api(`/api/v1/prep-tracks/${id}/mocks`, {
              method: "POST",
              body: JSON.stringify({
                date: fd.get("date"),
                scaled_score: parseInt(fd.get("scaled_score"), 10) || 0,
                notes: fd.get("notes"),
              }),
            });
            toast("Mock logged");
            await refreshView();
          },
        );
        break;
      case "del-mock":
        await api(
          `/api/v1/prep-tracks/${el.getAttribute("data-tid")}/mocks/${el.getAttribute("data-mid")}`,
          { method: "DELETE" },
        );
        await refreshView();
        break;
      case "sched-par":
        state.schedParity = parseInt(el.getAttribute("data-par"), 10) || 0;
        await refreshView();
        break;
      case "modal-lesson":
        openModal(
          "Add Lesson",
          `<form class="form-stack">
            <div class="form-row">
              <div class="form-field"><label>Day</label><select name="day">${t(
                "weekdays",
              )
                .map((w, i) => `<option value="${i}">${esc(w)}</option>`)
                .join("")}</select></div>
              <div class="form-field"><label>Start (HH:MM)</label><input name="start_time" value="08:30" required /></div>
            </div>
            <div class="form-field"><label>Subject</label><input name="subject" list="subj-list" required /></div>
            <div class="form-row">
              <div class="form-field"><label>Room</label><input name="room" /></div>
              <div class="form-field"><label>Week</label><select name="week_parity"><option value="0">Every week</option><option value="1">Odd</option><option value="2">Even</option></select></div>
            </div>
            <div class="modal-foot"><button type="submit" class="btn btn-primary">Save</button></div>
          </form>`,
          async (fd) => {
            await api("/api/v1/schedule", {
              method: "POST",
              body: JSON.stringify({
                day: parseInt(fd.get("day"), 10),
                start_time: fd.get("start_time"),
                subject: fd.get("subject"),
                room: fd.get("room"),
                week_parity: parseInt(fd.get("week_parity"), 10) || 0,
              }),
            });
            toast("Lesson added");
            await refreshView();
          },
        );
        break;
      case "del-lesson":
        await api(`/api/v1/schedule/${id}`, { method: "DELETE" });
        toast("Lesson deleted");
        await refreshView();
        break;
      case "modal-override":
        openModal(
          "Add Schedule Override",
          `<form class="form-stack">
            <div class="form-row">
              <div class="form-field"><label>Date</label><input name="date" type="date" value="${new Date().toISOString().slice(0, 10)}" required /></div>
              <div class="form-field"><label>Start (HH:MM)</label><input name="start_time" value="08:30" required /></div>
            </div>
            <div class="form-field"><label>Subject</label><input name="subject" list="subj-list" required /></div>
            <div class="form-row">
              <div class="form-field"><label>Room</label><input name="room" /></div>
              <div class="form-field"><label>Notes</label><input name="notes" /></div>
            </div>
            <div class="modal-foot"><button type="submit" class="btn btn-primary">Save</button></div>
          </form>`,
          async (fd) => {
            await api("/api/v1/schedule/overrides", {
              method: "POST",
              body: JSON.stringify({
                date: fd.get("date"),
                start_time: fd.get("start_time"),
                subject: fd.get("subject"),
                room: fd.get("room"),
                notes: fd.get("notes"),
              }),
            });
            toast("Override saved");
            await refreshView();
          },
        );
        break;
      case "del-ov":
        await api(`/api/v1/schedule/overrides/${id}`, { method: "DELETE" });
        toast("Override deleted");
        await refreshView();
        break;
      case "focus-item":
        await api("/api/v1/focus/timer", {
          method: "POST",
          body: JSON.stringify({
            action: "start",
            subject: el.getAttribute("data-subj"),
            target_kind: el.getAttribute("data-kind"),
            target_id: id,
            target_title: el.getAttribute("data-title"),
          }),
        });
        state.view = "focus";
        toast("Pomodoro started");
        await refreshView();
        break;
      case "pomo": {
        const pact = el.getAttribute("data-pact");
        const body = { action: pact };
        if (pact === "start") {
          body.subject = $("pomo-subj")?.value || "";
          body.preset_idx = parseInt($("pomo-preset")?.value, 10) || 0;
        }
        await api("/api/v1/focus/timer", {
          method: "POST",
          body: JSON.stringify(body),
        });
        toast(`Timer: ${pact}`);
        await refreshView();
        break;
      }
      case "modal-focus":
        openModal(
          "Log Focus Session",
          `<form class="form-stack">
            <div class="form-field"><label>Subject (blank = General)</label><input name="subject" list="subj-list" /></div>
            <div class="form-field"><label>Minutes</label><input name="minutes" type="number" min="1" max="600" value="25" required /></div>
            <div class="form-field"><label>Notes</label><input name="notes" /></div>
            <div class="modal-foot"><button type="submit" class="btn btn-primary">Log</button></div>
          </form>`,
          async (fd) => {
            await api("/api/v1/focus", {
              method: "POST",
              body: JSON.stringify({
                subject: fd.get("subject"),
                minutes: parseInt(fd.get("minutes"), 10),
                notes: fd.get("notes"),
              }),
            });
            toast("Focus session logged");
            await refreshView();
          },
        );
        break;
      case "del-focus":
        await api(`/api/v1/focus/${id}`, { method: "DELETE" });
        toast("Session deleted");
        await refreshView();
        break;
      case "modal-card":
        showCardModal(null);
        break;
      case "edit-card":
        showCardModal((state.reviewData?.all || []).find((c) => c.id === id));
        break;
      case "del-card":
        await api(`/api/v1/review/${id}`, { method: "DELETE" });
        toast("Card deleted");
        await refreshView();
        break;
      case "rev-reveal":
        state.reviewRevealed = true;
        renderReview();
        break;
      case "rev-rate":
        await api(`/api/v1/review/${id}/rate`, {
          method: "POST",
          body: JSON.stringify({
            rating: parseInt(el.getAttribute("data-r"), 10),
          }),
        });
        state.reviewRevealed = false;
        state.reviewCardId = 0;
        toast("Review scheduled");
        await refreshView();
        break;
    }
  }

  // ── SSE, Exports & Boot ──────────────────────────────────────────────────

  function startSSE() {
    if (es) es.close();
    es = new EventSource("/api/v1/events");
    es.addEventListener("revision", () => {
      const b = $("sync-badge");
      b.className = "sync-badge";
      b.innerHTML = '<span class="dot"></span>Live';
      refreshView().catch(() => {});
    });
    es.onerror = () => {
      const b = $("sync-badge");
      b.className = "sync-badge offline";
      b.innerHTML = '<span class="dot"></span>Reconnecting';
    };
  }

  async function downloadExport(format) {
    const res = await fetch("/api/v1/export" + qs({ format }), {
      credentials: "same-origin",
    });
    if (!res.ok) throw new Error("Export failed");
    const blob = await res.blob();
    const disp = res.headers.get("Content-Disposition") || "";
    const m = disp.match(/filename="([^"]+)"/);
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = m ? m[1] : `ediary.${format}`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  }

  async function boot() {
    initTheme();
    const hashMatch = location.hash.match(/token=([a-zA-Z0-9._-]+)/);
    if (hashMatch) {
      history.replaceState(null, "", location.pathname + location.search);
      try {
        await api("/api/v1/auth", {
          method: "POST",
          body: JSON.stringify({ token: hashMatch[1] }),
        });
      } catch {
        showAuth();
        return;
      }
    }
    try {
      await refreshView();
      $("auth-screen").classList.add("hidden");
      $("app-shell").classList.remove("hidden");
      startSSE();
    } catch {
      showAuth();
    }
  }

  // Wire static controls
  $("auth-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    const errEl = $("auth-error");
    errEl.classList.add("hidden");
    try {
      await api("/api/v1/auth", {
        method: "POST",
        body: JSON.stringify({ token: $("tok-input").value.trim() }),
      });
      $("tok-input").value = "";
      $("auth-screen").classList.add("hidden");
      $("app-shell").classList.remove("hidden");
      await refreshView();
      startSSE();
    } catch (err) {
      errEl.textContent = err.message;
      errEl.classList.remove("hidden");
    }
  });

  $("btn-logout").addEventListener("click", async () => {
    await fetch("/api/v1/logout", {
      method: "POST",
      credentials: "same-origin",
    }).catch(() => {});
    showAuth();
  });

  $("theme-toggle").addEventListener("click", () => {
    const cur = document.documentElement.getAttribute("data-theme") || "light";
    applyTheme(cur === "dark" ? "light" : "dark");
  });

  $("period-select").addEventListener("change", (e) => {
    state.period = parseInt(e.target.value, 10) || 0;
    refreshView().catch((err) => toast(err.message, "err"));
  });

  $("drafts-toggle").addEventListener("change", (e) => {
    state.drafts = e.target.checked;
    refreshView().catch((err) => toast(err.message, "err"));
  });

  $("main-nav").addEventListener("click", (e) => {
    const btn = e.target.closest("[data-view]");
    if (!btn) return;
    state.view = btn.getAttribute("data-view");
    $("sidebar").classList.remove("open");
    $("sidebar-backdrop").classList.add("hidden");
    refreshView().catch((err) => toast(err.message, "err"));
  });

  $("menu-toggle").addEventListener("click", () => {
    $("sidebar").classList.add("open");
    $("sidebar-backdrop").classList.remove("hidden");
  });
  $("sidebar-close").addEventListener("click", () => {
    $("sidebar").classList.remove("open");
    $("sidebar-backdrop").classList.add("hidden");
  });
  $("sidebar-backdrop").addEventListener("click", () => {
    $("sidebar").classList.remove("open");
    $("sidebar-backdrop").classList.add("hidden");
  });

  $("modal-close").addEventListener("click", closeModal);
  $("modal-backdrop").addEventListener("click", (e) => {
    if (e.target === $("modal-backdrop")) closeModal();
  });
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape") closeModal();
  });

  document.addEventListener("click", async (e) => {
    const exp = e.target.closest("[data-export]");
    if (exp) {
      try {
        await downloadExport(exp.getAttribute("data-export"));
      } catch (err) {
        toast(err.message, "err");
      }
      return;
    }
    const act = e.target.closest("[data-action]");
    if (act) {
      try {
        await handleAction(act);
      } catch (err) {
        toast(err.message, "err");
      }
    }
  });

  boot();
})();
