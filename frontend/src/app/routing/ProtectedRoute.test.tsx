import { describe, it, expect, afterEach, vi } from "vitest";
import { render, screen, fireEvent, waitFor, act } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { ProtectedRoute } from "./ProtectedRoute";
import { AuthProvider } from "@/platform/auth/AuthContext";
import { createAppQueryClient } from "@/platform/auth/queryClient";
import { ApiError } from "@/platform/api/client";
import { mockFetch } from "@/test/fetchMock";

const session = { user_id: 1, login: "u", full_name: "", organisation: null, roles: [], permissions: ["reports.review"], modules: [], period: "2026-11" };

function show(answer: unknown, permissions?: string[], client = new QueryClient({ defaultOptions: { queries: { retry: false } } })) {
  if (answer !== undefined) mockFetch({ "GET /api/v1/session": answer as never });
  return render(
    <QueryClientProvider client={client}>
      <AuthProvider>
        <MemoryRouter initialEntries={["/secret"]}>
          <Routes>
            <Route path="/login" element={<p>login page</p>} />
            <Route path="/admin/reports" element={<p>home page</p>} />
            <Route path="/secret" element={<ProtectedRoute permissions={permissions}><p>secret</p></ProtectedRoute>} />
          </Routes>
        </MemoryRouter>
      </AuthProvider>
    </QueryClientProvider>,
  );
}

describe("ProtectedRoute", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("shows a spinner while the session loads, then the page", async () => {
    show(session);
    expect(screen.getByText("Завантаження…")).toBeDefined();
    expect(await screen.findByText("secret")).toBeDefined();
  });

  it("sends signed-out visitors to the login page", async () => {
    show([401, { detail: "x" }]);
    expect(await screen.findByText("login page")).toBeDefined();
  });

  it("sends users without the permission to their landing page", async () => {
    show(session, ["transport.orders.manage"]);
    expect(await screen.findByText("home page")).toBeDefined();
  });

  it("does not send a signed-in user to the login page when the server is unavailable", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      show([502, {}]);
      // The session query retries twice (about 3 s) before it gives up.
      await act(() => vi.advanceTimersByTimeAsync(4000));
      expect(await screen.findByText("Немає зв’язку з сервером")).toBeDefined();
      expect(screen.queryByText("login page")).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });

  it("treats a network failure the same way, and a retry brings the page back", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      vi.stubGlobal("fetch", vi.fn(() => Promise.reject(new TypeError("Failed to fetch"))));
      show(undefined);
      await act(() => vi.advanceTimersByTimeAsync(4000));
      expect(await screen.findByText("Немає зв’язку з сервером")).toBeDefined();
      expect(screen.queryByText("login page")).toBeNull();
      mockFetch({ "GET /api/v1/session": session });
      fireEvent.click(screen.getByRole("button", { name: "Спробувати знову" }));
      expect(await screen.findByText("secret")).toBeDefined();
    } finally {
      vi.useRealTimers();
    }
  });

  it("sends the user to the login page when a request finds the session ended", async () => {
    const client = createAppQueryClient();
    show(session, undefined, client);
    expect(await screen.findByText("secret")).toBeDefined();
    await act(async () => {
      await client
        .fetchQuery({ queryKey: ["anything"], queryFn: () => Promise.reject(new ApiError("Увійдіть у систему.", 401)), retry: false })
        .catch(() => undefined);
    });
    expect(await screen.findByText("login page")).toBeDefined();
    expect(client.getQueryData(["session"])).toBeNull();
  });

  it("a 401 from a failed sign-in changes nothing", async () => {
    const client = createAppQueryClient();
    show([401, { detail: "x" }], undefined, client);
    expect(await screen.findByText("login page")).toBeDefined();
    client.setQueryData(["other"], 1);
    await act(async () => {
      await client
        .getMutationCache()
        .build(client, { mutationFn: () => Promise.reject(new ApiError("Неправильний логін або пароль", 401)) })
        .execute(undefined)
        .catch(() => undefined);
    });
    expect(client.getQueryData(["other"])).toBe(1);
    await waitFor(() => expect(screen.getByText("login page")).toBeDefined());
  });
});
