import { useEffect, useState } from "react";
import { Fingerprint, KeyRound, Lock } from "lucide-react";
import { api } from "../api/client";
import type { Lang } from "../i18n/catalog";
import { isMobileNative } from "../utils/platform";

export function PrivacyPinGate({
  lang,
  onUnlock,
}: {
  lang: Lang;
  onUnlock: () => void;
}) {
  const ru = lang === "ru";
  const [pin, setPin] = useState("");
  const [mode, setMode] = useState<"pin" | "recovery">("pin");
  const [recoveryCode, setRecoveryCode] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const canBiometric = isMobileNative();

  useEffect(() => {
    if (!canBiometric) return;
    const onBio = (ev: Event) => {
      const detail = (ev as CustomEvent<{ ok?: boolean; error?: string }>).detail;
      if (detail?.ok) {
        onUnlock();
      } else if (detail?.error) {
        setError(detail.error);
      }
    };
    window.addEventListener("common:biometric", onBio);
    return () => window.removeEventListener("common:biometric", onBio);
  }, [canBiometric, onUnlock]);

  const triggerBiometric = async () => {
    setError("");
    try {
      await api("/api/v1/privacy/biometric", {
        method: "POST",
        body: JSON.stringify({
          reason: ru ? "Разблокировать ediary" : "Unlock ediary",
        }),
      });
    } catch {
      setError(ru ? "Биометрия недоступна" : "Biometrics unavailable");
    }
  };

  const submitPin = async () => {
    if (!pin.trim() || busy) return;
    setBusy(true);
    setError("");
    try {
      await api("/api/v1/privacy/verify", {
        method: "POST",
        body: JSON.stringify({ pin: pin.trim() }),
      });
      onUnlock();
    } catch {
      setError(ru ? "Неверный PIN-код" : "Incorrect PIN");
      setPin("");
    } finally {
      setBusy(false);
    }
  };

  const submitRecovery = async () => {
    if (!recoveryCode.trim() || busy) return;
    setBusy(true);
    setError("");
    try {
      await api("/api/v1/privacy/recover", {
        method: "POST",
        body: JSON.stringify({ recovery_code: recoveryCode.trim() }),
      });
      onUnlock();
    } catch (err) {
      setError(
        err instanceof Error
          ? err.message
          : ru
            ? "Неверный код восстановления"
            : "Invalid recovery code",
      );
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex h-full w-full items-center justify-center overflow-y-auto bg-[var(--bg)] p-6 text-[var(--text)]">
      <div className="card w-full max-w-xs space-y-4 p-6 text-center">
        <div className="mx-auto flex h-12 w-12 items-center justify-center rounded-2xl bg-[var(--accent-soft)] text-[var(--accent)]">
          {mode === "pin" ? <Lock className="h-6 w-6" /> : <KeyRound className="h-6 w-6" />}
        </div>
        <div>
          <h1 className="text-lg font-bold">ediary</h1>
          <p className="mt-1 text-xs text-[var(--muted)]">
            {mode === "pin"
              ? ru
                ? "Введите PIN-код для входа"
                : "Enter your PIN to unlock"
              : ru
                ? "Введите код восстановления для сброса PIN"
                : "Enter your recovery code to reset PIN"}
          </p>
        </div>
        {mode === "pin" ? (
          <>
            <input
              autoFocus
              type="password"
              inputMode="numeric"
              className="input text-center text-lg tracking-widest tabular-nums"
              value={pin}
              onChange={(e) => setPin(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter") void submitPin();
              }}
              placeholder="••••"
            />
            {error && <div className="text-xs text-[var(--danger)]">{error}</div>}
            <button
              type="button"
              className="btn btn-primary w-full"
              disabled={!pin.trim() || busy}
              onClick={() => void submitPin()}
            >
              {ru ? "Разблокировать" : "Unlock"}
            </button>
            {canBiometric && (
              <button
                type="button"
                className="btn btn-secondary w-full justify-center"
                onClick={() => void triggerBiometric()}
              >
                <Fingerprint className="h-4 w-4" />
                {ru ? "Войти по биометрии" : "Use biometrics"}
              </button>
            )}
            <button
              type="button"
              className="btn btn-ghost w-full !py-1 !text-xs text-[var(--muted)]"
              onClick={() => {
                setError("");
                setMode("recovery");
              }}
            >
              {ru ? "Забыли PIN-код?" : "Forgot PIN?"}
            </button>
          </>
        ) : (
          <>
            <input
              autoFocus
              type="text"
              className="input text-center font-mono text-sm uppercase tracking-wider"
              value={recoveryCode}
              onChange={(e) => setRecoveryCode(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter") void submitRecovery();
              }}
              placeholder="XXXX-XXXX-XXXX"
            />
            {error && <div className="text-xs text-[var(--danger)]">{error}</div>}
            <button
              type="button"
              className="btn btn-primary w-full"
              disabled={!recoveryCode.trim() || busy}
              onClick={() => void submitRecovery()}
            >
              {ru ? "Сбросить PIN и войти" : "Reset PIN & unlock"}
            </button>
            <p className="text-[11px] leading-relaxed text-[var(--muted)]">
              {ru
                ? "Также можно сбросить PIN командой ediary -reset-pin (база дневника останется цела)."
                : "You can also reset PIN via CLI: ediary -reset-pin (diary database stays untouched)."}
            </p>
            <button
              type="button"
              className="btn btn-ghost w-full !py-1 !text-xs text-[var(--muted)]"
              onClick={() => {
                setError("");
                setMode("pin");
              }}
            >
              {ru ? "← Вернуться к PIN" : "← Back to PIN"}
            </button>
          </>
        )}
      </div>
    </div>
  );
}
