import { useEffect, useMemo, useState } from "react";
import {
  ArrowUpRight,
  Award,
  CalendarDays,
  Check,
  ChevronDown,
  Copy,
  Download,
  EyeOff,
  HardDrive,
  Laptop,
  Layers,
  Paperclip,
  RotateCcw,
  ShieldCheck,
  Smartphone,
  Sparkles,
  Terminal,
  Timer,
  Users,
  X,
  Zap,
} from "lucide-react";

type Lang = "ru" | "en";
type SiteTheme = "dark" | "light" | "gruvbox" | "catppuccin" | "tokyo";

interface ReleaseAsset {
  name: string;
  browser_download_url: string;
  size: number;
}

interface ReleaseInfo {
  tag_name: string;
  html_url: string;
  assets: ReleaseAsset[];
}

const REPO = "sipocheno/ediary";
const FALLBACK_VERSION = "6.3.0";
const FALLBACK_URL = `https://github.com/${REPO}/releases/latest`;

const THEMES: Array<{ id: SiteTheme; label: string; dot: string }> = [
  { id: "dark", label: "Mineral", dot: "#6ab596" },
  { id: "light", label: "Light", dot: "#34785e" },
  { id: "gruvbox", label: "Gruvbox", dot: "#b8bb26" },
  { id: "catppuccin", label: "Catppuccin", dot: "#94e2d5" },
  { id: "tokyo", label: "Tokyo", dot: "#73daca" },
];

type OSKind = "mac-arm" | "mac-intel" | "windows" | "linux";

function detectOS(): OSKind {
  if (typeof navigator === "undefined") return "mac-arm";
  const ua = navigator.userAgent.toLowerCase();
  if (ua.includes("win")) return "windows";
  if (ua.includes("linux") && !ua.includes("android")) return "linux";
  if (ua.includes("mac")) {
    const isIntel = ua.includes("intel") && !ua.includes("arm");
    return isIntel ? "mac-intel" : "mac-arm";
  }
  return "mac-arm";
}

function matchAsset(assets: ReleaseAsset[], os: OSKind): ReleaseAsset | undefined {
  const lower = (s: string) => s.toLowerCase();
  switch (os) {
    case "mac-arm":
      return (
        assets.find((a) => lower(a.name).endsWith(".dmg") && lower(a.name).includes("arm64")) ??
        assets.find((a) => lower(a.name).endsWith(".dmg"))
      );
    case "mac-intel":
      return (
        assets.find(
          (a) =>
            lower(a.name).endsWith(".dmg") &&
            (lower(a.name).includes("amd64") || lower(a.name).includes("x64")),
        ) ?? assets.find((a) => lower(a.name).endsWith(".dmg"))
      );
    case "windows":
      return (
        assets.find((a) => lower(a.name).includes("setup") && lower(a.name).endsWith(".exe")) ??
        assets.find((a) => lower(a.name).endsWith(".exe") && !lower(a.name).includes("cli"))
      );
    case "linux":
      return (
        assets.find((a) => lower(a.name).endsWith(".appimage")) ??
        assets.find((a) => lower(a.name).endsWith(".deb"))
      );
  }
}

