import { useBrandThemeSync } from "@/lib/brand-theme";

/** Applies the panel's saved colours (GET /branding) to <html>. */
export function BrandThemeSync() {
  useBrandThemeSync();
  return null;
}
