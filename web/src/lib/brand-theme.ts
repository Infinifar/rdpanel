import { useQuery } from "@tanstack/react-query";
import { useEffect } from "react";

import type { Schemas } from "@/api/client";
import { dashboardApi } from "@/api/system";

/** Panel colours from GET /branding (components.schemas.Theme). */
export type BrandTheme = Schemas["Theme"];

export const DEFAULT_BRAND_THEME: BrandTheme = { preset: "rustdesk", accent: null, background_light: null, background_dark: null };

/** Cached copy of the last theme, so a reload paints the right colours before /branding answers. */
export const BRAND_THEME_STORAGE_KEY = "rdpanel-brand-theme";

const STYLE_ID = "rdpanel-brand-theme";
const HEX = /^#[0-9a-f]{6}$/i;

export function isHexColor(v: unknown): v is string {
  return typeof v === "string" && HEX.test(v);
}

function sanitize(t: Partial<BrandTheme> | null | undefined): BrandTheme {
  const color = (v: unknown) => (isHexColor(v) ? v.toLowerCase() : null);
  return {
    preset: t?.preset === "shadcn" ? "shadcn" : "rustdesk",
    accent: color(t?.accent),
    background_light: color(t?.background_light),
    background_dark: color(t?.background_dark),
  };
}

export function readStoredBrandTheme(storage: Pick<Storage, "getItem"> = localStorage): BrandTheme {
  try {
    const raw = storage.getItem(BRAND_THEME_STORAGE_KEY);
    return raw ? sanitize(JSON.parse(raw) as Partial<BrandTheme>) : DEFAULT_BRAND_THEME;
  } catch {
    return DEFAULT_BRAND_THEME;
  }
}

interface Hsl {
  h: number;
  s: number;
  l: number;
}

export function hexToHsl(hex: string): Hsl {
  const n = parseInt(hex.slice(1), 16);
  const r = ((n >> 16) & 255) / 255;
  const g = ((n >> 8) & 255) / 255;
  const b = (n & 255) / 255;
  const max = Math.max(r, g, b);
  const min = Math.min(r, g, b);
  const l = (max + min) / 2;
  let h = 0;
  let s = 0;
  if (max !== min) {
    const d = max - min;
    s = l > 0.5 ? d / (2 - max - min) : d / (max + min);
    if (max === r) h = (g - b) / d + (g < b ? 6 : 0);
    else if (max === g) h = (b - r) / d + 2;
    else h = (r - g) / d + 4;
    h *= 60;
  }
  return { h: Math.round(h), s: Math.round(s * 1000) / 10, l: Math.round(l * 1000) / 10 };
}

/** Relative luminance (WCAG) of a #RRGGBB colour. */
export function luminance(hex: string): number {
  const n = parseInt(hex.slice(1), 16);
  const ch = (v: number) => {
    const c = v / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  };
  return 0.2126 * ch((n >> 16) & 255) + 0.7152 * ch((n >> 8) & 255) + 0.0722 * ch(n & 255);
}

const hsl = ({ h, s, l }: Hsl, dl = 0, maxS = 100) =>
  `${h} ${Math.min(s, maxS)}% ${Math.round(Math.min(100, Math.max(0, l + dl)) * 10) / 10}%`;

/** CSS custom properties for an accent colour. */
export function accentVars(hex: string): Record<string, string> {
  const c = hexToHsl(hex);
  const fg = luminance(hex) > 0.45 ? "0 0% 9%" : "0 0% 100%";
  return { "--primary": hsl(c), "--primary-foreground": fg, "--ring": hsl(c) };
}

/**
 * CSS custom properties for a page background. Cards, hover, borders and the
 * sidebar are lighter (dark mode) or darker (light mode) steps of the same hue.
 */
export function backgroundVars(hex: string, dark: boolean): Record<string, string> {
  const c = hexToHsl(hex);
  const sign = dark ? 1 : -1;
  const step = (d: number) => hsl(c, sign * d, 30);
  const v: Record<string, string> = {
    "--background": hsl(c),
    "--card": dark ? step(4.5) : hsl(c),
    "--popover": dark ? step(4.5) : hsl(c),
    "--secondary": step(dark ? 8 : 5),
    "--muted": step(dark ? 8 : 5),
    "--accent": step(dark ? 12 : 9),
    "--border": step(dark ? 10 : 12),
    "--input": step(dark ? 14 : 17),
    "--sidebar": dark ? step(4.5) : step(5),
    "--sidebar-border": step(dark ? 8 : 12),
    "--sidebar-accent": step(dark ? 8 : 9),
  };
  // A light background in dark mode (or the reverse) needs readable text.
  const lightBg = luminance(hex) > 0.4;
  const fg = lightBg ? "0 0% 9%" : "0 0% 98%";
  const muted = lightBg ? "0 0% 38%" : "0 0% 62%";
  if (lightBg === dark) {
    for (const k of ["--foreground", "--card-foreground", "--popover-foreground", "--secondary-foreground", "--accent-foreground"]) v[k] = fg;
    v["--muted-foreground"] = muted;
    v["--sidebar-foreground"] = fg;
  }
  return v;
}

/** The stylesheet that applies the overrides; "" when the theme has none. */
export function brandThemeCss(t: BrandTheme): string {
  const block = (sel: string, vars: Record<string, string>) =>
    Object.keys(vars).length ? `${sel}{${Object.entries(vars).map(([k, v]) => `${k}:${v};`).join("")}}` : "";
  const light = { ...(t.background_light ? backgroundVars(t.background_light, false) : {}), ...(t.accent ? accentVars(t.accent) : {}) };
  const dark = { ...(t.background_dark ? backgroundVars(t.background_dark, true) : {}), ...(t.accent ? accentVars(t.accent) : {}) };
  // The extra [data-brand] beats the preset selectors (:root[data-theme], .dark[data-theme]).
  return block(":root[data-brand]", light) + block(":root.dark[data-brand]", dark);
}

/**
 * Applies a theme to <html>: the preset as data-theme, the colour overrides
 * as a <style> element. persist=false previews without touching the cache.
 */
export function applyBrandTheme(theme: Partial<BrandTheme> | null | undefined, persist = true, root: HTMLElement = document.documentElement) {
  const t = sanitize(theme);
  if (t.preset === "rustdesk") root.removeAttribute("data-theme");
  else root.setAttribute("data-theme", t.preset);
  const css = brandThemeCss(t);
  root.toggleAttribute("data-brand", css !== "");
  let el = document.getElementById(STYLE_ID) as HTMLStyleElement | null;
  if (css) {
    if (!el) {
      el = document.createElement("style");
      el.id = STYLE_ID;
      document.head.appendChild(el);
    }
    el.textContent = css;
  } else {
    el?.remove();
  }
  if (persist) {
    try {
      localStorage.setItem(BRAND_THEME_STORAGE_KEY, JSON.stringify(t));
    } catch {
      /* storage off: colours still apply for this page */
    }
  }
}

/** Keeps <html> in step with the panel's saved theme (GET /branding). */
export function useBrandThemeSync() {
  const q = useQuery({ queryKey: ["branding"], queryFn: () => dashboardApi.branding(), staleTime: 5 * 60_000 });
  const theme = q.data?.theme;
  useEffect(() => {
    if (theme) applyBrandTheme(theme);
  }, [theme]);
}
