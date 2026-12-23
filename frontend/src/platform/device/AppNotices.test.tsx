import { describe, it, expect, beforeEach, afterEach, vi } from "vitest";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { BrowserRouter, Route, Routes } from "react-router-dom";

/** A page's side of the worker: message listeners, and workers that answer which files they belong to. */
class FakeContainer extends EventTarget {
  controller: unknown = null;
  registration = Object.assign(new EventTarget(), { waiting: null as unknown, installing: null as unknown, update: vi.fn(() => Promise.resolve()) });
  register = vi.fn(() => Promise.resolve(this.registration));
}
const worker = (files: string[]) => ({
  postMessage: vi.fn((data: { type: string }, ports?: MessagePort[]) => {
    if (data.type === "legkyi:build") ports?.[0].postMessage({ files });
  }),
});

let container: FakeContainer;
let mod: typeof import("./worker");

async function mount(page = <p>Початок</p>) {
  const { AppNotices } = await import("./AppNotices");
  render(
    <BrowserRouter>
      <AppNotices />
      <Routes>
        <Route path="/" element={page} />
        <Route path="/admin/transport" element={<p>Транспорт</p>} />
      </Routes>
    </BrowserRouter>,
  );
}
const tapped = (link: unknown) => act(() => void container.dispatchEvent(new MessageEvent("message", { data: { type: "legkyi:open", link } })));

describe("AppNotices", () => {
  beforeEach(async () => {
    vi.resetModules();
    window.history.replaceState(null, "", "/");
    container = new FakeContainer();
    Object.defineProperty(navigator, "serviceWorker", { configurable: true, value: container });
    mod = await import("./worker");
    mod.listenToWorker();
  });
  afterEach(() => void Reflect.deleteProperty(navigator, "serviceWorker"));

  it("opens a tapped notification inside the running page", async () => {
    await mount();
    tapped("/admin/transport?tab=orders&order=7");
    expect(await screen.findByText("Транспорт")).toBeDefined();
    expect(window.location.search).toBe("?tab=orders&order=7");
  });

  it("keeps a tap that came before the page was ready", async () => {
    tapped("/admin/transport");
    await mount();
    expect(await screen.findByText("Транспорт")).toBeDefined();
  });

  it("does not leave a started form by itself", async () => {
    await mount(<form><input aria-label="Померлий" /></form>);
    const field = screen.getByLabelText("Померлий");
    fireEvent.input(field, { target: { value: "Іва" } });
    tapped("/admin/transport");
    const open = await screen.findByRole("button", { name: "Відкрити" });
    expect((screen.getByLabelText("Померлий") as HTMLInputElement).value).toBe("Іва");
    fireEvent.click(open);
    expect(await screen.findByText("Транспорт")).toBeDefined();
  });

  it("does not leave a page that guards unsaved changes", async () => {
    await mount();
    const guard = (e: Event) => e.preventDefault();
    window.addEventListener("beforeunload", guard);
    tapped("/admin/transport");
    expect(await screen.findByRole("button", { name: "Відкрити" })).toBeDefined();
    expect(window.location.pathname).toBe("/");
    window.removeEventListener("beforeunload", guard);
  });

  it("ignores addresses outside the app", async () => {
    await mount();
    for (const link of ["https://evil.example/", "//evil.example/", "/.//evil.example", "/api/v1/session", 5]) tapped(link);
    expect(window.location.pathname).toBe("/");
    expect(mod.pagePath("/admin?x=1#a")).toBe("/admin?x=1#a");
  });

  it("offers a new version and updates only after the tap", async () => {
    container.controller = worker(["/static/app/assets/a.js"]);
    const next = worker(["/static/app/assets/b.js"]);
    container.registration.waiting = next;
    await mount();
    await act(() => mod.startWorker(["/static/app/assets/a.js"]));
    expect(await screen.findByText("Доступна нова версія")).toBeDefined();
    expect(next.postMessage).not.toHaveBeenCalledWith({ type: "legkyi:activate" });
    const reload = vi.fn();
    mod.applyUpdate(reload);
    expect(next.postMessage).toHaveBeenCalledWith({ type: "legkyi:activate" });
    expect(reload).not.toHaveBeenCalled();
    container.dispatchEvent(new Event("controllerchange"));
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it("says nothing when the page already is the new version", async () => {
    container.controller = worker(["/static/app/assets/a.js"]);
    const next = worker(["/static/app/assets/b.js"]);
    container.registration.waiting = next;
    await mount();
    await act(() => mod.startWorker(["/static/app/assets/b.js"]));
    await waitFor(() => expect(next.postMessage).toHaveBeenCalledWith({ type: "legkyi:activate" }));
    expect(screen.queryByText("Доступна нова версія")).toBeNull();
  });
});
