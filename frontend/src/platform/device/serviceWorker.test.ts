/** Runs the real sw.js in a pretend service worker scope and fires its events. */
import { readFileSync } from "node:fs";
import path from "node:path";
import { describe, it, expect, vi } from "vitest";

const source = readFileSync(path.resolve(process.cwd(), "../internal/assets/static/sw.js"), "utf8");
const ORIGIN = "https://zvit.example";
const ENTRY = "/static/app/assets/index-A.js";

type Handler = (event: Record<string, unknown>) => void;
const keyOf = (r: unknown) => new URL(typeof r === "string" ? r : (r as { url: string }).url, ORIGIN).href;

class FakePort {
  other!: FakePort;
  onmessage: ((e: { data: unknown }) => void) | null = null;
  postMessage(data: unknown) {
    queueMicrotask(() => this.other.onmessage?.({ data }));
  }
}
class FakeChannel {
  port1 = new FakePort();
  port2 = new FakePort();
  constructor() {
    this.port1.other = this.port2;
    this.port2.other = this.port1;
  }
}

function start({ build = { id: "b1", files: [ENTRY] }, windows = [] as unknown[] } = {}) {
  const handlers: Record<string, Handler> = {};
  const stores = new Map<string, Map<string, unknown>>();
  const online = { on: true };
  const fetched: string[] = [];
  const fetchFake = vi.fn((request: unknown, init?: { method?: string }) => {
    fetched.push(`${init?.method ?? "GET"} ${keyOf(request).replace(ORIGIN, "")}`);
    if (!online.on) return Promise.reject(new TypeError("offline"));
    const body = { ok: true, from: "network", clone: () => ({ ok: true, from: "cache" }) };
    return Promise.resolve(body);
  });
  const open = (name: string) => {
    if (!stores.has(name)) stores.set(name, new Map());
    const store = stores.get(name)!;
    return Promise.resolve({
      keys: () => Promise.resolve([...store.keys()].map(url => ({ url }))),
      delete: (r: unknown) => Promise.resolve(store.delete(keyOf(r))),
      addAll: (urls: string[]) => Promise.resolve(urls.forEach((u) => store.set(keyOf(u), { from: "cache", url: u }))),
      put: (r: unknown, v: unknown) => Promise.resolve(void store.set(keyOf(r), v)),
    });
  };
  const caches = {
    open,
    keys: () => Promise.resolve([...stores.keys()]),
    delete: (name: string) => Promise.resolve(stores.delete(name)),
    match: (r: unknown) => Promise.resolve([...stores.values()].map((s) => s.get(keyOf(r))).find(Boolean)),
  };
  const scope = {
    LEGKYI_BUILD: build,
    location: new URL(ORIGIN),
    addEventListener: (type: string, h: Handler) => void (handlers[type] = h),
    skipWaiting: vi.fn(() => Promise.resolve()),
    registration: { showNotification: vi.fn(() => Promise.resolve()) },
    clients: { claim: vi.fn(() => Promise.resolve()), matchAll: vi.fn(() => Promise.resolve(windows)), openWindow: vi.fn(() => Promise.resolve(null)) },
  };
  new Function("self", "caches", "fetch", "MessageChannel", source)(scope, caches, fetchFake, FakeChannel);
  const fire = async (type: string, event: Record<string, unknown> = {}) => {
    const pending: Promise<unknown>[] = [];
    let response: Promise<unknown> | undefined;
    handlers[type]({ waitUntil: (p: Promise<unknown>) => pending.push(p), respondWith: (p: Promise<unknown>) => (response = p), ...event });
    const answer = (await response) as { from?: string; url?: string } | undefined;
    for (let i = 0; i < pending.length; i++) await pending[i];
    return { answer, handled: response !== undefined };
  };
  const get = (url: string, over = {}) => fire("fetch", { request: { method: "GET", mode: "no-cors", url: keyOf(url), ...over } });
  const click = (data: unknown) => fire("notificationclick", { notification: { close: vi.fn(), data } });
  return { scope, stores, online, fetched, fire, get, click, caches };
}

/** An open window; `answers` says whether the app in it is running. */
function page(answers = true) {
  const w = {
    visibilityState: "visible",
    opened: [] as unknown[],
    focus: vi.fn((): Promise<unknown> => Promise.resolve(w)),
    navigate: vi.fn(() => Promise.resolve()),
    postMessage: vi.fn((data: { type: string; link?: string }, ports?: FakePort[]) => {
      if (data.type !== "legkyi:open") return;
      w.opened.push(data.link);
      if (answers) ports?.[0].postMessage("ok");
    }),
  };
  return w;
}

