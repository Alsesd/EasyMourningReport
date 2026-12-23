import { describe, it, expect, beforeEach, vi } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import AdminLogsPage from "./AuditLogSection";
import type { AuditLogDTO } from "@/platform/api/types";

const mockActions = ["auth.login", "report.submit", "product.update"];

const mockLogs: AuditLogDTO[] = [
  {
    id: 1,
    ts: "2026-10-24T18:00:00Z",
    login: "admin",
    role: "admin",
    action: "auth.login",
    detail: "Успішний вхід",
    ip: "127.0.0.1",
  },
  {
    id: 2,
    ts: "2026-10-24T18:05:00Z",
    login: "store1",
    role: "store",
    action: "report.submit",
    detail: "Звіт за 2026-10 подано",
    ip: "192.168.1.10",
  },
];

describe("AdminLogsPage", () => {
  let queryClient: QueryClient;

  beforeEach(() => {
    queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    queryClient.setQueryData(["adminLogActions"], mockActions);

    globalThis.fetch = vi.fn().mockImplementation((url: string) => {
      if (url.includes("/api/v1/admin/log-actions")) {
        return Promise.resolve({
          ok: true,
          status: 200,
          json: () => Promise.resolve(mockActions),
        });
      }
      if (url.includes("/api/v1/admin/logs")) {
        return Promise.resolve({
          ok: true,
          status: 200,
          json: () => Promise.resolve(mockLogs),
        });
      }
      return Promise.reject(new Error("Unknown route"));
    });
  });

  function renderPage(initialEntries = ["/admin/logs"]) {
    return render(
      <QueryClientProvider client={queryClient}>
        <MemoryRouter initialEntries={initialEntries}>
          <AdminLogsPage />
        </MemoryRouter>
      </QueryClientProvider>
    );
  }

  it("renders log title, action options, and log table rows", async () => {
    renderPage();
    expect(await screen.findByPlaceholderText("Фільтр за логіном…")).toBeDefined();
    expect(screen.getByText("Усі дії")).toBeDefined();
    expect((await screen.findAllByText("auth.login")).length).toBeGreaterThanOrEqual(1);
    expect((await screen.findAllByText("report.submit")).length).toBeGreaterThanOrEqual(1);
    expect(await screen.findByText("Успішний вхід")).toBeDefined();
    expect(screen.getByText("Звіт за 2026-10 подано")).toBeDefined();
  });

  it("asks for one period and goes on past the first page", async () => {
    const page = Array.from({ length: 200 }, (_, i) => ({ ...mockLogs[0], id: 1000 - i }));
    const urls: string[] = [];
    vi.mocked(globalThis.fetch).mockImplementation((url) => {
      urls.push(String(url));
      const body = String(url).includes("log-actions") ? mockActions : String(url).includes("before=801") ? mockLogs : page;
      return Promise.resolve({ ok: true, status: 200, json: () => Promise.resolve(body) } as Response);
    });
    renderPage(["/admin/logs?login=admin"]);
    expect(await screen.findByText("Показано записів: 200")).toBeDefined();
    fireEvent.click(screen.getByRole("button", { name: "Показати давніші" }));
    expect(await screen.findByText("Показано записів: 202")).toBeDefined();
    expect(screen.queryByRole("button", { name: "Показати давніші" })).toBeNull();
    fireEvent.change(screen.getByLabelText("За який час"), { target: { value: "week" } });
    await screen.findByText("Показано записів: 200");
    expect(urls.at(-1)).toMatch(/login=admin.*from=\d{4}-\d{2}-\d{2}/);
  });

  it("allows entering login and submitting filter", async () => {
    renderPage();
    await screen.findByPlaceholderText("Фільтр за логіном…");

    const input = screen.getByLabelText("Логін");
    fireEvent.change(input, { target: { value: "store1" } });
    expect((input as HTMLInputElement).value).toBe("store1");

    const submitBtn = screen.getByRole("button", { name: /Фільтрувати/i });
    fireEvent.click(submitBtn);
  });

  it("shows each entry with its detail", async () => {
    renderPage();
    await screen.findByPlaceholderText("Фільтр за логіном…");

    expect(await screen.findByText("Успішний вхід")).toBeDefined();
  });
});
