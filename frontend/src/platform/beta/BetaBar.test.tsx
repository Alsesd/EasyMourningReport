import { render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { BetaBar } from "./BetaBar";

describe("BetaBar", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("warns that this is not the real app and shows when the data was copied", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(JSON.stringify({ status: "ok", beta_copy_at: "2026-12-19 14:05" }), { status: 200 }))
    );
    render(<BetaBar />);
    expect(screen.getByRole("alert").textContent).toContain("БЕТА — ТЕСТОВА КОПІЯ");
    await waitFor(() => expect(screen.getByRole("alert").textContent).toContain("2026-12-19 14:05"));
  });
});
