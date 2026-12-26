import { useEffect, useMemo, useState } from "react";
import {
  ArrowRight,
  BookOpen,
  Check,
  Copy,
  Download,
  RotateCcw,
  Terminal,
  X,
} from "lucide-react";
import { DocsView } from "./components/DocsView";
import type { Lang } from "./docs/docsData";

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
const FALLBACK_VERSION = "7.0.0";
const FALLBACK_URL = `https://github.com/${REPO}/releases/latest`;

const THEMES: Array<{ id: SiteTheme; label: string; dot: string }> = [
  { id: "dark", label: "Graphite", dot: "#58a88a" },
  { id: "light", label: "Paper", dot: "#2d6a54" },
  { id: "gruvbox", label: "Gruvbox", dot: "#fe8019" },
  { id: "catppuccin", label: "Catppuccin", dot: "#89b4fa" },
  { id: "tokyo", label: "Tokyo", dot: "#7aa2f7" },
];

type OSKind = "mac-arm" | "mac-intel" | "windows" | "linux" | "android";

function detectOS(): OSKind {
  if (typeof navigator === "undefined") return "mac-arm";
  const ua = navigator.userAgent.toLowerCase();
  if (ua.includes("android")) return "android";
  if (ua.includes("win")) return "windows";
  if (ua.includes("linux")) return "linux";
  if (ua.includes("mac")) {
    const isIntel = ua.includes("intel") && !ua.includes("arm");
    return isIntel ? "mac-intel" : "mac-arm";
  }
  return "mac-arm";
}

