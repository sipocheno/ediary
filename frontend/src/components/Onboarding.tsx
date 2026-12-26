import { useEffect, useState } from "react";
import {
  ArrowRight,
  BookOpen,
  CheckCircle2,
  ChevronDown,
  Globe,
  Sparkles,
  Upload,
} from "lucide-react";
import {
  api,
  type ExternalProfile,
  type ProviderDescriptor,
} from "../api/client";
import type { Catalog, Lang } from "../i18n/catalog";
import { Modal } from "./Modal";

export function Onboarding({
  tr,
  lang,
  onLangChange,
  desktopMode,
  onComplete,
  onToast,
}: {
  tr: Catalog;
  lang: Lang;
  onLangChange: (l: Lang) => void;
  desktopMode: boolean;
  onComplete: () => void;
  onToast: (msg: string, tone?: "default" | "ok" | "error") => void;
}) {
  const [providers, setProviders] = useState<ProviderDescriptor[]>([]);
  const [step, setStep] = useState<"choice" | "manual" | "alt-auth" | "profiles">("choice");
  const [owner, setOwner] = useState("");
  const [authInput, setAuthInput] = useState("");
  const [profiles, setProfiles] = useState<ExternalProfile[]>([]);
  const [busy, setBusy] = useState(false);
  const [csvOpen, setCsvOpen] = useState(false);
  const [csvText, setCsvText] = useState("");
  const [altProvider, setAltProvider] = useState("spb");

  useEffect(() => {
    api<{ providers: ProviderDescriptor[] }>("/api/v1/providers")
      .then((res) => setProviders(res.providers ?? []))
      .catch(() => {});
  }, []);

  const connectProvider = async (id: string) => {
    setAltProvider(id);
    setBusy(true);
    try {
      const res = await api<{ desktop_only?: boolean; opened?: boolean }>(
        `/api/v1/providers/${id}/connect`,
        { method: "POST" },
      );
      if (res.desktop_only) {
        setStep("alt-auth");
      } else if (res.opened) {
        onToast(
          lang === "ru"
            ? "Окно входа открыто — войдите через Госуслуги"
            : "Sign-in window opened — complete login",
        );
      }
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
      setStep("alt-auth");
    } finally {
      setBusy(false);
    }
  };

  const submitAltAuth = async () => {
    if (!authInput.trim()) return;
    setBusy(true);
    try {
      const res = await api<{ profiles: ExternalProfile[] }>(
        `/api/v1/providers/${altProvider}/auth`,
        {
          method: "POST",
          body: JSON.stringify({ input: authInput }),
        },
      );
      if (res.profiles?.length === 1) {
        await selectProfile(res.profiles[0]);
      } else if (res.profiles?.length > 1) {
        setProfiles(res.profiles);
        setStep("profiles");
      } else {
        onToast(
          lang === "ru"
            ? "Вход выполнен, но профили учеников не найдены"
            : "Signed in, no student profiles found",
          "error",
        );
      }
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    } finally {
      setBusy(false);
    }
  };

  const selectProfile = async (p: ExternalProfile) => {
    setBusy(true);
    try {
      await api("/api/v1/providers/accounts", {
        method: "POST",
        body: JSON.stringify({
          provider: altProvider,
          external_account_id: p.external_id,
          display_name: p.full_name,
          school: p.school ?? "",
          class_name: p.class_name ?? "",
          sync_now: true,
        }),
      });
      onToast(lang === "ru" ? "Дневник подключён!" : "Diary connected!", "ok");
      onComplete();
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    } finally {
      setBusy(false);
    }
  };

  const finishManual = async (mode: "manual" | "demo") => {
    setBusy(true);
    try {
      await api("/api/v1/onboarding/complete", {
        method: "POST",
        body: JSON.stringify({ mode, owner: owner.trim(), language: lang }),
      });
      onComplete();
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    } finally {
      setBusy(false);
    }
  };

  const submitCSV = async () => {
    if (!csvText.trim()) return;
    setBusy(true);
    try {
      await api("/api/v1/import/csv", {
        method: "POST",
        body: JSON.stringify({ content: csvText }),
      });
      await api("/api/v1/onboarding/complete", {
        method: "POST",
        body: JSON.stringify({ mode: "manual", owner: owner.trim(), language: lang }),
      });
      setCsvOpen(false);
      onToast(lang === "ru" ? "Оценки импортированы" : "Grades imported", "ok");
      onComplete();
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="h-full w-full overflow-y-auto overscroll-contain bg-[var(--bg)] px-4 py-10 pb-20">
      <div className="mx-auto max-w-3xl">
        <div className="mb-8 flex items-center justify-between">
          <div className="flex items-center gap-3">
            <img src="/icon.svg" alt="ediary" className="h-10 w-10 rounded-xl shadow-sm" />
            <div>
              <div className="text-lg font-bold tracking-tight">ediary</div>
              <div className="text-xs text-[var(--muted)]">{tr.tagline}</div>
            </div>
          </div>
          <button
            type="button"
            className="btn btn-secondary !py-1.5 !text-xs"
            onClick={() => onLangChange(lang === "ru" ? "en" : "ru")}
          >
            <Globe className="h-3.5 w-3.5" />
            {lang === "ru" ? "EN" : "RU"}
          </button>
        </div>

        <div className="mb-8 text-center">
          <h1 className="text-3xl font-bold tracking-tight">{tr.onboarding.title}</h1>
          <p className="mx-auto mt-2 max-w-xl text-sm text-[var(--muted)]">
            {tr.onboarding.subtitle}
          </p>
        </div>

        {step === "choice" && (
          <div className="space-y-6">
            <section className="card p-6">
              <div className="mb-4">
                <h2 className="text-base font-semibold">{tr.onboarding.connectTitle}</h2>
                <p className="text-sm text-[var(--muted)]">{tr.onboarding.connectDesc}</p>
              </div>
              <div className="grid gap-3 sm:grid-cols-2">
                {providers.map((p) => {
                  const isActive = p.status === "active";
                  return (
                    <div
                      key={p.id}
                      className={`rounded-xl border p-4 transition-colors ${
                        isActive
                          ? "border-[var(--accent)] bg-[var(--accent-soft)]/40"
                          : "border-[var(--border)] bg-[var(--surface-2)]/50 opacity-85"
                      }`}
                    >
                      <div className="flex items-start justify-between gap-2">
                        <div>
                          <div className="font-semibold">
                            {p.name[lang] ?? p.name.ru ?? p.id}
                          </div>
                          <div className="mt-0.5 text-xs text-[var(--muted)]">
                            {p.regions[lang] ?? p.regions.ru}
                          </div>
                        </div>
                        {isActive ? (
                          <span className="badge bg-[var(--ok-soft)] text-[var(--ok)]">
                            <CheckCircle2 className="h-3 w-3" />
                            ESIA
                          </span>
                        ) : (
                          <span className="badge bg-[var(--surface-2)] text-[var(--muted)]">
                            {tr.comingSoon}
                          </span>
                        )}
                      </div>
                      <p className="mt-2 text-xs text-[var(--muted)]">
                        {isActive
                          ? p.description[lang] ?? p.description.ru
                          : p.coming_soon_msg?.[lang] ?? tr.onboarding.csvHint}
                      </p>
                      <div className="mt-3 flex flex-wrap items-center gap-2">
                        {isActive ? (
                          <>
                            <button
                              type="button"
                              disabled={busy}
                              className="btn btn-primary !py-1.5 !text-xs"
                              onClick={() => connectProvider(p.id)}
                            >
                              {tr.connect}
                              <ArrowRight className="h-3.5 w-3.5" />
                            </button>
                            <button
                              type="button"
                              className="btn btn-ghost !py-1.5 !text-xs"
                              onClick={() => setStep("alt-auth")}
                            >
                              <ChevronDown className="h-3.5 w-3.5" />
                              {desktopMode ? tr.onboarding.altLogin : "Token / cURL"}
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
            </section>

            <div className="grid gap-4 sm:grid-cols-2">
              <button
                type="button"
                className="card flex items-start gap-3 p-5 text-left transition-colors hover:bg-[var(--surface-2)]"
                onClick={() => setStep("manual")}
              >
                <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-[var(--surface-2)]">
                  <BookOpen className="h-5 w-5 text-[var(--accent)]" />
                </div>
                <div>
                  <div className="font-semibold">{tr.onboarding.manualTitle}</div>
                  <div className="mt-0.5 text-xs text-[var(--muted)]">
                    {tr.onboarding.manualDesc}
                  </div>
                </div>
              </button>

              <button
                type="button"
                disabled={busy}
                className="card flex items-start gap-3 p-5 text-left transition-colors hover:bg-[var(--surface-2)]"
                onClick={() => finishManual("demo")}
              >
                <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-[var(--accent-soft)]">
                  <Sparkles className="h-5 w-5 text-[var(--accent)]" />
                </div>
                <div>
                  <div className="font-semibold">{tr.onboarding.demoTitle}</div>
                  <div className="mt-0.5 text-xs text-[var(--muted)]">
                    {tr.onboarding.demoDesc}
                  </div>
                </div>
              </button>
            </div>
          </div>
        )}

        {step === "manual" && (
          <div className="card mx-auto max-w-md p-6">
            <h2 className="text-lg font-semibold">{tr.onboarding.manualTitle}</h2>
            <p className="mt-1 text-sm text-[var(--muted)]">{tr.onboarding.manualDesc}</p>
            <label className="mt-4 block text-xs font-medium text-[var(--muted)]">
              {tr.onboarding.nameLabel}
            </label>
            <input
              className="input mt-1.5"
              value={owner}
              onChange={(e) => setOwner(e.target.value)}
              placeholder={tr.onboarding.namePlaceholder}
            />
            <div className="mt-5 flex items-center justify-between gap-2">
              <button type="button" className="btn btn-ghost" onClick={() => setStep("choice")}>
                {tr.back}
              </button>
              <button
                type="button"
                disabled={busy}
                className="btn btn-primary"
                onClick={() => finishManual("manual")}
              >
                {tr.onboarding.startUsing}
              </button>
            </div>
          </div>
        )}

        {step === "alt-auth" && (
          <div className="card mx-auto max-w-lg p-6">
            <h2 className="text-lg font-semibold">{tr.onboarding.altLogin}</h2>
            <p className="mt-1 text-sm text-[var(--muted)]">{tr.onboarding.altLoginDesc}</p>
            <textarea
              className="input mt-4 min-h-32 font-mono text-xs"
              value={authInput}
              onChange={(e) => setAuthInput(e.target.value)}
              placeholder="curl 'https://dnevnik2.petersburgedu.ru/api/...' -H 'Cookie: X-JWT-Token=...'"
            />
            <div className="mt-5 flex items-center justify-between gap-2">
              <button type="button" className="btn btn-ghost" onClick={() => setStep("choice")}>
                {tr.back}
              </button>
              <button
                type="button"
                disabled={busy || !authInput.trim()}
                className="btn btn-primary"
                onClick={submitAltAuth}
              >
                {tr.connect}
              </button>
            </div>
          </div>
        )}

        {step === "profiles" && (
          <div className="card mx-auto max-w-lg p-6">
            <h2 className="text-lg font-semibold">{tr.onboarding.pickProfile}</h2>
            <div className="mt-4 space-y-2">
              {profiles.map((p) => (
                <button
                  key={p.external_id}
                  type="button"
                  disabled={busy}
                  onClick={() => selectProfile(p)}
                  className="flex w-full items-center justify-between rounded-xl border border-[var(--border)] p-4 text-left hover:bg-[var(--surface-2)]"
                >
                  <div>
                    <div className="font-semibold">{p.full_name}</div>
                    <div className="text-xs text-[var(--muted)]">
                      {[p.school, p.class_name].filter(Boolean).join(" • ")}
                    </div>
                  </div>
                  <ArrowRight className="h-4 w-4 text-[var(--muted)]" />
                </button>
              ))}
            </div>
          </div>
        )}
      </div>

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
            disabled={busy || !csvText.trim()}
            className="btn btn-primary"
            onClick={submitCSV}
          >
            {tr.settings.csvImportBtn}
          </button>
        </div>
      </Modal>
    </div>
  );
}
