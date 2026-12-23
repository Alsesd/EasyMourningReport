/**
 * On a device that has not decided yet: one dialog that offers the two things the browser only does after a tap,
 * device notifications and installing the app. It waits until the person has started working (a second page, or a few
 * minutes in the app) and is not in the middle of something, never over the landing page. Each button calls the browser directly from its click
 * (no await before the call), and the two are never chained on one click. "Later" asks again after a week.
 */

import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import { useLocation } from "react-router-dom";
import { Bell, Download, Share } from "lucide-react";
import { useAuth } from "@/platform/auth/AuthContext";
import { ukPlatform as uk } from "@/platform/i18n";
import { useDialogSlot } from "@/platform/device/dialogSlot";
import { canPromptInstall, isIosTab, isStandalone, promptInstall, subscribeInstall } from "@/platform/device/installPrompt";
import { showAppBadge } from "@/platform/device/appBadge";
import { AppNotices } from "@/platform/device/AppNotices";
import { useQuietMoment } from "@/platform/device/interruption";
import { askNotificationPermission, useNotificationPermission } from "@/platform/device/permission";
import { syncPushSubscription } from "@/platform/device/push";
import { Button } from "@/ui/Button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/ui/Dialog";

const t = uk.device;
const LATER_KEY = "legkyi.deviceSetupLater";
const WEEK_MS = 7 * 24 * 3600 * 1000;
/** Never over the first screen: the dialog waits for a second page, or for this long in the app. */
const SETTLE_MS = 3 * 60 * 1000;

const laterActive = (): boolean => {
  try {
    const v = Number(window.localStorage.getItem(LATER_KEY));
    return v > 0 && Date.now() - v < WEEK_MS;
  } catch {
    return false;
  }
};
const setLater = () => {
  try {
    window.localStorage.setItem(LATER_KEY, String(Date.now()));
  } catch {
    /* storage blocked: the dialog may come back on the next sign-in */
  }
};

/** True once the person has moved on from where they landed (a second page) or has used the app for a while. */
function useSettledIn(active: boolean): boolean {
  const { pathname } = useLocation();
  const landedOn = useRef<string | null>(null);
  const [settled, setSettled] = useState(false);
  useEffect(() => {
    if (!active) {
      landedOn.current = null;
      setSettled(false);
      return;
    }
    const timer = window.setTimeout(() => setSettled(true), SETTLE_MS);
    return () => window.clearTimeout(timer);
  }, [active]);
  useEffect(() => {
    if (!active || pathname === "/" || pathname === "/login") return; // redirects on the way to the landing page do not count
    if (landedOn.current === null) landedOn.current = pathname;
    else if (pathname !== landedOn.current) setSettled(true);
  }, [active, pathname]);
  return settled;
}

export function DeviceSetup() {
  const { isAuthenticated, isLoading, connectionError } = useAuth();
  const settled = useSettledIn(isAuthenticated);
  const installable = useSyncExternalStore(subscribeInstall, canPromptInstall, () => false);
  const permission = useNotificationPermission();
  const [skipped, setSkipped] = useState(laterActive);
  const [installed, setInstalled] = useState(isStandalone);

  useEffect(() => {
    const done = () => setInstalled(true);
    window.addEventListener("appinstalled", done);
    return () => window.removeEventListener("appinstalled", done);
  }, []);

  const signedOut = !isAuthenticated && !isLoading && !connectionError;
  useEffect(() => {
    if (signedOut) showAppBadge(0);
  }, [signedOut]);

  // With notifications allowed (here, in the bell or in the phone's settings), register this browser for Web Push (on every signed-in load: subscriptions rotate).
  useEffect(() => {
    if (isAuthenticated && permission === "granted") syncPushSubscription().catch(() => undefined);
  }, [isAuthenticated, permission]);

  const needNotifications = permission === "default";
  const needInstall = !installed && (installable || isIosTab());
  const want = isAuthenticated && settled && !skipped && (needNotifications || needInstall);
  const open = useDialogSlot(useQuietMoment(want));

  const install = async () => {
    const outcome = await promptInstall();
    if (outcome === "accepted") setInstalled(true);
  };
  const later = () => {
    setLater();
    setSkipped(true);
  };

  return (
    <>
      <AppNotices />
      <Dialog open={open} onOpenChange={(o) => !o && later()}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t.title}</DialogTitle>
            <DialogDescription>{t.text}</DialogDescription>
          </DialogHeader>
          <div className="space-y-5">
            {needNotifications && (
              <section className="space-y-2">
                <h3 className="text-sm font-semibold text-text-main">{t.notificationsTitle}</h3>
                <p className="text-sm text-text-muted">{t.notificationsText}</p>
                <Button variant="primary" onClick={() => void askNotificationPermission()}>
                  <Bell className="mr-2 h-4 w-4" aria-hidden="true" />
                  {t.enableNotifications}
                </Button>
              </section>
            )}
            {needInstall && (
              <section className="space-y-2">
                <h3 className="text-sm font-semibold text-text-main">{t.installTitle}</h3>
                <p className="text-sm text-text-muted">{installable ? t.installText : t.installIos}</p>
                {installable ? (
                  <Button variant={needNotifications ? "outline" : "primary"} onClick={() => void install()}>
                    <Download className="mr-2 h-4 w-4" aria-hidden="true" />
                    {t.installApp}
                  </Button>
                ) : (
                  <p className="flex items-center gap-2 text-sm font-medium text-text-main">
                    <Share className="h-4 w-4 shrink-0" aria-hidden="true" />
                    {t.installIosSteps}
                  </p>
                )}
              </section>
            )}
          </div>
          <DialogFooter>
            <Button variant="ghost" onClick={later}>
              {t.later}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}
