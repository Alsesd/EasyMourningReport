import { describe, it, expect, beforeEach, afterEach, vi } from "vitest";
import { api, ApiError } from "@/platform/api/client";
import { dropPushSubscription, pushDelivers, syncPushSubscription } from "./push";

const KEY = "BP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A8";

function fakeBrowser(existing: unknown = null) {
  const sub = { endpoint: "https://fcm.googleapis.com/fcm/send/abc", toJSON: () => ({ endpoint: "https://fcm.googleapis.com/fcm/send/abc", keys: { p256dh: "k", auth: "a" } }), unsubscribe: vi.fn(() => Promise.resolve(true)) };
  const pushManager = { getSubscription: vi.fn(() => Promise.resolve(existing ?? null)), subscribe: vi.fn(() => Promise.resolve(sub)) };
  vi.stubGlobal("PushManager", function PushManager() {});
  Object.defineProperty(navigator, "serviceWorker", { configurable: true, value: { ready: Promise.resolve({ pushManager }) } });
  vi.stubGlobal("Notification", { permission: "granted" });
  return { sub, pushManager };
}

describe("push registration", () => {
  beforeEach(() => vi.restoreAllMocks());
  afterEach(() => {
    vi.unstubAllGlobals();
    Reflect.deleteProperty(navigator, "serviceWorker");
  });

  it("subscribes with the server key and sends the subscription", async () => {
    const { pushManager } = fakeBrowser();
    vi.spyOn(api, "get").mockResolvedValue({ public_key: KEY });
    const post = vi.spyOn(api, "post").mockResolvedValue({ message: "ok" });
    await syncPushSubscription();
    expect(pushManager.subscribe).toHaveBeenCalledWith(expect.objectContaining({ userVisibleOnly: true }));
    expect(post).toHaveBeenCalledWith("/api/v1/push/subscriptions", expect.objectContaining({ endpoint: "https://fcm.googleapis.com/fcm/send/abc" }));
  });

  it("does nothing without permission or when the server has no push key", async () => {
    const { pushManager } = fakeBrowser();
    vi.stubGlobal("Notification", { permission: "default" });
    const get = vi.spyOn(api, "get").mockResolvedValue({ public_key: KEY });
    await syncPushSubscription();
    expect(get).not.toHaveBeenCalled();
    vi.stubGlobal("Notification", { permission: "granted" });
    get.mockResolvedValue({ public_key: "" });
    await syncPushSubscription();
    expect(pushManager.subscribe).not.toHaveBeenCalled();
  });

  it("deletes the subscription on the server before dropping it in the browser", async () => {
    const { sub } = fakeBrowser();
    const order: string[] = [];
    const existing = { ...sub, unsubscribe: vi.fn(() => { order.push("unsubscribe"); return Promise.resolve(true); }) };
    fakeBrowser(existing);
    vi.spyOn(api, "delete").mockImplementation(() => { order.push("delete"); return Promise.resolve({ message: "ok" }); });
    await dropPushSubscription();
    expect(order).toEqual(["delete", "unsubscribe"]);
  });

  const keyOf = (text: string) => Uint8Array.from(atob(text.replace(/-/g, "+").replace(/_/g, "/")), (c) => c.charCodeAt(0)).buffer;

  it("replaces a subscription made with another server key", async () => {
    const { sub } = fakeBrowser();
    const old = { ...sub, endpoint: "https://fcm.googleapis.com/fcm/send/old", options: { applicationServerKey: new Uint8Array(65).buffer }, unsubscribe: vi.fn(() => Promise.resolve(true)) };
    const { pushManager } = fakeBrowser(old);
    vi.spyOn(api, "get").mockResolvedValue({ public_key: KEY });
    const post = vi.spyOn(api, "post").mockResolvedValue({ message: "ok" });
    const del = vi.spyOn(api, "delete").mockResolvedValue({ message: "ok" });
    await syncPushSubscription();
    expect(old.unsubscribe).toHaveBeenCalled();
    expect(del.mock.calls[0][0]).toContain("old");
    expect(pushManager.subscribe).toHaveBeenCalledTimes(1);
    expect(post).toHaveBeenCalledWith("/api/v1/push/subscriptions", expect.objectContaining({ endpoint: sub.endpoint }));
  });

  it("keeps a good subscription when the server cannot be reached", async () => {
    const { sub } = fakeBrowser();
    const good = { ...sub, options: { applicationServerKey: keyOf(KEY) }, unsubscribe: vi.fn() };
    const { pushManager } = fakeBrowser(good);
    vi.spyOn(api, "get").mockResolvedValue({ public_key: KEY });
    vi.spyOn(api, "post").mockRejectedValue(new ApiError("offline", 0));
    await expect(syncPushSubscription()).rejects.toThrow("offline");
    expect(good.unsubscribe).not.toHaveBeenCalled();
    expect(pushManager.subscribe).not.toHaveBeenCalled();
    expect(await pushDelivers()).toBe(true);
  });
});
