/** The number on the installed app's icon, where the system offers one. */
export function showAppBadge(unread: number): void {
  try {
    const done = unread > 0 ? navigator.setAppBadge?.(unread) : navigator.clearAppBadge?.();
    done?.catch(() => undefined);
  } catch {
    /* not offered here */
  }
}
