import { describe, it, expect, beforeEach, afterEach, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import { PageLoadGuard, restartOnce, watchPageLoads } from "./PageLoadGuard";

const online = (value: boolean) => vi.spyOn(navigator, "onLine", "get").mockReturnValue(value);

describe("a page whose code did not load", () => {
  beforeEach(() => {
    window.sessionStorage.clear();
    vi.stubGlobal("fetch", vi.fn(() => Promise.resolve({ ok: true })));
  });
  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  it("coalesces simultaneous chunk failures and respects edits made during the probe", async () => {
    online(true);
    const reload = vi.fn();
    const pending = restartOnce(reload);
    const duplicate = restartOnce(reload);
    const guard = (e: Event) => e.preventDefault();
    window.addEventListener("beforeunload", guard);
    try {
      expect(await Promise.all([pending, duplicate])).toEqual([false, false]);
      expect(fetch).toHaveBeenCalledTimes(1);
      expect(reload).not.toHaveBeenCalled();
    } finally {
      window.removeEventListener("beforeunload", guard);
    }
    expect(await restartOnce(reload)).toBe(true);
  });

  it("restarts once, not in a loop", async () => {
    online(true);
    const reload = vi.fn();
    expect(await restartOnce(reload)).toBe(true);
    expect(await restartOnce(reload)).toBe(false);
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it("does not restart without a connection or when the server does not answer", async () => {
    const reload = vi.fn();
    online(false);
    await restartOnce(reload);
    online(true);
    vi.stubGlobal("fetch", vi.fn(() => Promise.reject(new TypeError("no network"))));
    await restartOnce(reload);
    expect(reload).not.toHaveBeenCalled();
  });

  it("says what happened instead of a blank screen, and hides no other defect", () => {
    online(false);
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    watchPageLoads();
    const failure = new TypeError("Failed to fetch dynamically imported module");
    window.dispatchEvent(Object.assign(new Event("vite:preloadError"), { payload: failure }));
    const Broken = ({ error }: { error: Error }) => {
      throw error;
    };
    render(<PageLoadGuard><Broken error={failure} /></PageLoadGuard>);
    expect(screen.getByRole("alert").textContent).toContain("Не вдалося відкрити сторінку");
    expect(() => render(<PageLoadGuard><Broken error={new Error("defect")} /></PageLoadGuard>)).toThrow("defect");
  });
});
