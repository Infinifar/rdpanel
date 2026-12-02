import { describe, expect, it } from "vitest";

import en from "@/i18n/locales/en.json";
import ru from "@/i18n/locales/ru.json";

type Tree = { [k: string]: string | Tree };

const PLURAL = /_(zero|one|two|few|many|other)$/;

function keys(tree: Tree, prefix = ""): string[] {
  return Object.entries(tree).flatMap(([k, v]) =>
    typeof v === "string" ? [prefix + k] : keys(v, `${prefix}${k}.`),
  );
}

/** Keys with plural suffixes collapsed (en has one/other, ru has one/few/many/other). */
function baseKeys(tree: Tree): string[] {
  return [...new Set(keys(tree).map((k) => k.replace(PLURAL, "")))].sort();
}

describe("locales", () => {
  it("ru has exactly the same keys as en (modulo plural forms)", () => {
    expect(baseKeys(ru as Tree)).toEqual(baseKeys(en as Tree));
  });

  it("plural keys have every form the language needs", () => {
    const enKeys = keys(en as Tree);
    const ruKeys = new Set(keys(ru as Tree));
    const plurals = [...new Set(enKeys.filter((k) => PLURAL.test(k)).map((k) => k.replace(PLURAL, "")))];
    expect(plurals.length).toBeGreaterThan(0);
    for (const base of plurals) {
      expect(enKeys).toContain(`${base}_one`);
      expect(enKeys).toContain(`${base}_other`);
      for (const form of ["one", "few", "many", "other"]) expect(ruKeys.has(`${base}_${form}`), `${base}_${form}`).toBe(true);
    }
  });

  it("has no empty strings and keeps interpolation variables", () => {
    expect(JSON.stringify(en)).not.toContain('""');
    expect(JSON.stringify(ru)).not.toContain('""');
    const vars = (s: string) => [...s.matchAll(/\{\{(\w+)\}\}/g)].map((m) => m[1]).sort();
    const flat = (t: Tree, p = ""): Record<string, string> =>
      Object.entries(t).reduce<Record<string, string>>((acc, [k, v]) => {
        if (typeof v === "string") acc[p + k] = v;
        else Object.assign(acc, flat(v, `${p}${k}.`));
        return acc;
      }, {});
    const e = flat(en as Tree);
    const r = flat(ru as Tree);
    for (const [k, v] of Object.entries(r)) {
      const enValue = e[k] ?? e[k.replace(PLURAL, "_other")];
      if (enValue === undefined) continue;
      expect(vars(v), k).toEqual(vars(enValue));
    }
  });
});

describe("translation keys used in the code", () => {
  // Literal t("a.b") calls in the app (not mocks or tests): a key missing from
  // the locales renders as the raw key, and the parity test above cannot see it.
  const sources = import.meta.glob(["/src/**/*.{ts,tsx}", "!/src/**/*.test.{ts,tsx}", "!/src/mocks/**", "!/src/test/**"], {
    query: "?raw",
    import: "default",
    eager: true,
  }) as Record<string, string>;
  const known = new Set(keys(en as Tree).map((k) => k.replace(PLURAL, "")));

  it("every literal key exists in en", () => {
    const missing: string[] = [];
    for (const [file, src] of Object.entries(sources)) {
      for (const m of src.matchAll(/\bt\(\s*"([A-Za-z0-9_]+(?:\.[A-Za-z0-9_]+)+)"/g)) {
        if (m[1] && !known.has(m[1])) missing.push(`${m[1]} (${file})`);
      }
    }
    expect(Object.keys(sources).length).toBeGreaterThan(50);
    expect(missing).toEqual([]);
  });
});
