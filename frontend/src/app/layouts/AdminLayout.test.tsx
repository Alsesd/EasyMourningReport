import { describe, it, expect, beforeEach, vi } from "vitest";
import { act, render, screen, fireEvent } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import AdminLayout from "./AdminLayout";
import { AuthProvider } from "@/platform/auth/AuthContext";
import { ThemeProvider } from "@/platform/theme/ThemeContext";
import type { SessionDTO } from "@/platform/api/types";

const session: SessionDTO = {
  user_id: 1,
  login: "admin",
  full_name: "Олена Коваль",
  organisation: null,
  roles: ["Адміністратор"],
  permissions: ["reports.review", "platform.users.manage"],
  modules: ["platform", "reports"],
  period: "2026-10",
};

describe("AdminLayout", () => {
  beforeEach(() => {
    globalThis.fetch = vi.fn().mockResolvedValue({ ok: true, status: 200, json: () => Promise.resolve(session) });
  });

  function renderLayout(path = "/admin/reports") {
    const queryClient = new QueryClient();
    queryClient.setQueryData(["session"], session);
    return render(
      <QueryClientProvider client={queryClient}>
        <ThemeProvider>
          <AuthProvider>
            <MemoryRouter initialEntries={[path]}>
              <Routes>
                <Route path="/admin" element={<AdminLayout />}>
                  <Route path="reports" element={<p>content</p>} />
                </Route>
              </Routes>
            </MemoryRouter>
          </AuthProvider>
        </ThemeProvider>
      </QueryClientProvider>
    );
  }

  it("builds navigation from the registry and the user's permissions", () => {
    renderLayout();
    const nav = screen.getByRole("navigation", { name: "Внутрішній портал" });
    expect([...nav.querySelectorAll("a")].map((a) => a.textContent)).toEqual(["Звіти", "Адмін"]);
    expect(screen.getByRole("link", { name: "Звіти" }).getAttribute("aria-current")).toBe("page");
    expect(screen.getByRole("link", { name: "Перейти до вмісту" }).getAttribute("href")).toBe("#workspace");
  });

  it("keeps the selected month as a single parameter in the navigation", () => {
    renderLayout("/admin/reports?period=2026-10%26tab%3Dother");
    const link = screen.getByRole("link", { name: "Звіти" }) as HTMLAnchorElement;
    expect([...new URL(link.href).searchParams]).toEqual([["period", "2026-10&tab=other"]]);
  });

  it("links the app's name to the start page and hides the maker's credit behind the logo", () => {
    vi.useFakeTimers();
    try {
      renderLayout();
      const brand = screen.getByTestId("brand-home");
      expect(brand.getAttribute("href")).toBe("/admin/reports");
      expect(screen.queryByRole("button", { name: "Показати автора" })).toBeNull();
      fireEvent.pointerDown(brand, { pointerId: 1, isPrimary: true, button: 0 });
      act(() => void vi.advanceTimersByTime(600));
      const tile = screen.getByRole("button", { name: "Показати автора" });
      fireEvent.click(tile);
      fireEvent.click(tile);
      fireEvent.click(tile);
      expect(screen.getByRole("button", { name: /Сховати автора/ })).toBeDefined();
    } finally {
      vi.useRealTimers();
    }
  });

  it("shows who is signed in through the account menu", () => {
    renderLayout();
    expect(screen.getAllByRole("button", { name: /Обліковий запис: Олена Коваль/ }).length).toBeGreaterThan(0);
  });
});
