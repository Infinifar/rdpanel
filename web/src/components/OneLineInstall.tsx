import { Terminal } from "lucide-react";
import { useTranslation } from "react-i18next";

import { CopyButton, Mono } from "@/components/common";
import { oneLiners } from "@/pages/my/install";

type Which = "windows" | "unix";

/**
 * Copyable one-command installs of a share link: PowerShell, CMD / .bat and
 * curl | sh for Linux and macOS.
 */
export function OneLineInstall({ link, only }: { link: string; only?: Which }) {
  const { t } = useTranslation();
  const c = oneLiners(link);
  const rows: { key: string; label: string; cmd: string; which: Which }[] = [
    { key: "ps", label: t("install.oneLine.powershell"), cmd: c.powershell, which: "windows" },
    { key: "cmd", label: t("install.oneLine.cmd"), cmd: c.cmd, which: "windows" },
    { key: "unix", label: t("install.oneLine.unix"), cmd: c.unix, which: "unix" },
  ];
  return (
    <div className="space-y-2">
      <div className="flex items-center gap-1.5 text-sm font-medium">
        <Terminal className="h-3.5 w-3.5 text-muted-foreground" />
        {t("install.oneLine.title")}
      </div>
      {rows
        .filter((r) => !only || r.which === only)
        .map((r) => (
          <div key={r.key} className="space-y-1">
            <div className="text-xs text-muted-foreground">{r.label}</div>
            <div className="flex items-start gap-1 rounded-md border bg-muted/40 p-2">
              <Mono className="min-w-0 flex-1 break-all text-[11px] leading-relaxed">{r.cmd}</Mono>
              <CopyButton value={r.cmd} />
            </div>
          </div>
        ))}
      <p className="text-xs text-muted-foreground">{t(only === "unix" ? "install.oneLine.hintUnix" : only === "windows" ? "install.oneLine.hintWindows" : "install.oneLine.hint")}</p>
    </div>
  );
}
