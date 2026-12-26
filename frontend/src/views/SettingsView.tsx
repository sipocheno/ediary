import { useEffect, useState } from "react";
import { RelaySyncPanel } from "../components/RelaySyncPanel";
import { CalDAVSyncPanel } from "../components/CalDAVSyncPanel";
import {
  CheckCircle2,
  Copy,
  Database,
  Download,
  History,
  Laptop,
  QrCode,
  RefreshCw,
  RotateCcw,
  ScanText,
  Send,
  Smartphone,
  Terminal,
  Trash2,
  Upload,
  Wrench,
} from "lucide-react";
import {
  api,
  APIError,
  type AppInfo,
  type ExternalProfile,
  type ProviderAccount,
  type ProviderDescriptor,
} from "../api/client";
import type { Catalog, Lang } from "../i18n/catalog";
import { BUILTIN_THEMES } from "../themes/themes";
import { isIOSNeedsInstall, isPushSupported, isSecureOriginForPWA, subscribeWebPush, unsubscribeWebPush } from "../utils/push";
import {
  clearNativePortalCookies,
  hasNativeQRScanner,
  isMobileNative,
  syncNativeOfflineMode,
  triggerNativeQRScan,
} from "../utils/platform";
import { Modal, ToggleSwitch } from "../components/Modal";

type SettingsTab =
  | "general"
  | "providers"
  | "desktop"
  | "phone"
  | "telegram"
  | "data"
  | "dev";

const MODULE_KEYS = [
  "analytics",
  "planner",
  "focus",
  "exams",
  "cards",
  "reading",
  "weekly",
  "attendance",
  "history",
] as const;

