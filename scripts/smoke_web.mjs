import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";

const base = path.join(process.cwd(), "internal/web/assets");
const windowObj = {
  location: { hash: "", pathname: "/", search: "" },
  localStorage: { getItem: () => null, setItem: () => {}, removeItem: () => {} },
  matchMedia: () => ({ matches: false, addEventListener: () => {} }),
};
const ctx = {
  window: windowObj,
  document: {
    documentElement: {
      setAttribute: () => {},
      style: { setProperty: () => {}, removeProperty: () => {} },
    },
  },
  console,
  Date,
  Math,
  Number,
  String,
  Array,
  Object,
  RegExp,
  Map,
  Set,
  JSON,
  URL,
  encodeURIComponent,
  decodeURIComponent,
  parseInt,
  parseFloat,
  isNaN,
  isFinite,
};
ctx.globalThis = ctx;
windowObj.window = windowObj;
vm.createContext(ctx);
for (const f of ["i18n.js", "charts.js", "views.js"]) {
  vm.runInContext(fs.readFileSync(path.join(base, f), "utf8"), ctx, {
    filename: f,
  });
}

const baseState = {
  period: 0,
  search: "",
  activeYear: "2026/2027",
  readOnly: false,
  hwActiveOnly: false,
  hwTagFilter: "",
  hideDone: false,
  hidePast: false,
  dueOnly: false,
  gradesView: "all",
  reviewMode: "sm2",
  plannerMode: "week",
  forecastDays: 30,
  settings: {
    grading_scale: "5",
    focus_daily_goal_min: 60,
    focus_weekly_goal_min: 300,
    review_algorithm: "fsrs6",
    fsrs_desired_retention: 0.9,
  },
  summary: {
    academic_year: "2026/2027",
    active_year: "2026/2027",
    overall_avg: 4.5,
    overall_avg_str: "4.50",
    credit_gpa: 4.6,
    credit_gpa_str: "4.60",
    active_homeworks: 2,
    overdue_homeworks: 1,
    due_reviews: 3,
    focus_today_min: 45,
    focus_week_min: 180,
    focus_daily_goal_min: 60,
    focus_weekly_goal_min: 300,
    focus_streak_days: 4,
    health: { score: 86, grade: "A", components: [] },
    insights: {
      time_calibration: {
        has_data: true,
        samples: 4,
        overall_ratio: 1.25,
        recommendation: "underestimate",
        by_subject: [],
      },
    },
    subjects: [{ name: "Math", avg: 4.5, avg_str: "4.50", count: 3, trend: "up" }],
    upcoming_exams: [
      { id: 1, subject: "Math", title: "Quiz", date: "2026-12-28", days_left: 4 },
    ],
    today_lessons: [{ id: 1, start_time: "09:00", subject: "Math", room: "304" }],
    smart_queue: [
      {
        kind: "hw",
        id: 1,
        subject: "Math",
        title: "Big Lab",
        due_date: "2026-12-25",
        est_minutes: 30,
        priority: true,
      },
    ],
  },
  forecastData: {
    days_count: 30,
    start_date: "2026-12-24",
    end_date: "2027-01-22",
    peak_weeks: [
      { start_date: "2026-12-24", end_date: "2026-12-30", minutes: 180 },
    ],
    days: [
      {
        date: "2026-12-24",
        weekday: 3,
        minutes: 60,
        level: 2,
        hw_due: 1,
        exams_due: 0,
        is_holiday: false,
        is_rest: false,
      },
    ],
  },
};

