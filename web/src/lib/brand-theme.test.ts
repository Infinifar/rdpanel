import { afterEach, describe, expect, it } from "vitest";

import {
  accentVars,
  applyBrandTheme,
  backgroundVars,
  brandThemeCss,
  DEFAULT_BRAND_THEME,
  hexToHsl,
  readStoredBrandTheme,
} from "@/lib/brand-theme";
import { markOnboardingSeen, onboardingSeen, onboardingSteps } from "@/lib/onboarding";

const mem = (init: Record<string, string> = {}) => {
  const m = new Map(Object.entries(init));
  return { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) };
};

describe("brand theme", () => {
  afterEach(() => applyBrandTheme(DEFAULT_BRAND_THEME, false));

  it("converts colours to the HSL triplets the CSS variables use", () => {
    expect(hexToHsl("#0071ff")).toEqual({ h: 213, s: 100, l: 50 });
    expect(hexToHsl("#18191e")).toEqual({ h: 230, s: 11.1, l: 10.6 });
    expect(hexToHsl("#ffffff")).toEqual({ h: 0, s: 0, l: 100 });
  });

  it("picks readable text on the accent", () => {
    expect(accentVars("#0071ff")["--primary-foreground"]).toBe("0 0% 100%");
    expect(accentVars("#ffd60a")["--primary-foreground"]).toBe("0 0% 9%");
  });

  it("derives surfaces from the background", () => {
    const d = backgroundVars("#101010", true);
    expect(d["--background"]).toBe("0 0% 6.3%");
    expect(d["--card"]).toBe("0 0% 10.8%");
    expect(d["--foreground"]).toBeUndefined(); // dark page, dark mode: preset text stays
    const l = backgroundVars("#f5f0e6", false);
    expect(l["--border"]).toMatch(/% 80\.\d%$|% 8\d(\.\d)?%$/);
    // a light page forced into dark mode gets dark text
    expect(backgroundVars("#f5f0e6", true)["--foreground"]).toBe("0 0% 9%");
  });

  it("writes only the overrides that are set", () => {
    expect(brandThemeCss(DEFAULT_BRAND_THEME)).toBe("");
    const css = brandThemeCss({ ...DEFAULT_BRAND_THEME, accent: "#ff8800" });
    expect(css).toContain(":root[data-brand]{--primary:");
    expect(css).toContain(":root.dark[data-brand]{--primary:");
    expect(brandThemeCss({ ...DEFAULT_BRAND_THEME, background_dark: "#000000" })).not.toContain(":root[data-brand]{");
  });

  it("applies the preset and overrides to <html>", () => {
    const root = document.documentElement;
    applyBrandTheme({ preset: "shadcn", accent: "#ff8800", background_light: null, background_dark: null }, false);
    expect(root.dataset.theme).toBe("shadcn");
    expect(root.hasAttribute("data-brand")).toBe(true);
    expect(document.getElementById("rdpanel-brand-theme")?.textContent).toContain("--primary:");
    applyBrandTheme(DEFAULT_BRAND_THEME, false);
    expect(root.hasAttribute("data-theme")).toBe(false);
    expect(root.hasAttribute("data-brand")).toBe(false);
    expect(document.getElementById("rdpanel-brand-theme")).toBeNull();
  });

  it("reads a damaged cache as the default", () => {
    expect(readStoredBrandTheme(mem())).toEqual(DEFAULT_BRAND_THEME);
    expect(readStoredBrandTheme(mem({ "rdpanel-brand-theme": "{" }))).toEqual(DEFAULT_BRAND_THEME);
    expect(readStoredBrandTheme(mem({ "rdpanel-brand-theme": '{"preset":"x","accent":"red","background_dark":"#ABCDEF"}' }))).toEqual({
      ...DEFAULT_BRAND_THEME,
      background_dark: "#abcdef",
    });
  });
});

describe("onboarding", () => {
  it("remembers per user", () => {
    const s = mem();
    expect(onboardingSeen(1, s)).toBe(false);
    markOnboardingSeen(1, s);
    expect(onboardingSeen(1, s)).toBe(true);
    expect(onboardingSeen(2, s)).toBe(false);
  });

  it("shows admin pages to admins only", () => {
    const admin = onboardingSteps(true).map((s) => s.path);
    const user = onboardingSteps(false).map((s) => s.path);
    expect(admin).toContain("/acl");
    expect(user).not.toContain("/acl");
    expect(user).not.toContain("/users");
  });
});
