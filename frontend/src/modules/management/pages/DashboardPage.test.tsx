import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, useLocation } from "react-router-dom";
import { afterEach, expect, it, vi } from "vitest";
import { dashboardApi } from "../api";
import DashboardPage from "./DashboardPage";
import { P } from "@/platform/access/api";

const can = vi.hoisted(() => vi.fn((_code: string) => false));
vi.mock("@/platform/auth/AuthContext", () => ({ useAuth: () => ({ can }) }));

function Address() {
  return <output>{useLocation().search}</output>;
}

afterEach(() => vi.restoreAllMocks());

it.each([false, true])("shows the system hint only with system access (%s)", (allowed) => {
  can.mockImplementation((code) => allowed && code === P.systemManage);
  vi.spyOn(dashboardApi, "get").mockResolvedValue({ period: "2026-11", blocks: [] });
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter>
        <DashboardPage />
      </MemoryRouter>
    </QueryClientProvider>,
  );
  expect(Boolean(screen.queryByText(/Технічний стан програми/))).toBe(allowed);
  can.mockReturnValue(false);
});

it("retries the linked month and preserves other URL parameters when changing month", async () => {
  const get = vi.spyOn(dashboardApi, "get").mockRejectedValueOnce(new Error("Недоступно")).mockResolvedValue({ period: "2026-11", blocks: [] });
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={["/admin/dashboard?period=2026-11&view=all"]}>
        <DashboardPage />
        <Address />
      </MemoryRouter>
    </QueryClientProvider>,
  );
  fireEvent.click(await screen.findByRole("button", { name: "Спробувати знову" }));
  await screen.findByText("Показників для вашої ролі немає.");
  expect(get).toHaveBeenLastCalledWith("2026-11");
  fireEvent.click(screen.getByRole("button", { name: "Наступний місяць" }));
  await waitFor(() => expect(get).toHaveBeenLastCalledWith("2026-12"));
  expect(screen.getByText("?period=2026-12&view=all")).toBeDefined();
});