export function SettingsView({
  tr,
  lang,
  appInfo,
  activeProfileId,
  periodMode = "quarters",
  initialTab = "general",
  onLangChange,
  onThemeChange,
  onRefreshInfo,
  onReloadDiary,
  onToast,
}: {
  tr: Catalog;
  lang: Lang;
  appInfo: AppInfo;
  activeProfileId?: string;
  periodMode?: string;
  initialTab?: SettingsTab;
  onLangChange: (l: Lang) => void;
  onThemeChange: (t: string) => void;
  onRefreshInfo: () => void;
  onReloadDiary: () => void;
  onToast: (msg: string, tone?: "default" | "ok" | "error") => void;
}) {
  const [tab, setTab] = useState<SettingsTab>(initialTab);
  const [owner, setOwner] = useState(appInfo.owner);
  const [newProfileName, setNewProfileName] = useState("");
  const [providers, setProviders] = useState<ProviderDescriptor[]>([]);
  const [accounts, setAccounts] = useState<ProviderAccount[]>([]);
  const [syncHistoryByAccount, setSyncHistoryByAccount] = useState<
    Record<number, Array<{ id: number; label: string; created_at: string }>>
  >({});
  const [syncingId, setSyncingId] = useState<number | null>(null);
  const [altInput, setAltInput] = useState("");
  const [altOpen, setAltOpen] = useState(false);
  const [altProvider, setAltProvider] = useState("spb");
  const [mesContour, setMesContour] = useState("https://school.mos.ru");
  const [mesCustomURL, setMesCustomURL] = useState("");
  const [profiles, setProfiles] = useState<ExternalProfile[]>([]);
  const [peerURL, setPeerURL] = useState(() => {
    try {
      return localStorage.getItem("ediary_peer_url") ?? "";
    } catch {
      return "";
    }
  });
  const [peerSyncing, setPeerSyncing] = useState(false);
  const [peerResult, setPeerResult] = useState("");
  const [peerFPs, setPeerFPs] = useState<Record<string, string>>(() => {
    try {
      const raw = localStorage.getItem("ediary_peer_tls_fps");
      return raw ? (JSON.parse(raw) as Record<string, string>) : {};
    } catch {
      return {};
    }
  });
  const [fpMismatch, setFpMismatch] = useState<{ host: string; expected: string; observed: string } | null>(null);
  const savePeerFP = (host: string, fp: string) => {
    setPeerFPs((prev) => {
      const next = { ...prev };
      if (fp) next[host] = fp;
      else delete next[host];
      try {
        localStorage.setItem("ediary_peer_tls_fps", JSON.stringify(next));
      } catch {
        // ignore storage errors
      }
      return next;
    });
  };
  const peerHostKey = (raw: string): string => {
    try {
      const u = new URL(raw.trim());
      return u.origin.toLowerCase();
    } catch {
      return "";
    }
  };
  const [discovering, setDiscovering] = useState(false);
  const [discoveredPeers, setDiscoveredPeers] = useState<Array<{ name: string; url: string; version?: string }>>([]);
  const [syncLocalProfile, setSyncLocalProfile] = useState(activeProfileId ?? appInfo.active_profile_id ?? "local");
  const [syncRemoteProfile, setSyncRemoteProfile] = useState("");
  const [remoteProfiles, setRemoteProfiles] = useState<Array<{ id: string; name: string; kind: string }>>([]);
  const [loadingRemoteProfiles, setLoadingRemoteProfiles] = useState(false);
  const [ocrQueueCount, setOcrQueueCount] = useState(0);
  const [ocrBusy, setOcrBusy] = useState(false);
  const [lan, setLan] = useState({
    enabled: appInfo.desktop.lan_access,
    url: appInfo.desktop.lan_url ?? "",
    qr: appInfo.desktop.lan_qr ?? "",
  });
  const [tgToken, setTgToken] = useState("");
  const [tgStatus, setTgStatus] = useState<{
    configured?: boolean;
    running?: boolean;
    username?: string;
    last_error?: string;
    token_masked?: string;
    pair_code?: string;
    users?: Array<{ user_id: number; username?: string; first_name?: string }>;
  }>({});
  const [csvOpen, setCsvOpen] = useState(false);
  const [csvText, setCsvText] = useState("");
  const [mcpConfig, setMcpConfig] = useState("");
  const [doctorOut, setDoctorOut] = useState("");
  const [copied, setCopied] = useState(false);
  const [cloudDir, setCloudDir] = useState("");
  const [cloudPass, setCloudPass] = useState("");
  const [icsStatus, setIcsStatus] = useState<{ enabled?: boolean; url?: string }>({});
  const [hotkey, setHotkey] = useState(appInfo.desktop.quick_capture_hotkey ?? "CmdOrCtrl+Shift+E");
  const [curPin, setCurPin] = useState("");
  const [newPin, setNewPin] = useState("");
  const [recoveryCode, setRecoveryCode] = useState("");
  const [updBusy, setUpdBusy] = useState(false);
  const [accessStatus, setAccessStatus] = useState<{ supported: boolean; trusted: boolean; os: string } | null>(null);
  const [bundlePass, setBundlePass] = useState("");
  const [bundleBusy, setBundleBusy] = useState(false);
  const [bundlePreview, setBundlePreview] = useState<{
    dataB64: string;
    passphrase: string;
    manifest: { app_version: string; schema_version: number; created_at: string; profiles_count: number; encrypted?: boolean };
  } | null>(null);
  const [bundleRestorePass, setBundleRestorePass] = useState("");
  const [bundlePendingB64, setBundlePendingB64] = useState<string | null>(null);
  const [installPrompt, setInstallPrompt] = useState<{ prompt: () => Promise<void> } | null>(null);

  useEffect(() => {
    const onBIP = (e: Event) => {
      e.preventDefault();
      setInstallPrompt(e as unknown as { prompt: () => Promise<void> });
    };
    window.addEventListener("beforeinstallprompt", onBIP);
    return () => window.removeEventListener("beforeinstallprompt", onBIP);
  }, []);

  useEffect(() => {
    api<{ deferred_queue_count?: number }>("/api/v1/ocr/status")
      .then((res) => setOcrQueueCount(res.deferred_queue_count ?? 0))
      .catch(() => {});
  }, []);

  const checkAccessibility = async () => {
    try {
      const res = await api<{ supported: boolean; trusted: boolean; os: string }>("/api/v1/desktop/accessibility");
      setAccessStatus(res);
    } catch {
      // ignore
    }
  };

  const loadProviders = async () => {
    try {
      const res = await api<{ providers: ProviderDescriptor[]; accounts: ProviderAccount[] }>(
        "/api/v1/providers",
      );
      setProviders(res.providers ?? []);
      const accts = res.accounts ?? [];
      setAccounts(accts);
      const nextHist: Record<number, Array<{ id: number; label: string; created_at: string }>> = {};
      await Promise.all(
        accts.map(async (a) => {
          try {
            const hist = await api<{ items: Array<{ id: number; label: string; created_at: string }> }>(
              `/api/v1/providers/accounts/${a.id}/history`,
            );
            nextHist[a.id] = hist.items ?? [];
          } catch {
            nextHist[a.id] = [];
          }
        }),
      );
      setSyncHistoryByAccount(nextHist);
    } catch {
      // ignore
    }
  };

  useEffect(() => {
    setTab(initialTab);
  }, [initialTab]);

  useEffect(() => {
    setOwner(appInfo.owner);
  }, [appInfo.owner]);

  useEffect(() => {
    setSyncLocalProfile(activeProfileId ?? appInfo.active_profile_id ?? "local");
  }, [activeProfileId, appInfo.active_profile_id]);

  useEffect(() => {
    if (tab === "providers") void loadProviders();
    if (tab === "phone") {
      api<{ enabled: boolean; url: string; qr: string }>("/api/v1/desktop/lan")
        .then(setLan)
        .catch(() => {});
    }
    if (tab === "telegram") {
      api<typeof tgStatus>("/api/v1/telegram/status")
        .then(setTgStatus)
        .catch(() => {});
    }
    if (tab === "dev") {
      api<{ config: string }>("/api/v1/desktop/mcp-config")
        .then((r) => setMcpConfig(r.config ?? ""))
        .catch(() => {});
    }
    if (tab === "desktop") {
      void checkAccessibility();
    }
    if (tab === "data") {
      api<{ dir?: string }>("/api/v1/sync/cloud")
        .then((r) => setCloudDir(r.dir ?? ""))
        .catch(() => {});
      api<{ enabled?: boolean; url?: string }>("/api/v1/calendar/status")
        .then(setIcsStatus)
        .catch(() => {});
    }
  }, [tab, activeProfileId]);

  const patchConfig = async (patch: Record<string, unknown>) => {
    try {
      await api("/api/v1/config", { method: "PATCH", body: JSON.stringify(patch) });
      onRefreshInfo();
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    }
  };

  const syncAccount = async (id: number) => {
    setSyncingId(id);
    try {
      await api(`/api/v1/providers/accounts/${id}/sync`, { method: "POST" });
      await loadProviders();
      onReloadDiary();
      onToast(tr.syncedJustNow, "ok");
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    } finally {
      setSyncingId(null);
    }
  };

  const rollbackSync = async (acctId: number, undoId: number) => {
    try {
      await api(`/api/v1/providers/accounts/${acctId}/rollback`, {
        method: "POST",
        body: JSON.stringify({ undo_id: undoId }),
      });
      await loadProviders();
      onReloadDiary();
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    }
  };

  const disconnectAccount = async (id: number) => {
    if (!window.confirm(tr.settings.disconnectConfirm)) return;
    try {
      await api(`/api/v1/providers/accounts/${id}`, { method: "DELETE" });
      await loadProviders();
      onRefreshInfo();
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    }
  };

  const resolvedMesBaseURL =
    mesContour === "custom" ? mesCustomURL.trim() : mesContour;

  const connectProvider = async (providerID: string) => {
    try {
      const payload =
        providerID === "mes" && resolvedMesBaseURL
          ? { base_url: resolvedMesBaseURL }
          : {};
      const res = await api<{ desktop_only?: boolean; opened?: boolean }>(
        `/api/v1/providers/${providerID}/connect`,
        { method: "POST", body: JSON.stringify(payload) },
      );
      if (res.desktop_only) {
        setAltProvider(providerID);
        setAltOpen(true);
      } else {
        onToast(tr.settings.signInOpened);
      }
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
      setAltProvider(providerID);
      setAltOpen(true);
    }
  };

  const submitAltAuth = async () => {
    try {
      const payload: Record<string, string> = { input: altInput };
      if (altProvider === "mes" && resolvedMesBaseURL) {
        payload.base_url = resolvedMesBaseURL;
      }
      const res = await api<{ profiles: ExternalProfile[] }>(
        `/api/v1/providers/${altProvider}/auth`,
        {
          method: "POST",
          body: JSON.stringify(payload),
        },
      );
      if (res.profiles?.length === 1) {
        await addProfile(res.profiles[0], altProvider);
      } else {
        setProfiles(res.profiles ?? []);
      }
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    }
  };

  const addProfile = async (p: ExternalProfile, providerID = altProvider) => {
    await api("/api/v1/providers/accounts", {
      method: "POST",
      body: JSON.stringify({
        provider: providerID,
        external_account_id: p.external_id,
        display_name: p.full_name,
        school: p.school ?? "",
        class_name: p.class_name ?? "",
        sync_now: true,
      }),
    });
    setAltOpen(false);
    setAltInput("");
    setProfiles([]);
    await loadProviders();
    onRefreshInfo();
    onReloadDiary();
  };

  const toggleLAN = async (enabled: boolean) => {
    try {
      const res = await api<{ enabled: boolean; url: string; qr: string }>(
        "/api/v1/desktop/lan",
        { method: "POST", body: JSON.stringify({ enabled }) },
      );
      setLan(res);
      onRefreshInfo();
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    }
  };

  const toggleAutostart = async (enabled: boolean) => {
    try {
      await api("/api/v1/desktop/autostart", {
        method: "POST",
        body: JSON.stringify({ enabled }),
      });
      onRefreshInfo();
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    }
  };

  const saveTelegram = async () => {
    try {
      await api("/api/v1/telegram/configure", {
        method: "POST",
        body: JSON.stringify({ action: "save", token: tgToken }),
      });
      setTgToken("");
      const st = await api<typeof tgStatus>("/api/v1/telegram/status");
      setTgStatus(st);
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    }
  };

  const hideDesktopOnly = isMobileNative();
  const tabs: Array<{ id: SettingsTab; label: string; icon: typeof Wrench }> = [
    { id: "general", label: tr.settings.tabs.general, icon: Wrench },
    { id: "providers", label: tr.settings.tabs.providers, icon: RefreshCw },
    ...(!hideDesktopOnly ? [{ id: "desktop" as SettingsTab, label: tr.settings.tabs.desktop, icon: Laptop }] : []),
    { id: "phone", label: lang === "ru" ? "ПК ↔ Android" : "PC ↔ Android", icon: Smartphone },
    { id: "telegram", label: tr.settings.tabs.telegram, icon: Send },
    { id: "data", label: tr.settings.tabs.data, icon: Database },
    ...(!hideDesktopOnly ? [{ id: "dev" as SettingsTab, label: tr.settings.tabs.dev, icon: Terminal }] : []),
  ];

  return (
    <div className="space-y-5">
      <h1 className="text-2xl font-bold tracking-tight">{tr.settings.title}</h1>

      <div className="flex flex-wrap gap-1.5 rounded-2xl bg-[var(--surface-2)] p-1.5">
        {tabs.map((item) => {
          const Icon = item.icon;
          const active = tab === item.id;
          return (
            <button
              key={item.id}
              type="button"
              onClick={() => setTab(item.id)}
              className={`btn !px-3 !py-1.5 !text-xs ${
                active ? "bg-[var(--surface)] shadow-sm text-[var(--text)]" : "btn-ghost"
              }`}
            >
              <Icon className="h-3.5 w-3.5" />
              {item.label}
            </button>
          );
        })}
      </div>

      {tab === "general" && (
        <div className="space-y-4">
          <div className="card space-y-3 p-5">
            <div>
              <div className="font-semibold">{tr.settings.profilesTitle}</div>
              <div className="text-xs text-[var(--muted)]">{tr.settings.profilesDesc}</div>
            </div>
            <div className="space-y-2">
              {(appInfo.profiles ?? []).map((p) => {
                const active = p.id === (appInfo.active_profile_id ?? "local");
                return (
                  <div
                    key={p.id}
                    className={`flex items-center justify-between gap-3 rounded-xl border px-3 py-2 text-sm ${
                      active
                        ? "border-[var(--accent)] bg-[var(--accent-soft)]/40"
                        : "border-[var(--border)]"
                    }`}
                  >
                    <div className="min-w-0">
                      <div className="flex items-center gap-2">
                        <span className="truncate font-medium">{p.name}</span>
                        <span className="badge bg-[var(--surface-2)] text-[var(--muted)] !text-[10px]">
                          {p.kind === "synced" ? tr.settings.profileSynced : tr.settings.profileLocal}
                        </span>
                      </div>
                    </div>
                    {active ? (
                      <span className="badge bg-[var(--ok-soft)] text-[var(--ok)]">
                        {tr.settings.profileActive}
                      </span>
                    ) : (
                      <button
                        type="button"
                        className="btn btn-secondary !px-2.5 !py-1 !text-xs"
                        onClick={async () => {
                          try {
                            await api("/api/v1/profiles/switch", {
                              method: "POST",
                              body: JSON.stringify({ id: p.id }),
                            });
                            onRefreshInfo();
                            onReloadDiary();
                          } catch (err) {
                            onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
                          }
                        }}
                      >
                        {tr.settings.profileSwitch}
                      </button>
                    )}
                  </div>
                );
              })}
            </div>
            <div className="flex gap-2 pt-1">
              <input
                className="input !py-1.5 !text-xs"
                value={newProfileName}
                onChange={(e) => setNewProfileName(e.target.value)}
                placeholder={tr.settings.profileNewPlaceholder}
              />
              <button
                type="button"
                className="btn btn-secondary !py-1.5 !text-xs"
                disabled={!newProfileName.trim()}
                onClick={async () => {
                  try {
                    await api("/api/v1/profiles", {
                      method: "POST",
                      body: JSON.stringify({ name: newProfileName.trim() }),
                    });
                    setNewProfileName("");
                    onRefreshInfo();
                    onReloadDiary();
                  } catch (err) {
                    onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
                  }
                }}
              >
                {tr.settings.profileCreate}
              </button>
            </div>
            <div className="flex flex-wrap items-center justify-between gap-3 border-t border-[var(--border)] pt-3">
              <div>
                <div className="text-xs font-medium">
                  {lang === "ru" ? "Офлайн-режим" : "Offline mode"}
                </div>
                <div className="text-[11px] text-[var(--muted)]">
                  {lang === "ru"
                    ? "Отключает автообновление при запуске, фоновую синхронизацию и сетевые проверки."
                    : "Disables auto-refresh on launch, background sync, and network checks."}
                </div>
              </div>
              <ToggleSwitch
                checked={Boolean(appInfo.offline_mode)}
                onChange={(v) => {
                  syncNativeOfflineMode(v);
                  void patchConfig({ offline_mode: v });
                }}
              />
            </div>
            <div className="flex flex-wrap items-center justify-between gap-3 border-t border-[var(--border)] pt-3">
              <div>
                <div className="text-xs font-medium">
                  {lang === "ru" ? "Распознавание фото ДЗ (OCR)" : "Homework photo OCR"}
                </div>
                <div className="text-[11px] text-[var(--muted)]">
                  {hideDesktopOnly
                    ? lang === "ru"
                      ? "Загрузите компактные модели RU/EN (~8 МБ) или отправьте фото на ПК через синхронизацию."
                      : "Download compact RU/EN models (~8 MB) or queue photos for PC OCR after sync."
                    : ocrQueueCount > 0
                      ? lang === "ru"
                        ? `В очереди с телефона: ${ocrQueueCount} фото`
                        : `Queued from phone: ${ocrQueueCount} photos`
                      : lang === "ru"
                        ? "Фото с телефона распознаются локально после синхронизации."
                        : "Photos synced from phone are recognized locally on this PC."}
                </div>
              </div>
              {hideDesktopOnly ? (
                <div className="flex gap-2">
                  <button
                    type="button"
                    disabled={ocrBusy}
                    className="btn btn-secondary !py-1 !text-xs"
                    onClick={async () => {
                      setOcrBusy(true);
                      try {
                        await api("/api/v1/ocr/models/download", {
                          method: "POST",
                          body: JSON.stringify({ languages: ["rus", "eng"] }),
                        });
                        onToast(lang === "ru" ? "Модели RU/EN загружены" : "RU/EN models downloaded", "ok");
                      } catch (err) {
                        onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
                      } finally {
                        setOcrBusy(false);
                      }
                    }}
                  >
                    <Download className="h-3.5 w-3.5" />
                    {lang === "ru" ? "Скачать RU/EN" : "Download RU/EN"}
                  </button>
                  <button
                    type="button"
                    disabled={ocrBusy}
                    className="btn btn-ghost !py-1 !text-xs"
                    onClick={async () => {
                      setOcrBusy(true);
                      try {
                        await api("/api/v1/ocr/models", { method: "DELETE" });
                        onToast(lang === "ru" ? "Модели удалены" : "Models removed", "ok");
                      } catch (err) {
                        onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
                      } finally {
                        setOcrBusy(false);
                      }
                    }}
                  >
                    {tr.delete}
                  </button>
                </div>
              ) : (
                <button
                  type="button"
                  disabled={ocrBusy || ocrQueueCount === 0}
                  className="btn btn-secondary !py-1 !text-xs"
                  onClick={async () => {
                    setOcrBusy(true);
                    try {
                      const res = await api<{ processed?: number; skipped?: number }>("/api/v1/ocr/process-deferred", {
                        method: "POST",
                      });
                      setOcrQueueCount(res.skipped ?? 0);
                      onReloadDiary();
                      onToast(
                        lang === "ru"
                          ? `Распознано фото: ${res.processed ?? 0}`
                          : `Processed photos: ${res.processed ?? 0}`,
                        "ok",
                      );
                    } catch (err) {
                      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
                    } finally {
                      setOcrBusy(false);
                    }
                  }}
                >
                  <ScanText className="h-3.5 w-3.5" />
                  {lang === "ru" ? "Распознать очередь" : "Process queue"}
                </button>
              )}
            </div>
            <div className="flex flex-wrap items-center justify-between gap-3 border-t border-[var(--border)] pt-3">
              <div>
                <div className="text-xs font-medium">
                  {lang === "ru" ? "Формат обучения" : "Academic mode"}
                </div>
                <div className="text-[11px] text-[var(--muted)]">
                  {lang === "ru"
                    ? "«Вуз» включает 100-балльную БРС, зачёты, контрольные точки и сессию."
                    : "University enables 100-point BRS, pass/fail credits, checkpoints, and session exams."}
                </div>
              </div>
              <div className="flex gap-1.5">
                {(["school", "university"] as const).map((m) => (
                  <button
                    key={m}
                    type="button"
                    className={`btn !px-3 !py-1 !text-xs ${
                      (appInfo.academic_mode ?? "school") === m ? "btn-primary" : "btn-secondary"
                    }`}
                    onClick={async () => {
                      await api(`/api/v1/profiles/${appInfo.active_profile_id ?? "local"}/academic-mode`, {
                        method: "POST",
                        body: JSON.stringify({ academic_mode: m }),
                      });
                      onRefreshInfo();
                      onReloadDiary();
                    }}
                  >
                    {m === "school" ? (lang === "ru" ? "Школа" : "School") : lang === "ru" ? "Вуз / БРС" : "University"}
                  </button>
                ))}
              </div>
            </div>
          </div>

          <div className="card space-y-4 p-5">
            <div className="grid gap-4 sm:grid-cols-2">
              <div>
                <label className="text-xs font-medium text-[var(--muted)]">{tr.settings.owner}</label>
                <div className="mt-1 flex gap-2">
                  <input
                    className="input"
                    value={owner}
                    onChange={(e) => setOwner(e.target.value)}
                  />
                  <button
                    type="button"
                    className="btn btn-secondary"
                    onClick={() => void patchConfig({ owner })}
                  >
                    {tr.save}
                  </button>
                </div>
              </div>
              <div>
                <label className="text-xs font-medium text-[var(--muted)]">{tr.settings.language}</label>
                <div className="mt-1 flex gap-2">
                  <button
                    type="button"
                    className={`btn flex-1 ${lang === "ru" ? "btn-primary" : "btn-secondary"}`}
                    onClick={() => onLangChange("ru")}
                  >
                    Русский
                  </button>
                  <button
                    type="button"
                    className={`btn flex-1 ${lang === "en" ? "btn-primary" : "btn-secondary"}`}
                    onClick={() => onLangChange("en")}
                  >
                    English
                  </button>
                </div>
              </div>
              <div className="sm:col-span-2">
                <label className="text-xs font-medium text-[var(--muted)]">
                  {tr.settings.periodModeLabel}
                </label>
                <div className="mt-1 grid grid-cols-3 gap-2">
                  {[
                    ["quarters", tr.settings.periodQuarters],
                    ["trimesters", tr.settings.periodTrimesters],
                    ["semesters", tr.settings.periodSemesters],
                  ].map(([id, label]) => (
                    <button
                      key={id}
                      type="button"
                      className={`btn !py-1.5 !text-xs ${
                        periodMode === id ? "btn-primary" : "btn-secondary"
                      }`}
                      onClick={async () => {
                        await patchConfig({ period_mode: id });
                        onReloadDiary();
                      }}
                    >
                      {label}
                    </button>
                  ))}
                </div>
              </div>
            </div>

            <div>
              <label className="text-xs font-medium text-[var(--muted)]">{tr.settings.theme}</label>
              <div className="mt-2 grid grid-cols-2 gap-2 sm:grid-cols-4">
                <button
                  type="button"
                  onClick={() => onThemeChange("auto")}
                  className={`rounded-xl border px-3 py-2 text-left text-xs font-medium ${
                    appInfo.theme === "auto"
                      ? "border-[var(--accent)] bg-[var(--accent-soft)]"
                      : "border-[var(--border)] hover:bg-[var(--surface-2)]"
                  }`}
                >
                  {tr.settings.themeAuto}
                </button>
                {BUILTIN_THEMES.map((th) => (
                  <button
                    key={th.id}
                    type="button"
                    onClick={() => onThemeChange(th.id)}
                    className={`flex items-center gap-2 rounded-xl border px-3 py-2 text-left text-xs font-medium ${
                      appInfo.theme === th.id
                        ? "border-[var(--accent)] bg-[var(--accent-soft)]"
                        : "border-[var(--border)] hover:bg-[var(--surface-2)]"
                    }`}
                  >
                    <span
                      className="h-3 w-3 shrink-0 rounded-full border border-black/15"
                      style={{ background: th.vars["--accent"] }}
                    />
                    <span className="truncate">{th.name}</span>
                  </button>
                ))}
              </div>
            </div>
          </div>

          <div className="card space-y-4 p-5">
            <div className="flex items-center justify-between gap-4">
              <div>
                <div className="font-semibold">{tr.settings.advancedMode}</div>
                <div className="text-xs text-[var(--muted)]">
                  {appInfo.ui_mode === "advanced"
                    ? tr.settings.advancedModeDesc
                    : tr.settings.simpleModeDesc}
                </div>
              </div>
              <ToggleSwitch
                checked={appInfo.ui_mode === "advanced"}
                onChange={(checked) =>
                  void patchConfig({ ui_mode: checked ? "advanced" : "simple" })
                }
              />
            </div>

            {appInfo.ui_mode === "advanced" && (
              <div className="border-t border-[var(--border)] pt-4">
                <div className="mb-2 text-xs font-medium text-[var(--muted)]">
                  {tr.settings.modules}
                </div>
                <div className="grid gap-2 sm:grid-cols-2">
                  {MODULE_KEYS.map((key) => {
                    const enabled = appInfo.enabled_modules?.[key] ?? true;
                    return (
                      <div
                        key={key}
                        className="flex items-center justify-between rounded-xl bg-[var(--surface-2)]/60 px-3 py-2 text-sm"
                      >
                        <span>{tr.nav[key]}</span>
                        <ToggleSwitch
                          checked={enabled}
                          onChange={(next) =>
                            void patchConfig({
                              enabled_modules: { ...appInfo.enabled_modules, [key]: next },
                            })
                          }
                        />
                      </div>
                    );
                  })}
                </div>
              </div>
            )}
          </div>
        </div>
      )}

      {tab === "providers" && (
        <div className="space-y-4">
          {accounts.map((acct) => (
            <div key={acct.id} className="card space-y-4 p-5">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                  <div className="flex items-center gap-2">
                    <h3 className="text-base font-semibold">{acct.display_name}</h3>
                    <span
                      className={`badge ${
                        acct.status === "connected"
                          ? "bg-[var(--ok-soft)] text-[var(--ok)]"
                          : "bg-[var(--danger-soft)] text-[var(--danger)]"
                      }`}
                    >
                      {acct.status === "connected" ? (
                        <CheckCircle2 className="h-3 w-3" />
                      ) : null}
                      {acct.status === "expired" ? tr.sessionExpired : acct.provider.toUpperCase()}
                    </span>
                  </div>
                  <div className="mt-0.5 text-xs text-[var(--muted)]">
                    {[acct.school, acct.class_name].filter(Boolean).join(" • ")}
                  </div>
                  <div className="mt-1 text-xs text-[var(--muted)] tabular-nums">
                    {tr.settings.lastSync}:{" "}
                    {acct.last_sync_at
                      ? new Date(acct.last_sync_at).toLocaleString()
                      : tr.settings.neverSynced}
                  </div>
                  {acct.last_error && (
                    <div className="mt-2 text-xs text-[var(--danger)]">{acct.last_error}</div>
                  )}
                </div>
                <div className="flex flex-wrap gap-2">
                  <button
                    type="button"
                    disabled={syncingId === acct.id}
                    className="btn btn-primary !text-xs"
                    onClick={() => void syncAccount(acct.id)}
                  >
                    <RefreshCw className={`h-3.5 w-3.5 ${syncingId === acct.id ? "animate-spin" : ""}`} />
                    {syncingId === acct.id ? tr.syncing : tr.syncNow}
                  </button>
                  <button
                    type="button"
                    className="btn btn-secondary !text-xs"
                    onClick={() => void connectProvider(acct.provider)}
                  >
                    {tr.signInAgain}
                  </button>
                  <button
                    type="button"
                    className="btn btn-ghost !text-xs"
                    onClick={async () => {
                      clearNativePortalCookies();
                      await api(`/api/v1/providers/${acct.provider}/clear-cookies`, { method: "POST" }).catch(() => {});
                      void connectProvider(acct.provider);
                    }}
                  >
                    {tr.settings.anotherAccount}
                  </button>
                  <button
                    type="button"
                    className="btn btn-danger !text-xs"
                    onClick={() => void disconnectAccount(acct.id)}
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                    {tr.settings.disconnect}
                  </button>
                </div>
              </div>

              {(syncHistoryByAccount[acct.id]?.length ?? 0) > 0 && (
                <div className="border-t border-[var(--border)] pt-3">
                  <div className="mb-2 flex items-center gap-1.5 text-xs font-medium text-[var(--muted)]">
                    <History className="h-3.5 w-3.5" />
                    {tr.settings.syncHistory}
                  </div>
                  <div className="space-y-1.5">
                    {(syncHistoryByAccount[acct.id] ?? []).slice(0, 5).map((h) => (
                      <div
                        key={h.id}
                        className="flex items-center justify-between rounded-lg bg-[var(--surface-2)]/60 px-3 py-1.5 text-xs"
                      >
                        <span className="truncate">{h.label}</span>
                        <button
                          type="button"
                          className="btn btn-ghost !px-2 !py-0.5 !text-xs"
                          onClick={() => void rollbackSync(acct.id, h.id)}
                        >
                          <RotateCcw className="h-3 w-3" />
                          {tr.settings.rollbackSync}
                        </button>
                      </div>
                    ))}
                  </div>
                </div>
              )}
            </div>
          ))}

          <div className="card p-5">
            <h2 className="mb-3 text-sm font-semibold">{tr.settings.providersTitle}</h2>
            <div className="grid gap-3 sm:grid-cols-2">
              {providers.map((p) => {
                const isActive = p.status === "active";
                return (
                  <div
                    key={p.id}
                    className={`rounded-xl border p-4 ${
                      isActive
                        ? "border-[var(--accent)]/60"
                        : "border-[var(--border)] bg-[var(--surface-2)]/40 opacity-85"
                    }`}
                  >
                    <div className="flex items-start justify-between gap-2">
                      <div>
                        <div className="font-semibold">{p.name[lang] ?? p.name.ru}</div>
                        <div className="text-xs text-[var(--muted)]">{p.regions[lang] ?? p.regions.ru}</div>
                      </div>
                      {!isActive ? (
                        <span className="badge bg-[var(--surface-2)] text-[var(--muted)]">
                          {tr.comingSoon}
                        </span>
                      ) : p.beta ? (
                        <span className="badge bg-[var(--warn-soft)] text-[var(--warn)]">
                          {lang === "ru" ? "Бета" : "Beta"}
                        </span>
                      ) : null}
                    </div>
                    <p className="mt-2 text-xs text-[var(--muted)]">
                      {isActive
                        ? p.description[lang] ?? p.description.ru
                        : p.coming_soon_msg?.[lang] ?? tr.onboarding.csvHint}
                    </p>
                    {isActive && p.id === "mes" && (
                      <div className="mt-2.5 space-y-2">
                        <label className="block text-[11px] font-medium text-[var(--muted)]">
                          {tr.settings.mesContour}
                        </label>
                        <select
                          className="input !py-1 !text-xs"
                          value={mesContour}
                          onChange={(e) => setMesContour(e.target.value)}
                        >
                          <option value="https://school.mos.ru">{tr.settings.mesMoscow}</option>
                          <option value="https://myschool.mosreg.ru">{tr.settings.mesMosReg}</option>
                          <option value="custom">{tr.settings.mesCustom}</option>
                        </select>
                        {mesContour === "custom" && (
                          <input
                            className="input !py-1 !text-xs"
                            value={mesCustomURL}
                            onChange={(e) => setMesCustomURL(e.target.value)}
                            placeholder={tr.settings.mesCustomPlaceholder}
                          />
                        )}
                      </div>
                    )}
                    <div className="mt-3 flex flex-wrap gap-2">
                      {isActive ? (
                        <>
                          <button
                            type="button"
                            className="btn btn-primary !py-1.5 !text-xs"
                            onClick={() => void connectProvider(p.id)}
                          >
                            {tr.connect}
                          </button>
                          <button
                            type="button"
                            className="btn btn-ghost !py-1.5 !text-xs"
                            onClick={() => {
                              setAltProvider(p.id);
                              setAltOpen(true);
                            }}
                          >
                            {tr.onboarding.altLogin}
                          </button>
                        </>
                      ) : (
                        <button
                          type="button"
                          className="btn btn-secondary !py-1 !text-xs"
                          onClick={() => setCsvOpen(true)}
                        >
                          <Upload className="h-3.5 w-3.5" />
                          {tr.onboarding.importCsv}
                        </button>
                      )}
                    </div>
                  </div>
                );
              })}
            </div>
          </div>
        </div>
      )}

      {tab === "desktop" && (
        <div className="card divide-y divide-[var(--border)] p-5">
          <div className="flex items-center justify-between gap-4 pb-4">
            <div className="text-sm font-medium">{tr.settings.autostart}</div>
            <ToggleSwitch
              checked={appInfo.desktop.launch_at_login}
              onChange={(v) => void toggleAutostart(v)}
            />
          </div>
          <div className="flex items-center justify-between gap-4 py-4">
            <div className="text-sm font-medium">{tr.settings.minimizeToTray}</div>
            <ToggleSwitch
              checked={appInfo.desktop.minimize_to_tray}
              onChange={(v) => void patchConfig({ minimize_to_tray: v })}
            />
          </div>
          <div className="flex items-center justify-between gap-4 py-4">
            <div className="text-sm font-medium">{tr.settings.notifications}</div>
            <ToggleSwitch
              checked={appInfo.desktop.notifications}
              onChange={(v) => void patchConfig({ notifications: v })}
            />
          </div>
          <div className="space-y-3 py-4">
            <div className="flex items-center justify-between gap-4">
              <div>
                <div className="text-sm font-medium">
                  {lang === "ru" ? "Тихие часы" : "Quiet hours"}
                </div>
                <div className="text-xs text-[var(--muted)]">
                  {lang === "ru"
                    ? "Не присылать уведомления ночью (например, 22:00 – 07:30)."
                    : "Suppress notifications overnight (e.g. 22:00 – 07:30)."}
                </div>
              </div>
              <ToggleSwitch
                checked={Boolean(appInfo.desktop.quiet_hours_enabled)}
                onChange={(v) => void patchConfig({ quiet_hours_enabled: v })}
              />
            </div>
            {appInfo.desktop.quiet_hours_enabled && (
              <div className="flex flex-wrap items-center gap-2 text-xs">
                <input
                  type="time"
                  className="input !w-28 tabular-nums"
                  value={appInfo.desktop.quiet_hours_start ?? "22:00"}
                  onChange={(e) => void patchConfig({ quiet_hours_start: e.target.value })}
                />
                <span className="text-[var(--muted)]">—</span>
                <input
                  type="time"
                  className="input !w-28 tabular-nums"
                  value={appInfo.desktop.quiet_hours_end ?? "07:30"}
                  onChange={(e) => void patchConfig({ quiet_hours_end: e.target.value })}
                />
              </div>
            )}
            <div className="flex flex-wrap items-center justify-between gap-2 pt-2">
              <div>
                <div className="text-sm font-medium">
                  {lang === "ru" ? "Вечерний дайджест на завтра" : "Evening digest for tomorrow"}
                </div>
                <div className="text-xs text-[var(--muted)]">
                  {lang === "ru"
                    ? "Краткая сводка уроков, ДЗ и контрольных на следующий день."
                    : "Short summary of tomorrow's lessons, homework, and exams."}
                </div>
              </div>
              <div className="flex items-center gap-2">
                {appInfo.desktop.evening_digest_enabled && (
                  <input
                    type="time"
                    aria-label={lang === "ru" ? "Время вечернего дайджеста" : "Evening digest time"}
                    className="input !w-auto !py-1 !text-xs tabular-nums"
                    value={appInfo.desktop.evening_digest_time ?? "19:30"}
                    onChange={(e) => void patchConfig({ evening_digest_time: e.target.value })}
                  />
                )}
                <button
                  type="button"
                  className="btn btn-secondary !py-1 !text-xs"
                  onClick={async () => {
                    try {
                      const res = await api<{ text?: string; suppressed?: string }>("/api/v1/notifications/digest/send", { method: "POST" });
                      onToast(
                        res.suppressed
                          ? lang === "ru" ? "Тихие часы активны — уведомление отложено" : "Quiet hours active — suppressed"
                          : res.text || (lang === "ru" ? "Дайджест отправлен" : "Digest sent"),
                        "ok",
                      );
                    } catch {
                      onToast(tr.errors.generic, "error");
                    }
                  }}
                >
                  {lang === "ru" ? "Предпросмотр" : "Send test"}
                </button>
                <ToggleSwitch
                  checked={Boolean(appInfo.desktop.evening_digest_enabled)}
                  onChange={(v) => void patchConfig({ evening_digest_enabled: v })}
                />
              </div>
            </div>
          </div>
          <div className="flex items-center justify-between gap-4 py-4">
            <div className="text-sm font-medium">{tr.settings.checkUpdates}</div>
            <ToggleSwitch
              checked={appInfo.check_updates ?? true}
              onChange={(v) => void patchConfig({ check_updates: v })}
            />
          </div>
          <div className="space-y-2 py-4">
            <div className="text-sm font-medium">
              {lang === "ru" ? "Горячая клавиша быстрого захвата" : "Quick Capture global hotkey"}
            </div>
            <div className="flex flex-wrap gap-2">
              <input
                className="input max-w-xs font-mono text-xs"
                value={hotkey}
                onChange={(e) => setHotkey(e.target.value)}
                placeholder="CmdOrCtrl+Shift+E"
              />
              <button
                type="button"
                className="btn btn-secondary !py-1.5 !text-xs"
                onClick={() => void patchConfig({ quick_capture_hotkey: hotkey.trim() })}
              >
                {tr.save}
              </button>
            </div>
            {accessStatus?.supported && !accessStatus.trusted && (
              <div className="mt-2 space-y-2 rounded-xl border border-[var(--warn)]/40 bg-[var(--warn-soft)]/40 p-3 text-xs">
                <div className="font-semibold text-[var(--warn)]">
                  {lang === "ru"
                    ? "Нужно разрешение «Универсальный доступ» на macOS"
                    : "macOS Accessibility permission required"}
                </div>
                <ol className="list-decimal space-y-1 pl-4 text-[var(--muted)]">
                  <li>
                    {lang === "ru"
                      ? "Нажмите «Открыть настройки доступа» и включите переключатель рядом с ediary."
                      : "Click “Open Accessibility Settings” and toggle on ediary."}
                  </li>
                  <li>
                    {lang === "ru"
                      ? "Вернитесь сюда и нажмите «Проверить снова»."
                      : "Return here and click “Check again”."}
                  </li>
                </ol>
                <div className="flex flex-wrap gap-2 pt-1">
                  <button
                    type="button"
                    className="btn btn-secondary !py-1 !text-xs"
                    onClick={async () => {
                      await api("/api/v1/desktop/accessibility/open", { method: "POST" }).catch(() => {});
                    }}
                  >
                    {lang === "ru" ? "Открыть настройки доступа" : "Open Accessibility Settings"}
                  </button>
                  <button
                    type="button"
                    className="btn btn-ghost !py-1 !text-xs"
                    onClick={() => void checkAccessibility()}
                  >
                    {lang === "ru" ? "Проверить снова" : "Check again"}
                  </button>
                </div>
              </div>
            )}
          </div>
          <div className="space-y-2 py-4">
            <div className="text-sm font-medium">
              {lang === "ru" ? "Локальный PIN-код (защита на общем ПК)" : "Local PIN lock (shared computer)"}
            </div>
            <p className="text-xs text-[var(--muted)]">
              {appInfo.has_pin
                ? lang === "ru"
                  ? "PIN-код включён (хранится в хэшированном виде)."
                  : "PIN lock is enabled (stored hashed)."
                : lang === "ru"
                  ? "Не задан — вход без пароля."
                  : "Not set — unlocks immediately."}
            </p>
            <div className="flex flex-wrap gap-2">
              {appInfo.has_pin && (
                <input
                  type="password"
                  inputMode="numeric"
                  className="input max-w-36 !py-1.5 !text-xs"
                  value={curPin}
                  onChange={(e) => setCurPin(e.target.value)}
                  placeholder={lang === "ru" ? "Текущий PIN" : "Current PIN"}
                />
              )}
              <input
                type="password"
                inputMode="numeric"
                className="input max-w-36 !py-1.5 !text-xs"
                value={newPin}
                onChange={(e) => setNewPin(e.target.value)}
                placeholder={lang === "ru" ? "Новый PIN (4–16)" : "New PIN (4–16)"}
              />
              <button
                type="button"
                className="btn btn-secondary !py-1.5 !text-xs"
                onClick={async () => {
                  try {
                    const res = await api<{ recovery_code?: string }>("/api/v1/privacy/pin", {
                      method: "POST",
                      body: JSON.stringify({ current_pin: curPin, new_pin: newPin }),
                    });
                    setCurPin("");
                    setNewPin("");
                    if (res.recovery_code) {
                      setRecoveryCode(res.recovery_code);
                    }
                    onRefreshInfo();
                    onToast(lang === "ru" ? "PIN обновлён" : "PIN updated", "ok");
                  } catch (err) {
                    onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
                  }
                }}
              >
                {tr.save}
              </button>
              {appInfo.has_pin && (
                <button
                  type="button"
                  className="btn btn-danger !py-1.5 !text-xs"
                  onClick={async () => {
                    try {
                      await api("/api/v1/privacy/pin", {
                        method: "POST",
                        body: JSON.stringify({ current_pin: curPin, new_pin: "" }),
                      });
                      setCurPin("");
                      setRecoveryCode("");
                      onRefreshInfo();
                      onToast(lang === "ru" ? "PIN отключён" : "PIN removed", "ok");
                    } catch (err) {
                      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
                    }
                  }}
                >
                  {tr.delete}
                </button>
              )}
            </div>
            {recoveryCode && (
              <div className="mt-2 space-y-2 rounded-xl border border-[var(--accent)]/40 bg-[var(--accent-soft)]/50 p-3 text-xs">
                <div className="font-semibold">
                  {lang === "ru"
                    ? "Сохраните одноразовый код восстановления PIN:"
                    : "Save your one-time PIN recovery code:"}
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  <code className="rounded-lg bg-[var(--surface)] px-2.5 py-1 font-mono text-sm font-bold tracking-wider">
                    {recoveryCode}
                  </code>
                  <button
                    type="button"
                    className="btn btn-secondary !py-1 !text-xs"
                    onClick={() => {
                      void navigator.clipboard?.writeText(recoveryCode);
                      onToast(tr.settings.copied, "ok");
                    }}
                  >
                    <Copy className="h-3 w-3" />
                    {tr.settings.copy}
                  </button>
                  <button
                    type="button"
                    className="btn btn-ghost !py-1 !text-xs"
                    onClick={() => setRecoveryCode("")}
                  >
                    {tr.close}
                  </button>
                </div>
                <p className="text-[11px] text-[var(--muted)]">
                  {lang === "ru"
                    ? "Показывается только один раз. Если забудете PIN, введите этот код на экране блокировки или выполните ediary -reset-pin."
                    : "Shown once. If you forget your PIN, enter this code on the lock screen or run ediary -reset-pin."}
                </p>
              </div>
            )}
          </div>
          <div className="flex flex-wrap gap-2 pt-4">
            <button
              type="button"
              disabled={updBusy}
              className="btn btn-secondary !text-xs"
              onClick={async () => {
                setUpdBusy(true);
                try {
                  const res = await api<{ available?: boolean; latest_version?: string; download_url?: string }>(
                    "/api/v1/updates?force=1",
                  );
                  if (res.available) {
                    onToast(`${tr.settings.updateAvailable}: v${res.latest_version}`, "ok");
                  } else {
                    onToast(tr.settings.upToDate, "ok");
                  }
                } catch (err) {
                  onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
                } finally {
                  setUpdBusy(false);
                }
              }}
            >
              <RefreshCw className={`h-3.5 w-3.5 ${updBusy ? "animate-spin" : ""}`} />
              {tr.settings.checkUpdatesNow}
            </button>
            <button
              type="button"
              className="btn btn-ghost !text-xs"
              onClick={async () => {
                try {
                  const res = await api<{ content: string }>("/api/v1/diagnostics/log");
                  await navigator.clipboard?.writeText(res.content ?? "");
                  onToast(
                    lang === "ru" ? "Диагностический лог скопирован" : "Diagnostic log copied",
                    "ok",
                  );
                } catch {
                  onToast(tr.errors.generic, "error");
                }
              }}
            >
              <Copy className="h-3.5 w-3.5" />
              {lang === "ru" ? "Скопировать диагностический лог" : "Copy diagnostic log"}
            </button>
            <a
              href="/api/v1/diagnostics/log/download"
              className="btn btn-ghost !text-xs"
            >
              <Download className="h-3.5 w-3.5" />
              {lang === "ru" ? "Сохранить лог в файл" : "Save log to file"}
            </a>
            <button
              type="button"
              className="btn btn-ghost !text-xs"
              onClick={async () => {
                try {
                  const res = await api<{ url: string }>("/api/v1/app/report-issue-url");
                  void api("/api/v1/open-url", {
                    method: "POST",
                    body: JSON.stringify({ url: res.url }),
                  }).catch(() => {
                    window.open(res.url, "_blank", "noreferrer");
                  });
                } catch {
                  onToast(tr.errors.generic, "error");
                }
              }}
            >
              {lang === "ru" ? "Сообщить о проблеме…" : "Report an issue…"}
            </button>
          </div>
        </div>
      )}

      {tab === "phone" && (
        <div className="card space-y-4 p-5">
          {hideDesktopOnly ? (
            <div className="space-y-4">
              <div>
                <h2 className="font-semibold">
                  {lang === "ru" ? "Синхронизация с ПК" : "Sync with Desktop App"}
                </h2>
                <p className="mt-1 text-sm text-[var(--muted)]">
                  {lang === "ru"
                    ? "Включите синхронизацию в настройках ediary на ПК (ПК ↔ Android), скопируйте адрес подключения и вставьте ниже. Оба устройства должны быть в одной сети Wi-Fi."
                    : "Enable sync in ediary Desktop Settings (PC ↔ Android), copy the sync address, and paste it below. Both devices must share the same Wi-Fi network."}
                </p>
              </div>
              <label className="block space-y-1.5 text-xs">
                <span className="text-[var(--muted)]">
                  {lang === "ru" ? "Адрес синхронизации ПК" : "Desktop sync address"}
                </span>
                <input
                  type="text"
                  className="input w-full font-mono text-xs"
                  placeholder="http://192.168.1.10:8765/#token=..."
                  value={peerURL}
                  onChange={(e) => {
                    const next = e.target.value;
                    setPeerURL(next);
                    setFpMismatch(null);
                    setPeerResult("");
                    try {
                      localStorage.setItem("ediary_peer_url", next);
                    } catch {
                      // ignore storage quota errors
                    }
                  }}
                />
              </label>
              <div className="grid gap-2 sm:grid-cols-2">
                {(appInfo.profiles?.length ?? 0) > 1 && (
                  <label className="block space-y-1 text-xs">
                    <span className="text-[var(--muted)]">
                      {lang === "ru" ? "Локальный профиль" : "Local profile"}
                    </span>
                    <select
                      className="input !py-1.5 !text-xs"
                      value={syncLocalProfile}
                      onChange={(e) => setSyncLocalProfile(e.target.value)}
                    >
                      {(appInfo.profiles ?? []).map((p) => (
                        <option key={p.id} value={p.id}>
                          {p.name}
                        </option>
                      ))}
                    </select>
                  </label>
                )}
                {remoteProfiles.length > 0 && (
                  <label className="block space-y-1 text-xs">
                    <span className="text-[var(--muted)]">
                      {lang === "ru" ? "Профиль на ПК" : "PC profile"}
                    </span>
                    <select
                      className="input !py-1.5 !text-xs"
                      value={syncRemoteProfile}
                      onChange={(e) => setSyncRemoteProfile(e.target.value)}
                    >
                      <option value="">{lang === "ru" ? "Активный на ПК" : "Active on PC"}</option>
                      {remoteProfiles.map((rp) => (
                        <option key={rp.id} value={rp.id}>
                          {rp.name}
                        </option>
                      ))}
                      <option value={syncLocalProfile}>
                        {lang === "ru" ? "+ Создать отдельный профиль на ПК" : "+ Create matching profile on PC"}
                      </option>
                    </select>
                  </label>
                )}
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  className="btn btn-primary w-full justify-center sm:w-auto"
                  disabled={peerSyncing || !peerURL.trim()}
                  onClick={async () => {
                    setPeerSyncing(true);
                    setPeerResult("");
                    setFpMismatch(null);
                    try {
                      const hostKey = peerHostKey(peerURL);
                      const expectedFP = hostKey ? peerFPs[hostKey] || "" : "";
                      const hasRemotePick = Boolean(syncRemoteProfile);
                      const createRemote =
                        hasRemotePick && !remoteProfiles.some((rp) => rp.id === syncRemoteProfile);
                      const res = await api<{
                        ok: boolean;
                        tls_fingerprint?: string;
                        local?: { merged?: number; updated?: number; deleted?: number };
                        remote?: { merged?: number; updated?: number; deleted?: number };
                        blobs_pulled?: number;
                        blobs_pushed?: number;
                      }>("/api/v1/sync/peer", {
                        method: "POST",
                        body: JSON.stringify({
                          url: peerURL.trim(),
                          local_profile_id: syncLocalProfile || undefined,
                          remote_profile_id: syncRemoteProfile || undefined,
                          create_remote: createRemote,
                          expected_fingerprint: expectedFP || undefined,
                        }),
                      });
                      if (hostKey && res.tls_fingerprint && !expectedFP) {
                        savePeerFP(hostKey, res.tls_fingerprint);
                      }
                      const lAdd = (res.local?.merged ?? 0) + (res.local?.updated ?? 0);
                      const rAdd = (res.remote?.merged ?? 0) + (res.remote?.updated ?? 0);
                      const bp = res.blobs_pulled ?? 0;
                      const bpu = res.blobs_pushed ?? 0;
                      const blobNote = bp + bpu > 0 ? (lang === "ru" ? ` · фото +${bp}/↑${bpu}` : ` · files +${bp}/↑${bpu}`) : "";
                      const msg =
                        lang === "ru"
                          ? `Синхронизировано: получено ${lAdd}, отправлено ${rAdd}${blobNote}`
                          : `Synced: received ${lAdd}, sent ${rAdd}${blobNote}`;
                      setPeerResult(msg);
                      onReloadDiary();
                      onToast(msg, "ok");
                    } catch (err) {
                      if (err instanceof APIError && err.code === "tls_fingerprint_mismatch") {
                        const hostKey = peerHostKey(peerURL);
                        setFpMismatch({
                          host: hostKey,
                          expected: String(err.data?.expected_fingerprint ?? ""),
                          observed: String(err.data?.observed_fingerprint ?? ""),
                        });
                      }
                      const msg = err instanceof Error ? err.message : tr.errors.generic;
                      setPeerResult(msg);
                      onToast(msg, "error");
                    } finally {
                      setPeerSyncing(false);
                    }
                  }}
                >
                  <RefreshCw className={`h-4 w-4 ${peerSyncing ? "animate-spin" : ""}`} />
                  {peerSyncing
                    ? lang === "ru"
                      ? "Синхронизация..."
                      : "Syncing..."
                    : lang === "ru"
                      ? "Синхронизировать с ПК"
                      : "Sync with PC"}
                </button>
                {hasNativeQRScanner() && (
                  <button
                    type="button"
                    className="btn btn-secondary w-full justify-center sm:w-auto"
                    onClick={() => {
                      triggerNativeQRScan((scanned) => {
                        const clean = scanned.trim();
                        if (!clean) return;
                        setPeerURL(clean);
                        try {
                          localStorage.setItem("ediary_peer_url", clean);
                        } catch {
                          // ignore
                        }
                        onToast(lang === "ru" ? "QR-код отсканирован" : "QR code scanned", "ok");
                      });
                    }}
                  >
                    <QrCode className="h-4 w-4" />
                    {lang === "ru" ? "Сканировать QR" : "Scan QR"}
                  </button>
                )}
                <button
                  type="button"
                  className="btn btn-secondary w-full justify-center sm:w-auto"
                  disabled={loadingRemoteProfiles || !peerURL.trim()}
                  onClick={async () => {
                    setLoadingRemoteProfiles(true);
                    try {
                      const hostKey = peerHostKey(peerURL);
                      const res = await api<{
                        tls_fingerprint?: string;
                        profiles?: Array<{ id: string; name: string; kind: string }>;
                      }>("/api/v1/sync/peer/profiles", {
                        method: "POST",
                        body: JSON.stringify({
                          url: peerURL.trim(),
                          expected_fingerprint: (hostKey && peerFPs[hostKey]) || undefined,
                        }),
                      });
                      if (hostKey && res.tls_fingerprint && !peerFPs[hostKey]) {
                        savePeerFP(hostKey, res.tls_fingerprint);
                      }
                      const list = res.profiles ?? [];
                      setRemoteProfiles(list);
                      const exact = list.find((rp) => rp.id === syncLocalProfile);
                      if (exact) setSyncRemoteProfile(exact.id);
                      onToast(
                        lang === "ru"
                          ? `Найдено профилей на ПК: ${list.length}`
                          : `Found PC profiles: ${list.length}`,
                        "ok",
                      );
                    } catch (err) {
                      if (err instanceof APIError && err.code === "tls_fingerprint_mismatch") {
                        setFpMismatch({
                          host: peerHostKey(peerURL),
                          expected: String(err.data?.expected_fingerprint ?? ""),
                          observed: String(err.data?.observed_fingerprint ?? ""),
                        });
                      }
                      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
                    } finally {
                      setLoadingRemoteProfiles(false);
                    }
                  }}
                >
                  {loadingRemoteProfiles
                    ? lang === "ru" ? "Загрузка..." : "Loading..."
                    : lang === "ru" ? "Выбрать профиль ПК" : "Select PC profile"}
                </button>
                <button
                  type="button"
                  className="btn btn-secondary w-full justify-center sm:w-auto"
                  disabled={discovering}
                  onClick={async () => {
                    setDiscovering(true);
                    try {
                      const res = await api<{ peers?: Array<{ name: string; url: string; version?: string }> }>("/api/v1/sync/discover");
                      setDiscoveredPeers(res.peers ?? []);
                      if (!res.peers?.length) {
                        onToast(lang === "ru" ? "ПК в локальной сети не найден" : "No desktop peers found on Wi-Fi");
                      }
                    } catch {
                      onToast(tr.errors.generic, "error");
                    } finally {
                      setDiscovering(false);
                    }
                  }}
                >
                  {discovering
                    ? lang === "ru" ? "Поиск..." : "Scanning..."
                    : lang === "ru" ? "Найти ПК в Wi-Fi" : "Discover PC on Wi-Fi"}
                </button>
              </div>
              {discoveredPeers.length > 0 && (
                <div className="space-y-1.5">
                  {discoveredPeers.map((dp) => (
                    <button
                      key={dp.url}
                      type="button"
                      className="flex w-full items-center justify-between rounded-md border border-[var(--border)] bg-[var(--surface-2)] px-3 py-2 text-left text-xs hover:border-[var(--accent)]"
                      onClick={() => {
                        const nextURL = dp.url + "/#token=";
                        setPeerURL(nextURL);
                        setFpMismatch(null);
                        setPeerResult("");
                        try {
                          localStorage.setItem("ediary_peer_url", nextURL);
                        } catch {
                          // ignore
                        }
                        onToast(lang === "ru" ? "Адрес подставлен — добавьте токен с экрана ПК" : "Address filled — append token from PC", "ok");
                      }}
                    >
                      <span className="font-medium">{dp.name}</span>
                      <code className="text-[11px] text-[var(--muted)]">{dp.url}</code>
                    </button>
                  ))}
                </div>
              )}
              {fpMismatch && (
                <div className="space-y-2 rounded-lg border border-red-500/40 bg-red-500/10 p-3 text-xs">
                  <div className="font-semibold text-[var(--danger)]">
                    {lang === "ru"
                      ? "Сертификат сервера изменился!"
                      : "Server TLS certificate changed!"}
                  </div>
                  <div className="space-y-1 font-mono text-[11px] break-all text-[var(--muted)]">
                    <div>{lang === "ru" ? "Ожидался:" : "Expected:"} {fpMismatch.expected.slice(0, 24)}…</div>
                    <div>{lang === "ru" ? "Получен:" : "Received:"} {fpMismatch.observed.slice(0, 24)}…</div>
                  </div>
                  <div className="flex flex-wrap gap-2">
                    <button
                      type="button"
                      className="btn btn-secondary !py-1 !text-xs"
                      onClick={() => {
                        if (fpMismatch.host && fpMismatch.observed) {
                          savePeerFP(fpMismatch.host, fpMismatch.observed);
                        }
                        setFpMismatch(null);
                        onToast(lang === "ru" ? "Новый отпечаток сохранён — повторите синхронизацию" : "New fingerprint trusted — retry sync", "ok");
                      }}
                    >
                      {lang === "ru" ? "Доверять новому сертификату" : "Trust new certificate"}
                    </button>
                    <button
                      type="button"
                      className="btn btn-ghost !py-1 !text-xs"
                      onClick={() => setFpMismatch(null)}
                    >
                      {tr.cancel}
                    </button>
                  </div>
                </div>
              )}
              {(() => {
                const hk = peerHostKey(peerURL);
                const pinned = hk ? peerFPs[hk] : "";
                if (!pinned) return null;
                return (
                  <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--border)] bg-[var(--surface-2)] px-3 py-2 text-[11px] text-[var(--muted)]">
                    <span className="truncate font-mono" title={pinned}>
                      TLS TOFU: {pinned.slice(0, 16)}…
                    </span>
                    <button
                      type="button"
                      className="text-[var(--accent)] hover:underline"
                      onClick={() => {
                        savePeerFP(hk, "");
                        onToast(lang === "ru" ? "Отпечаток сертификата сброшен" : "Certificate pin cleared");
                      }}
                    >
                      {lang === "ru" ? "Сбросить" : "Reset pin"}
                    </button>
                  </div>
                );
              })()}
              {peerResult && (
                <div className="rounded-lg border border-[var(--border)] bg-[var(--surface-2)] px-3 py-2 text-xs text-[var(--muted)]">
                  {peerResult}
                </div>
              )}
              <RelaySyncPanel lang={lang} onReloadDiary={onReloadDiary} onToast={onToast} />
          <CalDAVSyncPanel lang={lang} onReloadDiary={onReloadDiary} onToast={onToast} />
            </div>
          ) : (
            <>
              <div className="flex items-start justify-between gap-4">
                <div>
                  <h2 className="font-semibold">
                    {lang === "ru" ? "Синхронизация с приложением Android" : "Android App Sync"}
                  </h2>
                  <p className="mt-1 text-sm text-[var(--muted)]">
                    {lang === "ru"
                      ? "Включите приём подключений по Wi-Fi, скопируйте адрес ниже и вставьте его в приложении ediary на Android (Настройки → ПК ↔ Android). Оценки, ДЗ, заметки, расписание и учителя объединяются в обе стороны без потери данных."
                      : "Enable Wi-Fi sync, copy the address below, and paste it into the ediary Android app (Settings → PC ↔ Android). Grades, homework, notes, schedule, and teachers merge both ways safely."}
                  </p>
                </div>
                <ToggleSwitch checked={lan.enabled} onChange={(v) => void toggleLAN(v)} />
              </div>
              {lan.enabled && lan.url && (
                <div className="flex flex-col items-center gap-3 rounded-xl border border-[var(--border)] bg-[var(--surface-2)] p-5">
                  {lan.qr && (
                    <img src={lan.qr} alt="Sync QR" className="h-44 w-44 rounded-lg bg-white p-2" />
                  )}
                  <code className="max-w-full break-all rounded-md bg-[var(--surface)] px-3 py-2 font-mono text-xs">
                    {lan.url}
                  </code>
                  <button
                    type="button"
                    className="btn btn-secondary !py-1.5 !text-xs"
                    onClick={() => {
                      void navigator.clipboard?.writeText(lan.url);
                      onToast(lang === "ru" ? "Адрес синхронизации скопирован" : "Sync address copied", "ok");
                    }}
                  >
                    <Copy className="h-3.5 w-3.5" />
                    {lang === "ru" ? "Копировать адрес для Android" : "Copy address for Android"}
                  </button>
                </div>
              )}

              <div className="border-t border-[var(--border)] pt-4 space-y-2.5">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div>
                    <div className="text-sm font-semibold">
                      {lang === "ru" ? "Уведомления на телефоне (Web Push)" : "Mobile Notifications (Web Push)"}
                    </div>
                    <div className="text-xs text-[var(--muted)]">
                      {lang === "ru"
                        ? "Опционально: пуши в браузерной PWA — без @BotFather."
                        : "Optional: push alerts in the browser PWA — no Telegram bot required."}
                    </div>
                  </div>
                  <div className="flex gap-2">
                    <button
                  type="button"
                  className="btn btn-primary !py-1.5 !text-xs"
                  onClick={async () => {
                    try {
                      const res = await subscribeWebPush();
                      if (res.ok) {
                        onToast(lang === "ru" ? "Web Push включён" : "Web Push enabled", "ok");
                      } else if (res.error === "insecure_context") {
                        onToast(
                          lang === "ru"
                            ? "Нужен HTTPS (например, Tailscale HTTPS) или localhost"
                            : "HTTPS (e.g. Tailscale HTTPS) or localhost required",
                          "error",
                        );
                      } else {
                        onToast(res.error || tr.errors.generic, "error");
                      }
                    } catch (err) {
                      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
                    }
                  }}
                >
                  {lang === "ru" ? "Включить пуши" : "Enable push"}
                </button>
                <button
                  type="button"
                  className="btn btn-secondary !py-1.5 !text-xs"
                  onClick={async () => {
                    try {
                      const res = await api<{ sent: number }>("/api/v1/push/test", { method: "POST" });
                      onToast(
                        lang === "ru" ? `Отправлено: ${res.sent}` : `Sent: ${res.sent}`,
                        "ok",
                      );
                    } catch (err) {
                      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
                    }
                  }}
                >
                  {lang === "ru" ? "Тест" : "Test"}
                </button>
                <button
                  type="button"
                  className="btn btn-ghost !py-1.5 !text-xs"
                  onClick={() => {
                    void unsubscribeWebPush().then(() =>
                      onToast(lang === "ru" ? "Web Push отключён" : "Web Push disabled"),
                    );
                  }}
                >
                  {lang === "ru" ? "Выключить" : "Disable"}
                </button>
              </div>
            </div>
            {!isSecureOriginForPWA() && (
              <div className="rounded-md border border-[var(--warn)]/35 bg-[var(--warn-soft)]/50 px-3 py-2 text-xs leading-relaxed text-[var(--warn)]">
                {lang === "ru"
                  ? "Вы открыли ediary по незашифрованному HTTP (например, http://192.168.x.x). Браузеры разрешают установку PWA и Web Push только по HTTPS или на localhost. Для телефона используйте HTTPS-адрес через Tailscale (tailscale serve) или обратный прокси с TLS."
                  : "ediary is opened over plain HTTP (e.g. http://192.168.x.x). Browsers strictly require HTTPS or localhost for PWA installation and Web Push. Use Tailscale HTTPS (tailscale serve) or a TLS reverse proxy for mobile access."}
              </div>
            )}
            {installPrompt && (
              <button
                type="button"
                className="btn btn-primary !py-1.5 !text-xs"
                onClick={async () => {
                  await installPrompt.prompt();
                  setInstallPrompt(null);
                }}
              >
                {lang === "ru" ? "Установить как приложение (PWA)" : "Install as App (PWA)"}
              </button>
            )}
            {isIOSNeedsInstall() && (
              <div className="rounded-md border border-[var(--warn)]/30 bg-[var(--warn-soft)]/50 px-3 py-2 text-xs text-[var(--warn)]">
                {lang === "ru"
                  ? "На iOS Safari сначала нажмите «Поделиться» → «На экран Домой», затем откройте приложение с главного экрана и включите пуши."
                  : "On iOS Safari, first tap Share → Add to Home Screen, then reopen ediary from the Home Screen to enable Web Push."}
              </div>
            )}
            {!isPushSupported() && (
              <div className="text-[11px] text-[var(--muted)]">
                {lang === "ru"
                  ? "Этот браузер не поддерживает Web Push (работает в установленной PWA, Chrome/Edge/Firefox и iOS 16.4+)."
                  : "This browser does not support Web Push here (requires installed PWA on HTTPS/localhost or Chrome/Edge/Firefox/iOS 16.4+)."}
              </div>
            )}
          </div>
          <RelaySyncPanel lang={lang} onReloadDiary={onReloadDiary} onToast={onToast} />
          <CalDAVSyncPanel lang={lang} onReloadDiary={onReloadDiary} onToast={onToast} />
            </>
          )}
        </div>
      )}

      {tab === "telegram" && (
        <div className="card space-y-4 p-5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="font-semibold">{tr.settings.tgTitle}</h2>
            {tgStatus.configured && (
              <span
                className={`badge ${
                  tgStatus.running
                    ? "bg-[var(--ok-soft)] text-[var(--ok)]"
                    : "bg-[var(--surface-2)] text-[var(--muted)]"
                }`}
              >
                {tgStatus.running
                  ? `${lang === "ru" ? "Работает" : "Running"}${tgStatus.username ? ` @${tgStatus.username}` : ""}`
                  : lang === "ru"
                    ? "Не запущен"
                    : "Stopped"}
              </span>
            )}
          </div>
          <ol className="space-y-1 text-sm text-[var(--muted)]">
            <li>{tr.settings.tgStep1}</li>
            <li>{tr.settings.tgStep2}</li>
          </ol>
          <div className="flex flex-wrap gap-2">
            <input
              type="password"
              className="input flex-1 min-w-56"
              value={tgToken}
              onChange={(e) => setTgToken(e.target.value)}
              placeholder={tgStatus.token_masked || "123456:ABC-DEF..."}
            />
            <button type="button" className="btn btn-primary" onClick={() => void saveTelegram()}>
              {tr.settings.tgSave}
            </button>
            {tgStatus.configured && (
              <button
                type="button"
                className="btn btn-secondary !text-xs"
                onClick={async () => {
                  try {
                    const st = await api<typeof tgStatus>("/api/v1/telegram/configure", {
                      method: "POST",
                      body: JSON.stringify({ action: "new_pair_code" }),
                    });
                    setTgStatus(st);
                  } catch (err) {
                    onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
                  }
                }}
              >
                {lang === "ru" ? "Новый код привязки" : "New pairing code"}
              </button>
            )}
          </div>
          {tgStatus.last_error && (
            <div className="rounded-xl bg-[var(--danger-soft)] p-3 text-xs text-[var(--danger)]">
              {tgStatus.last_error}
            </div>
          )}
          {tgStatus.pair_code && (
            <div className="rounded-xl bg-[var(--accent-soft)] p-3 text-sm">
              {tr.settings.tgPairCode}:{" "}
              <strong className="font-mono tabular-nums">/pair {tgStatus.pair_code}</strong>
            </div>
          )}
          <div className="border-t border-[var(--border)] pt-3">
            <div className="text-xs font-medium text-[var(--muted)]">{tr.settings.tgUsers}</div>
            {(tgStatus.users?.length ?? 0) === 0 ? (
              <p className="mt-1 text-sm text-[var(--muted)]">{tr.settings.tgNoUsers}</p>
            ) : (
              <ul className="mt-2 space-y-1 text-sm">
                {tgStatus.users?.map((u) => (
                  <li key={u.user_id}>
                    {u.first_name} {u.username ? `@${u.username}` : ""}
                  </li>
                ))}
              </ul>
            )}
          </div>
        </div>
      )}

      {tab === "data" && (
        <div className="card space-y-4 p-5">
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              className="btn btn-primary"
              onClick={async () => {
                try {
                  await api("/api/v1/backup", { method: "POST" });
                  onToast(tr.settings.backupDone, "ok");
                } catch (err) {
                  onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
                }
              }}
            >
              <Database className="h-4 w-4" />
              {tr.settings.backupNow}
            </button>
            <button type="button" className="btn btn-secondary" onClick={() => setCsvOpen(true)}>
              <Upload className="h-4 w-4" />
              {tr.onboarding.importCsv}
            </button>
          </div>
          <div className="border-t border-[var(--border)] pt-4">
            <div className="mb-2 text-xs font-medium text-[var(--muted)]">{tr.settings.exportTitle}</div>
            <div className="flex flex-wrap gap-2">
              {["html", "md", "json", "ics", "csv"].map((fmt) => (
                <a
                  key={fmt}
                  href={`/api/v1/export?format=${fmt}`}
                  className="btn btn-secondary !py-1.5 !text-xs"
                >
                  <Download className="h-3.5 w-3.5" />
                  {fmt.toUpperCase()}
                </a>
              ))}
            </div>
          </div>
          <div className="space-y-3 border-t border-[var(--border)] pt-4">
            <div className="text-sm font-semibold">{tr.settings.cloudSyncTitle}</div>
            <p className="text-xs text-[var(--muted)]">{tr.settings.cloudSyncDesc}</p>
            <div className="grid gap-2 sm:grid-cols-2">
              <input
                className="input !py-1.5 !text-xs"
                value={cloudDir}
                onChange={(e) => setCloudDir(e.target.value)}
                placeholder={tr.settings.cloudDirPlaceholder}
              />
              <input
                type="password"
                className="input !py-1.5 !text-xs"
                value={cloudPass}
                onChange={(e) => setCloudPass(e.target.value)}
                placeholder={tr.settings.cloudPassPlaceholder}
              />
            </div>
            <button
              type="button"
              className="btn btn-secondary !py-1.5 !text-xs"
              onClick={async () => {
                try {
                  await api("/api/v1/sync/cloud", {
                    method: "POST",
                    body: JSON.stringify({ dir: cloudDir, passphrase: cloudPass }),
                  });
                  onReloadDiary();
                  onToast(tr.settings.cloudSyncDone, "ok");
                } catch (err) {
                  onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
                }
              }}
            >
              {tr.settings.cloudSyncBtn}
            </button>
          </div>
          <div className="space-y-3 border-t border-[var(--border)] pt-4">
            <div className="text-sm font-semibold">
              {lang === "ru" ? "Переезд на другой компьютер" : "Move to a new computer"}
            </div>
            <p className="text-xs text-[var(--muted)]">
              {lang === "ru"
                ? "Собирает все профили, локальные вложения и настройки (без токенов и паролей) в один переносной архив с проверкой целостности."
                : "Packs all profiles, local attachments, and settings (excluding tokens and passwords) into one checksummed portable archive."}
            </p>
            <div className="flex flex-wrap items-center gap-2">
              <input
                type="password"
                className="input max-w-56 !py-1.5 !text-xs"
                value={bundlePass}
                onChange={(e) => setBundlePass(e.target.value)}
                placeholder={
                  lang === "ru"
                    ? "Пароль шифрования (необязательно)"
                    : "Encryption password (optional)"
                }
              />
              <button
                type="button"
                disabled={bundleBusy}
                className="btn btn-secondary !py-1.5 !text-xs"
                onClick={async () => {
                  setBundleBusy(true);
                  try {
                    const res = await fetch("/api/v1/bundle/export", {
                      method: "POST",
                      credentials: "same-origin",
                      headers: { "Content-Type": "application/json" },
                      body: JSON.stringify({ passphrase: bundlePass }),
                    });
                    if (!res.ok) {
                      const errData = (await res.json().catch(() => ({}))) as { error?: string };
                      throw new Error(errData.error || `HTTP ${res.status}`);
                    }
                    const blob = await res.blob();
                    const cd = res.headers.get("Content-Disposition") ?? "";
                    const m = cd.match(/filename="([^"]+)"/);
                    const fname = m?.[1] || (bundlePass ? "ediary.ediary-bundle.enc" : "ediary.ediary-bundle.zip");
                    const url = URL.createObjectURL(blob);
                    const a = document.createElement("a");
                    a.href = url;
                    a.download = fname;
                    a.click();
                    URL.revokeObjectURL(url);
                    onToast(lang === "ru" ? "Архив сохранён" : "Bundle saved", "ok");
                  } catch (err) {
                    onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
                  } finally {
                    setBundleBusy(false);
                  }
                }}
              >
                <Download className="h-3.5 w-3.5" />
                {lang === "ru" ? "Сохранить всё в один файл" : "Save everything to one file"}
              </button>
              <label className="btn btn-secondary cursor-pointer !py-1.5 !text-xs">
                <Upload className="h-3.5 w-3.5" />
                {lang === "ru" ? "Восстановить из файла" : "Restore from file"}
                <input
                  type="file"
                  accept=".zip,.enc"
                  className="hidden"
                  onChange={async (e) => {
                    const file = e.target.files?.[0];
                    e.target.value = "";
                    if (!file) return;
                    const reader = new FileReader();
                    reader.onload = async () => {
                      const raw = typeof reader.result === "string" ? reader.result : "";
                      const b64 = raw.includes(",") ? raw.split(",")[1] : raw;
                      try {
                        const res = await api<{
                          manifest: {
                            app_version: string;
                            schema_version: number;
                            created_at: string;
                            profiles_count: number;
                            encrypted?: boolean;
                          };
                        }>("/api/v1/bundle/preview", {
                          method: "POST",
                          body: JSON.stringify({ data_b64: b64, passphrase: bundleRestorePass }),
                        });
                        setBundlePendingB64(null);
                        setBundlePreview({ dataB64: b64, passphrase: bundleRestorePass, manifest: res.manifest });
                      } catch (err) {
                        const msg = err instanceof Error ? err.message : tr.errors.generic;
                        if (msg.toLowerCase().includes("passphrase") || msg.toLowerCase().includes("encrypted")) {
                          setBundlePendingB64(b64);
                          onToast(
                            lang === "ru" ? "Архив зашифрован — введите пароль" : "Archive is encrypted — enter password",
                            "default",
                          );
                        } else {
                          onToast(msg, "error");
                        }
                      }
                    };
                    reader.readAsDataURL(file);
                  }}
                />
              </label>
            </div>
            {bundlePendingB64 && (
              <div className="flex flex-wrap items-center gap-2 rounded-xl bg-[var(--surface-2)] p-3 text-xs">
                <input
                  type="password"
                  className="input max-w-52 !py-1 !text-xs"
                  value={bundleRestorePass}
                  onChange={(e) => setBundleRestorePass(e.target.value)}
                  placeholder={lang === "ru" ? "Пароль от архива" : "Archive password"}
                />
                <button
                  type="button"
                  className="btn btn-primary !py-1 !text-xs"
                  onClick={async () => {
                    try {
                      const res = await api<{
                        manifest: {
                          app_version: string;
                          schema_version: number;
                          created_at: string;
                          profiles_count: number;
                          encrypted?: boolean;
                        };
                      }>("/api/v1/bundle/preview", {
                        method: "POST",
                        body: JSON.stringify({ data_b64: bundlePendingB64, passphrase: bundleRestorePass }),
                      });
                      setBundlePreview({
                        dataB64: bundlePendingB64,
                        passphrase: bundleRestorePass,
                        manifest: res.manifest,
                      });
                      setBundlePendingB64(null);
                    } catch (err) {
                      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
                    }
                  }}
                >
                  {lang === "ru" ? "Открыть архив" : "Open archive"}
                </button>
              </div>
            )}
            {bundlePreview && (
              <div className="space-y-2 rounded-xl border border-[var(--accent)]/40 bg-[var(--accent-soft)]/35 p-3 text-xs">
                <div className="font-semibold">
                  {lang === "ru" ? "Проверка архива пройдена" : "Archive verified"}
                </div>
                <div className="text-[var(--muted)] tabular-nums">
                  {lang === "ru"
                    ? `Профилей: ${bundlePreview.manifest.profiles_count} · Дата: ${new Date(bundlePreview.manifest.created_at).toLocaleString()} · Версия: v${bundlePreview.manifest.app_version}`
                    : `Profiles: ${bundlePreview.manifest.profiles_count} · Date: ${new Date(bundlePreview.manifest.created_at).toLocaleString()} · Version: v${bundlePreview.manifest.app_version}`}
                </div>
                <div className="text-[11px] text-[var(--muted)]">
                  {lang === "ru"
                    ? "Перед заменой автоматически создастся страховочная копия текущих данных."
                    : "An automatic safety backup of current data will be created before restoring."}
                </div>
                <div className="flex gap-2">
                  <button
                    type="button"
                    disabled={bundleBusy}
                    className="btn btn-primary !py-1 !text-xs"
                    onClick={async () => {
                      setBundleBusy(true);
                      try {
                        await api("/api/v1/bundle/restore", {
                          method: "POST",
                          body: JSON.stringify({
                            data_b64: bundlePreview.dataB64,
                            passphrase: bundlePreview.passphrase,
                          }),
                        });
                        setBundlePreview(null);
                        setBundleRestorePass("");
                        onRefreshInfo();
                        onReloadDiary();
                        onToast(lang === "ru" ? "Данные восстановлены" : "Data restored", "ok");
                      } catch (err) {
                        onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
                      } finally {
                        setBundleBusy(false);
                      }
                    }}
                  >
                    {lang === "ru" ? "Подтвердить восстановление" : "Confirm restore"}
                  </button>
                  <button
                    type="button"
                    className="btn btn-ghost !py-1 !text-xs"
                    onClick={() => setBundlePreview(null)}
                  >
                    {tr.cancel}
                  </button>
                </div>
              </div>
            )}
          </div>
          <div className="space-y-2 border-t border-[var(--border)] pt-4">
            <div className="text-sm font-semibold">{tr.settings.icsTitle}</div>
            <p className="text-xs text-[var(--muted)]">{tr.settings.icsDesc}</p>
            <div className="flex flex-wrap gap-2">
              <button
                type="button"
                className="btn btn-secondary !py-1.5 !text-xs"
                onClick={async () => {
                  try {
                    await api("/api/v1/calendar/rotate-token", { method: "POST" });
                    const st = await api<{ enabled?: boolean; url?: string }>("/api/v1/calendar/status");
                    setIcsStatus(st);
                    onToast(tr.settings.icsUpdated, "ok");
                  } catch (err) {
                    onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
                  }
                }}
              >
                {icsStatus.enabled ? tr.settings.icsRotate : tr.settings.icsCreate}
              </button>
              {icsStatus.url && (
                <button
                  type="button"
                  className="btn btn-ghost !py-1.5 !text-xs"
                  onClick={() => {
                    void navigator.clipboard?.writeText(icsStatus.url ?? "");
                    onToast(tr.settings.copied, "ok");
                  }}
                >
                  <Copy className="h-3.5 w-3.5" />
                  {tr.settings.copy}
                </button>
              )}
            </div>
          </div>
        </div>
      )}

      {tab === "dev" && (
        <div className="card space-y-4 p-5">
          <h2 className="font-semibold">{tr.settings.devTitle}</h2>
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              className="btn btn-secondary"
              onClick={async () => {
                try {
                  const res = await api<{ path: string }>("/api/v1/desktop/install-cli", {
                    method: "POST",
                  });
                  onToast(`${tr.settings.installCLIDone}: ${res.path}`, "ok");
                } catch (err) {
                  onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
                }
              }}
            >
              <Terminal className="h-4 w-4" />
              {tr.settings.installCLI}
            </button>
            <button
              type="button"
              className="btn btn-secondary"
              onClick={async () => {
                const rep = await api("/api/v1/desktop/doctor");
                setDoctorOut(JSON.stringify(rep, null, 2));
              }}
            >
              {tr.settings.doctor}
            </button>
            <button
              type="button"
              className="btn btn-secondary"
              onClick={async () => {
                try {
                  const dump = await api("/api/v1/providers/spb/dump", { method: "POST" });
                  const blob = new Blob([JSON.stringify(dump, null, 2)], { type: "application/json" });
                  const url = URL.createObjectURL(blob);
                  const a = document.createElement("a");
                  a.href = url;
                  a.download = "ediary-spb-anonymized-dump.json";
                  a.click();
                  URL.revokeObjectURL(url);
                  onToast(tr.settings.dumpDownloaded, "ok");
                } catch (err) {
                  onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
                }
              }}
            >
              <Download className="h-4 w-4" />
              {tr.settings.dumpApiBtn}
            </button>
          </div>

          {mcpConfig && (
            <div>
              <div className="mb-1.5 flex items-center justify-between">
                <span className="text-xs font-medium text-[var(--muted)]">{tr.settings.mcpConfig}</span>
                <button
                  type="button"
                  className="btn btn-ghost !px-2 !py-1 !text-xs"
                  onClick={() => {
                    void navigator.clipboard?.writeText(mcpConfig);
                    setCopied(true);
                    setTimeout(() => setCopied(false), 1800);
                  }}
                >
                  <Copy className="h-3.5 w-3.5" />
                  {copied ? tr.settings.copied : tr.settings.copy}
                </button>
              </div>
              <pre className="overflow-x-auto rounded-xl bg-[var(--surface-2)] p-3 font-mono text-xs">
                {mcpConfig}
              </pre>
            </div>
          )}

          {doctorOut && (
            <pre className="overflow-x-auto rounded-xl bg-[var(--surface-2)] p-3 font-mono text-xs">
              {doctorOut}
            </pre>
          )}
        </div>
      )}

      <Modal open={altOpen} title={tr.onboarding.altLogin} onClose={() => setAltOpen(false)}>
        <p className="text-xs text-[var(--muted)]">{tr.onboarding.altLoginDesc}</p>
        <textarea
          className="input mt-3 min-h-28 font-mono text-xs"
          value={altInput}
          onChange={(e) => setAltInput(e.target.value)}
        />
        {profiles.length > 0 && (
          <div className="mt-3 space-y-2">
            {profiles.map((p) => (
              <button
                key={p.external_id}
                type="button"
                className="btn btn-secondary w-full justify-between"
                onClick={() => void addProfile(p)}
              >
                <span>{p.full_name}</span>
                <span className="text-xs text-[var(--muted)]">{p.class_name}</span>
              </button>
            ))}
          </div>
        )}
        <div className="mt-4 flex justify-end gap-2">
          <button type="button" className="btn btn-ghost" onClick={() => setAltOpen(false)}>
            {tr.cancel}
          </button>
          <button type="button" className="btn btn-primary" onClick={() => void submitAltAuth()}>
            {tr.connect}
          </button>
        </div>
      </Modal>

      <Modal open={csvOpen} title={tr.settings.csvImportTitle} onClose={() => setCsvOpen(false)}>
        <textarea
          className="input min-h-40 font-mono text-xs"
          value={csvText}
          onChange={(e) => setCsvText(e.target.value)}
          placeholder={tr.settings.csvImportPlaceholder}
        />
        <div className="mt-4 flex justify-end gap-2">
          <button type="button" className="btn btn-ghost" onClick={() => setCsvOpen(false)}>
            {tr.cancel}
          </button>
          <button
            type="button"
            className="btn btn-primary"
            onClick={async () => {
              try {
                await api("/api/v1/import/csv", {
                  method: "POST",
                  body: JSON.stringify({ content: csvText }),
                });
                setCsvOpen(false);
                setCsvText("");
                onReloadDiary();
              } catch (err) {
                onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
              }
            }}
          >
            {tr.settings.csvImportBtn}
          </button>
        </div>
      </Modal>
    </div>
  );
}
