/**
 * The page's side of the service worker (internal/assets/static/sw.js):
 * - a tapped notification: the worker sends the address, the page opens it itself, so nothing typed is lost;
 * - a new version: the server stamps sw.js with the files of the current interface. A new worker waits; the page
 *   compares its files with its own and, when they differ, offers to update.
 */

import { useSyncExternalStore } from "react";

interface WorkerState {
  /** An address a tapped notification asks for, not opened yet. */
  target: string | null;
  /** The page runs an older interface than the server has. */
  outdated: boolean;
  /** Grows with every report that the list of notifications changed. */
  changes: number;
}

let state: WorkerState = { target: null, outdated: false, changes: 0 };
let waiting: ServiceWorker | null = null;
let updating = false;
const listeners = new Set<() => void>();
const set = (next: Partial<WorkerState>) => {
  state = { ...state, ...next };
  listeners.forEach((l) => l());
};
const subscribe = (l: () => void) => {
  listeners.add(l);
  return () => void listeners.delete(l);
};

export const useWorkerState = (): WorkerState => useSyncExternalStore(subscribe, () => state);
export const clearTarget = () => set({ target: null });

/** Only a page of this app, the same rule as in sw.js. */
export function pagePath(link: unknown): string | null {
  if (typeof link !== "string" || !link.startsWith("/")) return null;
  try {
    const url = new URL(link, window.location.origin);
    if (url.origin !== window.location.origin || url.pathname.startsWith("//") || url.pathname.startsWith("/api/")) return null;
    return url.pathname + url.search + url.hash;
  } catch {
    return null;
  }
}

/** Listens from the very start: a message sent while the page is still loading waits here for the router. */
export function listenToWorker(): void {
  if (!("serviceWorker" in navigator)) return;
  navigator.serviceWorker.addEventListener("message", (e: MessageEvent) => {
    const data = e.data as { type?: string; link?: unknown } | null;
    if (data?.type === "legkyi:open") {
      e.ports[0]?.postMessage("ok");
      const target = pagePath(data.link);
      if (target) set({ target });
    }
    if (data?.type === "legkyi:notifications") set({ changes: state.changes + 1 });
  });
}

const HASHED = "/static/app/assets/";

/** The entry files this page was started with. Read before the first render: later pages add their own links. */
export function entryFiles(): string[] {
  return [...document.querySelectorAll("script[src], link[href]")]
    .map((el) => el.getAttribute("src") ?? el.getAttribute("href") ?? "")
    .filter((path) => path.startsWith(HASHED));
}

const ANSWER_MS = 3000;

function filesOf(worker: ServiceWorker): Promise<string[] | null> {
  return new Promise((resolve) => {
    const channel = new MessageChannel();
    const timer = window.setTimeout(() => resolve(null), ANSWER_MS);
    channel.port1.onmessage = (e: MessageEvent) => {
      window.clearTimeout(timer);
      const files = (e.data as { files?: unknown } | null)?.files;
      resolve(Array.isArray(files) ? (files as string[]) : null);
    };
    worker.postMessage({ type: "legkyi:build" }, [channel.port2]);
  });
}

const sameFiles = (a: string[], b: string[]) => [...a].sort().join() === [...b].sort().join();

const UPDATE_CHECK_MS = 15 * 60 * 1000;

/** Registers the worker and watches for a new version. `own` are the page's entry files. */
export async function startWorker(own: string[]): Promise<void> {
  const container = navigator.serviceWorker;
  const consider = async (worker: ServiceWorker | null) => {
    if (!worker) return;
    const files = await filesOf(worker);
    if (files && sameFiles(files, own)) {
      // This page came from the network and already is the new version: only the worker is behind.
      worker.postMessage({ type: "legkyi:activate" });
      return;
    }
    waiting = worker;
    set({ outdated: true });
  };
  // Another tab agreed to update: this one still runs the old interface.
  container.addEventListener("controllerchange", () => {
    if (updating || !container.controller) return;
    void filesOf(container.controller).then((files) => {
      if (files && !sameFiles(files, own)) {
        waiting = null;
        set({ outdated: true });
      }
    });
  });
  const reg = await container.register("/sw.js");
  reg.addEventListener("updatefound", () => {
    const worker = reg.installing;
    worker?.addEventListener("statechange", () => {
      if (worker.state === "installed" && container.controller) void consider(worker);
    });
  });
  if (container.controller) void consider(reg.waiting);
  let checked = Date.now();
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState !== "visible" || Date.now() - checked < UPDATE_CHECK_MS) return;
    checked = Date.now();
    reg.update().catch(() => undefined); // offline: next time
  });
}

/** «Оновити»: the waiting worker takes over, then the page starts again with the new files. */
export function applyUpdate(reload: () => void = () => window.location.reload()): void {
  if (!waiting) {
    reload();
    return;
  }
  updating = true;
  let done = false;
  const once = () => {
    if (done) return;
    done = true;
    updating = false;
    reload();
  };
  navigator.serviceWorker.addEventListener("controllerchange", once, { once: true });
  window.setTimeout(once, ANSWER_MS); // the worker did not take over: the page alone is still worth updating
  waiting.postMessage({ type: "legkyi:activate" });
  waiting = null;
}
