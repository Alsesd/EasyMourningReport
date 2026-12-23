/**
 * The browser's answer about notifications, shared by everything that shows or uses it (the bell, the device setup,
 * the push registration). It can also change outside the page, in the phone's or the browser's settings, so it is read
 * again when the page comes back into view and when the browser reports a change.
 */

import { useSyncExternalStore } from "react";
import { notificationPermission } from "@/platform/device/notify";

type Permission = ReturnType<typeof notificationPermission>;

let current: Permission = notificationPermission();
const listeners = new Set<() => void>();
let detach: (() => void) | null = null;

function set(next: Permission) {
  if (next === current) return;
  current = next;
  listeners.forEach((l) => l());
}
const refresh = () => set(notificationPermission());

function attach(): () => void {
  document.addEventListener("visibilitychange", refresh);
  window.addEventListener("focus", refresh);
  let status: PermissionStatus | null = null;
  let stopped = false;
  void (async () => {
    try {
      const s = await navigator.permissions.query({ name: "notifications" });
      if (stopped) return;
      status = s;
      s.addEventListener("change", refresh);
    } catch {
      /* not offered here: coming back to the page is enough */
    }
  })();
  return () => {
    stopped = true;
    document.removeEventListener("visibilitychange", refresh);
    window.removeEventListener("focus", refresh);
    status?.removeEventListener("change", refresh);
  };
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  if (!detach) {
    current = notificationPermission();
    detach = attach();
  }
  return () => {
    listeners.delete(listener);
    if (listeners.size === 0) {
      detach?.();
      detach = null;
    }
  };
}

// Without listeners nothing keeps `current` fresh, so the browser is asked directly.
const snapshot = () => (detach ? current : notificationPermission());

export const useNotificationPermission = (): Permission => useSyncExternalStore(subscribe, snapshot, () => "unsupported");

/** Must be called straight from a click: browsers (iPhone above all) ignore a request that is not. */
export async function askNotificationPermission(): Promise<void> {
  try {
    set(await Notification.requestPermission());
  } catch {
    refresh();
  }
}
