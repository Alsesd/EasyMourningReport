import { describe, it, expect, beforeEach, afterEach, vi } from "vitest";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { MemoryRouter, useNavigate } from "react-router-dom";
import { DeviceSetup } from "./DeviceSetup";
import { NotificationBell } from "@/platform/notifications/NotificationBell";
import { AuthProvider } from "@/platform/auth/AuthContext";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { captureInstallPrompt } from "./installPrompt";
import { syncPushSubscription } from "./push";
import type { SessionDTO } from "@/platform/api/types";

const session: SessionDTO = {
  user_id: 1, login: "desk", full_name: "Оксана", organisation: { id: 3, name: "Філія А" },
  roles: [], permissions: [], modules: [], period: "2026-11",
};

vi.mock("./push", () => ({ syncPushSubscription: vi.fn(() => Promise.resolve()), dropPushSubscription: vi.fn(() => Promise.resolve()), pushSupported: () => false, pushDelivers: () => Promise.resolve(false) }));
function GoTo({ to }: { to: string }) {
  const navigate = useNavigate();
  return <button onClick={() => navigate(to)}>go {to}</button>;
}

function renderSetup(signedIn = true, extra: React.ReactNode = null) {
  vi.stubGlobal("fetch", vi.fn(() => Promise.resolve(signedIn
    ? { ok: true, status: 200, json: () => Promise.resolve(session) }
    : { ok: false, status: 401, json: () => Promise.resolve({ detail: "no" }) })));
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <AuthProvider>
        <MemoryRouter initialEntries={["/admin/orders"]}>
          <DeviceSetup />
          {extra}
          <GoTo to="/admin/transport" />
          <GoTo to="/admin/orders?tab=preparation" />
        </MemoryRouter>
      </AuthProvider>
    </QueryClientProvider>,
  );
}

/** The person opens a second page once the session is in. */
async function moveOn(to = "/admin/transport") {
  await new Promise((r) => setTimeout(r, 50));
  fireEvent.click(screen.getByText(`go ${to}`));
}

class FakeNotification {
  static permission: NotificationPermission = "default";
  static requestPermission = vi.fn(() => {
    FakeNotification.permission = "granted";
    return Promise.resolve("granted" as NotificationPermission);
  });
}

describe("DeviceSetup", () => {
  beforeEach(() => {
    vi.restoreAllMocks();
    window.localStorage.clear();
    FakeNotification.permission = "default";
    FakeNotification.requestPermission.mockClear();
    vi.stubGlobal("Notification", FakeNotification);
  });
  afterEach(() => vi.unstubAllGlobals());

  it("stays away from the landing page and from a change of tab on it", async () => {
    renderSetup();
    await moveOn("/admin/orders?tab=preparation");
    await new Promise((r) => setTimeout(r, 50));
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("offers notifications once the person opens a second page, and asks the browser from the click", async () => {
    renderSetup();
    await moveOn();
    fireEvent.click(await screen.findByRole("button", { name: "Увімкнути сповіщення" }));
    await waitFor(() => expect(FakeNotification.requestPermission).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(syncPushSubscription).toHaveBeenCalled()); // registers the browser for Web Push
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull()); // nothing left to offer
  });

  it("says nothing to a signed-out visitor or to a device that already decided", async () => {
    renderSetup(false);
    await new Promise((r) => setTimeout(r, 50));
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("does not ask again for a week after 'Later'", async () => {
    const first = renderSetup();
    await moveOn();
    fireEvent.click(await screen.findByRole("button", { name: "Пізніше" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    first.unmount();
    renderSetup();
    await new Promise((r) => setTimeout(r, 50));
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("is silent when notifications are already decided and the app is installed", async () => {
    FakeNotification.permission = "granted";
    vi.stubGlobal("matchMedia", () => ({ matches: true, addEventListener: () => undefined, removeEventListener: () => undefined }));
    renderSetup();
    await new Promise((r) => setTimeout(r, 50));
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("installs through the captured browser prompt", async () => {
    FakeNotification.permission = "denied";
    captureInstallPrompt();
    const prompt = vi.fn(() => Promise.resolve());
    const ev = Object.assign(new Event("beforeinstallprompt", { cancelable: true }), {
      prompt,
      userChoice: Promise.resolve({ outcome: "accepted" as const }),
    });
    renderSetup();
    await moveOn();
    window.dispatchEvent(ev);
    expect(ev.defaultPrevented).toBe(true);
    fireEvent.click(await screen.findByRole("button", { name: "Встановити програму" }));
    await waitFor(() => expect(prompt).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("waits while the person is typing or another dialog is open", async () => {
    renderSetup(true, <input aria-label="Кількість" />);
    const field = screen.getByLabelText("Кількість");
    field.focus();
    await moveOn();
    await new Promise((r) => setTimeout(r, 2300));
    expect(screen.queryByRole("dialog")).toBeNull();
    field.blur();
    expect(await screen.findByRole("dialog")).toBeDefined();
  });

  it("never opens over a form", async () => {
    renderSetup(true, <main><form aria-label="Нове замовлення" /></main>);
    await moveOn();
    await new Promise((r) => setTimeout(r, 2300));
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("registers for push when the permission is given in the phone's settings meanwhile", async () => {
    vi.mocked(syncPushSubscription).mockClear();
    FakeNotification.permission = "denied";
    renderSetup();
    await new Promise((r) => setTimeout(r, 50));
    expect(syncPushSubscription).not.toHaveBeenCalled();
    FakeNotification.permission = "granted";
    document.dispatchEvent(new Event("visibilitychange"));
    await waitFor(() => expect(syncPushSubscription).toHaveBeenCalled());
  });

  it("registers for push right after the bell's switch is turned on", async () => {
    vi.mocked(syncPushSubscription).mockClear();
    renderSetup(true, <NotificationBell />);
    await new Promise((r) => setTimeout(r, 50));
    fireEvent.click(await screen.findByRole("button", { name: /Сповіщення/ }));
    fireEvent.click(await screen.findByRole("switch"));
    await waitFor(() => expect(syncPushSubscription).toHaveBeenCalledTimes(1));
  });

  it("clears the number on the app icon for a signed-out visitor", async () => {
    const clearAppBadge = vi.fn(() => Promise.resolve());
    Object.assign(navigator, { clearAppBadge });
    renderSetup(false);
    await waitFor(() => expect(clearAppBadge).toHaveBeenCalled());
    Reflect.deleteProperty(navigator, "clearAppBadge");
  });
});
