import themesData from "../../../internal/themes/themes.json";

export interface ThemeDef {
  id: string;
  name: string;
  isDark: boolean;
  vars: Record<string, string>;
}

export const BUILTIN_THEMES: ThemeDef[] = themesData as ThemeDef[];

export function resolveTheme(themeId: string): ThemeDef {
  if (!themeId) {
    return BUILTIN_THEMES.find((t) => t.id === "dark") ?? BUILTIN_THEMES[0];
  }
  if (themeId === "auto") {
    const prefersDark =
      typeof window !== "undefined" &&
      window.matchMedia?.("(prefers-color-scheme: dark)").matches;
    return BUILTIN_THEMES.find((t) => t.id === (prefersDark ? "dark" : "light")) ?? BUILTIN_THEMES[0];
  }
  // Support legacy aliases seamlessly
  const alias: Record<string, string> = {
    catppuccin: "catppuccin-mocha",
    "everforest-dark": "everforest",
  };
  const target = alias[themeId] ?? themeId;
  return BUILTIN_THEMES.find((t) => t.id === target) ?? BUILTIN_THEMES.find((t) => t.id === "dark") ?? BUILTIN_THEMES[0];
}

export function applyTheme(themeId: string): ThemeDef {
  const def = resolveTheme(themeId);
  const root = document.documentElement;
  for (const [k, v] of Object.entries(def.vars)) {
    root.style.setProperty(k, v);
  }
  if (!def.vars["--sidebar-bg"]) {
    root.style.setProperty("--sidebar-bg", def.vars["--surface"] ?? def.vars["--bg"]);
  }
  if (!def.vars["--border-strong"]) {
    root.style.setProperty("--border-strong", def.vars["--border"]);
  }
  root.dataset.theme = def.id;
  root.style.colorScheme = def.isDark ? "dark" : "light";
  return def;
}
