import { useEffect, useMemo, useState } from "react";
import {
  Award,
  BookOpen,
  CalendarDays,
  Check,
  ChevronDown,
  Copy,
  Download,
  ExternalLink,
  EyeOff,
  HardDrive,
  Laptop,
  Layers,
  Paperclip,
  RotateCcw,
  ShieldCheck,
  Smartphone,
  Sparkles,
  Timer,
  Users,
  Zap,
} from "lucide-react";

type Lang = "ru" | "en";
type SiteTheme = "light" | "dark" | "gruvbox" | "catppuccin" | "tokyo";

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
const FALLBACK_VERSION = "6.2.1";
const FALLBACK_URL = `https://github.com/${REPO}/releases/latest`;

const THEMES: Array<{ id: SiteTheme; label: string; dot: string }> = [
  { id: "light", label: "Light", dot: "#2563eb" },
  { id: "dark", label: "Dark", dot: "#60a5fa" },
  { id: "gruvbox", label: "Gruvbox", dot: "#fabd2f" },
  { id: "catppuccin", label: "Catppuccin", dot: "#89b4fa" },
  { id: "tokyo", label: "Tokyo Night", dot: "#7aa2f7" },
];

type OSKind = "mac-arm" | "mac-intel" | "windows" | "linux";

function detectOS(): OSKind {
  if (typeof navigator === "undefined") return "mac-arm";
  const ua = navigator.userAgent.toLowerCase();
  if (ua.includes("win")) return "windows";
  if (ua.includes("linux") && !ua.includes("android")) return "linux";
  if (ua.includes("mac")) {
    // Check WebGL renderer heuristic only lightly; default to Apple Silicon.
    const isIntel = ua.includes("intel") && !ua.includes("arm");
    return isIntel ? "mac-intel" : "mac-arm";
  }
  return "mac-arm";
}

