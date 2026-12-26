import { useEffect, useMemo, useState } from "react";
import { ArrowLeft, Check, Copy, Search, X } from "lucide-react";
import { DOC_CATEGORIES, DOC_PAGES, type DocBlock, type Lang } from "../docs/docsData";

function CodeBlock({ code, lang, uiLang }: { code: string; lang?: string; uiLang: Lang }) {
  const [copied, setCopied] = useState(false);
  const ru = uiLang === "ru";
  return (
    <div className="my-4 overflow-hidden rounded-md border border-[var(--border)]" style={{ background: "var(--term-bg)" }}>
      <div className="flex items-center justify-between border-b border-white/10 px-3 py-1.5 text-[11px] text-neutral-400">
        <span className="font-mono">{lang || "sh"}</span>
        <button
          type="button"
          onClick={() => {
            void navigator.clipboard?.writeText(code);
            setCopied(true);
            setTimeout(() => setCopied(false), 1400);
          }}
          className="inline-flex items-center gap-1 rounded px-1.5 py-0.5 font-mono text-[10px] text-neutral-200 hover:bg-white/10"
        >
          {copied ? <Check className="h-3 w-3 text-emerald-400" /> : <Copy className="h-3 w-3" />}
          {copied ? (ru ? "Скопировано" : "Copied") : ru ? "Копировать" : "Copy"}
        </button>
      </div>
      <pre className="cmd-scroll overflow-x-auto px-4 py-3 font-mono text-[12px] leading-relaxed text-neutral-100">
        <code>{code}</code>
      </pre>
    </div>
  );
}

