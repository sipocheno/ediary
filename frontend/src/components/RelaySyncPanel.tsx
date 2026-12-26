import { useEffect, useState } from "react";
import { Cloud, RefreshCw, Unlink } from "lucide-react";
import { api } from "../api/client";
import type { Lang } from "../i18n/catalog";

interface RelayStatus {
  configured: boolean;
  relay_url: string;
  vault_id: string;
  last_seq: number;
}

export function RelaySyncPanel({
  lang,
  onReloadDiary,
  onToast,
}: {
  lang: Lang;
  onReloadDiary: () => void;
  onToast: (msg: string, tone?: "default" | "ok" | "error") => void;
}) {
  const ru = lang === "ru";
  const [status, setStatus] = useState<RelayStatus | null>(null);
  const [relayURL, setRelayURL] = useState("");
  const [pairCode, setPairCode] = useState("");
  const [claimCode, setClaimCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [lastMsg, setLastMsg] = useState("");

  const loadStatus = async () => {
    try {
      const res = await api<RelayStatus>("/api/v1/sync/relay/status");
      setStatus(res);
      if (res.relay_url && !relayURL) {
        setRelayURL(res.relay_url);
      }
    } catch {
      // ignore
    }
  };

  useEffect(() => {
    void loadStatus();
  }, []);

  const createPair = async () => {
    if (!relayURL.trim()) return;
    setBusy(true);
    setLastMsg("");
    try {
      const res = await api<{ code: string; expires_at: string }>("/api/v1/sync/relay/pair/create", {
        method: "POST",
        body: JSON.stringify({ relay_url: relayURL.trim() }),
      });
      setPairCode(res.code);
      await loadStatus();
      onToast(ru ? `Код создан: ${res.code}` : `Pairing code: ${res.code}`, "ok");
    } catch (err) {
      onToast(err instanceof Error ? err.message : ru ? "Ошибка релея" : "Relay error", "error");
    } finally {
      setBusy(false);
    }
  };

  const claimPair = async () => {
    if (!relayURL.trim() || claimCode.trim().length !== 6) return;
    setBusy(true);
    setLastMsg("");
    try {
      await api("/api/v1/sync/relay/pair/claim", {
        method: "POST",
        body: JSON.stringify({ relay_url: relayURL.trim(), code: claimCode.trim() }),
      });
      setClaimCode("");
      await loadStatus();
      onToast(ru ? "Устройство привязано к релею" : "Device paired with relay", "ok");
    } catch (err) {
      onToast(err instanceof Error ? err.message : ru ? "Неверный или истёкший код" : "Invalid or expired code", "error");
    } finally {
      setBusy(false);
    }
  };

  const syncNow = async () => {
    setBusy(true);
    setLastMsg("");
    try {
      const res = await api<{
        pulled: number;
        last_seq: number;
        report?: { merged?: number; updated?: number; deleted?: number };
      }>("/api/v1/sync/relay/sync", { method: "POST" });
      const msg = ru
        ? `Синхронизировано через E2EE-релей (seq #${res.last_seq}, получено дельт: ${res.pulled})`
        : `Synced via E2EE relay (seq #${res.last_seq}, pulled deltas: ${res.pulled})`;
      setLastMsg(msg);
      await loadStatus();
      onReloadDiary();
      onToast(msg, "ok");
    } catch (err) {
      const msg = err instanceof Error ? err.message : ru ? "Ошибка синхронизации" : "Sync failed";
      setLastMsg(msg);
      onToast(msg, "error");
    } finally {
      setBusy(false);
    }
  };

  const disconnect = async () => {
    setBusy(true);
    try {
      await api("/api/v1/sync/relay", { method: "DELETE" });
      setPairCode("");
      setLastMsg("");
      await loadStatus();
      onToast(ru ? "Релей отключён" : "Relay disconnected");
    } catch (err) {
      onToast(err instanceof Error ? err.message : ru ? "Не удалось отключить релей" : "Failed to disconnect relay", "error");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="space-y-3 border-t border-[var(--border)] pt-4">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div>
          <div className="flex items-center gap-1.5 text-sm font-semibold">
            <Cloud className="h-4 w-4 text-[var(--accent)]" />
            {ru ? "Синхронизация через интернет (E2EE-релей)" : "Internet Sync (E2EE Relay)"}
          </div>
          <p className="mt-0.5 text-xs text-[var(--muted)]">
            {ru
              ? "Работает даже при выключенном ПК. Сервер видит только зашифрованные AES-256-GCM блоки (cmd/ediary-relay)."
              : "Works even when your PC is off. The relay only sees AES-256-GCM encrypted frames (cmd/ediary-relay)."}
          </p>
        </div>
        {status?.configured && (
          <span className="badge bg-[var(--ok-soft)] text-[var(--ok)] tabular-nums">
            seq #{status.last_seq}
          </span>
        )}
      </div>

      <input
        type="text"
        className="input w-full font-mono text-xs"
        placeholder="https://relay.example.com"
        value={relayURL}
        onChange={(e) => setRelayURL(e.target.value)}
      />

      <div className="flex flex-wrap items-center gap-2">
        <button
          type="button"
          className="btn btn-secondary !py-1.5 !text-xs"
          disabled={busy || !relayURL.trim()}
          onClick={() => void createPair()}
        >
          {ru ? "Создать код (6 цифр)" : "Create 6-digit code"}
        </button>

        {status?.configured && (
          <>
            <button
              type="button"
              className="btn btn-primary !py-1.5 !text-xs"
              disabled={busy}
              onClick={() => void syncNow()}
            >
              <RefreshCw className={`h-3.5 w-3.5 ${busy ? "animate-spin" : ""}`} />
              {ru ? "Синхронизировать" : "Sync now"}
            </button>
            <button
              type="button"
              className="btn btn-ghost !py-1.5 !text-xs text-[var(--danger)]"
              disabled={busy}
              onClick={() => void disconnect()}
            >
              <Unlink className="h-3.5 w-3.5" />
              {ru ? "Отвязать" : "Disconnect"}
            </button>
          </>
        )}
      </div>

      {pairCode && (
        <div className="rounded-lg border border-[var(--border)] bg-[var(--surface-2)] p-3 text-center">
          <div className="text-[11px] text-[var(--muted)]">
            {ru ? "Одноразовый код привязки (5 минут):" : "One-time pairing code (5 min):"}
          </div>
          <div className="mt-1 font-mono text-2xl font-bold tracking-[0.25em] tabular-nums">
            {pairCode}
          </div>
        </div>
      )}

      {!status?.configured && (
        <div className="flex flex-wrap items-center gap-2">
          <input
            type="text"
            inputMode="numeric"
            maxLength={6}
            className="input !w-36 font-mono text-center tracking-widest tabular-nums"
            placeholder="000000"
            value={claimCode}
            onChange={(e) => setClaimCode(e.target.value.replace(/\D/g, "").slice(0, 6))}
          />
          <button
            type="button"
            className="btn btn-primary !py-1.5 !text-xs"
            disabled={busy || !relayURL.trim() || claimCode.length !== 6}
            onClick={() => void claimPair()}
          >
            {ru ? "Привязать по коду" : "Pair with code"}
          </button>
        </div>
      )}

      {lastMsg && (
        <div className="rounded-md border border-[var(--border)] bg-[var(--surface-2)] px-3 py-2 text-xs text-[var(--muted)]">
          {lastMsg}
        </div>
      )}
    </div>
  );
}
