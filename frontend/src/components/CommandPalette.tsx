import { useEffect, useState } from "react";
import { Command, CornerDownLeft, Search } from "lucide-react";
import { api } from "../api/client";
import type { Catalog } from "../i18n/catalog";

export interface PaletteItem {
  id: string;
  label: string;
  group: string;
  action: () => void;
}

export function CommandPalette({
  open,
  onClose,
  items,
  tr,
  onQuickCmdDone,
  onToast,
}: {
  open: boolean;
  onClose: () => void;
  items: PaletteItem[];
  tr: Catalog;
  onQuickCmdDone: () => void;
  onToast: (msg: string, tone?: "default" | "ok" | "error") => void;
}) {
  const [query, setQuery] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (open) setQuery("");
  }, [open]);

  useEffect(() => {
    if (!open) return;
    const prev = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.stopPropagation();
        onClose();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("keydown", onKey);
      prev?.focus();
    };
  }, [open, onClose]);

  if (!open) return null;

  const q = query.trim().toLowerCase();
  const filtered = q
    ? items.filter((it) => it.label.toLowerCase().includes(q))
    : items;

  const runQuickCmd = async () => {
    if (!query.trim()) return;
    setBusy(true);
    try {
      const res = await api<{ message?: string; status?: string }>("/api/v1/quickcmd", {
        method: "POST",
        body: JSON.stringify({ input: query.trim() }),
      });
      onToast(res.message || res.status || tr.done, "ok");
      onQuickCmdDone();
      onClose();
    } catch (err) {
      onToast(err instanceof Error ? err.message : tr.errors.generic, "error");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div
      className="fixed inset-0 z-50 flex items-start justify-center bg-black/45 px-4 pt-20 backdrop-blur-[2px]"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div
        className="card w-full max-w-xl overflow-hidden shadow-[var(--shadow-md)]"
        role="dialog"
        aria-modal="true"
        aria-label={tr.palette.placeholder}
      >
        <div className="flex items-center gap-2.5 border-b border-[var(--border)] px-4 py-3">
          <Search className="h-4 w-4 text-[var(--muted)]" />
          <input
            autoFocus
            className="w-full bg-transparent text-sm outline-none"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder={tr.palette.placeholder}
            onKeyDown={(e) => {
              if (e.key === "Escape") onClose();
              if (e.key === "Enter") {
                if (filtered.length > 0 && !query.trim().toLowerCase().startsWith("add ")) {
                  filtered[0].action();
                  onClose();
                } else if (query.trim()) {
                  void runQuickCmd();
                }
              }
            }}
          />
          <kbd className="rounded bg-[var(--surface-2)] px-1.5 py-0.5 text-[10px] text-[var(--muted)]">
            ESC
          </kbd>
        </div>
        <div className="max-h-72 overflow-y-auto p-2">
          {filtered.map((it) => (
            <button
              key={it.id}
              type="button"
              onClick={() => {
                it.action();
                onClose();
              }}
              className="flex w-full items-center justify-between rounded-lg px-3 py-2 text-left text-sm hover:bg-[var(--surface-2)]"
            >
              <span>{it.label}</span>
              <span className="text-xs text-[var(--muted)]">{it.group}</span>
            </button>
          ))}
          {query.trim() && (
            <button
              type="button"
              disabled={busy}
              onClick={() => void runQuickCmd()}
              className="mt-1 flex w-full items-center justify-between rounded-lg bg-[var(--accent-soft)] px-3 py-2 text-left text-sm text-[var(--accent)]"
            >
              <span className="flex items-center gap-2">
                <Command className="h-3.5 w-3.5" />
                {query.trim()}
              </span>
              <CornerDownLeft className="h-3.5 w-3.5" />
            </button>
          )}
        </div>
        <div className="border-t border-[var(--border)] px-4 py-2 text-xs text-[var(--muted)]">
          {tr.palette.hint}
        </div>
      </div>
    </div>
  );
}
