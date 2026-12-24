"use strict";

(function () {
  const {
    t,
    esc,
    setLang,
    getLang,
    localTodayISO,
    applyStaticI18n,
    formatGrade,
    formatDuration,
  } = window.ED_I18N;
  const VIEWS = window.ED_VIEWS;

  const state = {
    view: "overview",
    year: "",
    operationalYear: "",
    isArchive: false,
    period: 0,
    drafts: false,
    search: "",
    hwActiveOnly: true,
    hwTag: "",
    examsUpcomingOnly: true,
    schedParity: 0,
    statsSubTab: "subjects",
    cmpMode: "periods",
    cmpA: "",
    cmpB: "",
    calc: { subject: "", weight: 1, category: "", simulated: [], result: null },
    gpa: { target: "", weight: 1, useCredits: false, data: null },
    reviewMode: "due",
    reviewCardID: 0,
    reviewRevealed: false,
    cramFilter: { subject: "", trackID: 0, hardOnly: false },
    cramQueue: [],
    mockRun: null,
    weeklyWizard: { step: 0, overdueResolved: 0, budget: null, respectRest: true, winNote: "", focusNote: "", data: null },
    forecastDays: 30,
    forecastData: null,
    planBudget: Number(localStorage.getItem("ediary_plan_budget")) || 0,
    planRespectRest: localStorage.getItem("ediary_plan_rest") !== "0",
    summaryData: null,
    viewData: null,
    selGrades: new Set(),
    timer: null,
    timerRemainingSec: null,
    timerAutoFinishing: false,
    pomoSubject: "",
    pomoPresetIdx: 0,
    sse: null,
    tickHandle: null,
    toastTimer: null,
    searchTimer: null,
    cmdTimer: null,
  };

  const $ = (id) => document.getElementById(id);

  // ── Toast & Web Audio Chime ──────────────────────────────────────────────

  function showToast(msg, kind = "ok") {
    const el = $("toast");
    if (!el) return;
    el.textContent = msg;
    el.className = `toast ${kind}`;
    clearTimeout(state.toastTimer);
    state.toastTimer = setTimeout(() => el.classList.add("hidden"), 3200);
  }

  function playChime() {
    try {
      const AC = window.AudioContext || window.webkitAudioContext;
      if (!AC) return;
      const ctx = new AC();
      [523.25, 659.25, 783.99].forEach((freq, i) => {
        const osc = ctx.createOscillator();
        const gain = ctx.createGain();
        osc.type = "sine";
        osc.frequency.value = freq;
        const start = ctx.currentTime + i * 0.14;
        gain.gain.setValueAtTime(0.001, start);
        gain.gain.exponentialRampToValueAtTime(0.14, start + 0.03);
        gain.gain.exponentialRampToValueAtTime(0.0001, start + 0.35);
        osc.connect(gain);
        gain.connect(ctx.destination);
        osc.start(start);
        osc.stop(start + 0.36);
      });
    } catch (_) {}
  }

  function sendBrowserNotification(title, body) {
    if (!("Notification" in window)) return;
    if (Notification.permission === "granted") {
      try {
        new Notification(title, { body });
      } catch (_) {}
    } else if (Notification.permission === "default") {
      Notification.requestPermission().catch(() => {});
    }
  }

  // ── Theme ────────────────────────────────────────────────────────────────

  const VALID_THEMES = new Set([
    "light",
    "dark",
    "gruvbox-dark",
    "gruvbox-light",
    "catppuccin-latte",
    "catppuccin-mocha",
    "nord",
    "tokyo-night",
    "dracula",
    "solarized-dark",
    "solarized-light",
    "rose-pine",
    "rose-pine-dawn",
    "everforest-dark",
    "kanagawa",
  ]);

  function initTheme() {
    const saved =
      localStorage.getItem("ediary_theme") ||
      (window.matchMedia &&
      window.matchMedia("(prefers-color-scheme: dark)").matches
        ? "dark"
        : "light");
    applyTheme(saved);
  }

  const customThemes = new Map();
  const CUSTOM_THEME_VARS = [
    "--bg", "--surface", "--ink", "--muted", "--accent", "--border",
    "--ok", "--info", "--warn", "--err",
    "--heat-0", "--heat-1", "--heat-2", "--heat-3", "--heat-4",
  ];

  function clearCustomThemeVars() {
    for (const v of CUSTOM_THEME_VARS) {
      document.documentElement.style.removeProperty(v);
    }
  }

  function applyTheme(mode) {
    clearCustomThemeVars();
    if (customThemes.has(mode)) {
      const ct = customThemes.get(mode);
      document.documentElement.dataset.theme = ct.dark ? "dark" : "light";
      // Map both TUI CustomTheme keys (accent_bg, green, blue, amber, red, heat[])
      // and optional Web aliases (surface/panel, accent, ok, warn, err).
      const mapping = {
        "--bg": ct.bg,
        "--surface": ct.panel || ct.surface || ct.sel_bg,
        "--ink": ct.text || ct.fg,
        "--muted": ct.muted,
        "--accent": ct.accent || ct.accent_bg || ct.tab_active_bg,
        "--border": ct.border,
        "--ok": ct.ok || ct.green,
        "--info": ct.info || ct.blue,
        "--warn": ct.warn || ct.amber,
        "--err": ct.err || ct.red,
      };
      if (Array.isArray(ct.heat)) {
        for (let i = 0; i < 5; i++) {
          if (ct.heat[i]) mapping[`--heat-${i}`] = ct.heat[i];
        }
      }
      for (const [k, val] of Object.entries(mapping)) {
        if (val) document.documentElement.style.setProperty(k, val);
      }
      localStorage.setItem("ediary_theme", mode);
      const sel = $("theme-select");
      if (sel && sel.value !== mode) sel.value = mode;
      return;
    }
    const theme = VALID_THEMES.has(mode) ? mode : "light";
    document.documentElement.dataset.theme = theme;
    localStorage.setItem("ediary_theme", theme);
    const sel = $("theme-select");
    if (sel && sel.value !== theme) sel.value = theme;
  }

  async function loadCustomThemes() {
    try {
      const res = await api("/api/v1/themes");
      const list = Array.isArray(res && res.themes) ? res.themes : [];
      if (list.length === 0) return;
      const sel = $("theme-select");
      if (!sel) return;
      let grp = sel.querySelector("optgroup[data-custom=1]");
      if (grp) grp.remove();
      grp = document.createElement("optgroup");
      grp.label = getLang() === "ru" ? "Пользовательские" : "Custom";
      grp.dataset.custom = "1";
      list.forEach((tObj) => {
        if (!tObj || !tObj.name) return;
        const key = `custom:${tObj.name}`;
        customThemes.set(key, tObj);
        const opt = document.createElement("option");
        opt.value = key;
        opt.textContent = tObj.name;
        grp.appendChild(opt);
      });
      if (grp.children.length > 0) sel.appendChild(grp);
      const saved = localStorage.getItem("ediary_theme");
      if (saved && customThemes.has(saved)) applyTheme(saved);
    } catch (_) {}
  }

  // ── API Client ───────────────────────────────────────────────────────────

  function queryParams(extra) {
    const p = new URLSearchParams();
    if (state.year) p.set("year", state.year);
    if (state.period > 0) p.set("period", String(state.period));
    if (state.drafts) p.set("drafts", "1");
    if (extra) {
      for (const [k, v] of Object.entries(extra)) {
        if (v !== undefined && v !== null && v !== "") p.set(k, String(v));
      }
    }
    const qs = p.toString();
    return qs ? `?${qs}` : "";
  }

  async function api(path, opts = {}) {
    const headers = Object.assign({}, opts.headers || {});
    if (opts.body !== undefined) headers["Content-Type"] = "application/json";
    if (state.year) headers["X-Ediary-Year"] = state.year;

    const resp = await fetch(path, {
      method: opts.method || "GET",
      credentials: "same-origin",
      headers,
      body: opts.body !== undefined ? JSON.stringify(opts.body) : undefined,
    });
    if (resp.status === 401) {
      showAuthScreen();
      throw new Error("Unauthorized");
    }
    const data = await resp.json().catch(() => ({}));
    if (!resp.ok) {
      throw new Error(data.error || `HTTP ${resp.status}`);
    }
    return data;
  }

  // ── Auth & SSE ───────────────────────────────────────────────────────────

  function showAuthScreen() {
    closeSSE();
    closeModal();
    closeCmdPalette();
    state.timer = null;
    state.timerRemainingSec = null;
    state.timerAutoFinishing = false;
    state.summaryData = null;
    state.viewData = null;
    state.lastSSERev = null;
    const root = $("view-root");
    if (root) root.innerHTML = "";
    $("app-shell").classList.add("hidden");
    $("auth-screen").classList.remove("hidden");
    const inp = $("tok-input");
    if (inp) inp.focus();
  }

  function showAppShell() {
    $("auth-screen").classList.add("hidden");
    $("app-shell").classList.remove("hidden");
  }

  async function loginWithToken(token) {
    const resp = await fetch("/api/v1/auth", {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ token: token.trim() }),
    });
    if (!resp.ok) {
      const err = await resp.json().catch(() => ({}));
      throw new Error(err.error || t("auth_err"));
    }
  }

  function closeSSE() {
    if (state.sse) {
      state.sse.close();
      state.sse = null;
    }
  }

  function connectSSE() {
    closeSSE();
    const badge = $("sync-badge");
    const es = new EventSource("/api/v1/events");
    state.sse = es;

    es.onopen = () => {
      if (badge) {
        badge.classList.remove("offline");
        badge.innerHTML = `<span class="dot"></span>${esc(t("live"))}`;
      }
    };

    es.addEventListener("revision", (ev) => {
      let rev = null;
      try {
        rev = JSON.parse(ev.data).revision;
      } catch (_) {}
      if (rev != null && state.lastSSERev === rev) {
        return;
      }
      const isInitial = state.lastSSERev == null;
      state.lastSSERev = rev;
      if (isInitial) {
        return;
      }
      refreshAll(true);
    });

    es.onerror = async () => {
      if (badge) {
        badge.classList.add("offline");
        badge.innerHTML = `<span class="dot"></span>${esc(t("reconnecting"))}`;
      }
      // Probe auth status so expired/rotated tokens cleanly return to login screen.
      try {
        const probe = await fetch("/api/v1/summary", {
          credentials: "same-origin",
        });
        if (probe.status === 401) {
          showAuthScreen();
        }
      } catch (_) {}
    };
  }

  // ── Data Loading & Shell Sync ────────────────────────────────────────────

  function updateSidebarAndTopbar() {
    const data = state.summaryData;
    if (!data || !data.summary) return;
    const sum = data.summary;

    if (data.language && data.language !== getLang()) {
      setLang(data.language);
      applyStaticI18n();
    }
    $("lang-toggle").textContent = getLang().toUpperCase();
    applyTheme(document.documentElement.dataset.theme || "light");

    state.operationalYear = data.operational_year || sum.academic_year;
    state.isArchive = !!data.is_archive_year;
    if (!state.year) state.year = sum.academic_year;

    $("sb-owner").textContent = sum.owner || "Student";
    $("sb-period").textContent = `${sum.academic_year} • ${sum.period || ""}`;

    // Year selector
    const yearSel = $("year-select");
    const years = data.years || [];
    yearSel.innerHTML = years
      .map(
        (y) =>
          `<option value="${esc(y.year)}"${y.year === state.year ? " selected" : ""}>${esc(y.year)}${y.operational ? " ★" : ""}</option>`,
      )
      .join("");

    // Archive banner
    const archBanner = $("archive-banner");
    if (state.isArchive) {
      $("archive-banner-text").textContent = t("archive_banner", {
        year: state.year,
        op: state.operationalYear,
      });
      archBanner.classList.remove("hidden");
    } else {
      archBanner.classList.add("hidden");
    }

    // Period selector
    const pCount = data.period_count || 4;
    const pMode = sum.period_mode || "quarters";
    const pPrefix =
      pMode === "trimesters"
        ? t("period_t")
        : pMode === "semesters"
          ? t("period_s")
          : t("period_q");
    const frozenSet = new Set(data.frozen_periods || []);
    if (state.period > pCount) state.period = 0;
    const pSel = $("period-select");
    let pHtml = `<option value="0"${state.period === 0 ? " selected" : ""}>${esc(t("all_periods"))}</option>`;
    for (let i = 1; i <= pCount; i++) {
      pHtml += `<option value="${i}"${state.period === i ? " selected" : ""}>${esc(pPrefix)} ${i}${frozenSet.has(i) ? " 🔒" : ""}</option>`;
    }
    pSel.innerHTML = pHtml;

    // Live lesson / holiday pill
    const pill = $("live-pill");
    const live = sum.live_lesson || {};
    pill.className = "live-pill hidden";
    if (live.on_holiday) {
      pill.textContent = t("holiday_pill", { s: live.holiday_name || "" });
      pill.className = "live-pill holiday";
    } else if (live.state === "in_class" && live.current_lesson) {
      pill.textContent = t("in_class_pill", {
        s: live.current_lesson.subject,
        m: live.minutes_left,
      });
      pill.className = "live-pill";
    } else if (live.state === "break" && live.next_lesson) {
      pill.textContent = t("break_pill", {
        m: live.minutes_left,
        s: live.next_lesson.subject,
      });
      pill.className = "live-pill break";
    } else if (live.state === "upcoming" && live.next_lesson) {
      pill.textContent = t("upcoming_pill", {
        m: live.minutes_left,
        s: live.next_lesson.subject,
      });
      pill.className = "live-pill break";
    }

    // Badges
    setBadge("badge-remarks", sum.active_remarks);
    setBadge("badge-hw", sum.active_hw);
    setBadge("badge-att", sum.attendance ? sum.attendance.absent_lessons : 0);
    setBadge("badge-review", sum.due_reviews);

    // Subject datalist
    const dl = $("subj-list");
    dl.innerHTML = (data.subjects || [])
      .map((s) => `<option value="${esc(s.name)}"></option>`)
      .join("");

    // Page title
    const navKeyMap = {
      overview: "nav_overview",
      grades: "nav_grades",
      homework: "nav_hw",
      exams: "nav_exams",
      stats: "nav_stats",
      schedule: "nav_schedule",
      attendance: "nav_attendance",
      planner: "nav_planner",
      focus: "nav_focus",
      review: "nav_review",
    };
    $("page-title").textContent = t(navKeyMap[state.view] || "nav_overview");
    document.querySelectorAll("#main-nav .nav-item").forEach((btn) => {
      btn.classList.toggle("active", btn.dataset.view === state.view);
    });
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

  async function loadCurrentViewData() {
    switch (state.view) {
      case "overview":
        state.viewData = state.summaryData;
        break;
      case "grades":
        state.viewData = await api(
          `/api/v1/grades${queryParams({ q: state.search })}`,
        );
        break;
      case "homework":
        state.viewData = await api(
          `/api/v1/homeworks${queryParams({ q: state.search, active: state.hwActiveOnly ? "1" : "", tag: state.hwTag })}`,
        );
        break;
      case "exams":
        state.viewData = await api(
          `/api/v1/exams${queryParams({ q: state.search, upcoming: state.examsUpcomingOnly ? "1" : "" })}`,
        );
        break;
      case "stats": {
        const extra = { compare_mode: state.cmpMode };
        if (state.cmpMode === "periods" && state.cmpA && state.cmpB) {
          extra.compare_a = state.cmpA;
          extra.compare_b = state.cmpB;
        } else if (state.cmpMode === "years" && state.cmpA && state.cmpB) {
          extra.year_a = state.cmpA;
          extra.year_b = state.cmpB;
        }
        state.viewData = await api(`/api/v1/stats${queryParams(extra)}`);
        if (state.statsSubTab === "whatif") await refreshCalc();
        if (state.statsSubTab === "gpa") await refreshGPA();
        break;
      }
      case "schedule":
        state.viewData = await api(
          `/api/v1/schedule${queryParams({ parity: state.schedParity })}`,
        );
        break;
      case "attendance":
        state.viewData = await api(
          `/api/v1/attendance${queryParams({ q: state.search })}`,
        );
        break;
      case "planner":
        state.viewData = await api(
          `/api/v1/plan/week${queryParams({
            days: 7,
            budget: state.planBudget || 0,
            respect_rest: state.planRespectRest ? 1 : 0,
          })}`,
        );
        try {
          state.forecastData = await api(
            `/api/v1/forecast?days=${state.forecastDays || 30}`,
          );
        } catch (_) {
          state.forecastData = null;
        }
        break;
      case "focus":
        state.viewData = await api(
          `/api/v1/focus${queryParams({ q: state.search })}`,
        );
        syncTimerFromServer(
          state.viewData.active_timer,
          state.viewData.server_now,
        );
        break;
      case "review":
        state.viewData = await api(
          `/api/v1/review${queryParams({ q: state.search })}`,
        );
        if (state.reviewMode === "cram") {
          await loadCramQueue();
        }
        break;
    }
  }

  async function refreshCalc() {
    const subjects = (state.summaryData && state.summaryData.subjects) || [];
    if (!state.calc.subject && subjects.length > 0) {
      state.calc.subject = subjects[0].name;
    }
    if (!state.calc.subject) {
      state.calc.result = null;
      return;
    }
    try {
      state.calc.result = await api(`/api/v1/calc${queryParams()}`, {
        method: "POST",
        body: {
          subject: state.calc.subject,
          period: state.period,
          include_drafts: state.drafts,
          grade_weight: Number(state.calc.weight) || 1.0,
          simulated: state.calc.simulated,
        },
      });
    } catch (_) {
      state.calc.result = null;
    }
  }

  async function refreshGPA() {
    try {
      state.gpa.data = await api(
        `/api/v1/gpa-plan${queryParams({
          weight: state.gpa.weight,
          target: state.gpa.target,
          credits: state.gpa.useCredits ? "1" : "",
        })}`,
      );
    } catch (_) {
      state.gpa.data = null;
    }
  }

  function renderView() {
    const root = $("view-root");
    const activeEl = document.activeElement;
    let focusRestore = null;
    if (activeEl && root.contains(activeEl)) {
      if (activeEl.id) {
        focusRestore = {
          sel: `#${CSS.escape(activeEl.id)}`,
          val: activeEl.value,
          s: activeEl.selectionStart,
          e: activeEl.selectionEnd,
        };
      } else if (
        activeEl.tagName === "INPUT" &&
        activeEl.closest(".subtask-add-form, .topic-add-form")
      ) {
        const form = activeEl.closest("form");
        const idAttr = form.dataset.id || "";
        const cls = form.classList.contains("subtask-add-form")
          ? ".subtask-add-form"
          : ".topic-add-form";
        focusRestore = {
          sel: `${cls}[data-id="${CSS.escape(idAttr)}"] input`,
          val: activeEl.value,
          s: activeEl.selectionStart,
          e: activeEl.selectionEnd,
        };
      }
    }

    const renderer = VIEWS[state.view] || VIEWS.overview;
    root.innerHTML = renderer(state);

    if (focusRestore) {
      const next = root.querySelector(focusRestore.sel);
      if (next) {
        if (
          typeof focusRestore.val === "string" &&
          next.id !== "view-search" &&
          focusRestore.val !== ""
        ) {
          next.value = focusRestore.val;
        }
        next.focus();
        if (
          focusRestore.s != null &&
          focusRestore.e != null &&
          typeof next.setSelectionRange === "function"
        ) {
          try {
            next.setSelectionRange(focusRestore.s, focusRestore.e);
          } catch (_) {}
        }
      }
    }
  }

  let refreshSeq = 0;
  async function refreshAll(silent = false) {
    const seq = ++refreshSeq;
    try {
      const sumData = await api(`/api/v1/summary${queryParams()}`);
      if (seq !== refreshSeq) return;
      state.summaryData = sumData;
      updateSidebarAndTopbar();
      await loadCurrentViewData();
      if (seq !== refreshSeq) return;
      if (state.view !== "focus") {
        // Keep Pomodoro timer badge fresh across tabs.
        const fData = await api(`/api/v1/focus${queryParams()}`).catch(
          () => null,
        );
        if (seq !== refreshSeq) return;
        if (fData) syncTimerFromServer(fData.active_timer, fData.server_now);
      }
      renderView();
    } catch (err) {
      if (seq !== refreshSeq) return;
      if (!silent && err.message !== "Unauthorized") {
        showToast(err.message, "err");
      }
    }
  }

  // ── Pomodoro Timer Sync & Auto-Finish ────────────────────────────────────

  function syncTimerFromServer(tmr, serverNow) {
    state.timer = tmr || null;
    state.timerAutoFinishing = false;
    if (!tmr) {
      state.timerRemainingSec = null;
      updateTimerBadge();
      return;
    }
    if (tmr.preset_idx != null) state.pomoPresetIdx = tmr.preset_idx;
    if (tmr.subject) state.pomoSubject = tmr.subject;
    if (tmr.running && tmr.deadline) {
      const nowMs = serverNow ? Date.parse(serverNow) : Date.now();
      const diff = Math.max(
        0,
        Math.round((Date.parse(tmr.deadline) - nowMs) / 1000),
      );
      state.timerRemainingSec = diff;
    } else {
      state.timerRemainingSec = Math.max(0, tmr.remaining_sec || 0);
    }
    updateTimerBadge();
  }

  function updateTimerBadge() {
    const badge = $("badge-timer");
    if (!badge) return;
    if (state.timer && state.timer.running && state.timerRemainingSec != null) {
      const mm = String(Math.floor(state.timerRemainingSec / 60)).padStart(
        2,
        "0",
      );
      const ss = String(state.timerRemainingSec % 60).padStart(2, "0");
      badge.textContent = `${mm}:${ss}`;
      badge.classList.remove("hidden");
    } else {
      badge.classList.add("hidden");
    }
  }

  function startTimerTicker() {
    if (state.tickHandle) clearInterval(state.tickHandle);
    state.tickHandle = setInterval(async () => {
      if (state.mockRun && state.mockRun.running) {
        state.mockRun.elapsedSec =
          (state.mockRun.baseSec || 0) +
          Math.max(0, Math.floor((Date.now() - state.mockRun.startedAt) / 1000));
        const mc = $("mock-timer-clock");
        if (mc) {
          const s = state.mockRun.elapsedSec;
          const hh = String(Math.floor(s / 3600)).padStart(2, "0");
          const mm = String(Math.floor((s % 3600) / 60)).padStart(2, "0");
          const ss = String(s % 60).padStart(2, "0");
          mc.textContent = `${hh}:${mm}:${ss}`;
        }
      }
      if (!state.timer || !state.timer.running || !state.timer.deadline) return;
      const rem = Math.max(
        0,
        Math.round((Date.parse(state.timer.deadline) - Date.now()) / 1000),
      );
      state.timerRemainingSec = rem;
      updateTimerBadge();
      const clock = $("pomo-clock");
      if (clock) {
        const mm = String(Math.floor(rem / 60)).padStart(2, "0");
        const ss = String(rem % 60).padStart(2, "0");
        clock.textContent = `${mm}:${ss}`;
      }
      if (rem === 0 && !state.timerAutoFinishing) {
        state.timerAutoFinishing = true;
        try {
          const res = await api("/api/v1/focus/timer", {
            method: "POST",
            body: { action: "finish" },
          });
          playChime();
          const msg = t("pomo_finished", { m: res.logged_minutes || 25 });
          sendBrowserNotification("ediary Pomodoro", msg);
          showToast(msg, "ok");
          await refreshAll(true);
        } catch (err) {
          if (err && err.message === "Unauthorized") {
            return;
          }
          state.timerAutoFinishing = false;
        }
      }
    }, 1000);
  }

  // ── Modals ───────────────────────────────────────────────────────────────

  function openModal(title, bodyHTML, onSubmit) {
    $("modal-title").textContent = title;
    const body = $("modal-body");
    body.innerHTML = bodyHTML;
    $("modal-backdrop").classList.remove("hidden");
    const form = body.querySelector("form");
    if (form && typeof onSubmit === "function") {
      form.addEventListener("submit", async (e) => {
        e.preventDefault();
        try {
          await onSubmit(new FormData(form), form);
          closeModal();
          await refreshAll(true);
        } catch (err) {
          showToast(err.message, "err");
        }
      });
      const firstIn = form.querySelector("input, select, textarea");
      if (firstIn) firstIn.focus();
    }
  }

  function closeModal() {
    $("modal-backdrop").classList.add("hidden");
    $("modal-body").innerHTML = "";
  }

  function modalFoot() {
    return `<div class="modal-foot">
      <button type="button" class="btn btn-ghost" data-modal-cancel>${esc(t("btn_cancel"))}</button>
      <button type="submit" class="btn btn-primary">${esc(t("btn_save"))}</button>
    </div>`;
  }

  function openGradeModal(existing) {
    const scale =
      (state.summaryData &&
        state.summaryData.summary &&
        state.summaryData.summary.grading_scale) ||
      "5";
    const pCount = (state.summaryData && state.summaryData.period_count) || 4;
    const defP = existing
      ? existing.period
      : state.period > 0
        ? state.period
        : 1;
    const defDate = existing
      ? (existing.date || "").slice(0, 10)
      : localTodayISO();
    const defVal = existing ? formatGrade(existing.value_100, scale) : "";

    openModal(
      existing ? t("modal_edit_grade") : t("modal_add_grade"),
      `<form class="form-stack">
        <div class="form-field"><label>${esc(t("lbl_subject"))}</label><input name="subject" list="subj-list" value="${esc(existing ? existing.subject : "")}" required /></div>
        <div class="form-row">
          <div class="form-field"><label>${esc(t("lbl_grade_val"))}</label><input name="value" value="${esc(defVal)}" required /></div>
          <div class="form-field"><label>${esc(t("lbl_weight"))}</label><input name="weight" type="number" step="0.1" min="0.1" max="10" value="${esc(existing ? existing.weight : "1")}" /></div>
        </div>
        <div class="form-row">
          <div class="form-field"><label>${esc(t("lbl_period"))}</label><select name="period">${Array.from({ length: pCount }, (_, i) => `<option value="${i + 1}"${defP === i + 1 ? " selected" : ""}>P${i + 1}</option>`).join("")}</select></div>
          <div class="form-field"><label>${esc(t("lbl_date"))}</label><input name="date" type="date" value="${esc(defDate)}" /></div>
        </div>
        <div class="form-field"><label>${esc(t("lbl_category"))}</label><select name="category">
          <option value="">${esc(t("cat_none"))}</option>
          ${["hw", "classwork", "quiz", "test", "exam"].map((c) => `<option value="${c}"${existing && existing.category === c ? " selected" : ""}>${esc(t("cat_" + c))}</option>`).join("")}
        </select></div>
        <div class="form-field"><label>${esc(t("lbl_comment"))}</label><input name="comment" value="${esc(existing ? existing.comment || "" : "")}" /></div>
        <label class="ctrl-check"><input type="checkbox" name="draft"${existing && existing.draft ? " checked" : ""}/><span>${esc(t("lbl_draft"))}</span></label>
        ${modalFoot()}
      </form>`,
      async (fd) => {
        const body = {
          subject: fd.get("subject"),
          value: fd.get("value"),
          weight: Number(fd.get("weight")) || 1,
          period: Number(fd.get("period")) || 1,
          date: fd.get("date"),
          category: fd.get("category"),
          comment: fd.get("comment"),
          draft: fd.get("draft") === "on",
        };
        if (existing) {
          await api(`/api/v1/grades/${existing.id}`, { method: "PUT", body });
        } else {
          await api("/api/v1/grades", { method: "POST", body });
        }
        showToast(t("toast_saved"));
      },
    );
  }

  function openRemarkModal() {
    const pCount = (state.summaryData && state.summaryData.period_count) || 4;
    const defP = state.period > 0 ? state.period : 1;
    openModal(
      t("modal_add_remark"),
      `<form class="form-stack">
        <div class="form-field"><label>${esc(t("lbl_subject"))}</label><input name="subject" list="subj-list" required /></div>
        <div class="form-row">
          <div class="form-field"><label>${esc(t("lbl_period"))}</label><select name="period">${Array.from({ length: pCount }, (_, i) => `<option value="${i + 1}"${defP === i + 1 ? " selected" : ""}>P${i + 1}</option>`).join("")}</select></div>
          <div class="form-field"><label>${esc(t("lbl_date"))}</label><input name="date" type="date" value="${esc(localTodayISO())}" /></div>
        </div>
        <div class="form-field"><label>${esc(t("lbl_remark_text"))}</label><textarea name="text" rows="3" required></textarea></div>
        ${modalFoot()}
      </form>`,
      async (fd) => {
        await api("/api/v1/remarks", {
          method: "POST",
          body: {
            subject: fd.get("subject"),
            period: Number(fd.get("period")),
            date: fd.get("date"),
            text: fd.get("text"),
          },
        });
        showToast(t("toast_saved"));
      },
    );
  }

  function openSubjectModal(subjName) {
    const subjects = (state.summaryData && state.summaryData.subjects) || [];
    const sub = subjects.find((s) => s.name === subjName);
    if (!sub) return;
    const scale =
      (state.summaryData &&
        state.summaryData.summary &&
        state.summaryData.summary.grading_scale) ||
      "5";
    const cwStr = Object.entries(sub.category_weights || {})
      .map(([k, v]) => `${k}:${v}`)
      .join(", ");
    openModal(
      `${t("modal_edit_subject")} — ${sub.name}`,
      `<form class="form-stack">
        <div class="form-row">
          <div class="form-field"><label>${esc(t("lbl_teacher"))}</label><input name="teacher" value="${esc(sub.teacher || "")}" /></div>
          <div class="form-field"><label>${esc(t("lbl_credits"))}</label><input name="credits" type="number" step="0.5" min="0" max="30" value="${esc(sub.credits || 0)}" /></div>
        </div>
        <div class="form-row">
          <div class="form-field"><label>${esc(t("lbl_target_grade"))}</label><input name="target_grade" value="${esc(sub.target_grade_100 ? formatGrade(sub.target_grade_100, scale) : "")}" /></div>
          <div class="form-field"><label>${esc(t("lbl_drop_lowest"))}</label><input name="drop_lowest" type="number" min="0" max="10" value="${esc(sub.drop_lowest || 0)}" /></div>
        </div>
        <div class="form-field"><label>${esc(t("lbl_syllabus_mode"))}</label><select name="syllabus_mode">
          <option value="points"${sub.syllabus_mode !== "categories" ? " selected" : ""}>points</option>
          <option value="categories"${sub.syllabus_mode === "categories" ? " selected" : ""}>categories</option>
        </select></div>
        <div class="form-field"><label>${esc(t("lbl_cat_weights"))}</label><input name="cat_weights" value="${esc(cwStr)}" placeholder="hw:20, test:50, exam:30" /></div>
        <div class="form-field"><label>${esc(t("lbl_notes"))}</label><textarea name="notes" rows="2">${esc(sub.notes || "")}</textarea></div>
        ${modalFoot()}
      </form>`,
      async (fd) => {
        const cw = {};
        String(fd.get("cat_weights") || "")
          .split(",")
          .forEach((part) => {
            const [k, v] = part.split(":").map((x) => x.trim());
            if (k && Number(v) > 0) cw[k] = Number(v);
          });
        await api(`/api/v1/subjects/${sub.id}`, {
          method: "PUT",
          body: {
            teacher: fd.get("teacher"),
            credits: Number(fd.get("credits")) || 0,
            target_grade: fd.get("target_grade"),
            syllabus_mode: fd.get("syllabus_mode"),
            category_weights: cw,
            drop_lowest: Number(fd.get("drop_lowest")) || 0,
            notes: fd.get("notes"),
          },
        });
        showToast(t("toast_saved"));
      },
    );
  }

  function openHWModal(existing) {
    const defDue = existing
      ? existing.due_date
      : localTodayISO(new Date(Date.now() + 86400000));
    openModal(
      existing ? t("modal_edit_hw") : t("modal_add_hw"),
      `<form class="form-stack">
        <div class="form-field"><label>${esc(t("lbl_subject"))}</label><input name="subject" list="subj-list" value="${esc(existing ? existing.subject : "")}" required /></div>
        <div class="form-field"><label>${esc(t("lbl_task"))}</label><textarea name="task" rows="2" required>${esc(existing ? existing.task : "")}</textarea></div>
        <div class="form-row">
          <div class="form-field"><label>${esc(t("lbl_due_date"))}</label><input name="due_date" type="date" value="${esc(defDue)}" required /></div>
          <div class="form-field"><label>${esc(t("lbl_recurrence"))}</label><select name="recurrence">
            ${["", "weekly", "biweekly", "weekdays"].map((r) => `<option value="${r}"${(existing ? existing.recurrence || "" : "") === r ? " selected" : ""}>${esc(t("rec_" + (r || "none")))}</option>`).join("")}
          </select></div>
        </div>
        <div class="form-row">
          <div class="form-field"><label>${esc(t("lbl_est_min"))}</label><input name="est_minutes" type="number" min="0" max="1440" value="${esc(existing ? existing.est_minutes || 0 : 0)}" /></div>
          <div class="form-field"><label>${esc(t("lbl_tags"))}</label><input name="tags" value="${esc(existing && existing.tags ? existing.tags.join(", ") : "")}" /></div>
        </div>
        <div class="form-field"><label>${esc(t("lbl_link"))}</label><input name="link" value="${esc(existing ? existing.link || "" : "")}" placeholder="https://..." /></div>
        <label class="ctrl-check"><input type="checkbox" name="priority"${existing && existing.priority ? " checked" : ""}/><span>${esc(t("lbl_priority"))}</span></label>
        ${modalFoot()}
      </form>`,
      async (fd) => {
        const tags = String(fd.get("tags") || "")
          .split(/[,\s]+/)
          .map((s) => s.trim())
          .filter(Boolean);
        const body = {
          subject: fd.get("subject"),
          task: fd.get("task"),
          due_date: fd.get("due_date"),
          recurrence: fd.get("recurrence"),
          est_minutes: Number(fd.get("est_minutes")) || 0,
          tags,
          link: fd.get("link"),
          priority: fd.get("priority") === "on",
        };
        if (existing)
          await api(`/api/v1/homeworks/${existing.id}`, {
            method: "PUT",
            body,
          });
        else await api("/api/v1/homeworks", { method: "POST", body });
        showToast(t("toast_saved"));
      },
    );
  }

  function openExamModal(existing) {
    openModal(
      existing ? t("modal_edit_exam") : t("modal_add_exam"),
      `<form class="form-stack">
        <div class="form-row">
          <div class="form-field"><label>${esc(t("lbl_subject"))}</label><input name="subject" list="subj-list" value="${esc(existing ? existing.subject : "")}" required /></div>
          <div class="form-field"><label>${esc(t("lbl_kind"))}</label><input name="kind" value="${esc(existing ? existing.kind : "Test")}" /></div>
        </div>
        <div class="form-field"><label>${esc(t("lbl_title"))}</label><input name="title" value="${esc(existing ? existing.title : "")}" required /></div>
        <div class="form-row">
          <div class="form-field"><label>${esc(t("lbl_date"))}</label><input name="date" type="date" value="${esc(existing ? existing.date : localTodayISO())}" required /></div>
          <div class="form-field"><label>${esc(t("lbl_room"))}</label><input name="room" value="${esc(existing ? existing.room || "" : "")}" /></div>
        </div>
        <div class="form-field"><label>${esc(t("lbl_notes"))}</label><textarea name="notes" rows="2">${esc(existing ? existing.notes || "" : "")}</textarea></div>
        ${modalFoot()}
      </form>`,
      async (fd) => {
        const body = {
          subject: fd.get("subject"),
          kind: fd.get("kind"),
          title: fd.get("title"),
          date: fd.get("date"),
          room: fd.get("room"),
          notes: fd.get("notes"),
        };
        if (existing)
          await api(`/api/v1/exams/${existing.id}`, { method: "PUT", body });
        else await api("/api/v1/exams", { method: "POST", body });
        showToast(t("toast_saved"));
      },
    );
  }

  function openTrackModal(existing) {
    openModal(
      existing ? t("modal_edit_track") : t("modal_add_track"),
      `<form class="form-stack">
        <div class="form-row">
          <div class="form-field"><label>${esc(t("lbl_subject"))}</label><input name="subject" list="subj-list" value="${esc(existing ? existing.subject : "")}" required /></div>
          <div class="form-field"><label>${esc(t("lbl_exam_type"))}</label><input name="exam_type" value="${esc(existing ? existing.exam_type : "ЕГЭ")}" /></div>
        </div>
        <div class="form-field"><label>${esc(t("lbl_title"))}</label><input name="title" value="${esc(existing ? existing.title : "")}" required /></div>
        <div class="form-row">
          <div class="form-field"><label>${esc(t("lbl_target_score"))}</label><input name="target_score" type="number" value="${esc(existing ? existing.target_score : 90)}" /></div>
          <div class="form-field"><label>${esc(t("lbl_max_score"))}</label><input name="max_score" type="number" value="${esc(existing ? existing.max_score : 100)}" /></div>
        </div>
        <div class="form-field"><label>${esc(t("lbl_date"))}</label><input name="exam_date" type="date" value="${esc(existing ? existing.exam_date || "" : "")}" /></div>
        ${modalFoot()}
      </form>`,
      async (fd) => {
        const body = {
          subject: fd.get("subject"),
          exam_type: fd.get("exam_type"),
          title: fd.get("title"),
          target_score: Number(fd.get("target_score")) || 0,
          max_score: Number(fd.get("max_score")) || 100,
          exam_date: fd.get("exam_date"),
        };
        if (existing)
          await api(`/api/v1/prep-tracks/${existing.id}`, {
            method: "PUT",
            body,
          });
        else await api("/api/v1/prep-tracks", { method: "POST", body });
        showToast(t("toast_saved"));
      },
    );
  }

  function openTopicEditModal(trackID, topic) {
    openModal(
      t("modal_edit_topic"),
      `<form class="form-stack">
        <div class="form-field"><label>${esc(t("lbl_title"))}</label><input name="title" value="${esc(topic.title)}" required /></div>
        ${modalFoot()}
      </form>`,
      async (fd) => {
        await api(`/api/v1/prep-tracks/${trackID}/topics/${topic.id}`, {
          method: "PUT",
          body: { title: fd.get("title") },
        });
        showToast(t("toast_saved"));
      },
    );
  }

  function openMockModal(trackID, existing) {
    openModal(
      existing ? t("modal_edit_mock") : t("modal_add_mock"),
      `<form class="form-stack">
        <div class="form-row">
          <div class="form-field"><label>${esc(t("lbl_date"))}</label><input name="date" type="date" value="${esc(existing ? existing.date : localTodayISO())}" required /></div>
          <div class="form-field"><label>${esc(t("lbl_scaled_score"))}</label><input name="scaled_score" type="number" value="${esc(existing ? existing.scaled_score : 80)}" required /></div>
        </div>
        <div class="form-row">
          <div class="form-field"><label>${esc(t("lbl_raw_score"))}</label><input name="raw_score" type="number" value="${esc(existing ? existing.raw_score || 0 : 0)}" /></div>
          <div class="form-field"><label>${esc(t("lbl_duration_min"))}</label><input name="duration_min" type="number" value="${esc(existing ? existing.duration_min || 0 : 180)}" /></div>
        </div>
        <div class="form-field"><label>${esc(t("lbl_notes"))}</label><input name="notes" value="${esc(existing ? existing.notes || "" : "")}" /></div>
        ${modalFoot()}
      </form>`,
      async (fd) => {
        const body = {
          date: fd.get("date"),
          scaled_score: Number(fd.get("scaled_score")) || 0,
          raw_score: Number(fd.get("raw_score")) || 0,
          duration_min: Number(fd.get("duration_min")) || 0,
          notes: fd.get("notes"),
        };
        if (existing)
          await api(`/api/v1/prep-tracks/${trackID}/mocks/${existing.id}`, {
            method: "PUT",
            body,
          });
        else
          await api(`/api/v1/prep-tracks/${trackID}/mocks`, {
            method: "POST",
            body,
          });
        showToast(t("toast_saved"));
      },
    );
  }

  function openLessonModal(existing) {
    const daysFull = t("days_full");
    openModal(
      existing ? t("modal_edit_lesson") : t("modal_add_lesson"),
      `<form class="form-stack">
        <div class="form-row">
          <div class="form-field"><label>${esc(t("lbl_day"))}</label><select name="day">${daysFull.map((d, i) => `<option value="${i}"${(existing ? existing.day : 0) === i ? " selected" : ""}>${esc(d)}</option>`).join("")}</select></div>
          <div class="form-field"><label>${esc(t("lbl_start_time"))}</label><input name="start_time" value="${esc(existing ? existing.start_time : "08:30")}" required /></div>
        </div>
        <div class="form-field"><label>${esc(t("lbl_subject"))}</label><input name="subject" list="subj-list" value="${esc(existing ? existing.subject : "")}" required /></div>
        <div class="form-row">
          <div class="form-field"><label>${esc(t("lbl_room"))}</label><input name="room" value="${esc(existing ? existing.room || "" : "")}" /></div>
          <div class="form-field"><label>${esc(t("lbl_parity"))}</label><select name="week_parity">
            <option value="0"${!existing || existing.week_parity === 0 ? " selected" : ""}>${esc(t("parity_all"))}</option>
            <option value="1"${existing && existing.week_parity === 1 ? " selected" : ""}>${esc(t("parity_odd"))}</option>
            <option value="2"${existing && existing.week_parity === 2 ? " selected" : ""}>${esc(t("parity_even"))}</option>
          </select></div>
        </div>
        ${modalFoot()}
      </form>`,
      async (fd) => {
        const body = {
          day: Number(fd.get("day")) || 0,
          start_time: fd.get("start_time"),
          subject: fd.get("subject"),
          room: fd.get("room"),
          week_parity: Number(fd.get("week_parity")) || 0,
        };
        if (existing)
          await api(`/api/v1/schedule/${existing.id}`, { method: "PUT", body });
        else await api("/api/v1/schedule", { method: "POST", body });
        showToast(t("toast_saved"));
      },
    );
  }

  function openOverrideModal() {
    const days =
      (state.viewData && (state.viewData.all_days || state.viewData.days)) ||
      [];
    const dayShort = t("days_short");
    const parityTag = (p) =>
      p === 1 ? " [odd]" : p === 2 ? " [even]" : "";
    const allLessons = [];
    days.forEach((dl, dIdx) =>
      (dl || []).forEach((l) =>
        allLessons.push({ ...l, dayLabel: dayShort[dIdx] }),
      ),
    );

    openModal(
      t("modal_add_override"),
      `<form class="form-stack">
        <div class="form-field"><label>${esc(t("lbl_date"))}</label><input name="date" type="date" value="${esc(localTodayISO())}" required /></div>
        <div class="form-field"><label>${esc(t("lbl_override_lesson"))}</label><select name="lesson_id">
          <option value="0">—</option>
          ${allLessons.map((l) => `<option value="${l.id}">${esc(l.dayLabel)} ${esc(l.start_time)} — ${esc(l.subject)}${esc(parityTag(l.week_parity))}</option>`).join("")}
        </select></div>
        <label class="ctrl-check"><input type="checkbox" name="canceled" /><span>${esc(t("lbl_canceled"))}</span></label>
        <div class="form-row">
          <div class="form-field"><label>${esc(t("lbl_start_time"))}</label><input name="start_time" placeholder="09:25" /></div>
          <div class="form-field"><label>${esc(t("lbl_room"))}</label><input name="room" /></div>
        </div>
        <div class="form-field"><label>${esc(t("lbl_subject"))}</label><input name="subject" list="subj-list" /></div>
        <div class="form-field"><label>${esc(t("lbl_notes"))}</label><input name="notes" /></div>
        ${modalFoot()}
      </form>`,
      async (fd) => {
        await api("/api/v1/schedule/overrides", {
          method: "POST",
          body: {
            date: fd.get("date"),
            lesson_id: Number(fd.get("lesson_id")) || 0,
            canceled: fd.get("canceled") === "on",
            start_time: fd.get("start_time"),
            subject: fd.get("subject"),
            room: fd.get("room"),
            notes: fd.get("notes"),
          },
        });
        showToast(t("toast_saved"));
      },
    );
  }

  function openAttendanceModal(existing) {
    const pCount = (state.summaryData && state.summaryData.period_count) || 4;
    const defP = existing
      ? existing.period
      : state.period > 0
        ? state.period
        : 1;
    openModal(
      existing ? t("modal_edit_att") : t("modal_add_att"),
      `<form class="form-stack">
        <div class="form-field"><label>${esc(t("lbl_subject"))}</label><input name="subject" list="subj-list" value="${esc(existing ? existing.subject : "")}" required /></div>
        <div class="form-row">
          <div class="form-field"><label>${esc(t("col_status"))}</label><select name="kind">
            ${["absent", "excused", "sick", "late"].map((k) => `<option value="${k}"${(existing ? existing.kind : "absent") === k ? " selected" : ""}>${esc(t("att_" + k))}</option>`).join("")}
          </select></div>
          <div class="form-field"><label>${esc(t("lbl_lessons_cnt"))}</label><input name="lessons" type="number" min="1" max="10" value="${esc(existing ? existing.lessons : 1)}" required /></div>
        </div>
        <div class="form-row">
          <div class="form-field"><label>${esc(t("lbl_period"))}</label><select name="period">${Array.from({ length: pCount }, (_, i) => `<option value="${i + 1}"${defP === i + 1 ? " selected" : ""}>P${i + 1}</option>`).join("")}</select></div>
          <div class="form-field"><label>${esc(t("lbl_date"))}</label><input name="date" type="date" value="${esc(existing ? (existing.date || "").slice(0, 10) : localTodayISO())}" /></div>
        </div>
        <div class="form-field"><label>${esc(t("lbl_reason"))}</label><input name="reason" value="${esc(existing ? existing.reason || "" : "")}" /></div>
        ${modalFoot()}
      </form>`,
      async (fd) => {
        const body = {
          subject: fd.get("subject"),
          kind: fd.get("kind"),
          lessons: Number(fd.get("lessons")) || 1,
          period: Number(fd.get("period")) || 1,
          date: fd.get("date"),
          reason: fd.get("reason"),
        };
        if (existing)
          await api(`/api/v1/attendance/${existing.id}`, {
            method: "PUT",
            body,
          });
        else await api("/api/v1/attendance", { method: "POST", body });
        showToast(t("toast_saved"));
      },
    );
  }

  function openFocusModal() {
    openModal(
      t("modal_log_focus"),
      `<form class="form-stack">
        <div class="form-field"><label>${esc(t("lbl_subject"))}</label><input name="subject" list="subj-list" /></div>
        <div class="form-field"><label>${esc(t("lbl_minutes"))}</label><input name="minutes" type="number" min="1" max="600" value="25" required /></div>
        <div class="form-field"><label>${esc(t("lbl_notes"))}</label><input name="notes" /></div>
        ${modalFoot()}
      </form>`,
      async (fd) => {
        await api("/api/v1/focus", {
          method: "POST",
          body: {
            subject: fd.get("subject"),
            minutes: Number(fd.get("minutes")) || 25,
            notes: fd.get("notes"),
          },
        });
        showToast(t("toast_saved"));
      },
    );
  }

  function openCardModal(existing) {
    openModal(
      existing ? t("modal_edit_card") : t("modal_add_card"),
      `<form class="form-stack">
        <div class="form-field"><label>${esc(t("lbl_subject"))}</label><input name="subject" list="subj-list" value="${esc(existing ? existing.subject : "")}" required /></div>
        <div class="form-field"><label>${esc(t("lbl_prompt"))}</label><textarea name="prompt" rows="2" required>${esc(existing ? existing.prompt : "")}</textarea></div>
        <div class="form-field"><label>${esc(t("lbl_answer"))}</label><textarea name="answer" rows="3">${esc(existing ? existing.answer || "" : "")}</textarea></div>
        <div class="form-row">
          <div class="form-field"><label>${esc(t("lbl_deck"))}</label><input name="deck" value="${esc(existing ? existing.deck || "" : "")}" /></div>
          <div class="form-field"><label>${esc(t("lbl_tags"))}</label><input name="tags" value="${esc(existing && existing.tags ? existing.tags.join(", ") : "")}" /></div>
        </div>
        ${modalFoot()}
      </form>`,
      async (fd) => {
        const rawTags = String(fd.get("tags") || "");
        const tags = rawTags
          .split(/[\s,;]+/)
          .map((s) => s.replace(/^#/, "").trim())
          .filter(Boolean);
        const body = {
          subject: fd.get("subject"),
          deck: fd.get("deck") || "",
          tags,
          prompt: fd.get("prompt"),
          answer: fd.get("answer"),
        };
        if (existing)
          await api(`/api/v1/review/${existing.id}`, { method: "PUT", body });
        else await api("/api/v1/review", { method: "POST", body });
        showToast(t("toast_saved"));
      },
    );
  }

  async function loadCramQueue() {
    const cf = state.cramFilter || {};
    const params = {
      subject: cf.subject || "",
      track_id: cf.trackID ? String(cf.trackID) : "",
      hard_only: cf.hardOnly ? "1" : "",
    };
    const res = await api(`/api/v1/review/cram${queryParams(params)}`);
    state.cramQueue = (res && res.cards) || [];
    state.reviewRevealed = false;
  }

  function openImportCardsModal() {
    openModal(
      t("modal_import_cards"),
      `<form class="form-stack">
        <div class="form-field"><label>${esc(t("lbl_subject"))}</label><input name="default_subject" list="subj-list" placeholder="General" /></div>
        <div class="form-field"><label>Format</label>
          <select name="format">
            <option value="tsv">Anki TSV (.tsv)</option>
            <option value="md">Markdown (.md)</option>
          </select>
        </div>
        <div class="form-field"><label>File (.tsv / .md)</label><input type="file" name="file" accept=".tsv,.md,.txt" /></div>
        <div class="form-field"><label>Content</label><textarea name="content" rows="6" placeholder="Front\tBack\ttags\tSubject"></textarea></div>
        ${modalFoot()}
      </form>`,
      async (fd) => {
        let content = String(fd.get("content") || "");
        let filename = "";
        const f = fd.get("file");
        if (f && typeof f === "object" && f.size > 0 && f.text) {
          content = await f.text();
          filename = f.name || "";
        }
        const rep = await api("/api/v1/review/import", {
          method: "POST",
          body: {
            format: fd.get("format") || "",
            filename,
            content,
            default_subject: fd.get("default_subject") || "",
          },
        });
        showToast(
          `+${rep.added} added, ${rep.skipped} skipped, ${rep.errors} errors`,
          rep.errors > 0 && rep.added === 0 ? "err" : "ok",
        );
      },
    );
  }

  function openMockSaveModal(track) {
    const mr = state.mockRun;
    if (!mr) return;
    if (mr.running) {
      mr.baseSec =
        (mr.baseSec || 0) +
        Math.max(0, Math.floor((Date.now() - mr.startedAt) / 1000));
      mr.elapsedSec = mr.baseSec;
      mr.running = false;
    }
    const durMin = mr.elapsedSec > 0 ? Math.max(1, Math.ceil(mr.elapsedSec / 60)) : 0;
    openModal(
      t("modal_mock_save"),
      `<form class="form-stack">
        <div class="form-row">
          <div class="form-field"><label>${esc(t("lbl_raw_score"))}</label><input name="raw_score" type="number" min="0" value="0" /></div>
          <div class="form-field"><label>${esc(t("lbl_scaled_score"))}</label><input name="scaled_score" type="number" min="0" max="${track.max_score}" value="${track.target_score}" required /></div>
        </div>
        <div class="form-field"><label>${esc(t("lbl_duration_min"))}</label><input name="duration_min" type="number" min="0" max="600" value="${durMin}" /></div>
        <div class="form-field"><label>${esc(t("lbl_notes"))}</label><input name="notes" /></div>
        <label class="ctrl-check"><input type="checkbox" name="create_cards" checked /><span>${esc(t("mock_create_cards"))} (${(mr.mistakes || []).length})</span></label>
        <label class="ctrl-check"><input type="checkbox" name="log_focus" checked /><span>${esc(t("mock_log_focus"))}</span></label>
        ${modalFoot()}
      </form>`,
      async (fd) => {
        const res = await api(`/api/v1/exams/tracks/${track.id}/mock-run`, {
          method: "POST",
          body: {
            date: localTodayISO(),
            raw_score: Number(fd.get("raw_score")) || 0,
            scaled_score: Number(fd.get("scaled_score")) || 0,
            duration_min: Number(fd.get("duration_min")) || 0,
            duration_sec: mr.elapsedSec || 0,
            notes: fd.get("notes") || "",
            mistakes: mr.mistakes || [],
            create_cards: fd.get("create_cards") === "on",
            log_focus: fd.get("log_focus") === "on",
          },
        });
        state.mockRun = null;
        showToast(
          `Saved: +${res.created_cards || 0} SM-2 cards, ${res.demoted_topics || 0} demoted`,
          "ok",
        );
      },
    );
  }

  // ── Command Palette (Ctrl+K) ─────────────────────────────────────────────

  function openCmdPalette() {
    $("cmd-backdrop").classList.remove("hidden");
    const inp = $("cmd-input");
    inp.value = "";
    $("cmd-preview").classList.add("hidden");
    $("cmd-results").innerHTML =
      `<div class="empty-state">${esc(t("cmd_empty_hint"))}</div>`;
    inp.focus();
  }

  function closeCmdPalette() {
    $("cmd-backdrop").classList.add("hidden");
  }

  let cmdSeq = 0;
  async function updateCmdPalette(query) {
    const seq = ++cmdSeq;
    const q = query.trim();
    const prevEl = $("cmd-preview");
    const resEl = $("cmd-results");
    if (!q) {
      prevEl.classList.add("hidden");
      resEl.innerHTML = `<div class="empty-state">${esc(t("cmd_empty_hint"))}</div>`;
      return;
    }

    const [quickRes, searchRes] = await Promise.all([
      api(`/api/v1/quickcmd${queryParams()}`, {
        method: "POST",
        body: { input: q, period: state.period, preview: true },
      }).catch(() => null),
      api(`/api/v1/search${queryParams({ q })}`).catch(() => ({ hits: [] })),
    ]);
    if (seq !== cmdSeq) return;

    if (quickRes && quickRes.ok && quickRes.preview) {
      prevEl.className = "cmd-preview";
      prevEl.innerHTML = `<span>⚡ ${esc(quickRes.preview)}</span><button type="button" class="btn btn-xs btn-ok" data-cmd-run>${esc(t("cmd_run"))}</button>`;
    } else if (quickRes && quickRes.hint) {
      prevEl.className = "cmd-preview hint";
      prevEl.innerHTML = `<span>${esc(quickRes.hint)}</span>`;
    } else {
      prevEl.classList.add("hidden");
    }

    const hits = (searchRes && searchRes.hits) || [];
    if (hits.length === 0) {
      resEl.innerHTML = `<div class="empty-state">${esc(t("empty_search"))}</div>`;
    } else {
      resEl.innerHTML = hits
        .slice(0, 14)
        .map(
          (h) => `
        <button type="button" class="cmd-row" data-hit-kind="${esc(h.kind)}" data-hit-subject="${esc(h.subject || "")}">
          <span class="cmd-row-main">
            <span class="badge badge-accent">${esc(h.kind)}</span>
            <span class="cmd-row-title">${esc(h.title)}</span>
          </span>
          <span class="muted" style="font-size:12px">${esc(h.date || h.detail || "")}</span>
        </button>`,
        )
        .join("");
    }
  }

  async function runQuickCmdFromPalette() {
    const q = $("cmd-input").value.trim();
    if (!q) return;
    try {
      const res = await api(`/api/v1/quickcmd${queryParams()}`, {
        method: "POST",
        body: { input: q, period: state.period, preview: false },
      });
      closeCmdPalette();
      showToast(res.message || t("toast_saved"));
      await refreshAll(true);
    } catch (err) {
      showToast(err.message, "err");
    }
  }

  // ── Delegated Event Handling ─────────────────────────────────────────────

  async function handleAction(el) {
    const act = el.dataset.action;
    const id = Number(el.dataset.id || 0);
    const sid = Number(el.dataset.sid || 0);
    const trackID = Number(el.dataset.trackId || 0);
    const tid = Number(el.dataset.tid || 0);
    const mid = Number(el.dataset.mid || 0);

    try {
      switch (act) {
        case "modal-grade":
          openGradeModal(null);
          return;
        case "edit-grade": {
          const g = (state.viewData.grades || []).find((x) => x.id === id);
          if (g) openGradeModal(g);
          return;
        }
        case "del-grade":
          await api(`/api/v1/grades/${id}`, { method: "DELETE" });
          showToast(t("toast_deleted"));
          break;
        case "grade-sm2":
          await api(`/api/v1/grades/${id}/review-card`, {
            method: "POST",
            body: {},
          });
          showToast(t("toast_card_created"));
          break;
        case "modal-remark":
          openRemarkModal();
          return;
        case "toggle-remark":
          await api(`/api/v1/remarks/${id}/toggle`, { method: "POST" });
          break;
        case "del-remark":
          await api(`/api/v1/remarks/${id}`, { method: "DELETE" });
          showToast(t("toast_deleted"));
          break;
        case "remark-sm2":
          await api(`/api/v1/remarks/${id}/review-card`, {
            method: "POST",
            body: {},
          });
          showToast(t("toast_card_created"));
          break;
        case "modal-subject-by-name":
          openSubjectModal(el.dataset.subject);
          return;
        case "freeze-period":
          await api(`/api/v1/periods/${Number(el.dataset.period)}/freeze`, {
            method: "POST",
          });
          showToast(t("toast_frozen"));
          break;
        case "unfreeze-period":
          await api(`/api/v1/periods/${Number(el.dataset.period)}/freeze`, {
            method: "DELETE",
          });
          showToast(t("toast_unfrozen"));
          break;

        case "modal-hw":
          openHWModal(null);
          return;
        case "edit-hw": {
          const h = (state.viewData.homeworks || []).find((x) => x.id === id);
          if (h) openHWModal(h);
          return;
        }
        case "toggle-hw":
          await api(`/api/v1/homeworks/${id}/toggle`, { method: "POST" });
          break;
        case "del-hw":
          await api(`/api/v1/homeworks/${id}`, { method: "DELETE" });
          showToast(t("toast_deleted"));
          break;
        case "hw-tag":
          state.hwTag = el.dataset.tag || "";
          break;
        case "toggle-subtask":
          await api(`/api/v1/homeworks/${id}/subtasks/${sid}/toggle`, {
            method: "POST",
          });
          break;
        case "del-subtask":
          await api(`/api/v1/homeworks/${id}/subtasks/${sid}`, {
            method: "DELETE",
          });
          break;

        case "modal-exam":
          openExamModal(null);
          return;
        case "edit-exam": {
          const ex = (state.viewData.exams || []).find((x) => x.id === id);
          if (ex) openExamModal(ex);
          return;
        }
        case "toggle-exam":
          await api(`/api/v1/exams/${id}/toggle`, { method: "POST" });
          break;
        case "del-exam":
          await api(`/api/v1/exams/${id}`, { method: "DELETE" });
          showToast(t("toast_deleted"));
          break;

        case "modal-track":
          openTrackModal(null);
          return;
        case "edit-track": {
          const tr = (state.viewData.prep_tracks || []).find(
            (x) => x.id === id,
          );
          if (tr) openTrackModal(tr);
          return;
        }
        case "del-track":
          await api(`/api/v1/prep-tracks/${id}`, { method: "DELETE" });
          showToast(t("toast_deleted"));
          break;
        case "cycle-topic":
          await api(`/api/v1/prep-tracks/${trackID}/topics/${tid}/cycle`, {
            method: "POST",
          });
          break;
        case "edit-topic": {
          const tr = (state.viewData.prep_tracks || []).find(
            (x) => x.id === trackID,
          );
          const tp = tr && (tr.topics || []).find((x) => x.id === tid);
          if (tp) openTopicEditModal(trackID, tp);
          return;
        }
        case "del-topic":
          await api(`/api/v1/prep-tracks/${trackID}/topics/${tid}`, {
            method: "DELETE",
          });
          break;
        case "modal-mock":
          openMockModal(trackID, null);
          return;
        case "edit-mock": {
          const tr = (state.viewData.prep_tracks || []).find(
            (x) => x.id === trackID,
          );
          const mk = tr && (tr.mocks || []).find((x) => x.id === mid);
          if (mk) openMockModal(trackID, mk);
          return;
        }
        case "del-mock":
          await api(`/api/v1/prep-tracks/${trackID}/mocks/${mid}`, {
            method: "DELETE",
          });
          break;
        case "mock-sm2":
          await api(`/api/v1/prep-tracks/${trackID}/mocks/${mid}/review-card`, {
            method: "POST",
            body: {},
          });
          showToast(t("toast_card_created"));
          break;

        case "stats-tab":
          state.statsSubTab = el.dataset.tab;
          if (state.statsSubTab === "whatif") await refreshCalc();
          if (state.statsSubTab === "gpa") await refreshGPA();
          renderView();
          return;
        case "open-whatif":
          state.view = "stats";
          state.statsSubTab = "whatif";
          state.calc.subject = el.dataset.subject || "";
          state.calc.simulated = [];
          await refreshAll(true);
          return;
        case "calc-add":
          state.calc.simulated.push({
            value_100: Number(el.dataset.val),
            weight: Number(state.calc.weight) || 1,
            category: state.calc.category || "",
          });
          await refreshCalc();
          renderView();
          return;
        case "calc-remove":
          state.calc.simulated.splice(Number(el.dataset.idx), 1);
          await refreshCalc();
          renderView();
          return;
        case "calc-clear":
          state.calc.simulated = [];
          await refreshCalc();
          renderView();
          return;
        case "gpa-refresh":
          await refreshGPA();
          renderView();
          return;
        case "cmp-mode":
          state.cmpMode = el.dataset.mode;
          state.cmpA = "";
          state.cmpB = "";
          break;

        case "sched-parity":
          state.schedParity = Number(el.dataset.parity) || 0;
          break;
        case "modal-lesson":
          openLessonModal(null);
          return;
        case "edit-lesson": {
          const allL = (state.viewData.days || []).flat();
          const l = allL.find((x) => x.id === id);
          if (l) openLessonModal(l);
          return;
        }
        case "toggle-grade-draft": {
          await api(`/api/v1/grades/bulk${queryParams()}`, {
            method: "POST",
            body: { action: "toggle_draft", grade_ids: [id] },
          });
          break;
        }
        case "bulk-clear":
          state.selGrades.clear();
          renderView();
          return;
        case "bulk-grades": {
          const bulkAct = el.dataset.bulk;
          const ids = Array.from(state.selGrades);
          if (ids.length === 0) return;
          const body = { action: bulkAct, grade_ids: ids };
          if (bulkAct === "move_period") {
            body.target_period = Number(el.dataset.period) || 1;
          }
          const res = await api(`/api/v1/grades/bulk${queryParams()}`, {
            method: "POST",
            body,
          });
          state.selGrades.clear();
          showToast(
            getLang() === "ru"
              ? `Обновлено: ${res.affected || 0}`
              : `Updated ${res.affected || 0} grades`,
          );
          break;
        }
        case "clear-done-hw": {
          const res = await api(`/api/v1/homeworks/done${queryParams()}`, {
            method: "DELETE",
          });
          showToast(
            getLang() === "ru"
              ? `Удалено: ${res.removed || 0}`
              : `Cleared ${res.removed || 0} completed`,
          );
          break;
        }
        case "del-lesson":
          await api(`/api/v1/schedule/${id}`, { method: "DELETE" });
          showToast(t("toast_deleted"));
          break;
        case "modal-override":
          openOverrideModal();
          return;
        case "del-override":
          await api(`/api/v1/schedule/overrides/${id}`, { method: "DELETE" });
          showToast(t("toast_deleted"));
          break;

        case "modal-att":
          openAttendanceModal(null);
          return;
        case "edit-att": {
          const a = (state.viewData.records || []).find((x) => x.id === id);
          if (a) openAttendanceModal(a);
          return;
        }
        case "cycle-att":
          await api(`/api/v1/attendance/${id}/cycle`, { method: "POST" });
          break;
        case "del-att":
          await api(`/api/v1/attendance/${id}`, { method: "DELETE" });
          showToast(t("toast_deleted"));
          break;

        case "modal-focus":
          openFocusModal();
          return;
        case "del-focus":
          await api(`/api/v1/focus/${id}`, { method: "DELETE" });
          showToast(t("toast_deleted"));
          break;
        case "pomo": {
          const pAct = el.dataset.pomo;
          if (
            "Notification" in window &&
            Notification.permission === "default"
          ) {
            Notification.requestPermission().catch(() => {});
          }
          const body = { action: pAct };
          if (pAct === "start") {
            body.subject = state.pomoSubject;
            body.preset_idx = state.pomoPresetIdx;
          }
          const res = await api("/api/v1/focus/timer", {
            method: "POST",
            body,
          });
          if (pAct === "finish" && res.logged) {
            showToast(t("pomo_finished", { m: res.logged_minutes }));
          }
          syncTimerFromServer(res.active_timer, res.server_now);
          break;
        }
        case "focus-target":
          await api("/api/v1/focus/timer", {
            method: "POST",
            body: {
              action: "start",
              preset_idx: state.pomoPresetIdx,
              subject: el.dataset.subject || "",
              target_kind: el.dataset.kind || "",
              target_id: Number(el.dataset.id) || 0,
              target_title: el.dataset.title || "",
            },
          });
          state.view = "focus";
          break;

        case "modal-card":
          openCardModal(null);
          return;
        case "edit-card": {
          const c = (state.viewData.all || []).find((x) => x.id === id);
          if (c) openCardModal(c);
          return;
        }
        case "del-card":
          await api(`/api/v1/review/${id}`, { method: "DELETE" });
          showToast(t("toast_deleted"));
          break;
        case "review-mode":
          state.reviewMode = el.dataset.mode;
          state.reviewCardID = 0;
          state.reviewRevealed = false;
          if (state.reviewMode === "cram") await loadCramQueue();
          renderView();
          return;
        case "cram-again":
          if (state.cramQueue.length > 0) {
            const first = state.cramQueue.shift();
            state.cramQueue.push(first);
            state.reviewRevealed = false;
          }
          renderView();
          return;
        case "cram-got-it":
          if (state.cramQueue.length > 0) {
            state.cramQueue.shift();
            state.reviewRevealed = false;
          }
          renderView();
          return;
        case "modal-import-cards":
          openImportCardsModal();
          return;
        case "review-export": {
          const fmt = el.dataset.format || "tsv";
          const res = await fetch(
            `/api/v1/review/export${queryParams({ format: fmt })}`,
            { credentials: "same-origin" },
          );
          if (!res.ok) throw new Error(`Export failed (${res.status})`);
          const blob = await res.blob();
          const a = document.createElement("a");
          a.href = URL.createObjectURL(blob);
          a.download = `ediary_cards_${localTodayISO()}.${fmt}`;
          a.click();
          setTimeout(() => URL.revokeObjectURL(a.href), 1500);
          return;
        }
        case "mock-timer-start":
          state.mockRun = {
            trackID: Number(el.dataset.trackId),
            running: true,
            baseSec: 0,
            elapsedSec: 0,
            startedAt: Date.now(),
            mistakes: [],
          };
          renderView();
          return;
        case "mock-timer-toggle":
          if (state.mockRun) {
            if (state.mockRun.running) {
              state.mockRun.baseSec =
                (state.mockRun.baseSec || 0) +
                Math.max(
                  0,
                  Math.floor((Date.now() - state.mockRun.startedAt) / 1000),
                );
              state.mockRun.elapsedSec = state.mockRun.baseSec;
              state.mockRun.running = false;
            } else {
              state.mockRun.startedAt = Date.now();
              state.mockRun.running = true;
            }
            renderView();
          }
          return;
        case "mock-timer-cancel":
          state.mockRun = null;
          renderView();
          return;
        case "mock-timer-finish":
          if (state.mockRun) {
            const tr = ((state.viewData && state.viewData.prep_tracks) || []).find(
              (x) => x.id === state.mockRun.trackID,
            );
            if (tr) openMockSaveModal(tr);
          }
          return;
        case "mock-mistake-del":
          if (state.mockRun && state.mockRun.mistakes) {
            state.mockRun.mistakes.splice(Number(el.dataset.idx), 1);
            renderView();
          }
          return;
        case "review-select":
          state.reviewMode = "all";
          state.reviewCardID = id;
          state.reviewRevealed = false;
          renderView();
          return;
        case "review-reveal":
          state.reviewRevealed = true;
          renderView();
          return;
        case "review-rate":
          await api(`/api/v1/review/${id}/rate`, {
            method: "POST",
            body: { rating: Number(el.dataset.rating) },
          });
          state.reviewCardID = 0;
          state.reviewRevealed = false;
          break;
        case "review-algo": {
          const next = el.dataset.next === "fsrs6" ? "fsrs6" : "sm2";
          await api("/api/v1/settings", {
            method: "PATCH",
            body: { review_algorithm: next },
          });
          showToast(
            next === "fsrs6" ? "Switched to FSRS-6" : "Switched to SM-2",
            "ok",
          );
          break;
        }
        case "planner-mode": {
          state.plannerMode = el.dataset.mode === "timeline" ? "timeline" : "week";
          try {
            const rd = await api("/api/v1/reading");
            state.readingItems = rd.items || [];
          } catch (_) {}
          renderView();
          bindTimelineDrag();
          return;
        }
        case "reading-prog": {
          const delta = Number(el.dataset.delta) || 1;
          await api(`/api/v1/reading/${id}/progress`, {
            method: "POST",
            body: { delta },
          });
          const rd = await api("/api/v1/reading");
          state.readingItems = rd.items || [];
          break;
        }
        case "reading-add": {
          const title = window.prompt(getLang() === "ru" ? "Название книги/курса:" : "Book / course title:");
          if (!title) return;
          const total = Number(window.prompt(getLang() === "ru" ? "Всего страниц/уроков:" : "Total units:", "100")) || 100;
          const subject = window.prompt(getLang() === "ru" ? "Предмет (опционально):" : "Subject (optional):", "") || "";
          const due_date = window.prompt(getLang() === "ru" ? "Дедлайн YYYY-MM-DD (опционально):" : "Due date YYYY-MM-DD (optional):", "") || "";
          await api("/api/v1/reading", {
            method: "POST",
            body: { title, total_units: total, subject, due_date },
          });
          const rd = await api("/api/v1/reading");
          state.readingItems = rd.items || [];
          break;
        }
        case "cal-rotate": {
          const res = await api("/api/v1/calendar/rotate-token", { method: "POST" });
          const feedURL = `${location.origin}${res.feed_path}`;
          if (navigator.clipboard && navigator.clipboard.writeText) {
            await navigator.clipboard.writeText(feedURL);
          }
          showToast(getLang() === "ru" ? "ICS-ссылка скопирована" : "ICS feed URL copied", "ok");
          return;
        }
        case "tb-pin": {
          const blk = el.closest(".timeline-block");
          const tl = el.closest("#day-timeline");
          if (!blk || !tl) return;
          await api("/api/v1/plan/timeboxes", {
            method: "POST",
            body: {
              date: tl.dataset.date,
              start_min: Number(blk.dataset.start) || 540,
              duration_min: Number(blk.dataset.dur) || 30,
              kind: blk.dataset.kind || "hw",
              ref_id: Number(blk.dataset.ref) || 0,
              subject: blk.dataset.subject || "",
              title: blk.dataset.title || "",
            },
          });
          break;
        }
        case "tb-unpin":
          await api(`/api/v1/plan/timeboxes/${id}`, { method: "DELETE" });
          break;
        case "tb-shift": {
          const blk = el.closest(".timeline-block");
          const tl = el.closest("#day-timeline");
          if (!blk || !tl) return;
          const nextStart = Math.max(480, Math.min(1380, (Number(blk.dataset.start) || 540) + (Number(el.dataset.delta) || 0)));
          const pid = Number(blk.dataset.pinnedId) || 0;
          if (pid > 0) {
            await api(`/api/v1/plan/timeboxes/${pid}`, {
              method: "PATCH",
              body: { start_min: nextStart },
            });
          } else {
            await api("/api/v1/plan/timeboxes", {
              method: "POST",
              body: {
                date: tl.dataset.date,
                start_min: nextStart,
                duration_min: Number(blk.dataset.dur) || 30,
                kind: blk.dataset.kind || "hw",
                ref_id: Number(blk.dataset.ref) || 0,
                subject: blk.dataset.subject || "",
                title: blk.dataset.title || "",
              },
            });
          }
          break;
        }
        case "plan-budget":
          state.planBudget = Number(el.dataset.val) || 0;
          localStorage.setItem("ediary_plan_budget", String(state.planBudget));
          break;
        case "plan-rest":
          state.planRespectRest = !state.planRespectRest;
          localStorage.setItem(
            "ediary_plan_rest",
            state.planRespectRest ? "1" : "0",
          );
          break;
        case "plan-copy": {
          const md = (state.viewData && state.viewData.markdown) || "";
          if (md && navigator.clipboard && navigator.clipboard.writeText) {
            await navigator.clipboard.writeText(md);
            showToast(
              getLang() === "ru"
                ? "План скопирован в Markdown"
                : "Study plan copied as Markdown",
              "ok",
            );
          }
          return;
        }
        case "plan-start": {
          const blk = JSON.parse(el.dataset.block || "{}");
          const res = await api("/api/v1/plan/start", {
            method: "POST",
            body: blk,
          });
          syncTimerFromServer(res.active_timer, res.server_now);
          state.view = "focus";
          showToast(
            getLang() === "ru"
              ? `Фокус запущен: ${blk.subject || ""}`
              : `Focus started: ${blk.subject || ""}`,
            "ok",
          );
          break;
        }
        case "plan-done-hw":
          await api(`/api/v1/homeworks/${id}/toggle`, { method: "POST" });
          break;
        case "open-weekly-wizard":
          await openWeeklyWizard(0);
          return;
        case "open-wrapped":
          await openWrappedModal(state.period || 0);
          return;
        case "planner-forecast": {
          state.forecastDays = Number(el.dataset.days) === 60 ? 60 : 30;
          state.forecastData = await api(`/api/v1/forecast?days=${state.forecastDays}`);
          renderView();
          return;
        }
        case "open-batch-cmd":
          openBatchQuickCmdModal();
          return;
      }
      await refreshAll(true);
    } catch (err) {
      if (err.message !== "Unauthorized") showToast(err.message, "err");
    }
  }

  function bindTimelineDrag() {
    const tl = document.getElementById("day-timeline");
    if (!tl || state.readOnly) return;
    tl.querySelectorAll(".timeline-block").forEach((blk) => {
      blk.addEventListener("pointerdown", (ev) => {
        if (ev.target.closest("button")) return;
        const isResize = !!ev.target.closest(".timeline-resize-handle");
        const startY = ev.clientY;
        const origStart = Number(blk.dataset.start) || 540;
        const origDur = Number(blk.dataset.dur) || 30;
        blk.setPointerCapture(ev.pointerId);
        let curStart = origStart;
        let curDur = origDur;
        const onMove = (mv) => {
          const deltaMin = Math.round(((mv.clientY - startY) / 44) * 60 / 15) * 15;
          if (isResize) {
            curDur = Math.max(15, Math.min(360, origDur + deltaMin));
            blk.style.height = `${Math.max(24, (curDur / 60) * 44)}px`;
          } else {
            curStart = Math.max(480, Math.min(1380, origStart + deltaMin));
            blk.style.top = `${Math.max(0, ((curStart - 480) / 60) * 44)}px`;
          }
        };
        const onUp = async () => {
          blk.removeEventListener("pointermove", onMove);
          blk.removeEventListener("pointerup", onUp);
          if (curStart === origStart && curDur === origDur) return;
          const pid = Number(blk.dataset.pinnedId) || 0;
          try {
            if (pid > 0) {
              await api(`/api/v1/plan/timeboxes/${pid}`, {
                method: "PATCH",
                body: { start_min: curStart, duration_min: curDur },
              });
            } else {
              await api("/api/v1/plan/timeboxes", {
                method: "POST",
                body: {
                  date: tl.dataset.date,
                  start_min: curStart,
                  duration_min: curDur,
                  kind: blk.dataset.kind || "hw",
                  ref_id: Number(blk.dataset.ref) || 0,
                  subject: blk.dataset.subject || "",
                  title: blk.dataset.title || "",
                },
              });
            }
            await refreshAll(true);
          } catch (err) {
            showToast(err.message, "err");
          }
        };
        blk.addEventListener("pointermove", onMove);
        blk.addEventListener("pointerup", onUp);
      });
    });
  }

  function wireEvents() {
    // Auth form
    $("auth-form").addEventListener("submit", async (e) => {
      e.preventDefault();
      const errEl = $("auth-error");
      errEl.classList.add("hidden");
      try {
        await loginWithToken($("tok-input").value);
        $("tok-input").value = "";
        showAppShell();
        connectSSE();
        await refreshAll();
      } catch (err) {
        errEl.textContent = err.message;
        errEl.classList.remove("hidden");
      }
    });

    // Logout
    $("btn-logout").addEventListener("click", async () => {
      await fetch("/api/v1/logout", {
        method: "POST",
        credentials: "same-origin",
      }).catch(() => {});
      showAuthScreen();
    });

    // Sidebar nav & mobile menu
    const closeMobileNav = () => {
      $("sidebar").classList.remove("open");
      $("sidebar-backdrop").classList.add("hidden");
    };
    $("menu-toggle").addEventListener("click", () => {
      $("sidebar").classList.add("open");
      $("sidebar-backdrop").classList.remove("hidden");
    });
    $("sidebar-close").addEventListener("click", closeMobileNav);
    $("sidebar-backdrop").addEventListener("click", closeMobileNav);

    $("main-nav").addEventListener("click", (e) => {
      const btn = e.target.closest(".nav-item[data-view]");
      if (!btn) return;
      state.view = btn.dataset.view;
      state.search = "";
      state.selGrades.clear();
      closeMobileNav();
      refreshAll();
    });

    // Export buttons (fetch + blob download so 401 cleanly shows auth screen)
    document.querySelectorAll("[data-export]").forEach((btn) => {
      btn.addEventListener("click", async () => {
        const fmt = btn.dataset.export;
        const url = `/api/v1/export${queryParams({ format: fmt })}`;
        try {
          const resp = await fetch(url, { credentials: "same-origin" });
          if (resp.status === 401) {
            showAuthScreen();
            return;
          }
          if (!resp.ok) {
            const err = await resp.json().catch(() => ({}));
            throw new Error(err.error || `HTTP ${resp.status}`);
          }
          const blob = await resp.blob();
          const disp = resp.headers.get("Content-Disposition") || "";
          const m = disp.match(/filename="?([^";]+)"?/i);
          const filename = m ? m[1] : `ediary-export.${fmt}`;
          const objURL = URL.createObjectURL(blob);
          const a = document.createElement("a");
          a.href = objURL;
          a.download = filename;
          document.body.appendChild(a);
          a.click();
          a.remove();
          setTimeout(() => URL.revokeObjectURL(objURL), 1000);
        } catch (err) {
          showToast(err.message, "err");
        }
      });
    });

    // Undo & History buttons
    const triggerUndo = async (targetID = 0) => {
      try {
        const body = targetID ? { target_id: targetID } : {};
        const res = await api("/api/v1/undo", { method: "POST", body });
        const lbl =
          (res.meta && res.meta.label) ||
          (getLang() === "ru" ? "действие" : "change");
        showToast(
          getLang() === "ru" ? `↶ Отменено: ${lbl}` : `↶ Undone: ${lbl}`,
        );
        await refreshAll(true);
      } catch (err) {
        showToast(err.message, "err");
      }
    };
    const settBtn = $("btn-settings");
    if (settBtn) {
      settBtn.addEventListener("click", () => {
        const sd = state.summaryData || {};
        const ru = getLang() === "ru";
        const curScale = sd.grading_scale || "5";
        const curMode = sd.period_mode || "quarters";
        const curLang = sd.language || getLang();
        const dailyG = sd.daily_goal_min || 0;
        const weeklyG = sd.weekly_goal_min || 0;
        openModal(
          ru ? "Настройки" : "Settings",
          `<form class="form-stack">
            <div class="form-row">
              <div class="form-field"><label>${esc(ru ? "Язык" : "Language")}</label>
                <select name="language">
                  <option value="en"${curLang === "en" ? " selected" : ""}>English</option>
                  <option value="ru"${curLang === "ru" ? " selected" : ""}>Русский</option>
                </select>
              </div>
              <div class="form-field"><label>${esc(ru ? "Шкала оценок" : "Grading scale")}</label>
                <select name="grading_scale">
                  ${["5", "10", "12", "100", "gpa4"].map((sc) => `<option value="${sc}"${curScale === sc ? " selected" : ""}>${sc}</option>`).join("")}
                </select>
              </div>
            </div>
            <div class="form-field"><label>${esc(ru ? "Режим периодов" : "Period mode")}</label>
              <select name="period_mode">
                <option value="quarters"${curMode === "quarters" ? " selected" : ""}>${esc(ru ? "Четверти (4)" : "Quarters (4)")}</option>
                <option value="trimesters"${curMode === "trimesters" ? " selected" : ""}>${esc(ru ? "Триместры (3)" : "Trimesters (3)")}</option>
                <option value="semesters"${curMode === "semesters" ? " selected" : ""}>${esc(ru ? "Семестры (2)" : "Semesters (2)")}</option>
              </select>
            </div>
            <div class="form-row">
              <div class="form-field"><label>${esc(ru ? "Цель дня (мин)" : "Daily focus goal (min)")}</label><input name="focus_goal_daily_min" type="number" min="0" max="1440" value="${dailyG}" /></div>
              <div class="form-field"><label>${esc(ru ? "Цель недели (мин)" : "Weekly focus goal (min)")}</label><input name="focus_goal_weekly_min" type="number" min="0" max="10080" value="${weeklyG}" /></div>
            </div>
            ${modalFoot()}
          </form>`,
          async (fd) => {
            const nextLang = String(fd.get("language") || curLang);
            await api("/api/v1/settings", {
              method: "PATCH",
              body: {
                language: nextLang,
                grading_scale: String(fd.get("grading_scale") || curScale),
                period_mode: String(fd.get("period_mode") || curMode),
                focus_goal_daily_min: Number(fd.get("focus_goal_daily_min")) || 0,
                focus_goal_weekly_min: Number(fd.get("focus_goal_weekly_min")) || 0,
              },
            });
            setLang(nextLang);
            applyStaticI18n();
            showToast(t("toast_saved"));
          },
        );
      });
    }
    const undoBtn = $("btn-undo");
    if (undoBtn) undoBtn.addEventListener("click", () => triggerUndo(0));
    const histBtn = $("btn-history");
    if (histBtn) {
      histBtn.addEventListener("click", async () => {
        try {
          const data = await api("/api/v1/history?limit=25");
          const entries = data.entries || [];
          const title =
            getLang() === "ru" ? "История изменений (Undo)" : "Undo History";
          const html =
            entries.length === 0
              ? `<div class="empty-state">${esc(getLang() === "ru" ? "История пуста" : "History is empty")}</div>`
              : `<div class="queue-list">${entries
                  .map(
                    (en) => `<div class="queue-item">
                    <div class="queue-main">
                      <div class="queue-title"><span class="badge badge-accent">${esc(en.origin || "tui")}</span> ${esc(en.label || "change")}</div>
                      <div class="queue-meta">${esc((en.created_at || "").slice(0, 19).replace("T", " "))}</div>
                    </div>
                    <button type="button" class="btn btn-xs btn-ghost" data-undo-id="${en.id}">↶ ${esc(getLang() === "ru" ? "Откатить" : "Restore")}</button>
                  </div>`,
                  )
                  .join("")}</div>`;
          openModal(title, html, null);
          $("modal-body")
            .querySelectorAll("[data-undo-id]")
            .forEach((b) => {
              b.addEventListener("click", async () => {
                const tid = Number(b.dataset.undoId) || 0;
                closeModal();
                await triggerUndo(tid);
              });
            });
        } catch (err) {
          showToast(err.message, "err");
        }
      });
    }

    // Theme selector & Language toggle
    const themeSel = $("theme-select");
    if (themeSel) {
      themeSel.addEventListener("change", (e) => {
        applyTheme(e.target.value);
      });
    }

    $("lang-toggle").addEventListener("click", async () => {
      const next = getLang() === "en" ? "ru" : "en";
      try {
        await api("/api/v1/settings", {
          method: "PATCH",
          body: { language: next },
        });
        setLang(next);
        applyStaticI18n();
        showToast(t("toast_lang"));
        await refreshAll(true);
      } catch (err) {
        showToast(err.message, "err");
      }
    });

    // Year, Period, Drafts
    $("year-select").addEventListener("change", (e) => {
      state.year = e.target.value;
      state.period = 0; // Reset period cleanly when switching years with different period counts.
      state.selGrades.clear();
      state.calc.subject = "";
      state.calc.simulated = [];
      state.calc.category = "";
      state.cmpA = "";
      state.cmpB = "";
      state.hwTag = "";
      refreshAll();
    });

    $("archive-back-btn").addEventListener("click", () => {
      state.year = state.operationalYear;
      state.period = 0;
      refreshAll();
    });

    $("period-select").addEventListener("change", (e) => {
      state.period = Number(e.target.value) || 0;
      state.selGrades.clear();
      refreshAll();
    });

    $("drafts-toggle").addEventListener("change", (e) => {
      state.drafts = e.target.checked;
      state.selGrades.clear();
      refreshAll();
    });

    // Modal close
    $("modal-close").addEventListener("click", closeModal);
    $("modal-backdrop").addEventListener("click", (e) => {
      if (
        e.target === $("modal-backdrop") ||
        e.target.closest("[data-modal-cancel]")
      )
        closeModal();
    });

    // Command Palette (Ctrl+K / Cmd+K)
    $("cmd-trigger").addEventListener("click", openCmdPalette);
    $("cmd-close").addEventListener("click", closeCmdPalette);
    $("cmd-backdrop").addEventListener("click", (e) => {
      if (e.target === $("cmd-backdrop")) closeCmdPalette();
    });
    $("cmd-input").addEventListener("input", (e) => {
      clearTimeout(state.cmdTimer);
      state.cmdTimer = setTimeout(() => updateCmdPalette(e.target.value), 160);
    });
    $("cmd-input").addEventListener("keydown", (e) => {
      if (
        e.key === "Enter" &&
        !$("cmd-preview").classList.contains("hidden") &&
        !$("cmd-preview").classList.contains("hint")
      ) {
        e.preventDefault();
        runQuickCmdFromPalette();
      } else if (e.key === "Escape") {
        closeCmdPalette();
      }
    });
    $("cmd-preview").addEventListener("click", (e) => {
      if (e.target.closest("[data-cmd-run]")) runQuickCmdFromPalette();
    });
    $("cmd-results").addEventListener("click", (e) => {
      const row = e.target.closest(".cmd-row");
      if (!row) return;
      const map = {
        grade: "grades",
        remark: "grades",
        attendance: "attendance",
        hw: "homework",
        exam: "exams",
        prep: "exams",
        lesson: "schedule",
        holiday: "schedule",
        session: "focus",
        review: "review",
        subject: "stats",
      };
      state.view = map[row.dataset.hitKind] || "overview";
      state.search = row.dataset.hitSubject || "";
      closeCmdPalette();
      refreshAll();
    });

    let pendingG = false;
    let pendingGTimer = null;
    const goMap = {
      d: "overview",
      g: "grades",
      h: "homework",
      e: "exams",
      s: "schedule",
      p: "planner",
      t: "stats",
      f: "focus",
      r: "review",
      a: "attendance",
    };
    document.addEventListener("keydown", (e) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        if ($("cmd-backdrop").classList.contains("hidden")) openCmdPalette();
        else closeCmdPalette();
        return;
      }
      if (e.key === "Escape") {
        if (!$("cmd-backdrop").classList.contains("hidden")) closeCmdPalette();
        else if (!$("modal-backdrop").classList.contains("hidden"))
          closeModal();
        pendingG = false;
        return;
      }
      const tag = (e.target && e.target.tagName) || "";
      if (
        tag === "INPUT" ||
        tag === "TEXTAREA" ||
        tag === "SELECT" ||
        (e.target && e.target.isContentEditable) ||
        e.metaKey ||
        e.ctrlKey ||
        e.altKey ||
        !$("cmd-backdrop").classList.contains("hidden") ||
        !$("modal-backdrop").classList.contains("hidden")
      ) {
        return;
      }
      const k = e.key.toLowerCase();
      if (pendingG) {
        pendingG = false;
        clearTimeout(pendingGTimer);
        if (k === "w") {
          e.preventDefault();
          openWeeklyWizard(0);
          return;
        }
        if (goMap[k]) {
          e.preventDefault();
          state.view = goMap[k];
          state.search = "";
          state.selGrades.clear();
          refreshAll();
        }
        return;
      }
      if (k === "g") {
        pendingG = true;
        clearTimeout(pendingGTimer);
        pendingGTimer = setTimeout(() => {
          pendingG = false;
        }, 900);
      } else if (k === "u") {
        const ub = $("btn-undo");
        if (ub) ub.click();
      } else if (e.key === "?") {
        const ru = getLang() === "ru";
        openModal(
          ru ? "Горячие клавиши" : "Keyboard Shortcuts",
          `<div class="queue-list">
            <div class="queue-item"><div class="queue-title"><kbd>⌘K / Ctrl+K</kbd></div><div class="muted">${esc(ru ? "Поиск / Быстрое добавление" : "Search / Quick-add")}</div></div>
            <div class="queue-item"><div class="queue-title"><kbd>u</kbd></div><div class="muted">${esc(ru ? "Отменить последнее изменение" : "Undo last change")}</div></div>
            <div class="queue-item"><div class="queue-title"><kbd>g d / g g / g h / g e</kbd></div><div class="muted">${esc(ru ? "Обзор / Оценки / ДЗ / Экзамены" : "Overview / Grades / HW / Exams")}</div></div>
            <div class="queue-item"><div class="queue-title"><kbd>g s / g t / g f / g r / g a / g p</kbd></div><div class="muted">${esc(ru ? "Расписание / Статистика / Фокус / Повторение / Пропуски / План" : "Schedule / Stats / Focus / Review / Attendance / Planner")}</div></div>
          </div>`,
          null,
        );
      }
    });

    // Delegated clicks/changes/submits inside #view-root
    const root = $("view-root");
    root.addEventListener("click", (e) => {
      const navBtn = e.target.closest("[data-nav]");
      if (navBtn) {
        state.view = navBtn.dataset.nav;
        state.selGrades.clear();
        refreshAll();
        return;
      }
      const actEl = e.target.closest("[data-action]");
      if (actEl) handleAction(actEl);
    });

    root.addEventListener("input", (e) => {
      if (e.target.id === "view-search") {
        state.search = e.target.value;
        clearTimeout(state.searchTimer);
        state.searchTimer = setTimeout(() => refreshAll(true), 200);
      }
    });

    root.addEventListener("change", async (e) => {
      const tEl = e.target;
      if (tEl.id === "grade-sel-all") {
        const grades = (state.viewData && state.viewData.grades) || [];
        const frozenSet = new Set(
          (state.viewData && state.viewData.frozen_periods) || [],
        );
        state.selGrades.clear();
        if (tEl.checked) {
          grades.forEach((g) => {
            if (!frozenSet.has(g.period)) state.selGrades.add(g.id);
          });
        }
        renderView();
        return;
      }
      if (tEl.classList.contains("grade-sel")) {
        const id = Number(tEl.dataset.id);
        if (tEl.checked) state.selGrades.add(id);
        else state.selGrades.delete(id);
        renderView();
        return;
      }
      if (tEl.id === "hw-active-only") {
        state.hwActiveOnly = tEl.checked;
        refreshAll(true);
      } else if (tEl.id === "exams-upcoming-only") {
        state.examsUpcomingOnly = tEl.checked;
        refreshAll(true);
      } else if (tEl.id === "cram-subj") {
        state.cramFilter.subject = tEl.value;
        await loadCramQueue();
        renderView();
      } else if (tEl.id === "cram-track") {
        state.cramFilter.trackID = Number(tEl.value) || 0;
        await loadCramQueue();
        renderView();
      } else if (tEl.id === "cram-hard") {
        state.cramFilter.hardOnly = tEl.checked;
        await loadCramQueue();
        renderView();
      } else if (tEl.id === "calc-subject") {
        state.calc.subject = tEl.value;
        state.calc.simulated = [];
        state.calc.category = "";
        await refreshCalc();
        renderView();
      } else if (tEl.id === "calc-weight") {
        state.calc.weight = Number(tEl.value) || 1;
        await refreshCalc();
        renderView();
      } else if (tEl.id === "calc-category") {
        state.calc.category = tEl.value;
      } else if (tEl.id === "gpa-target-input") {
        state.gpa.target = tEl.value;
        await refreshGPA();
        renderView();
      } else if (tEl.id === "gpa-weight-select") {
        state.gpa.weight = Number(tEl.value) || 1;
        await refreshGPA();
        renderView();
      } else if (tEl.id === "gpa-credits-toggle") {
        state.gpa.useCredits = tEl.checked;
        await refreshGPA();
        renderView();
      } else if (tEl.id === "cmp-p-a" || tEl.id === "cmp-p-b") {
        state.cmpA = ($("cmp-p-a") || {}).value || "";
        state.cmpB = ($("cmp-p-b") || {}).value || "";
        refreshAll(true);
      } else if (tEl.id === "cmp-y-a" || tEl.id === "cmp-y-b") {
        state.cmpA = ($("cmp-y-a") || {}).value || "";
        state.cmpB = ($("cmp-y-b") || {}).value || "";
        refreshAll(true);
      } else if (tEl.id === "pomo-subject") {
        state.pomoSubject = tEl.value;
      } else if (tEl.id === "pomo-preset") {
        state.pomoPresetIdx = Number(tEl.value) || 0;
        if (!state.timer) {
          const presets = (state.viewData && state.viewData.presets) || [
            { work: 25, break: 5 },
          ];
          state.timerRemainingSec =
            (presets[state.pomoPresetIdx]?.work || 25) * 60;
          renderView();
        }
      }
    });

    root.addEventListener("submit", async (e) => {
      if (e.target.classList.contains("subtask-add-form")) {
        e.preventDefault();
        const hwID = Number(e.target.dataset.hwId);
        const inp = e.target.querySelector("input[name=title]");
        const dueInp = e.target.querySelector("input[name=due_date]");
        const estInp = e.target.querySelector("input[name=est_minutes]");
        const title = inp.value.trim();
        if (!title) return;
        const body = { title };
        if (dueInp && dueInp.value) body.due_date = dueInp.value;
        if (estInp && Number(estInp.value) > 0) body.est_minutes = Number(estInp.value);
        try {
          await api(`/api/v1/homeworks/${hwID}/subtasks`, {
            method: "POST",
            body,
          });
          inp.value = "";
          if (dueInp) dueInp.value = "";
          if (estInp) estInp.value = "";
          await refreshAll(true);
        } catch (err) {
          showToast(err.message, "err");
        }
      } else if (e.target.classList.contains("mock-mistake-form")) {
        e.preventDefault();
        if (!state.mockRun) return;
        const sel = e.target.querySelector("select[name=topic_id]");
        const inp = e.target.querySelector("input[name=note]");
        const topicID = Number(sel && sel.value) || 0;
        const topicTitle =
          topicID > 0 && sel.selectedOptions && sel.selectedOptions[0]
            ? sel.selectedOptions[0].textContent.trim()
            : "";
        const note = (inp && inp.value.trim()) || "";
        if (!topicID && !note) return;
        state.mockRun.mistakes.push({
          topic_id: topicID,
          topic_title: topicTitle,
          note,
        });
        if (inp) inp.value = "";
        renderView();
      } else if (e.target.classList.contains("topic-add-form")) {
        e.preventDefault();
        const trID = Number(e.target.dataset.trackId);
        const inp = e.target.querySelector("input[name=title]");
        const title = inp.value.trim();
        if (!title) return;
        try {
          await api(`/api/v1/prep-tracks/${trID}/topics`, {
            method: "POST",
            body: { title },
          });
          inp.value = "";
          await refreshAll(true);
        } catch (err) {
          showToast(err.message, "err");
        }
      }
    });

    // Interactive chart tooltips
    const tipEl = $("chart-tooltip");
    document.addEventListener("mousemove", (e) => {
      const target = e.target.closest("[data-tip]");
      if (!target) {
        tipEl.classList.add("hidden");
        return;
      }
      tipEl.textContent = target.dataset.tip;
      tipEl.classList.remove("hidden");
      const x = Math.min(
        window.innerWidth - tipEl.offsetWidth - 12,
        e.clientX + 12,
      );
      const y = Math.max(12, e.clientY - tipEl.offsetHeight - 12);
      tipEl.style.left = `${x}px`;
      tipEl.style.top = `${y}px`;
    });
    document.addEventListener("mouseout", (e) => {
      if (e.target.closest("[data-tip]")) tipEl.classList.add("hidden");
    });
  }

  // ── Guided Weekly Review Wizard & Academic Wrapped Modal ─────────────────

  async function openWeeklyWizard(step) {
    const wiz = state.weeklyWizard;
    if (typeof step === "number") wiz.step = step;
    try {
      const data = await api(
        `/api/v1/review/weekly${queryParams({
          budget_min: wiz.budget !== null ? wiz.budget : 0,
          respect_rest: wiz.respectRest ? 1 : 0,
        })}`,
      );
      wiz.data = data;
      if (data.current_review && !wiz.winNote && !wiz.focusNote) {
        wiz.winNote = data.current_review.win_note || "";
        wiz.focusNote = data.current_review.focus_note || "";
      }
      renderWeeklyWizardModal();
    } catch (err) {
      showToast(err.message, "err");
    }
  }

  function renderWeeklyWizardModal() {
    const wiz = state.weeklyWizard;
    const snap = wiz.data;
    if (!snap) return;
    const ru = getLang() === "ru";
    const wr = snap.report || {};
    const h = snap.health || {};
    const scale = wr.grading_scale || "5";
    const stepLabels = [
      t("wr_wiz_step1"),
      t("wr_wiz_step2"),
      t("wr_wiz_step3"),
      t("wr_wiz_step4"),
    ];
    const badge = snap.already_completed
      ? `<span class="badge badge-ok">${esc(t("wr_closed"))}</span>`
      : `<span class="badge badge-warn">${esc(t("wr_open"))}</span>`;

    let body = `<div class="wiz-head">
      <div class="wiz-meta">${esc(snap.week_start)} – ${esc(snap.week_end)} • ${badge} • ${esc(t("wr_streak", { n: snap.streak_weeks || 0 }))}</div>
      <div class="wiz-steps">${stepLabels
        .map(
          (lbl, i) =>
            `<button type="button" class="chip ${wiz.step === i ? "active" : ""}" data-wiz-step="${i}">${esc(lbl)}</button>`,
        )
        .join("")}</div>
    </div>`;

    if (wiz.step === 0) {
      const goalTxt =
        snap.focus_weekly_goal_min > 0
          ? `${formatDuration(wr.focus_minutes || 0)} / ${formatDuration(snap.focus_weekly_goal_min)} (${snap.focus_week_percent || 0}%)`
          : ru
            ? "Выключена"
            : "Off";
      const hDelta = snap.has_health_delta
        ? ` (${snap.health_delta >= 0 ? "+" : ""}${snap.health_delta})`
        : "";
      body += `<div class="wiz-kpis">
        <div class="kpi-card"><div class="kpi-label">${esc(ru ? "Индекс здоровья" : "Academic Health")}</div><div class="kpi-val">${h.score || 0}/100 (${esc(h.grade || "D")})</div><div class="kpi-sub">${esc(hDelta || (ru ? "текущая неделя" : "current week"))}</div></div>
        <div class="kpi-card"><div class="kpi-label">${esc(t("wr_grades"))}</div><div class="kpi-val">${wr.grades_count || 0}</div><div class="kpi-sub">${esc(wr.overall_avg_now ? wr.overall_avg_now.toFixed(2) : "—")} (${esc(scale)})</div></div>
        <div class="kpi-card"><div class="kpi-label">${esc(t("wr_focus"))}</div><div class="kpi-val">${esc(formatDuration(wr.focus_minutes || 0))}</div><div class="kpi-sub">${esc(goalTxt)}</div></div>
        <div class="kpi-card"><div class="kpi-label">${esc(ru ? "Пропуски / замеч." : "Absences / remarks")}</div><div class="kpi-val">${snap.new_absences_count || 0} / ${snap.new_remarks_count || 0}</div><div class="kpi-sub">${esc(t("wr_hw"))}: ${wr.completed_hw_count || 0}</div></div>
      </div>`;
    } else if (wiz.step === 1) {
      const items = snap.triage_items || [];
      if (items.length === 0) {
        body += `<div class="empty-state">✓ ${esc(ru ? "Нет просроченных или срочных ДЗ!" : "No overdue or urgent homework!")}</div>`;
      } else {
        body += `<div class="table-wrap"><table><thead><tr><th>${esc(t("col_subject"))}</th><th>${esc(t("col_task"))}</th><th>${esc(t("col_due"))}</th><th>${esc(ru ? "Действие" : "Action")}</th></tr></thead><tbody>
          ${items
            .map(
              (hw) => `<tr>
                <td><strong>${esc(hw.subject)}</strong></td>
                <td>${esc(hw.task)}</td>
                <td class="mono">${esc(hw.due_date || "—")}</td>
                <td class="row-actions">
                  <button type="button" class="btn btn-xs btn-primary" data-wiz-triage="done" data-hw-id="${hw.id}">✓</button>
                  <button type="button" class="btn btn-xs btn-ghost" data-wiz-triage="reschedule" data-due="next_lesson" data-hw-id="${hw.id}">${esc(ru ? "Урок" : "Lesson")}</button>
                  <button type="button" class="btn btn-xs btn-ghost" data-wiz-triage="reschedule" data-due="tomorrow" data-hw-id="${hw.id}">${esc(ru ? "Завтра" : "Tmrw")}</button>
                  <button type="button" class="btn btn-xs btn-ghost" data-wiz-triage="reschedule" data-due="+3d" data-hw-id="${hw.id}">+3d</button>
                  <button type="button" class="btn btn-xs btn-danger" data-wiz-triage="delete" data-hw-id="${hw.id}">✕</button>
                </td>
              </tr>`,
            )
            .join("")}
        </tbody></table></div>`;
      }
    } else if (wiz.step === 2) {
      const risks = snap.at_risk_subjects || [];
      const exams = snap.upcoming_exams || [];
      const att = snap.attendance_warnings || [];
      body += `<p><strong>SM-2 ${esc(ru ? "к повторению" : "due today")}:</strong> ${snap.due_reviews_count || 0}</p>`;
      body += `<h4>${esc(ru ? "Предметы в зоне риска" : "Subjects at risk")}</h4>`;
      body +=
        risks.length === 0
          ? `<p class="muted">✓ ${esc(ru ? "Нет предметов в зоне риска." : "No subjects at risk.")}</p>`
          : `<ul>${risks.map((f) => `<li><strong>${esc(f.subject)}</strong> — ${Number(f.current_avg || 0).toFixed(2)} (${esc(f.risk)}, ${esc(f.trend)})</li>`).join("")}</ul>`;
      if (att.length > 0) {
        body += `<h4>${esc(ru ? "Посещаемость" : "Attendance warnings")}</h4><ul>${att.map((a) => `<li>${esc(a.subject)}: ${a.absent_lessons}</li>`).join("")}</ul>`;
      }
      if (exams.length > 0) {
        body += `<h4>${esc(ru ? "Ближайшие экзамены (14 дн.)" : "Upcoming exams (14d)")}</h4><ul>${exams.map((ex) => `<li><span class="mono">${esc(ex.date)}</span> — <strong>${esc(ex.subject)}</strong>: ${esc(ex.title)}</li>`).join("")}</ul>`;
      }
    } else {
      const plan = snap.next_week_plan || {};
      const budgetVal = wiz.budget !== null ? wiz.budget : plan.daily_budget_min || 0;
      body += `<div class="wiz-plan-controls">
        <label>${esc(ru ? "Бюджет/день (мин)" : "Daily budget (min)")} <input id="wiz-budget" type="number" min="0" max="600" step="15" value="${budgetVal}" style="width:90px" /></label>
        <label><input id="wiz-rest" type="checkbox" ${wiz.respectRest ? "checked" : ""} /> ${esc(ru ? "Беречь выходные" : "Respect rest days")}</label>
      </div>
      <div class="field-grid">
        <label class="field"><span>${esc(t("wr_win_note"))}</span><textarea id="wiz-win" rows="2">${esc(wiz.winNote)}</textarea></label>
        <label class="field"><span>${esc(t("wr_focus_note"))}</span><textarea id="wiz-focus" rows="2">${esc(wiz.focusNote)}</textarea></label>
      </div>
      <div class="wiz-save-row">
        <button type="button" class="btn btn-primary" id="wiz-complete-btn">${esc(t("wr_save_review"))}</button>
      </div>`;
    }

    body += `<div class="wiz-nav-row">
      <button type="button" class="btn btn-sm btn-ghost" data-wiz-step="${Math.max(0, wiz.step - 1)}" ${wiz.step === 0 ? "disabled" : ""}>← ${esc(ru ? "Назад" : "Back")}</button>
      <button type="button" class="btn btn-sm btn-ghost" data-wiz-step="${Math.min(3, wiz.step + 1)}" ${wiz.step === 3 ? "disabled" : ""}>${esc(ru ? "Далее" : "Next")} →</button>
    </div>`;

    openModal(t("wr_wiz_title"), body, null, () => {});
    const mb = $("modal-body");
    if (!mb) return;
    mb.querySelectorAll("[data-wiz-step]").forEach((btn) => {
      btn.addEventListener("click", () => {
        wiz.step = Number(btn.dataset.wizStep) || 0;
        renderWeeklyWizardModal();
      });
    });
    mb.querySelectorAll("[data-wiz-triage]").forEach((btn) => {
      btn.addEventListener("click", async () => {
        const hwID = Number(btn.dataset.hwId);
        const action = btn.dataset.wizTriage;
        const dueDate = btn.dataset.due || "";
        try {
          await api("/api/v1/review/weekly/triage", {
            method: "POST",
            body: { id: hwID, action, due_date: dueDate },
          });
          if (action === "done" || action === "delete") wiz.overdueResolved++;
          await openWeeklyWizard(1);
          await refreshAll(true);
        } catch (err) {
          showToast(err.message, "err");
        }
      });
    });
    const saveBtn = $("wiz-complete-btn");
    if (saveBtn) {
      saveBtn.addEventListener("click", async () => {
        const bVal = Number(($("wiz-budget") && $("wiz-budget").value) || 0);
        const rVal = Boolean($("wiz-rest") && $("wiz-rest").checked);
        wiz.budget = bVal;
        wiz.respectRest = rVal;
        wiz.winNote = ($("wiz-win") && $("wiz-win").value.trim()) || "";
        wiz.focusNote = ($("wiz-focus") && $("wiz-focus").value.trim()) || "";
        try {
          await api("/api/v1/review/weekly/complete", {
            method: "POST",
            body: {
              week_start: snap.week_start,
              overdue_resolved: wiz.overdueResolved,
              win_note: wiz.winNote,
              focus_note: wiz.focusNote,
              daily_budget_min: bVal,
              respect_rest_days: rVal,
            },
          });
          closeModal();
          showToast(t("wr_saved_ok"), "ok");
          await refreshAll(true);
        } catch (err) {
          showToast(err.message, "err");
        }
      });
    }
  }

  function wrappedArchetypeLabel(code, ru) {
    const map = {
      review_master: ru ? "Мастер повторений" : "Spaced-Repetition Master",
      breakthrough_hunter: ru ? "Охотник за прорывом" : "Breakthrough Hunter",
      steady_marathoner: ru ? "Стабильный марафонец" : "Steady Marathoner",
      focus_sprinter: ru ? "Спринтер фокуса" : "Focus Sprinter",
      all_rounder: ru ? "Сбалансированный стратег" : "Balanced Strategist",
      just_started: ru ? "Старт сезона" : "Fresh Start",
    };
    return map[code] || map.just_started;
  }

  async function openWrappedModal(period) {
    const ru = getLang() === "ru";
    try {
      const rep = await api(`/api/v1/wrapped?period=${Number(period) || 0}`);
      const wdNames = ru
        ? ["Пн", "Вт", "Ср", "Чт", "Пт", "Сб", "Вс"]
        : ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"];
      const arch = wrappedArchetypeLabel(
        (rep.archetype && rep.archetype.code) || "just_started",
        ru,
      );
      const wdArr = rep.focus_by_weekday || [0, 0, 0, 0, 0, 0, 0];
      const maxWD = Math.max(1, ...wdArr);
      const wdSVG = `<svg viewBox="0 0 350 110" width="100%" style="max-width:350px;height:auto">
        ${wdArr
          .map((m, i) => {
            const h = m > 0 ? Math.max(6, Math.round((m / maxWD) * 72)) : 0;
            const x = 14 + i * 48;
            const y = 84 - h;
            return `<rect x="${x}" y="${y}" width="32" height="${h}" rx="4" fill="${i === rep.best_weekday && rep.has_best_weekday ? "var(--ok)" : "var(--accent)"}"/>
              <text x="${x + 16}" y="100" font-size="10" fill="var(--muted)" text-anchor="middle">${esc(wdNames[i])}</text>`;
          })
          .join("")}
      </svg>`;
      const maxScale =
        rep.grading_scale === "100"
          ? 100
          : rep.grading_scale === "12"
            ? 12
            : rep.grading_scale === "10"
              ? 10
              : rep.grading_scale === "gpa4"
                ? 4
                : 5;
      const subjBars = (rep.subjects || [])
        .slice(0, 8)
        .map(
          (s) => `<div class="wrap-bar-row">
            <span class="wrap-bar-lbl">${esc(s.subject)}</span>
            <div class="progress-track"><div class="progress-fill" style="width:${Math.max(2, Math.min(100, Math.round((Number(s.average || 0) / maxScale) * 100)))}%"></div></div>
            <span class="mono">${esc(Number(s.average || 0).toFixed(2))}</span>
          </div>`,
        )
        .join("");

      const body = `<div class="wrapped-hero">
        <div class="wrapped-badge">${esc(rep.academic_year)} • ${esc(rep.grading_scale)}</div>
        <div class="wrapped-arch">${esc(arch)}</div>
        ${rep.is_frozen ? `<div class="badge badge-warn">${esc(t("wrapped_frozen"))}</div>` : ""}
      </div>
      <div class="wiz-kpis">
        <div class="kpi-card"><div class="kpi-label">${esc(ru ? "Средний балл" : "Overall Avg")}</div><div class="kpi-val">${esc(rep.total_grades > 0 ? Number(rep.overall_avg || 0).toFixed(2) : "—")}</div></div>
        <div class="kpi-card"><div class="kpi-label">${esc(ru ? "Фокус" : "Focus")}</div><div class="kpi-val">${esc(formatDuration(rep.total_focus_min || 0))}</div><div class="kpi-sub">${esc(ru ? `Серия: ${rep.longest_streak_days || 0}д` : `Streak: ${rep.longest_streak_days || 0}d`)}</div></div>
        <div class="kpi-card"><div class="kpi-label">${esc(ru ? "ДЗ выполнено" : "HW Done")}</div><div class="kpi-val">${rep.hw_completion_pct || 0}%</div><div class="kpi-sub">${rep.done_hw || 0}/${rep.total_hw || 0}</div></div>
        <div class="kpi-card"><div class="kpi-label">${esc(ru ? "Пробники / SM-2" : "Mocks / SM-2")}</div><div class="kpi-val">${rep.mocks_count || 0} / ${rep.review_cards_mastered || 0}</div></div>
      </div>
      ${subjBars ? `<h4>${esc(ru ? "Предметы" : "Subjects")}</h4><div class="wrap-bars">${subjBars}</div>` : ""}
      <h4>${esc(ru ? "Фокус по дням недели" : "Focus by Weekday")}</h4>
      ${wdSVG}
      <div class="wiz-save-row">
        <a class="btn btn-sm btn-primary" href="/api/v1/export?format=wrapped&period=${Number(period) || 0}" target="_blank" rel="noopener">${esc(t("wrapped_download"))}</a>
        <button type="button" class="btn btn-sm btn-ghost" id="wrap-copy-md">${esc(t("wrapped_copy_md"))}</button>
      </div>`;
      openModal(t("wrapped_title"), body, null, () => {});
      const copyBtn = $("wrap-copy-md");
      if (copyBtn) {
        copyBtn.addEventListener("click", async () => {
          const lines = [
            `# ${rep.academic_year} Wrapped`,
            `- **${ru ? "Архетип" : "Archetype"}:** ${arch}`,
            `- **${ru ? "Средний балл" : "Overall Avg"}:** ${rep.total_grades > 0 ? Number(rep.overall_avg || 0).toFixed(2) : "—"} (${rep.grading_scale})`,
          ];
          if (rep.credit_gpa && rep.credit_gpa.valid) {
            lines.push(`- **Credit GPA:** ${Number(rep.credit_gpa.avg || 0).toFixed(2)}`);
          }
          lines.push(`- **${ru ? "Фокус" : "Focus"}:** ${formatDuration(rep.total_focus_min || 0)} (${ru ? "серия" : "streak"}: ${rep.longest_streak_days || 0}d)`);
          lines.push(`- **${ru ? "ДЗ" : "Homework"}:** ${rep.done_hw || 0}/${rep.total_hw || 0} (${rep.hw_completion_pct || 0}%)`);
          if (rep.best_subject) {
            lines.push(`- **${ru ? "Лучший предмет" : "Top Subject"}:** ${rep.best_subject} (${Number(rep.best_subject_avg || 0).toFixed(2)})`);
          }
          if (rep.has_breakthrough) {
            lines.push(`- **${ru ? "Прорыв" : "Breakthrough"}:** ${rep.breakthrough_subject} (+${Number(rep.breakthrough_delta || 0).toFixed(2)})`);
          }
          if (rep.mocks_count > 0) {
            lines.push(`- **${ru ? "Пробники" : "Mocks"}:** ${rep.mocks_count}${rep.has_mock_gain ? ` (${rep.mock_gain >= 0 ? "+" : ""}${rep.mock_gain})` : ""}`);
          }
          lines.push(`- **SM-2:** ${rep.review_cards_mastered || 0}/${rep.review_cards_total || 0}`);
          if (Array.isArray(rep.subjects) && rep.subjects.length > 0) {
            lines.push("", ru ? "## Предметы" : "## Subjects");
            rep.subjects.forEach((s) => {
              lines.push(`- ${s.subject}: ${Number(s.average || 0).toFixed(2)} (${s.count})`);
            });
          }
          try {
            await navigator.clipboard.writeText(lines.join("\n"));
            showToast(ru ? "Скопировано" : "Copied", "ok");
          } catch (_) {
            showToast(ru ? "Буфер недоступен" : "Clipboard unavailable", "err");
          }
        });
      }
    } catch (err) {
      showToast(err.message, "err");
    }
  }

  function openBatchQuickCmdModal() {
    const ru = getLang() === "ru";
    const body = `<p class="muted" style="font-size:12px">${esc(ru ? "Вставьте команды по одной на строку (напр. hw Физика пт Лаб 1):" : "Paste one command per line (e.g. hw Physics fri Lab 1):")}</p>
      <textarea id="batch-cmd-text" class="batch-area" placeholder="hw Math fri Ex 1-5&#10;hw Physics +2d Lab report"></textarea>
      <div id="batch-cmd-preview" style="margin-top:10px"></div>
      <div class="wiz-save-row">
        <button type="button" class="btn btn-sm btn-ghost" id="batch-preview-btn">${esc(ru ? "Предпросмотр" : "Preview")}</button>
        <button type="button" class="btn btn-sm btn-primary" id="batch-apply-btn">${esc(ru ? "Сохранить все" : "Apply All")}</button>
      </div>`;
    openModal(ru ? "Пакетный ввод команд" : "Batch Quick-Add", body, null, () => {});
    const pBtn = $("batch-preview-btn");
    const aBtn = $("batch-apply-btn");
    if (pBtn) {
      pBtn.addEventListener("click", async () => {
        const text = ($("batch-cmd-text") && $("batch-cmd-text").value) || "";
        try {
          const res = await api("/api/v1/quickcmd/batch", {
            method: "POST",
            body: { text, dry_run: true },
          });
          const items = res.parsed_items || [];
          const errs = res.errors || [];
          const box = $("batch-cmd-preview");
          if (box) {
            box.innerHTML =
              items.map((it) => `<div class="t3">✓ L${it.line}: ${esc(it.preview)}</div>`).join("") +
              errs.map((er) => `<div class="t0">! L${er.line}: ${esc(er.message)}</div>`).join("");
          }
        } catch (err) {
          showToast(err.message, "err");
        }
      });
    }
    if (aBtn) {
      aBtn.addEventListener("click", async () => {
        const text = ($("batch-cmd-text") && $("batch-cmd-text").value) || "";
        try {
          const res = await api("/api/v1/quickcmd/batch", {
            method: "POST",
            body: { text },
          });
          closeModal();
          showToast(ru ? `Добавлено: ${res.applied_count}` : `Applied: ${res.applied_count}`, "ok");
          await refreshAll(true);
        } catch (err) {
          showToast(err.message, "err");
        }
      });
    }
  }

  // ── Bootstrap ────────────────────────────────────────────────────────────

  async function boot() {
    initTheme();
    applyStaticI18n();
    wireEvents();
    startTimerTicker();
    if ("serviceWorker" in navigator) {
      navigator.serviceWorker.register("/sw.js").catch(() => {});
    }

    // Support one-time #token=... deep link from terminal without leaving token in browser history.
    const hash = window.location.hash || "";
    const match = hash.match(/token=([^&]+)/);
    if (match) {
      history.replaceState(
        null,
        "",
        window.location.pathname + window.location.search,
      );
      try {
        const tok = decodeURIComponent(match[1]);
        await loginWithToken(tok);
      } catch (_) {}
    }

    try {
      state.summaryData = await api(`/api/v1/summary${queryParams()}`);
      showAppShell();
      await loadCustomThemes();
      updateSidebarAndTopbar();
      await loadCurrentViewData();
      renderView();
      connectSSE();
    } catch (_) {
      showAuthScreen();
    }
  }

  boot();
})();
