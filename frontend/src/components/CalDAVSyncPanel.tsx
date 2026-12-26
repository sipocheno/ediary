import { useEffect, useState } from "react";
import { Calendar, RefreshCw, Trash2 } from "lucide-react";
import { api } from "../api/client";
import type { Lang } from "../i18n/catalog";

interface CalDAVState {
  enabled: boolean;
  url: string;
  username: string;
  has_password: boolean;
  last_sync_at?: string;
  last_error?: string;
}

export function CalDAVSyncPanel({
  lang,
  onReloadDiary,
  onToast,
}: {
  lang: Lang;
  onReloadDiary: () => void;
  onToast: (msg: string, tone?: "default" | "ok" | "error") => void;
}) {
  const ru = lang === "ru";
  const [url, setURL] = useState("");
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [savedURL, setSavedURL] = useState("");
  const [savedUser, setSavedUser] = useState("");
  const [hasPass, setHasPass] = useState(false);
  const [lastSync, setLastSync] = useState("");
  const [lastErr, setLastErr] = useState("");
  const [saving, setSaving] = useState(false);
  const [syncing, setSyncing] = useState(false);

  const dirty = url.trim() !== savedURL || username.trim() !== savedUser || password !== "";

  useEffect(() => {
    let active = true;
    void api<CalDAVState>("/api/v1/caldav/config")
      .then((res) => {
        if (!active) return;
        setURL(res.url ?? "");
        setSavedURL(res.url ?? "");
        setUsername(res.username ?? "");
        setSavedUser(res.username ?? "");
        setHasPass(Boolean(res.has_password));
        setLastSync(res.last_sync_at ?? "");
        setLastErr(res.last_error ?? "");
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, []);

  const save = async (clearPassword = false) => {
    setSaving(true);
    try {
      const res = await api<CalDAVState>("/api/v1/caldav/config", {
        method: "PUT",
        body: JSON.stringify({
          enabled: Boolean(url.trim()),
          url: url.trim(),
          username: username.trim(),
          password: !clearPassword && password ? password : undefined,
          clear_password: clearPassword,
        }),
      });
      setSavedURL(res.url ?? "");
      setSavedUser(res.username ?? "");
      setHasPass(Boolean(res.has_password));
      setPassword("");
      onToast(
        clearPassword
          ? ru ? "Пароль CalDAV удалён" : "CalDAV password cleared"
          : ru ? "Настройки CalDAV сохранены" : "CalDAV settings saved",
        "ok",
      );
      return true;
    } catch (err) {
      onToast(err instanceof Error ? err.message : "Error", "error");
      return false;
    } finally {
      setSaving(false);
    }
  };

  const syncNow = async () => {
    if (dirty) {
      const ok = await save(false);
      if (!ok) return;
    }
    setSyncing(true);
    setLastErr("");
    try {
      const res = await api<{
        ok: boolean;
        report?: { pushed: number; pulled: number; updated: number; deleted: number };
      }>("/api/v1/caldav/sync", { method: "POST" });
      const r = res.report;
      const msg = ru
        ? `CalDAV: отправлено ${r?.pushed ?? 0}, получено ${r?.pulled ?? 0}, обновлено ${r?.updated ?? 0}, удалено ${r?.deleted ?? 0}`
        : `CalDAV: pushed ${r?.pushed ?? 0}, pulled ${r?.pulled ?? 0}, updated ${r?.updated ?? 0}, deleted ${r?.deleted ?? 0}`;
      setLastSync(new Date().toISOString());
      onReloadDiary();
      onToast(msg, "ok");
    } catch (err) {
      const msg = err instanceof Error ? err.message : "Error";
      setLastErr(msg);
      onToast(msg, "error");
    } finally {
      setSyncing(false);
    }
  };

  return (
    <section className="card space-y-3 p-4 sm:p-5">
      <div className="flex items-start gap-2.5">
        <Calendar className="mt-0.5 h-4 w-4 shrink-0 text-[var(--accent)]" />
        <div>
          <h3 className="text-sm font-semibold">
            {ru ? "Двусторонняя синхронизация CalDAV" : "Two-way CalDAV Calendar Sync"}
          </h3>
          <p className="mt-0.5 text-xs text-[var(--muted)]">
            {ru
              ? "Синхронизирует контрольные и личные занятия с Nextcloud, iCloud, Яндекс.Календарём или Fastmail."
              : "Syncs exams and personal activities with Nextcloud, iCloud, Yandex Calendar, or Fastmail."}
          </p>
        </div>
      </div>

      <div className="grid gap-2 sm:grid-cols-2">
        <label className="block space-y-1 text-xs sm:col-span-2">
          <span className="text-[var(--muted)]">{ru ? "URL календаря CalDAV" : "CalDAV calendar URL"}</span>
          <input
            className="input text-xs"
            value={url}
            onChange={(e) => setURL(e.target.value)}
            placeholder="https://cloud.example.com/remote.php/dav/calendars/user/school/"
          />
        </label>
        <label className="block space-y-1 text-xs">
          <span className="text-[var(--muted)]">{ru ? "Логин" : "Username"}</span>
          <input
            className="input text-xs"
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            autoComplete="username"
          />
        </label>
        <label className="block space-y-1 text-xs">
          <span className="text-[var(--muted)]">
            {ru ? "Пароль приложения" : "App password"}
            {hasPass ? (ru ? " (сохранён)" : " (saved)") : ""}
          </span>
          <input
            type="password"
            className="input text-xs"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            placeholder={hasPass ? "••••••••" : ""}
            autoComplete="new-password"
          />
        </label>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <button type="button" className="btn btn-secondary !py-1.5 !text-xs" disabled={saving} onClick={() => void save(false)}>
          {ru ? "Сохранить" : "Save"}
        </button>
        {hasPass && (
          <button
            type="button"
            className="btn btn-ghost !py-1.5 !text-xs text-[var(--danger)]"
            disabled={saving}
            onClick={() => void save(true)}
            aria-label={ru ? "Удалить пароль CalDAV" : "Clear CalDAV password"}
          >
            <Trash2 className="h-3.5 w-3.5" />
            {ru ? "Сбросить пароль" : "Clear password"}
          </button>
        )}
        <button
          type="button"
          className="btn btn-primary !py-1.5 !text-xs"
          disabled={syncing || !url.trim()}
          onClick={() => void syncNow()}
        >
          <RefreshCw className={`h-3.5 w-3.5 ${syncing ? "animate-spin" : ""}`} />
          {ru ? "Синхронизировать CalDAV" : "Sync CalDAV"}
        </button>
        {lastSync && (
          <span className="text-[11px] tabular-nums text-[var(--muted)]">
            {ru ? "Обновлено:" : "Last sync:"} {new Date(lastSync).toLocaleString(ru ? "ru-RU" : "en-US")}
          </span>
        )}
      </div>

      {lastErr && (
        <div className="rounded-md border border-red-500/30 bg-red-500/10 px-3 py-2 text-xs text-[var(--danger)]">
          {lastErr}
        </div>
      )}
    </section>
  );
}
