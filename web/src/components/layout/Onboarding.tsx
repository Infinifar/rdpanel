import { useQuery } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { ArrowLeft, ArrowRight } from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

import { dashboardApi } from "@/api/system";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { markOnboardingSeen, ONBOARDING_EVENT, onboardingSeen, onboardingSteps } from "@/lib/onboarding";
import { displayName, useMe } from "@/lib/session";
import { cn } from "@/lib/utils";

/**
 * The short tour shown once per user and browser after sign-in (when the
 * panel setting allows it), and again whenever startOnboarding() is called.
 */
export function Onboarding() {
  const { t } = useTranslation();
  const me = useMe();
  const navigate = useNavigate();
  const branding = useQuery({ queryKey: ["branding"], queryFn: () => dashboardApi.branding(), staleTime: 5 * 60_000 });
  const [open, setOpen] = useState(false);
  const nextRef = useRef<HTMLButtonElement>(null);
  const [i, setI] = useState(0);
  const admin = me.user.role === "admin";
  const steps = onboardingSteps(admin);
  const step = steps[Math.min(i, steps.length - 1)] ?? steps[0]!;
  const last = i >= steps.length - 1;

  useEffect(() => {
    if (branding.data?.onboarding_enabled && !onboardingSeen(me.user.id)) {
      setI(0);
      setOpen(true);
    }
  }, [branding.data?.onboarding_enabled, me.user.id]);

  useEffect(() => {
    const on = () => {
      setI(0);
      setOpen(true);
    };
    window.addEventListener(ONBOARDING_EVENT, on);
    return () => window.removeEventListener(ONBOARDING_EVENT, on);
  }, []);

  const close = useCallback(() => {
    markOnboardingSeen(me.user.id);
    setOpen(false);
  }, [me.user.id]);

  const Icon = step.icon;
  const title = branding.data?.title || t("app.title");
  return (
    <Dialog open={open} onOpenChange={(o) => (o ? setOpen(true) : close())}>
      <DialogContent
        className="max-w-md gap-0 overflow-hidden p-0"
        closeLabel={t("common.close")}
        onOpenAutoFocus={(e) => {
          e.preventDefault();
          nextRef.current?.focus();
        }}
      >
        <div className="relative flex h-28 items-center justify-center bg-gradient-to-br from-primary/25 via-primary/10 to-transparent">
          <div className="flex h-14 w-14 items-center justify-center rounded-2xl bg-background shadow-md ring-1 ring-border">
            <Icon className="h-7 w-7 text-primary" />
          </div>
        </div>
        <div className="space-y-2 px-6 pb-2 pt-5">
          <div className="text-xs font-medium text-muted-foreground">{t("onboarding.progress", { n: i + 1, total: steps.length })}</div>
          <DialogTitle className="text-lg">{t(`onboarding.steps.${step.id}.title`, { title, name: displayName(me) })}</DialogTitle>
          <DialogDescription className="min-h-[4.5rem] text-sm leading-relaxed">{t(`onboarding.steps.${step.id}.body`, { title })}</DialogDescription>
          {step.path && (
            <Button
              type="button"
              variant="link"
              className="h-auto p-0 text-sm"
              onClick={() => {
                close();
                void navigate({ to: step.path });
              }}
            >
              {t(`onboarding.steps.${step.id}.open`)}
              <ArrowRight />
            </Button>
          )}
        </div>
        <div className="flex items-center gap-2 border-t px-6 py-4">
          <div className="flex gap-1.5" aria-hidden>
            {steps.map((s, n) => (
              <span key={s.id} className={cn("h-1.5 rounded-full transition-all", n === i ? "w-5 bg-primary" : "w-1.5 bg-muted-foreground/30")} />
            ))}
          </div>
          <div className="ml-auto flex gap-2">
            {i === 0 ? (
              <Button type="button" variant="ghost" size="sm" onClick={close}>
                {t("onboarding.skip")}
              </Button>
            ) : (
              <Button type="button" variant="ghost" size="sm" onClick={() => setI(i - 1)}>
                <ArrowLeft />
                {t("onboarding.back")}
              </Button>
            )}
            <Button ref={nextRef} type="button" size="sm" onClick={() => (last ? close() : setI(i + 1))}>
              {last ? t("onboarding.done") : t("onboarding.next")}
              {!last && <ArrowRight />}
            </Button>
          </div>
        </div>
      </DialogContent>
    </Dialog>
  );
}