describe("sw.js", () => {
  it("keeps the entry files and drops older caches, but waits to take over", async () => {
    const sw = start();
    await sw.caches.open("legkyi-zvit-v26");
    const previous = await sw.caches.open("legkyi-zvit-v27");
    await previous.addAll(["/static/app/assets/old.js", "/offline"]);
    await sw.fire("install");
    expect(sw.scope.skipWaiting).not.toHaveBeenCalled();
    await sw.fire("activate");
    expect([...sw.stores.keys()]).toEqual(["legkyi-zvit-v27", "legkyi-zvit-v28-b1"]);
    expect(await previous.keys()).toEqual([{ url: ORIGIN + "/static/app/assets/old.js" }]);
    expect((await sw.get(ENTRY)).answer?.from).toBe("cache");
    expect(sw.fetched).toEqual([]); // a hashed file is never asked for again
    await sw.fire("message", { data: { type: "legkyi:activate" }, ports: [] });
    expect(sw.scope.skipWaiting).toHaveBeenCalledTimes(1);
  });

  it("asks once for a hashed file it does not have yet", async () => {
    const sw = start();
    await sw.get("/static/app/assets/page-B.js");
    expect((await sw.get("/static/app/assets/page-B.js")).answer?.from).toBe("cache");
    expect(sw.fetched).toEqual(["GET /static/app/assets/page-B.js"]);
  });

  it("never touches the API and shows the offline page without a connection", async () => {
    const sw = start();
    await sw.fire("install");
    expect((await sw.get("/api/v1/session")).handled).toBe(false);
    expect((await sw.get("/api/v1/backups/1", { mode: "navigate" })).handled).toBe(false);
    sw.online.on = false;
    expect((await sw.get("/admin/transport", { mode: "navigate" })).answer?.url).toBe("/offline");
    expect((await sw.get("/static/icon-192.png?v=7.1")).answer?.from).toBe("cache");
    expect([...sw.stores.values()].flatMap((s) => [...s.keys()]).some((k) => k.includes("/api/"))).toBe(false);
  });

  it("asks the open page to go to the address and marks the message read", async () => {
    const w = page();
    const sw = start({ windows: [w] });
    await sw.click({ link: "/admin/transport?tab=orders&order=7", id: 12 });
    expect(w.focus).toHaveBeenCalled();
    expect(w.opened).toEqual(["/admin/transport?tab=orders&order=7"]);
    expect(w.navigate).not.toHaveBeenCalled();
    expect(sw.scope.clients.openWindow).not.toHaveBeenCalled();
    expect(sw.fetched).toEqual(["POST /api/v1/notifications/12/read"]);
    expect(w.postMessage).toHaveBeenCalledWith({ type: "legkyi:notifications" });
  });

  it("opens a window when there is none, or when the open one cannot be focused", async () => {
    const none = start();
    await none.click({ link: "/admin/transport", id: 1 });
    expect(none.scope.clients.openWindow).toHaveBeenCalledWith("/admin/transport");
    const w = page();
    w.focus.mockRejectedValue(new Error("not allowed"));
    const sw = start({ windows: [w] });
    await sw.click({ link: "/admin/transport", id: 1 });
    expect(sw.scope.clients.openWindow).toHaveBeenCalledWith("/admin/transport");
  });

  it("falls back when the window does not answer (the offline page)", async () => {
    vi.useFakeTimers();
    try {
      const w = page(false);
      const sw = start({ windows: [w] });
      sw.scope.clients.openWindow.mockRejectedValue(new Error("InvalidAccessError"));
      const done = sw.click({ link: "/admin/transport", id: 0 });
      await vi.advanceTimersByTimeAsync(3500);
      await done;
      expect(w.navigate).toHaveBeenCalledWith("/admin/transport");
    } finally {
      vi.useRealTimers();
    }
  });

  it("accepts only pages of this app", async () => {
    for (const link of ["https://evil.example/x", "//evil.example/x", "/.//evil.example", "javascript:alert(1)", "/api/v1/session", null]) {
      const sw = start();
      await sw.click({ link, id: 1 });
      expect(sw.scope.clients.openWindow).toHaveBeenCalledWith("/");
    }
  });

  it("shows a push and tells the open pages", async () => {
    const w = page();
    const sw = start({ windows: [w] });
    await sw.fire("push", { data: { json: () => ({ id: 3, title: "Т", body: "Б", link: "/x" }) } });
    expect(sw.scope.registration.showNotification).toHaveBeenCalledWith("Т", expect.objectContaining({ tag: "legkyi-3", data: { link: "/x", id: 3 } }));
    expect(w.postMessage).toHaveBeenCalledWith({ type: "legkyi:notifications" });
    await sw.fire("push", { data: { json: () => null } });
    expect(sw.scope.registration.showNotification).toHaveBeenLastCalledWith("Легкий звіт", expect.anything());
  });
});