function BlockRenderer({ block, lang }: { block: DocBlock; lang: Lang }) {
  switch (block.type) {
    case "h2":
      return (
        <h2
          id={block.id}
          className="mt-9 mb-3 scroll-mt-24 border-b border-[var(--border)] pb-1.5 text-lg font-semibold tracking-tight"
        >
          {block.text}
        </h2>
      );
    case "p":
      return <p className="my-3 text-[14.5px] leading-relaxed text-[var(--text)]/90">{block.text}</p>;
    case "ul":
      return (
        <ul className="my-3 list-disc space-y-1.5 pl-5 text-[14px] leading-relaxed text-[var(--text)]/90">
          {block.items?.map((it, i) => <li key={i}>{it}</li>)}
        </ul>
      );
    case "ol":
      return (
        <ol className="my-3 list-decimal space-y-1.5 pl-5 text-[14px] leading-relaxed text-[var(--text)]/90">
          {block.items?.map((it, i) => <li key={i}>{it}</li>)}
        </ol>
      );
    case "code":
      return <CodeBlock code={block.code ?? ""} lang={block.lang} uiLang={lang} />;
    case "note":
      return (
        <div
          className="my-4 rounded-md border border-[var(--border)] px-4 py-3 text-[13.5px] leading-relaxed"
          style={{ background: "var(--accent-soft)" }}
        >
          <strong className="mr-1.5 font-semibold" style={{ color: "var(--accent)" }}>
            {lang === "ru" ? "Примечание:" : "Note:"}
          </strong>
          {block.text}
        </div>
      );
    case "warn":
      return (
        <div
          className="my-4 rounded-md border border-[var(--warn)]/35 px-4 py-3 text-[13.5px] leading-relaxed"
          style={{ background: "var(--warn-soft)" }}
        >
          <strong className="mr-1.5 font-semibold" style={{ color: "var(--warn)" }}>
            {lang === "ru" ? "Важно:" : "Important:"}
          </strong>
          {block.text}
        </div>
      );
    case "table":
      return (
        <div className="my-4 overflow-x-auto rounded-md border border-[var(--border)]">
          <table className="w-full border-collapse text-left text-[13px]">
            <thead>
              <tr className="border-b border-[var(--border)] bg-[var(--surface-2)]">
                {block.headers?.map((h) => (
                  <th key={h} className="px-3 py-2 font-medium text-[var(--muted)]">{h}</th>
                ))}
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--border)]">
              {block.rows?.map((r, ri) => (
                <tr key={ri} className="bg-[var(--surface)]">
                  {r.map((c, ci) => (
                    <td key={ci} className={`px-3 py-2 ${ci === 1 ? "font-mono text-xs text-[var(--muted)]" : ""}`}>{c}</td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      );
  }
}

export function DocsView({
  lang,
  slug,
  onSelectSlug,
  onBackHome,
}: {
  lang: Lang;
  slug: string;
  onSelectSlug: (s: string) => void;
  onBackHome: () => void;
}) {
  const ru = lang === "ru";
  const [searchOpen, setSearchOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [activeHeading, setActiveHeading] = useState<string>("");

  const page = DOC_PAGES.find((p) => p.slug === slug) ?? DOC_PAGES[0];
  const blocks = page.blocks[lang];
  const headings = useMemo(
    () => blocks.filter((b) => b.type === "h2" && b.id && b.text) as Array<{ id: string; text: string }>,
    [blocks],
  );

  // Cmd/Ctrl+K search
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setSearchOpen((v) => !v);
      } else if (e.key === "Escape") {
        setSearchOpen(false);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  // Scroll-spy for right ToC
  useEffect(() => {
    const onScroll = () => {
      let current = headings[0]?.id ?? "";
      for (const h of headings) {
        const el = document.getElementById(h.id);
        if (el && el.getBoundingClientRect().top <= 130) {
          current = h.id;
        }
      }
      setActiveHeading(current);
    };
    onScroll();
    window.addEventListener("scroll", onScroll, { passive: true });
    return () => window.removeEventListener("scroll", onScroll);
  }, [headings]);

  const searchResults = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return DOC_PAGES;
    return DOC_PAGES.filter((p) => {
      const hay = [
        p.title[lang],
        p.summary[lang],
        ...p.blocks[lang].map((b) => b.text ?? b.code ?? (b.items ?? []).join(" ")),
      ]
        .join(" ")
        .toLowerCase();
      return hay.includes(q);
    });
  }, [query, lang]);

  return (
    <div className="mx-auto grid max-w-6xl gap-8 px-5 py-8 lg:grid-cols-12">
      {/* Left Sidebar */}
      <aside className="lg:col-span-3">
        <div className="sticky top-20 space-y-5">
          <div className="flex items-center justify-between gap-2">
            <button
              type="button"
              onClick={onBackHome}
              className="inline-flex items-center gap-1.5 text-xs text-[var(--muted)] hover:text-[var(--text)]"
            >
              <ArrowLeft className="h-3.5 w-3.5" />
              {ru ? "На главную" : "Back home"}
            </button>
          </div>

          <button
            type="button"
            onClick={() => setSearchOpen(true)}
            className="flex w-full items-center justify-between rounded-md border border-[var(--border)] bg-[var(--surface)] px-3 py-1.5 text-xs text-[var(--muted)] hover:border-[var(--border-strong)]"
          >
            <span className="inline-flex items-center gap-2">
              <Search className="h-3.5 w-3.5" />
              {ru ? "Поиск по документации" : "Search docs"}
            </span>
            <kbd className="rounded bg-[var(--surface-2)] px-1 font-mono text-[10px]">⌘K</kbd>
          </button>

          <nav className="space-y-4">
            {DOC_CATEGORIES.map((cat) => {
              const items = DOC_PAGES.filter((p) => p.category === cat.id);
              if (items.length === 0) return null;
              return (
                <div key={cat.id}>
                  <div className="mb-1.5 px-2 text-[11px] font-medium uppercase tracking-wider text-[var(--muted)]">
                    {cat.label[lang]}
                  </div>
                  <div className="space-y-0.5">
                    {items.map((it) => {
                      const active = it.slug === page.slug;
                      return (
                        <button
                          key={it.slug}
                          type="button"
                          onClick={() => {
                            onSelectSlug(it.slug);
                            window.scrollTo({ top: 0, behavior: "smooth" });
                          }}
                          className={`block w-full rounded-md px-2.5 py-1.5 text-left text-[13px] transition-colors ${
                            active
                              ? "bg-[var(--surface-2)] font-medium text-[var(--text)]"
                              : "text-[var(--muted)] hover:bg-[var(--surface)] hover:text-[var(--text)]"
                          }`}
                        >
                          {it.title[lang]}
                        </button>
                      );
                    })}
                  </div>
                </div>
              );
            })}
          </nav>
        </div>
      </aside>

      {/* Main Content */}
      <article className="min-w-0 lg:col-span-7">
        <div className="mb-6 border-b border-[var(--border)] pb-5">
          <h1 className="text-2xl font-semibold tracking-tight sm:text-3xl">{page.title[lang]}</h1>
          <p className="mt-2 text-sm leading-relaxed text-[var(--muted)]">{page.summary[lang]}</p>
        </div>
        {blocks.map((b, i) => (
          <BlockRenderer key={i} block={b} lang={lang} />
        ))}
      </article>

      {/* Right ToC */}
      <aside className="hidden lg:col-span-2 lg:block">
        {headings.length > 0 && (
          <div className="sticky top-20 space-y-2">
            <div className="text-[11px] font-medium uppercase tracking-wider text-[var(--muted)]">
              {ru ? "На странице" : "On this page"}
            </div>
            <div className="space-y-1 border-l border-[var(--border)] pl-3 text-xs">
              {headings.map((h) => (
                <a
                  key={h.id}
                  href={`#${h.id}`}
                  onClick={(e) => {
                    e.preventDefault();
                    document.getElementById(h.id)?.scrollIntoView({ behavior: "smooth" });
                  }}
                  className={`block py-0.5 transition-colors ${
                    activeHeading === h.id
                      ? "font-medium text-[var(--accent)]"
                      : "text-[var(--muted)] hover:text-[var(--text)]"
                  }`}
                >
                  {h.text}
                </a>
              ))}
            </div>
          </div>
        )}
      </aside>

      {/* Search Modal */}
      {searchOpen && (
        <div
          className="fixed inset-0 z-50 flex items-start justify-center bg-black/50 p-4 pt-20"
          onMouseDown={(e) => {
            if (e.target === e.currentTarget) setSearchOpen(false);
          }}
        >
          <div className="surface-panel w-full max-w-lg overflow-hidden">
            <div className="flex items-center gap-2 border-b border-[var(--border)] px-3.5 py-2.5">
              <Search className="h-4 w-4 text-[var(--muted)]" />
              <input
                autoFocus
                className="flex-1 bg-transparent text-sm outline-none"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder={ru ? "Найти раздел или команду..." : "Find a guide or command..."}
              />
              <button
                type="button"
                onClick={() => setSearchOpen(false)}
                className="text-[var(--muted)] hover:text-[var(--text)]"
              >
                <X className="h-4 w-4" />
              </button>
            </div>
            <div className="max-h-80 divide-y divide-[var(--border)] overflow-y-auto">
              {searchResults.map((res) => (
                <button
                  key={res.slug}
                  type="button"
                  onClick={() => {
                    onSelectSlug(res.slug);
                    setSearchOpen(false);
                    setQuery("");
                    window.scrollTo({ top: 0 });
                  }}
                  className="block w-full px-4 py-2.5 text-left hover:bg-[var(--surface-2)]"
                >
                  <div className="text-sm font-medium">{res.title[lang]}</div>
                  <div className="truncate text-xs text-[var(--muted)]">{res.summary[lang]}</div>
                </button>
              ))}
              {searchResults.length === 0 && (
                <div className="px-4 py-8 text-center text-xs text-[var(--muted)]">
                  {ru ? "Ничего не найдено" : "No results found"}
                </div>
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
