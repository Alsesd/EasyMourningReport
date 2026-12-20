import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { DevBar } from "./DevBar";

vi.mock("./dev", () => ({ DEV: true }));

describe("DevBar", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("warns that this is not the real app and, on the test database, that it holds test data only", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(
        async () =>
          new Response(JSON.stringify({ status: "ok", test_data: "1" }), {
            status: 200,
          }),
      ),
    );
    render(<QueryClientProvider client={new QueryClient()}><DevBar /></QueryClientProvider>);
    expect(screen.getByRole("alert").textContent).toContain("DEV");
    await waitFor(() => expect(screen.getByRole("alert").textContent).toContain("лише тестові дані"));
  });
});