function matchAsset(assets: ReleaseAsset[], os: OSKind): ReleaseAsset | undefined {
  const lower = (s: string) => s.toLowerCase();
  switch (os) {
    case "android":
      return (
        assets.find((a) => lower(a.name).endsWith(".apk") && lower(a.name).includes("arm64")) ??
        assets.find((a) => lower(a.name).endsWith(".apk"))
      );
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

function parseRoute(): { view: "home" | "docs"; slug: string } {
  if (typeof window === "undefined") return { view: "home", slug: "getting-started" };
  const h = window.location.hash || "";
  const m = h.match(/^#\/docs(?:\/([a-z0-9-]+))?/i);
  if (m) return { view: "docs", slug: m[1] || "getting-started" };
  return { view: "home", slug: "getting-started" };
}

function detectLang(): Lang {
  if (typeof navigator === "undefined") return "ru";
  return navigator.language.toLowerCase().startsWith("ru") ? "ru" : "en";
}

export function App() {
  const [lang, setLang] = useState<Lang>(detectLang);
  const [theme, setTheme] = useState<SiteTheme>("dark");
  const [route, setRoute] = useState(parseRoute);
  const [marks, setMarks] = useState<number[]>([4, 5, 4, 3, 4]);
  const [showRemark, setShowRemark] = useState(false);
  const [release, setRelease] = useState<ReleaseInfo | null>(null);
  const [allFilesOpen, setAllFilesOpen] = useState(false);
  const [copiedId, setCopiedId] = useState<string | null>(null);
  const [modeTab, setModeTab] = useState<"school" | "university" | "family">("school");
  const os = useMemo(() => detectOS(), []);
  const ru = lang === "ru";

  useEffect(() => {
    const onHash = () => setRoute(parseRoute());
    window.addEventListener("hashchange", onHash);
    return () => window.removeEventListener("hashchange", onHash);
  }, []);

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

  const navigateDocs = (slug = "getting-started") => {
    window.location.hash = `#/docs/${slug}`;
    setRoute({ view: "docs", slug });
  };

  const navigateHome = () => {
    window.location.hash = "";
    setRoute({ view: "home", slug: "getting-started" });
  };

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

  const version = release?.tag_name?.replace(/^v/, "") || FALLBACK_VERSION;
  const primaryAsset = release ? matchAsset(release.assets ?? [], os) : undefined;
  const primaryHref = primaryAsset?.browser_download_url || release?.html_url || FALLBACK_URL;

  const osLabel: Record<OSKind, string> = {
    "mac-arm": "macOS (Apple Silicon)",
    "mac-intel": "macOS (Intel)",
    windows: "Windows (x64)",
    linux: "Linux",
    android: "Android (.apk)",
  };

  const copyCmd = (id: string, cmd: string) => {
    void navigator.clipboard?.writeText(cmd);
    setCopiedId(id);
    setTimeout(() => setCopiedId(null), 1500);
  };

  const pkgCmds = [
    {
      id: "unix",
      label: ru ? "macOS / Linux (скрипт установки)" : "macOS / Linux (install script)",
      cmd: "curl -fsSL https://raw.githubusercontent.com/sipocheno/ediary/main/scripts/install.sh | bash",
    },
    {
      id: "win",
      label: "Windows (PowerShell)",
      cmd: "irm https://raw.githubusercontent.com/sipocheno/ediary/main/scripts/install.ps1 | iex",
    },
  ];

  const markColor = (m: number) => {
    if (m === 5) return { background: "var(--ok-soft)", color: "var(--ok)" };
    if (m === 4) return { background: "var(--accent-soft)", color: "var(--accent)" };
    if (m === 3) return { background: "var(--warn-soft)", color: "var(--warn)" };
    return { background: "var(--danger-soft)", color: "var(--danger)" };
  };

  return (
    <div className="min-h-screen">
      {/* Flat hairline header */}
      <header className="sticky top-0 z-30 border-b border-[var(--border)] bg-[var(--bg)]">
        <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-3 px-5 py-3">
          <div className="flex items-center gap-5">
            <button
              type="button"
              onClick={navigateHome}
              className="flex items-center gap-2 font-semibold tracking-tight"
            >
              <img src="./icon.svg" alt="ediary" className="h-6 w-6 rounded-md" />
              <span className="text-[15px]">ediary</span>
              <span className="rounded border border-[var(--border)] bg-[var(--surface)] px-1.5 py-0.5 font-mono text-[10px] text-[var(--muted)] tabular-nums">
                v{version}
              </span>
            </button>

            <nav className="flex items-center gap-1 text-xs">
              <button
                type="button"
                onClick={navigateHome}
                className={`rounded-md px-2.5 py-1.5 transition-colors ${
                  route.view === "home"
                    ? "bg-[var(--surface-2)] font-medium text-[var(--text)]"
                    : "text-[var(--muted)] hover:text-[var(--text)]"
                }`}
              >
                {ru ? "Обзор" : "Overview"}
              </button>
              <button
                type="button"
                onClick={() => navigateDocs(route.slug)}
                className={`inline-flex items-center gap-1.5 rounded-md px-2.5 py-1.5 transition-colors ${
                  route.view === "docs"
                    ? "bg-[var(--surface-2)] font-medium text-[var(--text)]"
                    : "text-[var(--muted)] hover:text-[var(--text)]"
                }`}
              >
                <BookOpen className="h-3.5 w-3.5" />
                {ru ? "Документация" : "Docs"}
              </button>
            </nav>
          </div>

          <div className="flex items-center gap-2">
            <div className="hidden items-center gap-0.5 rounded-md border border-[var(--border)] bg-[var(--surface)] p-0.5 sm:flex">
              {THEMES.map((t) => (
                <button
                  key={t.id}
                  type="button"
                  title={t.label}
                  onClick={() => setTheme(t.id)}
                  className={`flex h-6 items-center gap-1.5 rounded px-2 text-[11px] transition-colors ${
                    theme === t.id
                      ? "bg-[var(--surface-3)] font-medium text-[var(--text)]"
                      : "text-[var(--muted)] hover:text-[var(--text)]"
                  }`}
                >
                  <span className="h-2 w-2 rounded-full" style={{ background: t.dot }} />
                  <span className="hidden md:inline">{t.label}</span>
                </button>
              ))}
            </div>

            <button
              type="button"
              onClick={() => setLang(ru ? "en" : "ru")}
              className="h-7 rounded-md border border-[var(--border)] bg-[var(--surface)] px-2 font-mono text-[11px] hover:bg-[var(--surface-2)]"
            >
              {ru ? "EN" : "RU"}
            </button>

            <a
              href={`https://github.com/${REPO}`}
              target="_blank"
              rel="noreferrer"
              className="h-7 inline-flex items-center rounded-md border border-[var(--border)] bg-[var(--surface)] px-2.5 text-[11px] font-medium hover:bg-[var(--surface-2)]"
            >
              GitHub
            </a>
          </div>
        </div>
      </header>

      {route.view === "docs" ? (
        <DocsView
          lang={lang}
          slug={route.slug}
          onSelectSlug={navigateDocs}
          onBackHome={navigateHome}
        />
      ) : (
        <main className="mx-auto max-w-6xl space-y-20 px-5 py-12 sm:py-16">
          {/* Editorial Hero */}
          <section className="grid items-start gap-10 lg:grid-cols-12">
            <div className="space-y-6 lg:col-span-6">
              <div className="font-mono text-[11px] uppercase tracking-wider text-[var(--muted)]">
                {ru ? "Локальный учебный дневник · MIT · Без облаков" : "Local-first academic diary · MIT · Offline"}
              </div>

              <h1 className="text-4xl font-semibold leading-[1.08] tracking-[-0.03em] sm:text-5xl">
                {ru
                  ? "Спокойная замена тормозящим школьным порталам."
                  : "A calm, local replacement for slow school portals."}
              </h1>

              <p className="max-w-lg text-[15px] leading-relaxed text-[var(--muted)]">
                {ru
                  ? "Ваши оценки, ДЗ, фото с доски и расписание хранятся прямо на вашем компьютере. Работает в школе без интернета с телефона, поддерживает семьи с несколькими детьми и вузовскую БРС."
                  : "Grades, homework, chalkboard photos, and schedules live on your own computer. Works offline on your phone with a write queue, supports multi-child families and university BRS."}
              </p>

              <div className="flex flex-wrap items-center gap-2.5">
                <a
                  href={primaryHref}
                  className="inline-flex h-10 items-center gap-2 rounded-md px-4 text-sm font-medium transition-opacity hover:opacity-90"
                  style={{ background: "var(--accent)", color: "var(--accent-ink)" }}
                >
                  <Download className="h-4 w-4" />
                  <span>{ru ? `Скачать для ${osLabel[os]}` : `Download for ${osLabel[os]}`}</span>
                </a>
                <button
                  type="button"
                  onClick={() => navigateDocs("getting-started")}
                  className="inline-flex h-10 items-center gap-1.5 rounded-md border border-[var(--border-strong)] bg-[var(--surface)] px-4 text-sm font-medium hover:bg-[var(--surface-2)]"
                >
                  {ru ? "Открыть документацию" : "Read docs"}
                  <ArrowRight className="h-4 w-4 text-[var(--muted)]" />
                </button>
                <button
                  type="button"
                  onClick={() => setAllFilesOpen(true)}
                  className="h-10 px-2 text-xs text-[var(--muted)] underline-offset-4 hover:text-[var(--text)] hover:underline"
                >
                  {ru ? "Все платформы и пакеты" : "All platforms"}
                </button>
              </div>
            </div>

            {/* Clean flat interactive What-If ledger preview */}
            <div className="surface-panel overflow-hidden lg:col-span-6">
              <div className="flex items-center justify-between border-b border-[var(--border)] bg-[var(--surface-2)] px-4 py-2 text-xs">
                <span className="font-medium">{ru ? "Алгебра · 2 четверть" : "Algebra · Term 2"}</span>
                <button
                  type="button"
                  onClick={() => {
                    setMarks([4, 5, 4, 3, 4]);
                    setShowRemark(false);
                  }}
                  className="inline-flex items-center gap-1 text-[var(--muted)] hover:text-[var(--text)]"
                >
                  <RotateCcw className="h-3 w-3" />
                  {ru ? "Сброс" : "Reset"}
                </button>
              </div>

              <div className="space-y-5 p-5">
                <div className="flex items-baseline justify-between gap-4">
                  <div>
                    <div className="text-xs text-[var(--muted)]">
                      {ru ? "Средний балл (точные сотые)" : "Weighted average"}
                    </div>
                    <div className="mt-1 flex items-baseline gap-3">
                      <span className="text-4xl font-semibold tracking-tight tabular-nums">
                        {avg.toFixed(2)}
                      </span>
                      <span
                        className="rounded px-2 py-0.5 text-xs font-medium tabular-nums"
                        style={
                          avg >= 4.5
                            ? { background: "var(--ok-soft)", color: "var(--ok)" }
                            : { background: "var(--warn-soft)", color: "var(--warn)" }
                        }
                      >
                        {avg >= 4.5
                          ? ru ? "Выходит 5" : "Solid 5"
                          : ru ? `До 5 нужно ещё ${rescueNeeded}` : `${rescueNeeded} more 5s`}
                      </span>
                    </div>
                  </div>
                </div>

                <div className="flex flex-wrap items-center gap-1.5">
                  {marks.map((m, idx) => (
                    <span
                      key={idx}
                      className="inline-flex h-8 min-w-8 items-center justify-center rounded px-2 text-xs font-semibold tabular-nums"
                      style={markColor(m)}
                    >
                      {m}
                    </span>
                  ))}
                  <button
                    type="button"
                    onClick={() => setShowRemark((v) => !v)}
                    className="inline-flex h-8 min-w-8 items-center justify-center rounded px-2 text-xs font-semibold"
                    style={{ background: "var(--warn-soft)", color: "var(--warn)" }}
                    title={ru ? "Показать замечание" : "Inspect remark"}
                  >
                    !
                  </button>
                </div>

                {showRemark && (
                  <div
                    className="rounded-md border border-[var(--warn)]/30 px-3 py-2 text-xs"
                    style={{ background: "var(--warn-soft)" }}
                  >
                    <span className="font-semibold" style={{ color: "var(--warn)" }}>
                      {ru ? "Замечание (не влияет на средний): " : "Remark (excluded from average): "}
                    </span>
                    {ru ? "Забыл тетрадь для контрольных работ." : "Forgot test notebook."}
                  </div>
                )}

                <div className="flex flex-wrap items-center gap-2 border-t border-[var(--border)] pt-3.5 text-xs">
                  <span className="text-[var(--muted)]">{ru ? "Что если:" : "What if:"}</span>
                  {[5, 4, 3].map((m) => (
                    <button
                      key={m}
                      type="button"
                      onClick={() => setMarks((p) => [...p, m])}
                      className="rounded px-2.5 py-1 font-medium tabular-nums hover:opacity-85"
                      style={markColor(m)}
                    >
                      +{m}
                    </button>
                  ))}
                </div>
              </div>
            </div>
          </section>

          {/* Scenarios: School / University / Family */}
          <section className="space-y-4 border-t border-[var(--border)] pt-12">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <h2 className="text-xl font-semibold tracking-tight">
                {ru ? "Один инструмент для школы, вуза и семьи" : "One tool for school, university, and families"}
              </h2>
              <div className="flex rounded-md border border-[var(--border)] bg-[var(--surface)] p-0.5 text-xs">
                {(
                  [
                    ["school", ru ? "Школа" : "School"],
                    ["university", ru ? "Вуз / БРС" : "University"],
                    ["family", ru ? "Семья" : "Family"],
                  ] as const
                ).map(([id, label]) => (
                  <button
                    key={id}
                    type="button"
                    onClick={() => setModeTab(id)}
                    className={`rounded px-3 py-1 transition-colors ${
                      modeTab === id
                        ? "bg-[var(--surface-2)] font-medium text-[var(--text)]"
                        : "text-[var(--muted)] hover:text-[var(--text)]"
                    }`}
                  >
                    {label}
                  </button>
                ))}
              </div>
            </div>

            <div className="surface-panel p-5 text-sm leading-relaxed text-[var(--muted)]">
              {modeTab === "school" &&
                (ru
                  ? "Синхронизация с «Петербургским образованием», МЭШ / «Моей школой», а также бета-поддержка Дневник.ру, ЭлЖур и Сетевой Город. Четверти и триместры, изолированные замечания (!), печать ведомости без замечаний, калькулятор аттестата и медали, 15 пресетов ЕГЭ/ОГЭ."
                  : "Stable sync with Petersburg Education and MES/My School, plus beta adapters for Dnevnik.ru, ElJur, and NetCity. Isolated remarks (!), clean printable grade sheets, certificate/medal calculator, and 15 exam presets.")}
              {modeTab === "university" &&
                (ru
                  ? "100-балльная БРС с настраиваемыми порогами (60/75/90), типы аттестации (экзамен, зачёт, дифзачёт), контрольные точки (модули, лабораторные, коллоквиумы), прогресс допуска к сессии и учёт пересдач. Школьные разделы автоматически скрываются."
                  : "100-point BRS with customizable cutoffs (60/75/90), exam/pass-fail/graded-credit types, control points (modules, labs, colloquiums), admission bars, and retake counters. School-only sections stay hidden.")}
              {modeTab === "family" &&
                (ru
                  ? "Каждый ребёнок хранится в собственной изолированной базе profiles/*.db. Сводный экран «Семья» собирает общую ленту новых оценок и замечаний, ближайшие контрольные и риски по всем детям сразу."
                  : "Each student lives in an isolated profiles/*.db database. Family Overview aggregates recent grades, remarks, upcoming deadlines, and borderline risks across every child with 1-click switching.")}
            </div>
          </section>

          {/* Quick install scripts */}
          <section className="space-y-4 border-t border-[var(--border)] pt-12">
            <h2 className="text-xl font-semibold tracking-tight">
              {ru ? "Быстрая установка через скрипт" : "Quick install scripts"}
            </h2>
            <p className="text-sm text-[var(--muted)]">
              {ru
                ? "Готовые установщики (.dmg, .exe, .AppImage, .deb, .apk) публикуются напрямую в GitHub Releases. Скрипты ниже скачивают последний релиз (на macOS дополнительно снимают карантин Gatekeeper)."
                : "Prebuilt installers (.dmg, .exe, .AppImage, .deb, .apk) are distributed directly on GitHub Releases. These scripts fetch the latest release and automatically clear macOS Gatekeeper quarantine."}
            </p>
            <div className="grid gap-3 md:grid-cols-2">
              {pkgCmds.map((item) => (
                <div key={item.id} className="surface-panel overflow-hidden">
                  <div className="flex items-center justify-between border-b border-[var(--border)] bg-[var(--surface-2)] px-3.5 py-2 text-xs">
                    <span className="inline-flex items-center gap-1.5 font-medium">
                      <Terminal className="h-3.5 w-3.5 text-[var(--muted)]" />
                      {item.label}
                    </span>
                    <button
                      type="button"
                      onClick={() => copyCmd(item.id, item.cmd)}
                      className="inline-flex items-center gap-1 text-[11px] text-[var(--muted)] hover:text-[var(--text)]"
                    >
                      {copiedId === item.id ? <Check className="h-3 w-3 text-[var(--ok)]" /> : <Copy className="h-3 w-3" />}
                      {copiedId === item.id ? (ru ? "Скопировано" : "Copied") : ru ? "Копировать" : "Copy"}
                    </button>
                  </div>
                  <pre className="cmd-scroll overflow-x-auto px-4 py-2.5 font-mono text-xs text-[var(--text)]">
                    <code>{item.cmd}</code>
                  </pre>
                </div>
              ))}
            </div>
          </section>

          {/* Feature ledger */}
          <section className="border-t border-[var(--border)] pt-12">
            <h2 className="mb-4 text-xl font-semibold tracking-tight">
              {ru ? "Ключевые особенности v7.0" : "Key highlights in v7.0"}
            </h2>
            <div className="surface-panel divide-y divide-[var(--border)] text-sm">
              {[
                [
                  ru ? "Фото доски → текст и подзадачи" : "Chalkboard OCR & smart subtasks",
                  ru
                    ? "Двухпроходный локальный OCR с автоинверсией тёмных досок (Apple Vision Rev.3 / WinRT / Tesseract) и склейкой строк."
                    : "Dual-pass offline OCR with dark-board inversion (Apple Vision Rev.3 / WinRT / Tesseract) and line merging.",
                ],
                [
                  ru ? "Офлайн-PWA с очередью Outbox" : "Offline-first PWA Outbox",
                  ru
                    ? "Отметка ДЗ, заметки и фото сохраняются в IndexedDB в школе без сети и синхронизируются дома."
                    : "Queue homework toggles, notes, and compressed board photos offline in IndexedDB and sync when home.",
                ],
                [
                  ru ? "Простые уведомления (Web Push)" : "Native Web Push (VAPID)",
                  ru
                    ? "Пуш-уведомления на телефоне в одну кнопку без @BotFather (Telegram-бот остаётся опцией)."
                    : "One-click push alerts directly in the PWA without Telegram bot setup.",
                ],
                [
                  ru ? "Шифрование secrets.json и Safe Mode" : "Encrypted secrets & Safe Mode",
                  ru
                    ? "Argon2id + AES-256-GCM при включённом PIN, санитизированные crash-логи и восстановление после сбоев."
                    : "Argon2id + AES-256-GCM when PIN is enabled, redacted crash reports, and automatic Safe Mode.",
                ],
              ].map(([title, desc]) => (
                <div key={title} className="grid gap-1 px-5 py-3.5 sm:grid-cols-12 sm:gap-4">
                  <div className="font-medium sm:col-span-4">{title}</div>
                  <div className="text-[var(--muted)] sm:col-span-8">{desc}</div>
                </div>
              ))}
            </div>
          </section>
        </main>
      )}

      <footer className="mt-16 border-t border-[var(--border)] py-8 text-xs text-[var(--muted)]">
        <div className="mx-auto flex max-w-6xl flex-wrap items-center justify-between gap-4 px-5">
          <span>ediary v{version} · MIT License · {ru ? "Независимый open-source проект" : "Independent open-source project"}</span>
          <div className="flex items-center gap-4">
            <button type="button" onClick={() => navigateDocs("getting-started")} className="hover:text-[var(--text)]">
              {ru ? "Документация" : "Docs"}
            </button>
            <a href={`https://github.com/${REPO}/blob/main/SECURITY.md`} target="_blank" rel="noreferrer" className="hover:text-[var(--text)]">
              SECURITY.md
            </a>
            <a href={`https://github.com/${REPO}/releases`} target="_blank" rel="noreferrer" className="hover:text-[var(--text)]">
              Releases
            </a>
          </div>
        </div>
      </footer>

      {allFilesOpen && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/55 p-4"
          onMouseDown={(e) => {
            if (e.target === e.currentTarget) setAllFilesOpen(false);
          }}
        >
          <div className="surface-panel max-h-[80vh] w-full max-w-xl overflow-y-auto p-5">
            <div className="mb-3 flex items-center justify-between">
              <h3 className="text-base font-semibold">{ru ? "Все загрузки" : "All downloads"}</h3>
              <button type="button" onClick={() => setAllFilesOpen(false)} className="text-[var(--muted)] hover:text-[var(--text)]">
                <X className="h-4 w-4" />
              </button>
            </div>
            <div className="divide-y divide-[var(--border)] text-xs">
              {(release?.assets ?? []).map((a) => (
                <a
                  key={a.name}
                  href={a.browser_download_url}
                  className="flex items-center justify-between py-2.5 hover:text-[var(--accent)]"
                >
                  <span className="truncate font-mono">{a.name}</span>
                  <span className="ml-3 shrink-0 text-[var(--muted)] tabular-nums">
                    {(a.size / (1024 * 1024)).toFixed(1)} MB
                  </span>
                </a>
              ))}
              {(!release || release.assets.length === 0) && (
                <a
                  href={FALLBACK_URL}
                  target="_blank"
                  rel="noreferrer"
                  className="block py-3 text-[var(--accent)] hover:underline"
                >
                  {ru ? "Открыть страницу GitHub Releases →" : "Open GitHub Releases →"}
                </a>
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
