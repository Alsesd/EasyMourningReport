/**
 * A page's code is loaded when the page is first opened. After the program was updated on the server, an open tab
 * asks for files that no longer exist; starting again fetches the new version. Without a connection a restart would
 * only lead to the "offline" page, so the app stays and says what happened.
 */

import { personIsBusy } from "./interruption";
import React from "react";
import { ukPlatform as uk } from "@/platform/i18n";
import { Button } from "@/ui/Button";

const KEY = "legkyi.pageReload";
const AGAIN_MS = 60 * 1000;

let checking = false;
const failures = new WeakSet<object>();

/** Reloads once if the server answers; a second failure within a minute is not a matter of an old version. */
export async function restartOnce(reload: () => void = () => window.location.reload()): Promise<boolean> {
  if (checking || !navigator.onLine || personIsBusy()) return false;
  checking = true;
  try {
    if (Date.now() - Number(window.sessionStorage.getItem(KEY)) < AGAIN_MS) return false;
    const answer = await fetch("/healthz", { cache: "no-store" });
    if (!answer.ok || personIsBusy() || !navigator.onLine) return false;
    window.sessionStorage.setItem(KEY, String(Date.now()));
  } catch {
    return false; // no answer, or no storage to remember the restart in: the button is left to the person
  } finally {
    checking = false;
  }
  reload();
  return true;
}

export function watchPageLoads(): void {
  window.addEventListener("vite:preloadError", (e) => {
    const { payload } = e as Event & { payload?: unknown };
    if (typeof payload === "object" && payload !== null) failures.add(payload);
    void restartOnce();
  });
}

export class PageLoadGuard extends React.Component<{ children: React.ReactNode }, { error: unknown }> {
  state: { error: unknown } = { error: null };

  static getDerivedStateFromError(error: unknown) {
    return { error };
  }

  private onOnline = () => {
    if (this.state.error) void restartOnce();
  };

  componentDidMount() {
    window.addEventListener("online", this.onOnline);
  }

  componentWillUnmount() {
    window.removeEventListener("online", this.onOnline);
  }

  render() {
    const { error } = this.state;
    if (!error) return this.props.children;
    if (typeof error !== "object" || !failures.has(error)) throw error; // not ours: a defect must stay visible
    return (
      <div className="flex min-h-screen items-center justify-center bg-page px-6 text-text-main">
        <div role="alert" className="max-w-sm space-y-3 text-center">
          <p className="text-lg font-semibold">{uk.device.pageNotLoaded}</p>
          <p className="text-sm text-text-muted">{uk.device.pageNotLoadedText}</p>
          <Button type="button" variant="outline" className="min-h-touch" onClick={() => window.location.reload()}>
            {uk.common.retry}
          </Button>
        </div>
      </div>
    );
  }
}