function matchAsset(assets: ReleaseAsset[], os: OSKind): ReleaseAsset | undefined {
  const lower = (s: string) => s.toLowerCase();
  switch (os) {
    case "mac-arm":
      return assets.find((a) => lower(a.name).endsWith(".dmg") && lower(a.name).includes("arm64"))
        ?? assets.find((a) => lower(a.name).endsWith(".dmg"));
    case "mac-intel":
      return assets.find((a) => lower(a.name).endsWith(".dmg") && (lower(a.name).includes("amd64") || lower(a.name).includes("x64")))
        ?? assets.find((a) => lower(a.name).endsWith(".dmg"));
    case "windows":
      return assets.find((a) => lower(a.name).includes("setup") && lower(a.name).endsWith(".exe"))
        ?? assets.find((a) => lower(a.name).endsWith(".exe") && !lower(a.name).includes("cli"));
    case "linux":
      return assets.find((a) => lower(a.name).endsWith(".appimage"))
        ?? assets.find((a) => lower(a.name).endsWith(".deb"));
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
  const [theme, setTheme] = useState<SiteTheme>("light");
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
    "mac-arm": ru ? "macOS (Apple Silicon)" : "macOS (Apple Silicon)",
    "mac-intel": ru ? "macOS (Intel)" : "macOS (Intel)",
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
    if (m === 4) return { background: "rgba(37,99,235,0.13)", color: "var(--accent)" };
    if (m === 3) return { background: "var(--warn-soft)", color: "var(--warn)" };
    return { background: "var(--danger-soft)", color: "var(--danger)" };
  };

  const simpleTabs = ru
    ? ["Обзор", "Оценки", "ДЗ", "Расписание", "Замечания"]
    : ["Overview", "Grades", "Homework", "Schedule", "Remarks"];
  const advTabs = ru
    ? ["Аналитика", "Аттестат и медаль", "План 7 дней", "Фокус", "ЕГЭ / ОГЭ", "Карточки SM-2"]
    : ["Analytics", "Certificate & Medal", "7-day Plan", "Focus", "Exams", "SM-2 Cards"];

  return (
    <div className="min-h-screen">
      {/* Top Bar */}
      <header className="sticky top-0 z-30 border-b border-[var(--border)] bg-[var(--bg)]/85 backdrop-blur-md">
        <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-3 px-5 py-3.5">
          <a href="#top" className="flex items-center gap-2.5 font-bold tracking-tight">
            <img src="./icon.svg" alt="ediary" className="h-8 w-8 rounded-lg shadow-sm" />
            <span className="text-lg">ediary</span>
            <span className="rounded-full bg-[var(--surface-2)] px-2 py-0.5 text-[11px] font-medium text-[var(--muted)] tabular-nums">
              v{version}
            </span>
          </a>

          <div className="flex flex-wrap items-center gap-2">
            {/* Live Theme Switcher */}
            <div
              className="flex items-center gap-1 rounded-full border border-[var(--border)] bg-[var(--surface)] p-1"
              aria-label={ru ? "Выбор темы" : "Theme switcher"}
            >
              {THEMES.map((t) => (
                <button
                  key={t.id}
                  type="button"
                  title={t.label}
                  onClick={() => setTheme(t.id)}
                  className={`flex h-6 items-center gap-1.5 rounded-full px-2 text-[11px] font-medium transition-colors ${
                    theme === t.id
                      ? "bg-[var(--surface-2)] text-[var(--text)]"
                      : "text-[var(--muted)] hover:text-[var(--text)]"
                  }`}
                >
                  <span
                    className="h-2.5 w-2.5 rounded-full border border-black/15"
                    style={{ background: t.dot }}
                  />
                  <span className="hidden sm:inline">{t.label}</span>
                </button>
              ))}
            </div>

            <button
              type="button"
              onClick={() => setLang(ru ? "en" : "ru")}
              className="rounded-full border border-[var(--border)] bg-[var(--surface)] px-3 py-1.5 text-xs font-semibold hover:bg-[var(--surface-2)]"
            >
              {ru ? "EN" : "RU"}
            </button>

            <a
              href={`https://github.com/${REPO}`}
              target="_blank"
              rel="noreferrer"
              className="flex items-center gap-1.5 rounded-full border border-[var(--border)] bg-[var(--surface)] px-3 py-1.5 text-xs font-medium hover:bg-[var(--surface-2)]"
            >
              <svg viewBox="0 0 24 24" className="h-3.5 w-3.5 fill-current" aria-hidden="true">
                <path d="M12 .5C5.65.5.5 5.65.5 12c0 5.08 3.29 9.39 7.86 10.91.57.11.78-.25.78-.55v-2.16c-3.2.7-3.87-1.36-3.87-1.36-.52-1.33-1.28-1.68-1.28-1.68-1.04-.71.08-.7.08-.7 1.15.08 1.76 1.18 1.76 1.18 1.02 1.75 2.68 1.24 3.34.95.1-.74.4-1.24.72-1.53-2.55-.29-5.23-1.28-5.23-5.68 0-1.25.45-2.28 1.18-3.08-.12-.29-.51-1.46.11-3.04 0 0 .97-.31 3.16 1.18a10.9 10.9 0 0 1 5.76 0c2.19-1.49 3.16-1.18 3.16-1.18.62 1.58.23 2.75.11 3.04.73.8 1.18 1.83 1.18 3.08 0 4.41-2.69 5.39-5.25 5.67.41.35.78 1.05.78 2.12v3.14c0 .3.21.66.79.55C20.21 21.39 23.5 17.08 23.5 12 23.5 5.65 18.35.5 12 .5Z" />
              </svg>
              <span className="hidden sm:inline">GitHub</span>
            </a>
          </div>
        </div>
      </header>

      <main id="top" className="mx-auto max-w-6xl space-y-20 px-5 py-12 sm:py-16">
        {/* Hero */}
        <section className="grid items-center gap-10 lg:grid-cols-12">
          <div className="space-y-6 lg:col-span-6">
            <div className="inline-flex items-center gap-2 rounded-full border border-[var(--border)] bg-[var(--surface)] px-3.5 py-1.5 text-xs font-medium text-[var(--muted)]">
              <span className="h-2 w-2 rounded-full bg-[var(--bookmark)]" />
              {ru
                ? "100% локально • без облаков • открытый код MIT"
                : "100% local • zero cloud • MIT open source"}
            </div>

            <h1 className="text-4xl font-extrabold leading-[1.08] tracking-tight sm:text-5xl">
              {ru ? (
                <>
                  Школьный дневник,{" "}
                  <span style={{ color: "var(--accent)" }}>с которым спокойно</span>
                </>
              ) : (
                <>
                  A school diary{" "}
                  <span style={{ color: "var(--accent)" }}>that feels calm</span>
                </>
              )}
            </h1>

            <p className="max-w-xl text-base leading-relaxed text-[var(--muted)] sm:text-lg">
              {ru
                ? "Оценки, честный калькулятор «Что если», ДЗ с картинками по Cmd+V, расписание, аттестат с медалью и офлайн-доступ с телефона — в одном быстром приложении для macOS, Windows и Linux."
                : "Grades, an honest What-If calculator, homework with Cmd+V image paste, schedule, certificate & medal tracker, and offline phone PWA — all in one fast desktop app."}
            </p>

            {/* Smart 1-click Download */}
            <div className="space-y-3">
              <div className="flex flex-wrap items-center gap-3">
                <a
                  href={primaryHref}
                  className="inline-flex items-center gap-2.5 rounded-2xl px-6 py-3.5 text-sm font-semibold text-white shadow-lg transition-transform hover:-translate-y-0.5"
                  style={{
                    background: "linear-gradient(135deg, var(--accent), var(--accent-2))",
                  }}
                >
                  <Download className="h-4 w-4" />
                  <span>
                    {ru ? "Скачать для" : "Download for"} {osLabel[os]}
                  </span>
                  {primaryAsset?.size ? (
                    <span className="rounded-lg bg-white/20 px-2 py-0.5 text-[11px] tabular-nums">
                      {fmtSize(primaryAsset.size)}
                    </span>
                  ) : null}
                </a>
                <button
                  type="button"
                  onClick={() => setAllFilesOpen((v) => !v)}
                  className="inline-flex items-center gap-1.5 rounded-2xl border border-[var(--border)] bg-[var(--surface)] px-4 py-3.5 text-sm font-medium hover:bg-[var(--surface-2)]"
                >
                  {ru ? "Все платформы и CLI" : "All platforms & CLI"}
                  <ChevronDown
                    className={`h-4 w-4 transition-transform ${allFilesOpen ? "rotate-180" : ""}`}
                  />
                </button>
              </div>

              {allFilesOpen && (
                <div className="paper-card p-4 text-xs">
                  {release?.assets?.length ? (
                    <div className="grid gap-1.5 sm:grid-cols-2">
                      {release.assets.map((a) => (
                        <a
                          key={a.name}
                          href={a.browser_download_url}
                          className="flex items-center justify-between rounded-xl px-3 py-2 hover:bg-[var(--surface-2)]"
                        >
                          <span className="truncate font-mono">{a.name}</span>
                          <span className="ml-2 shrink-0 text-[var(--muted)] tabular-nums">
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
                      className="inline-flex items-center gap-1.5 font-medium hover:underline"
                      style={{ color: "var(--accent)" }}
                    >
                      {ru ? "Открыть все файлы релиза на GitHub" : "Open all release assets on GitHub"}
                      <ExternalLink className="h-3.5 w-3.5" />
                    </a>
                  )}
                </div>
              )}
            </div>
          </div>

          {/* Live Interactive Hero Window Mockup */}
          <div className="lg:col-span-6">
            <div className="paper-card relative overflow-hidden">
              <div className="bookmark-ribbon absolute right-7 top-0 h-8 w-5 rounded-b-md shadow-sm" />
              {/* macOS Window Chrome */}
              <div className="flex items-center justify-between border-b border-[var(--border)] bg-[var(--surface-2)]/70 px-4 py-3">
                <div className="flex items-center gap-1.5">
                  <span className="h-3 w-3 rounded-full bg-[#ff5f57]" />
                  <span className="h-3 w-3 rounded-full bg-[#febc2e]" />
                  <span className="h-3 w-3 rounded-full bg-[#28c840]" />
                </div>
                <span className="text-xs font-medium text-[var(--muted)]">
                  {ru ? "Алгебра • Попробуйте нажать!" : "Algebra • Try clicking!"}
                </span>
                <span className="w-10" />
              </div>

              <div className="space-y-5 p-5 sm:p-6">
                <div className="flex flex-wrap items-end justify-between gap-4">
                  <div>
                    <div className="text-xs font-medium text-[var(--muted)]">
                      {ru ? "Средний балл (интерактивно)" : "Average grade (live)"}
                    </div>
                    <div className="mt-1 flex items-baseline gap-2.5">
                      <span className="text-5xl font-extrabold tracking-tight tabular-nums">
                        {avg.toFixed(2)}
                      </span>
                      <span
                        className="rounded-full px-2.5 py-1 text-xs font-semibold tabular-nums"
                        style={
                          avg >= 4.5
                            ? { background: "var(--ok-soft)", color: "var(--ok)" }
                            : { background: "var(--warn-soft)", color: "var(--warn)" }
                        }
                      >
                        {avg >= 4.5
                          ? ru
                            ? "Выходит 5 🎉"
                            : "Solid 5 🎉"
                          : ru
                            ? `До «5» нужно ${rescueNeeded} пят.`
                            : `${rescueNeeded} more 5s for an A`}
                      </span>
                    </div>
                  </div>
                  <button
                    type="button"
                    onClick={() => {
                      setMarks([4, 5, 4, 3, 4]);
                      setShowRemark(false);
                    }}
                    className="inline-flex items-center gap-1 rounded-xl border border-[var(--border)] px-2.5 py-1.5 text-xs text-[var(--muted)] hover:bg-[var(--surface-2)] hover:text-[var(--text)]"
                  >
                    <RotateCcw className="h-3 w-3" />
                    {ru ? "Сбросить" : "Reset"}
                  </button>
                </div>

                {/* Period Rescue Progress */}
                <div className="space-y-1.5">
                  <div className="flex justify-between text-[11px] font-medium text-[var(--muted)]">
                    <span>{ru ? "Шкала «Спасение четверти»" : "Period Rescue bar"}</span>
                    <span className="tabular-nums">{ru ? "Цель: 4.50" : "Goal: 4.50"}</span>
                  </div>
                  <div className="relative h-2.5 overflow-hidden rounded-full bg-[var(--surface-2)]">
                    <div
                      className="h-full rounded-full transition-all duration-300"
                      style={{
                        width: `${progressPct}%`,
                        background: avg >= 4.5 ? "var(--ok)" : "linear-gradient(90deg, var(--accent), var(--accent-2))",
                      }}
                    />
                    <span
                      className="absolute top-0 h-full w-0.5 bg-[var(--bookmark)]"
                      style={{ left: `${((4.5 - 2) / 3) * 100}%` }}
                      title="4.50"
                    />
                  </div>
                </div>

                {/* Grade Pills + Remark ! */}
                <div className="flex flex-wrap items-center gap-2">
                  {marks.map((m, idx) => (
                    <span
                      key={idx}
                      className="inline-flex h-8 min-w-8 items-center justify-center rounded-xl px-2.5 text-sm font-bold tabular-nums"
                      style={gradeBadgeStyle(m)}
                    >
                      {m}
                    </span>
                  ))}
                  <button
                    type="button"
                    onClick={() => setShowRemark((v) => !v)}
                    className="inline-flex h-8 min-w-8 cursor-pointer items-center justify-center rounded-xl px-2.5 text-sm font-bold transition-transform hover:scale-105"
                    style={{ background: "var(--warn-soft)", color: "var(--warn)" }}
                    title={ru ? "Нажмите, чтобы прочитать замечание" : "Click to inspect remark"}
                  >
                    !
                  </button>
                </div>

                {showRemark && (
                  <div
                    className="rounded-xl border border-[var(--warn)]/35 p-3 text-xs leading-relaxed"
                    style={{ background: "var(--warn-soft)" }}
                  >
                    <div className="font-semibold" style={{ color: "var(--warn)" }}>
                      {ru
                        ? "Замечание • НЕ влияет на средний балл"
                        : "Remark • Does NOT affect average"}
                    </div>
                    <p className="mt-0.5 text-[var(--text)]">
                      {ru
                        ? "Забыл тетрадь для контрольных работ на уроке «Логарифмы»."
                        : "Forgot test notebook during the Logarithms lesson."}
                    </p>
                  </div>
                )}

                {/* Interactive What-If Buttons */}
                <div className="flex flex-wrap items-center gap-2 border-t border-[var(--border)] pt-4">
                  <span className="mr-1 text-xs font-medium text-[var(--muted)]">
                    {ru ? "Добавить «Что если»:" : "Try What-If:"}
                  </span>
                  {[5, 4, 3].map((m) => (
                    <button
                      key={m}
                      type="button"
                      onClick={() => setMarks((prev) => [...prev, m])}
                      className="rounded-xl px-3.5 py-1.5 text-xs font-bold tabular-nums transition-transform hover:-translate-y-0.5 active:translate-y-0"
                      style={gradeBadgeStyle(m)}
                    >
                      +{m}
                    </button>
                  ))}
                  <button
                    type="button"
                    onClick={() => setShowRemark(true)}
                    className="rounded-xl px-3.5 py-1.5 text-xs font-bold transition-transform hover:-translate-y-0.5 active:translate-y-0"
                    style={{ background: "var(--warn-soft)", color: "var(--warn)" }}
                  >
                    !
                  </button>
                </div>
              </div>
            </div>
          </div>
        </section>

        {/* Simple ↔ Advanced Mode Interactive Toggle */}
        <section className="paper-card p-6 sm:p-8">
          <div className="flex flex-wrap items-center justify-between gap-4">
            <div className="space-y-1">
              <h2 className="text-2xl font-bold tracking-tight">
                {ru ? "Простой по умолчанию, мощный по желанию" : "Simple by default, deep when you want it"}
              </h2>
              <p className="text-sm text-[var(--muted)]">
                {ru
                  ? "Переключите тумблер — посмотрите, как интерфейс подстраивается под ученика или олимпиадника."
                  : "Flip the switch to see how ediary grows from a calm diary into a full study planner."}
              </p>
            </div>
            <div className="flex rounded-full border border-[var(--border)] bg-[var(--surface-2)] p-1 text-xs font-semibold">
              <button
                type="button"
                onClick={() => setAdvanced(false)}
                className={`rounded-full px-4 py-1.5 transition-colors ${
                  !advanced ? "bg-[var(--surface)] shadow-sm text-[var(--text)]" : "text-[var(--muted)]"
                }`}
              >
                {ru ? "Простой режим" : "Simple Mode"}
              </button>
              <button
                type="button"
                onClick={() => setAdvanced(true)}
                className={`rounded-full px-4 py-1.5 transition-colors ${
                  advanced ? "bg-[var(--surface)] shadow-sm text-[var(--text)]" : "text-[var(--muted)]"
                }`}
              >
                {ru ? "Расширенный" : "Advanced Mode"}
              </button>
            </div>
          </div>

          <div className="mt-6 flex flex-wrap gap-2">
            {simpleTabs.map((t) => (
              <span
                key={t}
                className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border)] bg-[var(--surface-2)]/70 px-3.5 py-2 text-sm font-medium"
              >
                <Check className="h-3.5 w-3.5" style={{ color: "var(--ok)" }} />
                {t}
              </span>
            ))}
            {advanced &&
              advTabs.map((t) => (
                <span
                  key={t}
                  className="inline-flex items-center gap-1.5 rounded-xl px-3.5 py-2 text-sm font-semibold"
                  style={{ background: "rgba(37,99,235,0.12)", color: "var(--accent)" }}
                >
                  <Sparkles className="h-3.5 w-3.5" />
                  {t}
                </span>
              ))}
          </div>
        </section>

        {/* Bento Feature Grid */}
        <section className="space-y-6">
          <h2 className="text-3xl font-bold tracking-tight">
            {ru ? "Всё для учёбы — без лишнего шума" : "Everything for school — zero clutter"}
          </h2>
          <div className="grid gap-4 md:grid-cols-3">
            {[
              {
                icon: HardDrive,
                title: ru ? "100% локально на вашем ПК" : "100% local on your computer",
                desc: ru
                  ? "Нет сторонних серверов и подписок. Все оценки и ДЗ живут в вашем файле, а переезд на новый ПК — один переносной архив."
                  : "No third-party servers or subscriptions. Move everything to a new computer in a single checksummed archive.",
                wide: true,
              },
              {
                icon: Smartphone,
                title: ru ? "Офлайн-PWA для телефона" : "Offline phone PWA",
                desc: ru
                  ? "Откройте по QR-коду дома — в школе расписание, оценки и ДЗ работают мгновенно даже без интернета."
                  : "Open via QR code at home; view schedule, grades, and homework offline at school.",
              },
              {
                icon: Paperclip,
                title: ru ? "Скриншоты в ДЗ по Cmd+V" : "Cmd+V screenshots in HW",
                desc: ru
                  ? "Вставляйте картинки из буфера или перетаскивайте файлы прямо на карточку задания — они хранятся офлайн."
                  : "Paste clipboard images or drag-and-drop files onto homework cards for offline preview.",
              },
              {
                icon: Award,
                title: ru ? "Аттестат и медаль (9 / 11 класс)" : "Certificate & Medal calc",
                desc: ru
                  ? "Автоматический расчёт итоговых оценок и проверка условий на Золотую и Серебряную медаль с режимом «Что если»."
                  : "Automatic final grades calculation and Gold/Silver medal eligibility with What-If modeling.",
              },
              {
                icon: CalendarDays,
                title: ru ? "Мои занятия" : "My Activities",
                desc: ru
                  ? "Репетиторы, кружки и тренировки живут отдельно от школьного расписания и учитываются в плане на неделю."
                  : "Tutors, clubs, and workouts stay separate from school sync and reserve slots in your weekly plan.",
              },
              {
                icon: EyeOff,
                title: ru ? "Приватность и PIN" : "Privacy mode & PIN",
                desc: ru
                  ? "Одна кнопка размывает оценки в окне, уведомлениях и трее. Опциональный PIN защитит дневник на общем ПК."
                  : "One click blurs grades in the window, notifications, and tray. Optional PIN with recovery code.",
              },
              {
                icon: Users,
                title: ru ? "Мультипрофиль" : "Multi-profile",
                desc: ru
                  ? "Удобно для родителей с несколькими детьми: у каждого ученика своя изолированная база и свои темы."
                  : "Great for parents with multiple children — each student gets an isolated local database.",
              },
              {
                icon: Zap,
                title: ru ? "Быстрый захват" : "Quick Capture",
                desc: ru
                  ? "Глобальный хоткей Cmd/Ctrl+Shift+E открывает мини-окно поверх программ, чтобы записать ДЗ за 3 секунды."
                  : "Press Cmd/Ctrl+Shift+E anywhere to capture homework or notes in three seconds.",
              },
              {
                icon: Timer,
                title: ru ? "Фокус, карточки и ЕГЭ/ОГЭ" : "Focus, SM-2 & Exam prep",
                desc: ru
                  ? "Помодоро-таймер, интервальное повторение SM-2/FSRS-6 и встроенные пресеты 10 ЕГЭ + 5 ОГЭ."
                  : "Pomodoro timer, SM-2/FSRS-6 flashcards, and 15 built-in exam presets.",
              },
            ].map((f) => {
              const Icon = f.icon;
              return (
                <div
                  key={f.title}
                  className={`paper-card space-y-2.5 p-5 ${f.wide ? "md:col-span-2" : ""}`}
                >
                  <div
                    className="inline-flex h-10 w-10 items-center justify-center rounded-xl"
                    style={{ background: "rgba(37,99,235,0.12)", color: "var(--accent)" }}
                  >
                    <Icon className="h-5 w-5" />
                  </div>
                  <h3 className="text-base font-bold">{f.title}</h3>
                  <p className="text-sm leading-relaxed text-[var(--muted)]">{f.desc}</p>
                </div>
              );
            })}
          </div>
        </section>

        {/* Supported Portals */}
        <section className="space-y-5">
          <div className="flex items-center gap-2">
            <BookOpen className="h-5 w-5" style={{ color: "var(--accent)" }} />
            <h2 className="text-2xl font-bold tracking-tight">
              {ru ? "Поддерживаемые школьные порталы" : "Supported school portals"}
            </h2>
          </div>
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-5">
            {[
              { name: ru ? "Петербургское образование" : "St. Petersburg Diary", url: "dnevnik2.petersburgedu.ru", beta: false },
              { name: ru ? "Моя школа / МЭШ" : "MES / Moscow School", url: "school.mos.ru • mosreg.ru", beta: false },
              { name: ru ? "Дневник.ру" : "Dnevnik.ru", url: "dnevnik.ru", beta: true },
              { name: ru ? "ЭлЖур" : "Eljur", url: "eljur.ru", beta: true },
              { name: ru ? "Сетевой Город" : "NetCity", url: "netcity / egov66", beta: true },
            ].map((p) => (
              <div key={p.name} className="paper-card flex flex-col justify-between gap-2 p-4">
                <div className="flex items-start justify-between gap-2">
                  <span className="text-sm font-bold leading-snug">{p.name}</span>
                  <span
                    className="shrink-0 rounded-full px-2 py-0.5 text-[10px] font-semibold"
                    style={
                      p.beta
                        ? { background: "var(--warn-soft)", color: "var(--warn)" }
                        : { background: "var(--ok-soft)", color: "var(--ok)" }
                    }
                  >
                    {p.beta ? (ru ? "Бета" : "Beta") : ru ? "Стабильно" : "Stable"}
                  </span>
                </div>
                <span className="truncate font-mono text-[11px] text-[var(--muted)]">{p.url}</span>
              </div>
            ))}
          </div>
        </section>

        {/* First launch without surprises */}
        <section className="space-y-5">
          <div className="flex items-center gap-2">
            <ShieldCheck className="h-5 w-5" style={{ color: "var(--ok)" }} />
            <h2 className="text-2xl font-bold tracking-tight">
              {ru ? "Первый запуск без сюрпризов" : "First launch without surprises"}
            </h2>
          </div>
          <div className="grid gap-4 md:grid-cols-2">
            <div className="paper-card space-y-3 p-5">
              <div className="flex items-center gap-2 font-bold">
                <Laptop className="h-4 w-4" style={{ color: "var(--accent)" }} />
                macOS (Gatekeeper)
              </div>
              <ol className="list-decimal space-y-1.5 pl-4 text-xs leading-relaxed text-[var(--muted)]">
                <li>
                  {ru
                    ? "Откройте .dmg и перетащите ediary в папку «Программы»."
                    : "Open the .dmg and drag ediary to Applications."}
                </li>
                <li>
                  {ru
                    ? "Если macOS спросит про неизвестного разработчика — нажмите правой кнопкой на ediary → «Открыть», либо установите через команду ниже (она снимает карантин автоматически):"
                    : "If Gatekeeper warns about an unidentified developer, right-click ediary → Open, or install using the command below:"}
                </li>
              </ol>
              <div className="flex items-center gap-2 rounded-xl bg-[var(--surface-2)] p-2.5">
                <code className="flex-1 overflow-x-auto font-mono text-[11px]">{macCmd}</code>
                <button
                  type="button"
                  className="shrink-0 rounded-lg p-1.5 hover:bg-[var(--surface)]"
                  onClick={() => copyText("mac", macCmd)}
                  aria-label="Copy macOS install command"
                >
                  {copiedCmd === "mac" ? <Check className="h-3.5 w-3.5" style={{ color: "var(--ok)" }} /> : <Copy className="h-3.5 w-3.5" />}
                </button>
              </div>
            </div>

            <div className="paper-card space-y-3 p-5">
              <div className="flex items-center gap-2 font-bold">
                <Layers className="h-4 w-4" style={{ color: "var(--accent)" }} />
                Windows (SmartScreen)
              </div>
              <ol className="list-decimal space-y-1.5 pl-4 text-xs leading-relaxed text-[var(--muted)]">
                <li>
                  {ru
                    ? "Запустите установщик ediary-setup.exe."
                    : "Run the ediary-setup.exe installer."}
                </li>
                <li>
                  {ru
                    ? "Если появится окно SmartScreen — нажмите «Подробнее» → «Выполнить в любом случае», либо используйте быструю команду PowerShell:"
                    : "If SmartScreen appears, click “More info” → “Run anyway”, or run the PowerShell helper:"}
                </li>
              </ol>
              <div className="flex items-center gap-2 rounded-xl bg-[var(--surface-2)] p-2.5">
                <code className="flex-1 overflow-x-auto font-mono text-[11px]">{winCmd}</code>
                <button
                  type="button"
                  className="shrink-0 rounded-lg p-1.5 hover:bg-[var(--surface)]"
                  onClick={() => copyText("win", winCmd)}
                  aria-label="Copy Windows install command"
                >
                  {copiedCmd === "win" ? <Check className="h-3.5 w-3.5" style={{ color: "var(--ok)" }} /> : <Copy className="h-3.5 w-3.5" />}
                </button>
              </div>
            </div>
          </div>
        </section>
      </main>

      <footer className="mt-16 border-t border-[var(--border)]">
        <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-4 px-5 py-8 text-xs text-[var(--muted)]">
          <div className="flex items-center gap-2">
            <img src="./icon.svg" alt="ediary" className="h-5 w-5 rounded" />
            <span>
              ediary v{version} • MIT License • {ru ? "Сделано для школьников и родителей" : "Made for students and parents"}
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