const viewDatas = {
  overview: baseState.summary,
  grades: {
    grades: [
      {
        id: 1,
        subject: "Math",
        value_100: 500,
        value_str: "5",
        weight: 1,
        period: 1,
        category: "test",
        date: "2026-12-20",
      },
    ],
    remarks: [],
  },
  homework: {
    tags: ["lab"],
    homeworks: [
      {
        id: 1,
        subject: "Math",
        task: "Big Lab",
        due_date: "2026-12-26",
        priority: true,
        done: false,
        est_minutes: 60,
        tags: ["lab"],
        subtasks: [
          {
            id: 1,
            title: "Part 1",
            done: false,
            due_date: "2026-12-25",
            est_minutes: 30,
          },
        ],
      },
    ],
  },
  exams: {
    exams: [
      {
        id: 1,
        subject: "Math",
        title: "Midterm",
        kind: "Test",
        date: "2026-12-28",
        room: "304",
        prepared: false,
      },
    ],
    tracks: [
      {
        id: 1,
        subject: "CS",
        title: "SAT",
        exam_type: "SAT",
        target_score: 1400,
        max_score: 1600,
        exam_date: "2027-05-01",
        topics: [{ id: 1, title: "Graphs", status: "mastered" }],
        mocks: [
          {
            id: 1,
            date: "2026-12-10",
            raw_score: 40,
            scaled_score: 1320,
            duration_min: 120,
          },
        ],
      },
    ],
  },
  stats: {
    overall_avg: 4.5,
    overall_avg_str: "4.50",
    subjects: [
      {
        subject: "Math",
        avg: 4.5,
        avg_str: "4.50",
        count: 3,
        weight_sum: 3,
        target: 5,
        spark: [4, 4.5, 5],
      },
    ],
    distribution: [{ label: "5", count: 2 }],
    focus_daily: [{ date: "2026-12-24", minutes: 45 }],
  },
  schedule: {
    days: [[{ id: 1, start_time: "09:00", subject: "Math", room: "304" }]],
    bells: [],
    overrides: [],
    holidays: [],
  },
  attendance: { records: [], summary: [] },
  planner: {
    daily_budget_min: 90,
    total_planned_min: 60,
    respect_rest: true,
    days: [
      {
        date: "2026-12-24",
        weekday: 3,
        planned_min: 60,
        budget_min: 90,
        blocks: [
          {
            kind: "homework",
            subject: "Math",
            title: "Part 1",
            minutes: 30,
            calibrated: true,
            subtask_id: 1,
            target_id: 1,
          },
        ],
      },
    ],
    unscheduled: [],
  },
  focus: {
    today_min: 45,
    week_min: 180,
    daily_goal_min: 60,
    weekly_goal_min: 300,
    streak_days: 4,
    sessions: [],
    heat: [],
  },
  review: {
    algorithm: "fsrs6",
    desired_retention: 0.9,
    cards: [
      {
        id: 1,
        subject: "Physics",
        prompt: "F = {{m*a::mass times accel}}",
        answer: "Newton 2nd law",
        ease_factor: 2.5,
        interval_days: 1,
        repetitions: 1,
        lapses: 0,
        next_review: "2026-12-24",
        retrievability: 0.91,
        stability: 2.4,
        difficulty: 5.1,
      },
    ],
  },
};

const V = windowObj.ED_VIEWS;
let rendered = 0;
for (const lang of ["en", "ru"]) {
  windowObj.ED_I18N.setLang(lang);
  for (const [k, fn] of Object.entries(V)) {
    const st = Object.assign({}, baseState, { viewData: viewDatas[k] });
    const html = fn(st);
    if (typeof html !== "string" || html.length < 20) {
      throw new Error(`Empty output for ${k} (${lang})`);
    }
    if (k === "homework" && (!html.includes("2026-12-25") || !html.includes("30"))) {
      throw new Error(`Milestone badge missing in ${k} (${lang})`);
    }
    if (k === "planner" && !html.includes("forecast-cell")) {
      throw new Error(`Forecast heatmap missing in ${k} (${lang})`);
    }
    rendered++;
  }
}

// Verify 15-theme parity across index.html, styles.css, app.js
const html = fs.readFileSync(path.join(base, "index.html"), "utf8");
const css = fs.readFileSync(path.join(base, "styles.css"), "utf8");
const app = fs.readFileSync(path.join(base, "app.js"), "utf8");
const sw = fs.readFileSync(path.join(base, "sw.js"), "utf8");

const selBlock = html.match(/id="theme-select"[\s\S]*?<\/select>/)[0];
const optThemes = [...selBlock.matchAll(/value="([^"]+)"/g)].map((m) => m[1]);
const cssThemes = [
  "light",
  ...[...css.matchAll(/html\[data-theme="([^"]+)"\]/g)].map((m) => m[1]),
];
const validBlock = app.match(/VALID_THEMES\s*=\s*new Set\(\[([\s\S]*?)\]\)/)[1];
const jsThemes = [...validBlock.matchAll(/"([^"]+)"/g)].map((m) => m[1]);
const eq = (a, b) => a.length === b.length && a.every((x) => b.includes(x));
if (!eq(optThemes, cssThemes) || !eq(optThemes, jsThemes) || optThemes.length !== 15) {
  throw new Error(
    `Theme parity mismatch: html=${optThemes.length} css=${cssThemes.length} js=${jsThemes.length}`,
  );
}
if (!sw.includes("/api/") || !sw.includes("token")) {
  throw new Error("sw.js must bypass /api/ and token URLs");
}

console.log(`Web smoke test OK: ${rendered} renders, 15-theme parity OK, sw.js safe`);
