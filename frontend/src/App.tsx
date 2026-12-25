import { Component, useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import {
  BarChart3,
  BookMarked,
  CalendarDays,
  CalendarRange,
  CheckSquare,
  ClipboardList,
  GraduationCap,
  History,
  Home,
  Layers,
  RefreshCw,
  Search,
  Settings,
  Sparkles,
  Timer,
} from "lucide-react";
import {
  api,
  bootstrapHashAuth,
  type AppInfo,
  type ProviderAccount,
} from "./api/client";
import { MESSAGES, type Lang } from "./i18n/catalog";
import { applyTheme } from "./themes/themes";
import { CommandPalette, type PaletteItem } from "./components/CommandPalette";
import { ToastStack, type ToastItem } from "./components/Modal";
import { Onboarding } from "./components/Onboarding";
import { OverviewView, type RadarItem, type SummaryPayload } from "./views/OverviewView";
import {
  GradesView,
  type FinalGradeItem,
  type PeriodMeta,
  type RemarkItem,
} from "./views/GradesView";
import { HomeworkView, type HomeworkItem } from "./views/HomeworkView";
import { ScheduleView, type LessonItem } from "./views/ScheduleView";
import { SettingsView } from "./views/SettingsView";
import { AdvancedView } from "./views/AdvancedViews";
import type { GradeItem } from "./utils/grades";

type TabId =
  | "overview"
  | "grades"
  | "homework"
  | "schedule"
  | "settings"
  | "analytics"
  | "planner"
  | "focus"
  | "exams"
  | "cards"
  | "reading"
  | "weekly"
  | "wrapped"
  | "attendance"
  | "history";

class ViewErrorBoundary extends Component<
  { fallbackTitle: string; retryLabel: string; resetKey: string; children: ReactNode },
  { hasError: boolean; message: string }
> {
  state = { hasError: false, message: "" };
  static getDerivedStateFromError(error: Error) {
    return { hasError: true, message: error?.message ?? "" };
  }
  componentDidUpdate(prevProps: { resetKey: string }) {
    if (prevProps.resetKey !== this.props.resetKey && this.state.hasError) {
      this.setState({ hasError: false, message: "" });
    }
  }
  render() {
    if (this.state.hasError) {
      return (
        <div className="card space-y-3 p-6 text-center">
          <div className="text-base font-semibold">{this.props.fallbackTitle}</div>
          {this.state.message && (
            <div className="text-xs text-[var(--muted)]">{this.state.message}</div>
          )}
          <div>
            <button
              type="button"
              className="btn btn-primary !text-xs"
              onClick={() => this.setState({ hasError: false, message: "" })}
            >
              {this.props.retryLabel}
            </button>
          </div>
        </div>
      );
    }
    return this.props.children;
  }
}

export function App() {
  const [appInfo, setAppInfo] = useState<AppInfo | null>(null);
  const [lang, setLang] = useState<Lang>("ru");
  const [tab, setTab] = useState<TabId>("overview");
  const [settingsSubTab, setSettingsSubTab] = useState<"general" | "providers">("general");
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [summary, setSummary] = useState<SummaryPayload | null>(null);
  const [grades, setGrades] = useState<GradeItem[]>([]);
  const [remarks, setRemarks] = useState<RemarkItem[]>([]);
  const [finalGrades, setFinalGrades] = useState<FinalGradeItem[]>([]);
  const [periods, setPeriods] = useState<PeriodMeta[]>([]);
  const [periodMode, setPeriodMode] = useState("quarters");
  const [radar, setRadar] = useState<RadarItem[]>([]);
  const [radarPeriodName, setRadarPeriodName] = useState("");
  const [homeworks, setHomeworks] = useState<HomeworkItem[]>([]);
  const [lessons, setLessons] = useState<LessonItem[]>([]);
  const [accounts, setAccounts] = useState<ProviderAccount[]>([]);
  const [updateInfo, setUpdateInfo] = useState<{ available?: boolean; latest_version?: string; download_url?: string; release_url?: string } | null>(null);
  const [syncing, setSyncing] = useState(false);
  const [authError, setAuthError] = useState(false);
  const [toasts, setToasts] = useState<ToastItem[]>([]);
  const toastSeq = useRef(1);

  const tr = MESSAGES[lang];

  const pushToast = useCallback(
    (
      message: string,
      tone: "default" | "ok" | "error" = "default",
      undoAction?: () => void,
    ) => {
      const id = toastSeq.current++;
      setToasts((prev) => [...prev, { id, message, tone, undoAction, undoLabel: tr.undo }]);
      window.setTimeout(() => {
        setToasts((prev) => prev.filter((t) => t.id !== id));
      }, 4200);
    },
    [tr.undo],
  );

  const loadInfo = useCallback(async () => {
    try {
      const info = await api<AppInfo>("/api/v1/app/info");
      setAppInfo(info);
      setLang(info.language === "en" ? "en" : "ru");
      applyTheme(info.theme || "auto");
      setAuthError(false);
    } catch (err) {
      if ((err as { status?: number })?.status === 401) {
        setAuthError(true);
      }
    }
  }, []);

  const loadDiary = useCallback(async () => {
    try {
      const [sumRes, grRes, hwRes, scRes, prRes, perRes, fgRes, radRes] = await Promise.all([
        api<SummaryPayload>("/api/v1/summary"),
        api<{ grades?: GradeItem[]; remarks?: RemarkItem[] }>("/api/v1/grades"),
        api<{ homeworks?: HomeworkItem[] }>("/api/v1/homeworks"),
        api<{ days?: LessonItem[][] }>("/api/v1/schedule"),
        api<{ accounts?: ProviderAccount[] }>("/api/v1/providers"),
        api<{ period_mode?: string; periods?: PeriodMeta[] }>("/api/v1/periods"),
        api<{ final_grades?: FinalGradeItem[] }>("/api/v1/final-grades"),
        api<{ period_name?: string; items?: RadarItem[] }>("/api/v1/radar"),
      ]);
      setSummary(sumRes);
      setGrades(grRes.grades ?? []);
      setRemarks(grRes.remarks ?? []);
      setHomeworks(hwRes.homeworks ?? []);
      const flatLessons = Array.isArray(scRes.days) ? scRes.days.flat() : [];
      setLessons(flatLessons);
      setAccounts(prRes.accounts ?? []);
      setPeriodMode(perRes.period_mode ?? "quarters");
      setPeriods(perRes.periods ?? []);
      setFinalGrades(fgRes.final_grades ?? []);
      setRadar(radRes.items ?? []);
      setRadarPeriodName(radRes.period_name ?? "");
    } catch {
      // ignore transient errors during initial boot
    }
  }, []);

  useEffect(() => {
    (async () => {
      await bootstrapHashAuth();
      await loadInfo();
      await loadDiary();
      api<NonNullable<typeof updateInfo>>("/api/v1/updates")
        .then(setUpdateInfo)
        .catch(() => {});
    })();
  }, [loadInfo, loadDiary]);

  // Listen to OS color scheme changes when theme is "auto".
  const themeSetting = appInfo?.theme;
  useEffect(() => {
    if (themeSetting !== "auto") return;
    const mq = window.matchMedia?.("(prefers-color-scheme: dark)");
    if (!mq) return;
    const onChange = () => applyTheme("auto");
    mq.addEventListener("change", onChange);
    return () => mq.removeEventListener("change", onChange);
  }, [themeSetting]);

  // SSE live reload with named "revision" event support and automatic reconnect on wake.
  const isReady = appInfo !== null;
  useEffect(() => {
    if (!isReady || authError) return;
    let es: EventSource | null = null;
    let initSkipped = false;
    const onUpdate = () => {
      if (!initSkipped) {
        initSkipped = true;
        return;
      }
      void loadInfo();
      void loadDiary();
    };
    const connect = () => {
      es?.close();
      initSkipped = false;
      try {
        es = new EventSource("/api/v1/events");
        es.addEventListener("revision", onUpdate);
        es.onmessage = onUpdate;
      } catch {
        // ignore if SSE unavailable
      }
    };
    const onResume = () => {
      if (document.visibilityState === "visible") {
        connect();
        void loadInfo();
        void loadDiary();
      }
    };
    connect();
    window.addEventListener("online", onResume);
    document.addEventListener("visibilitychange", onResume);
    return () => {
      window.removeEventListener("online", onResume);
      document.removeEventListener("visibilitychange", onResume);
      es?.close();
    };
  }, [isReady, authError, loadInfo, loadDiary]);

  // Keyboard shortcuts: Cmd/Ctrl+K, Cmd/Ctrl+,, Cmd/Ctrl+Z.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setPaletteOpen((v) => !v);
      } else if ((e.metaKey || e.ctrlKey) && e.key === ",") {
        e.preventDefault();
        setSettingsSubTab("general");
        setTab("settings");
      } else if (
        (e.metaKey || e.ctrlKey) &&
        e.key.toLowerCase() === "z" &&
        !e.shiftKey &&
        !(e.target instanceof HTMLInputElement || e.target instanceof HTMLTextAreaElement)
      ) {
        e.preventDefault();
        api("/api/v1/undo", { method: "POST", body: JSON.stringify({}) })
          .then(() => {
            void loadDiary();
            pushToast(tr.undo, "ok");
          })
          .catch(() => {});
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [loadDiary, pushToast, tr.undo]);

  const handleToggleHW = async (id: number) => {
    const prev = homeworks;
    const target = homeworks.find((h) => h.id === id);
    const markingDone = !target?.done;
    // Optimistic UI update.
    setHomeworks((cur) => cur.map((h) => (h.id === id ? { ...h, done: !h.done } : h)));
    try {
      await api(`/api/v1/homeworks/${id}/toggle`, { method: "POST" });
      void loadDiary();
      if (markingDone) {
        pushToast(tr.homework.markedDone, "ok", () => {
          void api("/api/v1/undo", { method: "POST", body: JSON.stringify({}) })
            .then(() => loadDiary())
            .catch(() => pushToast(tr.errors.generic, "error"));
        });
      }
    } catch {
      setHomeworks(prev);
      pushToast(tr.errors.generic, "error");
    }
  };

  const handleLangChange = async (next: Lang) => {
    setLang(next);
    await api("/api/v1/config", { method: "PATCH", body: JSON.stringify({ language: next }) }).catch(
      () => {},
    );
    void loadInfo();
  };

  const handleThemeChange = async (next: string) => {
    applyTheme(next);
    setAppInfo((prev) => (prev ? { ...prev, theme: next } : prev));
    await api("/api/v1/config", { method: "PATCH", body: JSON.stringify({ theme: next }) }).catch(
      () => {},
    );
  };

  const handleQuickSync = async () => {
    const acct = accounts[0];
    if (!acct) {
      setSettingsSubTab("providers");
      setTab("settings");
      return;
    }
    setSyncing(true);
    try {
      await api(`/api/v1/providers/accounts/${acct.id}/sync`, { method: "POST" });
      await loadDiary();
      pushToast(tr.syncedJustNow, "ok");
    } catch (err) {
      pushToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    } finally {
      setSyncing(false);
    }
  };

  const coreNav: Array<{ id: TabId; label: string; icon: typeof Home }> = [
    { id: "overview", label: tr.nav.overview, icon: Home },
    { id: "grades", label: tr.nav.grades, icon: GraduationCap },
    { id: "homework", label: tr.nav.homework, icon: CheckSquare },
    { id: "schedule", label: tr.nav.schedule, icon: CalendarDays },
  ];

  const advancedNav = useMemo(() => {
    if (appInfo?.ui_mode !== "advanced") return [];
    const mods = appInfo.enabled_modules ?? {};
    const list: Array<{ id: TabId; label: string; icon: typeof Home }> = [
      { id: "analytics", label: tr.nav.analytics, icon: BarChart3 },
      { id: "planner", label: tr.nav.planner, icon: CalendarRange },
      { id: "focus", label: tr.nav.focus, icon: Timer },
      { id: "exams", label: tr.nav.exams, icon: GraduationCap },
      { id: "cards", label: tr.nav.cards, icon: Layers },
      { id: "reading", label: tr.nav.reading, icon: BookMarked },
      { id: "weekly", label: tr.nav.weekly, icon: ClipboardList },
      { id: "wrapped", label: tr.nav.wrapped, icon: Sparkles },
      { id: "attendance", label: tr.nav.attendance, icon: ClipboardList },
      { id: "history", label: tr.nav.history, icon: History },
    ];
    return list.filter((it) => mods[it.id] !== false);
  }, [appInfo, tr]);

  const paletteItems: PaletteItem[] = [
    ...coreNav.map((n) => ({
      id: `nav-${n.id}`,
      label: n.label,
      group: tr.palette.goTo,
      action: () => setTab(n.id),
    })),
    ...advancedNav.map((n) => ({
      id: `nav-${n.id}`,
      label: n.label,
      group: tr.palette.goTo,
      action: () => setTab(n.id),
    })),
    {
      id: "nav-settings",
      label: tr.nav.settings,
      group: tr.palette.goTo,
      action: () => setTab("settings"),
    },
    {
      id: "act-sync",
      label: tr.syncNow,
      group: tr.palette.quickAction,
      action: () => void handleQuickSync(),
    },
    {
      id: "act-mode",
      label: appInfo?.ui_mode === "advanced" ? tr.settings.simpleMode : tr.settings.advancedMode,
      group: tr.palette.quickAction,
      action: () => {
        const next = appInfo?.ui_mode === "advanced" ? "simple" : "advanced";
        void api("/api/v1/config", { method: "PATCH", body: JSON.stringify({ ui_mode: next }) })
          .then(() => loadInfo())
          .catch(() => pushToast(tr.errors.generic, "error"));
      },
    },
    {
      id: "act-backup",
      label: tr.settings.backupNow,
      group: tr.palette.quickAction,
      action: () => {
        void api("/api/v1/backup", { method: "POST" })
          .then(() => pushToast(tr.settings.backupDone, "ok"))
          .catch(() => pushToast(tr.errors.generic, "error"));
      },
    },
  ];

  if (authError) {
    return (
      <div className="flex min-h-screen items-center justify-center p-6 text-center">
        <div className="card max-w-sm p-6">
          <h1 className="text-lg font-semibold">{tr.errors.authRequired}</h1>
          <p className="mt-2 text-sm text-[var(--muted)]">{tr.settings.lanDesc}</p>
        </div>
      </div>
    );
  }

  if (!appInfo) {
    return (
      <div className="flex min-h-screen items-center justify-center">
        <div className="text-sm text-[var(--muted)]">{tr.loading}</div>
      </div>
    );
  }

  if (appInfo.onboarding_needed) {
    return (
      <>
        <Onboarding
          tr={tr}
          lang={lang}
          onLangChange={(l) => void handleLangChange(l)}
          desktopMode={appInfo.desktop_mode}
          onComplete={() => {
            void loadInfo();
            void loadDiary();
          }}
          onToast={(msg, tone) => pushToast(msg, tone)}
        />
        <ToastStack
          toasts={toasts}
          onDismiss={(id) => setToasts((prev) => prev.filter((t) => t.id !== id))}
        />
      </>
    );
  }

  return (
    <div className="flex min-h-screen bg-[var(--bg)] text-[var(--text)]">
      {/* Desktop Sidebar */}
      <aside className="hidden w-[var(--sidebar-w)] shrink-0 flex-col border-r border-[var(--border)] bg-[var(--surface)] sm:flex">
        {/* Titlebar drag area (leaves room for macOS traffic lights in desktop mode) */}
        <div
          className={`drag-region flex items-center gap-2.5 px-4 pb-3 ${
            appInfo.desktop_mode ? "pt-10" : "pt-4"
          }`}
        >
          <img src="/icon.svg" alt="ediary" className="no-drag h-8 w-8 rounded-lg" />
          <div className="min-w-0">
            <div className="truncate text-sm font-bold leading-tight">ediary</div>
            <div className="truncate text-[11px] text-[var(--muted)]">v{appInfo.version}</div>
          </div>
        </div>

        <div className="px-3 pb-2">
          <button
            type="button"
            className="btn btn-secondary w-full justify-between !px-3 !py-1.5 !text-xs text-[var(--muted)]"
            onClick={() => setPaletteOpen(true)}
          >
            <span className="flex items-center gap-2">
              <Search className="h-3.5 w-3.5" />
              {tr.search}
            </span>
            <kbd className="rounded bg-[var(--surface)] px-1 text-[10px]">⌘K</kbd>
          </button>
        </div>

        <nav className="flex-1 space-y-0.5 overflow-y-auto px-3 py-2">
          {coreNav.map((item) => {
            const Icon = item.icon;
            const active = tab === item.id;
            return (
              <button
                key={item.id}
                type="button"
                onClick={() => setTab(item.id)}
                className={`flex w-full items-center gap-2.5 rounded-xl px-3 py-2 text-sm font-medium transition-colors ${
                  active
                    ? "bg-[var(--accent-soft)] text-[var(--accent)]"
                    : "text-[var(--muted)] hover:bg-[var(--surface-2)] hover:text-[var(--text)]"
                }`}
              >
                <Icon className="h-4 w-4 shrink-0" />
                <span className="truncate">{item.label}</span>
              </button>
            );
          })}

          {advancedNav.length > 0 && (
            <div className="mt-3 border-t border-[var(--border)] pt-3">
              {advancedNav.map((item) => {
                const Icon = item.icon;
                const active = tab === item.id;
                return (
                  <button
                    key={item.id}
                    type="button"
                    onClick={() => setTab(item.id)}
                    className={`flex w-full items-center gap-2.5 rounded-xl px-3 py-1.5 text-sm transition-colors ${
                      active
                        ? "bg-[var(--accent-soft)] font-medium text-[var(--accent)]"
                        : "text-[var(--muted)] hover:bg-[var(--surface-2)] hover:text-[var(--text)]"
                    }`}
                  >
                    <Icon className="h-4 w-4 shrink-0" />
                    <span className="truncate">{item.label}</span>
                  </button>
                );
              })}
            </div>
          )}
        </nav>

        <div className="space-y-1 border-t border-[var(--border)] p-3">
          {(appInfo.profiles?.length ?? 0) > 1 && (
            <select
              aria-label="Profile"
              className="input !py-1.5 !text-xs"
              value={appInfo.active_profile_id ?? "local"}
              onChange={(e) => {
                const nextId = e.target.value;
                void api("/api/v1/profiles/switch", {
                  method: "POST",
                  body: JSON.stringify({ id: nextId }),
                })
                  .then(() => {
                    setSummary(null);
                    setGrades([]);
                    setRemarks([]);
                    setFinalGrades([]);
                    setPeriods([]);
                    setRadar([]);
                    setHomeworks([]);
                    setLessons([]);
                    setAccounts([]);
                    void loadInfo();
                    void loadDiary();
                  })
                  .catch((err) =>
                    pushToast(err instanceof Error ? err.message : tr.errors.generic, "error"),
                  );
              }}
            >
              {appInfo.profiles?.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.kind === "synced" ? "● " : "○ "}
                  {p.name}
                </option>
              ))}
            </select>
          )}
          <button
            type="button"
            onClick={() => void handleQuickSync()}
            className="flex w-full items-center justify-between gap-2 rounded-xl bg-[var(--surface-2)]/70 px-3 py-2 text-left text-xs transition-colors hover:bg-[var(--surface-2)]"
          >
            <span className="flex items-center gap-2 truncate">
              <RefreshCw className={`h-3.5 w-3.5 shrink-0 ${syncing ? "animate-spin" : ""}`} />
              <span className="truncate">
                {accounts[0]
                  ? syncing
                    ? tr.syncing
                    : accounts[0].display_name
                  : tr.notConnected}
              </span>
            </span>
          </button>
          <button
            type="button"
            onClick={() => {
              setSettingsSubTab("general");
              setTab("settings");
            }}
            className={`flex w-full items-center gap-2.5 rounded-xl px-3 py-2 text-sm font-medium transition-colors ${
              tab === "settings"
                ? "bg-[var(--accent-soft)] text-[var(--accent)]"
                : "text-[var(--muted)] hover:bg-[var(--surface-2)] hover:text-[var(--text)]"
            }`}
          >
            <Settings className="h-4 w-4" />
            {tr.nav.settings}
          </button>
        </div>
      </aside>

      {/* Main content area */}
      <main
        className={`min-w-0 flex-1 overflow-y-auto px-4 pb-24 sm:px-8 sm:pb-10 ${
          appInfo.desktop_mode ? "pt-11" : "pt-6"
        }`}
      >
        <div className="mx-auto max-w-5xl">
          {updateInfo?.available && (
            <div className="card mb-4 flex flex-wrap items-center justify-between gap-2 border-[var(--accent)]/40 bg-[var(--accent-soft)]/50 px-4 py-2.5 text-sm">
              <span>{tr.settings.updateAvailable}: ediary v{updateInfo.latest_version}</span>
              <a
                href={updateInfo.download_url || updateInfo.release_url}
                target="_blank"
                rel="noreferrer"
                className="btn btn-primary !py-1 !text-xs"
              >
                {tr.settings.downloadUpdate}
              </a>
            </div>
          )}
          <ViewErrorBoundary
            fallbackTitle={tr.errors.generic}
            retryLabel={tr.retry}
            resetKey={tab}
          >
            {tab === "overview" && (
            <OverviewView
              tr={tr}
              summary={summary}
              recentGrades={grades
                .slice()
                .sort((a, b) => (b.date ?? "").localeCompare(a.date ?? ""))}
              recentRemarks={remarks}
              upcomingHW={homeworks.filter((h) => !h.done)}
              radar={radar}
              radarPeriodName={radarPeriodName}
              providersCount={accounts.length}
              onNavigate={(next) => setTab(next as TabId)}
              onToggleHW={(id) => void handleToggleHW(id)}
              onOpenConnect={() => {
                setSettingsSubTab("providers");
                setTab("settings");
              }}
            />
          )}
          {tab === "grades" && (
            <GradesView
              tr={tr}
              grades={grades}
              remarks={remarks}
              finalGrades={finalGrades}
              periods={periods}
              periodMode={periodMode}
              onReload={() => void loadDiary()}
              onToast={(msg, tone) => pushToast(msg, tone)}
            />
          )}
          {tab === "homework" && (
            <HomeworkView
              tr={tr}
              items={homeworks}
              onReload={() => void loadDiary()}
              onToggleHW={(id) => void handleToggleHW(id)}
              onToast={(msg, tone) => pushToast(msg, tone)}
            />
          )}
          {tab === "schedule" && (
            <ScheduleView
              tr={tr}
              lessons={lessons}
              onReload={() => void loadDiary()}
              onToast={(msg, tone) => pushToast(msg, tone)}
            />
          )}
          {tab === "settings" && (
            <SettingsView
              tr={tr}
              lang={lang}
              appInfo={appInfo}
              activeProfileId={appInfo.active_profile_id ?? "local"}
              periodMode={periodMode}
              initialTab={settingsSubTab}
              onLangChange={(l) => void handleLangChange(l)}
              onThemeChange={(t) => void handleThemeChange(t)}
              onRefreshInfo={() => void loadInfo()}
              onReloadDiary={() => void loadDiary()}
              onToast={(msg, tone) => pushToast(msg, tone)}
            />
          )}
          {[
            "analytics",
            "planner",
            "focus",
            "exams",
            "cards",
            "reading",
            "weekly",
            "wrapped",
            "attendance",
            "history",
          ].includes(tab) && (
            <AdvancedView
              view={tab}
              tr={tr}
              remarks={remarks}
              onReload={() => void loadDiary()}
              onToast={(msg, tone) => pushToast(msg, tone)}
            />
          )}
          </ViewErrorBoundary>
        </div>
      </main>

      {/* Mobile PWA Bottom Nav */}
      <nav className="fixed right-0 bottom-0 left-0 z-40 flex items-center justify-around border-t border-[var(--border)] bg-[var(--surface)]/95 px-2 pt-2 pb-[max(0.5rem,env(safe-area-inset-bottom))] backdrop-blur sm:hidden">
        {coreNav.map((item) => {
          const Icon = item.icon;
          const active = tab === item.id;
          return (
            <button
              key={item.id}
              type="button"
              onClick={() => setTab(item.id)}
              className={`flex flex-col items-center gap-0.5 rounded-lg px-2 py-1 text-[10px] font-medium ${
                active ? "text-[var(--accent)]" : "text-[var(--muted)]"
              }`}
            >
              <Icon className="h-5 w-5" />
              {item.label}
            </button>
          );
        })}
        <button
          type="button"
          onClick={() => {
            setSettingsSubTab("general");
            setTab("settings");
          }}
          className={`flex flex-col items-center gap-0.5 rounded-lg px-2 py-1 text-[10px] font-medium ${
            tab === "settings" ? "text-[var(--accent)]" : "text-[var(--muted)]"
          }`}
        >
          <Settings className="h-5 w-5" />
          {tr.nav.settings}
        </button>
      </nav>

      <CommandPalette
        open={paletteOpen}
        onClose={() => setPaletteOpen(false)}
        items={paletteItems}
        tr={tr}
        onQuickCmdDone={() => void loadDiary()}
        onToast={(msg, tone) => pushToast(msg, tone)}
      />
      <ToastStack
        toasts={toasts}
        onDismiss={(id) => setToasts((prev) => prev.filter((t) => t.id !== id))}
      />
    </div>
  );
}
