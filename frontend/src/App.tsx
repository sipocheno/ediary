import { Component, lazy, Suspense, useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import {
  AlertCircle,
  Award,
  BarChart3,
  BookMarked,
  BookOpen,
  CalendarDays,
  CalendarRange,
  CheckSquare,
  ClipboardList,
  Eye,
  EyeOff,
  GraduationCap,
  History,
  Home,
  Layers,
  Menu,
  RefreshCw,
  Search,
  Settings,
  Timer,
  Users,
  WifiOff,
  X,
} from "lucide-react";
import {
  api,
  bootstrapHashAuth,
  type ActivityItem,
  type AppInfo,
  type ProviderAccount,
} from "./api/client";
import { MESSAGES, type Lang } from "./i18n/catalog";
import { applyTheme } from "./themes/themes";
import { CommandPalette, type PaletteItem } from "./components/CommandPalette";
import { Modal, ToastStack, type ToastItem } from "./components/Modal";
import { Onboarding } from "./components/Onboarding";
import { QuickCaptureApp } from "./components/QuickCapture";
import { PrivacyPinGate } from "./components/PrivacyGate";
import { OverviewView, type RadarItem, type SummaryPayload } from "./views/OverviewView";
import {
  GradesView,
  type FinalGradeItem,
  type PeriodMeta,
  type RemarkItem,
} from "./views/GradesView";
import { HomeworkView, type HomeworkItem } from "./views/HomeworkView";
import type { HomeworkParseResult } from "./components/OCRPreviewModal";
import { ScheduleView, type LessonItem } from "./views/ScheduleView";

const AttestatView = lazy(() =>
  import("./components/AttestatView").then((m) => ({ default: m.AttestatView })),
);
const RemarksView = lazy(() =>
  import("./components/RemarksView").then((m) => ({ default: m.RemarksView })),
);
const SettingsView = lazy(() =>
  import("./views/SettingsView").then((m) => ({ default: m.SettingsView })),
);
const AdvancedView = lazy(() =>
  import("./views/AdvancedViews").then((m) => ({ default: m.AdvancedView })),
);
const FamilyView = lazy(() =>
  import("./views/FamilyView").then((m) => ({ default: m.FamilyView })),
);
const UniversityView = lazy(() =>
  import("./views/UniversityView").then((m) => ({ default: m.UniversityView })),
);
const TeachersView = lazy(() =>
  import("./views/TeachersView").then((m) => ({ default: m.TeachersView })),
);

function openExternalURL(url: string): void {
  void api("/api/v1/open-url", {
    method: "POST",
    body: JSON.stringify({ url }),
  }).catch(() => {
    window.open(url, "_blank", "noreferrer");
  });
}
import type { GradeItem } from "./utils/grades";
import {
  enqueueOutboxOp,
  flushOutbox,
  formatSnapshotTimestamp,
  getOutboxPendingCount,
  loadOfflineSnapshot,
  saveOfflineSnapshot,
} from "./utils/offlineCache";

type TabId =
  | "overview"
  | "family"
  | "university"
  | "grades"
  | "homework"
  | "schedule"
  | "teachers"
  | "settings"
  | "analytics"
  | "attestat"
  | "remarks"
  | "planner"
  | "focus"
  | "exams"
  | "cards"
  | "reading"
  | "weekly"
  | "attendance"
  | "history";

type SettingsTab =
  | "general"
  | "providers"
  | "desktop"
  | "phone"
  | "telegram"
  | "data"
  | "dev";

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
  const isCaptureWindow =
    typeof window !== "undefined" &&
    new URLSearchParams(window.location.search).get("capture") === "1";

  const [appInfo, setAppInfo] = useState<AppInfo | null>(null);
  const [lang, setLang] = useState<Lang>("ru");
  const [tab, setTab] = useState<TabId>("overview");
  const [settingsSubTab, setSettingsSubTab] = useState<SettingsTab>("general");
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [aboutOpen, setAboutOpen] = useState(false);
  const [moreOpen, setMoreOpen] = useState(false);
  const [privacyMode, setPrivacyMode] = useState(false);
  const [pinUnlocked, setPinUnlocked] = useState(false);
  const [offlineSavedAt, setOfflineSavedAt] = useState<string | null>(null);
  const [outboxPending, setOutboxPending] = useState(0);
  const [summary, setSummary] = useState<SummaryPayload | null>(null);
  const [grades, setGrades] = useState<GradeItem[]>([]);
  const [remarks, setRemarks] = useState<RemarkItem[]>([]);
  const [finalGrades, setFinalGrades] = useState<FinalGradeItem[]>([]);
  const [periods, setPeriods] = useState<PeriodMeta[]>([]);
  const [periodMode, setPeriodMode] = useState("quarters");
  const [radar, setRadar] = useState<RadarItem[]>([]);
  const [radarPeriodName, setRadarPeriodName] = useState("");
  const [homeworks, setHomeworks] = useState<HomeworkItem[]>([]);
  const [hwParsed, setHwParsed] = useState<Record<string, HomeworkParseResult>>({});
  const [lessons, setLessons] = useState<LessonItem[]>([]);
  const [activities, setActivities] = useState<ActivityItem[]>([]);
  const [accounts, setAccounts] = useState<ProviderAccount[]>([]);
  const [updateInfo, setUpdateInfo] = useState<{
    available?: boolean;
    latest_version?: string;
    download_url?: string;
    release_url?: string;
  } | null>(null);
  const [dlState, setDlState] = useState<{
    state?: string;
    percent?: number;
    file_path?: string;
    verified?: boolean;
  }>({});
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

  // Sync Privacy Mode blur attribute onto <body>.
  useEffect(() => {
    document.body.dataset.privacy = privacyMode ? "true" : "false";
  }, [privacyMode]);

  // Disable default browser context menu inside the production desktop window
  // (keeping it enabled inside text inputs for spellcheck/paste).
  const isDesktop = Boolean(appInfo?.desktop_mode);
  useEffect(() => {
    if (!isDesktop) return;
    const onCtx = (e: MouseEvent) => {
      const target = e.target;
      if (
        target instanceof HTMLInputElement ||
        target instanceof HTMLTextAreaElement ||
        (target instanceof HTMLElement && target.isContentEditable)
      ) {
        return;
      }
      e.preventDefault();
    };
    window.addEventListener("contextmenu", onCtx);
    return () => window.removeEventListener("contextmenu", onCtx);
  }, [isDesktop]);

  const loadInfo = useCallback(async () => {
    try {
      const info = await api<AppInfo>("/api/v1/app/info");
      setAppInfo(info);
      setLang(info.language === "en" ? "en" : "ru");
      setPrivacyMode(Boolean(info.privacy_mode));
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
      const [sumRes, grRes, hwRes, scRes, actRes, prRes, perRes, fgRes, radRes] = await Promise.all([
        api<SummaryPayload>("/api/v1/summary"),
        api<{ grades?: GradeItem[]; remarks?: RemarkItem[] }>("/api/v1/grades"),
        api<{ homeworks?: HomeworkItem[]; parsed?: Record<string, HomeworkParseResult> }>("/api/v1/homeworks"),
        api<{ days?: LessonItem[][] }>("/api/v1/schedule"),
        api<{ activities?: ActivityItem[] }>("/api/v1/activities").catch(() => ({ activities: [] })),
        api<{ accounts?: ProviderAccount[] }>("/api/v1/providers"),
        api<{ period_mode?: string; periods?: PeriodMeta[] }>("/api/v1/periods"),
        api<{ final_grades?: FinalGradeItem[] }>("/api/v1/final-grades"),
        api<{ period_name?: string; items?: RadarItem[] }>("/api/v1/radar"),
      ]);
      const flatLessons = Array.isArray(scRes.days) ? scRes.days.flat() : [];
      setSummary(sumRes);
      setGrades(grRes.grades ?? []);
      setRemarks(grRes.remarks ?? []);
      setHomeworks(hwRes.homeworks ?? []);
      setHwParsed(hwRes.parsed ?? {});
      setLessons(flatLessons);
      setActivities(actRes.activities ?? []);
      setAccounts(prRes.accounts ?? []);
      setPeriodMode(perRes.period_mode ?? "quarters");
      setPeriods(perRes.periods ?? []);
      setFinalGrades(fgRes.final_grades ?? []);
      setRadar(radRes.items ?? []);
      setRadarPeriodName(radRes.period_name ?? "");
      setOfflineSavedAt(null);
      void saveOfflineSnapshot({
        savedAt: new Date().toISOString(),
        summary: sumRes,
        grades: grRes.grades ?? [],
        remarks: grRes.remarks ?? [],
        finalGrades: fgRes.final_grades ?? [],
        periods: perRes.periods ?? [],
        periodMode: perRes.period_mode ?? "quarters",
        homeworks: hwRes.homeworks ?? [],
        lessons: flatLessons,
        activities: actRes.activities ?? [],
      });
    } catch {
      // Offline PWA fallback: hydrate latest read-only snapshot from IndexedDB.
      const snap = await loadOfflineSnapshot();
      if (snap) {
        setSummary(snap.summary as SummaryPayload | null);
        setGrades(snap.grades as GradeItem[]);
        setRemarks(snap.remarks as RemarkItem[]);
        setFinalGrades(snap.finalGrades as FinalGradeItem[]);
        setPeriods(snap.periods as PeriodMeta[]);
        setPeriodMode(snap.periodMode || "quarters");
        setHomeworks(snap.homeworks as HomeworkItem[]);
        setLessons(snap.lessons as LessonItem[]);
        setActivities(snap.activities as ActivityItem[]);
        setOfflineSavedAt(snap.savedAt);
      }
    }
  }, []);

  useEffect(() => {
    (async () => {
      await bootstrapHashAuth();
      await loadInfo();
      if (!isCaptureWindow) {
        await loadDiary();
        api<NonNullable<typeof updateInfo>>("/api/v1/updates")
          .then(setUpdateInfo)
          .catch(() => {});
      }
    })();
  }, [loadInfo, loadDiary, isCaptureWindow]);

  const themeSetting = appInfo?.theme;
  useEffect(() => {
    if (themeSetting !== "auto") return;
    const mq = window.matchMedia?.("(prefers-color-scheme: dark)");
    if (!mq) return;
    const onChange = () => applyTheme("auto");
    mq.addEventListener("change", onChange);
    return () => mq.removeEventListener("change", onChange);
  }, [themeSetting]);

  const handleTogglePrivacy = useCallback(() => {
    setPrivacyMode((prev) => {
      const next = !prev;
      void api("/api/v1/privacy/toggle", {
        method: "POST",
        body: JSON.stringify({ enabled: next }),
      }).catch(() => {});
      return next;
    });
  }, []);

  const handleToggleMode = useCallback(() => {
    const next = appInfo?.ui_mode === "advanced" ? "simple" : "advanced";
    void api("/api/v1/config", { method: "PATCH", body: JSON.stringify({ ui_mode: next }) })
      .then(() => loadInfo())
      .catch(() => pushToast(tr.errors.generic, "error"));
  }, [appInfo?.ui_mode, loadInfo, pushToast, tr.errors.generic]);

  const handleQuickSync = useCallback(async () => {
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
  }, [accounts, loadDiary, pushToast, tr.errors.generic, tr.syncedJustNow]);

  // SSE live reload + native macOS Application Menu action handler.
  const isReady = appInfo !== null;
  useEffect(() => {
    if (!isReady || authError || isCaptureWindow) return;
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
    const onAction = (ev: MessageEvent) => {
      try {
        const msg = JSON.parse(String(ev.data)) as {
          action?: string;
          tab?: TabId;
          settings_tab?: SettingsTab;
        };
        switch (msg.action) {
          case "about":
            setAboutOpen(true);
            break;
          case "check_updates":
            api<NonNullable<typeof updateInfo>>("/api/v1/updates?force=1")
              .then((res) => {
                setUpdateInfo(res);
                if (res.available) {
                  pushToast(`${tr.settings.updateAvailable}: v${res.latest_version}`, "ok");
                } else {
                  pushToast(tr.settings.upToDate, "ok");
                }
              })
              .catch(() => pushToast(tr.errors.generic, "error"));
            break;
          case "navigate":
            if (msg.settings_tab) setSettingsSubTab(msg.settings_tab);
            if (msg.tab) setTab(msg.tab);
            break;
          case "palette":
            setPaletteOpen(true);
            break;
          case "sync":
            void loadDiary();
            pushToast(tr.syncedJustNow, "ok");
            break;
          case "backup":
            api("/api/v1/backup", { method: "POST" })
              .then(() => pushToast(tr.settings.backupDone, "ok"))
              .catch(() => pushToast(tr.errors.generic, "error"));
            break;
          case "toggle_mode":
            handleToggleMode();
            break;
          case "toggle_privacy":
            handleTogglePrivacy();
            break;
        }
      } catch {
        // ignore malformed action payloads
      }
    };
    const connect = () => {
      es?.close();
      initSkipped = false;
      try {
        es = new EventSource("/api/v1/events");
        es.addEventListener("revision", onUpdate);
        es.addEventListener("action", onAction as EventListener);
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
  }, [
    isReady,
    authError,
    isCaptureWindow,
    loadInfo,
    loadDiary,
    handleToggleMode,
    handleTogglePrivacy,
    pushToast,
    tr.errors.generic,
    tr.settings.backupDone,
    tr.settings.upToDate,
    tr.settings.updateAvailable,
    tr.syncedJustNow,
  ]);

  // Android hardware Back / swipe-back gesture handler (called from MainActivity.kt).
  useEffect(() => {
    const w = window as { __ediaryHandleBack?: () => boolean };
    w.__ediaryHandleBack = () => {
      if (paletteOpen) {
        setPaletteOpen(false);
        return true;
      }
      if (moreOpen) {
        setMoreOpen(false);
        return true;
      }
      if (aboutOpen) {
        setAboutOpen(false);
        return true;
      }
      if (tab !== "overview") {
        setTab("overview");
        return true;
      }
      return false;
    };
    return () => {
      delete w.__ediaryHandleBack;
    };
  }, [paletteOpen, moreOpen, aboutOpen, tab]);

  // Keyboard shortcuts: Cmd/Ctrl+K, Cmd/Ctrl+,, Cmd/Ctrl+Z, Cmd/Ctrl+Shift+P, Cmd/Ctrl+1..4.
  useEffect(() => {
    if (isCaptureWindow) return;
    const onKey = (e: KeyboardEvent) => {
      const mod = e.metaKey || e.ctrlKey;
      const inInput =
        e.target instanceof HTMLInputElement || e.target instanceof HTMLTextAreaElement;
      if (mod && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setPaletteOpen((v) => !v);
      } else if (mod && e.key === ",") {
        e.preventDefault();
        setSettingsSubTab("general");
        setTab("settings");
      } else if (mod && e.shiftKey && e.key.toLowerCase() === "p") {
        e.preventDefault();
        handleTogglePrivacy();
      } else if (mod && !e.shiftKey && ["1", "2", "3", "4"].includes(e.key)) {
        const map: Record<string, TabId> = {
          "1": "overview",
          "2": "grades",
          "3": "homework",
          "4": "schedule",
        };
        e.preventDefault();
        setTab(map[e.key]);
      } else if (mod && e.key.toLowerCase() === "z" && !e.shiftKey && !inInput) {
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
  }, [isCaptureWindow, loadDiary, pushToast, tr.undo, handleTogglePrivacy]);

  const handleToggleHW = async (id: number) => {
    const prev = homeworks;
    const target = homeworks.find((h) => h.id === id);
    const markingDone = !target?.done;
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
    } catch (err) {
      // If offline / unreachable, queue mutation in IndexedDB Outbox with optimistic UI!
      if (!navigator.onLine || (err as { status?: number })?.status === undefined) {
        await enqueueOutboxOp("toggle_hw", { id, done: markingDone }).catch(() => {});
        const cnt = await getOutboxPendingCount();
        setOutboxPending(cnt);
        pushToast(
          lang === "ru"
            ? `Сохранено в очередь офлайн (${cnt})`
            : `Queued offline (${cnt})`,
          "default",
        );
        return;
      }
      setHomeworks(prev);
      pushToast(tr.errors.generic, "error");
    }
  };

  // Automatically flush offline PWA Outbox whenever connection returns.
  useEffect(() => {
    void getOutboxPendingCount().then(setOutboxPending);
    const syncOutbox = async () => {
      const cnt = await getOutboxPendingCount();
      if (cnt === 0) return;
      try {
        const res = await flushOutbox();
        setOutboxPending(res.remaining);
        if (res.applied > 0 || res.attachmentsSynced > 0) {
          pushToast(
            lang === "ru"
              ? `Синхронизировано: ${res.applied + res.attachmentsSynced}`
              : `Synced: ${res.applied + res.attachmentsSynced}`,
            "ok",
          );
          void loadDiary();
        }
      } catch {
        // remain queued until next online event
      }
    };
    window.addEventListener("online", syncOutbox);
    return () => window.removeEventListener("online", syncOutbox);
  }, [lang, loadDiary, pushToast]);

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

  const isUniversity = appInfo?.academic_mode === "university";
  const hasMultipleProfiles = (appInfo?.profiles?.length ?? 0) >= 2;

  const coreNav: Array<{ id: TabId; label: string; icon: typeof Home; badge?: number }> = [
    { id: "overview", label: tr.nav.overview, icon: Home },
    ...(hasMultipleProfiles
      ? [{ id: "family" as TabId, label: lang === "ru" ? "Семья" : "Family", icon: Users }]
      : []),
    ...(isUniversity
      ? [{ id: "university" as TabId, label: lang === "ru" ? "БРС и сессия" : "BRS & Session", icon: GraduationCap }]
      : []),
    { id: "grades", label: tr.nav.grades, icon: GraduationCap },
    ...(!isUniversity
      ? [{
          id: "remarks" as TabId,
          label: lang === "ru" ? "Замечания" : "Remarks",
          icon: AlertCircle,
          badge: remarks.length > 0 ? remarks.length : undefined,
        }]
      : []),
    { id: "homework", label: tr.nav.homework, icon: CheckSquare },
    { id: "schedule", label: tr.nav.schedule, icon: CalendarDays },
    { id: "teachers", label: lang === "ru" ? "Учителя" : "Teachers", icon: Users },
  ];

  const advancedNav = useMemo(() => {
    if (appInfo?.ui_mode !== "advanced") return [];
    const mods = appInfo.enabled_modules ?? {};
    const list: Array<{ id: TabId; label: string; icon: typeof Home }> = [
      { id: "analytics", label: tr.nav.analytics, icon: BarChart3 },
      ...(!isUniversity
        ? [{ id: "attestat" as TabId, label: lang === "ru" ? "Аттестат" : "Certificate", icon: Award }]
        : []),
      { id: "planner", label: tr.nav.planner, icon: CalendarRange },
      { id: "focus", label: tr.nav.focus, icon: Timer },
      ...(!isUniversity ? [{ id: "exams" as TabId, label: tr.nav.exams, icon: GraduationCap }] : []),
      { id: "cards", label: tr.nav.cards, icon: Layers },
      { id: "reading", label: tr.nav.reading, icon: BookMarked },
      { id: "weekly", label: tr.nav.weekly, icon: ClipboardList },
      { id: "attendance", label: tr.nav.attendance, icon: ClipboardList },
      { id: "history", label: tr.nav.history, icon: History },
    ];
    return list.filter((it) => mods[it.id] !== false);
  }, [appInfo, tr, lang, isUniversity]);

  const paletteItems: PaletteItem[] = [
    ...coreNav.map((n) => ({
      id: `nav-${n.id}`,
      label: n.label,
      group: tr.palette.goTo,
      action: () => setTab(n.id),
    })),
    {
      id: "nav-attestat",
      label: lang === "ru" ? "Калькулятор аттестата и медали" : "Certificate & Medal Calculator",
      group: tr.palette.goTo,
      action: () => setTab("attestat"),
    },
    {
      id: "nav-remarks",
      label: lang === "ru" ? "Замечания (!)" : "Remarks (!)",
      group: tr.palette.goTo,
      action: () => setTab("remarks"),
    },
    ...advancedNav
      .filter((n) => n.id !== "attestat" && n.id !== "remarks")
      .map((n) => ({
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
      id: "act-privacy",
      label: privacyMode
        ? lang === "ru"
          ? "Показать оценки"
          : "Show grades"
        : lang === "ru"
          ? "Скрыть оценки (приватность)"
          : "Hide grades (privacy)",
      group: tr.palette.quickAction,
      action: handleTogglePrivacy,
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
      action: handleToggleMode,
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

  // Compact Quick Capture floating mini-window.
  if (isCaptureWindow) {
    return <QuickCaptureApp lang={lang} />;
  }

  if (authError) {
    return (
      <div className="flex h-screen w-screen items-center justify-center p-6 text-center">
        <div className="card max-w-sm p-6">
          <h1 className="text-lg font-semibold">{tr.errors.authRequired}</h1>
          <p className="mt-2 text-sm text-[var(--muted)]">{tr.settings.lanDesc}</p>
        </div>
      </div>
    );
  }

  if (!appInfo) {
    return (
      <div className="flex h-screen w-screen items-center justify-center">
        <div className="text-sm text-[var(--muted)]">{tr.loading}</div>
      </div>
    );
  }

  if (appInfo.has_pin && !pinUnlocked) {
    return <PrivacyPinGate lang={lang} onUnlock={() => setPinUnlocked(true)} />;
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

  const handleOneClickUpdate = async () => {
    setDlState({ state: "downloading", percent: 0 });
    try {
      const res = await api<{ progress?: { state?: string; percent?: number; file_path?: string; verified?: boolean } }>(
        "/api/v1/updates/download",
        { method: "POST" },
      );
      if (res.progress) {
        setDlState(res.progress);
      }
    } catch {
      setDlState({ state: "error" });
      if (updateInfo?.download_url || updateInfo?.release_url) {
        openExternalURL(updateInfo.download_url || updateInfo.release_url || "");
      }
    }
  };

  return (
    <div className="flex h-screen w-screen overflow-hidden bg-[var(--bg)] text-[var(--text)]">
      {/* Strictly fixed-height Desktop Sidebar: never jumps when switching tabs */}
      <aside className="hidden h-full w-[var(--sidebar-w)] shrink-0 flex-col overflow-hidden border-r border-[var(--border)] bg-[var(--sidebar-bg)] sm:flex">
        {/* Top fixed block: traffic lights spacing + logo + profile switcher + search */}
        <div className="shrink-0">
          <div
            className={`drag-region flex items-center justify-between gap-2 px-4 pb-2.5 ${
              appInfo.desktop_mode ? "pt-10" : "pt-4"
            }`}
          >
            <div className="flex min-w-0 items-center gap-2.5">
              <img src="/icon.svg" alt="ediary" className="no-drag h-8 w-8 shrink-0 rounded-lg" />
              <div className="min-w-0">
                <div className="truncate text-sm font-bold leading-tight">ediary</div>
                <div className="truncate text-[11px] text-[var(--muted)]">v{appInfo.version}</div>
              </div>
            </div>
            <button
              type="button"
              onClick={handleTogglePrivacy}
              className={`no-drag btn btn-ghost !p-1.5 ${privacyMode ? "text-[var(--accent)]" : ""}`}
              title={
                privacyMode
                  ? lang === "ru"
                    ? "Показать оценки (⌘⇧P)"
                    : "Show grades (⌘⇧P)"
                  : lang === "ru"
                    ? "Скрыть оценки (⌘⇧P)"
                    : "Hide grades (⌘⇧P)"
              }
              aria-label="Toggle privacy mode"
            >
              {privacyMode ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
            </button>
          </div>

          {(appInfo.profiles?.length ?? 0) > 1 && (
            <div className="px-3 pb-2">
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
                      setActivities([]);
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
            </div>
          )}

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
        </div>

        {/* Middle scrollable navigation list */}
        <nav className="min-h-0 flex-1 space-y-0.5 overflow-y-auto px-3 py-1.5">
          {coreNav.map((item) => {
            const Icon = item.icon;
            const active = tab === item.id;
            return (
              <button
                key={item.id}
                type="button"
                onClick={() => setTab(item.id)}
                className={`nav-item font-medium ${active ? "nav-item-active" : ""}`}
              >
                <Icon className="h-4 w-4 shrink-0" style={active ? { color: "var(--accent)" } : undefined} />
                <span className="flex-1 truncate text-left">{item.label}</span>
                {item.badge !== undefined && (
                  <span className="badge bg-[var(--warn-soft)] text-[var(--warn)] !px-1.5 !py-0 !text-[10px] tabular-nums">
                    {item.badge}
                  </span>
                )}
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
                    className={`nav-item !py-1.5 ${active ? "nav-item-active" : ""}`}
                  >
                    <Icon className="h-4 w-4 shrink-0" style={active ? { color: "var(--accent)" } : undefined} />
                    <span className="truncate">{item.label}</span>
                  </button>
                );
              })}
            </div>
          )}
        </nav>

        {/* Bottom pinned block: sync status + Settings */}
        <div className="mt-auto shrink-0 space-y-1 border-t border-[var(--border)] p-3">
          <button
            type="button"
            onClick={() => void handleQuickSync()}
            className="flex w-full items-center justify-between gap-2 rounded-lg border border-[var(--border)] bg-[var(--surface-2)]/60 px-3 py-1.5 text-left text-xs text-[var(--muted)] transition-colors hover:bg-[var(--surface-2)] hover:text-[var(--text)]"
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
            className={`nav-item font-medium ${tab === "settings" ? "nav-item-active" : ""}`}
          >
            <Settings className="h-4 w-4 shrink-0" style={tab === "settings" ? { color: "var(--accent)" } : undefined} />
            {tr.nav.settings}
          </button>
          <button
            type="button"
            onClick={() => openExternalURL("https://sipocheno.github.io/ediary/#/docs/getting-started")}
            className="nav-item"
          >
            <BookOpen className="h-4 w-4 shrink-0" />
            {lang === "ru" ? "Документация" : "Documentation"}
          </button>
        </div>
      </aside>

      {/* Main content: sole vertical scroll container with stable scrollbar gutter */}
      <main
        className={`main-scroll h-full min-w-0 flex-1 overflow-y-auto px-3 pb-24 sm:px-8 sm:pb-10 ${
          appInfo.desktop_mode ? "pt-10" : "pt-4 sm:pt-6"
        }`}
      >
        <div className="mx-auto max-w-5xl">
          {(offlineSavedAt || outboxPending > 0) && (
            <div className="card mb-4 flex items-center justify-between gap-2 border-[var(--warn)]/40 bg-[var(--warn-soft)]/40 px-4 py-2 text-xs text-[var(--warn)]">
              <div className="flex items-center gap-2">
                <WifiOff className="h-3.5 w-3.5 shrink-0" />
                <span>
                  {outboxPending > 0
                    ? lang === "ru"
                      ? `Офлайн · ${outboxPending} изм. ждут отправки`
                      : `Offline · ${outboxPending} pending sync`
                    : lang === "ru"
                      ? `Офлайн-просмотр (обновлено ${formatSnapshotTimestamp(offlineSavedAt!, lang)})`
                      : `Offline view (updated ${formatSnapshotTimestamp(offlineSavedAt!, lang)})`}
                </span>
              </div>
              {outboxPending > 0 && (
                <button
                  type="button"
                  className="btn btn-secondary !px-2 !py-0.5 !text-[11px]"
                  onClick={() => {
                    void flushOutbox()
                      .then((r) => {
                        setOutboxPending(r.remaining);
                        if (r.applied > 0 || r.attachmentsSynced > 0) void loadDiary();
                      })
                      .catch(() => {});
                  }}
                >
                  {lang === "ru" ? "Отправить" : "Sync now"}
                </button>
              )}
            </div>
          )}

          {updateInfo?.available && (
            <div className="card mb-4 flex flex-wrap items-center justify-between gap-2 border-[var(--accent)]/40 bg-[var(--accent-soft)]/50 px-4 py-2.5 text-sm">
              <span>
                {tr.settings.updateAvailable}: ediary v{updateInfo.latest_version}
                {dlState.state === "downloading" ? ` (${dlState.percent ?? 0}%)` : ""}
                {dlState.state === "ready" && dlState.verified ? " • SHA-256 ✓" : ""}
              </span>
              {dlState.state === "ready" && dlState.file_path ? (
                <button
                  type="button"
                  className="btn btn-primary !py-1 !text-xs"
                  onClick={() => {
                    void api("/api/v1/updates/install", {
                      method: "POST",
                      body: JSON.stringify({ file_path: dlState.file_path }),
                    }).catch(() => {
                      openExternalURL(updateInfo.download_url || updateInfo.release_url || "");
                    });
                  }}
                >
                  {lang === "ru" ? "Установить и перезапустить" : "Install & Restart"}
                </button>
              ) : appInfo.desktop_mode ? (
                <button
                  type="button"
                  disabled={dlState.state === "downloading"}
                  className="btn btn-primary !py-1 !text-xs"
                  onClick={() => void handleOneClickUpdate()}
                >
                  {dlState.state === "downloading"
                    ? `${lang === "ru" ? "Загрузка" : "Downloading"}…`
                    : tr.settings.downloadUpdate}
                </button>
              ) : (
                <button
                  type="button"
                  onClick={() =>
                    openExternalURL(updateInfo.download_url || updateInfo.release_url || "")
                  }
                  className="btn btn-primary !py-1 !text-xs"
                >
                  {tr.settings.downloadUpdate}
                </button>
              )}
            </div>
          )}

          <ViewErrorBoundary
            fallbackTitle={tr.errors.generic}
            retryLabel={tr.retry}
            resetKey={tab}
          >
            <Suspense fallback={<div className="skeleton h-40 w-full" />}>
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
                lang={lang}
                owner={summary?.summary?.owner ?? appInfo.owner}
                academicYear={summary?.summary?.academic_year ?? ""}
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
                lang={lang}
                items={homeworks}
                parsedMap={hwParsed}
                onReload={() => void loadDiary()}
                onToggleHW={(id) => void handleToggleHW(id)}
                onUndo={() => {
                  void api("/api/v1/undo", { method: "POST", body: JSON.stringify({}) })
                    .then(() => loadDiary())
                    .catch(() => {});
                }}
                onToast={(msg, tone, undoAction) => pushToast(msg, tone, undoAction)}
              />
            )}
            {tab === "schedule" && (
              <ScheduleView
                tr={tr}
                lang={lang}
                owner={summary?.summary?.owner ?? appInfo.owner}
                lessons={lessons}
                activities={activities}
                onReload={() => void loadDiary()}
                onToast={(msg, tone) => pushToast(msg, tone)}
              />
            )}
            {tab === "teachers" && (
              <TeachersView
                lang={lang}
                grades={grades}
                lessons={lessons}
                onOpenTab={(next) => setTab(next)}
                onReload={() => void loadDiary()}
                onToast={(msg, tone) => pushToast(msg, tone)}
              />
            )}
            {tab === "family" && (
              <FamilyView
                lang={lang}
                onSwitchProfile={(nextId) => {
                  void api("/api/v1/profiles/switch", {
                    method: "POST",
                    body: JSON.stringify({ id: nextId }),
                  }).then(() => {
                    setSummary(null);
                    setGrades([]);
                    setRemarks([]);
                    setFinalGrades([]);
                    setPeriods([]);
                    setRadar([]);
                    setHomeworks([]);
                    setLessons([]);
                    setActivities([]);
                    setAccounts([]);
                    setTab("overview");
                    void loadInfo();
                    void loadDiary();
                  });
                }}
              />
            )}
            {tab === "university" && (
              <UniversityView
                lang={lang}
                onReload={() => void loadDiary()}
                onToast={(msg, tone) => pushToast(msg, tone)}
              />
            )}
            {tab === "attestat" && <AttestatView lang={lang} />}
            {tab === "remarks" && (
              <RemarksView
                lang={lang}
                remarks={remarks}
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
            </Suspense>
          </ViewErrorBoundary>
        </div>
      </main>

      {/* Mobile / Android Bottom Nav (44x44px tap targets + "More" sheet) */}
      <nav className="fixed right-0 bottom-0 left-0 z-40 flex items-center justify-around border-t border-[var(--border)] bg-[var(--surface)] px-1 pt-1 pb-[max(0.4rem,env(safe-area-inset-bottom))] sm:hidden">
        {coreNav.slice(0, 4).map((item) => {
          const Icon = item.icon;
          const active = tab === item.id;
          return (
            <button
              key={item.id}
              type="button"
              onClick={() => setTab(item.id)}
              className={`flex min-h-[44px] min-w-[44px] flex-1 flex-col items-center justify-center gap-0.5 rounded-md px-1 py-1 text-[10px] font-medium ${
                active ? "text-[var(--accent)]" : "text-[var(--muted)]"
              }`}
            >
              <Icon className="h-5 w-5" />
              <span className="truncate">{item.label}</span>
            </button>
          );
        })}
        <button
          type="button"
          onClick={() => setMoreOpen(true)}
          className={`flex min-h-[44px] min-w-[44px] flex-1 flex-col items-center justify-center gap-0.5 rounded-md px-1 py-1 text-[10px] font-medium ${
            moreOpen ? "text-[var(--accent)]" : "text-[var(--muted)]"
          }`}
        >
          <Menu className="h-5 w-5" />
          <span>{lang === "ru" ? "Ещё" : "More"}</span>
        </button>
      </nav>

      {/* Mobile "More" Bottom Sheet */}
      {moreOpen && (
        <div
          className="fixed inset-0 z-50 flex items-end bg-black/50 sm:hidden"
          onMouseDown={(e) => {
            if (e.target === e.currentTarget) setMoreOpen(false);
          }}
        >
          <div className="w-full rounded-t-xl border-t border-[var(--border)] bg-[var(--surface)] p-4 pb-[max(1.25rem,env(safe-area-inset-bottom))]">
            <div className="mb-3 flex items-center justify-between">
              <span className="text-sm font-semibold">{lang === "ru" ? "Разделы" : "Menu"}</span>
              <button type="button" className="btn btn-ghost !p-2" onClick={() => setMoreOpen(false)}>
                <X className="h-4 w-4" />
              </button>
            </div>
            <div className="grid max-h-[60vh] grid-cols-2 gap-2 overflow-y-auto">
              {[...coreNav.slice(4), ...advancedNav].map((item) => {
                const Icon = item.icon;
                return (
                  <button
                    key={item.id}
                    type="button"
                    onClick={() => {
                      setTab(item.id);
                      setMoreOpen(false);
                    }}
                    className={`flex min-h-[44px] items-center gap-2 rounded-md border px-3 py-2 text-left text-xs font-medium ${
                      tab === item.id
                        ? "border-[var(--accent)] bg-[var(--accent-soft)] text-[var(--text)]"
                        : "border-[var(--border)] bg-[var(--bg)] text-[var(--text)]"
                    }`}
                  >
                    <Icon className="h-4 w-4 shrink-0 text-[var(--accent)]" />
                    <span className="truncate">{item.label}</span>
                  </button>
                );
              })}
              <button
                type="button"
                onClick={() => {
                  setSettingsSubTab("general");
                  setTab("settings");
                  setMoreOpen(false);
                }}
                className="flex min-h-[44px] items-center gap-2 rounded-md border border-[var(--border)] bg-[var(--bg)] px-3 py-2 text-left text-xs font-medium"
              >
                <Settings className="h-4 w-4 shrink-0 text-[var(--muted)]" />
                <span>{tr.nav.settings}</span>
              </button>
              <button
                type="button"
                onClick={() => {
                  setMoreOpen(false);
                  openExternalURL("https://sipocheno.github.io/ediary/#/docs/getting-started");
                }}
                className="flex min-h-[44px] items-center gap-2 rounded-md border border-[var(--border)] bg-[var(--bg)] px-3 py-2 text-left text-xs font-medium"
              >
                <BookOpen className="h-4 w-4 shrink-0 text-[var(--muted)]" />
                <span>{lang === "ru" ? "Документация" : "Docs"}</span>
              </button>
            </div>
          </div>
        </div>
      )}

      {/* About ediary Modal */}
      <Modal
        open={aboutOpen}
        title={lang === "ru" ? "О программе ediary" : "About ediary"}
        onClose={() => setAboutOpen(false)}
        maxWidth="max-w-sm"
      >
        <div className="space-y-4 text-center">
          <img src="/icon.svg" alt="ediary" className="mx-auto h-16 w-16 rounded-2xl shadow-sm" />
          <div>
            <div className="text-lg font-bold">ediary</div>
            <div className="text-xs text-[var(--muted)] tabular-nums">
              v{appInfo.version}
            </div>
          </div>
          <p className="text-xs leading-relaxed text-[var(--muted)]">
            {lang === "ru"
              ? "Локальный учебный дневник и планировщик учёбы. Все ваши данные хранятся прямо на вашем устройстве."
              : "Local-first academic diary and study planner. All your data stays on your device."}
          </p>
          <div className="flex justify-center gap-2">
            <button
              type="button"
              className="btn btn-secondary !text-xs"
              onClick={() => openExternalURL("https://github.com/sipocheno/ediary")}
            >
              GitHub
            </button>
            <button
              type="button"
              className="btn btn-primary !text-xs"
              onClick={async () => {
                const res = await api<{ url: string }>("/api/v1/app/report-issue-url").catch(() => null);
                if (res?.url) openExternalURL(res.url);
              }}
            >
              {lang === "ru" ? "Сообщить о проблеме" : "Report issue"}
            </button>
          </div>
        </div>
      </Modal>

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