function fmtSize(bytes: number): string {
  if (!bytes) return "";
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

function detectLang(): Lang {
  if (typeof navigator === "undefined") return "ru";
  return navigator.language.toLowerCase().startsWith("ru") ? "ru" : "en";
}

export function App() {
  const [lang, setLang] = useState<Lang>(detectLang);
  const [theme, setTheme] = useState<SiteTheme>("dark");
  const [advanced, setAdvanced] = useState(false);
  const [marks, setMarks] = useState<number[]>([4, 5, 4, 3, 4]);
  const [showRemark, setShowRemark] = useState(false);
  const [release, setRelease] = useState<ReleaseInfo | null>(null);
  const [allFilesOpen, setAllFilesOpen] = useState(false);
  const [copiedCmd, setCopiedCmd] = useState<string | null>(null);
  const os = useMemo(() => detectOS(), []);
  const ru = lang === "ru";

  useEffect(() => {
    document.documentElement.setAttribute("data-site-theme", theme);
    document.documentElement.lang = lang;
  }, [theme, lang]);

  useEffect(() => {
    if (!allFilesOpen) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setAllFilesOpen(false);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [allFilesOpen]);

  useEffect(() => {
    fetch(`https://api.github.com/repos/${REPO}/releases/latest`, {
      headers: { Accept: "application/vnd.github+json" },
    })
      .then((r) => (r.ok ? (r.json() as Promise<ReleaseInfo>) : null))
      .then((d) => {
        if (d?.tag_name) setRelease(d);
      })
      .catch(() => {});
  }, []);

  const avg = useMemo(() => {
    if (marks.length === 0) return 0;
    return marks.reduce((a, b) => a + b, 0) / marks.length;
  }, [marks]);

  const rescueNeeded = useMemo(() => {
    if (avg >= 4.5) return 0;
    let sum = marks.reduce((a, b) => a + b, 0);
    let cnt = marks.length;
    let need = 0;
    while (sum / cnt < 4.5 && need < 20) {
      sum += 5;
      cnt += 1;
      need += 1;
    }
    return need;
  }, [marks, avg]);

  const progressPct = Math.min(100, Math.max(0, ((avg - 2) / 3) * 100));
  const version = release?.tag_name?.replace(/^v/, "") || FALLBACK_VERSION;
  const primaryAsset = release ? matchAsset(release.assets ?? [], os) : undefined;
  const primaryHref = primaryAsset?.browser_download_url || release?.html_url || FALLBACK_URL;

  const osLabel: Record<OSKind, string> = {
    "mac-arm": "macOS (Apple Silicon)",
    "mac-intel": "macOS (Intel)",
    windows: "Windows (x64)",
    linux: "Linux (.AppImage)",
  };

  const copyText = (id: string, text: string) => {
    void navigator.clipboard?.writeText(text);
    setCopiedCmd(id);
    setTimeout(() => setCopiedCmd(null), 1600);
  };

  const macCmd = "curl -fsSL https://raw.githubusercontent.com/sipocheno/ediary/main/scripts/install.sh | bash";
  const winCmd = "irm https://raw.githubusercontent.com/sipocheno/ediary/main/scripts/install.ps1 | iex";

  const gradeBadgeStyle = (m: number) => {
    if (m === 5) return { background: "var(--ok-soft)", color: "var(--ok)" };
    if (m === 4) return { background: "var(--accent-soft)", color: "var(--accent)" };
    if (m === 3) return { background: "var(--warn-soft)", color: "var(--warn)" };
    return { background: "var(--danger-soft)", color: "var(--danger)" };
  };

  const simpleTabs = ru
    ? ["Обзор", "Оценки", "Замечания", "ДЗ", "Расписание"]
    : ["Overview", "Grades", "Remarks", "Homework", "Schedule"];
  const advTabs = ru
    ? ["Аналитика", "Аттестат и медаль", "План 7 дней", "Фокус", "ЕГЭ / ОГЭ", "Карточки SM-2"]
    : ["Analytics", "Certificate & Medal", "7-day Plan", "Focus", "Exams", "SM-2 Cards"];

  return (
    <div className="min-h-screen">
      {/* Header */}
      <header className="sticky top-0 z-30 border-b border-[var(--border)] bg-[var(--bg)]/85 backdrop-blur-md">
        <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-3 px-5 py-3">
          <a href="#top" className="flex items-center gap-2.5 font-semibold tracking-tight">
            <img src="./icon.svg" alt="ediary" className="h-7 w-7 rounded-lg" />
            <span className="text-[17px]">ediary</span>
            <span className="rounded-md border border-[var(--border)] bg-[var(--surface-2)] px-1.5 py-0.5 font-mono text-[10px] text-[var(--muted)] tabular-nums">
              v{version}
            </span>
          </a>

          <div className="flex flex-wrap items-center gap-2">
            <div
              className="flex items-center gap-0.5 rounded-lg border border-[var(--border)] bg-[var(--surface)] p-0.5"
              aria-label={ru ? "Выбор темы" : "Theme switcher"}
            >
              {THEMES.map((t) => (
                <button
                  key={t.id}
                  type="button"
                  title={t.label}
                  onClick={() => setTheme(t.id)}
                  className={`flex h-7 items-center gap-1.5 rounded-md px-2 text-[11px] font-medium transition-colors ${
                    theme === t.id
                      ? "bg-[var(--surface-3)] text-[var(--text)]"
                      : "text-[var(--muted)] hover:text-[var(--text)]"
                  }`}
                >
                  <span
                    className="h-2 w-2 rounded-full"
                    style={{ background: t.dot }}
                  />
                  <span className="hidden md:inline">{t.label}</span>
                </button>
              ))}
            </div>

            <button
              type="button"
              onClick={() => setLang(ru ? "en" : "ru")}
              className="h-8 rounded-lg border border-[var(--border)] bg-[var(--surface)] px-2.5 font-mono text-xs font-medium hover:bg-[var(--surface-2)]"
            >
              {ru ? "EN" : "RU"}
            </button>

            <a
              href={`https://github.com/${REPO}`}
              target="_blank"
              rel="noreferrer"
              className="flex h-8 items-center gap-1.5 rounded-lg border border-[var(--border)] bg-[var(--surface)] px-3 text-xs font-medium hover:bg-[var(--surface-2)]"
            >
              <svg viewBox="0 0 24 24" className="h-3.5 w-3.5 fill-current" aria-hidden="true">
                <path d="M12 .5C5.65.5.5 5.65.5 12c0 5.08 3.29 9.39 7.86 10.91.57.11.78-.25.78-.55v-2.16c-3.2.7-3.87-1.36-3.87-1.36-.52-1.33-1.28-1.68-1.28-1.68-1.04-.71.08-.7.08-.7 1.15.08 1.76 1.18 1.76 1.18 1.02 1.75 2.68 1.24 3.34.95.1-.74.4-1.24.72-1.53-2.55-.29-5.23-1.28-5.23-5.68 0-1.25.45-2.28 1.18-3.08-.12-.29-.51-1.46.11-3.04 0 0 .97-.31 3.16 1.18a10.9 10.9 0 0 1 5.76 0c2.19-1.49 3.16-1.18 3.16-1.18.62 1.58.23 2.75.11 3.04.73.8 1.18 1.83 1.18 3.08 0 4.41-2.69 5.39-5.25 5.67.41.35.78 1.05.78 2.12v3.14c0 .3.21.66.79.55C20.21 21.39 23.5 17.08 23.5 12 23.5 5.65 18.35.5 12 .5Z" />
              </svg>
              <span className="hidden sm:inline">GitHub</span>
            </a>
          </div>
        </div>
      </header>

      <main id="top" className="mx-auto max-w-6xl space-y-24 px-5 py-14 sm:py-20">
        {/* Hero — items-start so left dropdown/modal NEVER shifts the right preview card! */}
        <section className="grid items-start gap-12 lg:grid-cols-12">
          <div className="space-y-7 pt-2 lg:col-span-6">
            <div className="flex items-center gap-3 font-mono text-[11px] uppercase tracking-[0.14em] text-[var(--muted)]">
              <span className="inline-block h-px w-8 bg-[var(--accent)]" />
              <span>{ru ? "Локальный учебный дневник · MIT" : "Local-first school diary · MIT"}</span>
            </div>

            <h1 className="text-4xl font-bold leading-[1.04] tracking-[-0.03em] sm:text-6xl">
              {ru ? (
                <>
                  Дневник, в котором{" "}
                  <span style={{ color: "var(--accent)" }}>всё под рукой</span>
                </>
              ) : (
                <>
                  Your school diary,{" "}
                  <span style={{ color: "var(--accent)" }}>finally calm</span>
                </>
              )}
            </h1>

            <p className="max-w-lg text-base leading-relaxed text-[var(--muted)]">
              {ru
                ? "Оценки с честным калькулятором «Что если», ДЗ с вставкой скриншотов по Cmd+V, расписание, аттестат с медалью, Telegram-бот и офлайн-доступ с телефона — без облаков и подписок."
                : "Weighted grades with a live What-If calculator, homework with Cmd+V image paste, schedule, certificate & medal tracker, Telegram bot, and offline phone PWA — zero cloud, zero subscriptions."}
            </p>

            {/* Primary CTA — opens a clean overlay modal for all files so layout never jumps */}
            <div className="flex flex-wrap items-center gap-3">
              <a
                href={primaryHref}
                className="inline-flex h-12 items-center gap-2.5 rounded-xl px-5 text-sm font-semibold transition-opacity hover:opacity-90"
                style={{
                  background: "var(--accent)",
                  color: "var(--accent-ink)",
                }}
              >
                <Download className="h-4 w-4" />
                <span>
                  {ru ? "Скачать для" : "Download for"} {osLabel[os]}
                </span>
                {primaryAsset?.size ? (
                  <span className="rounded bg-black/15 px-1.5 py-0.5 font-mono text-[11px] tabular-nums">
                    {fmtSize(primaryAsset.size)}
                  </span>
                ) : null}
              </a>
              <button
                type="button"
                onClick={() => setAllFilesOpen(true)}
                className="inline-flex h-12 items-center gap-1.5 rounded-xl border border-[var(--border)] bg-[var(--surface)] px-4 text-sm font-medium hover:border-[var(--border-strong)] hover:bg-[var(--surface-2)]"
              >
                {ru ? "Все платформы и CLI" : "All platforms & CLI"}
                <ChevronDown className="h-4 w-4 text-[var(--muted)]" />
              </button>
            </div>

            <div className="grid max-w-md grid-cols-3 gap-4 border-t border-[var(--border)] pt-6 text-xs">
              <div>
                <div className="font-mono text-lg font-semibold tabular-nums text-[var(--text)]">5</div>
                <div className="text-[var(--muted)]">{ru ? "порталов" : "portals"}</div>
              </div>
              <div>
                <div className="font-mono text-lg font-semibold tabular-nums text-[var(--text)]">18+</div>
                <div className="text-[var(--muted)]">{ru ? "тем и auto" : "themes + auto"}</div>
              </div>
              <div>
                <div className="font-mono text-lg font-semibold tabular-nums text-[var(--text)]">0 ₽</div>
                <div className="text-[var(--muted)]">{ru ? "навсегда, MIT" : "forever, MIT"}</div>
              </div>
            </div>
          </div>

          {/* Locked Interactive Hero Mockup */}
          <div className="lg:col-span-6">
            <div className="jade-panel overflow-hidden">
              <div className="flex items-center justify-between border-b border-[var(--border)] bg-[var(--surface-2)] px-4 py-3">
                <div className="flex items-center gap-1.5">
                  <span className="h-2.5 w-2.5 rounded-full bg-[var(--danger)]/75" />
                  <span className="h-2.5 w-2.5 rounded-full bg-[var(--warn)]/75" />
                  <span className="h-2.5 w-2.5 rounded-full bg-[var(--accent)]/80" />
                </div>
                <span className="font-mono text-[11px] text-[var(--muted)]">
                  {ru ? "Алгебра · интерактивно" : "Algebra · live preview"}
                </span>
                <span className="w-10" />
              </div>

              <div className="space-y-6 p-6">
                <div className="flex flex-wrap items-end justify-between gap-4">
                  <div>
                    <div className="text-xs text-[var(--muted)]">
                      {ru ? "Текущий средний балл" : "Current weighted average"}
                    </div>
                    <div className="mt-1 flex items-baseline gap-3">
                      <span className="text-5xl font-bold tracking-tight tabular-nums">
                        {avg.toFixed(2)}
                      </span>
                      <span
                        className="rounded-md px-2 py-1 text-xs font-medium tabular-nums"
                        style={
                          avg >= 4.5
                            ? { background: "var(--ok-soft)", color: "var(--ok)" }
                            : { background: "var(--warn-soft)", color: "var(--warn)" }
                        }
                      >
                        {avg >= 4.5
                          ? ru
                            ? "Выходит 5"
                            : "Solid 5"
                          : ru
                            ? `До 5 нужно ещё ${rescueNeeded}`
                            : `${rescueNeeded} more 5s for 5`}
                      </span>
                    </div>
                  </div>
                  <button
                    type="button"
                    onClick={() => {
                      setMarks([4, 5, 4, 3, 4]);
                      setShowRemark(false);
                    }}
                    className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-[var(--border)] bg-[var(--surface-2)] px-2.5 text-xs text-[var(--muted)] hover:text-[var(--text)]"
                  >
                    <RotateCcw className="h-3 w-3" />
                    {ru ? "Сброс" : "Reset"}
                  </button>
                </div>

                {/* Progress Bar */}
                <div className="space-y-2">
                  <div className="flex justify-between font-mono text-[11px] text-[var(--muted)]">
                    <span>{ru ? "Спасение четверти" : "Period Rescue"}</span>
                    <span className="tabular-nums">{ru ? "порог 4.50" : "target 4.50"}</span>
                  </div>
                  <div className="relative h-2 overflow-hidden rounded-full bg-[var(--surface-2)]">
                    <div
                      className="h-full rounded-full transition-all duration-300"
                      style={{
                        width: `${progressPct}%`,
                        background:
                          avg >= 4.5
                            ? "var(--ok)"
                            : "linear-gradient(90deg, var(--accent), var(--accent-2))",
                      }}
                    />
                    <span
                      className="absolute top-0 h-full w-0.5 bg-[var(--warn)]"
                      style={{ left: `${((4.5 - 2) / 3) * 100}%` }}
                    />
                  </div>
                </div>

                {/* Marks + ! remark */}
                <div className="flex flex-wrap items-center gap-2">
                  {marks.map((m, idx) => (
                    <span
                      key={idx}
                      className="inline-flex h-9 min-w-9 items-center justify-center rounded-lg px-2.5 text-sm font-semibold tabular-nums"
                      style={gradeBadgeStyle(m)}
                    >
                      {m}
                    </span>
                  ))}
                  <button
                    type="button"
                    onClick={() => setShowRemark((v) => !v)}
                    className="inline-flex h-9 min-w-9 cursor-pointer items-center justify-center rounded-lg px-2.5 text-sm font-semibold transition-transform hover:scale-105"
                    style={{ background: "var(--warn-soft)", color: "var(--warn)" }}
                    title={ru ? "Показать замечание" : "Inspect remark"}
                  >
                    !
                  </button>
                </div>

                {showRemark && (
                  <div
                    className="rounded-xl border border-[var(--warn)]/30 p-3.5 text-xs leading-relaxed"
                    style={{ background: "var(--warn-soft)" }}
                  >
                    <div className="font-semibold" style={{ color: "var(--warn)" }}>
                      {ru ? "Замечание · не влияет на средний балл" : "Remark · excluded from average"}
                    </div>
                    <p className="mt-1 text-[var(--text)]">
                      {ru
                        ? "Забыл тетрадь для контрольных работ (урок «Логарифмы»)."
                        : "Forgot test notebook during the Logarithms lesson."}
                    </p>
                  </div>
                )}

                <div className="flex flex-wrap items-center gap-2 border-t border-[var(--border)] pt-4">
                  <span className="mr-1 font-mono text-[11px] uppercase tracking-wider text-[var(--muted)]">
                    {ru ? "Что если:" : "What-if:"}
                  </span>
                  {[5, 4, 3].map((m) => (
                    <button
                      key={m}
                      type="button"
                      onClick={() => setMarks((prev) => [...prev, m])}
                      className="h-8 rounded-lg px-3 text-xs font-semibold tabular-nums transition-opacity hover:opacity-85"
                      style={gradeBadgeStyle(m)}
                    >
                      +{m}
                    </button>
                  ))}
                  <button
                    type="button"
                    onClick={() => setShowRemark(true)}
                    className="h-8 rounded-lg px-3 text-xs font-semibold transition-opacity hover:opacity-85"
                    style={{ background: "var(--warn-soft)", color: "var(--warn)" }}
                  >
                    !
                  </button>
                </div>
              </div>
            </div>
          </div>
        </section>

        {/* 01 — Simple vs Advanced Mode */}
        <section className="space-y-6 border-t border-[var(--border)] pt-14">
          <div className="flex flex-wrap items-end justify-between gap-4">
            <div className="space-y-2">
              <div className="font-mono text-[11px] uppercase tracking-[0.14em] text-[var(--accent)]">
                01 / {ru ? "Прогрессивное раскрытие" : "Progressive disclosure"}
              </div>
              <h2 className="text-3xl font-bold tracking-tight">
                {ru ? "Спокойный сейчас, глубокий когда нужно" : "Calm today, deep when you need it"}
              </h2>
            </div>
            <div className="flex rounded-lg border border-[var(--border)] bg-[var(--surface)] p-1 text-xs font-medium">
              <button
                type="button"
                onClick={() => setAdvanced(false)}
                className={`rounded-md px-3.5 py-1.5 transition-colors ${
                  !advanced ? "bg-[var(--accent)] text-[var(--accent-ink)] font-semibold" : "text-[var(--muted)]"
                }`}
              >
                {ru ? "Простой" : "Simple"}
              </button>
              <button
                type="button"
                onClick={() => setAdvanced(true)}
                className={`rounded-md px-3.5 py-1.5 transition-colors ${
                  advanced ? "bg-[var(--accent)] text-[var(--accent-ink)] font-semibold" : "text-[var(--muted)]"
                }`}
              >
                {ru ? "Расширенный" : "Advanced"}
              </button>
            </div>
          </div>

          <div className="jade-panel flex flex-wrap gap-2 p-5">
            {simpleTabs.map((t) => (
              <span
                key={t}
                className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border)] bg-[var(--surface-2)] px-3 py-2 text-sm font-medium"
              >
                <Check className="h-3.5 w-3.5 text-[var(--ok)]" />
                {t}
              </span>
            ))}
            {advanced &&
              advTabs.map((t) => (
                <span
                  key={t}
                  className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border-strong)] px-3 py-2 text-sm font-medium"
                  style={{ background: "var(--accent-soft)", color: "var(--accent)" }}
                >
                  <Sparkles className="h-3.5 w-3.5" />
                  {t}
                </span>
              ))}
          </div>
        </section>

        {/* 02 — Capabilities */}
        <section className="space-y-6 border-t border-[var(--border)] pt-14">
          <div className="space-y-2">
            <div className="font-mono text-[11px] uppercase tracking-[0.14em] text-[var(--accent)]">
              02 / {ru ? "Возможности" : "Capabilities"}
            </div>
            <h2 className="text-3xl font-bold tracking-tight">
              {ru ? "Сделано для реальной учёбы" : "Built for real school life"}
            </h2>
          </div>

          <div className="grid gap-3 md:grid-cols-3">
            {[
              {
                icon: HardDrive,
                title: ru ? "100% локально и переносимо" : "100% local & portable",
                desc: ru
                  ? "Все базы живут на вашем диске. Переезд на другой компьютер — один архив с проверкой целостности."
                  : "Everything stays on your disk. Move to a new PC with one checksummed archive.",
                wide: true,
              },
              {
                icon: Smartphone,
                title: ru ? "Офлайн-PWA на телефоне" : "Offline phone PWA",
                desc: ru
                  ? "Откройте по QR-коду дома — в школе расписание и оценки работают без сети."
                  : "Scan the QR code at home; browse schedule and grades offline at school.",
              },
              {
                icon: Paperclip,
                title: ru ? "Скриншоты в ДЗ по Cmd+V" : "Cmd+V screenshots in HW",
                desc: ru
                  ? "Вставка картинок из буфера и Drag-and-Drop файлов прямо на карточку задания."
                  : "Paste clipboard images or drop files directly onto homework cards.",
              },
              {
                icon: Award,
                title: ru ? "Аттестат и медаль (9/11 класс)" : "Certificate & Medal calc",
                desc: ru
                  ? "Расчёт итоговых оценок и проверка условий на золотую и серебряную медаль."
                  : "Calculates final certificate marks and Gold/Silver medal eligibility.",
              },
              {
                icon: CalendarDays,
                title: ru ? "Мои занятия" : "My Activities",
                desc: ru
                  ? "Репетиторы, кружки и спорт отдельно от школьного расписания."
                  : "Tutors, clubs, and workouts separate from school portal sync.",
              },
              {
                icon: EyeOff,
                title: ru ? "Приватность и PIN" : "Privacy mode & PIN",
                desc: ru
                  ? "Маскировка оценок в окне, уведомлениях ОС и трее. Локальный PIN с кодом сброса."
                  : "Masks grades across UI, OS notifications, and tray. Optional PIN with recovery.",
              },
              {
                icon: Users,
                title: ru ? "Мультипрофиль" : "Multi-profile",
                desc: ru
                  ? "Отдельные базы для каждого ученика — удобно родителям и семьям."
                  : "Isolated SQLite database per student for families and parents.",
              },
              {
                icon: Zap,
                title: ru ? "Быстрый захват и OCR" : "Quick Capture & OCR",
                desc: ru
                  ? "Cmd/Ctrl+Shift+E и локальный офлайн-OCR (фото доски → текст, подзадачи и карточки)."
                  : "Cmd/Ctrl+Shift+E plus local offline OCR (board photos → text, subtasks & flashcards).",
              },
              {
                icon: Paperclip,
                title: ru ? "Умный разбор ДЗ и контрольные" : "Smart HW Parser & Tests",
                desc: ru
                  ? "Разбивает «простыню» ДЗ на чеклист в 1 клик и находит контрольные без ложных срабатываний."
                  : "Splits walls of homework into checklists in 1 click and detects upcoming tests cleanly.",
              },
              {
                icon: Timer,
                title: ru ? "Фокус, SM-2 и ЕГЭ/ОГЭ" : "Focus, SM-2 & Exams",
                desc: ru
                  ? "Помодоро, интервальные карточки и 15 готовых пресетов экзаменов."
                  : "Pomodoro timer, spaced repetition cards, and 15 exam presets.",
              },
            ].map((f) => {
              const Icon = f.icon;
              return (
                <div
                  key={f.title}
                  className={`jade-panel flex flex-col gap-3 p-5 ${f.wide ? "md:col-span-2" : ""}`}
                >
                  <Icon className="h-5 w-5 text-[var(--accent)]" strokeWidth={1.75} />
                  <h3 className="text-[15px] font-semibold">{f.title}</h3>
                  <p className="text-sm leading-relaxed text-[var(--muted)]">{f.desc}</p>
                </div>
              );
            })}
          </div>
        </section>

        {/* 03 — Supported Portals */}
        <section className="space-y-6 border-t border-[var(--border)] pt-14">
          <div className="space-y-2">
            <div className="font-mono text-[11px] uppercase tracking-[0.14em] text-[var(--accent)]">
              03 / {ru ? "Интеграции" : "Integrations"}
            </div>
            <h2 className="text-3xl font-bold tracking-tight">
              {ru ? "Поддерживаемые порталы" : "Supported school portals"}
            </h2>
          </div>

          <div className="jade-panel divide-y divide-[var(--border)] overflow-hidden">
            {[
              { name: ru ? "Петербургское образование" : "Petersburg Education", url: "dnevnik2.petersburgedu.ru", beta: false },
              { name: ru ? "Моя школа / МЭШ" : "My School / MES", url: "school.mos.ru · myschool.mosreg.ru", beta: false },
              { name: ru ? "Дневник.ру" : "Dnevnik.ru", url: "dnevnik.ru", beta: true },
              { name: ru ? "ЭлЖур" : "ElJur", url: "eljur.ru", beta: true },
              { name: ru ? "Сетевой Город. Образование" : "NetCity Education", url: "sgo.egov66.ru", beta: true },
            ].map((p) => (
              <div
                key={p.name}
                className="flex flex-wrap items-center justify-between gap-3 px-5 py-4 text-sm hover:bg-[var(--surface-2)]/60"
              >
                <div className="flex flex-col sm:flex-row sm:items-center sm:gap-3">
                  <span className="font-semibold">{p.name}</span>
                  <span className="font-mono text-xs text-[var(--muted)]">{p.url}</span>
                </div>
                <span
                  className="rounded-md px-2 py-0.5 font-mono text-[11px] font-medium"
                  style={
                    p.beta
                      ? { background: "var(--warn-soft)", color: "var(--warn)" }
                      : { background: "var(--ok-soft)", color: "var(--ok)" }
                  }
                >
                  {p.beta ? (ru ? "Бета" : "Beta") : ru ? "Стабильно" : "Stable"}
                </span>
              </div>
            ))}
          </div>
        </section>

        {/* 04 — First launch without surprises (clean terminal cards!) */}
        <section className="space-y-6 border-t border-[var(--border)] pt-14">
          <div className="space-y-2">
            <div className="font-mono text-[11px] uppercase tracking-[0.14em] text-[var(--accent)]">
              04 / {ru ? "Быстрый старт" : "Quick start"}
            </div>
            <h2 className="flex items-center gap-2.5 text-3xl font-bold tracking-tight">
              <ShieldCheck className="h-7 w-7 text-[var(--accent)]" strokeWidth={1.75} />
              {ru ? "Первый запуск без сюрпризов" : "First launch without surprises"}
            </h2>
          </div>

          <div className="grid gap-4 lg:grid-cols-2">
            <div className="jade-panel flex flex-col justify-between gap-4 p-6">
              <div className="space-y-3">
                <div className="flex items-center gap-2 text-base font-semibold">
                  <Laptop className="h-4 w-4 text-[var(--accent)]" />
                  macOS (Gatekeeper)
                </div>
                <ol className="list-decimal space-y-1.5 pl-4 text-sm leading-relaxed text-[var(--muted)]">
                  <li>
                    {ru
                      ? "Откройте .dmg и перетащите ediary в «Программы»."
                      : "Open the .dmg and drag ediary into Applications."}
                  </li>
                  <li>
                    {ru
                      ? "При предупреждении нажмите правой кнопкой → «Открыть», либо установите одной командой (снимает карантин автоматически):"
                      : "If Gatekeeper warns, right-click ediary → Open, or install via Terminal:"}
                  </li>
                </ol>
              </div>

              <div
                className="overflow-hidden rounded-xl border border-[var(--border)]"
                style={{ background: "var(--term-bg)" }}
              >
                <div className="flex items-center justify-between border-b border-white/10 px-3.5 py-2 text-[11px] text-emerald-200/70">
                  <span className="inline-flex items-center gap-1.5 font-mono">
                    <Terminal className="h-3 w-3" />
                    Terminal · bash / zsh
                  </span>
                  <button
                    type="button"
                    onClick={() => copyText("mac", macCmd)}
                    className="inline-flex items-center gap-1 rounded-md bg-white/10 px-2 py-0.5 font-mono text-[10px] font-medium text-emerald-100 hover:bg-white/20"
                  >
                    {copiedCmd === "mac" ? <Check className="h-3 w-3 text-emerald-400" /> : <Copy className="h-3 w-3" />}
                    {copiedCmd === "mac" ? (ru ? "Скопировано" : "Copied") : ru ? "Копировать" : "Copy"}
                  </button>
                </div>
                <pre className="cmd-scroll overflow-x-auto px-4 py-3 font-mono text-[12px] leading-relaxed text-emerald-100">
                  <code className="whitespace-nowrap">
                    <span className="select-none text-emerald-400/70">$ </span>
                    {macCmd}
                  </code>
                </pre>
              </div>
            </div>

            <div className="jade-panel flex flex-col justify-between gap-4 p-6">
              <div className="space-y-3">
                <div className="flex items-center gap-2 text-base font-semibold">
                  <Layers className="h-4 w-4 text-[var(--accent)]" />
                  Windows (SmartScreen)
                </div>
                <ol className="list-decimal space-y-1.5 pl-4 text-sm leading-relaxed text-[var(--muted)]">
                  <li>
                    {ru
                      ? "Запустите установщик ediary-setup.exe."
                      : "Run the ediary-setup.exe installer."}
                  </li>
                  <li>
                    {ru
                      ? "Если появится окно SmartScreen — нажмите «Подробнее» → «Выполнить в любом случае», либо используйте PowerShell:"
                      : "If SmartScreen appears, click “More info” → “Run anyway”, or run PowerShell:"}
                  </li>
                </ol>
              </div>

              <div
                className="overflow-hidden rounded-xl border border-[var(--border)]"
                style={{ background: "var(--term-bg)" }}
              >
                <div className="flex items-center justify-between border-b border-white/10 px-3.5 py-2 text-[11px] text-emerald-200/70">
                  <span className="inline-flex items-center gap-1.5 font-mono">
                    <Terminal className="h-3 w-3" />
                    PowerShell
                  </span>
                  <button
                    type="button"
                    onClick={() => copyText("win", winCmd)}
                    className="inline-flex items-center gap-1 rounded-md bg-white/10 px-2 py-0.5 font-mono text-[10px] font-medium text-emerald-100 hover:bg-white/20"
                  >
                    {copiedCmd === "win" ? <Check className="h-3 w-3 text-emerald-400" /> : <Copy className="h-3 w-3" />}
                    {copiedCmd === "win" ? (ru ? "Скопировано" : "Copied") : ru ? "Копировать" : "Copy"}
                  </button>
                </div>
                <pre className="cmd-scroll overflow-x-auto px-4 py-3 font-mono text-[12px] leading-relaxed text-emerald-100">
                  <code className="whitespace-nowrap">
                    <span className="select-none text-emerald-400/70">PS&gt; </span>
                    {winCmd}
                  </code>
                </pre>
              </div>
            </div>
          </div>
        </section>
      </main>

      {/* Modal overlay for "All platforms & CLI" so the hero card never shifts */}
      {allFilesOpen && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4 backdrop-blur-sm"
          onMouseDown={(e) => {
            if (e.target === e.currentTarget) setAllFilesOpen(false);
          }}
        >
          <div className="jade-panel max-h-[85vh] w-full max-w-2xl overflow-y-auto p-6">
            <div className="mb-4 flex items-center justify-between gap-4">
              <div>
                <h3 className="text-lg font-bold">
                  {ru ? `Все сборки ediary v${version}` : `All ediary v${version} downloads`}
                </h3>
                <p className="text-xs text-[var(--muted)]">
                  {ru
                    ? "Десктопные установщики для macOS, Windows, Linux и чистые CLI-архивы."
                    : "Desktop installers for macOS, Windows, Linux, and headless CLI archives."}
                </p>
              </div>
              <button
                type="button"
                onClick={() => setAllFilesOpen(false)}
                className="rounded-lg border border-[var(--border)] p-1.5 text-[var(--muted)] hover:bg-[var(--surface-2)] hover:text-[var(--text)]"
                aria-label="Close"
              >
                <X className="h-4 w-4" />
              </button>
            </div>
            {release?.assets?.length ? (
              <div className="divide-y divide-[var(--border)] rounded-xl border border-[var(--border)]">
                {release.assets.map((a) => (
                  <a
                    key={a.name}
                    href={a.browser_download_url}
                    className="flex items-center justify-between gap-3 px-4 py-2.5 text-xs hover:bg-[var(--surface-2)]"
                  >
                    <span className="truncate font-mono">{a.name}</span>
                    <span className="shrink-0 font-mono text-[var(--muted)] tabular-nums">
                      {fmtSize(a.size)}
                    </span>
                  </a>
                ))}
              </div>
            ) : (
              <a
                href={FALLBACK_URL}
                target="_blank"
                rel="noreferrer"
                className="inline-flex items-center gap-1.5 text-sm font-semibold hover:underline"
                style={{ color: "var(--accent)" }}
              >
                {ru ? "Открыть все файлы релиза на GitHub" : "Open all release assets on GitHub"}
                <ArrowUpRight className="h-4 w-4" />
              </a>
            )}
          </div>
        </div>
      )}

      <footer className="mt-12 border-t border-[var(--border)]">
        <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-4 px-5 py-8 text-xs text-[var(--muted)]">
          <div className="flex items-center gap-2">
            <img src="./icon.svg" alt="ediary" className="h-5 w-5 rounded" />
            <span>
              ediary v{version} · MIT ·{" "}
              {ru ? "Сделано для школьников и родителей" : "Made for students and parents"}
            </span>
          </div>
          <div className="flex flex-wrap items-center gap-4">
            <a
              href={`https://github.com/${REPO}/blob/main/USER_GUIDE.md`}
              target="_blank"
              rel="noreferrer"
              className="hover:text-[var(--text)] hover:underline"
            >
              {ru ? "Руководство" : "User Guide"}
            </a>
            <a
              href={`https://github.com/${REPO}/releases/latest`}
              target="_blank"
              rel="noreferrer"
              className="hover:text-[var(--text)] hover:underline"
            >
              {ru ? "Релизы" : "Releases"}
            </a>
            <a
              href={`https://github.com/${REPO}`}
              target="_blank"
              rel="noreferrer"
              className="hover:text-[var(--text)] hover:underline"
            >
              GitHub
            </a>
          </div>
        </div>
      </footer>
    </div>
  );
}
