/** The first-sign-in tour: its steps, a per-user "seen" flag and a way to replay it. */

import { Bot, Contact, Download, type LucideIcon, Server, Shield, Sparkles, Users } from "lucide-react";

export const ONBOARDING_EVENT = "rdpanel:onboarding";
const PREFIX = "rdpanel-onboarding-seen:";

function key(userId: number | string) {
  return PREFIX + String(userId);
}

export function onboardingSeen(userId: number | string, storage: Pick<Storage, "getItem"> = localStorage): boolean {
  try {
    return storage.getItem(key(userId)) === "1";
  } catch {
    return true; // no storage: never nag on every page load
  }
}

export function markOnboardingSeen(userId: number | string, storage: Pick<Storage, "setItem"> = localStorage) {
  try {
    storage.setItem(key(userId), "1");
  } catch {
    /* storage off */
  }
}

/** Opens the tour now, whatever the flag and the panel setting say. */
export function startOnboarding() {
  window.dispatchEvent(new Event(ONBOARDING_EVENT));
}

export interface OnboardingStep {
  id: string;
  icon: LucideIcon;
  /** Page the step talks about; the dialog offers to open it. */
  path?: string;
}

const USER_STEPS: OnboardingStep[] = [
  { id: "welcome", icon: Sparkles },
  { id: "install", icon: Download, path: "/my/install" },
  { id: "devices", icon: Contact, path: "/my/address-books" },
  { id: "tokens", icon: Bot, path: "/my/profile" },
];

const ADMIN_STEPS: OnboardingStep[] = [
  { id: "welcome", icon: Sparkles },
  { id: "install", icon: Download, path: "/my/install" },
  { id: "people", icon: Users, path: "/users" },
  { id: "acl", icon: Shield, path: "/acl" },
  { id: "server", icon: Server, path: "/server" },
  { id: "agents", icon: Bot, path: "/my/profile" },
];

export function onboardingSteps(admin: boolean): OnboardingStep[] {
  return admin ? ADMIN_STEPS : USER_STEPS;
}
